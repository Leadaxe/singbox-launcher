package core

// config_service_context.go — SPEC 070 split из config_service.go (pure move).
// BuildContext-assembly хелперы: сборка build.BuildContext из state + cache +
// template, плюс конвертеры DNS/Route из state в build-структуры.
//
// dataDir резолвится один раз под nil-guard и кормит PresetMergeContext.DataDir
// и SrsCachedPaths.

import (
	"encoding/json"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
)

// buildContextFromState собирает BuildContext из state + cache + template.
// Если state nil (legacy fallback) — DNS/Route остаются пустыми, шаблонные
// дефолты используются как есть.
//
// SPEC 117: мёртвый параметр `_ *config.ParserConfig` вычищен (остался от
// SPEC 045, когда поле BuildContext.ParserConfigJSON удалили вместе с блоком
// `@ParserConfig` в config.json — аргумент игнорировался).
func (ac *AppController) buildContextFromState(s *state.State, cache *build.ParsedCache, td *template.TemplateData) build.BuildContext {
	// SPEC 186: пресеты — под ОС цели состояния (у local отбор тот же, что
	// сделал загрузчик).
	td = td.ForTarget(build.TargetSpecFromState(s))
	ctx := build.BuildContext{
		Template:   td,
		Cache:      cache,
		ForPreview: false, // Update path = save mode (full inline rendering, no truncation)
	}

	// SPEC 097: таргет из state meta. Update-путь читает только локальный
	// bin/wizard_states/state.json, где meta.target пуст → local; заполняем
	// из state, а не константой, чтобы конфиг всегда был консистентен с
	// meta того файла, из которого собран.
	ctx.Target = build.TargetSpecFromState(s)

	if s == nil {
		// Legacy fallback — vars из template defaults (применятся в GetEffectiveConfig).
		return ctx
	}

	// SPEC 129: значения переменных записи — по нормам (перенос корневых
	// `dns_<tag>_<var>` в записи серверов, Н2–Н4) на КОПИИ состояния, в
	// памяти: файл не переписывается, и config.json до первого сохранения
	// собирается тот же. Без переноса состояние, записанное до SPEC 129,
	// потеряло бы маршрут DNS: объявлений `dns_<tag>_<var>` у шаблона больше
	// нет, и сборка взяла бы умолчание сервера.
	s = stateWithRecordVars(s, td)

	// State есть: vars + DNS + Route.
	vars := make(map[string]string, len(s.Vars))
	for _, v := range s.Vars {
		vars[v.Name] = v.Value
	}
	// Materialize clash_secret если template объявляет его и в vars нет.
	build.MaterializeSecretsInVars(td, vars)
	ctx.Vars = vars

	// DNS scalars из state (могут жить в DNSOptions или vars; см. dnsConfigFromUpdate).
	ctx.DNS = dnsConfigForUpdate(s, template.VarValuesFor(td.Vars, vars, td.RawTemplate, ctx.Target))
	// В ctx.Route только причина для отчёта: правила эмитит mergePresetsIntoRouteNamed из ctx.Preset.Rules,
	// а route.final подставляется в шаблон через `@route_final`.
	ctx.Route.SwitchedOff = build.SwitchedOffDirections(s.Directions)
	var dataDir paths.DataDir
	if ac != nil && ac.FileService != nil {
		dataDir = ac.FileService.Layout.Data
	}
	// SPEC 053: preset bundle merge — все правила из state.Rules в порядке.
	ctx.Preset = build.PresetMergeContext{
		Target:              ctx.Target,
		Presets:             td.Presets,
		Rules:               lateSeededRules(s, td),
		DNS:                 s.DNS,
		TemplateDNSDefaults: parseTemplateDNSDefaultsFromTD(td),
		DataDir:             dataDir,
		// SPEC 106 (G3): тело пресета видит глобальные переменные шаблона для
		// имён, которых не объявило у себя — настройка со вкладки Settings
		// (@tun, @resolve_strategy) не дублируется в каждом пресете.
		GlobalVars: ctx.Vars,
		// SPEC 109: объявления переменных — см. create_config.go.
		TemplateVars: td.Vars,
		// SPEC 129: объявления переменных шаблонных DNS-серверов; значения —
		// в записях s.DNS.Servers.
		DNSServerVars: td.DNSServerVars,
	}
	// SPEC 185 §2.2: правило kind=srs без файла на диске выпадает из конфига,
	// а не уезжает туда с путём к несуществующему файлу.
	ctx.Preset.SrsCachedPaths = build.DropUncachedSrsPaths(build.CollectSrsCachedPaths(s.Rules, dataDir, ""), ctx.Preset.RuleSetFileDir())
	return ctx
}

// stateWithRecordVars — копия состояния, приведённая к нормам SPEC 129, для
// сборки в памяти. Копируются только срезы, которые нормализация меняет
// (vars, DNS-серверы, правила); остальное делится с оригиналом и читается.
func stateWithRecordVars(s *state.State, td *template.TemplateData) *state.State {
	if s == nil || td == nil {
		return s
	}
	values := make(map[string]string, len(s.Vars))
	for _, v := range s.Vars {
		values[v.Name] = v.Value
	}
	decls := template.RecordVarDeclsFor(td, values, build.TargetSpecFromState(s))
	cp := *s
	cp.Vars = append([]state.SettingVar(nil), s.Vars...)
	cp.DNS.Servers = nil
	for _, srv := range s.DNS.Servers {
		cp.DNS.Servers = append(cp.DNS.Servers, state.CloneDNSServer(srv))
	}
	cp.Rules = nil
	for _, r := range s.Rules {
		cp.Rules = append(cp.Rules, state.CloneRule(r))
	}
	state.ApplyRecordVars(&cp, decls)
	return &cp
}

// parseTemplateDNSDefaultsFromTD — извлекает dns_options.servers[] из template
// и парсит в []build.TemplateDNSServer. Используется MergePresetsIntoDNS для
// материализации DNS-библиотеки (без этого юзерский DNS tab override на
// cloudflare_udp/google_doh/yandex_doh ничего не делает — server не в config).
//
// Возвращает nil если td nil / нет dns_options / парс не удался.
func parseTemplateDNSDefaultsFromTD(td *template.TemplateData) []build.TemplateDNSServer {
	if td == nil || len(td.DNSOptionsRaw) == 0 {
		return nil
	}
	var dnsOpt struct {
		Servers []json.RawMessage `json:"servers"`
	}
	if err := json.Unmarshal(td.DNSOptionsRaw, &dnsOpt); err != nil {
		return nil
	}
	parsed := build.ParseTemplateDNSDefaults(dnsOpt.Servers)
	// Validation warnings — non-fatal; logged для debug.
	for _, w := range build.ValidateTemplateDNSServers(parsed) {
		debuglog.WarnLog("template validation: %s", w)
	}
	return parsed
}

// dnsConfigForUpdate — скаляры DNS из состояния. Серверы и правила идут через
// ctx.Preset.DNS (MergePresetsIntoDNS): у файлов v2–v5 их, вместе со
// скалярами, переносит в s.DNS загрузка (state.deriveV6FromLegacy).
//
// dns_* из state.Vars[] побеждают (SPEC 056-R-N: единый KV-store для всех
// переменных визарда). dns_final, не заданный нигде, — умолчание шаблона
// (values), как в Конфигураторе: MergeDNSSection при пустом Final стирает
// `final` шаблона.
func dnsConfigForUpdate(s *state.State, values map[string]string) build.DNSConfig {
	cfg := build.DNSConfig{Final: s.DNS.Final, Strategy: s.DNS.Strategy}

	// dns_* scalars из vars[] (источник истины; SPEC 032 + SPEC 056-R-N).
	finalSet := cfg.Final != ""
	for _, v := range s.Vars {
		switch v.Name {
		case "dns_final":
			cfg.Final, finalSet = v.Value, true
		case "dns_strategy":
			cfg.Strategy = v.Value
		}
	}
	if !finalSet {
		cfg.Final = values["dns_final"]
	}
	return cfg
}

// lateSeededRules — правила состояния с разовым засевом поздних дефолтных
// пресетов (LxBox §578) — в памяти, для сборки. Отметку о засеве сохраняет
// визард (restorePresetRefs → CreateStateFromModel): до первого сохранения
// сборка сеет пресет каждый раз, после — только если отметки нет.
func lateSeededRules(s *state.State, td *template.TemplateData) []state.Rule {
	rules, _ := state.SeedLateDefaultRules(s.Rules, template.RuleOrderSpecs(td.Presets), s.LatePresetsSeeded)
	return rules
}

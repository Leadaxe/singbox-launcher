// Package build — единственная функция-генератор `config.json` из тройки
// (state, outbounds-cache, template).
//
// Архитектурно `core/build` — leaf-пакет: ничего не импортирует из ui/.
// Вызывающий слой готовит `Inputs` из своего источника (файл состояния, модель
// Конфигуратора) и зовёт `Build`; `BuildContext` собирает `Inputs.Context`.
//
// Контракт:
//
//	res, err := build.Build(build.Inputs{Template: td, Vars: vars, Nodes: nodes, …})
//	if err != nil { ... }
//	atomic_write(configPath, res.ConfigJSON)
//
// `BuildConfig` НЕ:
//   - не пишет в файл (вызывающий делает это сам);
//   - не запускает `sing-box check` (валидация — отдельный шаг
//     вызывающего слоя; pipeline можно настроить так, чтобы check шёл
//     до record/atomic-rename);
//   - не парсит подписки (это слой parser);
//   - не материализует секреты: это делает `Inputs.Context`.
package build

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/mixin"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
)

// BuildContext — все данные, нужные для одной сборки config.json.
//
// Заполняет `Inputs.Context`.
// Все поля семантически required, но nil-tolerant поведение задокументировано
// поэлементно: BuildConfig не паникует на nil/пустых вложенных значениях.
type BuildContext struct {
	// Template — распарсенный шаблон. Содержит RawConfig, Params, Vars,
	// RawTemplate, Config, ConfigOrder. Обязательно — nil → ErrInvalidInputs.
	Template *template.TemplateData

	// Vars — итоговый набор vars для substitution (template defaults + state
	// overrides + DNS scalars + секреты, которые дописывает `Inputs.Context`).
	// nil трактуется как пустая map.
	Vars map[string]string

	// Cache — outbounds/endpoints из последнего parser-run. nil или
	// IsEmpty() — секции рендерятся пустыми (sing-box стартанёт без
	// подписочных нод; вызывающий обычно поднимает CacheStale).
	Cache *ParsedCache

	// Stats — preview-render metadata. Учитывается только при ForPreview=true.
	Stats PreviewStats

	// ForPreview — true для UI preview-кадра (сжатые сводки на больших
	// подписках); false для record (между маркерами пусто, parser-update
	// заполнит позже).
	ForPreview bool

	// DNS — параметры merge'а dns-секции. См. DNSConfig.
	DNS DNSConfig

	// Route — параметры merge'а route-секции. См. RouteConfig.
	Route RouteConfig

	// Preset (SPEC 053) — дополнительный merge pass поверх MergeRouteSection
	// и MergeDNSSection. Активируется когда RulesV6 содержит preset-ref'ы или
	// DNS имеет template_servers/extra_servers/extra_rules. Иначе noop.
	Preset PresetMergeContext

	// Target (SPEC 097) — для какой машины собирается конфиг: платформа и роль
	// (local | remote). Питает фильтрацию params, per-platform дефолты vars и
	// runtime-globals @runtime.platform / @runtime.arch / @runtime.target в
	// #if-ветках шаблона и пресетов.
	//
	// Zero value (пустой TargetSpec) нормализуется в «эта машина, local» —
	// поведение вызывающих, не знающих о таргетах, не меняется.
	Target template.TargetSpec

	// Mixins — правки готового конфига (Inputs.Mixins).
	Mixins []mixin.Mixin

	// laterTags — теги, которые добавят миксины: правило на такой тег не
	// снимается.
	laterTags map[string]bool

	// dnsFailClosed — итог второй линии fail-closed секции dns (SPEC 129
	// Н10): выпавшие DNS-серверы и резолвер замены. Заполняет сама сборка
	// (секция dns собирается первой), читают route/outbounds/endpoints.
	dnsFailClosed *dnsFailClosed

	// dnsServers — серверы собранной секции dns: теги и первый из них
	// (SPEC 212). Заполняет сама сборка, читает route: резолвер по умолчанию
	// на сервер, которого в конфиге нет, переводится на первый.
	dnsServers dnsEmittedServers

	// routeLosses — что сборка сняла или увела в маршруте и DNS из-за цели,
	// которой нет в конфиге (как в L×Box, задача 784). Заводит
	// buildOrderedSections, пишут секции dns и route.
	routeLosses *routeLosses

	// allOutbounds — исходящие и endpoint'ы итогового конфига; ставит
	// buildOrderedSections перед обходом секций.
	allOutbounds []json.RawMessage
}

// TargetSpecFromState (SPEC 097) — TargetSpec из meta-полей state'а.
// Пустой/legacy state (без meta.target) даёт local-таргет с платформой
// текущей машины: состояния, записанные до SPEC 097, читаются без миграции.
//
// Живёт в core/build, а не в core/state: state — leaf-пакет модели и о
// template.TargetSpec знать не должен.
func TargetSpecFromState(s *corestate.State) template.TargetSpec {
	if s == nil {
		return template.LocalTarget()
	}
	return template.TargetSpec{
		GOOS:   s.TargetPlatform,
		GOARCH: s.TargetArch,
		Target: s.Target,
	}.Normalized()
}

// Result — итог сборки.
type Result struct {
	// ConfigJSON — итоговый JSON-текст config.json. Не nil при err == nil.
	ConfigJSON []byte

	// Validation — non-fatal предупреждения (например, GetEffectiveConfig упал
	// на substitution и мы откатились на template defaults).
	Validation ValidationResult

	// ExcludedSources — источники, чьи узлы выброшены последним рубежом за
	// недоступную цель detour (SPEC 113-B). Парсер о таких целях не знает:
	// селектор шаблона появляется и исчезает от переключателей (мульти-VPN),
	// и полный набор финальных тегов складывается только здесь. Вызывающий
	// доливает записи в реестр исключений поверх парсерных — иначе выпадение
	// источника снова становится молчаливым.
	ExcludedSources []SourceExclusion

	// DetourStripped — узлы, у которых последний рубеж снял detour на
	// недоступную цель (контракт 1.1.171): цели нет в собранном конфиге, узел
	// ходит напрямую. Парсер о таких целях не знает (селектор шаблона
	// появляется и исчезает от переключателей), поэтому вызывающий доливает
	// записи detour_unavailable в отчёт сборки сам.
	DetourStripped []DetourStripped

	// GraphWarnings — записи последнего рубежа с кодом реестра (правило 7,
	// SPEC 189): цепочка снята конфликтом перехвата, поля сокета сняты с узлов
	// позиций ≥ 1.
	GraphWarnings []GraphWarning

	// LeftOut — серверы, вынутые из групп, через которые они сами подключаются.
	LeftOut []config.GroupLeftOut

	// DroppedNodes — записи, снятые последним рубежом: финальный тег → почему.
	DroppedNodes map[string]string

	// RuleTargetsMissing — правила маршрута, снятые сборкой: их цели нет в
	// конфиге (контракт 1.1.194, `rule_target_missing`; как в L×Box).
	RuleTargetsMissing []RuleTargetMissing

	// TargetsNotRoot — правила и DNS-серверы, чья цель — узел подписки или
	// папки, а не корневой узел: перехват тега или импорт (SPEC 205). Сняты
	// из конфига («узлы подписки под запретом»), запись `rule_target_not_root`.
	TargetsNotRoot []TargetNotRoot

	// RouteFinalLost — негодная цель route.final, переведённая на основное
	// Направление; nil — замены не было.
	RouteFinalLost *RouteFinalLoss

	// DNSDetoursMissing — DNS-серверы, выпавшие из-за detour на тег, которого
	// нет в конфиге (вторая линия fail-closed, SPEC 129 Н10).
	DNSDetoursMissing []DNSDetourMissing

	// TemplateWarnings — предупреждения подстановки шаблона (SPEC 143):
	// мусор в числовой переменной, необъявленное имя, неизвестная директива.
	// Конфиг при этом собран; вызывающий кладёт их в отчёт как
	// template_degraded, иначе о мусоре в MTU пользователь узнаёт только из
	// отказа ядра. Отсортированы, без дублей по паре (код, параметры).
	TemplateWarnings []template.TemplateWarning

	// DNSRuleChanges — DNS-правила, у которых под ядро 1.15 сняты IP-адреса или
	// strategy, и снятые целиком (dns_domains.go).
	DNSRuleChanges []DNSRuleChange

	// MixinChangedTags — узлы, чьё тело добавили или изменили миксины: отказ
	// ядра на таком узле его не выключает (WithoutMixinChanged).
	MixinChangedTags map[string]bool
}

// ValidationResult — структура для накопления fatal/warning'ов.
type ValidationResult struct {
	// Errors — fatal: build не должен считаться валидным.
	Errors []string
	// Warnings — non-fatal: пользователь должен знать, но конфиг применим.
	Warnings []string
}

// ErrInvalidInputs — структурно неправильный BuildContext.
type ErrInvalidInputs struct{ Reason string }

func (e *ErrInvalidInputs) Error() string {
	return "build: invalid inputs: " + e.Reason
}

// BuildConfig собирает итоговый config.json из BuildContext.
//
// Шаги:
//  1. Validate ctx.Template (обязателен).
//  2. Эффективный конфиг через template.GetEffectiveConfig
//     (применяет Params + substitute vars c type-cast int/bool +
//     условия if/if_or). При ошибке fallback на td.Config / td.ConfigOrder.
//  3. Per-section build в порядке td.ConfigOrder:
//     - "outbounds" → BuildOutboundsSection (cache + static + markers)
//     - "endpoints" → BuildEndpointsSection
//     - "dns"       → MergeDNSSection + FormatSectionJSON
//     - "route"     → MergeRouteSection + FormatSectionJSON
//     - default     → FormatSectionJSON
//  4. Concat: { + sections joined ",\n" + }
//     (раньше тут ещё был `/** @ParserConfig */` блок; удалён в SPEC 045
//     cleanup'е — state.json теперь canonical, дубль parser_config'а
//     в config.json не нужен).
//
// Pure: I/O — только проверка, что .srs наборов пресета лежат на диске
// (resolve_route.go).
//
// Включённые миксины применяются последними, к готовому тексту. Отказ
// миксина — *mixin.Error: конфига нет.
func BuildConfig(ctx BuildContext) (Result, error) {
	res, mixed, err := buildAndMix(ctx)
	if err != nil {
		return res, err
	}
	if mixed != nil {
		if len(mixed.Issues) > 0 {
			return Result{}, &mixin.Error{Issues: mixed.Issues}
		}
		res.ConfigJSON, res.MixinChangedTags = mixed.JSON, mixed.ChangedTags
	}
	dnsRulesByDomains(ctx, &res) // по итогу: DNS-правило мог добавить миксин
	return res, nil
}

// BuildBeforeMixins — конфиг, который увидит первый миксин: база предпросмотра
// и подсказок.
func BuildBeforeMixins(in Inputs) ([]byte, error) {
	res, _, err := buildAndMix(in.Context())
	return res.ConfigJSON, err
}

// buildAndMix — конфиг до миксинов и итог их применения; nil — включённых нет.
func buildAndMix(ctx BuildContext) (Result, *mixin.Result, error) {
	res, err := buildWithoutMixins(ctx)
	if err != nil || !mixin.AnyEnabled(ctx.Mixins) {
		return res, nil, err
	}
	mixed, err := mixin.ApplyText(res.ConfigJSON, ctx.Mixins)
	if err != nil {
		return Result{}, nil, fmt.Errorf("build: mixins: %w", err)
	}
	// Цель правила, которую добавляет миксин, — живая: сборка повторяется с её
	// тегом среди известных.
	if ctx.laterTags = mixinTargets(res, mixed.Tags); len(ctx.laterTags) > 0 {
		if res, err = buildWithoutMixins(ctx); err != nil {
			return Result{}, nil, err
		}
		if mixed, err = mixin.ApplyText(res.ConfigJSON, ctx.Mixins); err != nil {
			return Result{}, nil, fmt.Errorf("build: mixins: %w", err)
		}
	}
	return res, &mixed, nil
}

// mixinTargets — снятые сборкой цели правил, которые есть в конфиге после
// миксинов.
func mixinTargets(res Result, tags map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, r := range res.RuleTargetsMissing {
		if tags[r.Target] {
			out[r.Target] = true
		}
	}
	return out
}

// WithoutMixinChanged — ссылки узлов без тех, чьё тело изменили миксины:
// такой узел ядро отвергает по вине миксина, выключать его нельзя.
func WithoutMixinChanged(links map[string]corestate.NodeLink, changed map[string]bool) map[string]corestate.NodeLink {
	if len(changed) == 0 {
		return links
	}
	out := make(map[string]corestate.NodeLink, len(links))
	for tag, l := range links {
		if !changed[tag] {
			out[tag] = l
		}
	}
	return out
}

func buildWithoutMixins(ctx BuildContext) (Result, error) {
	if ctx.Template == nil {
		return Result{}, &ErrInvalidInputs{Reason: "Template is nil"}
	}

	res := Result{}
	// Шаг 1: эффективный конфиг через GetEffectiveConfig.
	cfg, order := prepareConfig(&ctx, &res, debuglog.WarnLog)

	// Привязка аплинка к несуществующему интерфейсу — не ошибка сборки:
	// конфиг валиден по схеме, но ядро на нём останется без сети. Предупредить
	// нужно ЗДЕСЬ, до записи файла, иначе диагноз выясняется по отсутствию
	// интернета после старта.
	warnBindInterface(ctx.Vars, ctx.Target, &res)

	// Шаг 2: build sections. Предупреждения раскрытия пресетов и тел
	// DNS-серверов (SPEC 143) копятся по ходу слияния секций и уходят в
	// отчёт вместе с предупреждениями главного конфига.
	var presetWarnings []template.TemplateWarning
	ctx.Preset.templateWarnings = &presetWarnings
	sections, losses, err := buildOrderedSections(ctx, cfg, order)
	if err != nil {
		return Result{}, err
	}
	res.ExcludedSources = losses.excluded
	res.DetourStripped = losses.stripped
	res.GraphWarnings = losses.warnings
	res.LeftOut = losses.leftOut
	res.DroppedNodes = losses.dropped
	res.RuleTargetsMissing = losses.route.rules
	res.RouteFinalLost = losses.route.final
	res.DNSDetoursMissing = losses.route.dnsDetours
	res.TemplateWarnings = mergeTemplateWarnings(res.TemplateWarnings, presetWarnings)

	// Шаг 3: финальная конкатенация. Раньше тут ещё писался блок-комментарий
	// /** @ParserConfig ... */ с дублем parser_config — удалён в SPEC 045
	// cleanup'е, потому что state.json теперь canonical, а блок никто не
	// читает (4 readers смигрированы на state.Load). Само поле
	// `ctx.ParserConfigJSON` тоже выпилено вместе с блоком.
	var b strings.Builder
	b.WriteString("{\n")
	b.WriteString(strings.Join(sections, ",\n"))
	b.WriteString("\n}\n")

	res.ConfigJSON = []byte(b.String())
	res.TargetsNotRoot = losses.route.notRoot
	return res, nil
}

// CoreVersionForTarget — версия ядра, которое исполнит конфиг этой цели:
// своё ядро у local, ядро машины (кэш паспорта демона) у remote. Ставится
// слоем приложения. nil-хук или пустая строка — версия неизвестна, гейт
// ключей конфига не применяется.
var CoreVersionForTarget func(target template.TargetSpec) string

// logGroupModeDowngrades — WARN о группах, понижённых под старое ядро
// (SPEC 195). Режим «по порядку» без аналога назван отдельно.
func logGroupModeDowngrades(done []nodeflow.GroupModeDowngrade, version string) {
	for _, d := range done {
		if d.Lossy {
			debuglog.WarnLog("Build gate: group %q — mode %q (first alive in order) needs core %s+; core %s holds the node until it fails instead",
				d.Tag, d.From, nodeflow.GroupModesMinCore, version)
			continue
		}
		to := d.To
		if to == "" {
			to = "least_test"
		}
		if version != "" {
			debuglog.InfoLog("Build gate: group %q mode %s written as %s for core %s", d.Tag, d.From, to, version)
		}
	}
}

// gateConfigForTargetCore снимает ключи конфига вне тел узлов, которых ядро
// цели не знает (registry/core_config.json): иначе ядро отвергает конфиг
// целиком («unknown field»). Карта шаблона не правится — гейт работает на
// копии.
func gateConfigForTargetCore(cfg map[string]json.RawMessage, target template.TargetSpec, warn warnFunc) map[string]json.RawMessage {
	if CoreVersionForTarget == nil {
		return cfg
	}
	// Пустая версия не выход: запрещённые ключи (forbidden) гейт снимает и
	// при неизвестной версии ядра.
	version := strings.TrimSpace(CoreVersionForTarget(target))
	out := make(map[string]json.RawMessage, len(cfg))
	for k, v := range cfg {
		out[k] = v
	}
	dropped, err := nodeflow.GateConfigForCore(out, version)
	if err != nil {
		warn("Build gate: config keys not checked against core %s: %v", version, err)
		return cfg
	}
	if len(dropped) == 0 {
		return cfg
	}
	warn("Build gate: config keys %s dropped — core %q does not accept them (registry core_config)",
		strings.Join(dropped, ", "), version)
	return out
}

// adaptSectionForTarget — секция под ядро цели (nodeflow.AdaptSectionForCore).
func adaptSectionForTarget(key string, raw json.RawMessage, target template.TargetSpec) json.RawMessage {
	out, notes := nodeflow.AdaptSectionForCore(key, raw, targetCoreVersion(target))
	logAdapted(key, notes, target)
	return out
}

// adaptNodesForTarget — то же для тел узлов.
func adaptNodesForTarget(entries []json.RawMessage, target template.TargetSpec) []json.RawMessage {
	out, notes := nodeflow.AdaptListForCore(entries, targetCoreVersion(target))
	logAdapted("nodes", notes, target)
	return out
}

func logAdapted(key string, notes []string, target template.TargetSpec) {
	if len(notes) > 0 {
		debuglog.WarnLog("Build gate: %s for core %q: %s", key, targetCoreVersion(target), strings.Join(notes, "; "))
	}
}

// targetCoreVersion — версия ядра цели; пусто — неизвестна.
func targetCoreVersion(target template.TargetSpec) string {
	if CoreVersionForTarget == nil {
		return ""
	}
	return strings.TrimSpace(CoreVersionForTarget(target))
}

// prepareConfig — секции шаблона под цель сборки; доводит ctx.Target и ctx.Vars.
func prepareConfig(ctx *BuildContext, res *Result, warn warnFunc) (map[string]json.RawMessage, []string) {
	ctx.Target = ctx.Target.Normalized()
	// Размер кэша DNS вне границ в конфиг не попадает (SPEC 147).
	ctx.Vars = sanitizeDNSCacheVars(ctx.Vars, res)
	cfg, order := effectiveConfig(ctx.Template, tunStackVarsForCore(ctx.Template, ctx.Vars, ctx.Target), ctx.Target, res)
	return gateConfigForTargetCore(cfg, ctx.Target, warn), order
}

func rawEntries(section json.RawMessage) []json.RawMessage {
	var out []json.RawMessage
	_ = json.Unmarshal(section, &out)
	return out
}

// finalGraph — теги, которые войдут в конфиг, после последнего рубежа графа, и
// группы, которые сборка собиралась выпустить, но он снял (опустели, кольцо):
// правило на такую группу уводится на route.final, а не снимается (как в
// L×Box). ctx.Cache — уже без снятых узлов.
func finalGraph(ctx *BuildContext, cfg map[string]json.RawMessage, warn warnFunc) (tags map[string]bool, droppedGroups []string, excluded graphLosses) {
	tags = collectAllFinalOutboundTags(*ctx, cfg)
	version := ""
	if CoreVersionForTarget != nil {
		version = CoreVersionForTarget(ctx.Target)
	}
	groups := groupOutboundTags(ctx.Cache, cfg)
	ctx.Cache, excluded = sanitizeGraph(ctx.Cache, tags, rawEntries(cfg["outbounds"]), chainDetourRewriteActive(version), warn)
	for tag := range groups {
		if !tags[tag] {
			droppedGroups = append(droppedGroups, tag)
		}
	}
	return tags, droppedGroups, excluded
}

// effectiveConfig возвращает эффективные секции и их порядок. При неудаче
// GetEffectiveConfig (например, неразрешимая var в `if`) — fallback на
// предкэшированные td.Config / td.ConfigOrder + warning в Validation.
func effectiveConfig(td *template.TemplateData, vars map[string]string, target template.TargetSpec, res *Result) (map[string]json.RawMessage, []string) {
	// Если у шаблона нет ни Params ни Vars — нечего применять, отдаём прекеш.
	if len(td.RawConfig) == 0 || (len(td.Params) == 0 && len(td.Vars) == 0) {
		return td.Config, td.ConfigOrder
	}
	effective, ord, warnings, err := template.GetEffectiveConfigForWarnings(
		td.RawConfig,
		td.Params,
		td.Vars,
		vars,
		td.RawTemplate,
		target,
	)
	if err != nil {
		res.Validation.Warnings = append(res.Validation.Warnings,
			fmt.Sprintf("template.GetEffectiveConfig failed (%v); falling back to template defaults", err))
		return td.Config, td.ConfigOrder
	}
	res.TemplateWarnings = warnings
	return effective, ord
}

// mergeTemplateWarnings — предупреждения главного конфига плюс пресетов без
// дублей по паре (код, параметры), в детерминированном порядке: секции route
// и dns раскрывают один пресет каждая, и одна деградация пришла бы дважды.
func mergeTemplateWarnings(main, extra []template.TemplateWarning) []template.TemplateWarning {
	if len(extra) == 0 {
		return main
	}
	all := append(append([]template.TemplateWarning(nil), main...), extra...)
	seen := make(map[string]bool, len(all))
	out := make([]template.TemplateWarning, 0, len(all))
	for _, w := range all {
		key := templateWarningKey(w)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, w)
	}
	template.SortTemplateWarnings(out)
	return out
}

// templateWarningKey — ключ дедупа: код и параметры в порядке имён.
func templateWarningKey(w template.TemplateWarning) string {
	names := make([]string, 0, len(w.Params))
	for k := range w.Params {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString(w.Code)
	for _, k := range names {
		b.WriteString(fmt.Sprintf("\x00%q=%q", k, w.Params[k]))
	}
	return b.String()
}

// buildOrderedSections итерирует order и форматирует каждую секцию.
// Для каждой секции — указанный обработчик из orchestrator-маппинга
// (см. BuildConfig godoc); неизвестные ключи идут через `FormatSectionJSON`.
//
// SPEC 056: перед итерацией precompute'им set всех outbound-тегов которые
// попадут в финальный config (template static + cache parser-generated) —
// нужно route-секции для cleanup'а dangling outbound refs. В preview режиме
// skipping: cache может быть неполный, false-positive drop'ы хуже чем
// dangling в неприменяемом preview.
func buildOrderedSections(ctx BuildContext, cfg map[string]json.RawMessage, order []string) ([]string, graphLosses, error) {
	out := make([]string, 0, len(order))

	var finalOutboundTags map[string]bool
	var excluded graphLosses
	rl := &routeLosses{}
	ctx.routeLosses = rl
	if fastFailEnabled(ctx.Preset.Rules) {
		cfg, ctx.Preset.fastFail = withFastFail(cfg, ctx.Target)
	}
	if !ctx.ForPreview {
		// Финальный рубеж по всему графу зависимостей (висячие ссылки,
		// кольца, инварианты цепочек) — ДО обхода секций: endpoints идёт в
		// шаблоне раньше outbounds, и чистка внутри одной секции не увидела
		// бы ссылку из другой. route-секция собирается по уже итоговому
		// множеству тегов.
		finalOutboundTags, rl.droppedGroups, excluded = finalGraph(&ctx, cfg, debuglog.WarnLog)
	}

	// SPEC 118 (Р-DNS-2): множество тегов, реально уезжающих в
	// `route.rule_set` — ДО обхода секций. Секция dns собирается раньше
	// route, а её чистка висячих `rule_set`-ссылок судит именно по этому
	// множеству; посчитанное в одной секции по её собственным данным, оно
	// было неполным и снимало живые ссылки (DNS-правило теряло ограничение
	// и начинало матчить всё). Считается и для preview: чистка работает там
	// так же, и неполное множество врало бы и в превью.
	// LxBox §578: узлы для for_each_node* — здесь состав окончателен (граф-санитайзер
	// уже снял узлы с висячими ссылками) и финальные теги назначены.
	ctx.Preset.PresetNodes = CollectPresetNodes(ctx.Cache, order)
	ctx.Preset.FinalOutboundTags = finalOutboundTags
	// SPEC 188 (§6.13): теги route.rule_set шаблона заняты до раздачи тегов
	// наборам правил — одни и те же у всех разрешений маршрута этой сборки
	// (route, DNS-зеркала, множество выпущенных тегов).
	if ctx.Preset.TemplateRouteRuleSetTags == nil {
		ctx.Preset.TemplateRouteRuleSetTags = []string{}
		var route map[string]interface{}
		if raw := cfg["route"]; len(raw) > 0 && json.Unmarshal(raw, &route) == nil {
			ctx.Preset.TemplateRouteRuleSetTags = templateRouteRuleSetTagsFromRaw(route)
		}
	}
	ctx.Preset.EmittedRuleSetTags = CollectEmittedRouteRuleSetTags(cfg["route"], ctx.Preset)

	// SPEC 129 Н10: секция dns собирается ПЕРВОЙ, независимо от порядка
	// шаблона. Её вторая линия fail-closed выбрасывает серверы с висячим
	// detour, и ссылки на них из route (`default_domain_resolver`) и из узлов
	// (`domain_resolver`) обязаны узнать об этом до того, как их секции
	// соберутся: иначе ядро не стартует на ссылке в никуда.
	var dnsFormatted string
	dnsBuilt := false
	if raw, ok := cfg["dns"]; ok {
		formatted, fc, err := buildDNSSection(ctx, raw, finalOutboundTags)
		if err != nil {
			return nil, graphLosses{}, fmt.Errorf("build: section %q: %w", "dns", err)
		}
		dnsFormatted, dnsBuilt = formatted, true
		ctx.dnsFailClosed = fc
		templateDefault := ""
		if ctx.Template != nil {
			templateDefault = ctx.Template.DefaultDomainResolver
		}
		ctx.dnsServers = dnsEmittedServersOf(formatted, templateDefault)
		// Резолвер по умолчанию этого конфига — им заменяется висячий
		// `domain_resolver` узла (как в L×Box). Секции outbounds/endpoints
		// могут собираться раньше route, поэтому считается здесь: то же
		// слияние и то же лечение, что у секции route.
		if rawRoute := cfg["route"]; len(rawRoute) > 0 {
			if merged, err := MergeRouteSection(rawRoute, ctx.Route); err == nil {
				merged = fc.healResolversInSection(merged, "route")
				merged = ctx.dnsServers.healRouteResolver(merged)
				var route map[string]interface{}
				if json.Unmarshal(merged, &route) == nil {
					ctx.dnsServers.routeResolver, _ = resolverTarget(route["default_domain_resolver"])
				}
			}
		}
		if fc != nil {
			// Сервер, выпавший из-за detour на узел подписки, —
			// не «цели нет», а rule_target_not_root (SPEC 205).
			container := containerNodeTags(ctx.Cache)
			for _, d := range fc.detours {
				if container[d.Detour] {
					rl.notRoot = append(rl.notRoot, TargetNotRoot{Rule: d.Server, Target: d.Detour, DNS: true})
				} else {
					rl.dnsDetours = append(rl.dnsDetours, d)
				}
			}
		}
	}

	var labels nodeLabels
	ctx.Cache, labels = detachLabels(ctx.Cache)
	ctx.Cache, cfg, order = promoteNodesForTarget(nodesForTarget(ctx), cfg, order, ctx.Target)
	ctx.Cache = foldKeyBlocksForTarget(ctx.Cache, ctx.Target)
	ctx.Cache = labels.attach(ctx.Cache)
	ctx.allOutbounds = allOutboundsOf(cfg, ctx.Cache)

	for _, key := range order {
		raw, ok := cfg[key]
		if !ok {
			continue
		}
		if key == "dns" && dnsBuilt {
			out = append(out, fmt.Sprintf(`  "%s": %s`, key, dnsFormatted))
			continue
		}
		// Секция без обработчика, опустевшая после подстановки (корневой lx,
		// когда ни одна его настройка не задана), в конфиг не пишется.
		if passThroughSection(key) && emptyJSONObject(raw) {
			continue
		}
		formatted, err := buildSection(ctx, key, raw, finalOutboundTags)
		if err != nil {
			return nil, graphLosses{}, fmt.Errorf("build: section %q: %w", key, err)
		}
		out = append(out, fmt.Sprintf(`  "%s": %s`, key, formatted))
	}
	excluded.route = *rl
	return out, excluded, nil
}

// buildDNSSection — секция dns: слияние шаблона, пресетов и записей
// состояния, затем вторая линия fail-closed (SPEC 118 W4, SPEC 129 Н10).
// Второй возврат — итог второй линии для секций, собираемых после; nil —
// линия не сработала (или превью).
func buildDNSSection(ctx BuildContext, raw json.RawMessage, finalOutboundTags map[string]bool) (string, *dnsFailClosed, error) {
	merged, err := MergeDNSSection(raw, ctx.DNS)
	if err != nil {
		return "", nil, err
	}
	// SPEC 053: append bundled DNS from active presets + extras + filter by overrides.
	merged, err = MergePresetsIntoDNS(merged, ctx.Preset)
	if err != nil {
		return "", nil, err
	}
	// SPEC 118 W4: `dns.detour` — полноправное ребро outbound-графа
	// (features/directions.md §9). Висячий detour DNS-сервера обязан
	// ловиться ЗДЕСЬ, а не падением ядра на старте. В preview
	// (finalOutboundTags=nil) не трогаем: набор тегов там неполон, и
	// false-positive хуже висячей ссылки в неприменяемом превью.
	var fc *dnsFailClosed
	if !ctx.ForPreview && len(finalOutboundTags) > 0 {
		defaultResolver := ""
		if ctx.Template != nil {
			defaultResolver = ctx.Template.DefaultDomainResolver
		}
		merged, fc = sanitizeDNSSectionWith(merged, finalOutboundTags, containerNodeTags(ctx.Cache), defaultResolver)
	}
	formatted, err := FormatSectionJSON(adaptSectionForTarget("dns", merged, ctx.Target), 2)
	return formatted, fc, err
}

// dnsEmittedServers — серверы собранной секции dns.
type dnsEmittedServers struct {
	present map[string]bool
	// resolver — чем заменяется резолвер маршрута, указывающий в пустоту:
	// резолвер по умолчанию шаблона, если он в конфиге, иначе первый сервер
	// не fakeip/hosts (pickHealDNSResolver — тот же выбор, что у второй
	// линии и у L×Box). Пусто — заменить нечем.
	resolver string
	// routeResolver — `route.default_domain_resolver` этого конфига после
	// лечения; пусто — ключа в конфиге нет.
	routeResolver string
}

// dnsEmittedServersOf — теги серверов собранной секции dns и замена для
// резолвера маршрута; templateDefault — резолвер по умолчанию шаблона.
func dnsEmittedServersOf(dnsJSON, templateDefault string) dnsEmittedServers {
	var d struct {
		Servers []interface{} `json:"servers"`
	}
	if json.Unmarshal([]byte(dnsJSON), &d) != nil {
		return dnsEmittedServers{}
	}
	out := dnsEmittedServers{present: map[string]bool{}}
	for _, raw := range d.Servers {
		if m, ok := raw.(map[string]interface{}); ok {
			if tag, _ := m["tag"].(string); tag != "" {
				out.present[tag] = true
			}
		}
	}
	out.resolver, _ = pickHealDNSResolver(d.Servers, templateDefault, nil)
	return out
}

// healKey — ключ-резолвер (`default_domain_resolver` у route,
// `domain_resolver` у узла) на DNS-сервер, которого в собранной секции dns
// нет (SPEC 212): сервер выключен либо это группа, в которой не осталось
// участников. Ядро на такой ссылке не стартует. Ссылка переводится на
// replacement с сохранением формы значения (строка или объект); replacement
// пуст — ключ снимается. Возвращает true, если объект изменён; секция dns
// не собиралась — ничего не делается.
func (d dnsEmittedServers) healKey(m map[string]interface{}, key, where, replacement string) bool {
	if d.present == nil || m == nil {
		return false
	}
	target, isObject := resolverTarget(m[key])
	if target == "" || d.present[target] {
		return false
	}
	if replacement != "" {
		setResolverTarget(m, key, replacement, isObject)
		debuglog.WarnLog("build: %s: %s %q did not reach the config — replaced with %q", where, key, target, replacement)
		return true
	}
	delete(m, key)
	debuglog.WarnLog("build: %s: %s %q did not reach the config and there is nothing to replace it with — key removed", where, key, target)
	return true
}

// healRouteResolver — `route.default_domain_resolver`: на резолвер по
// умолчанию шаблона, если он в конфиге, иначе на первый сервер не
// fakeip/hosts (те адресов узлам не дают); подходящего нет — ключ снимается.
// Нетронутая секция — теми же байтами.
func (d dnsEmittedServers) healRouteResolver(raw json.RawMessage) json.RawMessage {
	if d.present == nil || len(raw) == 0 || !strings.Contains(string(raw), "default_domain_resolver") {
		return raw
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	if !d.healKey(m, "default_domain_resolver", "route", d.resolver) {
		return raw
	}
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

// healNodeResolvers — `domain_resolver` узлов (outbounds/endpoints): на
// резолвер по умолчанию этого конфига (routeResolver), как в L×Box; его нет
// — ключ снимается, и узел резолвится по умолчанию ядра. Записи без такой ссылки и нетронутый список
// возвращаются теми же байтами.
func (d dnsEmittedServers) healNodeResolvers(entries []json.RawMessage, section string) []json.RawMessage {
	if d.present == nil {
		return entries
	}
	var out []json.RawMessage
	for i, raw := range entries {
		healed := raw
		if strings.Contains(string(raw), "domain_resolver") {
			var m map[string]interface{}
			if json.Unmarshal(raw, &m) == nil {
				tag, _ := m["tag"].(string)
				if d.healKey(m, "domain_resolver", section+" "+tag, d.routeResolver) {
					if encoded, err := json.Marshal(m); err == nil {
						healed = encoded
						if out == nil {
							// make, а не append к nil: при i == 0 срез обязан
							// стать не-nil, иначе запись потеряется.
							out = append(make([]json.RawMessage, 0, len(entries)), entries[:i]...)
						}
					}
				}
			}
		}
		if out != nil {
			out = append(out, healed)
		}
	}
	if out == nil {
		return entries
	}
	return out
}

// healNodeResolversInSection — то же для секции шаблона (массив объектов
// outbounds/endpoints). Нетронутая секция — теми же байтами.
func (d dnsEmittedServers) healNodeResolversInSection(raw json.RawMessage, section string) json.RawMessage {
	if d.present == nil || len(raw) == 0 || !strings.Contains(string(raw), "domain_resolver") {
		return raw
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return raw
	}
	healed := d.healNodeResolvers(list, section)
	if len(list) == 0 || &healed[0] == &list[0] {
		return raw
	}
	out, err := json.Marshal(healed)
	if err != nil {
		return raw
	}
	return out
}

// nodesForTarget — узлы сборки под ядро цели: трансформации TLS, режимы групп,
// замена выпавших резолверов, ключи версии. Считается до обхода секций: вслед
// за ней узел может сменить секцию (promoteNodesForTarget).
func nodesForTarget(ctx BuildContext) *ParsedCache {
	cache := ctx.Cache
	// SPEC 092: apply opt-in anti-DPI TLS transforms (fragment / record
	// fragment / mixed-case SNI) to first-hop outbounds before emit. No-op
	// unless a tls_* var is enabled, so an untouched config is unchanged.
	if opts := TLSTransformOptionsFromVars(ctx.Vars); cache != nil {
		transformed := ApplyTLSTransforms(cache.Outbounds, opts)
		if len(transformed) == len(cache.Outbounds) {
			c := *cache
			c.Outbounds = transformed
			cache = &c
		}
	}
	// SPEC 195: ядро цели старше lx.40 не знает новых имён режимов
	// urltest — группы пишутся старыми (удалённая машина на старом ядре).
	if cache != nil && CoreVersionForTarget != nil {
		version := CoreVersionForTarget(ctx.Target)
		if lowered, done := nodeflow.DowngradeGroupModesRaw(cache.Outbounds, version); len(done) > 0 {
			logGroupModeDowngrades(done, version)
			if lowered != nil {
				c := *cache
				c.Outbounds = lowered
				cache = &c
			}
		}
	}
	// SPEC 129 Н10: `domain_resolver` узла на DNS-сервер, выпавший второй
	// линией, — замена резолвером (без него ядро не стартует).
	if cache != nil && ctx.dnsFailClosed.active() {
		healed := ctx.dnsFailClosed.healResolversInEntries(cache.Outbounds, "outbound")
		c := *cache
		c.Outbounds = healed
		cache = &c
	}
	// SPEC 212: то же для сервера, которого в секции dns нет вовсе
	// (выключен, группа опустела).
	if cache != nil {
		if healed := ctx.dnsServers.healNodeResolvers(cache.Outbounds, "outbound"); len(healed) > 0 && &healed[0] != &cache.Outbounds[0] {
			c := *cache
			c.Outbounds = healed
			cache = &c
		}
	}
	if cache != nil {
		c := *cache
		c.Outbounds = adaptNodesForTarget(c.Outbounds, ctx.Target)
		cache = &c
	}
	if cache != nil && ctx.dnsFailClosed.active() {
		healed := ctx.dnsFailClosed.healResolversInEntries(cache.Endpoints, "endpoint")
		c := *cache
		c.Endpoints = healed
		cache = &c
	}
	if cache != nil {
		if healed := ctx.dnsServers.healNodeResolvers(cache.Endpoints, "endpoint"); len(healed) > 0 && &healed[0] != &cache.Endpoints[0] {
			c := *cache
			c.Endpoints = healed
			cache = &c
		}
	}
	if cache != nil {
		c := *cache
		c.Endpoints = nodeflow.OmitDefaults(adaptNodesForTarget(c.Endpoints, ctx.Target), targetCoreVersion(ctx.Target))
		cache = &c
	}
	return cache
}

// promoteNodesForTarget — новая форма узлов для ядра, которое её знает
// (`successor` реестра, контракт 1.1.253), последним шагом над узлами. cfg не
// правится: общий срок сна пишется в копию, возвращаемую вместе с порядком
// секций.
func promoteNodesForTarget(cache *ParsedCache, cfg map[string]json.RawMessage, order []string, target template.TargetSpec) (*ParsedCache, map[string]json.RawMessage, []string) {
	if cache == nil || len(cache.Outbounds) == 0 {
		return cache, cfg, order
	}
	root := make(map[string]json.RawMessage, len(cfg)+1)
	for k, v := range cfg {
		root[k] = v
	}
	version := targetCoreVersion(target)
	keep, moved, dropped, notes := nodeflow.PromoteNodes(root, cache.Outbounds, cache.Endpoints, version)
	for _, d := range dropped {
		debuglog.WarnLog("Build gate: node %q left out of the config for core %s: %s", d.Tag, version, d.Reason)
	}
	for _, n := range notes {
		debuglog.WarnLog("Build gate: node %q goes to core %s without %s (%s): the core has no such setting", n.Tag, version, n.Path, n.Code)
	}
	if len(moved)+len(dropped) == 0 {
		return cache, cfg, order
	}
	if root["endpoints"] == nil && len(moved) > 0 {
		root["endpoints"] = json.RawMessage("[]")
	}
	c := *cache
	c.Outbounds = keep
	c.Endpoints = append(append([]json.RawMessage(nil), cache.Endpoints...), moved...)
	var added []string
	for k := range root {
		if _, had := cfg[k]; !had {
			added = append(added, k)
		}
	}
	sort.Strings(added)
	return &c, root, append(append([]string(nil), order...), added...)
}

// foldKeyBlocksForTarget — ключи, которые ядро цели читает одним объектом
// (`handshake` у masque-client, контракт 1.1.308), сложены в него. Весь граф и все
// проверки до этого места судят плоские ключи.
func foldKeyBlocksForTarget(cache *ParsedCache, target template.TargetSpec) *ParsedCache {
	if cache == nil {
		return nil
	}
	c := *cache
	c.Endpoints = nodeflow.FoldKeyBlocksRaw(cache.Endpoints, targetCoreVersion(target))
	return &c
}

// buildSection — диспетчер для одной секции. Pure: state хранится только
// внутри ctx (никаких side effects вне результата).
//
// finalOutboundTags — set всех outbound-тегов в финальном config (или nil
// в preview-режиме). Используется только для case "route" cleanup'а.
func buildSection(ctx BuildContext, key string, raw json.RawMessage, finalOutboundTags map[string]bool) (string, error) {
	switch key {
	case "outbounds":
		raw = ctx.dnsFailClosed.healResolversInSection(raw, "outbounds")
		raw = ctx.dnsServers.healNodeResolversInSection(raw, "outbounds")
		raw = adaptSectionForTarget("outbounds", raw, ctx.Target)
		// Висячие ссылки и кольца уже вычищены sanitizeOutboundGraph
		// (buildOrderedSections) — по всему графу разом, а не по одной секции.
		gen := cacheOutboundsAsStrings(ctx.Cache)
		return BuildOutboundsSection(raw, gen, ctx.ForPreview, ctx.Stats)
	case "endpoints":
		raw = ctx.dnsFailClosed.healResolversInSection(raw, "endpoints")
		raw = ctx.dnsServers.healNodeResolversInSection(raw, "endpoints")
		raw = adaptSectionForTarget("endpoints", raw, ctx.Target)
		genEP := cacheEndpointsAsStrings(ctx.Cache)
		return BuildEndpointsSection(raw, genEP, ctx.ForPreview, ctx.Stats)
	case "dns":
		formatted, _, err := buildDNSSection(ctx, raw, finalOutboundTags)
		return formatted, err
	case "route":
		merged, err := MergeRouteSection(raw, ctx.Route)
		if err != nil {
			return "", err
		}
		// SPEC 053: append preset-ref fragments (rule_set + routing rule).
		var ruleNames []string
		var ruleGroups []int
		merged, ruleNames, ruleGroups, err = mergePresetsIntoRouteNamed(merged, ctx.Preset)
		if err != nil {
			return "", err
		}
		// Висячие ссылки маршрута (как в L×Box, задача 784; решение
		// владельца 02.12.2026). Skip в preview (finalOutboundTags=nil) —
		// наследие 0c3dce5 / P8, cache может быть неполный.
		// SPEC 205: правило на узел подписки или на сервер папки с
		// тёзкой снимается («узлы
		// подписки под запретом»), запись rule_target_not_root.
		if !ctx.ForPreview {
			var notRoot []TargetNotRoot
			merged, ruleNames, ruleGroups, notRoot = dropRouteTargetsNotRoot(merged, ruleNames, ruleGroups, containerNodeTags(ctx.Cache))
			if ctx.routeLosses != nil {
				ctx.routeLosses.notRoot = append(ctx.routeLosses.notRoot, notRoot...)
			}
		}
		if !ctx.ForPreview && len(finalOutboundTags) > 0 {
			if merged, err = healRouteFinal(&ctx, merged, finalOutboundTags); err != nil {
				return "", err
			}
			cleaned, warnings, dropped, cerr := CleanDanglingOutboundsInRouteRules(merged, withTags(finalOutboundTags, ctx.laterTags), DanglingRuleOptions{
				Names:         ruleNames,
				Groups:        ruleGroups,
				DroppedGroups: ctx.routeLosses.droppedGroupSet(),
				Final:         extractRouteFinal(merged),
			})
			if cerr != nil {
				debuglog.WarnLog("build: dangling outbound cleanup failed: %v", cerr)
			} else {
				for _, w := range warnings {
					debuglog.WarnLog("build: %s", w)
				}
				merged = cleaned
				ctx.routeLosses.noteRules(dropped)
			}
		}
		// SPEC 129 Н10: `route.default_domain_resolver` на DNS-сервер, выпавший
		// второй линией, — замена (без резолвера ядро не стартует).
		merged = ctx.dnsFailClosed.healResolversInSection(merged, "route")
		merged = ctx.dnsServers.healRouteResolver(merged)
		merged = adaptSectionForTarget("route", merged, ctx.Target)
		merged, _ = nodeflow.AdaptRuleSetsForCore(merged, ctx.allOutbounds, targetCoreVersion(ctx.Target))
		return FormatSectionJSON(merged, 2)
	default:
		formatted, err := FormatSectionJSON(raw, 2)
		if err != nil {
			// Если форматирование упало — fallback на raw, как делал legacy.
			return string(raw), nil
		}
		return formatted, nil
	}
}

// allOutboundsOf — исходящие и endpoint'ы шаблона и собранных узлов.
func allOutboundsOf(cfg map[string]json.RawMessage, cache *ParsedCache) []json.RawMessage {
	var out, list []json.RawMessage
	for _, key := range []string{"outbounds", "endpoints"} {
		list = nil
		if json.Unmarshal(cfg[key], &list) == nil {
			out = append(out, list...)
		}
	}
	if cache != nil {
		out = append(append(out, cache.Outbounds...), cache.Endpoints...)
	}
	return out
}

// passThroughSection — секция шаблона без своего обработчика в buildSection.
func passThroughSection(key string) bool {
	switch key {
	case "outbounds", "endpoints", "dns", "route":
		return false
	}
	return true
}

// emptyJSONObject — raw есть `{}`.
func emptyJSONObject(raw json.RawMessage) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(raw, &m) == nil && m != nil && len(m) == 0
}

// extractRouteFinal — достаёт route.final из merged route JSON.
// Используется как fallback в CleanDanglingOutboundsInRouteRules: dangling
// outbound rule подменяется на route.final (если сам route.final валидный).
// Пустая строка → fallback недоступен → cleanup drop'нет rule.
func extractRouteFinal(routeRaw json.RawMessage) string {
	if len(routeRaw) == 0 {
		return ""
	}
	var route map[string]interface{}
	if err := json.Unmarshal(routeRaw, &route); err != nil {
		return ""
	}
	if final, ok := route["final"].(string); ok {
		return final
	}
	return ""
}

// cacheOutboundsAsStrings конвертит []json.RawMessage cache в []string,
// который ожидает BuildOutboundsSection. Нормализует форматирование:
// outbounds в кэше хранятся compact (одна строка на entry), как у wizard
// `model.GeneratedOutbounds`. nil cache → nil []string.
func cacheOutboundsAsStrings(c *ParsedCache) []string {
	if c == nil || len(c.Outbounds) == 0 {
		return nil
	}
	return normalizeCacheEntries(c.Outbounds, true)
}

// cacheEndpointsAsStrings — аналогично для endpoints, но pretty-printed
// (multi-line c 2-space indent) — соответствует legacy
// `wizard.model.GeneratedEndpoints` формату для wireguard'ов.
func cacheEndpointsAsStrings(c *ParsedCache) []string {
	if c == nil || len(c.Endpoints) == 0 {
		return nil
	}
	return normalizeCacheEntries(c.Endpoints, false)
}

// normalizeCacheEntries приводит entries к ожидаемому форматированию:
//   - compact=true → одна строка на entry (json.Compact);
//   - compact=false → pretty-printed multi-line с IndentBase отступом.
//
// Cache-entries хранятся как clean JSON — без `\t`-префикса или дополнительной
// indent'ации (это была quirk legacy `GenerateNodeJSON`-генератора). Indent
// добавляется уже в `BuildOutboundsSection`/`BuildEndpointsSection` при
// формировании финальной секции.
func normalizeCacheEntries(entries []json.RawMessage, compact bool) []string {
	out := make([]string, 0, len(entries))
	for _, raw := range entries {
		if compact {
			b := &bytes.Buffer{}
			if err := json.Compact(b, raw); err != nil {
				out = append(out, string(raw))
				continue
			}
			out = append(out, b.String())
		} else {
			b := &bytes.Buffer{}
			if err := json.Indent(b, raw, "", IndentBase); err != nil {
				out = append(out, string(raw))
				continue
			}
			out = append(out, b.String())
		}
	}
	return out
}

// splitEntryComment отделяет ведущие `// comment`-строки cache-entry от её
// JSON-тела (legacy GenerateNodeJSON кладёт имя ноды комментарием перед
// объектом). Возвращает (prefix с trailing \n, jsonPart).
func splitEntryComment(entry string) (prefix, jsonPart string) {
	rest := entry
	for {
		trimmed := strings.TrimLeft(rest, " \t\r\n")
		if !strings.HasPrefix(trimmed, "//") {
			return entry[:len(entry)-len(rest)], rest
		}
		nl := strings.IndexByte(rest, '\n')
		if nl < 0 {
			return entry, ""
		}
		rest = rest[nl+1:]
	}
}

// CollectPresetNodes — узлы конфига для раскрытия for_each_node* (LxBox §578) в
// порядке секций шаблона: тег, тело и поля записи (D-134). Выключенные узлы и
// снятые гейтами в кэш не попадают — и сюда тоже. Экспортирована для
// визарда: превью и строки пресетов строят список этой же функцией
// (SPEC 145 §7).
func CollectPresetNodes(c *ParsedCache, order []string) []template.PresetNode {
	if c == nil {
		return nil
	}
	var out []template.PresetNode
	add := func(entries []json.RawMessage) {
		for _, e := range entries {
			_, jsonPart := splitEntryComment(string(e))
			dec := json.NewDecoder(strings.NewReader(jsonPart))
			dec.UseNumber()
			var body map[string]interface{}
			if err := dec.Decode(&body); err != nil || body == nil {
				continue
			}
			tag, _ := body["tag"].(string)
			if tag == "" {
				continue
			}
			out = append(out, template.PresetNode{Tag: tag, Body: body, Record: c.RecordFlags[tag]})
		}
	}
	endpointsFirst := false
	for _, k := range order {
		if k == "endpoints" {
			endpointsFirst = true
			break
		}
		if k == "outbounds" {
			break
		}
	}
	if endpointsFirst {
		add(c.Endpoints)
		add(c.Outbounds)
	} else {
		add(c.Outbounds)
		add(c.Endpoints)
	}
	template.MemoizeNodeScopes(out)
	return out
}

func withTags(tags, more map[string]bool) map[string]bool {
	if len(more) == 0 {
		return tags
	}
	out := make(map[string]bool, len(tags)+len(more))
	for t, ok := range tags {
		out[t] = ok
	}
	for t := range more {
		out[t] = true
	}
	return out
}

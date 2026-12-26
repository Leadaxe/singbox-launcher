// Package build — File resolve_dns.go (SPEC 056-R-N follow-up).
//
// Единый resolver DNS section: pure func которая берёт state+template+vars
// и возвращает структурированное представление «что есть в DNS». Используется
// и build pipeline'ом (для эмита config.json::dns), и UI render'ом
// (для отображения DNS tab).
//
// Принципы:
//   - Memory == disk == emit. Что показывается в UI — то и эмитится в config
//     (с учётом Active && Enabled).
//   - Consumption-filter мёртв (см. SPEC 056-R-N follow-up): все bundled
//     DNS-серверы preset'а включены в результат; юзер управляет per-server
//     чекбоксом.
//   - evalIf/substitute живут в одном месте — никакого дублирования в UI vs build.
//
// См. SPECS/056-R-C-DNS_SCHEMA_REDESIGN/RESOLVE_REFACTOR_PLAN.md.
package build

import (
	"encoding/json"
	"strings"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
)

// DNSSource — discriminator происхождения DNS entry.
//
// Каждая ResolvedDNSServer entry знает откуда она пришла — это нужно UI для
// kind-aware рендера (lock для template/preset, edit/del для user) и для
// сохранения/чтения state (DNSV6.Servers[kind=...]).
type DNSSource string

const (
	// DNSSourceTemplate — template.dns_options.servers[] (единый список DNS-серверов).
	// `required: true` маркирует mandatory entries (locked в UI, всегда эмитятся).
	// Остальные — toggleable через state.DNS.Servers[kind=template, tag].Enabled.
	DNSSourceTemplate DNSSource = "template"

	// DNSSourcePreset — template.presets[X].dns_servers[Y] (bundled от preset'а).
	// Юзер toggle'ит enabled per-server; тело берётся из template + applied
	// preset vars.
	DNSSourcePreset DNSSource = "preset"

	// DNSSourceUser — state.DNS.Servers[kind=user] (genuinely user-added).
	// Полное тело в state. Юзер edit/delete.
	DNSSourceUser DNSSource = "user"

	// DNSSourceRule — DNS-зеркало собственного правила маршрута
	// (rules[].dns, TEMPLATE_LANG §6.11): выводится сборкой, в state.DNS не
	// хранится. Name — имя правила.
	DNSSourceRule DNSSource = "rule"
)

// ResolvedDNSServer — одна entry финального DNS-server list'а.
//
// Содержит всё что нужно UI render'у и build emit'у: тело sing-box-valid,
// metadata о происхождении, статусы Active/Enabled/Locked.
type ResolvedDNSServer struct {
	// Tag — финальный sing-box tag (с preset prefix для kind=preset).
	// Используется как ключ в config.dns.servers[].tag.
	Tag string

	// LocalTag — tag без preset prefix (для UI display "yandex_doh" вместо
	// "russian:yandex_doh"). Для kind=template/user совпадает с Tag.
	LocalTag string

	// Body — готовое sing-box DNS-server тело: {type, server, server_port,
	// tls, detour, ...}. После substitute @var и strip wizard-only полей
	// (description/enabled/title/if/if_or/...). Готов для прямого эмита.
	Body map[string]interface{}

	// Source — откуда entry пришла (для kind-aware UI и debug).
	Source DNSSource

	// PresetID — id preset'а (только для Source=preset). Пуст иначе.
	PresetID string

	// PresetLabel — UI label preset'а (только для Source=preset).
	PresetLabel string

	// Active — true если entry прошла if/if_or фильтрацию. Если false —
	// в config НЕ эмитится; UI показывает greyed с tooltip InactiveReason.
	Active bool

	// Enabled — юзерский toggle (state.DNS.Servers[i].Enabled).
	// Для Source=core всегда true (нельзя toggle). Для Source=template/preset/user —
	// читается из state с дефолтом true (template имеет default_enabled).
	Enabled bool

	// Locked — true для Source=core (template.config.dns.servers) — нельзя
	// toggle/edit/del. UI рисует greyed checkbox без edit/del кнопок.
	Locked bool

	// InactiveReason — для UI tooltip когда Active=false. Формат:
	// "if=use_dns_override" (значит var use_dns_override=false), либо
	// "if_or=ipv4_enabled,ipv6_enabled" (ни одна из vars не true).
	// Пусто если Active=true.
	InactiveReason string
}

// ResolvedDNSRule — одна entry финального DNS-rule list'а.
//
// Аналог ResolvedDNSServer для dns rules. Только preset/user sources
// (template/core не имеют отдельных rules — те живут в template.config.dns.rules
// и эмитятся as-is).
type ResolvedDNSRule struct {
	// Body — готовое sing-box DNS-rule тело: {server, rule_set, domain_*,
	// ip_cidr, ...}. После substitute @var и rewrite rule_set refs (preset
	// prefix).
	Body map[string]interface{}

	// Source — только preset|user для rules.
	Source DNSSource

	// PresetID/Label — только для Source=preset.
	PresetID    string
	PresetLabel string

	// Name — только для Source=user: необязательное имя правила из
	// состояния (owner предупреждения о выпавшем правиле, SPEC 153).
	Name string

	// Active — прошёл if/if_or.
	Active bool

	// Enabled — юзерский toggle.
	Enabled bool

	// InactiveReason — UI tooltip когда !Active.
	InactiveReason string
}

// ResolvedDNS — результат ResolveDNS(): полное представление DNS section
// для UI render'а или build emit'а.
type ResolvedDNS struct {
	// Servers — все DNS-серверы в порядке: core → template → preset → user.
	// UI рендерит все; build эмитит где Active && Enabled.
	Servers []ResolvedDNSServer

	// Rules — все DNS-rules в порядке: preset → user.
	Rules []ResolvedDNSRule

	// Scalars (читаются из state.Vars[dns_*] с fallback на template).
	// Пусто если в state нет override и в template нет default.
	Strategy string
	Final    string
	// SPEC: IndependentCache УДАЛЕНО — deprecated в sing-box 1.14.0.
	DefaultDomainResolver string

	// Warnings — предупреждения подстановки тел серверов и DNS-правил пресетов
	// с кодами реестра (SPEC 143): сборка кладёт их в отчёт видом
	// template_degraded. Порядок и дубли не нормированы — их снимает сборка.
	Warnings []template.TemplateWarning
}

// ── Implementation ─────────────────────────────────────────────────

// ResolveDNS — единая точка резолва DNS section. Pure func: без I/O,
// без shared state, idempotent.
//
// Аргументы:
//   - state — v6 state (Rules + DNS, обязателен; nil → пустой результат)
//   - td    — TemplateData (presets, dns_options library)
//   - templateVars — глобальные template vars (state.Vars карта) для template-level
//     if/if_or (опционально — сейчас template DNS не использует if/if_or)
//
// Возвращает структурированный ResolvedDNS с meta-данными (Source/Active/
// Enabled/Locked/InactiveReason) для каждой entry.
//
// SPEC unify: больше нет отдельной CORE секции — `local_dns_resolver` /
// `direct_dns_resolver` живут в `template.dns_options.servers[]` с
// `required: true` маркером. Locked entries попадают в результат с
// Source=template + Locked=true; Enabled всегда true.
func ResolveDNS(state *corestate.State, td *template.TemplateData, templateVars map[string]string, target template.TargetSpec) ResolvedDNS {
	var out ResolvedDNS
	if td == nil {
		return out
	}

	// TEMPLATE LIBRARY: каталог — template.dns_options.servers[] (SPEC 173,
	// D-139). Сервер каталога эмитится, только если в списке состояния есть
	// его запись kind=template: нет записи — пользователь его удалил.
	// Required entries → Locked=true, эмитятся всегда (запись создаёт посев).
	// Порядок — каталога: у ядра серверы адресуются тегом, а список вкладки
	// DNS держит тот же порядок. Состояние без посева (TemplateCatalog nil:
	// до SPEC 173 или мимо ApplyRecordVars) — прежнее правило «нет записи =
	// умолчание шаблона», иначе такой путь молча терял бы серверы.
	for _, raw := range templateDNSLibraryFromTemplate(td) {
		tag := tagFromBody(raw)
		if tag == "" {
			continue
		}
		defaultEnabled := bodyEnabled(raw, true)
		required := bodyRequired(raw)
		if !required && state != nil && state.DNS.TemplateCatalog != nil && state.DNS.FindTemplateServer(tag) < 0 {
			continue
		}
		var enabled bool
		if required {
			enabled = true
		} else {
			enabled = stateTemplateEnabled(state, tag, defaultEnabled)
		}
		// SPEC 109/129: тело template-сервера может содержать `@переменные` —
		// записи, пришедшие во вложенной форме, объявляют собственные vars
		// (канал, адрес провайдера, профиль). Объявления — у сервера
		// (td.DNSServerVars), значения — в его записи состояния; без
		// подстановки `"detour": "@outbound"` доедет до ядра строкой, и
		// конфиг будет отвергнут.
		body, warns := substituteTemplateDNSServer(stripDNSWizardOnlyFields(raw),
			td.DNSServerVars[tag], stateTemplateVars(state, tag), td, templateVars, target)
		out.Warnings = append(out.Warnings, warns...)
		// Гейт после Dropped-каскада (SPEC 143 Т3): сервер без адреса ядро
		// отвергнет вместе со всем конфигом — он не эмитится, а отчёт
		// говорит почему (только у включённого: выключенный не эмитится и так).
		active, reason := true, ""
		if dnsServerMissingAddress(body) {
			active, reason = false, "no server address after substitution"
			if enabled {
				out.Warnings = append(out.Warnings, fragmentDropped(tag, fragmentKindDNSServer, "server").templateWarning())
			}
		}
		out.Servers = append(out.Servers, ResolvedDNSServer{
			Tag:            tag,
			LocalTag:       tag,
			Body:           body,
			Source:         DNSSourceTemplate,
			Active:         active,
			Enabled:        enabled,
			Locked:         required,
			InactiveReason: reason,
		})
	}

	// 3. PRESETS: bundled DNS-серверы + buffered dns_rule от активных preset-ref'ов.
	//
	// SPEC 062: DNS rules emit happens in state.DNS.Rules slice order (Pass 4
	// below), not in template/preset iteration order. So here we ONLY emit
	// servers inline and stash the resolved preset dns_rule into a lookup
	// map keyed by preset ID. Pass 4 then dispatches between map (preset)
	// and state.DNS.Rules.Body (user) according to the user's drag order.
	presetByID := make(map[string]*template.Preset, len(td.Presets))
	for i := range td.Presets {
		presetByID[td.Presets[i].ID] = &td.Presets[i]
	}
	// presetDNSRulesByID: preset.ID → ordered list of resolved preset dns rules
	// (SPEC 085.1: a preset may bundle >1 DNS rule — e.g. FakeIP's HTTPS/SVCB
	// block + A/AAAA→fakeip — behind ONE state.DNS.Rules toggle). Populated in
	// Pass 3b; consumed in Pass 4 when state.DNS.Rules has a matching kind=preset
	// entry, emitting all bundled rules in order for that single slot.
	presetDNSRulesByID := make(map[string][]ResolvedDNSRule)
	if state != nil {
		for _, rule := range state.Rules {
			if rule.Kind != corestate.RuleKindPreset || !rule.Enabled || rule.Ref == "" {
				continue
			}
			p := presetByID[rule.Ref]
			if p == nil {
				continue
			}
			body, err := rule.DecodeBody()
			if err != nil {
				continue
			}
			pb := body.(*corestate.PresetBody)
			presetVars := buildPresetVarsMap(p, pb.Vars, target)
			// Тело сервера видит и глобали шаблона (SPEC 143 Т2), как тела
			// правил в ExpandPresetWithGlobals; локальная переменная сильнее.
			serverVars := make(map[string]string, len(presetVars)+len(templateVars))
			for k, v := range templateVars {
				serverVars[k] = v
			}
			for _, v := range p.Vars {
				delete(serverVars, v.Name)
			}
			for k, v := range presetVars {
				serverVars[k] = v
			}

			// 3a. DNS servers — все bundled, без consumption-фильтра.
			for i := range p.DNSServers {
				ds := &p.DNSServers[i]
				if ds.Tag == "" {
					continue
				}
				active, reason := evalIfWithReason(ds.If, ds.IfOr, presetVars)
				// Полный гейт сервера (#enable вместе с if/if_or) — на тех же
				// переменных, что и у тел пресета в ExpandPresetWithGlobals:
				// глобали шаблона плюс локальные. Сервер, снятый автором через
				// `#enable: ["@use_dns_override"]`, в конфиг не попадает.
				gated := template.NormalizeGate(ds.EnableRaw(), ds.If, ds.IfOr).SatisfiedVars(serverVars, target)
				if active && !gated {
					active, reason = false, "enable="+gateVarNames(ds.EnableRaw())
				}
				bodyMap, warns := substitutePresetDNSServer(ds, p.Vars, td.Vars, serverVars, target)
				ref := p.ID + ":" + ds.Tag
				bodyMap["tag"] = ref
				enabled := statePresetServerEnabled(state, ref, true)
				if active && enabled {
					out.Warnings = append(out.Warnings, warns...)
				}
				// Гейт после Dropped-каскада (SPEC 143 Т3) — как у шаблонных.
				// Сервер, снятый своим #enable, — выбор автора шаблона, а не
				// деградация: отчёту о нём сказать нечего.
				if active && dnsServerMissingAddress(bodyMap) {
					active, reason = false, "no server address after substitution"
					if enabled && gated {
						out.Warnings = append(out.Warnings, fragmentDropped(p.ID, fragmentKindDNSServer, "server").templateWarning())
					}
				}
				out.Servers = append(out.Servers, ResolvedDNSServer{
					Tag:            ref,
					LocalTag:       ds.Tag,
					Body:           stripDNSWizardOnlyFields(bodyMap),
					Source:         DNSSourcePreset,
					PresetID:       p.ID,
					PresetLabel:    p.DisplayLabel(),
					Active:         active,
					Enabled:        enabled,
					InactiveReason: reason,
				})
			}

			// 3a'. SPEC 166: серверы пресета с for_each_node — по одному набору на
			// узел, теги без пространства пресета (`<тег узла>-dns`).
			if p.ForEachNode != nil {
				frags, ws, ok := ExpandPresetForNodes(p, pb.Vars, templateVars, td.Vars, target, td.PresetNodes)
				if ok && frags != nil {
					for _, w := range ws {
						if w.Params["kind"] == fragmentKindDNSServer {
							out.Warnings = append(out.Warnings, w.templateWarning())
						}
					}
					for _, body := range frags.DNSServers {
						tag, _ := body["tag"].(string)
						out.Servers = append(out.Servers, ResolvedDNSServer{
							Tag:         tag,
							LocalTag:    tag,
							Body:        stripDNSWizardOnlyFields(body),
							Source:      DNSSourcePreset,
							PresetID:    p.ID,
							PresetLabel: p.DisplayLabel(),
							Active:      true,
							Enabled:     statePresetServerEnabled(state, tag, true),
						})
					}
				}
			}

			// 3b. dns rules (один или несколько на preset, SPEC 085.1) —
			// буферизуем список в карту; порядок эмиссии решается в Pass 4 по
			// state.DNS.Rules (один toggle Ref=<id> покрывает весь список).
			if p.PresetHasDNSRule() {
				bodies, warns := substitutePresetDNSRules(p, presetVars, target, templateVars, td.Vars, td.PresetNodes)
				if statePresetRuleEnabled(state, p.ID, true) {
					out.Warnings = append(out.Warnings, warns...)
				}
				if len(bodies) == 0 {
					continue
				}
				enabled := statePresetRuleEnabled(state, p.ID, true)
				resolved := make([]ResolvedDNSRule, 0, len(bodies))
				for _, body := range bodies {
					// Per-rule `if` was already resolved inside ExpandPresetForNodes (gated
					// rules are dropped); a rule that survived is Active. Its own
					// if-reason no longer applies, so Active=true.
					resolved = append(resolved, ResolvedDNSRule{
						Body:        body,
						Source:      DNSSourcePreset,
						PresetID:    p.ID,
						PresetLabel: p.DisplayLabel(),
						Active:      true,
						Enabled:     enabled,
					})
				}
				presetDNSRulesByID[p.ID] = resolved
			}
		}
	}

	// 4. USER + ordered dispatch.
	// 4a — DNS user servers (порядок здесь не важен — sing-box матчит servers
	//      по tag, а не позиционно). Эмитятся как есть.
	// 4b — DNS rules в порядке state.DNS.Rules slice. SPEC 062 даёт юзеру
	//      контроль над приоритетом (sing-box first-match wins): сюда мы
	//      эмитим preset и user правила в том же порядке, в котором они лежат
	//      в state.DNS.Rules. Активный пресет, у которого kind=preset entry
	//      в state ещё нет (legacy state до SPEC 062; сборка до первого
	//      сохранения визардом — в том числе после lateSeededRules), получает
	//      слот той же синхронизацией, что и сохранение, — на КОПИИ списка
	//      (state не мутируется, memory == disk): место — по оси маршрутных
	//      правил (SPEC 171, D-135), а не хвост, иначе поздний дефолт
	//      `tunnel-ingress` вставал после `A/AAAA → fakeip`.
	if state != nil {
		for i := range state.DNS.Servers {
			srv := &state.DNS.Servers[i]
			if srv.Kind != corestate.DNSServerKindUser {
				continue
			}
			body := make(map[string]interface{}, len(srv.Body)+1)
			for k, v := range srv.Body {
				body[k] = v
			}
			if _, has := body["tag"]; !has && srv.Tag != "" {
				body["tag"] = srv.Tag
			}
			out.Servers = append(out.Servers, ResolvedDNSServer{
				Tag:      srv.Tag,
				LocalTag: srv.Tag,
				Body:     stripDNSWizardOnlyFields(body),
				Source:   DNSSourceUser,
				Active:   true,
				Enabled:  srv.Enabled,
			})
		}

		synced := corestate.DNSOptions{Rules: append([]corestate.DNSRule(nil), state.DNS.Rules...)}
		corestate.SyncDNSOptionsWithActivePresets(state.Rules, &synced, template.PresetLiteMap(td.Presets))
		for i := range synced.Rules {
			r := &synced.Rules[i]
			switch r.Kind {
			case corestate.DNSRuleKindPreset:
				prList, ok := presetDNSRulesByID[r.Ref]
				if !ok {
					continue // preset disabled / missing — skip silently
				}
				// One state.DNS.Rules slot expands to all bundled preset rules
				// (SPEC 085.1), emitted in order. The state entry may override
				// the preset's default `Enabled` (user toggled the slot off);
				// merge by AND so either side can disable the whole set.
				for _, pr := range prList {
					pr.Enabled = pr.Enabled && r.Enabled
					out.Rules = append(out.Rules, pr)
				}
			case corestate.DNSRuleKindUser:
				body := make(map[string]interface{}, len(r.Body))
				for k, v := range r.Body {
					body[k] = v
				}
				out.Rules = append(out.Rules, ResolvedDNSRule{
					Body:    body,
					Source:  DNSSourceUser,
					Name:    r.Name,
					Active:  true,
					Enabled: r.Enabled,
				})
			}
		}
	}

	// 5. Scalars. state.Vars[dns_*] перебивает template default.
	scalars := ResolveDNSScalars(state, templateVars)
	out.Strategy, out.Final, out.DefaultDomainResolver = scalars.Strategy, scalars.Final, scalars.DefaultDomainResolver

	return out
}

// ResolveDNSScalars — скаляры секции DNS, с которыми собирается конфиг:
// значения переменных templateVars, а без переменной — поле секции.
// SPEC: dns_independent_cache УДАЛЕНО (sing-box 1.14 deprecation).
func ResolveDNSScalars(state *corestate.State, templateVars map[string]string) DNSScalars {
	strategy, strategySet := templateVars[varDNSStrategy]
	out := DNSScalars{
		Strategy:              strategy,
		Final:                 templateVars[varDNSFinal],
		DefaultDomainResolver: templateVars[varDNSDefaultDomainResolver],
	}
	if state == nil {
		return out
	}
	// An explicit "" is the user's "not set" (SPEC 210): the duplicate
	// is read only when the variable is absent.
	if !strategySet && out.Strategy == "" {
		out.Strategy = state.DNS.Strategy
	}
	if out.Final == "" {
		out.Final = state.DNS.Final
	}
	if out.DefaultDomainResolver == "" {
		out.DefaultDomainResolver = state.DNS.DefaultDomainResolver
	}
	return out
}

// ── Helpers ────────────────────────────────────────────────────────

// templateDNSLibraryFromTemplate — template.dns_options.servers[] (библиотека).
func templateDNSLibraryFromTemplate(td *template.TemplateData) []map[string]interface{} {
	if td == nil || len(td.DNSOptionsRaw) == 0 {
		return nil
	}
	var dnsOpt struct {
		Servers []map[string]interface{} `json:"servers"`
	}
	if err := json.Unmarshal(td.DNSOptionsRaw, &dnsOpt); err != nil {
		return nil
	}
	return dnsOpt.Servers
}

// tagFromBody — извлекает tag из DNS-server body map.
func tagFromBody(body map[string]interface{}) string {
	t, _ := body["tag"].(string)
	return t
}

// bodyRequired — true если в template body выставлен флаг required.
func bodyRequired(body map[string]interface{}) bool {
	if v, has := body["required"]; has {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// bodyEnabled — читает enabled/default_enabled из template body, fallback default.
func bodyEnabled(body map[string]interface{}, fallback bool) bool {
	if v, has := body["default_enabled"]; has {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	if v, has := body["enabled"]; has {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return fallback
}

// stateTemplateEnabled — читает enabled override для kind=template entry в state.
// Если state нет или entry нет — возвращает default.
func stateTemplateEnabled(state *corestate.State, tag string, defaultEnabled bool) bool {
	if state == nil {
		return defaultEnabled
	}
	for _, s := range state.DNS.Servers {
		if s.Kind == corestate.DNSServerKindTemplate && s.Tag == tag {
			return s.Enabled
		}
	}
	return defaultEnabled
}

// stateTemplateVars — значения переменных kind=template записи (SPEC 129).
// Записи нет — nil: все переменные сервера следуют шаблону.
func stateTemplateVars(state *corestate.State, tag string) map[string]string {
	if state == nil {
		return nil
	}
	for _, s := range state.DNS.Servers {
		if s.Kind == corestate.DNSServerKindTemplate && s.Tag == tag {
			return s.Vars
		}
	}
	return nil
}

// statePresetServerEnabled — читает enabled для kind=preset entry в state.
// Если state нет или entry нет — возвращает default (true).
func statePresetServerEnabled(state *corestate.State, ref string, defaultEnabled bool) bool {
	if state == nil {
		return defaultEnabled
	}
	for _, s := range state.DNS.Servers {
		if s.Kind == corestate.DNSServerKindPreset && s.Ref == ref {
			return s.Enabled
		}
	}
	return defaultEnabled
}

// statePresetRuleEnabled — readонй для kind=preset rule entry.
func statePresetRuleEnabled(state *corestate.State, ref string, defaultEnabled bool) bool {
	if state == nil {
		return defaultEnabled
	}
	for _, r := range state.DNS.Rules {
		if r.Kind == corestate.DNSRuleKindPreset && r.Ref == ref {
			return r.Enabled
		}
	}
	return defaultEnabled
}

// buildPresetVarsMap — строит vars map для preset из preset.Vars defaults +
// user-overrides (state.Rules[].Body.Vars). Применяет if/if_or каскад (как
// ExpandPresetForNodes).
func buildPresetVarsMap(p *template.Preset, userVars map[string]string, target template.TargetSpec) map[string]string {
	varsMap := make(map[string]string, len(p.Vars))
	for _, v := range p.Vars {
		if userVal, ok := userVars[v.Name]; ok && userVal != "" {
			varsMap[v.Name] = userVal
		} else {
			varsMap[v.Name] = v.Default
		}
	}
	activeVars := filterActiveVars(p.Vars, varsMap, target)
	for name := range varsMap {
		if !activeVars[name] {
			delete(varsMap, name)
		}
	}
	return varsMap
}

// substitutePresetDNSServer — конвертит PresetDNSServer struct в map с
// applied substitute. Возвращает чистый sing-box-valid body и предупреждения
// обходчика. globalDecls — объявления шаблона (SPEC 143 Т2), varsMap —
// значения пресета поверх глобалей.
func substitutePresetDNSServer(ds *template.PresetDNSServer, presetVars []template.PresetVar, globalDecls []template.TemplateVar, varsMap map[string]string, target template.TargetSpec) (map[string]interface{}, []template.TemplateWarning) {
	body := map[string]interface{}{
		"tag":  ds.Tag,
		"type": ds.Type,
	}
	if ds.Server != "" {
		body["server"] = ds.Server
	}
	if ds.ServerPort != 0 {
		body["server_port"] = ds.ServerPort
	}
	if ds.Path != "" {
		body["path"] = ds.Path
	}
	if ds.Detour != "" {
		body["detour"] = ds.Detour
	}
	if ds.Description != "" {
		body["description"] = ds.Description
	}
	if ds.TLS != nil {
		body["tls"] = ds.TLS
	}
	// FakeIP (SPEC 085): CIDR ranges for type:"fakeip". Passed through as-is.
	if ds.Inet4Range != "" {
		body["inet4_range"] = ds.Inet4Range
	}
	if ds.Inet6Range != "" {
		body["inet6_range"] = ds.Inet6Range
	}
	// SPEC 143: канонический обходчик — объявленное имя без значения
	// выбрасывает ключ, сервер без адреса снимает гейт у вызывающего.
	substituted, warns, ok := substitutePresetBody(body, presetVars, globalDecls, varsMap, target, nil)
	if !ok {
		return body, nil
	}
	out, _ := substituted.(map[string]interface{})
	if out == nil {
		return body, warns
	}
	// detour=direct-out → strip (sing-box резолвит без forwarding).
	if det, ok := out["detour"].(string); ok && det == "direct-out" {
		delete(out, "detour")
	}
	return out, warns
}

// substituteTemplateDNSServer подставляет переменные в тело DNS-сервера из
// `dns_options.servers` (SPEC 129 §4.1).
//
// Имя, объявленное сервером (decls): значение из `vars` его записи → умолчание
// объявления для цели → «не задано», и тогда ключ с этим плейсхолдером
// выпадает (у LxBox `null` → ключа нет): такое имя не кладётся в resolved, и
// канонический обходчик даёт Dropped (§5.1). Имя, не объявленное сервером, —
// переменная шаблона со значением из templateVars (расширение лаунчера;
// необъявленное ни там, ни там валидатор шаблона не пропускает, Н11).
// Тот же обходчик, что у главного конфига и пресетов (SPEC 143) — второй
// реализацией подстановки эти ветки разъехались бы на первой же правке
// языка шаблонов.
func substituteTemplateDNSServer(
	body map[string]interface{},
	decls []template.TemplateVar,
	record map[string]string,
	td *template.TemplateData,
	templateVars map[string]string,
	target template.TargetSpec,
) (map[string]interface{}, []template.TemplateWarning) {
	if body == nil || td == nil {
		return body, nil
	}
	scope, resolved := template.ResolveDNSServerVars(decls, record, td.Vars, templateVars, target)
	if len(scope) == 0 {
		return body, nil
	}
	// Переменная сервера без значения и без умолчания — «не задано»: имя
	// объявлено, значения нет, ключ выпадает Dropped-каскадом.
	for _, d := range decls {
		r, ok := resolved[d.Name]
		if ok && strings.TrimSpace(r.Scalar) == "" && len(r.List) == 0 {
			delete(resolved, d.Name)
		}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return body, nil
	}
	substituted, warns, err := template.SubstituteVarsInJSONCanonWarnings(raw, scope, resolved, target)
	if err != nil {
		debuglog.WarnLog("resolve_dns: substitution in the DNS server body failed: %v", err)
		return body, nil
	}
	var out map[string]interface{}
	if err := json.Unmarshal(substituted, &out); err != nil || out == nil {
		return body, warns
	}
	// detour=direct-out → strip: ядро резолвит без forwarding, и явный
	// detour на прямой канал ему не нужен (зеркало пресетной ветки).
	if det, ok := out["detour"].(string); ok && det == "direct-out" {
		delete(out, "detour")
	}
	return out, warns
}

// substitutePresetDNSRules — резолвит ВСЕ DNS-правила пресета (singular DNSRule
// + plural DNSRules, SPEC 085.1) через ExpandPresetForNodes, в порядке эмиссии. Пустой
// список, если у пресета нет активных DNS-правил. Второй возврат —
// предупреждения раскрытия с кодами реестра (для отчёта сборки).
func substitutePresetDNSRules(p *template.Preset, varsMap map[string]string, target template.TargetSpec, globalVars map[string]string, globalDecls []template.TemplateVar, nodes []template.PresetNode) ([]map[string]interface{}, []template.TemplateWarning) {
	if p == nil {
		return nil, nil
	}
	frags, warns, ok := ExpandPresetForNodes(p, varsMap, globalVars, globalDecls, target, nodes)
	if !ok || frags == nil {
		return nil, nil
	}
	// Только предупреждения DNS-правил: остальные фрагменты пресета отчитывает
	// маршрутная сторона (ResolveRouteTagged), дубль в отчёте не нужен.
	var dnsWarns []template.TemplateWarning
	for _, w := range warns {
		if w.Params["kind"] == fragmentKindDNSRule {
			if tw, ok := w.TemplateWarning(); ok {
				dnsWarns = append(dnsWarns, tw)
			}
		}
	}
	out := make([]map[string]interface{}, 0, 1+len(frags.DNSRules))
	if frags.DNSRule != nil {
		out = append(out, cloneDNSRuleMap(frags.DNSRule))
	}
	for _, r := range frags.DNSRules {
		out = append(out, cloneDNSRuleMap(r))
	}
	return out, dnsWarns
}

func cloneDNSRuleMap(src map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// evalIfWithReason — то же что evalIf, но возвращает причину отказа для UI tooltip.
// Single source of truth: template.EvalIfWithReason (shared with the UI).
func evalIfWithReason(ifList, ifOrList []string, varsMap map[string]string) (bool, string) {
	return template.EvalIfWithReason(ifList, ifOrList, varsMap)
}

// gateVarNames — имена переменных из bare-формы `#enable` для InactiveReason
// («enable=use_dns_override»); у объектных предикатов имён нет, тогда «#enable».
func gateVarNames(enableRaw interface{}) string {
	list, ok := enableRaw.([]interface{})
	if !ok {
		return "#enable"
	}
	names := make([]string, 0, len(list))
	for _, it := range list {
		if s, ok := it.(string); ok && strings.HasPrefix(s, "@") {
			names = append(names, s[1:])
		}
	}
	if len(names) == 0 {
		return "#enable"
	}
	return strings.Join(names, ",")
}

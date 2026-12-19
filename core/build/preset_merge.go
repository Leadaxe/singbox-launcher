// Package build — see route_merge.go for legacy merge of CustomRules.
//
// File preset_merge.go (SPEC 053) — дополнительный pass поверх MergeRouteSection,
// который append'ит fragments от active preset-ref правил в уже-смержанную
// route-секцию. Не трогает legacy путь — старые CustomRules продолжают идти
// через MergeRouteSection как раньше.
//
// Также подключает state.dns.template_servers overrides + bundled DNS-серверы
// от active presets в финальный dns.servers/dns.rules.
//
// Активируется когда state.Rules содержит хотя бы один preset-ref. Пустой
// список → noop (state.json остаётся в v5, поведение неизменно).
package build

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
)

// convertPresetRuleSetRemoteToLocal — резолвит remote rule_set из preset'а в
// type=local с path к скачанному файлу.
//
// Логика:
//   - Если type != "remote" → пробрасываем как есть (inline остаётся inline).
//   - Если type == "remote" + url — генерим content-addressed tag через
//     services.SRSTagFromURL, проверяем bin/rule-sets/<tag>.srs.
//   - Файл скачан → эмитим {tag (с preset-prefix), type:local, format, path}.
//   - Файла нет → возвращаем skip=true (caller пропустит и dangling-ref
//     cleanup уберёт ссылку из rule.rule_set).
//
// preset-prefix tag (`<preset_id>:<local_tag>`) уже задан в ExpandPreset и
// сохраняется — мы только меняем type/path/strip url.
// resourceDir (SPEC 063) — каталог ресурсов УДАЛЁННОЙ машины. Когда задан,
// в path уезжает он: конфиг исполняет ядро на той стороне, где пути лаунчера
// не существует. Наличие файла при этом проверяется У НАС — его туда зальёт
// Deploy.
func convertPresetRuleSetRemoteToLocal(rs map[string]interface{}, dataDir paths.DataDir, resourceDir, srsLocalDir string) (map[string]interface{}, bool) {
	typ, _ := rs["type"].(string)
	if typ != "remote" {
		return rs, false
	}
	url, _ := rs["url"].(string)
	if url == "" || dataDir == "" {
		return rs, true // skip — нет данных для resolve
	}
	contentTag := srsTagFromURLLocal(url)
	if contentTag == "" {
		return rs, true
	}
	// path — куда посмотрит ЯДРО (на машине-исполнителе);
	// checkPath — где файл лежит У НАС, его наличие и проверяем.
	path := platform.GetRuleSetPath(dataDir, contentTag)
	checkPath := path
	if resourceDir != "" {
		path = resourceDir + "/" + ResourceNameForSRS(contentTag)
		checkPath = srsLocalDir + "/" + ResourceNameForSRS(contentTag)
	}
	if _, err := os.Stat(checkPath); err != nil {
		return rs, true // файл не скачан → skip
	}
	// Mutate copy: type=local, добавить path, удалить url/download_detour/update_interval.
	out := make(map[string]interface{}, len(rs))
	for k, v := range rs {
		switch k {
		case "url", "download_detour", "update_interval":
			// drop — это remote-specific поля
		case "type":
			out[k] = "local"
		default:
			out[k] = v
		}
	}
	out["path"] = path
	if _, has := out["format"]; !has {
		out["format"] = srstag.FormatFromRef(url)
	}
	return out, false
}

// cleanDanglingRuleSetInRule — для rule с `rule_set` ссылкой удаляет имена
// которых нет в emittedTags. Висячее имя рядом с живыми просто убирается:
// список наборов сужается, правило остаётся.
//
// Используется когда remote rule_set не скачан и пропущен — соответствующая
// ссылка в rule.rule_set должна исчезнуть, чтобы sing-box не упал на unknown tag.
//
// Если висячими оказались ВСЕ ссылки, правило отбрасывается целиком (nil) и
// второй результат — true, что бы в нём ни осталось (SPEC 153, TEMPLATE_LANG
// §5.1): соседние поля (`network`, `port`) сужением до набора не являются, и
// `{"rule_set": "games", "network": ["tcp", "udp"]}` без набора ловило бы
// весь TCP/UDP. Вызывающий сообщает о выпадении кодом
// template_fragment_dropped.
func cleanDanglingRuleSetInRule(rule map[string]interface{}, emittedTags map[string]bool) (map[string]interface{}, bool) {
	if rule == nil {
		return nil, false
	}
	out := make(map[string]interface{}, len(rule))
	for k, v := range rule {
		out[k] = v
	}
	if pruneSubRuleSetRefs(out, emittedTags) {
		return nil, true
	}
	ref, ok := out["rule_set"]
	if !ok {
		return out, false // нет rule_set → ничего убирать
	}
	switch v := ref.(type) {
	case string:
		if !emittedTags[v] {
			return nil, true
		}
	case []interface{}:
		kept := make([]interface{}, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok && emittedTags[s] {
				kept = append(kept, s)
			}
		}
		if len(kept) == 0 {
			if len(v) > 0 {
				return nil, true
			}
			delete(out, "rule_set")
		} else {
			out["rule_set"] = kept
		}
	}
	// Если после очистки rule остался только outbound/action (без rule_set
	// и без других match-полей) — rule пустой, не эмитим.
	hasMatchFields := false
	for k := range out {
		switch k {
		case "outbound", "action", "method", "if", "if_or":
			continue
		}
		// Директивы движка шаблонов (SPEC 107) match-полями не являются.
		// Иначе правило, у которого от условий остался только `#enable`,
		// считалось бы содержательным и уезжало в конфиг пустым.
		if len(k) > 0 && k[0] == '#' {
			continue
		}
		hasMatchFields = true
	}
	if !hasMatchFields {
		return nil, false
	}
	return out, false
}

// pruneSubRuleSetRefs чистит висячие ссылки rule_set в под-правилах
// логического правила (контракт 1.1.107): имя рядом с живыми убирается, а
// под-правило, у которого висячими оказались ВСЕ ссылки, снимает всё правило
// (true) — снятое условие под-правила расширило бы совпадение так же, как у
// правила верхнего уровня. Под-правила переписываются копиями: тело правила
// приходит из общего результата раскрытия.
func pruneSubRuleSetRefs(out map[string]interface{}, validTags map[string]bool) bool {
	subs, ok := out[logicalSubRulesKey].([]interface{})
	if !ok {
		return false
	}
	cleaned := make([]interface{}, 0, len(subs))
	for _, sub := range subs {
		sm, ok := sub.(map[string]interface{})
		if !ok {
			cleaned = append(cleaned, sub)
			continue
		}
		c := make(map[string]interface{}, len(sm))
		for k, v := range sm {
			c[k] = v
		}
		if pruneSubRuleSetRefs(c, validTags) {
			return true
		}
		switch v := c["rule_set"].(type) {
		case string:
			if v != "" && !validTags[v] {
				return true
			}
		case []interface{}:
			kept := make([]interface{}, 0, len(v))
			for _, x := range v {
				if s, ok := x.(string); ok && validTags[s] {
					kept = append(kept, s)
				}
			}
			if len(kept) == 0 {
				if len(v) > 0 {
					return true
				}
				delete(c, "rule_set")
			} else {
				c["rule_set"] = kept
			}
		}
		cleaned = append(cleaned, c)
	}
	out[logicalSubRulesKey] = cleaned
	return false
}

// hasRuleSetRef — правило или одно из его под-правил ссылается на rule_set.
func hasRuleSetRef(m map[string]interface{}) bool {
	if _, has := m["rule_set"]; has {
		return true
	}
	subs, _ := m[logicalSubRulesKey].([]interface{})
	for _, sub := range subs {
		if sm, ok := sub.(map[string]interface{}); ok && hasRuleSetRef(sm) {
			return true
		}
	}
	return false
}

// SRSTagFromURL — content-addressed SRS tag, shared with the configurator UI
// via internal/srstag.TagFromURL (single source of truth — the downloader, this
// build resolver and the UI must agree on bin/rule-sets/<tag>.srs or the rule
// silently drops as "remote .srs not cached"). Used by core/build + core
// (orphan GC via collectAllStageRuleSetTags).
func SRSTagFromURL(urlStr string) string { return srsTagFromURLLocal(urlStr) }

func srsTagFromURLLocal(urlStr string) string { return srstag.TagFromURL(urlStr) }

// PresetMergeContext — input для MergePresetsIntoRoute/DNS.
type PresetMergeContext struct {
	Presets []template.Preset
	Rules   []state.Rule
	DNS     state.DNSOptions
	// SrsCachedPaths — ссылка набора своего правила → путь к скачанному файлу
	// (CollectSrsCachedPaths). Ключ — сама ссылка: копия привязана к ней, а не
	// к правилу и номеру в его списке (SPEC 188).
	SrsCachedPaths map[string]string

	// DataDir — для резолва local SRS paths (kind=srs / preset remote rule_set).
	DataDir paths.DataDir

	// TemplateDNSDefaults — раскрытые dns_defaults.servers[] из template.
	// Используется для materialization template-серверов с применением
	// effective_enabled (от state.dns_options.servers[kind=template]).
	TemplateDNSDefaults []TemplateDNSServer

	// Target (SPEC 097) — платформа и роль целевой машины для #if внутри
	// пресетов. Zero value нормализуется в «эта машина, local».
	Target template.TargetSpec

	// GlobalVars (SPEC 106, G3) — глобальные переменные шаблона, доступные
	// телу пресета для имён, которых он не объявил у себя. Настройка со
	// вкладки Settings (@tun, @resolve_strategy) не должна дублироваться в
	// каждом пресете. nil — глобалей нет, поведение прежнее. Это СОХРАНЁННЫЕ
	// значения; тело пресета видит их через globalVarValues — вместе с
	// дефолтами шаблона для имён, которых в состоянии нет.
	GlobalVars map[string]string

	// TemplateVars (SPEC 109) — ОБЪЯВЛЕНИЯ переменных шаблона. GlobalVars
	// выше несёт только значения, а подстановка в теле DNS-сервера и пресета
	// требует объявлений: из них берутся тип и дефолт для имён, которых
	// пользователь не трогал. Без них `@tun` уехал бы в конфиг строкой, и
	// ядро отвергло бы его целиком. Объявления переменных шаблонных
	// DNS-серверов — отдельно, DNSServerVars ниже (SPEC 129).
	TemplateVars []template.TemplateVar

	// DNSServerVars (SPEC 129) — объявления переменных шаблонных DNS-серверов
	// по тегу (TemplateData.DNSServerVars). Значения — в записях DNS выше
	// (`DNS.Servers[kind=template].Vars`); без объявлений `@outbound` в теле
	// сервера разрешить нечем, и тело уехало бы неподставленным.
	DNSServerVars map[string][]template.TemplateVar

	// EmittedRuleSetTags (SPEC 118, Р-DNS-2) — теги, реально попадающие в
	// `route.rule_set` финального конфига. Заполняется ОДИН раз до обхода
	// секций (`CollectEmittedRouteRuleSetTags`), потому что секция dns
	// собирается раньше route и своими силами этого множества не знает.
	//
	// nil — вырожденный режим для вызывающих, которым route-секция
	// недоступна (превью отдельной секции, юнит-тесты merge'а): множество
	// считается тут же, но БЕЗ вклада шаблонной route-секции и легаси-пути.
	// Это ОСЛАБЛЕННЫЙ режим — он ещё может снять живую ссылку на
	// шаблонный тег; боевой путь обязан передавать поле.
	EmittedRuleSetTags map[string]bool

	// TemplateRouteRuleSetTags (SPEC 188, TEMPLATE_LANG §6.13) — теги
	// route.rule_set шаблона: заняты до раздачи тегов наборам правил и
	// считаются выпущенными при проверке рукописных rule_set. Заполняет
	// BuildConfig из route-секции шаблона; MergePresetsIntoRoute и
	// CollectEmittedRouteRuleSetTags при nil берут их из своего routeRaw.
	// nil у вызова без route-секции — теги без шаблона, проверки висячих
	// рукописных ссылок нет.
	TemplateRouteRuleSetTags []string

	// FinalOutboundTags (SPEC 185) — итоговое множество тегов выходов, по
	// которому проверяется download_detour набора в режиме remote. nil —
	// проверки нет (превью). Заполняется там же, где EmittedRuleSetTags.
	FinalOutboundTags map[string]bool

	// templateWarnings — накопитель предупреждений раскрытия пресетов и
	// DNS-серверов (SPEC 143): заполняет BuildConfig, пишут MergePresetsInto*.
	// nil — вызывающий отчёт не собирает, предупреждения остаются в логе.
	templateWarnings *[]template.TemplateWarning

	// fastFail — строка sniff пресета Traffic Processing получает
	// `tcp_lookahead` (fast_fail.go). Ставит сборка.
	fastFail bool

	// PresetNodes — узлы конфига для for_each_node* (LxBox §578): финальные теги,
	// тела и поля записи (D-134). Заполняет BuildConfig после граф-санитайзера —
	// состав узлов окончателен. nil — пресеты с for_each_node* пусты.
	PresetNodes []template.PresetNode
}

// noteTemplateWarnings дописывает предупреждения в накопитель сборки.
func (c PresetMergeContext) noteTemplateWarnings(ws []template.TemplateWarning) {
	if c.templateWarnings == nil || len(ws) == 0 {
		return
	}
	*c.templateWarnings = append(*c.templateWarnings, ws...)
}

// globalVarValues — глобальные переменные для тела пресета: сохранённые
// значения плюс дефолты шаблона для имён, которых в состоянии нет.
//
// Правило то же, по которому собираются секции конфига (inbounds —
// template.ResolveTemplateVarsFor): иначе у состояния без `tun` inbounds
// строились по дефолту шаблона, а sniff и resolve считали `@tun` неизвестной
// и получали `inbound: []` (template.VarValuesFor).
func (c PresetMergeContext) globalVarValues() map[string]string {
	return template.VarValuesFor(c.TemplateVars, c.GlobalVars, nil, c.Target)
}

// hasNonSortablePreset — есть ли в шаблоне неотчуждаемый пресет, который
// обязан присутствовать в конфиге независимо от состояния (SPEC 106, D-050).
func hasNonSortablePreset(presets []template.Preset) bool {
	for i := range presets {
		if !presets[i].IsSortable() {
			return true
		}
	}
	return false
}

// MergePresetsIntoRoute — единый emit-путь route через ResolveRoute()
// (SPEC 056-R-N follow-up). Симметрично MergePresetsIntoDNS.
//
// Алгоритм: ResolveRoute → filter Enabled (Active всегда true для inline/srs;
// для preset уже отфильтровано ExpandPreset через if/if_or) → merge с уже
// эмитнутыми из template (dedup по tag).
//
// Skipped rule_sets (remote .srs не cached) пропускаются; dangling rule_set
// refs в routing rule уже очищены resolver'ом через cleanDanglingRuleSetInRule.
func MergePresetsIntoRoute(routeRaw json.RawMessage, ctx PresetMergeContext) (json.RawMessage, error) {
	out, _, _, err := mergePresetsIntoRouteNamed(routeRaw, ctx)
	return out, err
}

// mergePresetsIntoRouteNamed — MergePresetsIntoRoute плюс имена правил по
// позиции в итоговом route.rules[]: имя записи inline/srs, подпись (или id)
// пресета; правила шаблона и legacy-проекции — пустая строка. Имена нужны
// записи `rule_target_missing` (контракт 1.1.194): снятое правило
// называется так, как пользователь видит его в списке Rules. groups — по той
// же позиции: номер группы у части правила из нескольких частей (контракт
// 1.1.215), иначе 0; части одной группы снимаются только вместе.
func mergePresetsIntoRouteNamed(routeRaw json.RawMessage, ctx PresetMergeContext) (json.RawMessage, []string, []int, error) {
	// SPEC 106: пустой список правил больше не повод выйти сразу — в шаблоне
	// могут быть неотчуждаемые пресеты, которые обязан вернуть re-seed
	// (D-050). Выходим, только если и правил нет, и сеять нечего.
	if !hasAnyV6Rule(ctx.Rules) && !hasNonSortablePreset(ctx.Presets) {
		return routeRaw, nil, nil, nil
	}

	var route map[string]interface{}
	if err := json.Unmarshal(routeRaw, &route); err != nil {
		return nil, nil, nil, fmt.Errorf("preset merge: parse route: %w", err)
	}

	rules, _ := route["rules"].([]interface{})
	ruleSets, _ := route["rule_set"].([]interface{})

	st := &state.State{Rules: ctx.Rules, DNS: ctx.DNS}
	tdVal := template.TemplateData{Presets: ctx.Presets, Vars: ctx.TemplateVars, PresetNodes: ctx.PresetNodes}
	templateTags := ctx.TemplateRouteRuleSetTags
	if templateTags == nil {
		templateTags = templateRouteRuleSetTagsFromRaw(route)
	}
	resolved := ResolveRouteTagged(st, &tdVal, ctx.DataDir, ctx.SrsCachedPaths, ctx.Target, ctx.globalVarValues(), ctx.FinalOutboundTags, templateTags)
	ctx.noteTemplateWarnings(resolved.Warnings)

	// Dedup по tag (template уже мог эмитить rule_sets).
	emittedTags := make(map[string]bool)
	for _, rs := range ruleSets {
		if m, ok := rs.(map[string]interface{}); ok {
			if tag, ok := m["tag"].(string); ok {
				emittedTags[tag] = true
			}
		}
	}

	// Emit rule_sets: skip Skipped и ВЫКЛЮЧЕННЫЕ, dedup.
	//
	// Выключенное правило не эмитит своё routing-правило (ниже по Enabled),
	// значит на его rule_set никто не ссылается — а требование к файлу
	// остаётся. На машине, где .srs нет, ядро падает с «open …: no such file
	// or directory»: так выключенные пресеты ломали конфиг для роутера.
	for _, rs := range resolved.RuleSets {
		if rs.Skipped || !rs.Enabled {
			continue
		}
		if emittedTags[rs.Tag] {
			continue
		}
		ruleSets = append(ruleSets, rs.Body)
		emittedTags[rs.Tag] = true
	}

	// Emit rules: Active && Enabled. (Active=true для inline/srs always;
	// для preset — уже отфильтрован в ResolveRoute.)
	//
	// SPEC 106: правила с номером НИЖЕ пользовательской зоны — системные
	// якоря (traffic-processing = 0). Они обязаны идти ПЕРЕД теми, что пришли
	// из шаблона: sniff должен отработать до матчинга роутинга, иначе домен не
	// извлечён. Простой append оставлял бы их в хвосте — там от них нет толку.
	var head []interface{}
	var headNames []string
	var headGroups []int
	names := make([]string, len(rules)) // правила шаблона — без имени
	groups := make([]int, len(rules))
	for _, r := range resolved.Rules {
		if !r.Active || !r.Enabled {
			continue
		}
		name := resolvedRouteRuleName(r)
		if ctx.fastFail {
			r.Body = markSniffLine(r)
		}
		if r.Num < state.UserRuleNumStart {
			head = append(head, r.Body)
			headNames = append(headNames, name)
			headGroups = append(headGroups, r.group)
			continue
		}
		rules = append(rules, r.Body)
		names = append(names, name)
		groups = append(groups, r.group)
	}
	if len(head) > 0 {
		rules = append(head, rules...)
		names = append(headNames, names...)
		groups = append(headGroups, groups...)
	}

	if len(rules) > 0 {
		route["rules"] = rules
	}
	if len(ruleSets) > 0 {
		route["rule_set"] = ruleSets
	}

	out, err := json.MarshalIndent(route, "", "  ")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("preset merge: marshal route: %w", err)
	}
	return out, names, groups, nil
}

// resolvedRouteRuleName — имя правила для пользователя: имя записи
// inline/srs, у пресета — подпись, иначе id.
func resolvedRouteRuleName(r ResolvedRouteRule) string {
	for _, s := range []string{r.Name, r.PresetLabel, r.PresetID} {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

// MergePresetsIntoDNS — единый emit-путь DNS через ResolveDNS() (SPEC 056-R-N
// follow-up).
//
// Алгоритм: ResolveDNS → filter (Active && Enabled) → strip wizard fields →
// merge с уже эмитнутыми из template (dedup по tag).
//
// Если ResolveDNS вернёт пустой результат И в template dns nothing — noop.
//
// Dangling rule_set refs в dns rules (kind=user и пресетных, SPEC 153)
// чистятся через cleanDanglingDNSRule.
func MergePresetsIntoDNS(dnsRaw json.RawMessage, ctx PresetMergeContext) (json.RawMessage, error) {
	// ResolveDNS — единая точка резолва. Принимает state-like контекст
	// (RulesV6 + DNS), строит ResolvedDNS на лету.
	st := &state.State{Rules: ctx.Rules, DNS: ctx.DNS}
	tdVal := templateLikeFromCtx(ctx)
	// GlobalVars, а не nil (SPEC 109): третий параметр — ЗНАЧЕНИЯ переменных.
	// С nil подстановка в теле DNS-сервера всегда брала бы дефолт шаблона, и
	// выбор пользователя (адрес провайдера, канал, профиль) молча терялся бы
	// на каждой сборке.
	resolved := ResolveDNS(st, &tdVal, ctx.globalVarValues(), ctx.Target)
	ctx.noteTemplateWarnings(resolved.Warnings)

	// DNS-зеркала собственных правил (SPEC 172, TEMPLATE_LANG §6.11). Сервер,
	// на который ссылается выпускаемое зеркало, эмитится и выключенным.
	mirrors := ruleDNSMirrorsForMerge(ctx)
	mirrorServers := ruleDNSMirrorServers(mirrors)

	if len(resolved.Servers) == 0 && len(resolved.Rules) == 0 && !hasAnyV6Rule(ctx.Rules) {
		return dnsRaw, nil
	}

	var dns map[string]interface{}
	if len(dnsRaw) > 0 {
		_ = json.Unmarshal(dnsRaw, &dns)
	}
	if dns == nil {
		dns = make(map[string]interface{})
	}

	servers, _ := dns["servers"].([]interface{})
	dnsRules, _ := dns["rules"].([]interface{})

	// Dedup по tag (template уже эмитнул local_dns_resolver/direct_dns_resolver).
	emittedTags := make(map[string]bool)
	for _, s := range servers {
		if m, ok := s.(map[string]interface{}); ok {
			if tag, ok := m["tag"].(string); ok {
				emittedTags[tag] = true
			}
		}
	}

	// Emit servers: Active && Enabled, skip Source=Core (уже в template).
	for _, srv := range resolved.Servers {
		if !srv.Active || (!srv.Enabled && !mirrorServers[srv.Tag]) {
			continue
		}
		// (SPEC unify: больше нет CORE источника — required entries имеют
		// Source=template + Locked=true; они эмитятся как и любые template.)
		if srv.Tag != "" && emittedTags[srv.Tag] {
			continue
		}
		servers = append(servers, srv.Body)
		if srv.Tag != "" {
			emittedTags[srv.Tag] = true
		}
	}

	// Зеркала встают среди DNS-правил по оси (§6.11). Зеркало на сервер,
	// которого в конфиге нет (удалён), не выпускается — с предупреждением:
	// ниже repairDanglingDNSRefs снял бы его молча.
	var mirrorRules []ResolvedDNSRule
	var mirrorNums []int
	var mirrorDropped []template.TemplateWarning
	for _, m := range mirrors {
		if m.BlockHTTPS != nil {
			mirrorRules = append(mirrorRules, ResolvedDNSRule{Body: m.BlockHTTPS, Source: DNSSourceRule, Name: m.Name, Active: true, Enabled: true})
			mirrorNums = append(mirrorNums, m.Num)
		}
		for _, body := range m.Fixed {
			mirrorRules = append(mirrorRules, ResolvedDNSRule{Body: body, Source: DNSSourceRule, Name: m.Name, Active: true, Enabled: true})
			mirrorNums = append(mirrorNums, m.Num)
		}
		if m.ForceIPv4 != nil {
			mirrorRules = append(mirrorRules, ResolvedDNSRule{Body: m.ForceIPv4, Source: DNSSourceRule, Name: m.Name, Active: true, Enabled: true})
			mirrorNums = append(mirrorNums, m.Num)
		}
		if m.Server == nil {
			continue
		}
		if !emittedTags[m.ServerTag] {
			mirrorDropped = append(mirrorDropped, fragmentDropped(m.Name, fragmentKindDNSRule, "server").templateWarning())
			continue
		}
		body := m.Server
		body["server"] = m.ServerTag
		mirrorRules = append(mirrorRules, ResolvedDNSRule{Body: body, Source: DNSSourceRule, Name: m.Name, Active: true, Enabled: true})
		mirrorNums = append(mirrorNums, m.Num)
	}
	ctx.noteTemplateWarnings(mirrorDropped)
	resolved.Rules = insertRuleDNSMirrors(resolved.Rules, mirrorRules, mirrorNums, state.PresetRuleNums(ctx.Rules))

	// Множество валидных rule_set-тегов для dangling-cleanup в DNS rules.
	// Боевой путь передаёт его готовым (посчитано по ВСЕМ источникам
	// route.rule_set до обхода секций). Без него — вырожденный режим: то же
	// перечисление, но без вклада шаблонной route-секции, которая тут
	// недоступна.
	emittedRuleSetTags := ctx.EmittedRuleSetTags
	if emittedRuleSetTags == nil {
		emittedRuleSetTags = CollectEmittedRouteRuleSetTags(nil, RouteConfig{}, ctx)
	}

	// Emit rules: Active && Enabled. Висячие ссылки rule_set чистятся у
	// правил обоих источников: набор пресета, чей .srs не скачан, из
	// route.rule_set выпадает (resolve_route.go), а его DNS-правило ссылалось
	// бы на неизвестный тег — ядро не стартует (SPEC 153).
	var dropped []template.TemplateWarning
	for _, dr := range resolved.Rules {
		if !dr.Active || !dr.Enabled {
			continue
		}
		// Правило пресета без rule_set едет как есть: его гейты уже прошли
		// при раскрытии (SPEC 152 — action-правило без условий законно).
		if dr.Source == DNSSourcePreset && !hasRuleSetRef(dr.Body) {
			dnsRules = append(dnsRules, dr.Body)
			continue
		}
		cleaned, lost := cleanDanglingDNSRule(dr.Body, emittedRuleSetTags)
		if lost {
			dropped = append(dropped, fragmentDropped(dnsRuleOwner(dr), fragmentKindDNSRule, "rule_set").templateWarning())
		}
		if cleaned == nil {
			continue
		}
		dnsRules = append(dnsRules, cleaned)
	}
	ctx.noteTemplateWarnings(dropped)

	// SPEC 109: состав DNS-группы чистится ПОСЛЕ сборки всего списка —
	// только здесь известно, что реально уехало в конфиг.
	//
	// Группа ссылается на участников по тегу, а участник попадает в конфиг
	// лишь когда включён (выключенный не эмитится вовсе) и когда его
	// объявил активный источник: `dns_shield` из шаблона перечисляет в том
	// числе `yandex_*`, а те живут в пресете `russian` и появляются только
	// с ним. Ссылка на неэмитнутый тег роняет ВЕСЬ конфиг —
	// "dependency[google_udp] not found for server[dns_shield]".
	servers = pruneDNSGroupMembers(servers)

	// Ссылки, которые прун мог сделать висячими, чинятся ЗДЕСЬ ЖЕ — по тому
	// же принципу «деградируй элемент, а не конфиг»: dns.final на удалённую
	// группу, правило с server-ссылкой в никуда и domain_resolver на
	// неэмитнутый тег — каждая из них роняет весь конфиг на `sing-box check`.
	dnsRules = repairDanglingDNSRefs(dns, servers, dnsRules)

	if len(servers) > 0 {
		dns["servers"] = servers
	}
	if len(dnsRules) > 0 {
		dns["rules"] = dnsRules
	}

	out, err := json.MarshalIndent(dns, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("preset merge dns: marshal: %w", err)
	}
	return out, nil
}

// templateLikeFromCtx — собирает временный TemplateData из PresetMergeContext
// для передачи в ResolveDNS. ctx содержит presets и (через TemplateDNSDefaults)
// раскрытые template DNS-серверы, но не config.dns.servers (core).
// Core минимум доступен через сам caller (он уже в dnsRaw).
func templateLikeFromCtx(ctx PresetMergeContext) template.TemplateData {
	// Восстанавливаем DNSOptionsRaw как JSON массив из ctx.TemplateDNSDefaults
	// (чтобы ResolveDNS мог пройтись по template library).
	var libRaw []map[string]interface{}
	for _, d := range ctx.TemplateDNSDefaults {
		libRaw = append(libRaw, d.Raw)
	}
	dnsOpt := map[string]interface{}{"servers": libRaw}
	raw, _ := json.Marshal(dnsOpt)
	td := template.TemplateData{
		Presets:       ctx.Presets,
		DNSOptionsRaw: raw,
		Vars:          ctx.TemplateVars,
		DNSServerVars: ctx.DNSServerVars,
		PresetNodes:   ctx.PresetNodes,
	}
	return td
}

// CollectEmittedRouteRuleSetTags — set тегов, которые РЕАЛЬНО окажутся в
// `route.rule_set` финального конфига.
//
// Зачем отдельная функция и почему она обязана быть полной. DNS-правило
// пользователя ссылается на rule_set по тегу; `cleanDanglingDNSRule` снимает
// ссылку, которой в конфиге нет (иначе ядро падает на
// `initialize DNS rule[N]: rule-set not found: <X>` — весь конфиг мёртв).
// Но «нет в конфиге» и «не найдено этой функцией» — разные вещи: если
// множество известных тегов неполно, чистка снимает ЖИВУЮ ссылку, и правило
// молча перестаёт ограничиваться своим набором — начинает матчить всё.
// Именно так терялся `rule_set: "ru-domains"` у DNS-правила (SPEC 118, §7,
// расхождение Р-DNS-2): множество строилось только по правилам
// `RuleKindPreset`, а `ru-domains` объявлен прямо в `route.rule_set`
// шаблона — ссылка живая, просто не увиденная.
//
// Поэтому источники здесь перечислены ровно те же, из которых складывается
// `route.rule_set` в `MergeRouteSection` + `MergePresetsIntoRoute`:
//
//  1. теги, уже стоящие в route-секции шаблона (`routeRaw`);
//  2. rule_set'ы легаси-пути `RouteConfig.Rules` (enabled);
//  3. всё, что эмитит резолвер правил состояния — ЛЮБОГО kind'а
//     (preset / srs / inline), кроме пропущенных (`Skipped`) и выключенных,
//     ровно по тем же условиям, что и `MergePresetsIntoRoute`.
//
// Новый вид правила, эмитящий rule_set, приходит сюда сам: источник —
// `ResolveRouteWithGlobals`, а не перечисление kind'ов.
//
// routeRaw — route-секция шаблона ДО merge'а (может быть пустой: тогда
// вклад (1) пуст). routeCfg — легаси-конфиг route-секции.
func CollectEmittedRouteRuleSetTags(routeRaw json.RawMessage, routeCfg RouteConfig, ctx PresetMergeContext) map[string]bool {
	tags := make(map[string]bool, 8)

	// (1) Теги из шаблонной route-секции.
	templateTags := ctx.TemplateRouteRuleSetTags
	if len(routeRaw) > 0 {
		var route map[string]interface{}
		if err := json.Unmarshal(routeRaw, &route); err == nil {
			fromRaw := templateRouteRuleSetTagsFromRaw(route)
			for _, t := range fromRaw {
				tags[t] = true
			}
			if templateTags == nil {
				templateTags = fromRaw
			}
		}
	}

	// (2) Легаси-путь MergeRouteSection: rule_set'ы включённых RouteRule.
	for _, r := range routeCfg.Rules {
		if !r.Enabled {
			continue
		}
		for _, rsRaw := range r.RuleSets {
			var rs map[string]interface{}
			if err := json.Unmarshal(rsRaw, &rs); err != nil {
				continue
			}
			if t, _ := rs["tag"].(string); t != "" {
				tags[t] = true
			}
		}
	}

	// (3) Единый резолв правил состояния — тот же вызов, что и в
	// MergePresetsIntoRoute, с теми же фильтрами эмиссии.
	st := &state.State{Rules: ctx.Rules, DNS: ctx.DNS}
	// PresetNodes — как в MergePresetsIntoRoute: наборы пресета for_each_node*
	// раскрываются по узлам, без них множество было бы неполным (SPEC 153).
	tdVal := template.TemplateData{Presets: ctx.Presets, Vars: ctx.TemplateVars, PresetNodes: ctx.PresetNodes}
	resolved := ResolveRouteTagged(st, &tdVal, ctx.DataDir, ctx.SrsCachedPaths, ctx.Target, ctx.globalVarValues(), ctx.FinalOutboundTags, templateTags)
	for _, rs := range resolved.RuleSets {
		if rs.Skipped || !rs.Enabled {
			continue
		}
		if rs.Tag != "" {
			tags[rs.Tag] = true
		}
	}

	return tags
}

// cleanDanglingDNSRule — для DNS rule entry: проверяет `rule_set` ссылки
// против validTags. Возвращает clean copy или nil (если rule станет пустым
// после очистки и его надо drop'нуть); второй результат — true, когда правило
// выпало из-за того, что висячими оказались ВСЕ его ссылки rule_set.
//
// Семантика (зеркало cleanDanglingRuleSetInRule для route):
//   - rule БЕЗ `rule_set` ссылки → keep (server-only rule валидно)
//   - `rule_set` string ∈ validTags → keep
//   - `rule_set` string ∉ validTags → drop entry целиком, lost
//   - `rule_set` массив → filter dangling; не осталось ни одной → drop
//     entry целиком, lost
//   - rule без match-источников → drop entry целиком
//
// Правило, потерявшее все наборы, выпадает, что бы в нём ни осталось (SPEC
// 153): `server` и соседние условия сужением до набора не являются, и
// `{"rule_set": "x", "server": "y"}` без набора `x` отправляло бы в `y` все
// запросы.
//
// Pure: новый map, оригинал не мутируется.
func cleanDanglingDNSRule(rule map[string]interface{}, validTags map[string]bool) (map[string]interface{}, bool) {
	if rule == nil {
		return nil, false
	}
	out := make(map[string]interface{}, len(rule))
	for k, v := range rule {
		out[k] = v
	}
	if pruneSubRuleSetRefs(out, validTags) {
		return nil, true
	}

	if ref, has := out["rule_set"]; has {
		switch v := ref.(type) {
		case string:
			if v != "" && !validTags[v] {
				return nil, true
			}
		case []interface{}:
			kept := make([]interface{}, 0, len(v))
			for _, x := range v {
				if s, ok := x.(string); ok && validTags[s] {
					kept = append(kept, s)
				}
			}
			if len(kept) == 0 {
				if len(v) > 0 {
					return nil, true
				}
				delete(out, "rule_set")
			} else {
				out["rule_set"] = kept
			}
		}
	}

	hasMatch := false
	for k := range out {
		switch k {
		case "server", "rule_set", "domain", "domain_suffix", "domain_keyword",
			"domain_regex", "ip_cidr", "source_ip_cidr", "port", "source_port",
			"network", "protocol", "inbound", "outbound", "process_name",
			"process_path", "process_path_regex", "rule_set_ip_cidr_match_source",
			"query_type", "client_subnet":
			hasMatch = true
		}
	}
	if !hasMatch {
		return nil, false
	}
	return out, false
}

// dnsRuleOwner — owner предупреждения о выпавшем DNS-правиле: id пресета,
// имя пользовательского правила или "dns_options" (раздел состояния, где
// лежат пользовательские DNS-правила), когда имени нет.
func dnsRuleOwner(dr ResolvedDNSRule) string {
	if dr.Source == DNSSourcePreset {
		return dr.PresetID
	}
	if dr.Name != "" {
		return dr.Name
	}
	return "dns_options"
}

// CollectSrsCachedPaths — карта «ссылка набора → абсолютный путь к скачанному
// .srs» для всех ссылок kind=srs правил в state.Rules.
//
// Ключ — сама ссылка (SPEC 188): копия набора привязана к ссылке, а не к паре
// «id правила + номер». Позиционная привязка в дереве условий не определена,
// а одинаковые имена правил (из бэкапа, из API) давали общий ключ. Ссылки
// правила — state.RuleRefs (обход дерева тела), тот же список, что берёт
// resolve_route.go: расхождение сделало бы правило «частично закэшированным»
// и молча выбросило бы его из конфига (ловушка 18).
//
// Имя файла выводится из ссылки через srsTagFromURLLocal (тот же алгоритм,
// что для preset SRS файлов — `<basename>-<sha256(url)[:8]>`). Единственный
// источник правды о filename'е во всех 3 местах: downloader → эта карта →
// orphan GC. Имя файла от правила не зависит: смена тегов и правка дерева
// не перекачивают копии (issue #77). Два правила на одну ссылку делят файл.
//
// resourceDir (SPEC 063) — каталог ресурсов УДАЛЁННОЙ машины
// (`<state_dir>/resources`). Когда задан, путь ведёт туда, а не в свой
// bin/rule-sets/: конфиг исполняет ядро НА ТОЙ СТОРОНЕ, и путь лаунчера там
// не существует — apply проходил, а ядро падало с «open …: no such file».
// Пусто = конфиг для этой машины, путь прежний.
func CollectSrsCachedPaths(rules []state.Rule, dataDir paths.DataDir, resourceDir string) map[string]string {
	if dataDir == "" || len(rules) == 0 {
		return nil
	}
	out := make(map[string]string, len(rules))
	for _, r := range rules {
		if r.Kind != state.RuleKindSrs {
			continue
		}
		for _, u := range state.RuleRefs(r) {
			if _, ok := out[u]; ok {
				continue
			}
			tag := srsTagFromURLLocal(u)
			if resourceDir != "" {
				out[u] = resourceDir + "/" + ResourceNameForSRS(tag)
			} else {
				out[u] = platform.GetRuleSetPath(dataDir, tag)
			}
		}
	}
	return out
}

// hasAnyV6Rule — true если в state.Rules есть хоть один enabled rule
// любого kind. Используется как trigger для preset merge path: если есть v6
// правила — берём их emit на себя, иначе noop (legacy путь через MergeRouteSection).
func hasAnyV6Rule(rules []state.Rule) bool {
	for _, r := range rules {
		if r.Enabled {
			return true
		}
	}
	return false
}

// repairDanglingDNSRefs чинит ссылки, оставшиеся висячими после чистки
// серверов: dns.final, server у правил, domain_resolver у серверов.
//
// Каждая такая ссылка фатальна для конфига целиком («dependency not found» /
// «dns server not found»), поэтому политика та же, что у пруна: выключить
// один элемент с warning, а не отдать ядру конфиг, который оно отвергнет.
//   - final → первый эмитнутый сервер (лучший доступный дефолт; совсем без
//     final ядро возьмёт свой, что менее предсказуемо), при пустом списке
//     ключ удаляется;
//   - правило с server-ссылкой в никуда — выбрасывается;
//   - domain_resolver на неэмитнутый тег — ключ удаляется (ядро использует
//     дефолтный резолвер).
func repairDanglingDNSRefs(dns map[string]interface{}, servers []interface{}, dnsRules []interface{}) []interface{} {
	present := make(map[string]bool, len(servers))
	firstTag := ""
	for _, raw := range servers {
		if m, ok := raw.(map[string]interface{}); ok {
			if tag, _ := m["tag"].(string); tag != "" {
				present[tag] = true
				if firstTag == "" {
					firstTag = tag
				}
			}
		}
	}

	if final, _ := dns["final"].(string); final != "" && !present[final] {
		if firstTag != "" {
			debuglog.WarnLog("dns: final %q did not reach the config — replaced with %q", final, firstTag)
			dns["final"] = firstTag
		} else {
			debuglog.WarnLog("dns: final %q did not reach the config and there are no servers — key removed", final)
			delete(dns, "final")
		}
	}

	for _, raw := range servers {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		if dr, _ := m["domain_resolver"].(string); dr != "" && !present[dr] {
			tag, _ := m["tag"].(string)
			debuglog.WarnLog("dns: server %q: domain_resolver %q did not reach the config — key removed (default resolver)", tag, dr)
			delete(m, "domain_resolver")
		}
	}

	kept := make([]interface{}, 0, len(dnsRules))
	for _, raw := range dnsRules {
		m, ok := raw.(map[string]interface{})
		if !ok {
			kept = append(kept, raw)
			continue
		}
		if srv, _ := m["server"].(string); srv != "" && !present[srv] {
			debuglog.WarnLog("dns: rule with server %q dropped — the server did not reach the config", srv)
			continue
		}
		kept = append(kept, m)
	}
	return kept
}

// pruneDNSGroupMembers убирает из состава групп участников, которых нет в
// итоговом списке серверов, и саму группу — если после этого она пуста.
//
// Группа ссылается на участников по тегу, а участник попадает в конфиг лишь
// когда включён (выключенный не эмитится вовсе) и когда его объявил активный
// источник: `dns_shield` из шаблона перечисляет в том числе `yandex_*`, а те
// живут в пресете `russian` и появляются только вместе с ним. Ссылка на
// неэмитнутый тег роняет ВЕСЬ конфиг:
// "dependency[google_udp] not found for server[dns_shield]".
//
// Не «оставить как есть и надеяться» и не «включить недостающих за
// пользователя»: первое роняет конфиг целиком, второе включило бы серверы,
// которых он не выбирал, — и трафик пошёл бы через них молча.
//
// Пустая группа удаляется: без участников она ничего не резолвит, а ядру
// нужна валидная ссылка.
func pruneDNSGroupMembers(servers []interface{}) []interface{} {
	return pruneDNSGroupMembersWarn(servers, debuglog.WarnLog)
}

// EmptiedDNSGroups — теги групп, которые сборка не выпустит, потому что в их
// составе не осталось ни одного сервера из servers (SPEC 212): тот же проход,
// что pruneDNSGroupMembers, без записи в журнал — для пометки на вкладке DNS.
// servers — серверы, которые попадают в конфиг, в emit-форме (нужны `tag`,
// `type`, у группы `servers`); список и тела не меняются.
func EmptiedDNSGroups(servers []map[string]interface{}) map[string]bool {
	list := make([]interface{}, 0, len(servers))
	for _, srv := range servers {
		c := make(map[string]interface{}, len(srv))
		for k, v := range srv {
			c[k] = v
		}
		list = append(list, c)
	}
	kept := map[string]bool{}
	for _, raw := range pruneDNSGroupMembersWarn(list, func(string, ...interface{}) {}) {
		if m, ok := raw.(map[string]interface{}); ok {
			if tag, _ := m["tag"].(string); tag != "" {
				kept[tag] = true
			}
		}
	}
	out := map[string]bool{}
	for _, srv := range servers {
		if tag, _ := srv["tag"].(string); tag != "" && srv["type"] == "group" && !kept[tag] {
			out[tag] = true
		}
	}
	return out
}

// pruneDNSGroupMembersWarn — проход pruneDNSGroupMembers; warn — куда писать
// предупреждения о выпавших участниках и снятых группах.
func pruneDNSGroupMembersWarn(servers []interface{}, warn func(format string, args ...interface{})) []interface{} {
	if len(servers) == 0 {
		return servers
	}
	// До фикспойнта, а не одним проходом: удаление опустевшей группы B само
	// делает висячей ссылку на неё из группы A (present строится по списку ДО
	// чистки) — «dependency[B] not found», тот самый отказ, от которого
	// функция защищает, на один уровень вложенности глубже. Каждая итерация
	// либо удаляет хотя бы одну группу, либо завершает цикл — терминируемость
	// гарантирована.
	for {
		present := make(map[string]bool, len(servers))
		for _, raw := range servers {
			if m, ok := raw.(map[string]interface{}); ok {
				if tag, _ := m["tag"].(string); tag != "" {
					present[tag] = true
				}
			}
		}

		removedGroup := false
		out := make([]interface{}, 0, len(servers))
		for _, raw := range servers {
			m, ok := raw.(map[string]interface{})
			if !ok || m["type"] != "group" {
				out = append(out, raw)
				continue
			}
			members, ok := m["servers"].([]interface{})
			if !ok {
				out = append(out, raw)
				continue
			}
			kept := make([]interface{}, 0, len(members))
			var dropped []string
			for _, mem := range members {
				tag, _ := mem.(string)
				if tag == "" || !present[tag] {
					if tag != "" {
						dropped = append(dropped, tag)
					}
					continue
				}
				kept = append(kept, mem)
			}
			groupTag, _ := m["tag"].(string)
			if len(dropped) > 0 {
				warn("dns: group %q: members %v did not reach the config (disabled or declared by an inactive preset) — excluded from the members",
					groupTag, dropped)
			}
			if len(kept) == 0 {
				warn("dns: group %q has no members left — not emitted", groupTag)
				removedGroup = true
				continue
			}
			m["servers"] = kept
			out = append(out, m)
		}
		servers = out
		if !removedGroup {
			pruneDNSGroupHosts(servers)
			return servers
		}
	}
}

// pruneDNSGroupHosts чистит ключ `hosts` групп (ядро 1.14.4-lx.26, SPEC 143
// ядра) после состава: правила ядра сверяются с уже очищенными `servers`.
//
// Тег остаётся, если сервер дошёл до конфига, у него тип hosts, тег не
// повторяется, не равен тегу самой группы и не стоит в её `servers`. Любое
// нарушение ядро отвергает при старте вместе со всем конфигом, поэтому
// выпавший тег снимается с предупреждением, а не уезжает в ядро. Пустой итог
// снимает ключ: у ядра `[]` и отсутствие ключа — одно и то же. Строку
// (Listable ядра) пишем списком. Контракт 1.1.144, сверено с LxBox §699.
func pruneDNSGroupHosts(servers []interface{}) {
	typeByTag := make(map[string]string, len(servers))
	for _, raw := range servers {
		if m, ok := raw.(map[string]interface{}); ok {
			if tag, _ := m["tag"].(string); tag != "" {
				typeByTag[tag], _ = m["type"].(string)
			}
		}
	}
	for _, raw := range servers {
		m, ok := raw.(map[string]interface{})
		if !ok || m["type"] != "group" {
			continue
		}
		hostsRaw, has := m["hosts"]
		if !has {
			continue
		}
		groupTag, _ := m["tag"].(string)
		members := map[string]bool{}
		if list, ok := m["servers"].([]interface{}); ok {
			for _, mem := range list {
				if tag, _ := mem.(string); tag != "" {
					members[tag] = true
				}
			}
		}
		seen := map[string]bool{}
		kept := make([]interface{}, 0)
		for _, tag := range state.DNSGroupHosts(hostsRaw) {
			typ, present := typeByTag[tag]
			reason := ""
			switch {
			case tag == groupTag:
				reason = "itself"
			case seen[tag]:
				reason = "duplicate"
			case !present:
				reason = "did not reach the config"
			case typ != "hosts":
				reason = "not hosts"
			case members[tag]:
				reason = "also a member"
			}
			if reason != "" {
				debuglog.WarnLog("dns: group %q: hosts %q dropped (%s)", groupTag, tag, reason)
				continue
			}
			seen[tag] = true
			kept = append(kept, tag)
		}
		if len(kept) == 0 {
			delete(m, "hosts")
			continue
		}
		m["hosts"] = kept
	}
}

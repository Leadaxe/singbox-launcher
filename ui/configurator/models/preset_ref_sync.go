// File preset_ref_sync.go — мосты UI model <-> core/state v6 (SPEC 053).
//
// Sync функции вызываются на Save (UI → state) и Load (state → UI). Это два
// независимых поля рядом со старыми CustomRules/DNSOptions:
//
//	UI model.PresetRefs            <-> state.Rules (kind=preset entries)
//	UI model.DNSTemplateOverrides  <-> state.DNS.TemplateServers
//
// Подход «параллельное хранилище» нужен пока UI Rules tab продолжает
// работать на legacy CustomRules для kind=inline/srs (без переписывания).
// Когда UI Phase 6 полностью переедет на v6 — sync можно упростить.
package models

import (
	"encoding/json"
	"sort"

	"singbox-launcher/core/state"
)

// EmitStateRulesWithoutOrder — эмиссия model → state.Rules без обхода слотов.
//
// Кладёт в state.Rules:
//   - preset-ref'ы из model.PresetRefs как kind=preset (сначала)
//   - inline/srs правила из model.CustomRules как kind=inline/srs (после)
//
// Fallback для случаев, когда RuleOrder не заполнен (нечасто): слотов нет, и
// обходить нечего. На ось это не влияет — номера едут из модели, и выход всё
// равно выпрямляется по ним (см. SortRulesByNum в конце). Основной путь —
// EmitStateRulesInAxisOrder (см. ниже).
func EmitStateRulesWithoutOrder(presetRefs []*PresetRefState, customRules []*RuleState) []state.Rule {
	out := make([]state.Rule, 0, len(presetRefs)+len(customRules))

	// 1. Preset-refs
	out = append(out, SyncPresetRefsToStateRules(presetRefs)...)

	// 2. Legacy custom rules → inline/srs
	for _, cr := range customRules {
		if cr == nil {
			continue
		}
		r := customRuleStateToV6Rule(cr)
		if r != nil {
			out = append(out, *r)
		}
	}

	// Тот же закон оси, что и у order-aware пути: конкатенация «сначала
	// пресеты, потом inline» — это файловый порядок, а он больше ничего не
	// значит. Без сортировки fallback выдал бы массив, противоречащий номерам.
	return state.SortRulesByNum(out)
}

// EmitStateRulesInAxisOrder — эмиссия model → state.Rules в порядке оси.
// Обходит slots в порядке RuleOrder, dispatch'ит по kind, эмитит state.Rule.
//
// Гарантирует что state.Rules имеет тот же порядок что UI Rules tab видит.
// Это критично для build pipeline (emit в правильном порядке) и round-trip
// load→save→load (порядок не теряется).
//
// SPEC 113-C §1: на выходе массив отсортирован по оси. Обход RuleOrder даёт
// осевой порядок сам по себе (SortRuleOrderByAxis держит слоты в нём), но
// закон «файл = ось» не может опираться на дисциплину вызывающих — модель
// может подать слоты в любом порядке, поэтому сортировка стоит на выходе.
func EmitStateRulesInAxisOrder(order []RuleSlot, presetRefs []*PresetRefState, customRules []*RuleState) []state.Rule {
	if len(order) == 0 {
		// Fallback: используем legacy concat если RuleOrder пуст.
		return EmitStateRulesWithoutOrder(presetRefs, customRules)
	}
	out := make([]state.Rule, 0, len(order))
	for _, slot := range order {
		switch slot.Kind {
		case SlotKindPresetRef:
			if slot.Index < 0 || slot.Index >= len(presetRefs) {
				continue
			}
			pr := presetRefs[slot.Index]
			if pr == nil || pr.Ref == "" {
				continue
			}
			out = append(out, presetStateRule(pr))
		case SlotKindCustom:
			if slot.Index < 0 || slot.Index >= len(customRules) {
				continue
			}
			cr := customRules[slot.Index]
			if cr == nil {
				continue
			}
			r := customRuleStateToV6Rule(cr)
			if r != nil {
				out = append(out, *r)
			}
		}
	}
	return state.SortRulesByNum(out)
}

// presetStateRule — запись пресета из UI-строки. Единственный писатель записи
// kind=preset в этом пакете: тело у пресета в v8 не хранится, переменные и
// номер оси лежат полями (SPEC 127 §0), и собирает их конструктор состояния.
func presetStateRule(pr *PresetRefState) state.Rule {
	r := state.NewPresetRule(pr.Ref, pr.Vars)
	r.Enabled = pr.Enabled
	r.Num = copyNum(pr.Num)
	r.SetRuleSetOptions(pr.SrsOptions)
	return r
}

// RuleOrderFromAxis — обратная конверсия: восстанавливает model.RuleOrder ПО
// ОСИ, чтобы UI после load увидел правила в том же порядке, что и при save.
//
// Имя говорит, откуда берётся порядок: не из позиций в state.Rules, а из
// номеров оси — слоты выкладываются по ним (см. ниже).
//
// SPEC 106: порядок задаёт ОСЬ (state.Rule.Num), а не позиция в слайсе —
// сортируем стабильно по номеру, позиция остаётся тай-брейком. Заодно номер
// раздаётся в модель (PresetRefState.Num / RuleState.Num), чтобы он
// пережил round-trip: без этого Save эмитил бы правила без номера и ось
// пере-размечалась бы при каждой загрузке (drag&drop «откатывался»).
//
// Параметры (presetRefs, customRules) должны быть уже заполнены (после
// SyncStateRulesToPresetRefs + restoreCustomRules) — функция строит slot'ы
// сопоставляя ref'ы / identity.
//
// Возвращает order. Если совпадения по ref/identity нет (e.g. legacy state v5
// без RulesV6), возвращает пустой list → caller должен сделать RebuildRuleOrder.
func RuleOrderFromAxis(rules []state.Rule, presetRefs []*PresetRefState, customRules []*RuleState) []RuleSlot {
	if len(rules) == 0 {
		return nil
	}
	prByRef := make(map[string]int, len(presetRefs))
	for i, pr := range presetRefs {
		if pr != nil {
			prByRef[pr.Ref] = i
		}
	}
	// Сортировка по оси — стабильная, чтобы правила с равными номерами
	// (исчерпанная пользовательская зона) сохранили взаимный порядок.
	sorted := state.SortRulesByNum(rules)

	crQueue := buildCustomRuleQueue(rules, customRules)

	out := make([]RuleSlot, 0, len(sorted))
	for _, r := range sorted {
		switch r.Kind {
		case state.RuleKindPreset:
			idx, ok := prByRef[r.Ref]
			if !ok {
				continue
			}
			out = append(out, RuleSlot{Kind: SlotKindPresetRef, Index: idx})
			if presetRefs[idx] != nil {
				presetRefs[idx].Num = copyNum(r.Num)
			}
		case state.RuleKindInline, state.RuleKindSrs:
			id := state.StableRuleID(r)
			q := crQueue[id]
			if len(q) == 0 {
				continue
			}
			idx := q[0]
			crQueue[id] = q[1:]
			out = append(out, RuleSlot{Kind: SlotKindCustom, Index: idx})
			if customRules[idx] != nil {
				customRules[idx].Num = copyNum(r.Num)
			}
		}
	}

	return out
}

// buildCustomRuleQueue — очередь индексов customRules на каждую identity,
// упорядоченная ПО ОСИ.
//
// SPEC 063: identity для kind=inline/srs = state.StableRuleID(r). Для legacy
// RuleState она равна sanitize(Label) (body.name берётся из Label при
// конверсии), а безымянное правило даёт общий литерал "unnamed" — поэтому
// одной identity мало: очередь одинаковых identity разбирается по порядку.
//
// SPEC 113-C §2: этот порядок обязан совпадать с порядком ПОТРЕБЛЕНИЯ, а
// потребляем мы в порядке оси (SortRulesByNum). customRules приезжают из
// legacyCustomRulesFromV6 в файловом порядке, и на файле, собранном чужой
// рукой (порядок массива обратен оси), очередь перекрещивала номера: осевому
// первому правилу доставался индекс файлового первого. Поэтому внутри группы
// одной identity индексы переставляются по номеру соответствующего им правила
// — сопоставление позиционное, оба слайса сохраняют относительный порядок.
func buildCustomRuleQueue(rules []state.Rule, customRules []*RuleState) map[string][]int {
	// Файловый порядок индексов customRules по identity.
	byID := make(map[string][]int, len(customRules))
	for i, cr := range customRules {
		if cr == nil {
			continue
		}
		id := state.StableRuleID(*customRuleStateToIdentityRule(cr))
		byID[id] = append(byID[id], i)
	}

	// Номера оси в том же файловом порядке — по правилам из state.
	numsByID := make(map[string][]int, len(byID))
	for _, r := range rules {
		if r.Kind != state.RuleKindInline && r.Kind != state.RuleKindSrs {
			continue
		}
		id := state.StableRuleID(r)
		n := state.DefaultRuleNum
		if r.Num != nil {
			n = *r.Num
		}
		numsByID[id] = append(numsByID[id], n)
	}

	for id, idxs := range byID {
		nums := numsByID[id]
		if len(nums) != len(idxs) || len(idxs) < 2 {
			// Группы разошлись (правило отброшено при конверсии) — файловый
			// порядок остаётся единственным, чем мы располагаем.
			continue
		}
		pos := make([]int, len(idxs))
		for i := range pos {
			pos[i] = i
		}
		sort.SliceStable(pos, func(a, b int) bool { return nums[pos[a]] < nums[pos[b]] })
		reordered := make([]int, len(idxs))
		for i, p := range pos {
			reordered[i] = idxs[p]
		}
		byID[id] = reordered
	}
	return byID
}

// customRuleStateToIdentityRule — RuleState в state.Rule ТОЛЬКО ради identity.
// Отдельно от customRuleStateToV6Rule, потому что тот отбрасывает правило с
// пустым match (возвращает nil), а для сопоставления позиций такое правило
// всё равно нужно посчитать — иначе очередь identity сместилась бы.
func customRuleStateToIdentityRule(rs *RuleState) *state.Rule {
	return &state.Rule{Kind: state.RuleKindInline, Name: rs.Rule.Label}
}

// customRuleStateToV6Rule — конверсия RuleState (legacy) → state.Rule (kind=inline|srs).
//
// SPEC 063: identity не stored, вычисляется из body.name. Body.Name = rs.Rule.Label —
// то же, что прежний `stableRuleID` использовал как seed. Так что identity (=
// state.StableRuleID для нового state.Rule) семантически совпадает со старым
// `"rule-" + sanitize(label)` в плане «стабильна между save'ами для того же
// правила». Точное строковое представление поменялось — старый префикс
// "rule-" удалён — но это безопасно: identity больше нигде не сохраняется
// и не используется как filename (filename теперь URL-derived, см. issue #77).
func customRuleStateToV6Rule(rs *RuleState) *state.Rule {
	if rs == nil {
		return nil
	}
	label := rs.Rule.Label
	// Правило из нескольких частей (контракт 1.1.215): части как есть, без
	// подстановки направления; DNS и настройки наборов не пишутся.
	if IsMultiPartRule(rs) {
		r, err := state.NewPartsRule(label, cloneRuleParts(rs.Rule.Rules))
		if err != nil {
			return nil
		}
		r.Enabled = rs.Enabled
		r.Num = copyNum(rs.Num)
		if RulePartsUseOut(rs) {
			r.SetPartsOut(GetEffectiveOutbound(rs))
		}
		return &r
	}
	outbound := rs.SelectedOutbound
	// Своё действие (route-options, sniff…) — выхода нет, Direction не
	// применяется: тело уходит в state с действием как написано.
	if state.RuleOwnAction(rs.Rule.Rule) != "" {
		outbound = ""
	}

	// SPEC 188: тело держит наборы ссылками `refs` в дереве (форма правила
	// пишет их туда) — запись строится из тела, вид выводится по дереву, а
	// RuleSets модели — лишь производное для кнопки скачивания.
	//
	// Legacy-вид (state v6: тело с тегами `rule_set`, адреса — в RuleSets):
	// kind=srs по remote-записям. Берутся ВСЕ remote-URL правила, а не
	// первый (репорт 1.5.5).
	if len(rs.Rule.RuleSets) > 0 && len(state.BodyRefs(rs.Rule.Rule)) == 0 {
		urls := make([]string, 0, len(rs.Rule.RuleSets))
		for _, rsRaw := range rs.Rule.RuleSets {
			var probe struct {
				Type string `json:"type"`
				URL  string `json:"url"`
			}
			if err := json.Unmarshal(rsRaw, &probe); err == nil && probe.Type == "remote" && probe.URL != "" {
				urls = append(urls, probe.URL)
			}
		}
		if len(urls) > 0 {
			r := state.NewSrsRule(label, urls, outbound)
			r.Enabled = rs.Enabled
			r.Num = copyNum(rs.Num)
			r.DNS = state.CloneRuleDNS(rs.DNS)
			r.SetRuleSetOptions(rs.SrsOptions)
			return &r
		}
	}

	// Тело-дерево (SPEC 188): NewTreeRule выводит вид по `refs` и сохраняет
	// настройки наборов (без ссылок они очищаются).
	match := stripOutboundAction(rs.Rule.Rule)
	if len(match) == 0 {
		return nil
	}
	r := state.NewTreeRule(label, match, outbound)
	r.Enabled = rs.Enabled
	r.Num = copyNum(rs.Num)
	r.DNS = state.CloneRuleDNS(rs.DNS)
	r.SetRuleSetOptions(rs.SrsOptions)
	return &r
}

// copyNum — номер оси едет в state по значению: указатель из модели
// нельзя отдавать наружу, иначе нормализация state пере-нумеровала бы модель
// вживую (и наоборот). SPEC 106.
func copyNum(n *int) *int {
	if n == nil {
		return nil
	}
	v := *n
	return &v
}

func stripOutboundAction(rule map[string]interface{}) map[string]interface{} {
	if rule == nil {
		return nil
	}
	out := make(map[string]interface{}, len(rule))
	own := state.RuleOwnAction(rule) != ""
	for k, v := range rule {
		switch k {
		case "action":
			// Своё действие — эффект правила, а не цель: остаётся в теле.
			if own {
				out[k] = v
			}
		case "outbound", "method":
			// drop
		default:
			out[k] = v
		}
	}
	return out
}

// SyncDNSByOrderToState — SPEC 062-F-N: full DNS sync с уважением к DNSRuleOrder.
//
// Зеркало EmitStateRulesInAxisOrder для DNS rules. Servers собираются
// через syncDNSServersOnly (kind=template/preset/user
// классификация по tag); rules собираются обходом DNSRuleOrder:
//
//	for slot in order:
//	  if slot.Kind == DNSSlotKindPresetRef:
//	    emit DNSRule{Kind=preset, Ref=presetRefs[idx].Ref, Enabled=...}
//	  if slot.Kind == DNSSlotKindUser:
//	    emit DNSRule{Kind=user, Body=userRules[idx].Body, Enabled=...}
//
// Если order пустой — fallback: rules из dnsRulesText как раньше (legacy
// state.json который ещё не имеет DNSRuleOrder).
//
// **Не вызывает** SyncDNSOptionsWithActivePresets — это делается caller'ом
// после получения результата. При непустом DNSRuleOrder presenter может
// пропустить SyncDNSOptionsWithActivePresets вообще, так как DNSRuleOrder
// уже определяет какие preset-rules в state.DNS.Rules.
func SyncDNSByOrderToState(
	order []DNSRuleSlot,
	presetRefs []*PresetRefState,
	userRules []DNSUserRule,
	dnsServers []json.RawMessage,
	dnsRulesText string,
	templateOverrides map[string]bool,
	templateDNSTags map[string]bool,
) state.DNSOptions {
	// Servers — server portion only (без rules portion).
	cfg := syncDNSServersOnly(dnsServers, templateOverrides, templateDNSTags)

	// Rules — order-aware (preferred) ИЛИ legacy fallback из dnsRulesText.
	if len(order) > 0 {
		cfg.Rules = buildDNSRulesFromOrder(order, presetRefs, userRules)
	} else {
		cfg.Rules = buildDNSRulesFromText(dnsRulesText)
	}
	return cfg
}

// syncDNSServersOnly — только server portion DNS sync (без rules).
// Используется SyncDNSByOrderToState.
func syncDNSServersOnly(
	dnsServers []json.RawMessage,
	templateOverrides map[string]bool,
	templateDNSTags map[string]bool,
) state.DNSOptions {
	cfg := state.DNSOptions{}

	explicitOverrides := make(map[string]bool, len(templateOverrides))
	for tag, enabled := range templateOverrides {
		explicitOverrides[tag] = enabled
	}

	seenTemplateTags := make(map[string]bool)
	seenUserTags := make(map[string]bool)
	seenPresetRefs := make(map[string]bool)

	for _, raw := range dnsServers {
		var srv map[string]interface{}
		if err := json.Unmarshal(raw, &srv); err != nil {
			continue
		}
		tag, _ := srv["tag"].(string)
		if tag == "" {
			continue
		}

		if templateDNSTags == nil || !templateDNSTags[tag] {
			if idx := indexColon(tag); idx > 0 {
				ref := tag
				if seenPresetRefs[ref] {
					continue
				}
				enabled := true
				if e, ok := srv["enabled"].(bool); ok {
					enabled = e
				}
				cfg.Servers = append(cfg.Servers, state.DNSServer{
					Kind:    state.DNSServerKindPreset,
					Ref:     ref,
					Enabled: enabled,
				})
				seenPresetRefs[ref] = true
				continue
			}
		}

		if templateDNSTags != nil && templateDNSTags[tag] {
			if seenTemplateTags[tag] {
				continue
			}
			enabled := true
			if e, ok := explicitOverrides[tag]; ok {
				enabled = e
			} else if e, ok := srv["enabled"].(bool); ok {
				enabled = e
			}
			cfg.Servers = append(cfg.Servers, state.DNSServer{
				Kind:    state.DNSServerKindTemplate,
				Tag:     tag,
				Enabled: enabled,
			})
			seenTemplateTags[tag] = true
		} else {
			if seenUserTags[tag] {
				continue
			}
			enabled := true
			if e, ok := srv["enabled"].(bool); ok {
				enabled = e
			}
			// state v8 (SPEC 127 §0): в `body` едет тело sing-box КАК ЕСТЬ,
			// без метаданных записи. `tag` живёт полем и дописывается обратно
			// эмиссией (resolve_dns.go); до v8 его выбрасывал кастомный
			// MarshalJSON у DNSServer, которого больше нет — значит выбрасывать
			// приходится здесь, иначе тег удвоится в файле состояния.
			body := make(map[string]interface{}, len(srv))
			for k, v := range srv {
				switch k {
				case "enabled", "tag", "kind", "ref":
					continue
				}
				body[k] = v
			}
			cfg.Servers = append(cfg.Servers, state.DNSServer{
				Kind:    state.DNSServerKindUser,
				Tag:     tag,
				Enabled: enabled,
				Body:    body,
			})
			seenUserTags[tag] = true
		}
	}

	// SPEC 173 (D-139): список шаблонных серверов — ровно строки модели.
	// Прежняя доливка записей по explicitOverrides для тегов без строки
	// возвращала удалённый пользователем сервер. Модель сверена с каталогом
	// целиком (ApplyWizardDNSTemplate: каждый тег каталога уже предложен),
	// поэтому каталог списка — все теги шаблона; порядок выставит посев
	// (state.SeedDNSTemplateCatalog в ApplyRecordVars).
	if templateDNSTags != nil {
		cfg.TemplateCatalog = make([]string, 0, len(templateDNSTags))
		for tag := range templateDNSTags {
			cfg.TemplateCatalog = append(cfg.TemplateCatalog, tag)
		}
		sort.Strings(cfg.TemplateCatalog)
	}

	return cfg
}

// buildDNSRulesFromOrder — обходит DNSRuleOrder, dispatch по slot.Kind,
// emit'ит state.DNSRule. Skip'ает slots с disabled toggle (user rule с
// !Enabled, preset-ref с !pr.Enabled).
//
// Preset entry: Kind=preset, Ref=pr.Ref, Enabled=pr.IsDNSRuleEnabled().
// User entry: Kind=user, Body=clone(ur.Body), Enabled=ur.Enabled.
//
// Rules в порядке slot'ов — это order in which sing-box применит first-match.
func buildDNSRulesFromOrder(
	order []DNSRuleSlot,
	presetRefs []*PresetRefState,
	userRules []DNSUserRule,
) []state.DNSRule {
	if len(order) == 0 {
		return nil
	}
	out := make([]state.DNSRule, 0, len(order))
	for _, slot := range order {
		switch slot.Kind {
		case DNSSlotKindPresetRef:
			if slot.Index < 0 || slot.Index >= len(presetRefs) {
				continue
			}
			pr := presetRefs[slot.Index]
			if pr == nil || pr.Ref == "" {
				continue
			}
			if !pr.Enabled {
				// Preset выключен на уровне route rule — не эмитим dns_rule
				// (тот же inv что SyncDNSOptionsWithActivePresets: !r.Enabled → skip).
				continue
			}
			out = append(out, state.DNSRule{
				Kind:    state.DNSRuleKindPreset,
				Ref:     pr.Ref,
				Enabled: pr.IsDNSRuleEnabled(),
			})
		case DNSSlotKindUser:
			if slot.Index < 0 || slot.Index >= len(userRules) {
				continue
			}
			ur := userRules[slot.Index]
			if len(ur.Body) == 0 {
				continue
			}
			body := make(map[string]interface{}, len(ur.Body))
			for k, v := range ur.Body {
				switch k {
				case "kind", "ref", "enabled":
					continue
				}
				body[k] = v
			}
			out = append(out, state.DNSRule{
				Kind:    state.DNSRuleKindUser,
				ID:      ur.ID,
				Name:    ur.Name,
				Enabled: ur.Enabled,
				Body:    body,
			})
		}
	}
	return out
}

// buildDNSRulesFromText — fallback для callsite'ов с пустым DNSRuleOrder:
// парсит DNSRulesText как user rules.
func buildDNSRulesFromText(dnsRulesText string) []state.DNSRule {
	if dnsRulesText == "" {
		return nil
	}
	var parsed struct {
		Rules []map[string]interface{} `json:"rules"`
	}
	if err := json.Unmarshal([]byte(dnsRulesText), &parsed); err != nil {
		return nil
	}
	out := make([]state.DNSRule, 0, len(parsed.Rules))
	for _, body := range parsed.Rules {
		clean := make(map[string]interface{}, len(body))
		for k, v := range body {
			if k == "enabled" {
				continue
			}
			clean[k] = v
		}
		out = append(out, state.DNSRule{
			Kind:    state.DNSRuleKindUser,
			Enabled: true,
			Body:    clean,
		})
	}
	return out
}

// DNSRuleOrderFromStateRules — обратная конверсия: из state.DNS.Rules
// восстанавливает model.DNSRuleOrder + populates user rules into a slice
// returned alongside (caller must assign to model.DNSUserRules).
//
// Параметры:
//   - rules — state.DNS.Rules
//   - presetRefs — already restored model.PresetRefs (для маппинга kind=preset ref→Index)
//
// Возвращает:
//   - order — slots in same order as rules slice
//   - userRules — kind=user entries в том же порядке, что в rules (slot.Index
//     ссылается в этот slice)
//
// Если rules пустой → возвращает (nil, nil); caller fallback'ается на
// RebuildDNSRuleOrder.
func DNSRuleOrderFromStateRules(
	rules []state.DNSRule,
	presetRefs []*PresetRefState,
) (order []DNSRuleSlot, userRules []DNSUserRule) {
	if len(rules) == 0 {
		return nil, nil
	}
	prByRef := make(map[string]int, len(presetRefs))
	for i, pr := range presetRefs {
		if pr != nil && pr.Ref != "" {
			prByRef[pr.Ref] = i
		}
	}
	order = make([]DNSRuleSlot, 0, len(rules))
	userRules = make([]DNSUserRule, 0)
	for _, r := range rules {
		switch r.Kind {
		case state.DNSRuleKindPreset:
			if idx, ok := prByRef[r.Ref]; ok {
				order = append(order, DNSRuleSlot{Kind: DNSSlotKindPresetRef, Index: idx})
			}
			// Если preset-ref не найден в presetRefs (broken) — slot
			// просто не появится; ReconcileDNSRuleOrder ничего не добавит
			// (нет лишних preset-ref'ов).
		case state.DNSRuleKindUser:
			body := make(map[string]interface{}, len(r.Body))
			for k, v := range r.Body {
				switch k {
				case "kind", "ref", "enabled":
					continue
				}
				body[k] = v
			}
			newIdx := len(userRules)
			userRules = append(userRules, DNSUserRule{
				ID:      r.ID,
				Name:    r.Name,
				Enabled: r.Enabled,
				Body:    body,
			})
			order = append(order, DNSRuleSlot{Kind: DNSSlotKindUser, Index: newIdx})
		}
	}
	return order, userRules
}

// indexColon — мелкий helper: позиция первого ':' или -1.
func indexColon(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return i
		}
	}
	return -1
}

// SyncPresetRefsToStateRules — UI → state. Конвертит model.PresetRefs в []state.Rule.
func SyncPresetRefsToStateRules(refs []*PresetRefState) []state.Rule {
	if len(refs) == 0 {
		return nil
	}
	out := make([]state.Rule, 0, len(refs))
	for _, r := range refs {
		if r == nil || r.Ref == "" {
			continue
		}
		out = append(out, presetStateRule(r))
	}
	return out
}

// SyncStateRulesToPresetRefs — state → UI. Возвращает model.PresetRefs из state.Rules.
// Только kind=preset попадают; остальные kind'ы (inline/srs) идут через legacy CustomRules
// path (см. core/state/load.go::legacyCustomRulesFromV6).
func SyncStateRulesToPresetRefs(rules []state.Rule) []*PresetRefState {
	if len(rules) == 0 {
		return nil
	}
	out := make([]*PresetRefState, 0, len(rules))
	for _, r := range rules {
		if r.Kind != state.RuleKindPreset || r.Ref == "" {
			continue
		}
		body, err := r.DecodeBody()
		if err != nil {
			continue
		}
		pb, _ := body.(*state.PresetBody)
		if pb == nil {
			continue
		}
		out = append(out, &PresetRefState{
			Ref:        r.Ref,
			Enabled:    r.Enabled,
			Vars:       pb.Vars,
			Num:        copyNum(r.Num),
			SrsOptions: r.RuleSetOptions(),
		})
	}
	return out
}

// SyncStateV6ToDNSTemplateVars — state → UI (SPEC 129): значения переменных
// шаблонных DNS-серверов по тегу, копией (модель правит свою карту, а не
// записи загруженного состояния). nil — значений нет ни у одной записи.
func SyncStateV6ToDNSTemplateVars(dns state.DNSOptions) map[string]map[string]string {
	var out map[string]map[string]string
	for _, s := range dns.Servers {
		if s.Kind != state.DNSServerKindTemplate || len(s.Vars) == 0 {
			continue
		}
		if out == nil {
			out = make(map[string]map[string]string)
		}
		vars := make(map[string]string, len(s.Vars))
		for k, v := range s.Vars {
			vars[k] = v
		}
		out[s.Tag] = vars
	}
	return out
}

// ApplyDNSTemplateVarsToState — UI → state (SPEC 129): значения переменных
// из модели в записи шаблонных DNS-серверов, собранные
// SyncDNSByOrderToState. Запись без значений остаётся без ключа `vars`;
// значения тега, для которого записи нет (сервер не из шаблона), не пишутся
// — сирота снимается при записи (Н2). Нормы Н2–Н4 доводит вызывающий
// (state.ApplyRecordVars): модели хватает хранить выбор.
func ApplyDNSTemplateVarsToState(dns *state.DNSOptions, vars map[string]map[string]string) {
	if dns == nil {
		return
	}
	for i := range dns.Servers {
		srv := &dns.Servers[i]
		if srv.Kind != state.DNSServerKindTemplate {
			continue
		}
		src := vars[srv.Tag]
		if len(src) == 0 {
			srv.Vars = nil
			continue
		}
		cp := make(map[string]string, len(src))
		for k, v := range src {
			cp[k] = v
		}
		srv.Vars = cp
	}
}

// SyncStateV6ToDNSOverrides — state → UI. Возвращает overrides map из state.DNS
// (только entries с kind=template, формат map[tag]→enabled).
//
// Используется UI DNS tab чтобы восстановить состояние чекбоксов template-серверов
// после load state'а.
func SyncStateV6ToDNSOverrides(dns state.DNSOptions) map[string]bool {
	if len(dns.Servers) == 0 {
		return nil
	}
	out := make(map[string]bool, len(dns.Servers))
	for _, s := range dns.Servers {
		if s.Kind != state.DNSServerKindTemplate {
			continue
		}
		out[s.Tag] = s.Enabled
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

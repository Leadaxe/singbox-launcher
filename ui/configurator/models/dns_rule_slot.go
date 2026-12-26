// File dns_rule_slot.go — единый упорядоченный список slot'ов для DNS rules
// в Wizard DNS tab (SPEC 062-F-N WIZARD_DNS_RULES_UNIFIED_ORDER).
//
// Зеркало rule_slot.go (SPEC 053 для route rules): rendering DNS rules был
// разделён на две секции (preset bundled DNS rules сверху + user rules внизу),
// что фиксировало порядок «presets first, users second» в state.DNS.Rules[]
// независимо от того, как юзер хотел видеть приоритеты. Sing-box применяет
// first-match wins → preset rules ВСЕГДА выигрывали у user rules с
// пересекающимися match-условиями.
//
// Решение: один `model.DNSRuleOrder []DNSRuleSlot` определяет порядок
// отображения и порядок эмита в state.DNS.Rules. Каждый DNSRuleSlot ссылается
// на запись в DNSUserRules или PresetRefs по индексу — это позволяет:
//   - рендерить единый список в DNS tab с произвольным порядком kind'ов
//   - drag ↑↓ работает на индексах DNSRuleOrder без перетряхивания подлежащих
//     слайсов
//   - на Save: state.DNS.Rules заполняется в порядке DNSRuleOrder
//   - на Load: DNSRuleOrder восстанавливается из state.DNS.Rules slice order
//
// Источники истины:
//   - DNSUserRules / PresetRefs — что хранится (kind-specific данные)
//   - DNSRuleOrder — в каком порядке отображается/эмитится
package models

import (
	"sort"

	"singbox-launcher/core/state"
)

// DNSRuleSlotKind — тип ссылки на правило в DNSUserRules / PresetRefs.
type DNSRuleSlotKind int

const (
	// DNSSlotKindUser — slot ссылается на model.DNSUserRules[Index] (user DNS rule).
	DNSSlotKindUser DNSRuleSlotKind = iota
	// DNSSlotKindPresetRef — slot ссылается на model.PresetRefs[Index].dns_rule
	// (bundled DNS rule from preset).
	DNSSlotKindPresetRef
)

// DNSRuleSlot — один элемент упорядоченного списка DNS-правил.
type DNSRuleSlot struct {
	Kind  DNSRuleSlotKind
	Index int
}

// RebuildDNSRuleOrder перестраивает model.DNSRuleOrder с нуля по текущим
// DNSUserRules + PresetRefs. Используется когда:
//   - произошёл add/delete user-rule (порядок сбит, легче пересобрать)
//   - load state.json без сохранённого DNS-порядка (defensive)
//
// По умолчанию: сначала все DNSUserRules в их текущем порядке, затем PresetRefs.
// Для restore из state.DNS.Rules с сохранённым порядком — см.
// DNSRuleOrderFromStateRules в preset_ref_sync.go.
func RebuildDNSRuleOrder(m *WizardModel) {
	if m == nil {
		return
	}
	out := make([]DNSRuleSlot, 0, len(m.DNSUserRules)+len(m.PresetRefs))
	for i := range m.DNSUserRules {
		out = append(out, DNSRuleSlot{Kind: DNSSlotKindUser, Index: i})
	}
	for i := range m.PresetRefs {
		out = append(out, DNSRuleSlot{Kind: DNSSlotKindPresetRef, Index: i})
	}
	m.DNSRuleOrder = out
}

// ReconcileDNSRuleOrder — добавляет недостающие slots для свежесозданных
// rules и удаляет slots ссылающиеся на отсутствующие индексы. Безопасно после
// add/delete операций.
//
// SPEC 062 specifics: preset-ref slots only count if the preset actually has
// a `dns_rule` in the template. Bare route-rule presets ("Private IPs", "Block
// Ads") would otherwise occupy DNSRuleOrder entries that the UI renders as
// invisible (buildSingleDNSPresetRuleRow returns early on no-dns-rule),
// which makes the «is last visible row?» check overcount and leaves the down
// arrow active on what looks like the last row. Filter them out here so
// DNSRuleOrder.length matches the number of rows actually rendered.
func ReconcileDNSRuleOrder(m *WizardModel) {
	if m == nil {
		return
	}
	userSeen := make(map[int]bool, len(m.DNSUserRules))
	presetSeen := make(map[int]bool, len(m.PresetRefs))
	for _, s := range m.DNSRuleOrder {
		switch s.Kind {
		case DNSSlotKindUser:
			userSeen[s.Index] = true
		case DNSSlotKindPresetRef:
			presetSeen[s.Index] = true
		}
	}

	// Pass 1: keep valid existing slots (drop slots pointing past end OR
	// pointing at a preset with no dns_rule fragment).
	kept := make([]DNSRuleSlot, 0, len(m.DNSRuleOrder))
	for _, s := range m.DNSRuleOrder {
		switch s.Kind {
		case DNSSlotKindUser:
			if s.Index >= 0 && s.Index < len(m.DNSUserRules) {
				kept = append(kept, s)
			}
		case DNSSlotKindPresetRef:
			if s.Index >= 0 && s.Index < len(m.PresetRefs) &&
				presetHasDNSRuleInModel(m, m.PresetRefs[s.Index].Ref) {
				kept = append(kept, s)
			}
		}
	}

	// Pass 2: add slots for items not yet ordered. User rules go to the end
	// (addDNSUserRule creates them, the user places them). A preset slot
	// takes its place BY THE RULE AXIS (SPEC 171, D-135): before the first
	// ordered preset slot whose route-rule num is greater, else at the end —
	// the same rule as state.SyncDNSOptionsWithActivePresets, so a late
	// default (`tunnel-ingress`, 940) seeded on load lands above `fakeip`
	// (1130) instead of behind every rule the user already has.
	for i := range m.DNSUserRules {
		if !userSeen[i] {
			kept = append(kept, DNSRuleSlot{Kind: DNSSlotKindUser, Index: i})
		}
	}
	slotNum := func(i int) (int, bool) {
		s := kept[i]
		if s.Kind != DNSSlotKindPresetRef {
			return 0, false
		}
		return presetRefNum(m.PresetRefs[s.Index]), true
	}
	for i := range m.PresetRefs {
		if !presetSeen[i] && presetHasDNSRuleInModel(m, m.PresetRefs[i].Ref) {
			at := state.PresetDNSSlotIndex(len(kept), presetRefNum(m.PresetRefs[i]), slotNum)
			// Последним в блок, а не в конец списка: иначе блок съехал бы под
			// правила, которые стоят ниже него.
			for j := len(kept) - 1; at == len(kept) && j >= 0; j-- {
				if kept[j].Kind == DNSSlotKindPresetRef {
					at = j + 1
				}
			}
			kept = append(kept, DNSRuleSlot{})
			copy(kept[at+1:], kept[at:])
			kept[at] = DNSRuleSlot{Kind: DNSSlotKindPresetRef, Index: i}
		}
	}

	m.DNSRuleOrder = joinPresetSlots(m, kept)
}

// joinPresetSlots — DNS-части правил вкладки Rules стоят одним блоком в порядке
// самих правил (решение владельца 26.12.2026): своего порядка у них нет. Правила,
// добавленные на вкладке DNS, лежат выше или ниже блока; стоявшее между его
// строками встаёт выше — туда его ставили, чтобы оно сработало раньше.
func joinPresetSlots(m *WizardModel, order []DNSRuleSlot) []DNSRuleSlot {
	last := -1
	var block []DNSRuleSlot
	for i, s := range order {
		if s.Kind == DNSSlotKindPresetRef {
			last = i
			block = append(block, s)
		}
	}
	if len(block) == 0 {
		return order
	}
	sort.SliceStable(block, func(i, j int) bool {
		return presetRefNum(m.PresetRefs[block[i].Index]) < presetRefNum(m.PresetRefs[block[j].Index])
	})
	out := make([]DNSRuleSlot, 0, len(order))
	for _, s := range order[:last] {
		if s.Kind != DNSSlotKindPresetRef {
			out = append(out, s)
		}
	}
	return append(append(out, block...), order[last+1:]...)
}

// DNSRuleUnits — что переставляют на вкладке DNS: правило, добавленное там, или
// весь блок правил вкладки Rules. Порядок DNSRuleOrder — от
// ReconcileDNSRuleOrder.
func DNSRuleUnits(m *WizardModel) [][]DNSRuleSlot {
	var units [][]DNSRuleSlot
	block := -1
	for _, s := range m.DNSRuleOrder {
		if s.Kind == DNSSlotKindPresetRef && block >= 0 {
			units[block] = append(units[block], s)
			continue
		}
		if s.Kind == DNSSlotKindPresetRef {
			block = len(units)
		}
		units = append(units, []DNSRuleSlot{s})
	}
	return units
}

// MoveDNSRuleUnit переносит единицу from на место to.
func MoveDNSRuleUnit(m *WizardModel, from, to int) bool {
	units := DNSRuleUnits(m)
	if from < 0 || from >= len(units) || to < 0 || to >= len(units) || from == to {
		return false
	}
	moved := units[from]
	units = append(units[:from:from], units[from+1:]...)
	units = append(units[:to:to], append([][]DNSRuleSlot{moved}, units[to:]...)...)
	out := make([]DNSRuleSlot, 0, len(m.DNSRuleOrder))
	for _, u := range units {
		out = append(out, u...)
	}
	m.DNSRuleOrder = out
	return true
}

// presetRefNum — номер оси preset-ref'а; неразмеченный — state.DefaultRuleNum,
// как при сортировке правил.
func presetRefNum(pr *PresetRefState) int {
	if pr == nil || pr.Num == nil {
		return state.DefaultRuleNum
	}
	return *pr.Num
}

// presetHasDNSRuleInModel — true if the template-preset with given ref ID
// defines a `dns_rule` fragment. Walks model.TemplateData.Presets; returns
// false if TemplateData is missing or the preset isn't found (defensive —
// caller treats unknown presets as «no DNS contribution»).
func presetHasDNSRuleInModel(m *WizardModel, ref string) bool {
	if m == nil || m.TemplateData == nil || ref == "" {
		return false
	}
	for i := range m.TemplateData.Presets {
		if m.TemplateData.Presets[i].ID == ref {
			return m.TemplateData.Presets[i].PresetHasDNSRule()
		}
	}
	return false
}

// CompactDNSRuleOrderIndices — пересчитывает индексы slot'ов после удаления
// записей в DNSUserRules/PresetRefs. Должен вызываться сразу после
// `append(slice[:i], slice[i+1:]...)` если индексы сдвинулись.
//
// Параметры: какой kind был изменён и какой индекс был удалён (после удаления
// все индексы >= removedIndex сдвигаются на -1).
func CompactDNSRuleOrderIndices(m *WizardModel, kind DNSRuleSlotKind, removedIndex int) {
	if m == nil {
		return
	}
	out := make([]DNSRuleSlot, 0, len(m.DNSRuleOrder))
	for _, s := range m.DNSRuleOrder {
		if s.Kind != kind {
			out = append(out, s)
			continue
		}
		if s.Index == removedIndex {
			// этот slot указывал на удалённое правило — выбрасываем
			continue
		}
		if s.Index > removedIndex {
			s.Index--
		}
		out = append(out, s)
	}
	m.DNSRuleOrder = out
}

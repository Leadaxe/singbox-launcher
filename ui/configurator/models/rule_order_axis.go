// File rule_order_axis.go — мост между slot'ами Rules tab и разреженной осью
// порядка правил (SPEC 106, core/state/rule_order.go).
//
// Слоты (RuleOrder) — механизм ОТОБРАЖЕНИЯ: они говорят, в каком порядке
// нарисовать строки. Приоритет правила задаёт ось: номер живёт в модели
// (PresetRefState.Num / RuleState.Num), уезжает в state.Rules при
// Save и оттуда попадает в config.json. Позиция в слайсе — только тай-брейк.
//
// Поэтому перетаскивание обязано двигать НОМЕР, а не только слот: иначе Save
// эмитил бы правила без разметки, а следующая загрузка пере-нумеровала бы их
// подряд — ровно тот «откат автосортировкой», с которого начался SPEC 106-B.
//
// Закон оси («массив = ось», SPEC 113-C) сформулирован в package comment
// core/state/rule_order.go; здесь он держится тем, что после каждой правки
// номеров слоты пересортировываются по оси (corestate.MoveRule).
package models

import (
	"sort"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// slotNum — номер оси у правила, на которое ссылается slot.
func (m *WizardModel) slotNum(s RuleSlot) *int {
	switch s.Kind {
	case SlotKindPresetRef:
		if s.Index >= 0 && s.Index < len(m.PresetRefs) && m.PresetRefs[s.Index] != nil {
			return m.PresetRefs[s.Index].Num
		}
	case SlotKindCustom:
		if s.Index >= 0 && s.Index < len(m.CustomRules) && m.CustomRules[s.Index] != nil {
			return m.CustomRules[s.Index].Num
		}
	}
	return nil
}

// setSlotNum — записать номер оси правилу, на которое ссылается slot.
func (m *WizardModel) setSlotNum(s RuleSlot, num *int) {
	switch s.Kind {
	case SlotKindPresetRef:
		if s.Index >= 0 && s.Index < len(m.PresetRefs) && m.PresetRefs[s.Index] != nil {
			m.PresetRefs[s.Index].Num = num
		}
	case SlotKindCustom:
		if s.Index >= 0 && s.Index < len(m.CustomRules) && m.CustomRules[s.Index] != nil {
			m.CustomRules[s.Index].Num = num
		}
	}
}

// axisProxyRules — []state.Rule ровно по одному на slot в текущем порядке
// RuleOrder. Это ПРОКСИ: тела правил не собираются (дорого и не нужно), только
// то, что читает ось — Kind/Ref/Vars (чтобы отличить несортируемый пресет) и
// Num. Значения номеров копируются, чтобы PlaceRuleAfter не правил модель
// вживую до того, как мы решили принять результат.
func (m *WizardModel) axisProxyRules() []corestate.Rule {
	out := make([]corestate.Rule, 0, len(m.RuleOrder))
	for _, s := range m.RuleOrder {
		r := corestate.Rule{Kind: corestate.RuleKindInline}
		switch s.Kind {
		case SlotKindPresetRef:
			r.Kind = corestate.RuleKindPreset
			if s.Index >= 0 && s.Index < len(m.PresetRefs) && m.PresetRefs[s.Index] != nil {
				r.Ref = m.PresetRefs[s.Index].Ref
				r.Vars = m.PresetRefs[s.Index].Vars
			}
		}
		r.Num = copyNum(m.slotNum(s))
		out = append(out, r)
	}
	return out
}

// PinRequiredRules — возвращает закреплённые пресеты на номер шаблона: нужен
// сразу после того, как «Allow moving this rule» выключили, иначе правило
// вернулось бы наверх только при следующей загрузке.
func PinRequiredRules(m *WizardModel) {
	if m == nil || m.TemplateData == nil {
		return
	}
	proxy := m.axisProxyRules()
	if !corestate.PinRequiredRuleNums(proxy, template.RuleOrderSpecs(m.TemplateData.Presets)) {
		return
	}
	for i, s := range m.RuleOrder {
		m.setSlotNum(s, copyNum(proxy[i].Num))
	}
	SortRuleOrderByAxis(m)
}

// EnsureRuleNums — доразметка модели: правило без номера получает его по
// текущей позиции в RuleOrder, соседи не трогаются.
//
// Нужна на путях, где слот появился мимо оси: legacy state без rules[] (order
// собран RebuildRuleOrder), ReconcileRuleOrder дописал слот для правила,
// которого не было в state. Без этого правило сохранилось бы без num и
// при следующей загрузке село бы в начало пользовательской зоны — то есть
// поехало бы вверх относительно соседей.
func EnsureRuleNums(m *WizardModel) {
	if m == nil || len(m.RuleOrder) == 0 {
		return
	}
	proxy := m.axisProxyRules()
	corestate.MarkRuleGaps(proxy)
	for i, s := range m.RuleOrder {
		if m.slotNum(s) == nil {
			m.setSlotNum(s, copyNum(proxy[i].Num))
		}
	}
}

// SortRuleOrderByAxis — переставляет слоты в порядке оси (стабильно).
//
// Нужен там, где слот дописан в конец списка, а его номер говорит другое —
// добавление пресета из Library: пресет с якорем 960 обязан встать среди
// шаблонных, а не последней строкой, которая после перезахода «прыгнет».
// На уже согласованном списке — no-op.
func SortRuleOrderByAxis(m *WizardModel) {
	if m == nil || len(m.RuleOrder) < 2 {
		return
	}
	proxy := m.axisProxyRules()
	idx := make([]int, len(m.RuleOrder))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		return axisNum(proxy[idx[a]]) < axisNum(proxy[idx[b]])
	})
	out := make([]RuleSlot, 0, len(m.RuleOrder))
	for _, i := range idx {
		out = append(out, m.RuleOrder[i])
	}
	m.RuleOrder = out
}

func axisNum(r corestate.Rule) int {
	if r.Num == nil {
		return corestate.DefaultRuleNum
	}
	return *r.Num
}

// isSortableAxisRule — можно ли двигать правило и вытеснять его соседями.
// Несортируемым объявлен только пресет с `sortable: false` в шаблоне
// (SPEC 106, D-050) без разрешения двигать: его номер часть инварианта.
func (m *WizardModel) isSortableAxisRule(r corestate.Rule) bool {
	return m.TemplateData == nil || template.RuleSortable(m.TemplateData.Presets, r)
}

// NextRuleNum — номер для НОВОГО пользовательского правила: конец занятой
// части пользовательской зоны (state.NextUserRuleNum по текущему набору), а не
// хардкод. Возвращает указатель, готовый лечь в RuleState/PresetRefState.
func NextRuleNum(m *WizardModel) *int {
	if m == nil {
		return nil
	}
	n := corestate.NextUserRuleNum(m.axisProxyRules())
	return &n
}

// PresetRuleNum — номер оси для только что добавленного пресета: якорь из
// шаблона, если он там объявлен, иначе конец пользовательской зоны. Пресет
// обязан вставать на СВОЙ якорь сразу, а не после следующей загрузки: иначе
// включённый через Library пресет ехал бы в конец списка, а после перезахода
// прыгал на место.
func PresetRuleNum(m *WizardModel, ref string) *int {
	if m == nil {
		return nil
	}
	if m.TemplateData != nil {
		for i := range m.TemplateData.Presets {
			if m.TemplateData.Presets[i].ID == ref {
				n := m.TemplateData.Presets[i].StartNum()
				return &n
			}
		}
	}
	return NextRuleNum(m)
}

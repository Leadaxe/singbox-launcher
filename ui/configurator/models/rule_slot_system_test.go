package models

import (
	"reflect"
	"testing"

	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
)

// SPEC 106: системное правило удерживает позицию — проверяем обе стороны
// защиты, а не только отсутствие захвата в UI.

func systemModel() *WizardModel {
	no := false
	return &WizardModel{
		TemplateData: &wizardtemplate.TemplateData{
			Presets: []wizardtemplate.Preset{
				{ID: "traffic-processing", Sortable: &no},
				{ID: "block-ads"},
			},
		},
		PresetRefs: []*PresetRefState{
			{Ref: "traffic-processing"},
			{Ref: "block-ads"},
		},
		RuleOrder: []RuleSlot{
			{Kind: SlotKindPresetRef, Index: 0},
			{Kind: SlotKindPresetRef, Index: 1},
		},
	}
}

func TestSystemRuleCannotBeMoved(t *testing.T) {
	m := systemModel()
	if MoveRuleSlot(m, 0, 1) {
		t.Fatal("системное правило удалось сдвинуть")
	}
	if m.RuleOrder[0].Index != 0 {
		t.Error("порядок изменился")
	}
}

func TestNothingCanBeDroppedAboveSystemRule(t *testing.T) {
	m := systemModel()
	if MoveRuleSlot(m, 1, 0) {
		t.Fatal("чужое правило встало выше системного — sniff перестал быть первым")
	}
}

func TestOrdinaryRulesStillMove(t *testing.T) {
	// Защита не должна ломать обычную перестановку ниже системного правила.
	m := systemModel()
	m.PresetRefs = append(m.PresetRefs, &PresetRefState{Ref: "block-ads"})
	m.RuleOrder = append(m.RuleOrder, RuleSlot{Kind: SlotKindPresetRef, Index: 2})
	if !MoveRuleSlot(m, 2, 1) {
		t.Fatal("обычная перестановка перестала работать")
	}
}

// «Allow moving this rule»: правило двигается, место переживает
// нормализацию (загрузка, сборка), чужое встаёт выше; выключили — оно сразу
// наверху, а стоявшие там правила ниже, в том же порядке.
func TestSystemRuleMovesOnlyWhenAllowed(t *testing.T) {
	no := false
	num := func(n int) *int { return &n }
	m := &WizardModel{
		TemplateData: &wizardtemplate.TemplateData{Presets: []wizardtemplate.Preset{
			{ID: "traffic-processing", Num: num(0), Sortable: &no, Vars: []wizardtemplate.PresetVar{{Name: corestate.MoveEnabledVar}}},
			{ID: "private-ips", Num: num(950)},
			{ID: "block-ads", Num: num(960)},
		}},
		PresetRefs: []*PresetRefState{
			{Ref: "traffic-processing", Num: num(0), Vars: map[string]string{corestate.MoveEnabledVar: "true"}},
			{Ref: "private-ips", Num: num(950)},
			{Ref: "block-ads", Num: num(960)},
		},
	}
	for i := range m.PresetRefs {
		m.RuleOrder = append(m.RuleOrder, RuleSlot{Kind: SlotKindPresetRef, Index: i})
	}
	// Порядок в списке и после нормализации обязан совпадать.
	check := func(step string, want ...string) {
		t.Helper()
		var shown, built []string
		for _, s := range m.RuleOrder {
			shown = append(shown, m.PresetRefs[s.Index].Ref)
		}
		rules := corestate.NormalizeRuleOrder(m.axisProxyRules(), wizardtemplate.RuleOrderSpecs(m.TemplateData.Presets))
		for _, r := range rules {
			built = append(built, r.Ref)
		}
		if !reflect.DeepEqual(shown, want) || !reflect.DeepEqual(built, want) {
			t.Errorf("%s: shown %v, built %v, want %v", step, shown, built, want)
		}
	}
	if !MoveRuleSlot(m, 2, 0) {
		t.Fatal("над разрешённым к перемещению правилом ничего не встаёт")
	}
	check("drop above", "block-ads", "traffic-processing", "private-ips")
	if !MoveRuleSlot(m, 1, 2) {
		t.Fatal("разрешённое правило не двигается")
	}
	check("move down", "block-ads", "private-ips", "traffic-processing")

	m.PresetRefs[0].Vars = nil
	PinRequiredRules(m)
	check("switched off", "traffic-processing", "block-ads", "private-ips")
	if MoveRuleSlot(m, 0, 1) || MoveRuleSlot(m, 1, 0) {
		t.Error("закреплённое правило снова сдвинулось")
	}
	if *m.PresetRefs[0].Num != 0 || *m.PresetRefs[2].Num != 1 {
		t.Errorf("номера: голова %d, вытесненное %d", *m.PresetRefs[0].Num, *m.PresetRefs[2].Num)
	}
}

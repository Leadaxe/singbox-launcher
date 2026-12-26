package tabs

import (
	"testing"

	"fyne.io/fyne/v2/test"

	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// Новое правило выделяется; загрузка других настроек, правка, удаление и
// перестановка выделения не трогают.
func TestRevealNewRule(t *testing.T) {
	test.NewTempApp(t)
	model := func(rules ...*wizardmodels.RuleState) *wizardmodels.WizardModel {
		m := &wizardmodels.WizardModel{CustomRules: rules}
		for i := range rules {
			m.RuleOrder = append(m.RuleOrder, wizardmodels.RuleSlot{Kind: wizardmodels.SlotKindCustom, Index: i})
		}
		return m
	}
	a, b, c := &wizardmodels.RuleState{}, &wizardmodels.RuleState{}, &wizardmodels.RuleState{}
	gs := &wizardpresentation.GUIState{}
	step := func(name string, want interface{}, rules ...*wizardmodels.RuleState) {
		t.Helper()
		gs.RulesSelection.Key = nil
		revealNewRule(model(rules...), gs)
		if gs.RulesSelection.Key != want {
			t.Errorf("%s: selected %v, want %v", name, gs.RulesSelection.Key, want)
		}
	}
	step("first build", nil, a, b)
	step("added", c, a, b, c)
	step("moved", nil, c, a, b)
	step("deleted", nil, a, b)
	step("replaced by an edit", nil, a, c)
	step("other settings", nil, &wizardmodels.RuleState{}, &wizardmodels.RuleState{}, &wizardmodels.RuleState{})
}

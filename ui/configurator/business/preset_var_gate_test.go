package business

import (
	"os"
	"path/filepath"
	"testing"

	wizardtemplate "singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Resolve strategy of the Traffic Processing preset follows the
// «Destination address resolution» checkbox in the form: #enable is read
// against the form's current values, and the field is its sub-field.
func TestPresetVarEnabled_ResolveStrategyFollowsCheckbox(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Skipf("template not available: %v", err)
	}
	td, err := wizardtemplate.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	var tp *wizardtemplate.Preset
	for i := range td.Presets {
		if td.Presets[i].ID == "traffic-processing" {
			tp = &td.Presets[i]
		}
	}
	if tp == nil {
		t.Fatal("no traffic-processing preset")
	}
	var strategy *wizardtemplate.PresetVar
	prev := ""
	for i := range tp.Vars {
		if tp.Vars[i].Name == "resolve_strategy" {
			strategy = &tp.Vars[i]
			break
		}
		if !tp.Vars[i].IsInternal() {
			prev = tp.Vars[i].Name
		}
	}
	if strategy == nil {
		t.Fatal("no resolve_strategy in the preset")
	}
	model := &wizardmodels.WizardModel{TemplateData: td}
	working := map[string]string{"resolve_strategy": "prefer_ipv6"}
	if !PresetVarEnabled(model, tp, strategy, working) {
		t.Error("enabled by default (resolution on), got disabled")
	}
	working["resolve_enabled"] = "false"
	if PresetVarEnabled(model, tp, strategy, working) {
		t.Error("resolution off: strategy still enabled")
	}
	working["resolve_enabled"] = "true"
	if !PresetVarEnabled(model, tp, strategy, working) {
		t.Error("resolution back on: strategy still disabled")
	}
	if got := PresetVarGateParent(strategy, prev); got != "resolve_enabled" {
		t.Errorf("sub-field of %q, want resolve_enabled (previous field %q)", got, prev)
	}
}

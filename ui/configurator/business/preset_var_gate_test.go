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
	for i := range tp.Vars {
		if tp.Vars[i].Name == "resolve_strategy" {
			strategy = &tp.Vars[i]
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
}

// Form nesting on the shipped template: every preset with dependent
// variables. Fields not listed are top level.
func TestPresetVarLevels_ShippedTemplate(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Skipf("template not available: %v", err)
	}
	td, err := wizardtemplate.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	type sub struct {
		parent string
		level  int
	}
	want := map[string]map[string]sub{
		"traffic-processing": {"resolve_strategy": {"resolve_enabled", 1}},
		"cn-direct":          {"dns_server": {"dns_enable", 1}},
		"russian": {
			"dns_server": {"use_dns_override", 1},
			"dns_ip":     {"use_dns_override", 1},
		},
	}
	for i := range td.Presets {
		p := &td.Presets[i]
		levels, parents := PresetVarLevels(p)
		for _, v := range p.Vars {
			if v.IsInternal() {
				continue
			}
			w := want[p.ID][v.Name]
			if levels[v.Name] != w.level || parents[v.Name] != w.parent {
				t.Errorf("%s/%s: level %d under %q, want %d under %q",
					p.ID, v.Name, levels[v.Name], parents[v.Name], w.level, w.parent)
			}
		}
	}
	// A chain goes one step deeper per link; a field after an unrelated
	// top-level field starts a new group.
	chain := &wizardtemplate.Preset{Vars: []wizardtemplate.PresetVar{
		{Name: "a", Type: "bool"},
		{Name: "b", Type: "enum", If: []string{"@a"}},
		{Name: "c", Type: "enum", If: []string{"@a", "@b"}},
		{Name: "d", Type: "bool"},
		{Name: "e", Type: "text", If: []string{"@a"}},
	}}
	levels, parents := PresetVarLevels(chain)
	for name, w := range map[string]sub{"b": {"a", 1}, "c": {"b", 2}, "e": {"", 0}} {
		if levels[name] != w.level || parents[name] != w.parent {
			t.Errorf("chain %s: level %d under %q, want %d under %q", name, levels[name], parents[name], w.level, w.parent)
		}
	}
}

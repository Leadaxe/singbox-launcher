package business

import (
	"strings"

	wizardtemplate "singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// PresetVarGateValues — values the `#enable` of a preset variable is read
// against in the preset form: the template's global variables, overlaid by
// the preset's own variables (form value, else the default) — a local name
// is stronger, as in the build.
func PresetVarGateValues(model *wizardmodels.WizardModel, tpl *wizardtemplate.Preset, working map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range PresetGlobalVars(model) {
		out[k] = v
	}
	if tpl == nil {
		return out
	}
	for _, v := range tpl.Vars {
		val := v.Default
		if w, ok := working[v.Name]; ok && w != "" {
			val = w
		}
		out[v.Name] = val
	}
	return out
}

// PresetVarEnabled — the preset variable's `#enable` holds for the current
// form values; a variable without `#enable` is always enabled. The legacy
// if / if_or of a preset variable hide the row instead and are not read here.
func PresetVarEnabled(model *wizardmodels.WizardModel, tpl *wizardtemplate.Preset, v *wizardtemplate.PresetVar, working map[string]string) bool {
	gate := wizardtemplate.NormalizeGate(v.EnableRaw(), nil, nil)
	if gate == nil {
		return true
	}
	var target wizardtemplate.TargetSpec
	if model != nil {
		target = model.Target
	}
	return gate.SatisfiedVars(PresetVarGateValues(model, tpl, working), target)
}

// PresetVarGateParent — the name of the preset variable right before v in the
// form when v's `#enable` depends on it: the form shows v as its sub-field.
// "" — no such parent.
func PresetVarGateParent(v *wizardtemplate.PresetVar, prev string) string {
	if prev == "" {
		return ""
	}
	gate := wizardtemplate.NormalizeGate(v.EnableRaw(), nil, nil)
	if gate == nil {
		return ""
	}
	for _, d := range gate.Deps() {
		if strings.TrimPrefix(d, "@") == prev {
			return prev
		}
	}
	return ""
}

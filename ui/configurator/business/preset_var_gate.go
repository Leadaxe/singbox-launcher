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

// PresetVarLevels — nesting of the preset form fields (wizard_ui internal
// fields are not in the form and are skipped). A field whose condition
// (#enable, if, if_or) names a variable of this preset is a sub-field of it
// when it follows that variable within the same group — the top-level field
// and the sub-fields after it, in a row. Several such names: the nearest one
// above is the parent. Level = parent's level + 1; 0 — top level, a new group.
// Returns level and parent ("" at top level) by variable name.
func PresetVarLevels(tpl *wizardtemplate.Preset) (levels map[string]int, parents map[string]string) {
	levels = map[string]int{}
	parents = map[string]string{}
	if tpl == nil {
		return levels, parents
	}
	own := map[string]bool{}
	for _, v := range tpl.Vars {
		own[v.Name] = true
	}
	// group — fields of the current group in form order with their position.
	group := map[string]int{}
	pos := 0
	for i := range tpl.Vars {
		v := &tpl.Vars[i]
		if v.IsInternal() {
			continue
		}
		pos++
		parent, best := "", -1
		for _, d := range wizardtemplate.NormalizeGate(v.EnableRaw(), v.If, v.IfOr).Deps() {
			name := strings.TrimPrefix(d, "@")
			if !own[name] || name == v.Name {
				continue
			}
			if at, ok := group[name]; ok && at > best {
				parent, best = name, at
			}
		}
		if parent == "" {
			group = map[string]int{}
			levels[v.Name] = 0
		} else {
			levels[v.Name] = levels[parent] + 1
			parents[v.Name] = parent
		}
		group[v.Name] = pos
	}
	return levels, parents
}

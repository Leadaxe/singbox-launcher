package stateedit

import (
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// RuleRow — правило одной строкой: что это, включено ли и куда ведёт.
type RuleRow struct {
	Num     int            `json:"num"`
	Name    string         `json:"name,omitempty"`
	Ref     string         `json:"ref,omitempty"`
	Kind    state.RuleKind `json:"kind"`
	Enabled bool           `json:"enabled"`
	// GoesTo — теги целей, reject, drop или своё действие правила; пусто у
	// готового правила, которое цели не выбирает.
	GoesTo []string `json:"goes_to"`
	// DNS — у правила есть DNS-часть.
	DNS bool `json:"dns"`
}

// ListRuleRows — правила в порядке списка.
func ListRuleRows(st *state.State, td *template.TemplateData) []RuleRow {
	out := make([]RuleRow, 0, len(st.Rules))
	for _, r := range st.Rules {
		row := RuleRow{Num: ruleNum(r), Name: r.Name, Ref: r.Ref, Kind: r.Kind, Enabled: r.Enabled, GoesTo: []string{}}
		if r.Kind == state.RuleKindPreset {
			if tpl := presetOf(td, r.Ref); tpl != nil {
				row.DNS = tpl.PresetHasDNSRule()
				for _, v := range tpl.Vars {
					if to := tpl.FormValue(r.Vars, v.Name); v.Type == "outbound" && to != "" {
						row.GoesTo = append(row.GoesTo, to)
					}
				}
			}
		} else {
			d := r.DNS
			row.DNS = d != nil && (d.Enabled || d.BlockHTTPS || d.FixedActive() || state.RuleIPStrategy(d) != "")
			row.GoesTo = append(row.GoesTo, ownRuleTargets(r)...)
		}
		row.GoesTo = template.UniqueStrings(row.GoesTo)
		out = append(out, row)
	}
	return out
}

func ownRuleTargets(r state.Rule) []string {
	parts, multi := r.RuleParts()
	if !multi {
		body, err := r.BodyMap()
		if err != nil {
			return nil
		}
		parts = []map[string]interface{}{body}
	}
	var out []string
	for _, p := range parts {
		to := presetRuleTarget(p)
		if to == state.RulePartOutRef {
			to = r.PartsOut()
		}
		if to == "" {
			to = state.RuleOwnAction(p)
		}
		if to != "" {
			out = append(out, to)
		}
	}
	return out
}

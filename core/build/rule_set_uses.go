package build

// rule_set_uses.go — какие наборы у правил настроек, включённых и нет. Нужен
// проверке «в каком наборе лежит сайт» (core/nettools).

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/srstag"
)

// RuleSetUse — набор одного правила.
type RuleSetUse struct {
	// Name — имя набора: тег или имя файла без хэша, как его видит человек.
	Name string
	// Body — запись rule_set: у набора по ссылке type и url, у встроенного rules.
	Body map[string]interface{}

	Rule    string
	Enabled bool
	// Action — действие правила; "dns" — набор нужен только правилам DNS.
	Action string
	// Outbound — куда правило ведёт; "" — никуда.
	Outbound string
}

// dnsOnlyAction — см. RuleSetUse.Action.
const dnsOnlyAction = "dns"

// RuleSetUses — наборы всех правил по порядку правил. Пресеты раскрываются тем
// же ExpandPresetForNodes, что и сборка.
func (c PresetMergeContext) RuleSetUses() []RuleSetUse {
	globals := c.globalVarValues()
	presets := make(map[string]*template.Preset, len(c.Presets))
	for i := range c.Presets {
		presets[c.Presets[i].ID] = &c.Presets[i]
	}
	var out []RuleSetUse
	for _, rule := range state.NormalizeRuleOrder(c.Rules, template.RuleOrderSpecs(c.Presets)) {
		if rule.Kind != state.RuleKindPreset {
			refs := state.RuleRefs(rule)
			if len(refs) == 0 {
				continue
			}
			action, outbound := ruleTarget(firstRuleBody(rule.Body))
			for _, ref := range refs {
				out = append(out, RuleSetUse{
					Name: ruleSetName(ref),
					Body: map[string]interface{}{"type": "remote", "url": ref},
					Rule: rule.Name, Enabled: rule.Enabled, Action: action, Outbound: outbound,
				})
			}
			continue
		}
		p := presets[rule.Ref]
		if p == nil {
			continue
		}
		frags, _, ok := ExpandPresetForNodes(p, rule.Vars, globals, c.TemplateVars, c.Target, c.PresetNodes)
		if !ok {
			continue
		}
		name := rule.Name
		if name == "" {
			name = p.Label
		}
		for _, rs := range frags.RuleSets {
			tag, _ := rs["tag"].(string)
			use := RuleSetUse{Name: tag, Body: rs, Rule: name, Enabled: rule.Enabled, Action: dnsOnlyAction}
			// Правило с resolve или sniff стоит перед тем, которое решает.
			for _, r := range frags.RoutingRules {
				if !usesRuleSet(r, tag) {
					continue
				}
				use.Action, use.Outbound = ruleTarget(r)
				if use.Outbound != "" || use.Action == "reject" {
					break
				}
			}
			out = append(out, use)
		}
	}
	return out
}

// ruleSetName — имя набора по ссылке: имя файла, без хэша ссылки в теге.
func ruleSetName(ref string) string {
	tag := strings.TrimSuffix(srstag.TagFromURL(ref), ".json")
	if i := strings.LastIndexByte(tag, '-'); i > 0 {
		return tag[:i]
	}
	return tag
}

// firstRuleBody — тело правила; у правила из частей цель у всех одна.
func firstRuleBody(raw json.RawMessage) map[string]interface{} {
	var one map[string]interface{}
	if json.Unmarshal(raw, &one) == nil {
		return one
	}
	var parts []map[string]interface{}
	if json.Unmarshal(raw, &parts) == nil && len(parts) > 0 {
		return parts[0]
	}
	return nil
}

func ruleTarget(rule map[string]interface{}) (action, outbound string) {
	action, _ = rule["action"].(string)
	outbound, _ = rule["outbound"].(string)
	switch outbound {
	case "reject", "drop", "block-out", "block":
		return "reject", ""
	}
	if action == "" {
		action = "route"
	}
	return action, outbound
}

// usesRuleSet — назван ли набор tag в правиле или в его частях.
func usesRuleSet(rule map[string]interface{}, tag string) bool {
	found := false
	state.WalkRuleTree(rule, func(_ []int, node map[string]interface{}, _ bool) bool {
		switch v := node["rule_set"].(type) {
		case string:
			found = found || v == tag
		case []string:
			for _, s := range v {
				found = found || s == tag
			}
		case []interface{}:
			for _, s := range v {
				found = found || s == tag
			}
		}
		return true
	})
	return found
}

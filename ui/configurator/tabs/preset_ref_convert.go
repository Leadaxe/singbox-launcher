// File preset_ref_convert.go (SPEC 053) — одностороннее превращение preset-ref в
// обычные правила.
//
// Пресет раскрывается тем же кодом, что на сборке (ExpandPresetForView), и
// каждое его правило маршрута становится одним правилом пользователя: со своими
// условиями, действием и целью. Наборы пресета переезжают в тело правила:
// скачиваемый — ссылкой `refs`, встроенный — своими условиями.
//
// После превращения правило теряет связь с шаблоном: обновления шаблона до него
// не доходят. Об этом предупреждает вопрос перед превращением.
package tabs

import (
	"encoding/json"
	"fmt"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/registry"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// convertPresetRefToUserRules дописывает в model.CustomRules правила пресета pr
// со значениями переменных vars и возвращает их число. Группа пресета, в
// которую ведёт хоть одно из них, остаётся в Направлениях собственной записью.
func convertPresetRefToUserRules(
	model *wizardmodels.WizardModel,
	tplPreset *wizardtemplate.Preset,
	pr *wizardmodels.PresetRefState,
	vars map[string]string,
) int {
	if model == nil || tplPreset == nil || pr == nil {
		return 0
	}
	frags, _, ok := wizardbusiness.ExpandPresetForView(model, tplPreset, vars)
	if !ok {
		return 0
	}
	reg, err := registry.Get()
	if err != nil {
		debuglog.WarnLog("preset convert: %q: registry: %v", tplPreset.ID, err)
		return 0
	}
	conv := presetRuleConverter{sets: map[string]map[string]interface{}{}, setKeys: reg.RuleSetKeys(), condKeys: map[string]bool{}}
	for _, k := range reg.Allowlist("route_rule_conditions") {
		conv.condKeys[k] = true
	}
	for _, rs := range frags.RuleSets {
		if tag, _ := rs["tag"].(string); tag != "" {
			conv.sets[tag] = jsonCopy(rs)
		}
	}

	// SPEC 106: правила занимают место пресета на оси — иначе порядок
	// маршрутизации сменился бы молча. Указатель у каждого свой: общий *int
	// двигал бы все правила перетаскиванием одного.
	num := pr.Num
	if num == nil {
		num = wizardmodels.PresetRuleNum(model, tplPreset.ID)
	}
	targets := map[string]bool{}
	for i, rr := range frags.RoutingRules {
		label := tplPreset.Label
		if len(frags.RoutingRules) > 1 {
			label = fmt.Sprintf("%s [%d]", tplPreset.Label, i+1)
		}
		body := conv.body(jsonCopy(rr))
		target := presetRuleTarget(body)
		ruleSets := wizardmodels.RuleSetsFromBody(body)
		cr := &wizardmodels.RuleState{
			Rule: wizardtemplate.TemplateSelectableRule{
				Label:           label,
				Rule:            body,
				RuleSets:        ruleSets,
				HasOutbound:     corestate.RuleOwnAction(body) == "",
				DefaultOutbound: target,
			},
			Enabled:          pr.Enabled,
			SelectedOutbound: target,
		}
		if num != nil {
			n := *num
			cr.Num = &n
		}
		if len(ruleSets) > 0 {
			cr.SrsOptions = pr.SrsOptions.Clone()
		}
		model.CustomRules = append(model.CustomRules, cr)
		targets[target] = true
	}
	keepPresetGroups(model, tplPreset, vars, targets)
	return len(frags.RoutingRules)
}

// presetRuleTarget — цель правила так, как её хранит RuleState: тег, `reject`
// или `drop`; у правила со своим действием (resolve, route-options…) — пусто.
func presetRuleTarget(body map[string]interface{}) string {
	if out, _ := body["outbound"].(string); out != "" {
		return out
	}
	if body["action"] != "reject" {
		return ""
	}
	if body["method"] == "drop" {
		return "drop"
	}
	return "reject"
}

// keepPresetGroups оставляет группы пресета, в которые ведут targets:
// собственной записью Направления, с тем телом, что действовало. Вместе с
// пресетом они бы исчезли, и правило ушло бы на прямой выход.
func keepPresetGroups(model *wizardmodels.WizardModel, tplPreset *wizardtemplate.Preset, vars map[string]string, targets map[string]bool) {
	entries, _ := build.ExpandPresetOutbounds(tplPreset, vars, model.Target)
	for _, e := range entries {
		tag := e.Config.Tag
		if e.Mode != "add" || !targets[tag] {
			continue
		}
		at := -1
		for i := range model.GlobalOutbounds {
			if model.GlobalOutbounds[i].Tag == tag {
				at = i
				break
			}
		}
		if at < 0 {
			// Пресет выключен: группы в Направлениях нет.
			own := e.Config
			own.Ref = ""
			model.GlobalOutbounds = append(model.GlobalOutbounds, own)
			continue
		}
		if model.GlobalOutbounds[at].Ref != tplPreset.ID {
			continue
		}
		if own := wizardbusiness.ResolveMergedOutbound(model, tag); own != nil {
			own.Ref, own.Updates = "", nil
			model.GlobalOutbounds[at] = *own
		}
	}
}

// presetRuleConverter переводит правило раскрытого пресета в тело своего
// правила: у того наборы — `refs` и условия, а не теги `rule_set`.
type presetRuleConverter struct {
	sets     map[string]map[string]interface{} // тег → набор пресета
	setKeys  map[string]bool                   // условия адреса: ядро связывает их с набором «или»
	condKeys map[string]bool                   // все условия правила маршрута
}

func (c presetRuleConverter) body(node map[string]interface{}) map[string]interface{} {
	if corestate.IsLogicalRule(node) {
		subs, _ := node["rules"].([]interface{})
		for i, sub := range subs {
			if m, ok := sub.(map[string]interface{}); ok {
				subs[i] = c.body(m)
			}
		}
		return node
	}
	var refs, kept, inline []interface{}
	for _, tag := range anyList(node["rule_set"]) {
		name, _ := tag.(string)
		set := c.sets[name]
		url, _ := set["url"].(string)
		switch {
		case url != "":
			refs = append(refs, url)
		case set["type"] == "inline":
			inline = append(inline, anyList(set["rules"])...)
		default:
			kept = append(kept, tag) // набор шаблона, не пресета
		}
	}
	delete(node, "rule_set")
	if c.mergeable(inline) {
		for _, cond := range inline {
			for k, v := range cond.(map[string]interface{}) {
				node[k] = append(anyList(node[k]), anyList(v)...)
			}
		}
		setList(node, corestate.RuleKeyRefs, refs)
		setList(node, "rule_set", kept)
		return node
	}
	return c.logicalBody(node, refs, kept, inline)
}

// mergeable — каждое правило встроенных наборов — один список адресов: в одном
// простом правиле такие списки связаны «или», как и сами наборы.
func (c presetRuleConverter) mergeable(inline []interface{}) bool {
	for _, cond := range inline {
		m, ok := cond.(map[string]interface{})
		if !ok || len(m) != 1 {
			return false
		}
		for k := range m {
			if !c.setKeys[k] {
				return false
			}
		}
	}
	return true
}

// logicalBody — общий случай: остальные условия правила «и» любое из наборов.
// Действие, цель и их поля остаются на корне.
func (c presetRuleConverter) logicalBody(node map[string]interface{}, refs, kept, inline []interface{}) map[string]interface{} {
	rest, address, root := map[string]interface{}{}, map[string]interface{}{}, map[string]interface{}{}
	invert, _ := node["invert"].(bool)
	for k, v := range node {
		switch {
		case k == "invert":
		case c.setKeys[k]:
			address[k] = v
		case c.condKeys[k]:
			rest[k] = v
		default:
			root[k] = v
		}
	}
	setList(address, corestate.RuleKeyRefs, refs)
	setList(address, "rule_set", kept)
	var sets []map[string]interface{}
	if len(address) > 0 {
		sets = append(sets, address)
	}
	for _, cond := range inline {
		if m, ok := cond.(map[string]interface{}); ok {
			sets = append(sets, m)
		}
	}
	out := corestate.NewRuleLogical(true, invert, sets)
	if len(rest) > 0 {
		out = corestate.NewRuleLogical(false, invert, []map[string]interface{}{rest, corestate.NewRuleLogical(true, false, sets)})
	}
	for k, v := range root {
		out[k] = v
	}
	return out
}

func setList(m map[string]interface{}, key string, list []interface{}) {
	if len(list) > 0 {
		m[key] = list
	}
}

// anyList — значение ключа списком: ядро принимает и одиночное значение.
func anyList(v interface{}) []interface{} {
	switch x := v.(type) {
	case nil:
		return nil
	case []interface{}:
		return x
	}
	return []interface{}{v}
}

// jsonCopy — своя копия фрагмента в типах JSON: раскрытие может делить карты с
// шаблоном и отдавать []string.
func jsonCopy(m map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	raw, err := json.Marshal(m)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		debuglog.WarnLog("preset convert: copy: %v", err)
	}
	return out
}

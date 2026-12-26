package stateedit

// Одностороннее превращение готового правила (пресета) в обычные: пресет
// раскрывается тем же кодом, что на сборке, и каждое его правило маршрута
// становится одним правилом пользователя — со своими условиями, действием и
// целью. Наборы пресета переезжают в тело: скачиваемый — ссылкой `refs`,
// встроенный — своими условиями. Связи с шаблоном у таких правил больше нет.
//
// Окно и Debug API зовут PresetUserRules, PresetConvertible и
// PresetConvertLosses.

import (
	"encoding/json"
	"fmt"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
)

// PresetInput — пресет со значениями переменных и тем, что нужно его раскрыть.
type PresetInput struct {
	Preset  *template.Preset
	Vars    map[string]string
	Globals map[string]string // значения переменных шаблона
	Decls   []template.TemplateVar
	Target  template.TargetSpec
}

func (in PresetInput) expand() (*build.PresetFragments, bool) {
	frags, _, ok := build.ExpandPresetForNodes(in.Preset, in.Vars, in.Globals, in.Decls, in.Target, nil)
	return frags, ok
}

// UserRule — правило, которым стало правило пресета. Target — тег, `reject` или
// `drop`; у правила со своим действием (resolve, route-options…) пусто.
type UserRule struct {
	Name   string
	Body   map[string]interface{}
	Target string
}

// PresetUserRules — свои правила вместо пресета; нет их — превращать нечего.
// Имя — название пресета; имя, которое среди taken уже есть, получает номер:
// на имени держится сопоставление правил. groups — группы пресета, в которые
// ведут правила, ссылкой на пресет: их ставят в Направления, если там таких нет.
func PresetUserRules(in PresetInput, taken []string) (rules []UserRule, groups []configtypes.Direction) {
	if !PresetConvertible(in.Preset) {
		return nil, nil
	}
	frags, ok := in.expand()
	if !ok {
		return nil, nil
	}
	reg, err := registry.Get()
	if err != nil {
		debuglog.WarnLog("preset convert: %q: registry: %v", in.Preset.ID, err)
		return nil, nil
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
	targets := map[string]bool{}
	for i, rr := range frags.RoutingRules {
		name := in.Preset.DisplayLabel()
		if len(frags.RoutingRules) > 1 {
			name = fmt.Sprintf("%s [%d]", name, i+1)
		}
		if state.RuleNameConflict(taken, name) != "" {
			base, n := state.NumberedNameBase(name)
			for name = state.NumberedName(base, n); state.RuleNameConflict(taken, name) != ""; name = state.NumberedName(base, n) {
				n++
			}
		}
		taken = append(taken[:len(taken):len(taken)], name)
		body := conv.body(jsonCopy(rr))
		target := presetRuleTarget(body)
		targets[target] = true
		rules = append(rules, UserRule{Name: name, Body: body, Target: target})
	}
	entries, _ := build.ExpandPresetOutbounds(in.Preset, in.Vars, in.Target)
	for _, e := range entries {
		if tag := e.Config.Tag; e.Mode == "add" && targets[tag] {
			groups = append(groups, configtypes.Direction{Tag: tag, Ref: in.Preset.ID})
		}
	}
	return rules, groups
}

// presetRuleTarget — цель правила: тег, `reject` или `drop`; у правила со своим
// действием — пусто.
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

// PresetConvertible — можно ли превратить пресет в свои правила. Нельзя, если
// правил маршрута у него нет, он обязателен (загрузка вернёт его рядом с
// копией), его правила собраны по узлам (новый узел в копию не попадёт) или
// ведут к его собственному DNS-серверу (сервер уйдёт вместе с пресетом, и ядро
// не запустится).
func PresetConvertible(tpl *template.Preset) bool {
	return tpl != nil && presetConvertProblem(tpl) == ""
}

// presetConvertProblem — почему нельзя; пусто — можно.
func presetConvertProblem(tpl *template.Preset) string {
	const ownDNS = "its rules use a DNS server of its own, which goes away with it"
	switch {
	case len(tpl.Rules) == 0:
		return "it has no routing rules"
	case !tpl.IsSortable() || tpl.Locked:
		return "it is always in the list"
	case tpl.IsNodeLoop():
		return "its rules are made from the list of servers, and a new server would not get into the copy"
	}
	own := map[string]bool{}
	for _, tag := range tpl.PresetDNSServerTags() {
		own[tag] = true
	}
	if len(own) == 0 {
		return ""
	}
	for _, v := range tpl.Vars {
		if v.Type == "dns_server" {
			own["@"+v.Name] = true
		}
	}
	for _, r := range tpl.Rules {
		if usesDNSServer(r, own) {
			return ownDNS
		}
	}
	return ""
}

func usesDNSServer(v interface{}, own map[string]bool) bool {
	switch x := v.(type) {
	case map[string]interface{}:
		if s, ok := x["server"].(string); ok && own[s] {
			return true
		}
		for _, sub := range x {
			if usesDNSServer(sub, own) {
				return true
			}
		}
	case []interface{}:
		for _, sub := range x {
			if usesDNSServer(sub, own) {
				return true
			}
		}
	}
	return false
}

// PresetLosses — что пресет даёт кроме правил маршрута: в свои правила это не
// переносится.
type PresetLosses struct {
	DNSServers, DNSRules bool
	// Filters — Направления, чей отбор узлов он меняет.
	Filters []string
}

// PresetConvertLosses — потери превращения.
func PresetConvertLosses(in PresetInput) PresetLosses {
	var lost PresetLosses
	if frags, ok := in.expand(); ok {
		lost.DNSServers = len(frags.DNSServers) > 0
		lost.DNSRules = frags.DNSRule != nil || len(frags.DNSRules) > 0
	}
	entries, _ := build.ExpandPresetOutbounds(in.Preset, in.Vars, in.Target)
	for _, e := range entries {
		if e.Mode == "update" && len(e.Config.Filters) > 0 {
			lost.Filters = append(lost.Filters, e.Config.Tag)
		}
	}
	return lost
}

// ConvertedPreset — исход превращения.
type ConvertedPreset struct {
	Preset string       `json:"preset"`
	Rules  []state.Rule `json:"rules"`
	// NotCarried — что давал пресет и чего у правил нет.
	NotCarried []string `json:"not_carried"`
}

// ConvertPreset ставит вместо готового правила свои, на его место списка.
func ConvertPreset(st *state.State, td *template.TemplateData, sel RuleSelector) (*ConvertedPreset, error) {
	at, err := matchRule(st.Rules, sel)
	if err != nil {
		return nil, err
	}
	r := st.Rules[at]
	if r.Kind != state.RuleKindPreset {
		return nil, refuseRule("selector", "%q is your own rule already", r.Name)
	}
	tpl := presetOf(td, r.Ref)
	if tpl == nil {
		return nil, refuseRule("ref", "preset %q is not in the template: there is nothing to convert", r.Ref)
	}
	if why := presetConvertProblem(tpl); why != "" {
		return nil, refuseRule("ref", "%q cannot be converted: %s", r.Ref, why)
	}
	form := newPresetForm(st, td, tpl)
	in := PresetInput{Preset: tpl, Vars: r.Vars, Globals: form.vars, Decls: td.Vars, Target: form.target}
	var taken []string
	for _, o := range st.Rules {
		if o.Kind != state.RuleKindPreset {
			taken = append(taken, o.Name)
		}
	}
	made, groups := PresetUserRules(in, taken)
	if len(made) == 0 {
		return nil, refuseRule("ref", "%q gives no routing rules with its present fields: there is nothing to convert", r.Ref)
	}
	out := &ConvertedPreset{Preset: r.Ref, NotCarried: []string{}}
	num := tpl.StartNum()
	if r.Num != nil {
		num = *r.Num
	}
	for _, m := range made {
		raw, err := json.Marshal(m.Body)
		if err != nil {
			return nil, fmt.Errorf("preset %q: %w", r.Ref, err)
		}
		n := num
		rule := state.Rule{Kind: state.RuleKindInline, Name: m.Name, Enabled: r.Enabled, Num: &n, Body: raw}
		state.NormalizeRuleRecord(&rule)
		rule.SetRuleSetOptions(r.RuleSetOptions())
		out.Rules = append(out.Rules, rule)
	}
	for _, g := range groups {
		present := false
		for i := range st.Directions {
			present = present || st.Directions[i].Tag == g.Tag
		}
		if !present {
			st.Directions = append(st.Directions, g)
		}
	}
	lost := PresetConvertLosses(in)
	if lost.DNSServers {
		out.NotCarried = append(out.NotCarried, "DNS servers of this preset")
	}
	if lost.DNSRules {
		out.NotCarried = append(out.NotCarried, "DNS rules of this preset")
	}
	for _, tag := range lost.Filters {
		out.NotCarried = append(out.NotCarried, "the node filter this preset adds to "+tag)
	}
	next := append([]state.Rule(nil), st.Rules[:at]...)
	next = append(append(next, out.Rules...), st.Rules[at+1:]...)
	SetRules(st, td, next)
	return out, nil
}

// presetRuleConverter переводит правило раскрытого пресета в тело своего
// правила: у того наборы — `refs` и условия, а не теги `rule_set`.
type presetRuleConverter struct {
	sets     map[string]map[string]interface{} // тег → набор пресета
	setKeys  map[string]bool                   // условия адреса: ядро связывает их с набором «или»
	condKeys map[string]bool                   // все условия правила маршрута
}

func (c presetRuleConverter) body(node map[string]interface{}) map[string]interface{} {
	if state.IsLogicalRule(node) {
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
		setList(node, state.RuleKeyRefs, refs)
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
	setList(address, state.RuleKeyRefs, refs)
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
	out := state.NewRuleLogical(true, invert, sets)
	if len(rest) > 0 {
		out = state.NewRuleLogical(false, invert, []map[string]interface{}{rest, state.NewRuleLogical(true, false, sets)})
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

package build

// DNS-правила под ядро 1.15 (nodeflow.DNSRulesByDomains): по готовому конфигу, после
// миксинов. Здесь же имена правил для отчёта и вопрос окна «что будет с правилом».

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/srstag"
)

// DNSRuleChange — что сборка сделала с DNS-правилом. What — nodeflow.DNSRule….
type DNSRuleChange struct {
	Rule string
	What string
}

// dnsRulesByDomains правит секцию dns готового конфига; ядру 1.14 и неизвестной
// версии конфиг остаётся байт в байт прежним.
func dnsRulesByDomains(ctx BuildContext, res *Result) {
	version := targetCoreVersion(ctx.Target.Normalized())
	var root struct {
		DNS   json.RawMessage `json:"dns"`
		Route json.RawMessage `json:"route"`
	}
	if json.Unmarshal(res.ConfigJSON, &root) != nil {
		return
	}
	out, changes := nodeflow.DNSRulesByDomains(root.DNS, root.Route, version)
	if bytes.Equal(out, root.DNS) {
		return
	}
	text, err := replaceSection(res.ConfigJSON, "dns", out)
	if err != nil {
		debuglog.WarnLog("build: DNS rules for core %s not written: %v", version, err)
		return
	}
	res.ConfigJSON = text
	seen := map[DNSRuleChange]bool{}
	for _, c := range changes {
		d := DNSRuleChange{Rule: ctx.Preset.dnsRuleName(c.Rule, c.Index), What: c.What}
		debuglog.WarnLog("build: DNS rule %q for core %s: %s", d.Rule, version, d.What)
		if !seen[d] { // у правила бывает несколько DNS-записей
			seen[d] = true
			res.DNSRuleChanges = append(res.DNSRuleChanges, d)
		}
	}
}

// replaceSection меняет значение ключа верхнего уровня, остальной текст прежний.
func replaceSection(config []byte, key string, value json.RawMessage) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(config))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if name != key {
			continue
		}
		formatted, err := FormatSectionJSON(value, 2)
		if err != nil {
			return nil, err
		}
		end := int(dec.InputOffset())
		out := append([]byte{}, config[:end-len(raw)]...)
		return append(append(out, formatted...), config[end:]...), nil
	}
	return nil, fmt.Errorf("no section %q", key)
}

// dnsRuleName — как человек узнает правило: имя записи вкладки DNS, имя правила
// маршрута или пресета, чей набор названо, иначе условие правила.
func (c PresetMergeContext) dnsRuleName(rule map[string]interface{}, index int) string {
	for _, r := range c.DNS.Rules {
		if r.Kind == state.DNSRuleKindUser && r.Name != "" && reflect.DeepEqual(asDecoded(r.Body), rule) {
			return r.Name
		}
	}
	tags := dnsRuleTags(rule)
	if len(tags) == 0 {
		return fmt.Sprintf("DNS #%d", index+1)
	}
	owner := tags[0]
	if i := strings.Index(owner, ":"); i > 0 {
		owner = owner[:i]
	}
	for i := range c.Presets {
		if p := &c.Presets[i]; p.ID == owner {
			return p.Label
		}
	}
	return owner
}

func asDecoded(v interface{}) interface{} {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out interface{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func dnsRuleTags(rule map[string]interface{}) []string {
	switch v := rule["rule_set"].(type) {
	case string:
		return []string{v}
	case []interface{}:
		var out []string
		for _, t := range v {
			if s, ok := t.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	nested, _ := rule["rules"].([]interface{})
	for _, r := range nested {
		if m, ok := r.(map[string]interface{}); ok {
			if t := dnsRuleTags(m); len(t) > 0 {
				return t
			}
		}
	}
	return nil
}

// DNSRuleFate — что станет с DNS-правилом у ядра этой цели; пусто — ничего.
// ruleSets — записи наборов, на которые оно ссылается. Спрашивают окна.
func DNSRuleFate(rule map[string]interface{}, ruleSets []map[string]interface{}, target template.TargetSpec) string {
	dns, err1 := json.Marshal(map[string]interface{}{"rules": []interface{}{rule}})
	route, err2 := json.Marshal(map[string]interface{}{"rule_set": ruleSets})
	if err1 != nil || err2 != nil {
		return ""
	}
	_, changes := nodeflow.DNSRulesByDomains(dns, route, targetCoreVersion(target.Normalized()))
	if len(changes) == 0 {
		return ""
	}
	return changes[0].What
}

// DNSOptionFate — то же для DNS-опции правила маршрута с телом body: его наборы —
// ссылки `refs`, свои домены правила остаются в DNS при любом наборе.
func DNSOptionFate(body map[string]interface{}, target template.TargetSpec) string {
	refs := state.BodyRefs(body)
	if len(refs) == 0 {
		return ""
	}
	rule := map[string]interface{}{"server": "-"}
	state.WalkRuleTree(body, func(_ []int, node map[string]interface{}, logical bool) bool {
		for _, k := range []string{"domain", "domain_suffix", "domain_keyword", "domain_regex"} {
			if v, ok := node[k]; ok && !logical {
				rule[k] = v
			}
		}
		return true
	})
	sets := make([]map[string]interface{}, 0, len(refs))
	tags := make([]interface{}, 0, len(refs))
	for i, ref := range refs {
		tag := fmt.Sprintf("set-%d", i)
		tags = append(tags, tag)
		sets = append(sets, map[string]interface{}{"tag": tag, "type": "remote", "url": srstag.NormalizeURL(ref)})
	}
	rule["rule_set"] = tags
	return DNSRuleFate(rule, sets, target)
}

// needsRuleSetCopy — нужна ли лаунчеру своя копия набора, который качает ядро: без
// неё не узнать, есть ли в наборе домены, и DNS-правило ядру 1.15 не пишется.
func (c PresetMergeContext) needsRuleSetCopy(rule state.Rule, presetDNS bool) bool {
	version := targetCoreVersion(c.Target.Normalized())
	if version == "" || !nodeflow.CoreAtLeast(version, nodeflow.DNSDomainsCore) {
		return false
	}
	if presetDNS || !rule.DNS.IsZero() {
		return true
	}
	for _, r := range c.DNS.Rules {
		if r.Enabled && r.Kind == state.DNSRuleKindUser && len(dnsRuleTags(r.Body)) > 0 {
			return true
		}
	}
	return false
}

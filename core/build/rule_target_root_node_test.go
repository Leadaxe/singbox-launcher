package build

import (
	"encoding/json"
	"testing"

	state "singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// SPEC 205: цель правила и detour DNS-сервера — финальный тег корневого
// узла (одиночный сервер, Tailscale-узел в endpoints[], авто-группа).
// Сборка пишет его как есть: правило не снимается как rule_target_missing,
// DNS-сервер не выпадает, никакой подмены цели нет.
func TestBuildKeepsRootNodeRuleAndDNSTargets(t *testing.T) {
	td := &template.TemplateData{
		RawConfig: json.RawMessage(`{}`),
		Config: map[string]json.RawMessage{
			"outbounds": json.RawMessage(`[{"tag":"direct-out","type":"direct"},{"tag":"vpn-1","type":"selector","outbounds":["direct-out"]}]`),
			"dns":       json.RawMessage(`{"servers":[]}`),
			"route":     json.RawMessage(`{"rules":[],"final":"vpn-1"}`),
		},
		ConfigOrder: []string{"outbounds", "dns", "route"},
	}
	cache := &ParsedCache{
		Outbounds: []json.RawMessage{
			json.RawMessage(`{"tag":"my-vless","type":"vless","server":"203.0.113.1","server_port":443,"uuid":"00000000-0000-0000-0000-000000000000"}`),
			json.RawMessage(`{"tag":"my-auto","type":"urltest","outbounds":["my-vless"]}`),
		},
		Endpoints: []json.RawMessage{
			json.RawMessage(`{"tag":"home-ts","type":"tailscale"}`),
		},
	}
	rule := func(name, target string) state.Rule {
		r := state.NewInlineRule(name, map[string]interface{}{"domain_suffix": []interface{}{name + ".example"}}, target)
		r.Enabled = true
		return r
	}

	res, err := BuildConfig(BuildContext{
		Template: td,
		Cache:    cache,
		Preset: PresetMergeContext{
			Rules: []state.Rule{rule("server", "my-vless"), rule("group", "my-auto"), rule("tailnet", "home-ts")},
			DNS: state.DNSOptions{Servers: []state.DNSServer{
				{Kind: state.DNSServerKindUser, Tag: "via_server", Enabled: true, Body: map[string]interface{}{
					"tag": "via_server", "type": "udp", "server": "1.1.1.1", "detour": "my-vless",
				}},
				{Kind: state.DNSServerKindUser, Tag: "via_group", Enabled: true, Body: map[string]interface{}{
					"tag": "via_group", "type": "udp", "server": "8.8.8.8", "detour": "my-auto",
				}},
			}},
		},
	})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if len(res.RuleTargetsMissing) != 0 || len(res.DNSDetoursMissing) != 0 {
		t.Fatalf("root node targets reported missing: rules %+v, dns %+v", res.RuleTargetsMissing, res.DNSDetoursMissing)
	}

	var cfg struct {
		DNS struct {
			Servers []map[string]interface{} `json:"servers"`
		} `json:"dns"`
		Route struct {
			Rules []map[string]interface{} `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatalf("parse: %v\n%s", err, res.ConfigJSON)
	}
	got := map[string]bool{}
	for _, r := range cfg.Route.Rules {
		if ob, _ := r["outbound"].(string); ob != "" {
			got[ob] = true
		}
	}
	for _, want := range []string{"my-vless", "my-auto", "home-ts"} {
		if !got[want] {
			t.Errorf("rule to %q missing in route.rules: %+v", want, cfg.Route.Rules)
		}
	}
	detours := map[string]string{}
	for _, s := range cfg.DNS.Servers {
		tag, _ := s["tag"].(string)
		d, _ := s["detour"].(string)
		detours[tag] = d
	}
	if detours["via_server"] != "my-vless" || detours["via_group"] != "my-auto" {
		t.Errorf("DNS detours = %+v, want via_server→my-vless, via_group→my-auto", detours)
	}
}

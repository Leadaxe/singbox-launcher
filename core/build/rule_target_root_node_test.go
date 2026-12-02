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

// SPEC 205 / L×Box 790: перехват тега. Правило и DNS-сервер выбрали корневой
// сервер «NL», потом подписка выше выпустила свой узел «NL», и сервер ушёл в
// «NL-2». «Узлы подписки под запретом» (владелец 03.12.2026): правило на
// «NL» в конфиг не попадает, DNS-сервер с detour «NL» выпадает, обе записи —
// `rule_target_not_root`; правило на «NL-2» (корневой сервер) остаётся.
func TestBuildWarnsWhenRuleTargetIsCapturedBySubscriptionNode(t *testing.T) {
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
			json.RawMessage(`{"tag":"NL","type":"vless","server":"198.51.100.7","server_port":443,"uuid":"00000000-0000-0000-0000-000000000001"}`),
			json.RawMessage(`{"tag":"NL-2","type":"vless","server":"203.0.113.9","server_port":443,"uuid":"00000000-0000-0000-0000-000000000002"}`),
		},
		NodeOrigins: map[string]NodeOrigin{
			"NL":   {SourceID: "sub", SourceLabel: "Provider", Container: true},
			"NL-2": {SourceID: "mine", SourceLabel: "NL"},
		},
	}
	r := state.NewInlineRule("Work", map[string]interface{}{"domain_suffix": []interface{}{"corp.example"}}, "NL")
	r.Enabled = true
	ok := state.NewInlineRule("Mine", map[string]interface{}{"domain_suffix": []interface{}{"mine.example"}}, "NL-2")
	ok.Enabled = true

	res, err := BuildConfig(BuildContext{
		Template: td,
		Cache:    cache,
		Preset: PresetMergeContext{
			Rules: []state.Rule{r, ok},
			DNS: state.DNSOptions{Servers: []state.DNSServer{
				{Kind: state.DNSServerKindUser, Tag: "work_dns", Enabled: true, Body: map[string]interface{}{
					"tag": "work_dns", "type": "udp", "server": "1.1.1.1", "detour": "NL",
				}},
			}},
		},
	})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	// Секция dns собирается первой (SPEC 129 Н10) — её запись идёт раньше.
	want := []TargetNotRoot{{Rule: "work_dns", Target: "NL", DNS: true}, {Rule: "Work", Target: "NL"}}
	if len(res.TargetsNotRoot) != len(want) {
		t.Fatalf("TargetsNotRoot = %+v, want %+v", res.TargetsNotRoot, want)
	}
	for i := range want {
		if res.TargetsNotRoot[i] != want[i] {
			t.Errorf("TargetsNotRoot[%d] = %+v, want %+v", i, res.TargetsNotRoot[i], want[i])
		}
	}
	if len(res.RuleTargetsMissing) != 0 || len(res.DNSDetoursMissing) != 0 {
		t.Errorf("captured target is not «missing»: rules %+v, dns %+v", res.RuleTargetsMissing, res.DNSDetoursMissing)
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
		t.Fatalf("parse: %v", err)
	}
	var targets []interface{}
	for _, rr := range cfg.Route.Rules {
		targets = append(targets, rr["outbound"])
	}
	if len(targets) != 1 || targets[0] != "NL-2" {
		t.Errorf("only the rule to the root server NL-2 must stay, got %+v", cfg.Route.Rules)
	}
	for _, srv := range cfg.DNS.Servers {
		if srv["tag"] == "work_dns" {
			t.Errorf("DNS server through a subscription node must be dropped: %+v", srv)
		}
	}
}

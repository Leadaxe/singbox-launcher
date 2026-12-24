package build

import (
	"encoding/json"
	"testing"

	state "singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// SPEC 204 (как в L×Box, задача 784): сборка целиком. Правило с целью,
// которой нет в конфиге, снимается при живом route.final и приходит в
// Result своим именем; route.final на несуществующий тег уходит на
// обязательное Направление шаблона;
// DNS-сервер с detour в никуда выпадает и тоже приходит в Result. Один
// прогон на все три ссылки: пропущенная доведёт ядро до отказа старта.
func TestBuildDropsDanglingRouteRefsLikeLxBox(t *testing.T) {
	td := &template.TemplateData{
		RawConfig:    json.RawMessage(`{}`),
		ParserConfig: `{"ParserConfig":{"outbounds":[{"tag":"vpn-1","type":"selector","required":true}]}}`,
		Config: map[string]json.RawMessage{
			"outbounds": json.RawMessage(`[{"tag":"direct-out","type":"direct"},{"tag":"vpn-1","type":"selector","outbounds":["direct-out"]}]`),
			"dns":       json.RawMessage(`{"servers":[]}`),
			"route":     json.RawMessage(`{"rules":[],"final":"vpn-deleted"}`),
		},
		ConfigOrder: []string{"outbounds", "dns", "route"},
	}
	ghost := state.NewInlineRule("Streaming", map[string]interface{}{"domain_suffix": []interface{}{"example.com"}}, "vpn-deleted")
	ghost.Enabled = true
	live := state.NewInlineRule("Local", map[string]interface{}{"domain_suffix": []interface{}{"lan"}}, "direct-out")
	live.Enabled = true

	res, err := BuildConfig(BuildContext{
		Template: td,
		Preset: PresetMergeContext{
			Rules: []state.Rule{ghost, live},
			DNS: state.DNSOptions{Servers: []state.DNSServer{
				{Kind: state.DNSServerKindUser, Tag: "direct_dns", Enabled: true, Body: map[string]interface{}{
					"tag": "direct_dns", "type": "local",
				}},
				{Kind: state.DNSServerKindUser, Tag: "proxy_dns", Enabled: true, Body: map[string]interface{}{
					"tag": "proxy_dns", "type": "udp", "server": "1.1.1.1", "detour": "vpn-gone",
				}},
			}},
		},
	})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}

	if len(res.RuleTargetsMissing) != 1 || res.RuleTargetsMissing[0] != (RuleTargetMissing{Rule: "Streaming", Target: "vpn-deleted"}) {
		t.Errorf("RuleTargetsMissing = %+v", res.RuleTargetsMissing)
	}
	if l := res.RouteFinalLost; l == nil || *l != (RouteFinalLoss{Final: "vpn-deleted", Reason: RouteFinalGone, Fallback: "vpn-1"}) {
		t.Errorf("RouteFinalLost = %+v", l)
	}
	if len(res.DNSDetoursMissing) != 1 || res.DNSDetoursMissing[0] != (DNSDetourMissing{Server: "proxy_dns", Detour: "vpn-gone"}) {
		t.Errorf("DNSDetoursMissing = %+v", res.DNSDetoursMissing)
	}

	var cfg struct {
		Route struct {
			Final string                   `json:"final"`
			Rules []map[string]interface{} `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatalf("parse: %v\n%s", err, res.ConfigJSON)
	}
	if cfg.Route.Final != "vpn-1" {
		t.Errorf("route.final = %q, want vpn-1", cfg.Route.Final)
	}
	for _, r := range cfg.Route.Rules {
		if r["outbound"] == "vpn-deleted" || r["outbound"] == "vpn-1" {
			t.Errorf("dangling rule kept or rerouted: %+v", r)
		}
	}
	if len(cfg.Route.Rules) != 1 || cfg.Route.Rules[0]["outbound"] != "direct-out" {
		t.Errorf("route.rules = %+v, want only the live rule", cfg.Route.Rules)
	}
}

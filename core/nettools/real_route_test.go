package nettools

import (
	"fmt"
	"testing"

	"singbox-launcher/core/services"
)

// TestRealRoute — the connection went by another rule: the way is its own. Another
// server of the same group is only another path.
func TestRealRoute(t *testing.T) {
	f := manyServers(10)
	four, text := 4, "rule_set=site"
	said := RouteReport{Outcome: OutcomeOK, Rule: &RouteRule{Index: &four, Text: &text, Action: "route"}, RuleSets: []string{"site", "all"},
		Route: &RouteView{Direction: "proxy-out", Exit: "s01"}, Path: []PathStep{{"proxy-out", "selector"}, {"s01", "vless"}},
		DNS: RouteDNS{Addresses: []string{"192.0.2.1"}}}
	stages := func(rule, action, outbound, selected string) map[uint32]services.ConnectionTestStage {
		return map[uint32]services.ConnectionTestStage{
			1: {ID: 1, Kind: "route", Attrs: map[string]string{"rule": rule, "action": action, "outbound": outbound}},
			2: {ID: 2, Kind: "group", Subject: "proxy-out", Attrs: map[string]string{"selected": "auto"}},
			3: {ID: 3, Kind: "group", Subject: "auto", Attrs: map[string]string{"selected": selected}},
		}
	}
	got, differs := RealRoute(said, stages("route[4] rule_set=site", "route(proxy-out)", "proxy-out", "s03"), f, map[string]string{"s03": "vless"})
	if differs || got.Route.Exit != "s03" || fmt.Sprint(got.Path) != "[{proxy-out } {auto urltest} {s03 vless}]" || len(got.RuleSets) != 2 {
		t.Errorf("another server of the group: %v %+v %v", differs, got.Route, got.Path)
	}
	got, differs = RealRoute(said, stages("final", "route(direct-out)", "direct-out", ""), f, nil)
	if !differs || !got.Route.Direct || !got.Rule.Final || got.RuleSets != nil || len(got.DNS.Addresses) != 1 {
		t.Errorf("another rule: %v %+v %+v", differs, got.Route, got.Rule)
	}
	if got, differs = RealRoute(said, nil, f, nil); differs || got.Route.Exit != "s01" {
		t.Errorf("the connection did not reach the rules: %v %+v", differs, got.Route)
	}
}

package build

import (
	"encoding/json"
	"testing"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// partsStateRules — Before, правило из трёх частей, After (контракт 1.1.215).
func partsStateRules(partsBody string) []corestate.Rule {
	num := func(n int) *int { return &n }
	return []corestate.Rule{
		{Kind: corestate.RuleKindInline, Name: "Before", Enabled: true, Num: num(1000), Body: json.RawMessage(`{"domain_suffix":["b.example.com"],"outbound":"direct-out"}`)},
		{Kind: corestate.RuleKindInline, Name: "Parts", Enabled: true, Num: num(1001), Body: json.RawMessage(partsBody)},
		{Kind: corestate.RuleKindInline, Name: "After", Enabled: true, Num: num(1002), Body: json.RawMessage(`{"domain_suffix":["a.example.com"],"outbound":"direct-out"}`)},
	}
}

const partsBodyOK = `[{"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"},` +
	`{"ip_cidr":["192.0.2.2/32"],"action":"route-options","override_address":"2001:db8::2"},` +
	`{"ip_cidr":["2001:db8::/32"],"action":"route","outbound":"warp-v6"}]`

func resolveParts(t *testing.T, body string, templateTags []string) ResolvedRoute {
	t.Helper()
	return ResolveRouteTagged(&corestate.State{Rules: partsStateRules(body)}, &template.TemplateData{},
		paths.DataDir(t.TempDir()), nil, template.TargetSpec{}, nil, nil, templateTags)
}

// Части выпускаются подряд на месте записи, как есть, одной группой.
func TestResolveRuleParts(t *testing.T) {
	route := resolveParts(t, partsBodyOK, nil)
	if len(route.Rules) != 5 {
		t.Fatalf("правил %d, ожидалось 5", len(route.Rules))
	}
	if route.Rules[0].Name != "Before" || route.Rules[4].Name != "After" {
		t.Errorf("соседи не на месте: %q … %q", route.Rules[0].Name, route.Rules[4].Name)
	}
	g := route.Rules[1].group
	for i := 1; i <= 3; i++ {
		r := route.Rules[i]
		if r.Name != "Parts" || r.group == 0 || r.group != g {
			t.Errorf("часть %d: name=%q group=%d", i, r.Name, r.group)
		}
	}
	if route.Rules[1].Body["action"] != "route-options" || route.Rules[1].Body["outbound"] != nil {
		t.Errorf("часть 1 переписана: %v", route.Rules[1].Body)
	}
	if route.Rules[3].Body["outbound"] != "warp-v6" {
		t.Errorf("часть 3: %v", route.Rules[3].Body)
	}
	if route.Rules[0].group != 0 || route.Rules[4].group != 0 {
		t.Error("у обычного правила группа")
	}
}

// Рукописный rule_set одной части на невыпущенный набор снимает всё правило.
func TestResolveRulePartsDanglingRuleSet(t *testing.T) {
	body := `[{"rule_set":"nope","action":"route-options","override_address":"2001:db8::1"},{"ip_cidr":["2001:db8::/32"],"outbound":"direct-out"}]`
	route := resolveParts(t, body, []string{})
	if len(route.Rules) != 2 || route.Rules[0].Name != "Before" || route.Rules[1].Name != "After" {
		t.Fatalf("правило с висячим rule_set в части не снято целиком: %+v", route.Rules)
	}
}

// Часть с `refs` — правило не выпускается целиком (строка журнала).
func TestResolveRulePartsRefs(t *testing.T) {
	body := `[{"refs":["https://example.com/x.srs"],"outbound":"direct-out"},{"ip_cidr":["2001:db8::/32"],"outbound":"direct-out"}]`
	route := resolveParts(t, body, nil)
	if len(route.Rules) != 2 {
		t.Fatalf("правило с refs в части выпущено: %+v", route.Rules)
	}
}

// Висячая цель одной части снимает всю группу одной записью; правило вне
// группы с той же висячей целью снимается само по себе.
func TestCleanDanglingRulePartsGroup(t *testing.T) {
	routeRaw := json.RawMessage(`{"rules":[
	 {"domain_suffix":["b.example.com"],"outbound":"direct-out"},
	 {"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"},
	 {"ip_cidr":["2001:db8::/32"],"action":"route","outbound":"warp-v6"},
	 {"domain_suffix":["a.example.com"],"outbound":"direct-out"}]}`)
	finalTags := map[string]bool{"direct-out": true}
	out, _, dropped, err := CleanDanglingOutboundsInRouteRules(routeRaw, finalTags, DanglingRuleOptions{
		Names:  []string{"Before", "Parts", "Parts", "After"},
		Groups: []int{0, 2, 2, 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	var route struct {
		Rules []map[string]interface{} `json:"rules"`
	}
	if err := json.Unmarshal(out, &route); err != nil {
		t.Fatal(err)
	}
	if len(route.Rules) != 2 {
		t.Fatalf("осталось %d правил, ожидалось 2 (Before, After): %v", len(route.Rules), route.Rules)
	}
	if len(dropped) != 1 || dropped[0].Rule != "Parts" || dropped[0].Target != "warp-v6" {
		t.Errorf("записи о снятом: %+v", dropped)
	}
}

// Цель части — узел подписки: снимается вся группа, одна запись.
func TestDropRouteTargetsNotRootGroup(t *testing.T) {
	routeRaw := json.RawMessage(`{"rules":[
	 {"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"},
	 {"ip_cidr":["2001:db8::/32"],"outbound":"sub-node"},
	 {"domain_suffix":["a.example.com"],"outbound":"direct-out"}]}`)
	out, names, groups, notRoot := dropRouteTargetsNotRoot(routeRaw, []string{"Parts", "Parts", "After"}, []int{1, 1, 0}, map[string]bool{"sub-node": true})
	var route struct {
		Rules []map[string]interface{} `json:"rules"`
	}
	if err := json.Unmarshal(out, &route); err != nil {
		t.Fatal(err)
	}
	if len(route.Rules) != 1 || len(names) != 1 || names[0] != "After" || len(groups) != 1 {
		t.Fatalf("осталось %v / %v", route.Rules, names)
	}
	if len(notRoot) != 1 || notRoot[0].Rule != "Parts" {
		t.Errorf("записи: %+v", notRoot)
	}
}

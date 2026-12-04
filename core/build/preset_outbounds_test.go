package build

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/template"
)

// === applyOutboundUpdate (typed field-merge) ================================

func TestApplyOutboundUpdate_FiltersReplace(t *testing.T) {
	target := configtypes.Direction{
		Tag: "x", Type: "selector",
		Filters: map[string]interface{}{"old": true},
	}
	patch := configtypes.Direction{
		Filters: map[string]interface{}{"new": true},
	}
	out := applyOutboundUpdate(target, patch)
	if _, hasOld := out.Filters["old"]; hasOld {
		t.Fatalf("expected old filter replaced, got %+v", out.Filters)
	}
	if out.Filters["new"] != true {
		t.Fatalf("expected new filter present, got %+v", out.Filters)
	}
}

func TestApplyOutboundUpdate_OptionsPerKeyReplace(t *testing.T) {
	target := configtypes.Direction{
		Tag: "x", Type: "selector",
		Options: map[string]interface{}{
			"default":  "a",
			"interval": "5m",
		},
	}
	patch := configtypes.Direction{
		Options: map[string]interface{}{"default": "b"},
	}
	out := applyOutboundUpdate(target, patch)
	if out.Options["default"] != "b" {
		t.Fatalf("expected default=b, got %v", out.Options["default"])
	}
	if out.Options["interval"] != "5m" {
		t.Fatalf("expected interval preserved, got %v", out.Options["interval"])
	}
}

// Регрессия issue #91: залипший в state.json nil читается как "оверрайда нет"
// (значение берётся из base), а не как живое значение. Иначе emitter выдавал
// "interval":null и sing-box падал: invalid duration "".
func TestApplyOutboundUpdate_NilOptionFallsBackToBase(t *testing.T) {
	target := configtypes.Direction{
		Tag: "auto", Type: "urltest",
		Options: map[string]interface{}{
			"url":       "https://cp.cloudflare.com/generate_204",
			"interval":  "5m",
			"tolerance": 100,
		},
	}
	patch := configtypes.Direction{
		Options: map[string]interface{}{
			"interval":  nil,
			"tolerance": nil,
			"url":       nil,
		},
	}
	out := applyOutboundUpdate(target, patch)
	if out.Options["interval"] != "5m" {
		t.Fatalf("expected interval from base 5m, got %#v", out.Options["interval"])
	}
	if out.Options["url"] != "https://cp.cloudflare.com/generate_204" {
		t.Fatalf("expected url from base, got %#v", out.Options["url"])
	}
	// cloneOptions гоняет map через JSON, поэтому 100 приезжает float64.
	if v, ok := out.Options["tolerance"].(float64); !ok || v != 100 {
		t.Fatalf("expected tolerance from base 100, got %#v", out.Options["tolerance"])
	}
	for _, k := range []string{"interval", "tolerance", "url"} {
		if v, ok := out.Options[k]; ok && v == nil {
			t.Fatalf("option %q must never survive merge as nil", k)
		}
	}
}

// nil для ключа, которого нет в base, не должен создавать ключ со значением nil.
func TestApplyOutboundUpdate_NilOptionAbsentInBaseNotCreated(t *testing.T) {
	target := configtypes.Direction{
		Tag: "auto", Type: "urltest",
		Options: map[string]interface{}{"interval": "5m"},
	}
	patch := configtypes.Direction{
		Options: map[string]interface{}{"tolerance": nil},
	}
	out := applyOutboundUpdate(target, patch)
	if v, ok := out.Options["tolerance"]; ok {
		t.Fatalf("expected tolerance absent, got %#v", v)
	}
}

func TestApplyOutboundUpdate_AddOutboundsUnion(t *testing.T) {
	target := configtypes.Direction{
		Tag: "x", AddOutbounds: []string{"a", "b"},
	}
	patch := configtypes.Direction{AddOutbounds: []string{"b", "c"}}
	out := applyOutboundUpdate(target, patch)
	want := []string{"a", "b", "c"}
	if len(out.AddOutbounds) != len(want) {
		t.Fatalf("expected %v got %v", want, out.AddOutbounds)
	}
	for i := range want {
		if out.AddOutbounds[i] != want[i] {
			t.Fatalf("expected %v got %v", want, out.AddOutbounds)
		}
	}
}

func TestApplyOutboundUpdate_TagAndTypeImmutable(t *testing.T) {
	target := configtypes.Direction{Tag: "original", Type: "selector"}
	// patch.Type ignored (loader would have already cleared it for update).
	patch := configtypes.Direction{Tag: "overridden", Type: "urltest"}
	out := applyOutboundUpdate(target, patch)
	if out.Tag != "original" {
		t.Fatalf("Tag should be immutable, got %q", out.Tag)
	}
	if out.Type != "selector" {
		t.Fatalf("Type should be immutable, got %q", out.Type)
	}
}

// === CleanDanglingOutboundsInRouteRules ===================================

// Как в L×Box (задача 784, решение владельца 02.12.2026): правило с целью,
// которой нет в конфиге, снимается даже при живом route.final и называется
// своим именем в rule_target_missing; правило на группу, которую сборка не
// написала, уводится на route.final.
func TestClean_DanglingRuleDroppedEvenWithFinal(t *testing.T) {
	routeRaw := json.RawMessage(`{
		"rules": [
			{"domain": "example.com", "outbound": "missing"},
			{"domain": "good.com",    "outbound": "direct-out"},
			{"domain": "nameless.com", "outbound": "gone-too"},
			{"domain": "grp.com",     "outbound": "empty-group"}
		],
		"final": "direct-out"
	}`)
	finalTags := map[string]bool{"direct-out": true}
	out, _, dropped, err := CleanDanglingOutboundsInRouteRules(routeRaw, finalTags, DanglingRuleOptions{
		Names:         []string{"My rule"},
		DroppedGroups: map[string]bool{"empty-group": true},
		Final:         "direct-out",
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := []RuleTargetMissing{{Rule: "My rule", Target: "missing"}, {Rule: "Route rule #2", Target: "gone-too"}}
	if len(dropped) != len(want) || dropped[0] != want[0] || dropped[1] != want[1] {
		t.Fatalf("dropped = %+v, want %+v", dropped, want)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	rules := got["rules"].([]interface{})
	if len(rules) != 2 {
		t.Fatalf("expected 2 rules kept, got %d: %v", len(rules), rules)
	}
	if r := rules[0].(map[string]interface{}); r["domain"] != "good.com" {
		t.Fatalf("rule kept by mistake: %+v", r)
	}
	if r := rules[1].(map[string]interface{}); r["domain"] != "grp.com" || r["outbound"] != "direct-out" {
		t.Fatalf("rule on a group that was not built must go to route.final: %+v", r)
	}
}

func TestClean_SentinelPreserved(t *testing.T) {
	routeRaw := json.RawMessage(`{
		"rules": [
			{"domain": "ads.example", "outbound": "reject"},
			{"domain": "drop.example", "outbound": "block"},
			{"protocol": "dns",        "outbound": "dns-out"}
		]
	}`)
	finalTags := map[string]bool{"direct-out": true} // none of the sentinels included
	out, warns, _, _ := CleanDanglingOutboundsInRouteRules(routeRaw, finalTags, DanglingRuleOptions{Final: "direct-out"})
	if len(warns) != 0 {
		t.Fatalf("sentinel-tagged rules should not warn, got %v", warns)
	}
	var got map[string]interface{}
	_ = json.Unmarshal(out, &got)
	rules := got["rules"].([]interface{})
	if len(rules) != 3 {
		t.Fatalf("expected all 3 sentinel rules kept, got %d", len(rules))
	}
}

func TestClean_RuleWithoutOutbound_KeptUntouched(t *testing.T) {
	// Action-based rule (no outbound field) — e.g. {"action": "reject", ...}.
	routeRaw := json.RawMessage(`{
		"rules": [
			{"domain": "x.example", "action": "reject"}
		]
	}`)
	finalTags := map[string]bool{"direct-out": true}
	out, warns, _, _ := CleanDanglingOutboundsInRouteRules(routeRaw, finalTags, DanglingRuleOptions{Final: "direct-out"})
	if len(warns) != 0 {
		t.Fatalf("rules without outbound should be untouched, got warnings %v", warns)
	}
	var got map[string]interface{}
	_ = json.Unmarshal(out, &got)
	rules := got["rules"].([]interface{})
	if len(rules) != 1 {
		t.Fatalf("expected rule kept, got %d", len(rules))
	}
}

// === ExpandPresetOutbounds (vars + if/if_or) ===============================

func TestExpand_IfFiltersEntries(t *testing.T) {
	preset := &template.Preset{
		ID: "p",
		Vars: []template.PresetVar{
			{Name: "geoip", Type: "bool", Default: "false"},
		},
		Outbounds: []template.PresetOutbound{
			{Mode: "add", Tag: "always", Type: "selector"},
			{Mode: "add", Tag: "guarded", Type: "selector", If: []string{"geoip"}},
		},
	}
	// Default geoip=false → second entry filtered.
	entries, _ := ExpandPresetOutbounds(preset, nil, template.TargetSpec{GOOS: "darwin", GOARCH: "amd64"}.Normalized())
	if len(entries) != 1 || entries[0].Config.Tag != "always" {
		t.Fatalf("expected only 'always' entry, got %+v", entries)
	}
	// User overrides geoip=true → both entries.
	entries2, _ := ExpandPresetOutbounds(preset, map[string]string{"geoip": "true"}, template.TargetSpec{GOOS: "darwin", GOARCH: "amd64"}.Normalized())
	if len(entries2) != 2 {
		t.Fatalf("expected 2 entries with geoip=true, got %d", len(entries2))
	}
}

func TestExpand_VarSubstitutionInOptions(t *testing.T) {
	preset := &template.Preset{
		ID: "p",
		Vars: []template.PresetVar{
			{Name: "out", Type: "outbound", Default: "direct-out"},
		},
		Outbounds: []template.PresetOutbound{
			{Mode: "add", Tag: "x", Type: "selector",
				Options: map[string]interface{}{"default": "@out"}},
		},
	}
	entries, warns := ExpandPresetOutbounds(preset, map[string]string{"out": "proxy-out"}, template.TargetSpec{GOOS: "darwin", GOARCH: "amd64"}.Normalized())
	if len(warns) != 0 || len(entries) != 1 {
		t.Fatalf("expected 1 entry no warnings, got warns=%v entries=%+v", warns, entries)
	}
	if entries[0].Config.Options["default"] != "proxy-out" {
		t.Fatalf("expected default=proxy-out after substitution, got %v",
			entries[0].Config.Options["default"])
	}
}

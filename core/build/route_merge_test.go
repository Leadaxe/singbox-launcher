package build

import (
	"encoding/json"
	"testing"
)

func unmarshalRoute(t *testing.T, raw json.RawMessage) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal: %v\nraw: %s", err, raw)
	}
	return m
}

// TestMergeRouteSection_TemplateRulesPreserved — шаблонные rules / rule_set
// сохраняются (НЕ replace), даже если custom-rules пустые.
func TestMergeRouteSection_TemplateRulesPreserved(t *testing.T) {
	tmpl := json.RawMessage(`{
		"rules": [{"protocol":"dns","action":"hijack-dns"}],
		"rule_set": [{"tag":"ru","type":"inline"}],
		"final": "proxy-out"
	}`)
	got, err := MergeRouteSection(tmpl, RouteConfig{})
	if err != nil {
		t.Fatalf("MergeRouteSection: %v", err)
	}
	m := unmarshalRoute(t, got)

	rules, _ := m["rules"].([]interface{})
	if len(rules) != 1 {
		t.Errorf("template rules must remain: %v", rules)
	}
	rsets, _ := m["rule_set"].([]interface{})
	if len(rsets) != 1 {
		t.Errorf("template rule_set must remain: %v", rsets)
	}
	if got, _ := m["final"].(string); got != "proxy-out" {
		t.Errorf("template final must remain when cfg.FinalOutbound empty: %q", got)
	}
}

// TestMergeRouteSection_FinalOverride — cfg.FinalOutbound перезаписывает шаблон.
func TestMergeRouteSection_FinalOverride(t *testing.T) {
	tmpl := json.RawMessage(`{"final":"old"}`)
	cfg := RouteConfig{FinalOutbound: "new"}
	got, _ := MergeRouteSection(tmpl, cfg)
	m := unmarshalRoute(t, got)
	if got, _ := m["final"].(string); got != "new" {
		t.Errorf("FinalOutbound must override: got %q", got)
	}
}

// TestMergeRouteSection_OmitDefaultDomainResolver — ключ удаляется при флаге.
func TestMergeRouteSection_OmitDefaultDomainResolver(t *testing.T) {
	tmpl := json.RawMessage(`{"default_domain_resolver":"local"}`)
	cfg := RouteConfig{OmitDefaultDomainResolver: true}
	got, _ := MergeRouteSection(tmpl, cfg)
	m := unmarshalRoute(t, got)
	if _, has := m["default_domain_resolver"]; has {
		t.Errorf("default_domain_resolver must be removed when Omit=true: %v", m)
	}
}

// TestMergeRouteSection_DefaultDomainResolverOverride — переопределение значения.
func TestMergeRouteSection_DefaultDomainResolverOverride(t *testing.T) {
	tmpl := json.RawMessage(`{"default_domain_resolver":"old"}`)
	cfg := RouteConfig{DefaultDomainResolver: "new"}
	got, _ := MergeRouteSection(tmpl, cfg)
	m := unmarshalRoute(t, got)
	if got, _ := m["default_domain_resolver"].(string); got != "new" {
		t.Errorf("DefaultDomainResolver must override: got %q", got)
	}
}

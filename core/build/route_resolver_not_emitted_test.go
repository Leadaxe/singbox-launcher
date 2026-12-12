package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// SPEC 212: резолвер по умолчанию на DNS-сервер, которого в собранной секции
// dns нет (группа опустела, сервер выключен), переводится на первый сервер.
func TestRouteResolverNotEmittedMovesToFirstServer(t *testing.T) {
	dns := dnsEmittedServersOf(`{"servers":[{"tag":"local_dns_resolver","type":"local"},{"tag":"google_doh","type":"https"}]}`)

	got := func(route string, d dnsEmittedServers) map[string]interface{} {
		var m map[string]interface{}
		if err := json.Unmarshal(d.healRouteResolver(json.RawMessage(route)), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	if r, _ := got(`{"default_domain_resolver":"dns_shield"}`, dns)["default_domain_resolver"].(string); r != "local_dns_resolver" {
		t.Errorf("строка: %q, want local_dns_resolver", r)
	}
	obj, _ := got(`{"default_domain_resolver":{"server":"dns_shield","disable_optimistic_cache":true}}`, dns)["default_domain_resolver"].(map[string]interface{})
	if obj["server"] != "local_dns_resolver" || obj["disable_optimistic_cache"] != true {
		t.Errorf("объект: %v", obj)
	}
	if r, _ := got(`{"default_domain_resolver":"google_doh"}`, dns)["default_domain_resolver"].(string); r != "google_doh" {
		t.Errorf("сервер в конфиге тронут: %q", r)
	}
	if _, has := got(`{"default_domain_resolver":"dns_shield"}`, dnsEmittedServersOf(`{"servers":[]}`))["default_domain_resolver"]; has {
		t.Error("серверов нет: ключ должен сняться")
	}
	// Секция dns не собиралась — route не трогается.
	raw := json.RawMessage(`{"default_domain_resolver":"dns_shield"}`)
	if out := (dnsEmittedServers{}).healRouteResolver(raw); string(out) != string(raw) {
		t.Errorf("без секции dns: %s", out)
	}
}

// Полная сборка на боевом шаблоне: `dns_shield` включена, все её участники
// выключены, а резолвер по умолчанию и Final указывают на неё. Группа в
// конфиг не попадает — ни одна ссылка не должна остаться висячей.
func TestBuildShieldEmptiedKeepsNoDanglingRefs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Skipf("боевой шаблон недоступен: %v", err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatalf("шаблон не загрузился: %v", err)
	}
	target := template.LocalTarget()
	vars := map[string]string{
		"clash_secret":                "golden-secret",
		"proxy_in_password":           "golden-password",
		"dns_final":                   "dns_shield",
		"dns_default_domain_resolver": "dns_shield",
	}
	dns := corestate.DNSOptions{Servers: []corestate.DNSServer{{Kind: corestate.DNSServerKindTemplate, Tag: "dns_shield", Enabled: true}}}
	for _, m := range []string{"google_udp", "cloudflare_udp", "opendns_udp", "google_doh", "google_dot", "cloudflare_dot", "quad9_doh"} {
		dns.Servers = append(dns.Servers, corestate.DNSServer{Kind: corestate.DNSServerKindTemplate, Tag: m, Enabled: false})
	}
	res, err := BuildConfig(BuildContext{
		Template: td,
		Vars:     vars,
		Cache:    wizardTemplateCache(),
		DNS:      DNSConfig{Final: "dns_shield"},
		Target:   target,
		Preset: PresetMergeContext{
			Target:              target,
			Presets:             td.Presets,
			DNS:                 dns,
			TemplateDNSDefaults: parseGoldenTemplateDNSDefaults(td),
			GlobalVars:          vars,
			TemplateVars:        td.Vars,
			DNSServerVars:       td.DNSServerVars,
		},
	})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	var cfg struct {
		DNS struct {
			Final   string                   `json:"final"`
			Servers []map[string]interface{} `json:"servers"`
		} `json:"dns"`
		Route map[string]interface{} `json:"route"`
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatalf("конфиг не разобрался: %v", err)
	}
	tags := map[string]bool{}
	for _, s := range cfg.DNS.Servers {
		tag, _ := s["tag"].(string)
		tags[tag] = true
	}
	if tags["dns_shield"] {
		t.Fatal("группа без участников попала в конфиг")
	}
	if !tags[cfg.DNS.Final] {
		t.Errorf("dns.final %q не в конфиге", cfg.DNS.Final)
	}
	resolver, _ := resolverTarget(cfg.Route["default_domain_resolver"])
	if resolver == "" || !tags[resolver] {
		t.Errorf("route.default_domain_resolver %q не в конфиге (серверы: %v)", resolver, tags)
	}
}

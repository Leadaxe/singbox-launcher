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
// dns нет (группа опустела, сервер выключен), переводится на умолчание
// шаблона, иначе на первый сервер не hosts/fakeip.
func TestRouteResolverNotEmittedReplacement(t *testing.T) {
	const servers = `{"servers":[{"tag":"my_hosts","type":"hosts"},{"tag":"fake","type":"fakeip"},{"tag":"google_doh","type":"https"},{"tag":"local_dns_resolver","type":"local"}]}`

	got := func(route string, d dnsEmittedServers) map[string]interface{} {
		var m map[string]interface{}
		if err := json.Unmarshal(d.healRouteResolver(json.RawMessage(route)), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	// Умолчание шаблона в конфиге — берётся оно, хотя стоит не первым.
	dns := dnsEmittedServersOf(servers, "local_dns_resolver")
	if r, _ := got(`{"default_domain_resolver":"dns_shield"}`, dns)["default_domain_resolver"].(string); r != "local_dns_resolver" {
		t.Errorf("умолчание шаблона: %q, want local_dns_resolver", r)
	}
	obj, _ := got(`{"default_domain_resolver":{"server":"dns_shield","disable_optimistic_cache":true}}`, dns)["default_domain_resolver"].(map[string]interface{})
	if obj["server"] != "local_dns_resolver" || obj["disable_optimistic_cache"] != true {
		t.Errorf("объект: %v", obj)
	}
	if r, _ := got(`{"default_domain_resolver":"google_doh"}`, dns)["default_domain_resolver"].(string); r != "google_doh" {
		t.Errorf("сервер в конфиге тронут: %q", r)
	}

	// Умолчания шаблона в конфиге нет — первый сервер не hosts и не fakeip.
	for _, tmpl := range []string{"", "missing", "my_hosts"} {
		dns = dnsEmittedServersOf(servers, tmpl)
		if r, _ := got(`{"default_domain_resolver":"dns_shield"}`, dns)["default_domain_resolver"].(string); r != "google_doh" {
			t.Errorf("умолчание шаблона %q: %q, want google_doh", tmpl, r)
		}
	}

	// Подходящих серверов нет — ключ снимается.
	dns = dnsEmittedServersOf(`{"servers":[{"tag":"my_hosts","type":"hosts"},{"tag":"fake","type":"fakeip"}]}`, "")
	if _, has := got(`{"default_domain_resolver":"dns_shield"}`, dns)["default_domain_resolver"]; has {
		t.Error("подходящих нет: ключ должен сняться")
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
	// Узел и endpoint со своим `domain_resolver` на ту же группу — строкой и
	// объектом.
	cache := wizardTemplateCache()
	cache.Outbounds = append(cache.Outbounds,
		json.RawMessage(`{"type":"vless","tag":"node-b","server":"example.com","server_port":443,"uuid":"00000000-0000-0000-0000-000000000002","domain_resolver":"dns_shield"}`))
	cache.Endpoints = append(cache.Endpoints,
		json.RawMessage(`{"type":"wireguard","tag":"wg-b","address":["10.0.0.2/32"],"private_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","peers":[{"address":"example.org","port":51820,"public_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","allowed_ips":["0.0.0.0/0"]}],"domain_resolver":{"server":"dns_shield","strategy":"ipv4_only"}}`))
	res, err := BuildConfig(BuildContext{
		Template: td,
		Vars:     vars,
		Cache:    cache,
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
		Route     map[string]interface{}   `json:"route"`
		Outbounds []map[string]interface{} `json:"outbounds"`
		Endpoints []map[string]interface{} `json:"endpoints"`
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
	seen := 0
	for _, list := range [][]map[string]interface{}{cfg.Outbounds, cfg.Endpoints} {
		for _, node := range list {
			if node["tag"] != "node-b" && node["tag"] != "wg-b" {
				continue
			}
			seen++
			// Узел переводится на резолвер по умолчанию этого конфига.
			r, _ := resolverTarget(node["domain_resolver"])
			if r == "" || r != resolver {
				t.Errorf("узел %v: domain_resolver %q, want резолвер маршрута %q", node["tag"], r, resolver)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("фикстура: в конфиге %d из 2 узлов с domain_resolver", seen)
	}
}

// Секция шаблона (массив узлов): запись с резолвером на сервер вне конфига
// лечится, остальные и нетронутая секция — теми же байтами.
func TestNodeResolversInSectionNotEmitted(t *testing.T) {
	dns := dnsEmittedServersOf(`{"servers":[{"tag":"first","type":"udp"},{"tag":"local_dns_resolver","type":"local"}]}`, "")
	dns.routeResolver = "local_dns_resolver"
	raw := json.RawMessage(`[{"tag":"a","domain_resolver":"dns_shield"},{"tag":"b","domain_resolver":"local_dns_resolver"},{"tag":"c"}]`)
	var got []map[string]interface{}
	if err := json.Unmarshal(dns.healNodeResolversInSection(raw, "outbounds"), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0]["domain_resolver"] != "local_dns_resolver" || got[1]["domain_resolver"] != "local_dns_resolver" || got[2]["tag"] != "c" {
		t.Errorf("секция: %v", got)
	}
	clean := json.RawMessage(`[{"tag":"b","domain_resolver":"local_dns_resolver"}]`)
	if out := dns.healNodeResolversInSection(clean, "outbounds"); string(out) != string(clean) {
		t.Errorf("нетронутая секция изменилась: %s", out)
	}
	// Резолвера по умолчанию в конфиге нет — ключ узла снимается.
	dns.routeResolver = ""
	got = nil
	if err := json.Unmarshal(dns.healNodeResolversInSection(raw, "outbounds"), &got); err != nil {
		t.Fatal(err)
	}
	if _, has := got[0]["domain_resolver"]; has || got[1]["domain_resolver"] != "local_dns_resolver" {
		t.Errorf("без резолвера маршрута: %v", got)
	}
}

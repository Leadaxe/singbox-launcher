package build

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// Сохранённые правила и настройки, которые новое ядро отвергает вместе со
// всем конфигом, доходят до него в форме, которую оно грузит; на прежнем ядре
// остаются как есть. Оба пути: сборка и готовый конфиг для другого ядра.
func TestConfigFitsCoreRuleAndFragmentChanges(t *testing.T) {
	prev := CoreVersionForTarget
	defer func() { CoreVersionForTarget = prev }()

	const dnsRules = `[{"domain":["a.com"],"action":"reject","server":"l","match_response":true},
			{"domain":["b.com"],"action":"route-options","server":"l","disable_cache":true}]`
	const src = `{
		"dns":{"servers":[{"type":"local","tag":"l"}],"rules":` + dnsRules + `},
		"outbounds":[{"type":"direct","tag":"direct-out"},
			{"type":"trojan","tag":"n","server":"192.0.2.1","server_port":443,"password":"x",
			 "tls":{"enabled":true,"fragment":true,"record_fragment":true}}],
		"route":{"final":"direct-out","rules":[
			{"domain":["a.com"],"invert":true,"rule_set_ip_cidr_match_source":true,"action":"reject","method":"drop","outbound":"direct-out","comment":"x"},
			{"network_type":["wifi"],"action":"route-options","outbound":"direct-out","udp_timeout":"1m","tls_fragment":true,"tls_record_fragment":true},
			{"type":"logical","mode":"or","rules":[{"protocol":"tailscale"},{"port":[53]}],"outbound":"direct-out"},
			{"action":"sniff","sniffer":["tls","tailscale"]},
			{"domain":["c.com"],"comment":"x","outbound":"direct-out","tls_fragment":true,"tls_record_fragment":true}]}}`

	type m = map[string]interface{}
	parse := func(raw []byte) (rules, dns []interface{}, tls m) {
		t.Helper()
		var c struct {
			DNS       m   `json:"dns"`
			Route     m   `json:"route"`
			Outbounds []m `json:"outbounds"`
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		for _, o := range c.Outbounds {
			if o["tag"] == "n" {
				tls = o["tls"].(m)
			}
		}
		rules, _ = c.Route["rules"].([]interface{})
		dns, _ = c.DNS["rules"].([]interface{})
		return rules, dns, tls
	}
	list := func(v ...interface{}) []interface{} { return v }

	var userDNS []state.DNSRule
	var bodies []m
	if err := json.Unmarshal([]byte(dnsRules), &bodies); err != nil {
		t.Fatal(err)
	}
	for _, body := range bodies {
		userDNS = append(userDNS, state.DNSRule{Kind: state.DNSRuleKindUser, Enabled: true, Body: body})
	}

	for version, proto := range map[string]string{
		"1.14.10-lx.57": "tailscale", "1.15.0-lx.1-rc.5": "tailscale",
		"1.15.0-lx.1-rc.6": "tailscale-disco", "": "tailscale",
	} {
		newCore := proto != "tailscale"
		wantRules := list(
			m{"domain": list("a.com"), "invert": true, "rule_set_ip_cidr_match_source": true, "action": "reject", "method": "drop"},
			m{"network_type": list("wifi"), "action": "route-options", "udp_timeout": "1m", "tls_record_fragment": true},
			m{"type": "logical", "mode": "or", "rules": list(m{"protocol": proto}, m{"port": list(53.0)}), "outbound": "direct-out"},
			m{"action": "sniff", "sniffer": list("tls", proto)},
			// Ключ чужого действия ядро отвергало и раньше — не трогается.
			m{"domain": list("c.com"), "comment": "x", "outbound": "direct-out", "tls_fragment": true, "tls_record_fragment": true},
		)
		wantTLS := m{"enabled": true, "fragment": true, "record_fragment": true}
		if newCore {
			delete(wantTLS, "fragment")
			delete(wantRules[4].(m), "tls_fragment")
		}
		wantDNS := list(
			m{"domain": list("a.com"), "action": "reject", "match_response": true},
			m{"domain": list("b.com"), "action": "route-options", "disable_cache": true},
		)

		CoreVersionForTarget = func(template.TargetSpec) string { return version }
		res, err := BuildConfig(BuildContext{
			Template: minimalTemplateData(t, src),
			DNS:      DNSConfig{Servers: []json.RawMessage{json.RawMessage(`{"type":"local","tag":"l"}`)}},
			Preset:   PresetMergeContext{DNS: state.DNSOptions{Rules: userDNS}},
		})
		if err != nil {
			t.Fatal(err)
		}
		for path, raw := range map[string][]byte{
			"build": res.ConfigJSON,
			"ready": config.GateConfigJSONForCore([]byte(src), version),
		} {
			rules, dns, tls := parse(raw)
			if !reflect.DeepEqual(rules, wantRules) || !reflect.DeepEqual(dns, wantDNS) || !reflect.DeepEqual(tls, wantTLS) {
				t.Errorf("%s, core %q:\n%v\n%v\n%v", path, version, rules, dns, tls)
			}
		}
	}

	// Переключатели шаблона TLS fragment + TLS record fragment.
	CoreVersionForTarget = func(template.TargetSpec) string { return "1.15.0-lx.1-rc.6" }
	res, err := BuildConfig(BuildContext{
		Template: minimalTemplateData(t, `{"outbounds":[],"route":{}}`),
		Vars:     map[string]string{"tls_fragment": "true", "tls_record_fragment": "true"},
		Cache: &ParsedCache{Outbounds: []json.RawMessage{json.RawMessage(
			`{"type":"trojan","tag":"n","server":"192.0.2.1","server_port":443,"password":"x","tls":{"enabled":true}}`)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(res.ConfigJSON); !strings.Contains(s, `"record_fragment"`) || strings.Contains(s, `"fragment"`) {
		t.Errorf("both switches on: %s", s)
	}
}

// Какие ключи ядро знает у правила, зависит от вида правила, секции и версии;
// правило, потерявшее последнее условие, перехватило бы всё и не идёт вовсе.
func TestConfigFitsCoreRuleKeysByKindAndVersion(t *testing.T) {
	const c14, rc5, rc6 = "1.14.10-lx.57", "1.15.0-lx.1-rc.5", "1.15.0-lx.1-rc.6"
	const sub = `"type":"logical","mode":"or","rules":[{"domain":["a"]},{"domain":["b"]}]`
	for _, c := range []struct{ version, section, rule, want string }{
		{c14, "route", `{` + sub + `,"invert":true,"action":"reject","domain":["z"],"rule_set_ip_cidr_match_source":true}`, `{` + sub + `,"invert":true,"action":"reject"}`},
		{c14, "route", `{"domain":["a"],"mode":"or","rules":[],"client":["x"],"action":"reject"}`, `{"domain":["a"],"client":["x"],"action":"reject"}`},
		{c14, "dns", `{"domain":["a"],"client":["x"],"action":"reject"}`, `{"domain":["a"],"action":"reject"}`},
		{c14, "route", `{"domain":["a"],"gateway_mac_address":["m"],"dns_server_address":{},"action":"reject"}`, `{"domain":["a"],"action":"reject"}`},
		{rc5, "route", `{"domain":["a"],"gateway_mac_address":["m"],"dns_server_address":{},"action":"reject"}`, `{"domain":["a"],"dns_server_address":{},"action":"reject"}`},
		{rc6, "route", `{"gateway_mac_address":["m"],"action":"reject"}`, `{"gateway_mac_address":["m"],"action":"reject"}`},
		{"", "route", `{"gateway_mac_address":["m"],"action":"reject"}`, `{"gateway_mac_address":["m"],"action":"reject"}`},
		{c14, "route", `{"gateway_mac_address":["m"],"action":"reject"}`, ``},
		{c14, "route", `{"outbound":"d","action":"reject"}`, `{"action":"reject"}`},
		{c14, "route", `{"rules":[{"domain":["a"]}],"action":"reject"}`, ``}, // забыт type: logical
		{c14, "route", `{"query_type":["A"],"action":"reject"}`, ``},
		{c14, "route", `{"query_type":["A"],"domain":["a"],"action":"reject"}`, `{"domain":["a"],"action":"reject"}`},
		{c14, "dns", `{"client":["x"],"action":"reject"}`, ``},
		{c14, "dns", `{"server":"l","action":"reject"}`, `{"action":"reject"}`},
	} {
		out := config.GateConfigJSONForCore([]byte(`{"`+c.section+`":{"rules":[`+c.rule+`]}}`), c.version)
		var got, want map[string]interface{}
		if json.Unmarshal(out, &got) != nil || json.Unmarshal([]byte(`{"`+c.section+`":{"rules":[`+c.want+`]}}`), &want) != nil {
			t.Fatalf("not JSON: %s", out)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("core %q %s %s\n got %s\nwant %s", c.version, c.section, c.rule, out, c.want)
		}
	}
}

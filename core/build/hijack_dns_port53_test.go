package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/core/template"
)

// TestHijackDNSCatchesPort53WithoutSniff — с выключенным sniff протокол dns
// не определяется, а ядро с 1.14.7 само порт 53 на TUN не забирает: правило
// DNS hijack обязано ловить и порт 53, иначе запрос к чужому резолверу
// (8.8.8.8:53) идёт мимо DNS-движка и DNS-правила не применяются (как в L×Box,
// 475186645).
func TestHijackDNSCatchesPort53WithoutSniff(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Skipf("боевой шаблон недоступен: %v", err)
	}
	tc := wizardTemplateCase{name: "sniff_off", presetVars: map[string]map[string]string{
		"traffic-processing": {"sniff_enabled": "false", "hijack_dns_enabled": "true"},
	}}
	target := template.TargetSpec{GOOS: "darwin", GOARCH: "arm64", Target: "local"}.Normalized()
	res := buildWizardTemplateCase(t, raw, tc, target)

	var cfg struct {
		Route struct {
			Rules []map[string]interface{} `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatalf("разбор config: %v", err)
	}
	for _, r := range cfg.Route.Rules {
		if r["action"] == "sniff" {
			t.Fatalf("sniff выключен, а правило sniff в конфиге: %v", r)
		}
	}
	for _, r := range cfg.Route.Rules {
		if r["action"] != "hijack-dns" {
			continue
		}
		if r["type"] != "logical" || r["mode"] != "or" {
			t.Fatalf("hijack-dns не логическое ИЛИ: %v", r)
		}
		subs, _ := r["rules"].([]interface{})
		var proto, port bool
		for _, s := range subs {
			m, _ := s.(map[string]interface{})
			if m["protocol"] == "dns" {
				proto = true
			}
			if p, ok := m["port"].(float64); ok && p == 53 {
				port = true
			}
		}
		if !proto || !port {
			t.Fatalf("hijack-dns должен ловить protocol dns и порт 53: %v", r)
		}
		return
	}
	t.Fatal("правила hijack-dns в конфиге нет")
}

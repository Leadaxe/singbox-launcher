package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// Пресет «Tg => ipv6» (tg-ipv6, контракт 1.1.217) на боевом шаблоне: 12 подмен
// IPv4 → IPv6 (route-options + override_address) подряд и в заданном порядке,
// последним — route IPv6-сетей Telegram в выбранное направление (@outbound).
func TestTgIPv6Preset(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Skipf("боевой шаблон недоступен: %v", err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatalf("шаблон не загрузился: %v", err)
	}
	if n := template.RuleOrderSpecs(td.Presets)["tg-ipv6"].Num; n != 965 {
		t.Fatalf("tg-ipv6: num=%d, want 965", n)
	}

	type ov struct {
		cidr []interface{}
		addr string
	}
	l := func(xs ...string) []interface{} {
		out := make([]interface{}, len(xs))
		for i, x := range xs {
			out[i] = x
		}
		return out
	}
	// Текст владельца от 12.12.2026, буква в букву.
	overrides := []ov{
		{l("149.154.175.100/32"), "2001:b28:f23d:f003::a"},
		{l("149.154.175.55/32", "149.154.175.50/32", "149.154.175.54/32"), "2001:b28:f23d:f001::a"},
		{l("149.154.167.151/32", "149.154.167.222/32"), "2001:67c:4e8:f002::b"},
		{l("149.154.167.91/32", "149.154.167.92/32"), "2001:67c:4e8:f004::a"},
		{l("149.154.166.120/32"), "2001:67c:4e8:f004::b"},
		{l("149.154.167.41/32", "149.154.167.51/32", "95.161.76.100/32"), "2001:67c:4e8:f002::a"},
		{l("91.108.56.185/32", "149.154.171.5/32"), "2001:b28:f23f:f005::a"},
		// Сайты Telegram (web.telegram.org, telegram.org, t.me) — на свой IPv6,
		// выше широких диапазонов (решение владельца 12.12.2026).
		{l("149.154.167.99/32"), "2001:67c:4e8:f004::9"},
		{l("149.154.172.0/22", "91.108.12.0/22"), "2001:b28:f23d:f001::a"},
		{l("149.154.164.0/23", "149.154.166.0/24"), "2001:67c:4e8:f004::a"},
		{l("149.154.160.0/22", "149.154.167.0/24", "91.108.4.0/22", "91.108.8.0/22", "95.161.64.0/20"), "2001:67c:4e8:f002::a"},
		{l("149.154.168.0/22", "91.108.16.0/22", "91.108.56.0/22"), "2001:b28:f23f:f005::a"},
	}
	v6Nets := l("2001:b28:f23d::/48", "2001:67c:4e8::/48", "2001:b28:f23f::/48", "2001:b28:f23c::/48", "2a0a:f280::/32")

	for _, tc := range []struct {
		name string
		vars map[string]string
		out  string
	}{
		{"без выбора — умолчание шаблона", nil, "proxy-out"},
		{"выбранное направление", map[string]string{"outbound": "direct-out"}, "direct-out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := PresetMergeContext{
				Presets: td.Presets,
				Rules:   []state.Rule{presetRule("tg-ipv6", tc.vars, true)},
			}
			outRaw, _, _, err := mergePresetsIntoRouteNamed(json.RawMessage(`{"rules":[]}`), ctx)
			if err != nil {
				t.Fatal(err)
			}
			var route struct {
				Rules []map[string]interface{} `json:"rules"`
			}
			if err := json.Unmarshal(outRaw, &route); err != nil {
				t.Fatal(err)
			}
			// Перед пресетом сборка ставит голову traffic-processing.
			start := -1
			for i, r := range route.Rules {
				if _, ok := r["override_address"]; ok {
					start = i
					break
				}
			}
			if start < 0 || len(route.Rules) != start+13 {
				t.Fatalf("ожидались 13 правил пресета в конце, start=%d: %s", start, outRaw)
			}
			rules := route.Rules[start:]
			for i, o := range overrides {
				want := map[string]interface{}{"ip_cidr": o.cidr, "action": "route-options", "override_address": o.addr}
				if !reflect.DeepEqual(rules[i], want) {
					t.Errorf("подмена №%d = %v, want %v", i+1, rules[i], want)
				}
			}
			last := rules[12]
			if !reflect.DeepEqual(last["ip_cidr"], v6Nets) || last["outbound"] != tc.out {
				t.Errorf("последнее правило = %v, want ip_cidr %v → %s", last, v6Nets, tc.out)
			}
		})
	}
}

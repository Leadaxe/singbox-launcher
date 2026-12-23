package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// SPEC 212: на боевом шаблоне включённая `dns_shield` пропускает выключенного
// участника, а без единого включённого участника в конфиг не попадает —
// конфиг остаётся без висячих ссылок в обоих случаях.
func TestDNSShieldSkipsDisabledMembers(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Skipf("боевой шаблон недоступен: %v", err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatalf("шаблон не загрузился: %v", err)
	}
	members := []string{"google_udp", "cloudflare_udp", "opendns_udp", "google_doh", "google_dot", "cloudflare_dot", "quad9_doh"}

	build := func(off map[string]bool) (tags map[string]bool, group []interface{}, final string) {
		t.Helper()
		servers := []state.DNSServer{{Kind: state.DNSServerKindTemplate, Tag: "dns_shield", Enabled: true}}
		for _, m := range members {
			servers = append(servers, state.DNSServer{Kind: state.DNSServerKindTemplate, Tag: m, Enabled: !off[m]})
		}
		out, err := MergePresetsIntoDNS(json.RawMessage(`{"final":"dns_shield"}`), PresetMergeContext{
			Presets:             td.Presets,
			DNS:                 state.DNSOptions{Servers: servers},
			Target:              template.LocalTarget(),
			TemplateDNSDefaults: parseGoldenTemplateDNSDefaults(td),
		})
		if err != nil {
			t.Fatal(err)
		}
		var d struct {
			Final   string                   `json:"final"`
			Servers []map[string]interface{} `json:"servers"`
		}
		if err := json.Unmarshal(out, &d); err != nil {
			t.Fatal(err)
		}
		tags = map[string]bool{}
		for _, s := range d.Servers {
			tag, _ := s["tag"].(string)
			tags[tag] = true
			if tag == "dns_shield" {
				group, _ = s["servers"].([]interface{})
			}
		}
		for _, s := range d.Servers {
			if dr, _ := s["domain_resolver"].(string); dr != "" && !tags[dr] {
				t.Errorf("сервер %v: domain_resolver %q не в конфиге", s["tag"], dr)
			}
		}
		for _, m := range group {
			if tag, _ := m.(string); !tags[tag] {
				t.Errorf("участник группы %q не в конфиге", tag)
			}
		}
		if d.Final != "" && !tags[d.Final] {
			t.Errorf("final %q не в конфиге", d.Final)
		}
		return tags, group, d.Final
	}

	tags, group, final := build(map[string]bool{"cloudflare_udp": true})
	if !tags["dns_shield"] || len(group) != len(members)-1 || tags["cloudflare_udp"] || final != "dns_shield" {
		t.Fatalf("один участник выключен: группа в конфиге=%v, состав=%v, cloudflare_udp в конфиге=%v, final=%q",
			tags["dns_shield"], group, tags["cloudflare_udp"], final)
	}

	all := map[string]bool{}
	for _, m := range members {
		all[m] = true
	}
	tags, _, final = build(all)
	if tags["dns_shield"] || final == "dns_shield" {
		t.Fatalf("все участники выключены: группа в конфиге=%v, final=%q — группа не должна выпускаться", tags["dns_shield"], final)
	}
}

// Ссылка `domain_resolver` на сервер, не попавший в конфиг, снимается в обеих
// формах — строкой и объектом: ядро отвергает конфиг с любой из них.
func TestDanglingDomainResolverBothForms(t *testing.T) {
	for name, ref := range map[string]interface{}{
		"string": "gone",
		"object": map[string]interface{}{"server": "gone", "strategy": "ipv4_only"},
	} {
		servers := []interface{}{
			map[string]interface{}{"tag": "a", "type": "https", "server": "dns.google", "domain_resolver": ref},
			map[string]interface{}{"tag": "b", "type": "udp", "server": "1.1.1.1",
				"domain_resolver": map[string]interface{}{"server": "a"}},
		}
		repairDanglingDNSRefs(map[string]interface{}{}, servers, nil)
		if _, has := servers[0].(map[string]interface{})["domain_resolver"]; has {
			t.Errorf("%s: ссылка на отсутствующий сервер осталась", name)
		}
		if _, has := servers[1].(map[string]interface{})["domain_resolver"]; !has {
			t.Errorf("%s: снята ссылка на сервер, который в конфиге есть", name)
		}
	}
}

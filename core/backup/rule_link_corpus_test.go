package backup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestRuleLinkCorpus — кейсы contract/corpus/rule_link (BACKUP.md §12): ссылка
// читается в тот же файл правил, что в ожидании, адрес отдаётся адресом,
// битое отвергается; данные, собранные этой стороной, читаются обратно.
func TestRuleLinkCorpus(t *testing.T) {
	dir := filepath.Join("..", "..", "contract", "corpus", "rule_link")
	links, err := filepath.Glob(filepath.Join(dir, "*.link"))
	if err != nil || len(links) == 0 {
		t.Skipf("корпус недоступен: %v", err)
	}
	readJSON := func(p string) interface{} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		var v interface{}
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		return v
	}
	common := readJSON(filepath.Join(dir, "rules_file.expected.json"))
	for _, p := range links {
		name := strings.TrimSuffix(filepath.Base(p), ".link")
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, l := range strings.Split(string(b), "\n") {
				if l == "" || strings.HasPrefix(l, "# ") {
					continue
				}
				lines = append(lines, l)
			}
			link := strings.Join(lines, "\n")
			want := common
			if _, err := os.Stat(filepath.Join(dir, name+".expected.json")); err == nil {
				want = readJSON(filepath.Join(dir, name+".expected.json"))
			}
			wantMap, _ := want.(map[string]interface{})

			target, err := ParseRuleLink(link)
			if err == nil && target.Data != nil {
				_, err = ParseRulesFile(target.Data)
			}
			if sub, ok := wantMap["error_contains"].(string); ok {
				if err == nil || !strings.Contains(err.Error(), sub) {
					t.Fatalf("ждали ошибку с %q, получили %v", sub, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("разбор: %v", err)
			}
			if u, ok := wantMap["url"].(string); ok {
				if target.URL != u {
					t.Fatalf("адрес %q, ждали %q", target.URL, u)
				}
				return
			}
			var got interface{}
			if err := json.Unmarshal(target.Data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("данные ссылки не совпали с ожиданием:\n%s", target.Data)
			}

			// Круг этой стороны: файл → своя ссылка → снова тот же файл.
			f, err := ParseRulesFile(target.Data)
			if err != nil {
				t.Fatal(err)
			}
			if imp, err := os.ReadFile(filepath.Join(dir, name+".import.json")); err == nil {
				var want struct{ Rules, DNSServers, DNSRules, Warnings int }
				var raw map[string]int
				if err := json.Unmarshal(imp, &raw); err != nil {
					t.Fatal(err)
				}
				want.Rules, want.DNSServers, want.DNSRules, want.Warnings = raw["rules"], raw["dns_servers"], raw["dns_rules"], raw["warnings"]
				// "disabled" — сколько правил приедет выключенными (цели нет):
				// у каждого такого цель — Fallback. Без ключа — ни одного.
				const fallback = "direct-out"
				plan := PlanRulesImport(f, RulesImportEnv{Targets: map[string]bool{"direct-out": true, "reject": true}, Fallback: fallback})
				var got struct{ Rules, DNSServers, DNSRules, Warnings int }
				disabled := 0
				for _, it := range plan.Rules {
					if it.OK {
						got.Rules++
						got.Warnings += len(it.Warnings)
						if !it.Rule.Enabled {
							disabled++
							if tgt := ruleTarget10(it.Rule); tgt != fallback {
								t.Errorf("правило %q: цель %q, ждали %q", it.Label, tgt, fallback)
							}
						}
					} else {
						t.Errorf("правило %q не переносится: %s", it.Label, it.Skip)
					}
				}
				for _, it := range plan.DNSServers {
					if it.OK {
						got.DNSServers++
					}
				}
				for _, it := range plan.DNSRules {
					if it.OK {
						got.DNSRules++
					}
				}
				if got != want {
					t.Fatalf("импорт %+v, ждали %+v", got, want)
				}
				if disabled != raw["disabled"] {
					t.Fatalf("выключенными приехали %d правил, ждали %d", disabled, raw["disabled"])
				}
			}
			own, err := EncodeRuleLink(*f)
			if err != nil {
				t.Fatal(err)
			}
			back, err := ParseRuleLink(own)
			if err != nil {
				t.Fatalf("своя ссылка не читается: %v", err)
			}
			var again interface{}
			_ = json.Unmarshal(back.Data, &again)
			if !reflect.DeepEqual(again, want) {
				t.Fatalf("круг через свою ссылку изменил данные:\n%s", back.Data)
			}
		})
	}
}

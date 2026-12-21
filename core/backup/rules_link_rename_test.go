package backup

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/state"
)

// Занятое имя правила в файле правил — следующее свободное по правилу
// «X → X #2, X #N → X #N+1» (BACKUP.md §12 п. 4, контракт 1.1.245).
func TestPlanRulesImportRenamesTakenNames(t *testing.T) {
	rule := func(name string) json.RawMessage {
		raw, err := json.Marshal(map[string]interface{}{
			"kind": "inline", "name": name, "enabled": true,
			"body": map[string]interface{}{"domain_suffix": []string{"example.com"}, "outbound": "direct-out"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	ids := func(names ...string) map[string]bool {
		m := map[string]bool{}
		for _, n := range names {
			m[state.StableRuleID(state.Rule{Kind: state.RuleKindInline, Name: n})] = true
		}
		return m
	}
	cases := []struct {
		title string
		have  []string
		file  []string
		want  []string
	}{
		{"занятое имя", []string{"Steam"}, []string{"Steam"}, []string{"Steam #2"}},
		{"есть и X #2", []string{"Steam", "Steam #2"}, []string{"Steam"}, []string{"Steam #3"}},
		{"входящее X #4", []string{"Steam #4"}, []string{"Steam #4"}, []string{"Steam #5"}},
		{"два одинаковых в файле", nil, []string{"Steam", "Steam"}, []string{"Steam", "Steam #2"}},
		{"два одинаковых, X занят", []string{"Steam"}, []string{"Steam", "Steam"}, []string{"Steam #2", "Steam #3"}},
		{"кириллица", []string{"Реклама"}, []string{"Реклама"}, []string{"Реклама #2"}},
	}
	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			f := &RulesFile{}
			for _, n := range c.file {
				f.Rules = append(f.Rules, rule(n))
			}
			plan := PlanRulesImport(f, RulesImportEnv{RuleIDs: ids(c.have...)})
			for i, it := range plan.Rules {
				if !it.OK {
					t.Fatalf("%d: не переносится: %s", i, it.Skip)
				}
				if it.Rule.Name != c.want[i] {
					t.Fatalf("%d: имя %q, ждали %q", i, it.Rule.Name, c.want[i])
				}
				wantNew := ""
				if c.want[i] != c.file[i] {
					wantNew = c.want[i]
				}
				if it.NewName != wantNew || it.Label != c.file[i] {
					t.Fatalf("%d: NewName %q Label %q", i, it.NewName, it.Label)
				}
				if it.Rule.ID != "" {
					t.Fatalf("%d: id файла остался %q", i, it.Rule.ID)
				}
			}
		})
	}
}

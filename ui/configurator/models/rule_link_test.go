package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	corestate "singbox-launcher/core/state"
)

// TestRuleLink_RoundTripThroughModel — ссылка из корпуса → план импорта →
// модель Конфигуратора → записи, как при сохранении → своя ссылка → тот же
// план. Правила и свой DNS-сервер доезжают без потерь (SPEC 220).
func TestRuleLink_RoundTripThroughModel(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "contract", "corpus", "rule_link", "raw_deflate.link"))
	if err != nil {
		t.Skipf("корпус недоступен: %v", err)
	}
	var link string
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" && !strings.HasPrefix(l, "# ") {
			link = l
		}
	}
	plan := func(link string) backup.RulesImportPlan {
		t.Helper()
		target, err := backup.ParseRuleLink(link)
		if err != nil {
			t.Fatal(err)
		}
		f, err := backup.ParseRulesFile(target.Data)
		if err != nil {
			t.Fatal(err)
		}
		return backup.PlanRulesImport(f, backup.RulesImportEnv{
			Targets: map[string]bool{"direct-out": true, "reject": true},
		})
	}
	first := plan(link)
	var rules []corestate.Rule
	for _, it := range first.Rules {
		if !it.OK || len(it.Warnings) > 0 {
			t.Fatalf("правило %q: ok=%v skip=%q warn=%v", it.Label, it.OK, it.Skip, it.Warnings)
		}
		rules = append(rules, it.Rule)
	}
	var servers []corestate.DNSServer
	for _, it := range first.DNSServers {
		if !it.OK {
			t.Fatalf("DNS-сервер %q: %q", it.Label, it.Skip)
		}
		servers = append(servers, it.Server)
	}

	m := &WizardModel{}
	if n := AppendImportedRules(m, rules); n != len(rules) {
		t.Fatalf("в модель легло %d из %d", n, len(rules))
	}
	AppendImportedDNS(m, servers, nil)

	records := RuleStatesToRecords(m.CustomRules)
	tags := map[string]bool{}
	for _, r := range records {
		if r.DNS != nil {
			tags[r.DNS.ServerTag] = true
		}
	}
	f, err := backup.RulesFileFor(records, UserDNSServerRecords(m, tags, nil), "test")
	if err != nil {
		t.Fatal(err)
	}
	own, err := backup.EncodeRuleLink(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(own) > backup.RuleLinkMaxLen {
		t.Fatalf("ссылка %d знаков", len(own))
	}
	second := plan(own)
	if len(second.Rules) != len(first.Rules) || len(second.DNSServers) != len(first.DNSServers) {
		t.Fatalf("состав изменился: %d/%d правил, %d/%d серверов", len(second.Rules), len(first.Rules), len(second.DNSServers), len(first.DNSServers))
	}
	norm := func(r corestate.Rule) string {
		var body interface{}
		_ = json.Unmarshal(r.Body, &body)
		r.Body, r.Num = nil, nil
		out, _ := json.Marshal(struct {
			R    corestate.Rule
			Body interface{}
		}{r, body})
		return string(out)
	}
	for i := range first.Rules {
		if a, b := norm(first.Rules[i].Rule), norm(second.Rules[i].Rule); a != b {
			t.Fatalf("правило %d изменилось:\n было %s\nстало %s", i, a, b)
		}
	}
	// Повторный импорт той же ссылки: все имена заняты — правила приезжают
	// под «X #2» (BACKUP.md §12 п. 4).
	ids := map[string]bool{}
	for _, r := range records {
		ids[corestate.StableRuleID(r)] = true
	}
	target, _ := backup.ParseRuleLink(link)
	f2, _ := backup.ParseRulesFile(target.Data)
	again := backup.PlanRulesImport(f2, backup.RulesImportEnv{RuleIDs: ids, Targets: map[string]bool{"x": true}, Fallback: "proxy-out"})
	for _, it := range again.Rules {
		if want := corestate.NumberedName(corestate.NumberedNameBase(it.Label)); !it.OK || it.NewName != want || it.Rule.Name != want {
			t.Fatalf("повтор %q: ok=%v new=%q name=%q skip=%q", it.Label, it.OK, it.NewName, it.Rule.Name, it.Skip)
		}
	}
	// Цели direct-out здесь нет: правило выключено, цель — главное Направление.
	moved := backup.PlanRulesImport(f2, backup.RulesImportEnv{Targets: map[string]bool{"proxy-out": true}, Fallback: "proxy-out"})
	srs := moved.Rules[1]
	if !srs.OK || srs.Rule.Enabled || len(srs.Warnings) == 0 || srs.Warnings[0].Tag != "direct-out" {
		t.Fatalf("цель не заменена: %+v", srs)
	}
	if m, _ := srs.Rule.BodyMap(); m["outbound"] != "proxy-out" {
		t.Fatalf("цель в теле %v, ждали proxy-out", m["outbound"])
	}
	for i := range first.DNSServers {
		if !reflect.DeepEqual(first.DNSServers[i].Server, second.DNSServers[i].Server) {
			t.Fatalf("DNS-сервер %d изменился: %+v → %+v", i, first.DNSServers[i].Server, second.DNSServers[i].Server)
		}
	}
}

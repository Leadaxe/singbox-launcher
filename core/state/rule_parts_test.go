package state

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// Тело-массив (контракт 1.1.215): нормализация оставляет одну запись,
// снимает не-объекты, dns и настройки наборов, kind — inline; массив из
// одного — объект; DecodeBody отдаёт части; загрузка вида — одна строка.
func TestNormalizeRuleParts(t *testing.T) {
	h := 24
	r := Rule{
		Kind: RuleKindSrs, Name: "P", Enabled: true,
		Body:                json.RawMessage(`[{"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"}, 7, {"ip_cidr":["2001:db8::/32"],"outbound":"warp-v6"}]`),
		DNS:                 &RuleDNS{Enabled: true, ServerTag: "x"},
		UpdateIntervalHours: &h,
	}
	if !NormalizeRuleRecord(&r) {
		t.Fatal("не нормализовано")
	}
	if r.Kind != RuleKindInline || r.DNS != nil || r.UpdateIntervalHours != nil {
		t.Errorf("запись: kind=%q dns=%v interval=%v", r.Kind, r.DNS, r.UpdateIntervalHours)
	}
	want := `[{"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"},{"ip_cidr":["2001:db8::/32"],"outbound":"warp-v6"}]`
	if string(r.Body) != want {
		t.Errorf("тело %s", r.Body)
	}
	if NormalizeRuleRecord(&r) {
		t.Error("не идемпотентна")
	}
	body, err := r.DecodeBody()
	if err != nil {
		t.Fatal(err)
	}
	pb, ok := body.(*PartsBody)
	if !ok || len(pb.Parts) != 2 {
		t.Fatalf("DecodeBody: %#v", body)
	}
	view := LegacyCustomRulesFromRules([]Rule{r})
	if len(view) != 1 || len(view[0].Rules) != 2 || view[0].HasOutbound || view[0].SelectedOutbound != "" {
		t.Fatalf("вид правила: %+v", view)
	}

	one := Rule{Kind: RuleKindInline, Name: "One", Body: json.RawMessage(`[{"domain":["x.example.com"],"outbound":"direct"}]`)}
	NormalizeRuleRecord(&one)
	if string(one.Body) != `{"domain":["x.example.com"],"outbound":"direct"}` {
		t.Errorf("массив из одного: %s", one.Body)
	}
}

// Переименование цели переписывает `outbound` частей, порядок ключей и
// остальные байты те же.
func TestRewritePartOutbounds(t *testing.T) {
	r := Rule{Kind: RuleKindInline, Name: "P", Body: json.RawMessage(`[{"ip_cidr":["192.0.2.1/32"],"action":"route-options"},{"outbound":"warp-v6","ip_cidr":["2001:db8::/32"]}]`)}
	changed, err := r.RewritePartOutbounds(func(tag string) (string, bool) {
		if tag == "warp-v6" {
			return "warp6", true
		}
		return tag, false
	})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	want := `[{"ip_cidr":["192.0.2.1/32"],"action":"route-options"},{"outbound":"warp6","ip_cidr":["2001:db8::/32"]}]`
	if string(r.Body) != want {
		t.Errorf("тело %s", r.Body)
	}
	if got := r.RulePartOutbounds(); len(got) != 1 || got[0] != "warp6" {
		t.Errorf("цели частей %v", got)
	}
}

// Круговой прогон через диск: настоящий писатель (Save) → Load → Save →
// Load. Правило из частей остаётся одной записью с теми же частями, повторная
// нормализация ничего не меняет.
func TestRulePartsStateDiskRoundtrip(t *testing.T) {
	num := 1001
	s := New()
	s.Rules = []Rule{{
		Kind: RuleKindInline, Name: "Telegram v6", Enabled: true, Num: &num, ID: "lx-7",
		Body: json.RawMessage(`[{"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"},{"ip_cidr":["2001:db8::/32"],"action":"route","outbound":"warp-v6"}]`),
	}}
	path := filepath.Join(t.TempDir(), "state.json")
	for pass := 1; pass <= 2; pass++ {
		if err := s.Save(path); err != nil {
			t.Fatalf("pass %d: Save: %v", pass, err)
		}
		loaded, err := Load(path)
		if err != nil {
			t.Fatalf("pass %d: Load: %v", pass, err)
		}
		var mine []Rule
		for _, r := range loaded.Rules {
			if r.Kind != RuleKindPreset {
				mine = append(mine, r)
			}
		}
		if len(mine) != 1 || mine[0].Name != "Telegram v6" || mine[0].ID != "lx-7" || !mine[0].IsMultiPart() {
			t.Fatalf("pass %d: правила %+v", pass, mine)
		}
		parts, ok := mine[0].RuleParts()
		if !ok || len(parts) != 2 || parts[0]["action"] != "route-options" || parts[1]["outbound"] != "warp-v6" {
			t.Fatalf("pass %d: части %v", pass, parts)
		}
		if n := NormalizeRuleRecords(loaded.Rules); n != 0 {
			t.Errorf("pass %d: повторная нормализация изменила %d записей", pass, n)
		}
		if len(loaded.CustomRules) != 1 || len(loaded.CustomRules[0].Rules) != 2 {
			t.Errorf("pass %d: вид правил %+v", pass, loaded.CustomRules)
		}
		s = loaded
	}
}

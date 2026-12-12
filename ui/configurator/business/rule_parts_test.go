package business

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// ownerRuleParts — пример владельца (12.12.2026): шесть подмен адреса и
// маршрут IPv6-подсетей в target — одно правило из семи частей.
func ownerRuleParts(t *testing.T, target string) []map[string]interface{} {
	t.Helper()
	text := `[
	 {"ip_cidr":["149.154.175.53/32","149.154.175.50/32"],"action":"route-options","override_address":"2001:b28:f23d:f001::a"},
	 {"ip_cidr":["149.154.167.51/32","149.154.167.50/32"],"action":"route-options","override_address":"2001:67c:4e8:f002::a"},
	 {"ip_cidr":["149.154.167.151/32"],"action":"route-options","override_address":"2001:67c:4e8:f002::b"},
	 {"ip_cidr":["149.154.175.100/32"],"action":"route-options","override_address":"2001:b28:f23d:f003::a"},
	 {"ip_cidr":["149.154.167.91/32","149.154.167.92/32"],"action":"route-options","override_address":"2001:67c:4e8:f004::a"},
	 {"ip_cidr":["91.108.56.130/32","91.108.56.100/32"],"action":"route-options","override_address":"2001:b28:f23f:f005::a"},
	 {"ip_cidr":["2001:b28:f23d::/48","2001:b28:f23c::/48","2001:b28:f23f::/48","2001:67c:4e8::/48","2a0a:f280::/32"],"action":"route","outbound":"` + target + `"}
	]`
	var parts []map[string]interface{}
	if err := json.Unmarshal([]byte(text), &parts); err != nil {
		t.Fatal(err)
	}
	return parts
}

// partsTestModel — модель с шаблоном проекта и тремя правилами: Before,
// правило из частей, After (как их пишет окно правила).
func partsTestModel(t *testing.T, parts []map[string]interface{}) *wizardmodels.WizardModel {
	t.Helper()
	execDir := findProjectRoot(t)
	templateData, err := wizardtemplate.LoadTemplateData(paths.Layout{App: paths.AppDir(execDir), Data: paths.DataDir(execDir)})
	if err != nil {
		t.Fatalf("load template: %v", err)
	}
	m := wizardmodels.NewWizardModel()
	m.TemplateData = templateData
	m.DataDir = paths.DataDir(execDir)
	m.RulesLibraryMerged = true
	m.Sources = append(m.Sources, wizardmodels.Source{
		ID:   "01TESTRULEPARTS00000000000",
		Node: wizardmodels.Node{Kind: wizardmodels.SourceKindSubscription, Enabled: true},
		URL:  "https://example.com/sub.txt",
	})
	num := func(n int) *int { return &n }
	m.CustomRules = []*wizardmodels.RuleState{
		{
			Rule:             wizardtemplate.TemplateSelectableRule{Label: "Before", Rule: map[string]interface{}{"domain_suffix": []interface{}{"before.example.com"}, "outbound": "direct-out"}, HasOutbound: true},
			Enabled:          true,
			SelectedOutbound: "direct-out",
			Num:              num(1000),
		},
		{
			Rule:    wizardtemplate.TemplateSelectableRule{Label: "Telegram v6", Rule: map[string]interface{}{}, Rules: parts},
			Enabled: true,
			Num:     num(1001),
		},
		{
			Rule:             wizardtemplate.TemplateSelectableRule{Label: "After", Rule: map[string]interface{}{"domain_suffix": []interface{}{"after.example.com"}, "outbound": "direct-out"}, HasOutbound: true},
			Enabled:          true,
			SelectedOutbound: "direct-out",
			Num:              num(1002),
		},
	}
	return m
}

// reopenModel — state → модель тем же путём, что открытие сохранённого
// состояния: Parse (legacy-вид) → restoreCustomRules → restorePresetRefs.
func reopenModel(t *testing.T, base *wizardmodels.WizardModel, rules []corestate.Rule) *wizardmodels.WizardModel {
	t.Helper()
	m := wizardmodels.NewWizardModel()
	m.TemplateData = base.TemplateData
	m.DataDir = base.DataDir
	m.RulesLibraryMerged = true
	m.Sources = base.Sources
	st := &corestate.State{Rules: rules}
	st.CustomRules = corestate.LegacyCustomRulesFromRules(rules)
	for i := range st.CustomRules {
		m.CustomRules = append(m.CustomRules, wizardmodels.PersistedCustomRuleToRuleState(&st.CustomRules[i]))
	}
	// Как restorePresetRefs (presentation/presenter_state_helpers.go): ось
	// раздаёт номера модели сама.
	m.RuleOrder = wizardmodels.RuleOrderFromAxis(st.Rules, m.PresetRefs, m.CustomRules)
	wizardmodels.ReconcileRuleOrder(m)
	wizardmodels.SortRuleOrderByAxis(m)
	wizardmodels.EnsureRuleNums(m)
	return m
}

type partsTestRoute struct {
	Route struct {
		Rules []map[string]interface{} `json:"rules"`
	} `json:"route"`
}

func buildPartsModel(t *testing.T, m *wizardmodels.WizardModel, preview bool) partsTestRoute {
	t.Helper()
	options := EnsureDefaultAvailableOutbounds(GetAvailableOutbounds(m))
	EnsureFinalSelected(m, options)
	ApplyWizardDNSTemplate(m)
	text, err := buildConfigFromModel(m, preview)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var cfg partsTestRoute
	if err := json.Unmarshal(jsonc.ToJSON([]byte(text)), &cfg); err != nil {
		t.Fatalf("config: %v", err)
	}
	return cfg
}

// partsRun — индексы правил примера в route.rules (по override_address / IPv6
// подсети) и соседей.
func partsRun(rules []map[string]interface{}) (idx []int, before, after int) {
	before, after = -1, -1
	for i, r := range rules {
		if _, ok := r["override_address"]; ok {
			idx = append(idx, i)
		}
		if cidr, _ := r["ip_cidr"].([]interface{}); len(cidr) > 0 && cidr[0] == "2001:b28:f23d::/48" {
			idx = append(idx, i)
		}
		if ds, _ := r["domain_suffix"].([]interface{}); len(ds) > 0 {
			switch ds[0] {
			case "before.example.com":
				before = i
			case "after.example.com":
				after = i
			}
		}
	}
	return idx, before, after
}

// TestRulePartsSaveReopenBuild — правило из нескольких частей (контракт
// 1.1.215, пример владельца): сохранение → открытие → сохранение → сборка.
// Остаётся одним правилом, части не теряются при повторном сохранении, в
// конфиге — 7 правил подряд на месте записи, действия частей как написаны,
// направление не подставлено.
func TestRulePartsSaveReopenBuild(t *testing.T) {
	m := partsTestModel(t, ownerRuleParts(t, "direct-out"))

	saved := wizardmodels.EmitStateRulesWithoutOrder(nil, m.CustomRules)
	if len(saved) != 3 {
		t.Fatalf("state rules = %d, ожидалось 3", len(saved))
	}
	var body []map[string]interface{}
	if err := json.Unmarshal(saved[1].Body, &body); err != nil || len(body) != 7 {
		t.Fatalf("тело правила из частей в state: %s (%v)", saved[1].Body, err)
	}
	if saved[1].Kind != corestate.RuleKindInline || saved[1].DNS != nil {
		t.Errorf("запись: kind=%q dns=%v", saved[1].Kind, saved[1].DNS)
	}

	re := reopenModel(t, m, saved)
	if len(re.CustomRules) != 3 {
		t.Fatalf("после открытия правил %d, ожидалось 3", len(re.CustomRules))
	}
	parts := re.CustomRules[1]
	if !wizardmodels.IsMultiPartRule(parts) || len(parts.Rule.Rules) != 7 || parts.Rule.Label != "Telegram v6" {
		t.Fatalf("после открытия: %+v", parts.Rule)
	}
	wizardmodels.EnsureDefaultOutbound(parts, []string{"direct-out"})
	if parts.SelectedOutbound != "" {
		t.Fatalf("правилу из частей подставлен выход %q", parts.SelectedOutbound)
	}

	// Повторное сохранение неизменённого правила частей не теряет.
	again := wizardmodels.EmitStateRulesWithoutOrder(nil, re.CustomRules)
	if len(again) != 3 || !jsonEqualRaw(t, again[1].Body, saved[1].Body) {
		t.Fatalf("повторное сохранение изменило правило: %s → %s", saved[1].Body, again[1].Body)
	}

	for _, preview := range []bool{true, false} {
		cfg := buildPartsModel(t, re, preview)
		idx, before, after := partsRun(cfg.Route.Rules)
		if len(idx) != 7 {
			t.Fatalf("preview=%v: частей в route.rules %d, ожидалось 7: %v", preview, len(idx), cfg.Route.Rules)
		}
		for k := 1; k < len(idx); k++ {
			if idx[k] != idx[0]+k {
				t.Fatalf("preview=%v: части не подряд: %v", preview, idx)
			}
		}
		if before < 0 || after < 0 || before != idx[0]-1 || after != idx[6]+1 {
			t.Errorf("preview=%v: соседи не на месте: before=%d parts=%v after=%d", preview, before, idx, after)
		}
		for k, i := range idx[:6] {
			r := cfg.Route.Rules[i]
			if r["action"] != "route-options" || r["outbound"] != nil {
				t.Errorf("preview=%v: часть %d переписана: %v", preview, k+1, r)
			}
		}
		last := cfg.Route.Rules[idx[6]]
		if last["action"] != "route" || last["outbound"] != "direct-out" {
			t.Errorf("preview=%v: седьмая часть: %v", preview, last)
		}
	}
}

// TestRulePartsDanglingTargetDropsWholeRule — цели седьмой части нет в
// конфиге: не выпускается всё правило (шесть подмен без маршрута меняют
// смысл), соседи на месте. Одна запись о снятом правиле —
// core/build TestCleanDanglingRulePartsGroup.
func TestRulePartsDanglingTargetDropsWholeRule(t *testing.T) {
	m := partsTestModel(t, ownerRuleParts(t, "warp-v6"))
	cfg := buildPartsModel(t, m, false)
	idx, before, after := partsRun(cfg.Route.Rules)
	if len(idx) != 0 {
		t.Fatalf("части правила с висячей целью остались в конфиге: %v", idx)
	}
	if before < 0 || after < 0 {
		t.Errorf("соседи сняты: before=%d after=%d", before, after)
	}
}

// TestRulePartsRenameAndDeleteDirection — переименование Направления
// переписывает `outbound` в части; удаление называет правило, если ссылается
// любая часть.
func TestRulePartsRenameAndDeleteDirection(t *testing.T) {
	m := partsTestModel(t, ownerRuleParts(t, "warp-v6"))
	parts := m.CustomRules[1]
	if got, _, _ := RootNodeSingleTargets(m, "warp-v6"); len(got) != 1 || got[0] != "Telegram v6" {
		t.Errorf("удаление: названы %v, ожидалось [Telegram v6]", got)
	}
	editRootNameRefs(m, rootRenames(map[string]string{"warp-v6": "warp6"}))
	if ob := parts.Rule.Rules[6]["outbound"]; ob != "warp6" {
		t.Fatalf("переименование не дошло до части: %v", ob)
	}
	for _, p := range parts.Rule.Rules[:6] {
		if _, has := p["outbound"]; has {
			t.Errorf("части без цели дописан outbound: %v", p)
		}
	}
	saved := wizardmodels.EmitStateRulesWithoutOrder(nil, m.CustomRules)
	if !strings.Contains(string(saved[1].Body), `"outbound":"warp6"`) {
		t.Errorf("в state старая цель: %s", saved[1].Body)
	}
}

func jsonEqualRaw(t *testing.T, a, b json.RawMessage) bool {
	t.Helper()
	var x, y interface{}
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return string(xa) == string(ya)
}

// TestRulePartsOutDirection — `"outbound": "@outbound"` в части ведёт в
// Направление правила (контракт 1.1.216, решение владельца 12.12.2026):
// выбор хранится в vars.outbound записи, переживает сохранение → открытие →
// сохранение, в конфиге на месте `@outbound` выбранный тег, переименование
// Направления правит выбор, а не части.
func TestRulePartsOutDirection(t *testing.T) {
	m := partsTestModel(t, ownerRuleParts(t, corestate.RulePartOutRef))
	rs := m.CustomRules[1]
	if !wizardmodels.RulePartsUseOut(rs) {
		t.Fatal("правило с @outbound не узнано")
	}
	// Выбор не подставляется молча (паритет с L×Box): без выбора правило
	// помечено и не выпускается.
	wizardmodels.EnsureDefaultOutbound(rs, []string{"direct-out"})
	if rs.SelectedOutbound != "" {
		t.Fatalf("правилу с @outbound молча подставлен выбор %q", rs.SelectedOutbound)
	}
	// reject/drop — не тег outbound'а: выбором частей не считаются, в state
	// не пишутся, правило в конфиг не идёт.
	for _, action := range []string{"reject", "drop"} {
		rs.SelectedOutbound = action
		if got := wizardmodels.RulePartsOutChoice(rs); got != "" {
			t.Errorf("%s принят выбором частей: %q", action, got)
		}
		if st := wizardmodels.EmitStateRulesWithoutOrder(nil, m.CustomRules); st[1].PartsOut() != "" {
			t.Errorf("%s записан в vars.outbound: %v", action, st[1].Vars)
		}
		cfg := buildPartsModel(t, m, false)
		if idx, _, _ := partsRun(cfg.Route.Rules); len(idx) != 0 {
			t.Errorf("%s: правило с @outbound осталось в конфиге: %v", action, idx)
		}
	}
	rs.SelectedOutbound = "direct-out"

	saved := wizardmodels.EmitStateRulesWithoutOrder(nil, m.CustomRules)
	if got := saved[1].PartsOut(); got != "direct-out" {
		t.Fatalf("vars.outbound в state = %q, ожидалось direct-out (vars=%v)", got, saved[1].Vars)
	}
	if !strings.Contains(string(saved[1].Body), `"outbound":"@outbound"`) {
		t.Fatalf("в теле state нет @outbound — подставлено при сохранении: %s", saved[1].Body)
	}
	// Через файл состояния тем же путём, что сохранение и открытие.
	blob, err := (&corestate.State{Rules: saved}).MarshalV8()
	if err != nil {
		t.Fatal(err)
	}
	back, err := corestate.Parse(blob)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Rules) != 3 || back.Rules[1].PartsOut() != "direct-out" ||
		!strings.Contains(string(back.Rules[1].Body), `"@outbound"`) {
		t.Fatalf("vars.outbound или @outbound не пережили файл состояния: %s", blob)
	}

	re := reopenModel(t, m, back.Rules)
	parts := re.CustomRules[1]
	if !wizardmodels.RulePartsUseOut(parts) || parts.SelectedOutbound != "direct-out" {
		t.Fatalf("после открытия выбор потерян: %q", parts.SelectedOutbound)
	}
	again := wizardmodels.EmitStateRulesWithoutOrder(nil, re.CustomRules)
	if again[1].PartsOut() != "direct-out" || !jsonEqualRaw(t, again[1].Body, saved[1].Body) {
		t.Fatalf("повторное сохранение: vars=%v body=%s", again[1].Vars, again[1].Body)
	}

	for _, preview := range []bool{true, false} {
		cfg := buildPartsModel(t, re, preview)
		idx, _, _ := partsRun(cfg.Route.Rules)
		if len(idx) != 7 {
			t.Fatalf("preview=%v: частей в route.rules %d, ожидалось 7", preview, len(idx))
		}
		if last := cfg.Route.Rules[idx[6]]; last["outbound"] != "direct-out" {
			t.Errorf("preview=%v: седьмая часть: %v — на месте @outbound ожидался direct-out", preview, last)
		}
		b, _ := json.Marshal(cfg.Route.Rules)
		if strings.Contains(string(b), corestate.RulePartOutRef) {
			t.Errorf("preview=%v: @outbound попал в конфиг", preview)
		}
	}

	// Без выбора `@outbound` висит: правило снято целиком, в конфиг не попадает.
	parts.SelectedOutbound = ""
	cfg := buildPartsModel(t, re, false)
	if idx, _, _ := partsRun(cfg.Route.Rules); len(idx) != 0 {
		t.Errorf("правило с @outbound без выбора осталось в конфиге: %v", idx)
	}
	if b, _ := json.Marshal(cfg.Route.Rules); strings.Contains(string(b), corestate.RulePartOutRef) {
		t.Errorf("@outbound без выбора попал в конфиг")
	}
	parts.SelectedOutbound = "direct-out"

	editRootNameRefs(re, rootRenames(map[string]string{"direct-out": "direct2"}))
	if parts.SelectedOutbound != "direct2" || parts.Rule.Rules[6]["outbound"] != corestate.RulePartOutRef {
		t.Fatalf("переименование: выбор %q, часть %v", parts.SelectedOutbound, parts.Rule.Rules[6]["outbound"])
	}
}

// TestPresetLegacyOutVarKeepsChoice — переменная направления пресетов
// переименована `out` → `outbound` (решение владельца 12.12.2026, контракт
// 1.1.216). Сохранённая раньше запись пресета с `vars.out` после открытия
// несёт выбор в `vars.outbound`, и сборка ведёт правило пресета туда же.
func TestPresetLegacyOutVarKeepsChoice(t *testing.T) {
	m := partsTestModel(t, ownerRuleParts(t, "direct-out"))
	num := 900
	old := corestate.Rule{Kind: corestate.RuleKindPreset, Ref: "stop-http3", Enabled: true, Num: &num,
		Vars: map[string]string{"out": "direct-out"}}
	blob, err := (&corestate.State{Rules: []corestate.Rule{old}}).MarshalV8()
	if err != nil {
		t.Fatal(err)
	}
	back, err := corestate.Parse(blob)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Rules) != 1 || back.Rules[0].Vars["outbound"] != "direct-out" || back.Rules[0].Vars["out"] != "" {
		t.Fatalf("vars после открытия: %+v", back.Rules)
	}
	m.PresetRefs = wizardmodels.SyncStateRulesToPresetRefs(back.Rules)
	if len(m.PresetRefs) != 1 || m.PresetRefs[0].Vars["outbound"] != "direct-out" {
		t.Fatalf("пресет в модели: %+v", m.PresetRefs)
	}
	m.RuleOrder = append(m.RuleOrder, wizardmodels.RuleSlot{Kind: wizardmodels.SlotKindPresetRef, Index: 0})
	cfg := buildPartsModel(t, m, false)
	found := false
	for _, r := range cfg.Route.Rules {
		if ports, _ := r["port"].([]interface{}); len(ports) == 1 && ports[0] == float64(443) && r["network"] != nil {
			found = true
			if r["outbound"] != "direct-out" {
				t.Errorf("правило пресета: %v — ожидался выбор direct-out", r)
			}
		}
	}
	if !found {
		t.Fatalf("правила пресета stop-http3 нет в конфиге: %v", cfg.Route.Rules)
	}
}

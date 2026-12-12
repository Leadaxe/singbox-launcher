package business

import (
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// TestResolveStrategyInPreset — стратегия resolve живёт в пресете
// traffic-processing (контракт 1.1.217): ручная корневая переезжает в пресет
// один раз без смены конфига, «Not set» снимает поле strategy, Auto следует
// галке Enable IPv6.
func TestResolveStrategyInPreset(t *testing.T) {
	num := 0
	tp := corestate.Rule{Kind: corestate.RuleKindPreset, Ref: "traffic-processing", Enabled: true, Num: &num}
	old := &corestate.State{
		Rules: []corestate.Rule{tp},
		Vars:  []corestate.SettingVar{{Name: "resolve_strategy", Value: "prefer_ipv6"}},
	}
	blob, err := old.MarshalV8()
	if err != nil {
		t.Fatal(err)
	}
	st, err := corestate.Parse(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Rules[0].Vars["strategy"]; got != "prefer_ipv6" {
		t.Fatalf("ручная стратегия не переехала в пресет: %+v", st.Rules[0].Vars)
	}
	root := func(s *corestate.State) string {
		for _, v := range s.Vars {
			if v.Name == "resolve_strategy" {
				return v.Value
			}
		}
		return ""
	}
	if root(st) != "ipv4_only" {
		t.Fatalf("корневая не сброшена к значению галки: %q", root(st))
	}

	resolveStrategy := func(vars map[string]string, settings map[string]string) (interface{}, bool) {
		t.Helper()
		m := partsTestModel(t, nil)
		m.CustomRules = nil
		m.SettingsVars = settings
		m.PresetRefs = wizardmodels.SyncStateRulesToPresetRefs([]corestate.Rule{{Kind: corestate.RuleKindPreset, Ref: "traffic-processing", Enabled: true, Num: &num, Vars: vars}})
		m.RuleOrder = []wizardmodels.RuleSlot{{Kind: wizardmodels.SlotKindPresetRef, Index: 0}}
		cfg := buildPartsModel(t, m, false)
		for _, r := range cfg.Route.Rules {
			if r["action"] == "resolve" {
				s, ok := r["strategy"]
				return s, ok
			}
		}
		t.Fatalf("правила resolve нет: %v", cfg.Route.Rules)
		return nil, false
	}
	if s, _ := resolveStrategy(st.Rules[0].Vars, map[string]string{"resolve_strategy": root(st)}); s != "prefer_ipv6" {
		t.Errorf("после переноса strategy = %v, ожидалось prefer_ipv6 как до", s)
	}
	if s, ok := resolveStrategy(map[string]string{"strategy": "none"}, nil); ok {
		t.Errorf("Not set: у правила resolve осталось strategy=%v", s)
	}
	if s, _ := resolveStrategy(nil, map[string]string{"ipv6_enabled": "true", "resolve_strategy": "prefer_ipv4"}); s != "prefer_ipv4" {
		t.Errorf("Auto при Enable IPv6: strategy = %v", s)
	}
	if s, _ := resolveStrategy(nil, nil); s != "ipv4_only" {
		t.Errorf("Auto без IPv6: strategy = %v", s)
	}

	// Перенос разовый: выбор Auto (ключ снят) после повторного чтения
	// остаётся Auto.
	st.Rules[0].Vars = nil
	blob, err = st.MarshalV8()
	if err != nil {
		t.Fatal(err)
	}
	again, err := corestate.Parse(blob)
	if err != nil {
		t.Fatal(err)
	}
	if v := again.Rules[0].Vars["strategy"]; v != "" {
		t.Errorf("повторное чтение вернуло стратегию в пресет: %q", v)
	}
}

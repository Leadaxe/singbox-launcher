package business

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// SPEC 203: удаление Направления переводит правила, пресеты, route.final и
// DNS на ОДНУ выбранную цель, а detour, позиции цепочек, члены групп и опции
// других Направлений снимает. Один тест на все роды ссылок: пропущенный род
// оставит ссылку в никуда, и заметно это станет только на сборке.
func TestDeleteDirectionSwitchesTargetsAndDropsLinks(t *testing.T) {
	m := &wizardmodels.WizardModel{
		GlobalOutbounds: []configtypes.Direction{
			{Tag: "vpn-1", Type: "selector"},
			{Tag: "vpn-2", Type: "selector", Auto: &configtypes.DirectionAuto{}},
			{Tag: "vpn-3", Type: "selector", AddOutbounds: []string{"vpn-2", "direct-out"}},
		},
		CustomRules: []*wizardmodels.RuleState{
			{SelectedOutbound: "vpn-2"},
			{SelectedOutbound: "vpn-2-auto"},
			{SelectedOutbound: "vpn-1"},
		},
		SelectedFinalOutbound: "vpn-2",
		SettingsVars:          map[string]string{"route_final": "vpn-2"},
		PresetRefs: []*wizardmodels.PresetRefState{
			{Ref: "russian", Enabled: true, Vars: map[string]string{"out": "vpn-2"}},
		},
		Sources: []corestate.Source{
			{Node: corestate.Node{Kind: corestate.SourceKindServer, Tag: "srv", Detour: &corestate.NodeLink{Tag: "vpn-2"}}},
			{Node: corestate.Node{Kind: corestate.SourceKindChain, Tag: "ch", Hops: []corestate.NodeLink{{Tag: "node-a"}, {Tag: "vpn-2"}}}},
			{Node: corestate.Node{Kind: corestate.SourceKindAuto, Tag: "grp", Group: &corestate.AutoGroup{
				Members: []corestate.NodeLink{{Type: configtypes.LinkTypeDirection, Tag: "vpn-2"}, {Type: configtypes.LinkTypeDirection, Tag: "vpn-1"}},
			}}},
		},
		DNSServers: []json.RawMessage{
			json.RawMessage(`{"tag":"dns-proxy","type":"udp","server":"1.1.1.1","detour":"vpn-2"}`),
		},
	}

	imp := DirectionDeleteImpactOf(m, "vpn-2")
	if len(imp.Rules) == 0 || !imp.RouteFinal || len(imp.DNS) != 1 || len(imp.Detours) != 2 || len(imp.Groups) != 1 || len(imp.Directions) != 1 {
		t.Fatalf("перечень задетого неполон: %+v", imp)
	}
	if m.CustomRules[0].SelectedOutbound != "vpn-2" || len(m.Sources[1].Hops) != 2 {
		t.Fatal("перечень задетого поменял модель")
	}

	DeleteDirection(m, "vpn-2", "vpn-3")

	for _, d := range m.GlobalOutbounds {
		if d.Tag == "vpn-2" {
			t.Fatal("Направление не удалено")
		}
	}
	if m.CustomRules[0].SelectedOutbound != "vpn-3" || m.CustomRules[1].SelectedOutbound != "vpn-3" {
		t.Errorf("правила не на цели: %q, %q", m.CustomRules[0].SelectedOutbound, m.CustomRules[1].SelectedOutbound)
	}
	if m.CustomRules[2].SelectedOutbound != "vpn-1" {
		t.Errorf("чужая цель задета: %q", m.CustomRules[2].SelectedOutbound)
	}
	if m.SelectedFinalOutbound != "vpn-3" || m.SettingsVars["route_final"] != "vpn-3" {
		t.Errorf("route.final не на цели: %q / %q", m.SelectedFinalOutbound, m.SettingsVars["route_final"])
	}
	if m.PresetRefs[0].Vars["out"] != "vpn-3" {
		t.Errorf("пресет не на цели: %q", m.PresetRefs[0].Vars["out"])
	}
	var srv map[string]any
	_ = json.Unmarshal(m.DNSServers[0], &srv)
	if srv["detour"] != "vpn-3" {
		t.Errorf("DNS не на цели: %v", srv["detour"])
	}
	if m.Sources[0].Detour != nil {
		t.Errorf("detour не снят: %+v", m.Sources[0].Detour)
	}
	if hops := m.Sources[1].Hops; len(hops) != 1 || hops[0].Tag != "node-a" {
		t.Errorf("позиция цепочки не снята: %+v", hops)
	}
	if mem := m.Sources[2].Group.Members; len(mem) != 1 || mem[0].Tag != "vpn-1" {
		t.Errorf("член группы не снят: %+v", mem)
	}
	if opts := m.GlobalOutbounds[1].AddOutbounds; len(opts) != 1 || opts[0] != "direct-out" {
		t.Errorf("опция Направления не снята: %v", opts)
	}

	// Группа (верхний узел auto): одиночные цели переходят на выбранную, затем
	// ClearRootNodeRefs снимает остальное.
	m.CustomRules[2].SelectedOutbound = "grp"
	m.SelectedFinalOutbound, m.SettingsVars["route_final"] = "grp", "grp"
	if rules, final, _ := RootNodeSingleTargets(m, "grp"); len(rules) != 1 || !final {
		t.Fatalf("ссылки на группу не найдены: %v %v", rules, final)
	}
	m.Sources = m.Sources[:2]
	SwitchRootNodeSingleTargets(m, "grp", "vpn-1")
	ClearRootNodeRefs(m, "grp")
	if m.CustomRules[2].SelectedOutbound != "vpn-1" || m.SelectedFinalOutbound != "vpn-1" || m.SettingsVars["route_final"] != "vpn-1" {
		t.Errorf("цели группы не переведены: %q, %q / %q", m.CustomRules[2].SelectedOutbound, m.SelectedFinalOutbound, m.SettingsVars["route_final"])
	}
}

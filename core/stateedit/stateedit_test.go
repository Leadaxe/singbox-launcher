package stateedit

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// incidentState — состояние с правилами, DNS и Направлением, на которое
// ссылается всё, что удаление сервера обязано почистить или назвать.
func incidentState(t *testing.T) *state.State {
	t.Helper()
	st := state.New()
	st.Directions = []configtypes.Direction{{Tag: "proxy-out", Type: "selector", AddOutbounds: []string{"direct-out", "old-node"}}}
	folder := state.NewFolderSource("Work")
	folder.Nodes = []state.Node{{Kind: state.SourceKindServer, Tag: "f1", Enabled: true,
		Body: json.RawMessage(`{"type":"socks","server":"5.6.7.8","server_port":1080}`), Detour: &state.NodeLink{Tag: "old-node"}}}
	st.Sources = []state.Source{
		state.NewServerSource("old-node", json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)),
		state.NewChainSource("ch", []state.NodeLink{{Tag: "old-node"}}),
		folder,
	}
	n1000, n1001 := 1000, 1001
	st.Rules = []state.Rule{
		{Kind: state.RuleKindInline, Name: "r1", Enabled: true, Num: &n1000, Body: json.RawMessage(`{"domain_suffix":["a.com"],"outbound":"old-node"}`)},
		{Kind: state.RuleKindInline, Name: "r2", Enabled: true, Num: &n1001, Body: json.RawMessage(`{"domain_suffix":["b.com"],"outbound":"proxy-out"}`)},
	}
	st.DNS.Servers = []state.DNSServer{
		{Kind: state.DNSServerKindUser, Tag: "cf", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "1.1.1.1"}},
		{Kind: state.DNSServerKindUser, Tag: "g", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "8.8.8.8"}},
	}
	st.DNS.Rules = []state.DNSRule{{Kind: state.DNSRuleKindUser, Enabled: true, Body: map[string]interface{}{"domain_suffix": []interface{}{"c.com"}, "server": "cf"}}}
	st.Vars = []state.SettingVar{{Name: "dns_final", Value: "cf"}}
	return st
}

const wgBlock = `[Interface]
PrivateKey = 0GCSi+xv9uacc7rK5S8WmwNlf/eqD/6+I34xw6+iDnU=
Address = 10.2.0.2/32

[Peer]
# NL-1
PublicKey = 0q5TxQQMNVQ6wEcLqnHa20G0DP/fpk8YdgLJUYApfTo=
AllowedIPs = 0.0.0.0/0
Endpoint = 149.22.88.129:51820`

// TestStateEditIncidentScenario — сценарий инцидента 08.10.2026 через
// операции состояния: добавление узла не трогает правила, DNS и Направления;
// удаление узла снимает NodeLink и include, а цели правил только называет;
// правила и DNS-записи добавляются и удаляются по одной.
func TestStateEditIncidentScenario(t *testing.T) {
	st := incidentState(t)
	rulesBefore := append([]state.Rule(nil), st.Rules...)
	dnsBefore := len(st.DNS.Servers)
	dnsRulesBefore := len(st.DNS.Rules)
	dirsBefore := append([]string(nil), st.Directions[0].AddOutbounds...)

	link := "vless://2ee2a715-d541-416a-8713-d66567448c2e@91.98.155.240:443?encryption=none&security=none&type=grpc#old-node"
	input := link + "\nhttps://sub.example/token123\n" + wgBlock
	res, err := AddServers(st, nil, AddServersRequest{Input: input})
	if err != nil {
		t.Fatalf("AddServers: %v", err)
	}
	if len(res.Added) != 2 {
		t.Fatalf("added = %+v, want vless + wg", res.Added)
	}
	if res.Added[0].Tag != "old-node #2" {
		t.Errorf("root tag not uniquified: %q", res.Added[0].Tag)
	}
	if len(res.Skipped) != 1 || res.Skipped[0].Reason != SkipSubscriptionURL || res.Skipped[0].Line != 2 {
		t.Errorf("skipped = %+v, want subscription_url at line 2", res.Skipped)
	}
	if !reflect.DeepEqual(st.Rules, rulesBefore) || len(st.DNS.Servers) != dnsBefore || len(st.DNS.Rules) != dnsRulesBefore {
		t.Fatal("adding a server touched rules or DNS")
	}
	if !reflect.DeepEqual(st.Directions[0].AddOutbounds, dirsBefore) {
		t.Fatal("adding a server touched directions")
	}
	again, err := AddServers(st, nil, AddServersRequest{Input: link})
	if err != nil {
		t.Fatalf("AddServers again: %v", err)
	}
	if len(again.Added) != 0 || len(again.Skipped) != 1 || again.Skipped[0].Reason != SkipDuplicate {
		t.Errorf("re-add: %+v, want one duplicate", again)
	}

	del, err := DeleteServer(st, "old-node", "")
	if err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}
	for i := range st.Sources {
		src := &st.Sources[i]
		if src.Kind == state.SourceKindChain && len(src.Hops) != 0 {
			t.Errorf("chain hop to deleted node kept: %+v", src.Hops)
		}
		if src.Kind == state.SourceKindFolder && src.Nodes[0].Detour != nil {
			t.Error("folder node detour to deleted node kept")
		}
	}
	if len(del.LinksRemoved) != 2 {
		t.Errorf("links removed = %v, want hop + detour", del.LinksRemoved)
	}
	if got := st.Directions[0].AddOutbounds; !reflect.DeepEqual(got, []string{"direct-out"}) {
		t.Errorf("direction include = %v, want [direct-out]", got)
	}
	if len(del.Dangling) != 1 || !strings.Contains(del.Dangling[0], `"r1"`) {
		t.Errorf("dangling = %v, want rule r1", del.Dangling)
	}
	if _, err := DeleteServer(st, "old-node", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v, want ErrNotFound", err)
	}

	var fe *FieldError
	_, err = AddRule(st, nil, nil, state.Rule{Kind: state.RuleKindInline, Name: "bad", Body: json.RawMessage(`{"domain":["x"],"outbound":"nowhere"}`)})
	if !errors.As(err, &fe) || fe.Field != "body.outbound" {
		t.Fatalf("unknown outbound: %v, want FieldError body.outbound", err)
	}
	num, err := AddRule(st, nil, nil, state.Rule{Kind: state.RuleKindInline, Name: "ok", Enabled: true, Body: json.RawMessage(`{"domain":["x"],"outbound":"proxy-out"}`)})
	if err != nil || num != 1002 {
		t.Fatalf("AddRule: num=%d err=%v, want 1002", num, err)
	}
	for i := 1; i < len(st.Rules); i++ {
		if *st.Rules[i-1].Num > *st.Rules[i].Num {
			t.Fatalf("rules not sorted by num: %d before %d", *st.Rules[i-1].Num, *st.Rules[i].Num)
		}
	}
	n1000 := 1000
	removed, err := DeleteRule(st, nil, RuleSelector{Num: &n1000})
	if err != nil || removed.Name != "r1" || len(st.Rules) != 2 {
		t.Fatalf("DeleteRule num=1000: %+v err=%v rules=%d", removed, err, len(st.Rules))
	}

	err = AddDNSServer(st, nil, state.DNSServer{Tag: "cf", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "9.9.9.9"}})
	if !errors.As(err, &fe) || fe.Field != "tag" {
		t.Fatalf("duplicate dns tag: %v, want FieldError tag", err)
	}
	dns := NewDNSEditor(st, nil, nil)
	var conflict *ConflictError
	if _, err := dns.DeleteServer("cf", ""); !errors.As(err, &conflict) || len(conflict.UsedBy) != 2 {
		t.Fatalf("delete of a DNS server in use: %v, want ConflictError naming final and the rule", err)
	}
	dres, err := dns.DeleteServer("cf", "g")
	if err != nil || dres.Moved == nil || len(dres.Moved.Refs) != 2 {
		t.Fatalf("DeleteServer with target: %+v, %v", dres, err)
	}
	if len(st.Vars) != 1 || st.Vars[0].Value != "g" || st.DNS.Rules[0].Body["server"] != "g" {
		t.Errorf("references not moved: vars=%+v rules=%+v", st.Vars, st.DNS.Rules)
	}

	// Пресет уходит, а на его группу ведёт правило: группа остаётся
	// собственной вместе с правкой пользователя; пресет вернулся — правка
	// лежит поверх. Группа, на которую не ведёт никто, уходит с пресетом.
	td := &template.TemplateData{Presets: []template.Preset{{ID: "ru", Outbounds: []template.PresetOutbound{
		{Tag: "ru-vpn", Type: "selector", Filters: map[string]interface{}{"tag": "/ru/i"}, AddOutbounds: []string{"direct-out"}},
		{Tag: "ru-spare", Type: "selector", AddOutbounds: []string{"direct-out"}},
	}}}}
	preset := state.NewPresetRule("ru", nil)
	preset.Enabled = true
	if _, err := AddRule(st, td, nil, preset); err != nil {
		t.Fatalf("AddRule preset: %v", err)
	}
	group := func(tag string) *configtypes.Direction {
		for i := range st.Directions {
			if st.Directions[i].Tag == tag {
				return &st.Directions[i]
			}
		}
		return nil
	}
	mine := map[string]interface{}{"tag": "/mine/i"}
	group("ru-vpn").Updates = []configtypes.OutboundUpdate{{Ref: configtypes.RefUser, Patch: map[string]interface{}{"filters": mine}}}
	if _, err := AddRule(st, td, nil, state.Rule{Kind: state.RuleKindInline, Name: "to group", Enabled: true, Body: json.RawMessage(`{"domain":["y"],"outbound":"ru-vpn"}`)}); err != nil {
		t.Fatalf("AddRule to group: %v", err)
	}
	own := func(step string) {
		t.Helper()
		if d := group("ru-vpn"); d == nil || d.Ref != "" || !reflect.DeepEqual(d.Filters, mine) || group("ru-spare") != nil {
			t.Fatalf("%s: directions = %+v", step, st.Directions)
		}
	}
	bound := func(step string) {
		t.Helper()
		if d := group("ru-vpn"); d == nil || d.Ref != "ru" || len(d.Updates) != 1 || !reflect.DeepEqual(d.Updates[0].Patch["filters"], mine) {
			t.Fatalf("%s: directions = %+v", step, st.Directions)
		}
	}
	toggled := func(on bool) []state.Rule {
		next := append([]state.Rule(nil), st.Rules...)
		for i := range next {
			if next[i].Ref == "ru" {
				next[i].Enabled = on
			}
		}
		return next
	}
	SetRules(st, td, toggled(false))
	own("preset off")
	SetRules(st, td, toggled(true))
	bound("preset on")
	if _, err := DeleteRule(st, td, RuleSelector{Ref: "ru"}); err != nil {
		t.Fatalf("DeleteRule preset: %v", err)
	}
	own("preset deleted")
	if _, err := AddRule(st, td, nil, preset); err != nil {
		t.Fatalf("AddRule preset again: %v", err)
	}
	bound("preset added again")

	// Пресеты прежние — DNS и Направления не меняются: ни у пресета, которого
	// нет в шаблоне, ни у собственного Направления с тегом группы шаблона.
	// Неотчуждаемый пресет, пропущенный в replace, досеет загрузка: выключатель
	// его DNS-правила и правка его группы остаются.
	fixed := false
	td.Presets = append(td.Presets, template.Preset{ID: "head", Sortable: &fixed, DefaultEnabled: true,
		DNSRule:   map[string]interface{}{"domain": []interface{}{"h"}, "action": "reject"},
		Outbounds: []template.PresetOutbound{{Tag: "head-vpn", Type: "selector", AddOutbounds: []string{"direct-out"}}}})
	td.ParserConfig = `{"ParserConfig":{"outbounds":[{"tag":"proxy-out","type":"selector","filters":{"tag":"/x/i"}}]}}`
	edit := []configtypes.OutboundUpdate{{Ref: configtypes.RefUser, Patch: map[string]interface{}{"filters": mine}}}
	st.Directions = append(st.Directions, configtypes.Direction{Tag: "head-vpn", Ref: "head", Updates: edit},
		configtypes.Direction{Tag: "gone-vpn", Ref: "gone", Updates: edit})
	st.DNS.Rules = append(st.DNS.Rules, state.DNSRule{Kind: state.DNSRuleKindPreset, Ref: "head"},
		state.DNSRule{Kind: state.DNSRuleKindPreset, Ref: "gone"})
	gone := state.NewPresetRule("gone", nil)
	gone.Enabled = true
	st.Rules = append(st.Rules, gone)
	snapshot := func() string {
		raw, err := json.Marshal([]interface{}{st.Directions, st.DNS})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	before := snapshot()
	inline := state.Rule{Kind: state.RuleKindInline, Name: "extra", Enabled: true, Body: json.RawMessage(`{"domain":["z"],"outbound":"direct-out"}`)}
	SetRules(st, td, append(append([]state.Rule(nil), st.Rules...), inline))
	if after := snapshot(); after != before {
		t.Fatalf("presets untouched, but DNS or directions changed:\n%s\n%s", before, after)
	}
	SetRules(st, td, toggled(false))
	own("preset off, head omitted")
	if d := group("head-vpn"); d == nil || d.Ref != "head" || len(d.Updates) != 1 {
		t.Errorf("group of the omitted fixed preset: %+v", d)
	}
	kept := false
	for _, r := range st.DNS.Rules {
		kept = kept || (r.Ref == "head" && !r.Enabled)
	}
	if !kept {
		t.Errorf("dns rule switch of the omitted fixed preset lost: %+v", st.DNS.Rules)
	}
	for _, r := range st.Rules {
		if r.Ref == "head" {
			t.Error("the seeded preset must not be written")
		}
	}
}

// TestSetServerDetourImpairScenario — сценарий теста с impair (SPEC 164 ядра,
// SPEC 190): impair-узел добавляется как любой сервер из JSON, на него вешается
// detour корневого сервера и члена папки, потом снимается. Цель обязана
// существовать, сам на себя узел не вешается.
func TestSetServerDetourImpairScenario(t *testing.T) {
	st := incidentState(t)
	res, err := AddServers(st, nil, AddServersRequest{Input: `{"type":"impair","tag":"imp","link_params":{"profile":"lte-walk"}}`})
	if err != nil || len(res.Added) != 1 || res.Added[0].Type != "impair" {
		t.Fatalf("add impair: %v %+v", err, res)
	}
	got, err := SetServerDetour(st, nil, "old-node", "", &DetourRef{Tag: "imp"})
	if err != nil || got.Detour == nil || got.Detour.Tag != "imp" || st.Sources[0].Detour == nil || st.Sources[0].Detour.Tag != "imp" {
		t.Fatalf("set root detour: %v %+v", err, got)
	}
	got, err = SetServerDetour(st, nil, "f1", "Work", &DetourRef{Tag: "imp"})
	if err != nil || got.Previous == nil || got.Previous.Tag != "old-node" || got.Detour.Tag != "imp" {
		t.Fatalf("set folder detour: %v %+v", err, got)
	}
	if _, err := SetServerDetour(st, nil, "old-node", "", nil); err != nil || st.Sources[0].Detour != nil {
		t.Fatalf("clear detour: %v, detour %+v", err, st.Sources[0].Detour)
	}
	if _, err := SetServerDetour(st, nil, "old-node", "", &DetourRef{Tag: "nope"}); err == nil {
		t.Error("an unknown detour target must be refused")
	}
	if _, err := SetServerDetour(st, nil, "imp", "", &DetourRef{Tag: "imp"}); err == nil {
		t.Error("a node must not dial through itself")
	}
	if _, err := SetServerDetour(st, nil, "missing", "", nil); err == nil {
		t.Error("a missing node must be refused")
	}
}

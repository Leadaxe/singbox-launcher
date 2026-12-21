package backup

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/state"
)

// Добавленный сервер уступает имя любому здешнему узлу — выключенному серверу
// папки и узлу подписки тоже; detour другого узла файла и цель правила идут за
// ним, здешние узлы не переименовываются.
func TestImportedServersGetFreeNames(t *testing.T) {
	node := func(tag, pw string, on bool) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: on, Body: json.RawMessage(
			`{"type":"trojan","server":"example-1.com","server_port":443,"password":"` + pw + `"}`)}
	}
	s := state.New()
	s.Sources = []state.Source{
		{ID: "01OFF", Name: "Off", Node: state.Node{Kind: state.SourceKindFolder, Enabled: true},
			TagPolicy: &state.TagPolicy{Prefix: "W-"}, Nodes: []state.Node{node("DE", "off", false)}},
		{ID: "01SUB", URL: "https://example-9.com/s", Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true},
			TagPolicy: &state.TagPolicy{Prefix: "W-"}, Nodes: []state.Node{node("DE #2", "sub", true)}},
	}
	f, _, err := Parse([]byte(`{"lx_backup":2,"exported_by":{"app":"launcher","version":"t","platform":"t"},
		"sources":[
			{"kind":"server","tag":"via","enabled":true,"detour":{"folder_id":"01FILE","tag":"DE"},"body":{"type":"trojan","server":"example-2.com","server_port":443,"password":"via"}},
			{"kind":"folder","id":"01FILE","name":"Work","enabled":true,"tag_policy":{"prefix":"W-"},"nodes":[
				{"kind":"server","tag":"DE","enabled":true,"body":{"type":"trojan","server":"example-3.com","server_port":443,"password":"file"}}]}],
		"rules":[{"kind":"inline","name":"r","enabled":true,"num":1000,"body":{"domain":["a.example"],"outbound":"W-DE"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportFile(s, f, ImportOptions{KnownOutbounds: []string{"vpn-1"}}); err != nil {
		t.Fatal(err)
	}
	if s.Sources[0].Nodes[0].Tag != "DE" || s.Sources[1].Nodes[0].Tag != "DE #2" {
		t.Errorf("a node that was here got renamed: %+v", s.Sources[:2])
	}
	if got := s.Sources[3].Nodes[0].Tag; got != "DE #3" {
		t.Fatalf("imported server = %q, want DE #3", got)
	}
	if d := s.Sources[2].Detour; d == nil || *d != (state.NodeLink{FolderID: "01FILE", Tag: "DE #3"}) {
		t.Errorf("detour = %+v", d)
	}
	if !s.Rules[0].Enabled || ruleTarget10(s.Rules[0]) != "W-DE #3" {
		t.Errorf("rule = %+v → %q", s.Rules[0].Enabled, ruleTarget10(s.Rules[0]))
	}
}

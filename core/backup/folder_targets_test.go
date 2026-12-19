package backup

import (
	"encoding/json"
	"reflect"
	"testing"

	"singbox-launcher/core/state"
)

// BACKUP.md §3: цель файла на сервер папки идёт за этим сервером, даже если
// слияние дало ему другое имя, — а не остаётся на здешнем тёзке.
// route.final сервер папки не берёт.
func TestImportFolderServerTargetsFollowTheMerge(t *testing.T) {
	s := state.New()
	s.Sources = []state.Source{{ID: "01HERE", Name: "Work", Node: state.Node{Kind: state.SourceKindFolder, Enabled: true},
		Nodes: []state.Node{{Kind: state.SourceKindServer, Tag: "DE", Enabled: true, Body: json.RawMessage(
			`{"type":"trojan","server":"example-1.com","server_port":443,"password":"local"}`)}}}}

	f, _, err := Parse([]byte(`{"lx_backup":2,"exported_by":{"app":"launcher","version":"t","platform":"t"},
		"sources":[{"kind":"folder","id":"01FILE","name":"Work","enabled":true,"nodes":[
			{"kind":"server","tag":"DE","enabled":true,"body":{"type":"trojan","server":"example-2.com","server_port":443,"password":"file"}}]}],
		"rules":[{"kind":"inline","name":"r","enabled":true,"num":1000,"body":{"domain":["a.example"],"outbound":"DE"}}],
		"route":{"final":"DE"},
		"dns":{"servers":[{"kind":"user","tag":"d","enabled":true,"body":{"type":"udp","server":"1.1.1.1","detour":"DE"}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportFile(s, f, ImportOptions{KnownOutbounds: []string{"vpn-1"}}); err != nil {
		t.Fatal(err)
	}

	want := ""
	for _, o := range state.OwnServers(s.Sources) {
		var body struct{ Password string }
		_ = json.Unmarshal(s.Sources[o.Source].Nodes[o.Node].Body, &body)
		if body.Password == "file" {
			want = o.Tag
		}
	}
	if want == "" || want == "DE" {
		t.Fatalf("the file's server must get its own name here, got %q", want)
	}
	if len(s.Rules) != 1 || !s.Rules[0].Enabled || ruleTarget10(s.Rules[0]) != want {
		t.Errorf("rules = %+v, want an enabled rule to %q", s.Rules, want)
	}
	if srv := s.DNS.Servers[0]; !srv.Enabled || srv.Body["detour"] != want {
		t.Errorf("DNS server = %+v, want detour %q", srv, want)
	}
	for _, v := range s.Vars {
		if v.Name == "route_final" && v.Value != "" {
			t.Errorf("route.final took a folder server: %q", v.Value)
		}
	}
}

// Узел подписки приёмника целью не подставляется, даже если тег совпал; цель
// части правила и переменная пресета идут за сервером файла, а неясная цель
// выключает правило.
func TestImportFolderServerTargetsOtherCarriers(t *testing.T) {
	body := func(pw string) string {
		return `{"type":"trojan","server":"example-1.com","server_port":443,"password":"` + pw + `"}`
	}
	s := state.New()
	s.Sources = []state.Source{{ID: "01SUB", Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true}, URL: "https://example-9.com/s",
		TagPolicy: &state.TagPolicy{Prefix: "S "}, Nodes: []state.Node{{Kind: state.SourceKindServer, Tag: "JP", Enabled: true, Body: json.RawMessage(body("sub"))}}}}
	folder := func(id, prefix, tag string) string {
		return `{"kind":"folder","id":"` + id + `","name":"` + id + `","enabled":true,"tag_policy":{"prefix":"` + prefix + `"},"nodes":[{"kind":"server","tag":"` + tag + `","enabled":true,"body":` + body(id) + `}]}`
	}
	f, _, err := Parse([]byte(`{"lx_backup":2,"exported_by":{"app":"lxbox","version":"t","platform":"t"},
		"sources":[` + folder("01A", "Work", "DE") + `,` + folder("01B", "T", "SE") + `,` + folder("01C", "T", "SE") + `],
		"rules":[
			{"kind":"inline","name":"sub","enabled":true,"num":1000,"body":{"domain":["a.example"],"outbound":"S JP"}},
			{"kind":"inline","name":"parts","enabled":true,"num":1001,"body":[{"domain":["b.example"],"outbound":"Work DE"},{"domain":["c.example"],"outbound":"direct-out"}]},
			{"kind":"inline","name":"parts two","enabled":true,"num":1002,"body":[{"domain":["d.example"],"outbound":"T SE"},{"domain":["e.example"],"outbound":"direct-out"}]},
			{"kind":"preset","ref":"p","enabled":true,"num":1003,"vars":{"outbound":"Work DE","note":"Work DE"}},
			{"kind":"preset","ref":"p","enabled":true,"num":1004,"vars":{"outbound":"T SE"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	decls := &state.RecordVarDecls{Presets: map[string][]state.RecordVarDecl{"p": {{Name: "outbound", Type: "outbound"}, {Name: "note", Type: "text"}}}}
	if _, err := ImportFile(s, f, ImportOptions{KnownOutbounds: []string{"vpn-1"}, KnownPresets: []string{"p"}, RecordVars: decls}); err != nil {
		t.Fatal(err)
	}
	var on []bool
	for _, r := range s.Rules {
		on = append(on, r.Enabled)
	}
	if !reflect.DeepEqual(on, []bool{false, true, false, true, false}) {
		t.Fatalf("enabled = %v", on)
	}
	var parts []struct{ Outbound string }
	if err := json.Unmarshal(s.Rules[1].Body, &parts); err != nil || parts[0].Outbound != "WorkDE" {
		t.Errorf("parts = %s", s.Rules[1].Body)
	}
	if v := s.Rules[3].Vars; v["outbound"] != "WorkDE" || v["note"] != "Work DE" {
		t.Errorf("preset vars = %v", v)
	}
}

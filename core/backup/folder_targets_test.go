package backup

import (
	"encoding/json"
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

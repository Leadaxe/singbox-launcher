package business

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Строка Handshake detour: что предлагается и что она знает об узле.
func TestHandshakeRow(t *testing.T) {
	prev := build.CoreVersionForTarget
	defer func() { build.CoreVersionForTarget = prev }()
	core := "1.15.0-lx.1-rc.12"
	build.CoreVersionForTarget = func(template.TargetSpec) string { return core }
	src := func(id, tag, body string) corestate.Source {
		return corestate.Source{ID: id, Node: corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(body)}}
	}
	const plain = `{"type":"trojan","server":"example-1.com","server_port":443,"password":"x"}`
	const warp = `{"type":"masque","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32"}`
	model := &wizardmodels.WizardModel{
		Sources: []corestate.Source{src("W", "warp", warp), src("D", "de", plain), src("N", "nl", plain), src("X", "own-direct", `{"type":"direct"}`),
			{ID: "C", Node: corestate.Node{Kind: corestate.SourceKindChain, Tag: "chain", Enabled: true, Hops: []corestate.NodeLink{{Tag: "de"}}}},
			{ID: "F", Name: "Work", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true}, Nodes: []corestate.Node{src("", "w1", plain).Node, src("", "w-direct", `{"type":"direct"}`).Node}}},
		GlobalOutbounds: []configtypes.Direction{{Tag: "servers"}, {Tag: "with-direct", AddOutbounds: []string{"direct-out"}}, {Tag: "nested", AddOutbounds: []string{"with-direct"}}, {Tag: "auto", Type: "urltest", AddOutbounds: []string{"direct-out"}}, {Tag: "with-block", AddOutbounds: []string{"block-out"}}},
	}
	model.Sources[2].Detour = &corestate.NodeLink{Tag: "warp"} // nl ходит через warp
	rowOf := func(edit func(*corestate.Source)) HandshakeRow {
		s := model.Sources[0]
		if edit != nil {
			edit(&s)
		}
		return HandshakeRowOf(model, &s, "", "", "none")
	}

	row := rowOf(nil)
	var got []string
	for _, o := range row.Options {
		if c := row.Choices[o]; c.Loop {
			o += "!"
		}
		got = append(got, strings.TrimPrefix(o, detourNodeMarker))
	}
	sort.Strings(got)
	if want := "Work / w1,de,nested,nl!,none,servers,with-direct"; strings.Join(got, ",") != want {
		t.Errorf("options %v, want %s", got, want)
	}
	if !row.Applies || row.OldCore || row.Set || row.Conflict != "" {
		t.Errorf("plain row: %+v", row.HandshakeVerdict)
	}

	pick := func(tag string) func(*corestate.Source) {
		return func(s *corestate.Source) { s.HandshakeDetour = &corestate.NodeLink{Tag: tag} }
	}
	if r := rowOf(pick("nested")); !r.Set || r.Lost || r.Group != "nested" {
		t.Errorf("a Direction with Direct next to servers: %+v", r)
	}
	if r := rowOf(pick("de")); !r.Set || r.Lost || r.Target != "de" || r.Group != "" {
		t.Errorf("jump server: %+v", r)
	}
	for _, tag := range []string{"gone", "auto", "with-block", "own-direct", "nl", "chain"} {
		if r := rowOf(pick(tag)); !r.Set || !r.Lost {
			t.Errorf("%s: the row does not say that the server is left out: lost=%v", tag, r.Lost)
		}
	}
	body := func(b string) func(*corestate.Source) {
		return func(s *corestate.Source) { s.Body = json.RawMessage(b) }
	}
	for name, c := range map[string]struct {
		body     string
		conflict bool
	}{
		"HTTP/2":  {strings.Replace(warp, `"ip"`, `"vhttp":"h2","ip"`, 1), true},
		"IPv6":    {strings.Replace(warp, "162.159.198.2", "2606:4700:103::2", 1), true},
		"198.1":   {strings.Replace(warp, "198.2", "198.1", 1), false},
		"199.1":   {strings.Replace(warp, "198.2", "199.1", 1), false},
		"192.1":   {strings.Replace(warp, "198.2", "192.1", 1), false},
		"199.2":   {strings.Replace(warp, "198.2", "199.2", 1), false},
		"other":   {strings.Replace(warp, "162.159.198.2", "162.159.193.5", 1), false},
		"generic": {strings.Replace(warp, `"ip"`, `"profile":"standard","ip"`, 1), true},
	} {
		if r := rowOf(body(c.body)); !r.Applies || (r.Conflict != "") != c.conflict {
			t.Errorf("%s: %+v", name, r.HandshakeVerdict)
		}
	}
	if r := rowOf(body(plain)); r.Applies {
		t.Error("the row is offered to a server that is not WARP")
	}
	if r := rowOf(func(s *corestate.Source) { s.Detour = &corestate.NodeLink{Tag: "de"} }); !r.Detour {
		t.Error("detour of the server is not noticed")
	}
	for _, v := range []string{"1.14.11-lx.61", "1.15.0-lx.1-rc.9", ""} {
		core = v
		if r := rowOf(nil); !r.OldCore || r.Core != v || r.MinCore != "1.15.0-lx.1-rc.10" {
			t.Errorf("core %q: %+v", v, r)
		}
	}
}

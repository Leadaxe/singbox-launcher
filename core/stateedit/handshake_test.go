package stateedit

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// Jump-сервер узла WARP: всё, с чем сборка выбросила бы узел из конфига, запрос
// отклоняет и состояние не меняет; снять ссылку можно всегда.
func TestSetHandshakeDetour(t *testing.T) {
	prev := build.CoreVersionForTarget
	defer func() { build.CoreVersionForTarget = prev }()
	const fresh = "1.15.0-lx.1-rc.10"
	link := func(folder, tag string) *state.NodeLink { return &state.NodeLink{FolderID: folder, Tag: tag} }
	node := func(tag, body string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(body)}
	}
	warp := func(server, extra string) string {
		return `{"type":"masque","server":"` + server + `","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32"` + extra + `}`
	}
	const plain = `{"type":"trojan","server":"example-1.com","server_port":443,"password":"x"}`
	fresh15 := func() *state.State {
		off := node("off", plain)
		off.Enabled = false
		st := &state.State{Sources: []state.Source{
			{Node: node("warp", warp("162.159.198.2", ""))},
			{Node: node("de", plain)}, {Node: off},
			{Node: node("own-direct", `{"type":"direct"}`)},
			{Node: node("h2", warp("162.159.198.2", `,"vhttp":"h2"`))},
			{Node: node("v6", warp("2606:4700:103::2", ""))},
			{Node: node("other", warp("example-2.com", `,"profile":"standard"`))},
			{Node: node("fine", warp("162.159.199.2", ""))},
			{Node: state.Node{Kind: state.SourceKindChain, Tag: "chain", Enabled: true, Hops: []state.NodeLink{{Tag: "de"}}}},
			{Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, ID: "01F", Name: "Work", Nodes: []state.Node{node("w1", plain), node("in", warp("162.159.198.2", ""))}},
		}}
		st.Sources[1].Detour = nil
		st.Directions = []configtypes.Direction{
			{Tag: "servers"}, {Tag: "with-direct", AddOutbounds: []string{"direct-out"}},
			{Tag: "nested", AddOutbounds: []string{"with-direct"}}, {Tag: "own", AddOutbounds: []string{"own-direct"}},
			{Tag: "auto", Type: "urltest", AddOutbounds: []string{"own-direct"}}, {Tag: "with-block", AddOutbounds: []string{"block-out"}},
			{Tag: "sleeping", Disabled: true},
		}
		return st
	}
	for _, c := range []struct {
		name, core, tag, folder string
		ref                     DetourRef
		edit                    func(*state.State)
		want                    string // пусто — принято
	}{
		{name: "server", tag: "warp", ref: DetourRef{Tag: "de"}},
		{name: "folder member", tag: "warp", ref: DetourRef{Tag: "w1", Folder: "Work"}},
		{name: "node of a folder", tag: "in", folder: "Work", ref: DetourRef{Tag: "de"}},
		{name: "direction of servers", tag: "warp", ref: DetourRef{Tag: "servers"}},
		{name: "another good address", tag: "fine", ref: DetourRef{Tag: "de"}},
		{name: "old core", core: "1.14.11-lx.61", tag: "warp", ref: DetourRef{Tag: "de"}, want: "needs core 1.15.0-lx.1-rc.10 or newer, installed: 1.14.11-lx.61"},
		{name: "rc.9", core: "1.15.0-lx.1-rc.9", tag: "warp", ref: DetourRef{Tag: "de"}, want: "needs core"},
		{name: "unknown core", core: "-", tag: "warp", ref: DetourRef{Tag: "de"}, want: "is unknown"},
		{name: "not WARP", tag: "de", ref: DetourRef{Tag: "warp"}, want: "not a WARP server"},
		{name: "HTTP/2", tag: "h2", ref: DetourRef{Tag: "de"}, want: "HTTP/2"},
		{name: "IPv6", tag: "v6", ref: DetourRef{Tag: "de"}, want: "IPv6"},
		{name: "not Cloudflare", tag: "other", ref: DetourRef{Tag: "de"}, want: "not Cloudflare"},
		{name: "own detour", tag: "warp", ref: DetourRef{Tag: "de"}, edit: func(s *state.State) { s.Sources[0].Detour = link("", "de") }, want: "cannot have both"},
		{name: "detour of the folder", tag: "in", folder: "Work", ref: DetourRef{Tag: "de"}, edit: func(s *state.State) { s.Sources[9].Detour = link("", "de") }, want: "cannot have both"},
		{name: "itself", tag: "warp", ref: DetourRef{Tag: "warp"}, want: "through itself"},
		{name: "off", tag: "warp", ref: DetourRef{Tag: "off"}, want: "switched off"},
		{name: "direction off", tag: "warp", ref: DetourRef{Tag: "sleeping"}, want: "switched off"},
		{name: "chain", tag: "warp", ref: DetourRef{Tag: "chain"}, want: "chain"},
		{name: "direct", tag: "warp", ref: DetourRef{Tag: "direct-out"}, want: "directly"},
		{name: "own direct", tag: "warp", ref: DetourRef{Tag: "own-direct"}, want: "directly"},
		{name: "direction with direct", tag: "warp", ref: DetourRef{Tag: "with-direct"}},
		{name: "nested direct", tag: "warp", ref: DetourRef{Tag: "nested"}},
		{name: "direction with own direct", tag: "warp", ref: DetourRef{Tag: "own"}},
		{name: "auto-select with direct", tag: "warp", ref: DetourRef{Tag: "auto"}, want: "by itself"},
		{name: "direction with a block", tag: "warp", ref: DetourRef{Tag: "with-block"}, want: "block"},
		{name: "missing", tag: "warp", ref: DetourRef{Tag: "nope"}, want: "unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			core := c.core
			if core == "" {
				core = fresh
			}
			build.CoreVersionForTarget = func(template.TargetSpec) string { return strings.TrimPrefix(core, "-") }
			st := fresh15()
			if c.edit != nil {
				c.edit(st)
			}
			before, _ := json.Marshal(st)
			res, err := SetHandshakeDetour(st, nil, c.tag, c.folder, &c.ref)
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("got %+v, %v; want %q", res, err, c.want)
				}
				var fe *FieldError
				if c.ref.Tag == "nope" && (!errors.As(err, &fe) || fe.Field != HandshakeDetourField || strings.Contains(fe.Msg, "detour target")) {
					t.Errorf("the refusal names another field: %#v", err)
				}
				if after, _ := json.Marshal(st); string(after) != string(before) {
					t.Error("a refused request changed the state")
				}
				return
			}
			if err != nil || res.HandshakeDetour == nil {
				t.Fatalf("got %+v, %v", res, err)
			}
			// Рядом с jump-сервером detour не ставится.
			if _, err := SetServerDetour(st, nil, c.tag, c.folder, &DetourRef{Tag: "de"}); err == nil || !strings.Contains(err.Error(), "cannot have both") {
				t.Errorf("detour next to it: %v", err)
			}
			build.CoreVersionForTarget = func(template.TargetSpec) string { return "1.14.11-lx.61" }
			if res, err := SetHandshakeDetour(st, nil, c.tag, c.folder, nil); err != nil || res.Previous == nil {
				t.Errorf("clear on the old core: %+v, %v", res, err)
			}
		})
	}
}

// Круг через jump-сервер: warp открывается через nl, а nl ходит через warp.
func TestHandshakeDetourCircleIsRefused(t *testing.T) {
	prev := build.CoreVersionForTarget
	defer func() { build.CoreVersionForTarget = prev }()
	build.CoreVersionForTarget = func(template.TargetSpec) string { return "1.15.0-lx.1-rc.12" }
	node := func(tag, body string) state.Source {
		return state.Source{Node: state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(body)}}
	}
	st := &state.State{Sources: []state.Source{
		node("warp", `{"type":"masque","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32"}`),
		node("nl", `{"type":"trojan","server":"example-1.com","server_port":443,"password":"x"}`)}}
	st.Sources[1].Detour = &state.NodeLink{Tag: "warp"}
	links := WatchLinks(st, nil, HandshakeDetourField)
	if _, err := SetHandshakeDetour(st, nil, "warp", "", &DetourRef{Tag: "nl"}); err != nil {
		t.Fatal(err)
	}
	if err := links.Check(st); err == nil || !strings.Contains(err.Error(), "circle") {
		t.Errorf("circle: %v", err)
	}
}

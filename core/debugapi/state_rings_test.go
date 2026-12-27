package debugapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestStateEditRefusesRing — правка, которая замыкает круг ссылок, ведёт сервер
// через цепочку или выключенную цель, оставляет основное Направление без серверов
// или роняет цепочку, получает 422 с именами, а state.json остаётся побайтно прежним; обычная правка
// проходит, и круг, который был в файле раньше, посторонней не мешает.
func TestStateEditRefusesRing(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	socks := func(tag string, detour *state.NodeLink) state.Source {
		s := state.NewServerSource(tag, json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`))
		s.Detour = detour
		return s
	}
	opened := func(tag, through string) state.Source {
		s := socks(tag, nil)
		s.HandshakeDetour = &state.NodeLink{Tag: through}
		return s
	}
	root := func(tag string) *state.NodeLink { return &state.NodeLink{Tag: tag} }
	off := func(s state.Source) state.Source { s.Enabled = false; return s }
	group := func(tag string, members ...state.NodeLink) state.Source {
		return state.Source{ID: state.MakeULID(), Node: state.Node{Kind: state.SourceKindAuto, Tag: tag, Enabled: true,
			Group: &state.AutoGroup{GroupType: "urltest", Members: members}}}
	}
	folder := func(name string, detour *state.NodeLink, tags ...string) state.Source {
		f := state.NewFolderSource(name)
		f.ID, f.Detour = "F-"+name, detour
		for _, tag := range tags {
			n := socks(tag, nil).Node
			f.Nodes = append(f.Nodes, n)
		}
		return f
	}
	main := configtypes.Direction{Tag: "proxy-out", Ref: configtypes.RefTemplate}
	mine := func(tag string, disabled bool, include ...string) configtypes.Direction {
		return configtypes.Direction{Tag: tag, Type: "selector", Disabled: disabled, AddOutbounds: include,
			Filters: map[string]interface{}{"tag": "/^nothing$/i"}}
	}
	only := func(tag, nodes string, include ...string) configtypes.Direction {
		d := mine(tag, false, include...)
		d.Filters = map[string]interface{}{"tag": "/^(" + nodes + ")$/i"}
		return d
	}
	detour := func(tag string) string { return `{"detour":{"tag":"` + tag + `"}}` }
	const on = `{"enabled":true}`

	for _, tc := range []struct {
		name               string
		sources            []state.Source
		directions         []configtypes.Direction
		method, path, body string
		want               string // начало причины; пусто — правка проходит
	}{
		{name: "two servers", sources: []state.Source{socks("A", nil), socks("B", root("A"))},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B"),
			want: `"A" goes through "B", and "B" already goes through "A": `},
		{name: "three servers", sources: []state.Source{socks("A", nil), socks("B", root("C")), socks("C", root("A"))},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B"),
			want: `"A" goes through "B", "B" already goes through "C", and "C" already goes through "A": `},
		{name: "a server that is off", sources: []state.Source{off(socks("A", nil)), socks("B", root("A"))},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B"),
			want: `"A" goes through "B", and "B" already goes through "A": `},
		{name: "itself", sources: []state.Source{socks("A", nil)},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("A"), want: `"A" cannot go through itself`},
		{name: "detour of the folder", sources: []state.Source{socks("A", nil), folder("Work", root("A"), "W")},
			method: "PATCH", path: "/state/servers?tag=A", body: `{"detour":{"tag":"W","folder":"Work"}}`,
			want: `"A" goes through "W", and "W" already goes through "A": `},
		{name: "a group with the server", sources: []state.Source{socks("A", nil), group("G", state.NodeLink{Type: "node", Tag: "A"})},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("G"),
			want: `"A" goes through "G", and "G" already goes through "A": `},
		{name: "a chain with the server", sources: []state.Source{socks("A", nil), socks("B", nil), state.NewChainSource("C", []state.NodeLink{{Tag: "A"}, {Tag: "B"}})},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("C"),
			want: `"A" goes through "C", and "C" already goes through "A": `},
		{name: "a detour to a chain", sources: []state.Source{socks("A", nil), socks("B", nil), socks("D", nil), state.NewChainSource("C", []state.NodeLink{{Tag: "D"}, {Tag: "B"}})},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("C"),
			want: `"A" cannot go through "C": "C" is a chain`},
		{name: "a server that is off, a detour to a chain", sources: []state.Source{off(socks("A", nil)), socks("B", nil), socks("D", nil), state.NewChainSource("C", []state.NodeLink{{Tag: "D"}, {Tag: "B"}})},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("C"),
			want: `"A" cannot go through "C": "C" is a chain`},
		{name: "a new server through a chain", sources: []state.Source{socks("B", nil), socks("D", nil), state.NewChainSource("C", []state.NodeLink{{Tag: "D"}, {Tag: "B"}})},
			method: "POST", path: "/state/servers", body: `{"input":"socks5://9.9.9.9:1080#New","detour":{"tag":"C"}}`,
			want: `"New" cannot go through "C": "C" is a chain`},
		{name: "a detour to a server that is off", sources: []state.Source{socks("A", nil), off(socks("B", nil))},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B"),
			want: `"A" cannot go through "B": "B" is switched off or not in the config`},
		{name: "a detour to a server of a folder that is off", sources: []state.Source{socks("A", nil), off(folder("Work", nil, "W"))},
			method: "PATCH", path: "/state/servers?tag=A", body: `{"detour":{"tag":"W","folder":"Work"}}`,
			want: `"A" cannot go through "W": "W" is switched off or not in the config`},
		{name: "a detour to a Direction that is off", sources: []state.Source{socks("A", nil)},
			directions: []configtypes.Direction{main, mine("X", true, "direct-out")},
			method:     "PATCH", path: "/state/servers?tag=A", body: detour("X"),
			want: `"A" cannot go through "X": "X" is switched off or not in the config`},
		{name: "a detour to a group with no servers", sources: []state.Source{socks("A", nil), off(socks("B", nil)), group("G", state.NodeLink{Type: "node", Tag: "B"})},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("G"),
			want: `"A" cannot go through "G": "G" is switched off or not in the config`},
		{name: "the only server through the main Direction", sources: []state.Source{socks("A", nil)},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("proxy-out"),
			want: `This would leave proxy-out without servers: `},
		{name: "the last server through the main Direction", sources: []state.Source{socks("A", root("proxy-out")), socks("B", nil)},
			method: "PATCH", path: "/state/servers?tag=B", body: detour("proxy-out"),
			want: `This would leave proxy-out without servers: `},
		{name: "through its own opener", sources: []state.Source{opened("M", "A"), socks("A", nil)},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("M"),
			want: `"A" goes through "M", and "M" already goes through "A": `},
		{name: "server on, its opener leads back", sources: []state.Source{off(opened("M", "A")), socks("A", root("M"))},
			method: "PATCH", path: "/state/servers/enabled?tag=M", body: on,
			want: `"M" goes through "A", and "A" already goes through "M": `},
		{name: "chain on, a place is taken", sources: []state.Source{socks("A", nil), socks("B", nil), socks("D", nil),
			state.NewChainSource("C1", []state.NodeLink{{Tag: "A"}, {Tag: "B"}}), off(state.NewChainSource("C2", []state.NodeLink{{Tag: "D"}, {Tag: "B"}}))},
			method: "PATCH", path: "/state/chains/enabled?tag=C2", body: on,
			want: `Chain "C2" would not get into the config. `},
		{name: "a hop through the next hop", sources: []state.Source{socks("A", nil), socks("B", nil), state.NewChainSource("C", []state.NodeLink{{Tag: "A"}, {Tag: "B"}})},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B"),
			want: `"B" goes through "A" in chain "C", and "A" already goes through "B": `},
		{name: "a new server into a folder of the group", sources: []state.Source{folder("Work", nil, "W"), group("G", state.NodeLink{Type: "folder", FolderID: "F-Work"})},
			method: "POST", path: "/state/servers", body: `{"input":"socks5://9.9.9.9:1080#New","folder":"Work","detour":{"tag":"G"}}`,
			want: `"New" goes through "G", and "G" already goes through "New": `},
		{name: "the last server through the main Direction in two steps", sources: []state.Source{socks("B", root("proxy-out")), socks("A", nil)},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B"),
			want: `This would leave proxy-out without servers: `},
		{name: "the last server through a Direction that offers the main one", sources: []state.Source{socks("A", nil)},
			directions: []configtypes.Direction{main, {Tag: "vpn ①", Ref: configtypes.RefTemplate}},
			method:     "PATCH", path: "/state/servers?tag=A", body: detour("vpn ①"),
			want: `This would leave proxy-out without servers: `},
		{name: "server on", sources: []state.Source{off(socks("A", root("B"))), socks("B", root("A"))},
			method: "PATCH", path: "/state/servers/enabled?tag=A", body: on,
			want: `"A" goes through "B", and "B" already goes through "A": `},
		{name: "server on, dry run", sources: []state.Source{off(socks("A", root("B"))), socks("B", root("A"))},
			method: "PATCH", path: "/state/servers/enabled?tag=A&dry_run=1", body: on,
			want: `"A" goes through "B", and "B" already goes through "A": `},
		{name: "folder on", sources: []state.Source{socks("A", &state.NodeLink{FolderID: "F-Work", Tag: "W"}), off(folder("Work", root("A"), "W"))},
			method: "PATCH", path: "/state/folders/enabled?folder=Work", body: on,
			want: `"A" goes through "W", and "W" already goes through "A": `},
		{name: "group on", sources: []state.Source{socks("A", root("G")), off(group("G", state.NodeLink{Type: "node", Tag: "A"}))},
			method: "PATCH", path: "/state/groups/enabled?tag=G", body: on,
			want: `"A" goes through "G", and "G" already goes through "A": `},
		{name: "chain on, a group leads back", sources: []state.Source{socks("A", nil), group("G", state.NodeLink{Type: "node", Tag: "C"}, state.NodeLink{Type: "node", Tag: "A"}),
			off(state.NewChainSource("C", []state.NodeLink{{Tag: "G"}, {Tag: "A"}}))},
			method: "PATCH", path: "/state/chains/enabled?tag=C", body: on,
			want: `"G" goes through "C", and "C" already goes through "G": `},
		{name: "chain on, itself", sources: []state.Source{socks("A", nil), off(state.NewChainSource("C", []state.NodeLink{{Tag: "C"}, {Tag: "A"}}))},
			method: "PATCH", path: "/state/chains/enabled?tag=C", body: on,
			want: `"C" goes through itself: `},
		{name: "chain on, a Direction leads back", sources: []state.Source{socks("A", nil), off(state.NewChainSource("C", []state.NodeLink{{Tag: "proxy-out"}, {Tag: "A"}}))},
			method: "PATCH", path: "/state/chains/enabled?tag=C", body: on,
			want: `"A" goes through "proxy-out" in chain "C", and "proxy-out" already goes through "A": `},
		{name: "Direction on", sources: []state.Source{socks("A", nil)},
			directions: []configtypes.Direction{main, mine("X", true, "Y"), mine("Y", false, "X", "direct-out")},
			method:     "PATCH", path: "/state/directions/enabled?tag=X", body: on,
			want: `"X" goes through "Y", and "Y" already goes through "X": `},
		{name: "folder on, through a Direction with nobody else and Direct", sources: []state.Source{socks("A", nil), off(folder("Work", root("X"), "W"))},
			directions: []configtypes.Direction{main, only("X", "W", "direct-out")},
			method:     "PATCH", path: "/state/folders/enabled?folder=Work", body: on,
			want: `"Work" cannot go through "X": apart from it, "X" has no servers, so its servers would connect directly`},
		{name: "folder on, through a Direction with nobody else", sources: []state.Source{socks("A", nil), off(folder("Work", root("X"), "W"))},
			directions: []configtypes.Direction{main, only("X", "W")},
			method:     "PATCH", path: "/state/folders/enabled?folder=Work", body: on,
			want: `"Work" cannot go through "X": apart from it, "X" has no servers, so its servers would not connect`},

		{name: "a folder through a Direction with another server", sources: []state.Source{socks("A", nil), off(folder("Work", root("X"), "W"))},
			directions: []configtypes.Direction{main, only("X", "A|W", "direct-out")},
			method:     "PATCH", path: "/state/folders/enabled?folder=Work", body: on},
		{name: "a server beside the old folder through an empty Direction", sources: []state.Source{socks("A", nil), socks("B", nil), folder("Work", root("X"), "W")},
			directions: []configtypes.Direction{main, only("X", "W", "direct-out")},
			method:     "PATCH", path: "/state/servers?tag=A", body: detour("B")},
		{name: "an ordinary detour", sources: []state.Source{socks("A", nil), socks("B", nil)},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B")},
		{name: "through the main Direction", sources: []state.Source{socks("A", nil), socks("B", nil)},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("proxy-out")},
		{name: "one of two through the main Direction", sources: []state.Source{socks("A", root("proxy-out")), socks("B", nil), socks("D", nil)},
			method: "PATCH", path: "/state/servers?tag=B", body: detour("proxy-out")},
		{name: "another server beside an old detour to a chain", sources: []state.Source{socks("A", root("C")), socks("B", nil), socks("D", nil), socks("E", nil),
			state.NewChainSource("C", []state.NodeLink{{Tag: "D"}, {Tag: "B"}})},
			method: "PATCH", path: "/state/servers?tag=E", body: detour("D")},
		{name: "server on with an old detour to a chain", sources: []state.Source{off(socks("A", root("C"))), socks("B", nil), socks("D", nil),
			state.NewChainSource("C", []state.NodeLink{{Tag: "D"}, {Tag: "B"}})},
			method: "PATCH", path: "/state/servers/enabled?tag=A", body: on},
		{name: "a server beside the old empty main Direction", sources: []state.Source{socks("A", root("proxy-out")), off(socks("B", root("A")))},
			method: "PATCH", path: "/state/servers?tag=B", body: `{"detour":null}`},
		{name: "a server beside two old chains in one place", sources: []state.Source{socks("A", nil), socks("B", nil), socks("D", nil), socks("E", nil),
			state.NewChainSource("C1", []state.NodeLink{{Tag: "A"}, {Tag: "B"}}), state.NewChainSource("C2", []state.NodeLink{{Tag: "D"}, {Tag: "B"}})},
			method: "PATCH", path: "/state/servers?tag=E", body: detour("D")},
		{name: "through the main Direction in two steps", sources: []state.Source{socks("B", root("proxy-out")), socks("A", nil), socks("D", nil)},
			method: "PATCH", path: "/state/servers?tag=A", body: detour("B")},
		{name: "the second server through a Direction that offers the main one", sources: []state.Source{socks("A", root("vpn ①")), socks("B", nil), socks("D", nil)},
			directions: []configtypes.Direction{main, {Tag: "vpn ①", Ref: configtypes.RefTemplate}},
			method:     "PATCH", path: "/state/servers?tag=B", body: detour("vpn ①")},
		{name: "clearing breaks the old circle", sources: []state.Source{socks("A", root("B")), socks("B", root("A"))},
			method: "PATCH", path: "/state/servers?tag=A", body: `{"detour":null}`},
		{name: "another server beside the old circle", sources: []state.Source{socks("A", root("B")), socks("B", root("A")), socks("D", nil), socks("E", nil)},
			method: "PATCH", path: "/state/servers?tag=D", body: detour("E")},
		{name: "switching off beside the old circle", sources: []state.Source{socks("A", root("B")), socks("B", root("A")), socks("D", nil)},
			method: "PATCH", path: "/state/servers/enabled?tag=D", body: `{"enabled":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ff := &fileFacade{path: filepath.Join(t.TempDir(), "state.json")}
			ff.templateValue = td
			srv, err := NewServer(ff)
			if err != nil {
				t.Fatal(err)
			}
			if err := state.UpdateOrCreate(ff.path, func(st *state.State) error {
				st.Sources, st.Directions = tc.sources, tc.directions
				if st.Directions == nil {
					st.Directions = []configtypes.Direction{main}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(ff.path)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
			var out struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			after, err := os.ReadFile(ff.path)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if rec.Code != http.StatusOK || string(after) == string(before) {
					t.Errorf("%d %s, want the edit saved", rec.Code, rec.Body)
				}
				return
			}
			if rec.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(out.Error, tc.want) {
				t.Errorf("%d %q, want 422 %q", rec.Code, out.Error, tc.want)
			}
			if string(after) != string(before) {
				t.Error("state.json changed by a refused edit")
			}
		})
	}
}

package core_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/configurator/business"
)

// TestNodeMoveKeepsThePath — сервер, на который ссылаются правило, DNS-сервер,
// группа, цепочка и detour, переименовывают и переносят через API: каждый раз
// собранный конфиг ведёт тем же путём. Отказ ничего не пишет; тот же вызов — у
// профиля машины.
func TestNodeMoveKeepsThePath(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir(".."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}

	f := &buildFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableStateCopies(func() debugapi.StateCopies {
		return debugapi.StateCopies{
			Server: business.DuplicateNodeInState, Folder: business.DuplicateFolderInState,
			ServerTo: business.CopyNodeInState, Rename: business.RenameNodeInState, Move: business.MoveNodeInState,
			Extract: business.ExtractFolderInState, Fill: business.FillFolderInState,
		}
	})
	machineDir := paths.DataDir(t.TempDir())
	if err := os.MkdirAll(machineDir.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(machineDir.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"m1","addr":"127.0.0.1:1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry := services.NewRemoteRegistry(machineDir)
	srv.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: machineDir})
	api := srv.Handler()

	const subURL = "https://sub.example/abc"
	body := func(host string) json.RawMessage {
		return json.RawMessage(`{"type":"vless","server":"` + host + `","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)
	}
	node := func(tag, host string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: body(host)}
	}
	seed := func(st *state.State) error {
		work, home, loop := state.NewFolderSource("Work"), state.NewFolderSource("Home"), state.NewFolderSource("Loop")
		work.ID, home.ID, loop.ID = "WORK", "HOME", "LOOP"
		work.TagPolicy = &state.TagPolicy{Prefix: "W-"}
		work.Nodes = []state.Node{node("w1", "w1.example.com")}
		loop.Detour = &state.NodeLink{Tag: "Through"}
		through := state.NewServerSource("Through", body("t.example.com"))
		through.Detour = &state.NodeLink{Tag: "Alpha"}
		sub, empty := state.NewSubscriptionSource("Provider", subURL), state.NewSubscriptionSource("Empty", "https://sub.example/none")
		for _, tag := range []string{"s1", "s2"} {
			n := node(tag, tag+".example.com")
			n.Origin = &state.Origin{Kind: state.OriginKindURI, Raw: "vless://" + tag, SubURL: subURL}
			sub.Nodes = append(sub.Nodes, n)
		}
		st.Sources = []state.Source{
			state.NewServerSource("Alpha", body("a.example.com")), state.NewServerSource("Bravo", body("b.example.com")), through,
			{ID: "GRP", Node: state.Node{Kind: state.SourceKindAuto, Tag: "Group", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest",
				Members: []state.NodeLink{{Type: configtypes.LinkTypeNode, Tag: "Alpha"}, {Type: configtypes.LinkTypeNode, Tag: "Bravo"}}}}},
			state.NewChainSource("Chain", []state.NodeLink{{Tag: "Alpha"}, {Tag: "Bravo"}}),
			work, home, loop, sub, empty,
		}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
		num := 1000
		st.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets)), state.Rule{Kind: state.RuleKindInline, Name: "to it", Enabled: true, Num: &num,
			Body: json.RawMessage(`{"domain_suffix":["moved.example"],"outbound":"Alpha"}`)})
		st.DNS.Servers = append(st.DNS.Servers, state.DNSServer{Kind: state.DNSServerKindUser, Tag: "mydns", Enabled: true,
			Body: map[string]interface{}{"type": "udp", "server": "1.1.1.1", "detour": "Alpha"}})
		return nil
	}
	if err := state.UpdateOrCreate(f.path, seed); err != nil {
		t.Fatal(err)
	}

	call := func(want int, method, path, body string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
			t.Fatalf("%s %s %s: %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
		}
		return out
	}
	load := func(path string) *state.State {
		t.Helper()
		st, err := state.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	target := func(st *state.State) string {
		t.Helper()
		for i := range st.Rules {
			if st.Rules[i].Name == "to it" {
				b, err := st.Rules[i].BodyMap()
				if err != nil {
					t.Fatal(err)
				}
				out, _ := b["outbound"].(string)
				return out
			}
		}
		t.Fatal("the rule is gone")
		return ""
	}
	type entry = map[string]any
	type built struct {
		Outbounds []entry `json:"outbounds"`
		DNS       struct {
			Servers []entry `json:"servers"`
		} `json:"dns"`
		Route struct {
			Rules []entry `json:"rules"`
		} `json:"route"`
	}
	buildNow := func() built {
		t.Helper()
		var cfg built
		if err := json.Unmarshal(core.BuildSavedState(t, f.path, td), &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	// path — всё, что ведёт через сервер a.example.com, с его именем, заменённым на
	// постоянное.
	path := func() string {
		t.Helper()
		cfg := buildNow()
		tag := ""
		for _, o := range cfg.Outbounds {
			// У цепочки свои копии хопов: сам сервер носит самое короткое имя.
			if name, _ := o["tag"].(string); o["server"] == "a.example.com" && (tag == "" || len(name) < len(tag)) {
				tag = name
			}
		}
		if tag == "" {
			t.Fatal("the server is not in the config")
		}
		var found []entry
		for _, r := range cfg.Route.Rules {
			if raw, _ := json.Marshal(r["domain_suffix"]); strings.Contains(string(raw), "moved.example") {
				found = append(found, r)
			}
		}
		for _, s := range cfg.DNS.Servers {
			if s["tag"] == "mydns" {
				found = append(found, s)
			}
		}
		for _, o := range cfg.Outbounds {
			if name := o["tag"]; name == "Group" || name == "Chain" || name == "Through" {
				found = append(found, o)
			}
		}
		if len(found) != 5 {
			t.Fatalf("%d places lead to the server, want 5: %v", len(found), found)
		}
		for _, e := range found {
			if raw, _ := json.Marshal(e); !strings.Contains(string(raw), tag) {
				t.Errorf("does not lead to %q: %s", tag, raw)
			}
		}
		raw, _ := json.Marshal(found)
		return strings.ReplaceAll(string(raw), tag, "<it>")
	}

	want := path()
	t.Log(want)
	step := func(what, ruleTarget string) {
		t.Helper()
		if got := target(load(f.path)); got != ruleTarget {
			t.Errorf("%s: the rule leads to %q, want %q", what, got, ruleTarget)
		}
		if got := path(); got != want {
			t.Errorf("%s: the path changed:\n%s\nwas\n%s", what, got, want)
		}
	}

	// Отказы — до первого переноса, пока места известны.
	before, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status             int
		method, path, body string
		field, want        string
	}{
		{422, "PATCH", "/state/servers?tag=Alpha", `{"tag":"Bravo"}`, "tag", `tag "Bravo" is already taken by another server: choose another one, "Bravo #2" is free`},
		{422, "PATCH", "/state/servers?tag=Alpha", `{"tag":"W-w1"}`, "tag", `tag "W-w1" is already taken by a node of folder "Work"`},
		{422, "PATCH", "/state/servers?tag=Alpha", `{"tag":"proxy-out"}`, "tag", `tag "proxy-out" is already taken by`},
		{422, "PATCH", "/state/servers?tag=Alpha", `{"tag":" "}`, "tag", "tag must be a non-empty string"},
		{400, "PATCH", "/state/servers?tag=Alpha", `{"tag":"X","detour":null}`, "", "tag is sent alone"},
		{422, "PATCH", "/state/servers?tag=s1&folder=Provider", `{"tag":"X"}`, "folder", `"Provider" is a subscription`},
		{404, "PATCH", "/state/servers?tag=nope", `{"tag":"X"}`, "", `server "nope" in root: not found`},
		{422, "POST", "/state/servers/move?tag=Alpha", `{"to":"nowhere"}`, "to", `there is no folder "nowhere"`},
		{422, "POST", "/state/servers/move?tag=Alpha", `{"to":"Provider"}`, "to", `"Provider" is a subscription`},
		{422, "POST", "/state/servers/move?tag=Alpha", `{"to":"Loop"}`, "to", `"Alpha" goes through "Through", and "Through" already goes through "Alpha": this is a circle`},
		{422, "POST", "/state/servers/move?tag=s1&folder=Provider", `{"to":"Work"}`, "folder", `"Provider" is a subscription`},
		{400, "POST", "/state/servers/move?tag=Alpha", `{}`, "", "invalid body: to is required"},
		{400, "POST", "/state/servers/move?tag=Alpha", `{"to":"Work","name":"x"}`, "", `invalid body: json: unknown field "name"`},
		{409, "POST", "/state/servers/copy?tag=s1&folder=Provider", `{"to":"Home","name":"Bravo"}`, "", `name "Bravo" is taken`},
		{422, "POST", "/state/folders/fill?folder=Home", `{"subscription":"nope"}`, "subscription", `there is no subscription "nope"`},
		{422, "POST", "/state/folders/fill?folder=Home", `{"subscription":"Empty"}`, "subscription", `subscription "Empty" has no nodes yet`},
		{422, "DELETE", "/state/folders?folder=Work", ``, "with_nodes", `folder "Work" holds 1 node(s)`},
		{400, "DELETE", "/state/folders?folder=Work&with_nodes=1&keep_servers=1", ``, "", "send one of with_nodes and keep_servers"},
	} {
		out := call(tc.status, tc.method, tc.path, tc.body)
		field, _ := out["field"].(string)
		if msg, _ := out["error"].(string); !strings.HasPrefix(msg, tc.want) || field != tc.field {
			t.Errorf("%s %s %s: field %q, %q; want %q, %q", tc.method, tc.path, tc.body, field, msg, tc.field, tc.want)
		}
	}
	if after, err := os.ReadFile(f.path); err != nil || string(after) != string(before) {
		t.Errorf("state.json changed by a refused edit (%v)", err)
	}

	// Имя и место: корень → папка с префиксом → другая папка → корень.
	out := call(200, "PATCH", "/state/servers?tag=Alpha", `{"tag":"Renamed"}`)
	if out["previous"] != "Alpha" || len(out["affected"].([]any)) == 0 || len(out["dangling"].([]any)) != 0 {
		t.Errorf("rename: %v", out)
	}
	step("rename in the root", "Renamed")
	out = call(200, "POST", "/state/servers/move?tag=Renamed", `{"to":"Work"}`)
	if out["tag"] != "Renamed" || out["folder"] != "WORK" || len(out["dangling"].([]any)) != 0 || out["changed"] != true {
		t.Errorf("move to a folder: %v", out)
	}
	step("move to a folder", "W-Renamed")
	call(200, "PATCH", "/state/servers?tag=Renamed&folder=Work", `{"tag":"Inside"}`)
	step("rename in a folder", "W-Inside")
	call(200, "POST", "/state/servers/move?tag=Inside&folder=Work", `{"to":"HOME"}`)
	step("move between folders", "Inside")
	call(200, "POST", "/state/servers/move?tag=Inside&folder=Home", `{"to":null}`)
	step("move out of folders", "Inside")
	if out = call(200, "POST", "/state/servers/move?tag=Inside", `{"to":null}`); out["changed"] != false {
		t.Errorf("a server that is there already: %v", out)
	}

	// Папку удаляют, серверы остаются.
	call(200, "POST", "/state/servers/move?tag=Inside", `{"to":"Work"}`)
	out = call(200, "DELETE", "/state/folders?folder=Work&keep_servers=1", "")
	if moved, _ := json.Marshal(out["moved"]); string(moved) != `[{"from":"w1","tag":"w1"},{"from":"Inside","tag":"Inside"}]` {
		t.Errorf("moved = %s", moved)
	}
	step("the folder is deleted", "Inside")
	left := map[string]bool{}
	for _, s := range load(f.path).Sources {
		if s.ID == "WORK" {
			t.Error("the folder is still there")
		}
		left[s.Tag] = true
	}
	if !left["w1"] || !left["Inside"] {
		t.Errorf("servers of the folder: %v", left)
	}

	// Заливка подписки и копия её узла; без самой подписки в конфиге — они.
	if out = call(200, "POST", "/state/folders/fill?folder=Home", `{"subscription":"Provider"}`); out["added"] != float64(2) {
		t.Errorf("fill: %v", out)
	}
	if out = call(200, "POST", "/state/folders/fill?folder=Home", `{"subscription":"Provider"}`); out["changed"] != false {
		t.Errorf("the second fill changed the folder: %v", out)
	}
	out = call(201, "POST", "/state/servers/copy?tag=s2&folder=Provider", `{"to":null,"name":"mine"}`)
	if out["tag"] != "mine" || out["enabled"] != true {
		t.Errorf("copy to the root: %v", out)
	}
	call(200, "PATCH", "/state/subscriptions/enabled?subscription=Provider", `{"enabled":false}`)
	tags := map[string]bool{}
	for _, o := range buildNow().Outbounds {
		if name, _ := o["tag"].(string); name == "s1" || name == "s2" || name == "mine" {
			tags[name] = true
		}
	}
	if !reflect.DeepEqual(tags, map[string]bool{"s1": true, "s2": true, "mine": true}) {
		t.Errorf("in the config: %v", tags)
	}

	// Общий detour — свойство папки: сервер вне неё его не несёт, а личный остаётся
	// (решение владельца 26.12.2026). Так при переносе, копии и удалении папки.
	if err := state.Update(f.path, func(st *state.State) error {
		shared := state.NewFolderSource("Shared")
		shared.Detour = &state.NodeLink{Tag: "Exit"}
		for _, tag := range []string{"p1", "p2", "p3", "p4"} {
			shared.Nodes = append(shared.Nodes, node(tag, tag+".example.com"))
		}
		shared.Nodes[1].Detour, shared.Nodes[3].Detour = &state.NodeLink{Tag: "Own"}, &state.NodeLink{Tag: "Own"}
		st.Sources = append(st.Sources, state.NewServerSource("Exit", body("e.example.com")), state.NewServerSource("Own", body("o.example.com")), shared)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	detours := func(want map[string]any) {
		t.Helper()
		got := map[string]any{}
		for _, o := range buildNow().Outbounds {
			if name, _ := o["tag"].(string); want[name] != nil {
				if got[name] = o["detour"]; got[name] == nil {
					got[name] = "none"
				}
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("detours in the config: %v, want %v", got, want)
		}
	}
	detours(map[string]any{"p1": "Exit", "p2": "Own", "p3": "Exit", "p4": "Own"})
	for _, tc := range []struct {
		status             int
		method, path, body string
	}{
		{200, "POST", "/state/servers/move?tag=p1&folder=Shared", `{"to":null}`},
		{200, "POST", "/state/servers/move?tag=p2&folder=Shared", `{"to":null}`},
		{201, "POST", "/state/servers/copy?tag=p3&folder=Shared", `{"to":null,"name":"c3"}`},
		{201, "POST", "/state/servers/copy?tag=p4&folder=Shared", `{"to":null,"name":"c4"}`},
		{200, "DELETE", "/state/folders?folder=Shared&keep_servers=1", ``},
	} {
		if out := call(tc.status, tc.method, tc.path, tc.body); out["warnings"] != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, out["warnings"])
		}
	}
	saved := map[string]string{}
	for _, s := range load(f.path).Sources {
		if s.Kind == state.SourceKindServer {
			saved[s.Tag] = "none"
			if s.Detour != nil {
				saved[s.Tag] = s.Detour.Tag
			}
		}
	}
	for tag, want := range map[string]string{"p1": "none", "p2": "Own", "c3": "none", "c4": "Own", "p3": "none", "p4": "Own"} {
		if saved[tag] != want {
			t.Errorf("saved detour of %s: %q, want %q", tag, saved[tag], want)
		}
	}
	detours(map[string]any{"p1": "none", "p2": "Own", "c3": "none", "c4": "Own", "p3": "none", "p4": "Own"})

	// Машина: маршрут по умолчанию сервер папки назвать не может, а каталог
	// Tailscale остался прежним.
	machinePath := platform.GetWizardStatePathFor(machineDir, constants.ConfigTargetRemote, "m1")
	if err := os.MkdirAll(filepath.Dir(machinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.UpdateOrCreate(machinePath, func(st *state.State) error {
		if err := seed(st); err != nil {
			return err
		}
		st.Sources = append(st.Sources, state.NewServerSource("Exit", body("e.example.com")))
		st.Vars = append(st.Vars, state.SettingVar{Name: "route_final", Value: "Alpha"})
		for i := range st.Sources {
			if st.Sources[i].ID == "WORK" {
				st.Sources[i].Detour = &state.NodeLink{Tag: "Exit"}
				st.Sources[i].Nodes = append(st.Sources[i].Nodes, state.Node{Kind: state.SourceKindServer, Tag: "ts", Enabled: true, Body: json.RawMessage(`{"type":"tailscale"}`)})
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	out = call(200, "POST", "/remote/machines/m1/state/servers/move?tag=Alpha", `{"to":"Work"}`)
	if !reflect.DeepEqual(out["dangling"], []any{"vars.route_final"}) || out["warnings"] != nil || out["config_rebuilt"] != false {
		t.Errorf("machine: %v", out)
	}
	call(200, "POST", "/remote/machines/m1/state/servers/move?tag=ts&folder=Work", `{"to":null}`)
	st := load(machinePath)
	if got := target(st); got != "W-Alpha" {
		t.Errorf("machine: the rule leads to %q", got)
	}
	for _, s := range st.Sources {
		if s.Tag == "ts" && s.StateDirID != config.TailscaleStateDirName("W-ts") {
			t.Errorf("machine: state_dir_id = %q, want %q", s.StateDirID, config.TailscaleStateDirName("W-ts"))
		}
	}
}

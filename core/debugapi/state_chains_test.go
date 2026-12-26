package debugapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestStateChainsCreateAndChange — цепочка через API живёт как в окне: создаётся,
// меняет позиции, их порядок и настройки, при переименовании ссылки идут за ней;
// цепочка, с которой ядро не стартует, не записывается; тот же путь у машины.
func TestStateChainsCreateAndChange(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	ff := &fileFacade{path: filepath.Join(t.TempDir(), "state.json")}
	ff.templateValue = td
	srv, err := NewServer(ff)
	if err != nil {
		t.Fatal(err)
	}
	machineDir := t.TempDir()
	seedMachine(t, machineDir, "m1", "127.0.0.1:1")
	registry := services.NewRemoteRegistry(paths.DataDir(machineDir))
	srv.EnableRemote(&RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: paths.DataDir(machineDir)})
	api := srv.Handler()

	socks := json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)
	node := func(tag string, on bool) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: on, Body: socks}
	}
	root := func(tag string) state.NodeLink { return state.NodeLink{Tag: tag} }
	member := func(tag string) state.NodeLink { return state.NodeLink{Type: "node", Tag: tag} }
	group := func(tag string, members ...state.NodeLink) state.Source {
		return state.Source{ID: "ID-" + tag, Node: state.Node{Kind: state.SourceKindAuto, Tag: tag, Enabled: true, Group: &state.AutoGroup{GroupType: "urltest", Members: members}}}
	}
	n1000 := 1000
	seed := func(st *state.State) error {
		work := state.NewFolderSource("Work")
		work.ID, work.TagPolicy = "WORK", &state.TagPolicy{Prefix: "[W] "}
		work.Nodes = []state.Node{node("w1", true), node("w2", true), node("w off", false),
			{Kind: state.SourceKindChain, Tag: "fc", Enabled: true, Hops: []state.NodeLink{root("D"), {FolderID: "WORK", Tag: "w2"}}}}
		off := state.NewServerSource("Off", socks)
		off.Enabled = false
		through := state.NewServerSource("Through", socks)
		through.Detour = &state.NodeLink{Tag: "G2"}
		st.Sources = []state.Source{
			state.NewServerSource("A", socks), state.NewServerSource("B", socks), state.NewServerSource("D", socks), state.NewServerSource("E", socks),
			state.NewServerSource("G2", socks), state.NewServerSource("G3", socks), off, through, work,
			state.NewChainSource("ch", []state.NodeLink{root("D"), root("E")}),
			group("grp", member("A")), group("holds", member("ch"), state.NodeLink{Type: "node", FolderID: "WORK", Tag: "fc"}),
		}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
		st.Rules = []state.Rule{{Kind: state.RuleKindInline, Name: "to C", Enabled: true, Num: &n1000, Body: json.RawMessage(`{"domain_suffix":["a.example"],"outbound":"C"}`)}}
		return nil
	}
	if err := state.UpdateOrCreate(ff.path, seed); err != nil {
		t.Fatal(err)
	}
	machinePath := srv.machineStatePath("m1")
	if err := os.MkdirAll(filepath.Dir(machinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.UpdateOrCreate(machinePath, seed); err != nil {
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
	same := func(what string, got any, want string) {
		t.Helper()
		var w any
		if err := json.Unmarshal([]byte(want), &w); err != nil {
			t.Fatal(err)
		}
		g, _ := json.Marshal(got)
		var plain any
		if err := json.Unmarshal(g, &plain); err != nil {
			t.Fatal(err)
		}
		g, _ = json.Marshal(plain) // ключи по алфавиту, как у want
		if exp, _ := json.Marshal(w); string(g) != string(exp) {
			t.Errorf("%s = %s, want %s", what, g, exp)
		}
	}
	saved := func(path, tag string) state.Node {
		t.Helper()
		st, err := state.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		for i := range st.Sources {
			if st.Sources[i].Kind == state.SourceKindChain && st.Sources[i].Tag == tag {
				return st.Sources[i].Node
			}
		}
		t.Fatalf("no chain %q in %s", tag, path)
		return state.Node{}
	}
	chain := func(out map[string]any) map[string]any { return out["chain"].(map[string]any) }
	warned := func(out map[string]any, want string) {
		t.Helper()
		list, _ := chain(out)["warnings"].([]any)
		if len(list) != 1 || !strings.HasPrefix(list[0].(string), want) {
			t.Errorf("warnings %q, want one %q", list, want)
		}
	}

	for prefix, path := range map[string]string{"": ff.path, "/remote/machines/m1": machinePath} {
		const hops = `[{"tag":"A"},{"folder_id":"WORK","tag":"w1"},{"tag":"B"}]`
		out := call(200, "POST", prefix+"/state/chains", `{"tag":"C","hops":`+hops+`}`)
		if out["changed"] != true || out["config_rebuilt"] != (prefix == "") || len(out["diff_summary"].([]any)) != 1 {
			t.Errorf("%s: answer %v", prefix, out)
		}
		c := chain(call(200, "GET", prefix+"/state/chains?tag=C", ""))
		same("hops", c["hops"], hops)
		if c["enabled"] != true || c["interrupt_exist_connections"] != false || c["rewrite"] != nil || c["warnings"] != nil {
			t.Errorf("new chain: %v", c)
		}
		echo, _ := json.Marshal(map[string]any{"tag": "C", "enabled": true, "hops": c["hops"], "interrupt_exist_connections": false})
		if out := call(200, "PATCH", prefix+"/state/chains?tag=C", string(echo)); out["changed"] != false {
			t.Errorf("%s: the same values changed the chain: %v", prefix, out)
		}

		// Порядок, состав и настройки; остальное остаётся.
		call(200, "PATCH", prefix+"/state/chains?tag=C", `{"interrupt_exist_connections":true,"rewrite":{"vless":{"packet_encoding":null,"mtu":1280}}}`)
		c = chain(call(200, "PATCH", prefix+"/state/chains?tag=C", `{"hops":[{"tag":"B"},{"tag":"A"}]}`))
		same("rewrite", c["rewrite"], `{"vless":{"packet_encoding":null,"mtu":1280}}`)
		n := saved(path, "C")
		same("saved hops", n.Hops, `[{"tag":"B"},{"tag":"A"}]`)
		same("saved body", n.Body, `{"type":"chain","interrupt_exist_connections":true,"rewrite":{"vless":{"packet_encoding":null,"mtu":1280}}}`)
		call(200, "PATCH", prefix+"/state/chains?tag=C", `{"interrupt_exist_connections":null,"rewrite":null}`)
		same("cleared body", saved(path, "C").Body, `{"type":"chain"}`)
	}

	// Переименование: за цепочкой идут и правила, и другие цепочки, и группы.
	call(200, "POST", "/state/chains", `{"tag":"outer","enabled":false,"hops":[{"tag":"C"},{"tag":"G2"}]}`)
	call(200, "PATCH", "/state/chains?tag=C", `{"tag":"Route"}`)
	call(404, "GET", "/state/chains?tag=C", "")
	same("hops of the outer chain", saved(ff.path, "outer").Hops, `[{"tag":"Route"},{"tag":"G2"}]`)
	st, err := state.Load(ff.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(st.Rules[0].Body), `"Route"`) {
		t.Errorf("rule after the rename: %s", st.Rules[0].Body)
	}
	same("a chain of a folder", chain(call(200, "PATCH", "/state/chains?tag=fc&folder=Work", `{"tag":"fc2"}`))["hops"], `[{"tag":"D"},{"folder_id":"WORK","tag":"w2"}]`)
	members := call(200, "GET", "/state/groups?tag=holds", "")["group"].(map[string]any)["members"]
	same("members of the group", members, `[{"type":"node","tag":"ch"},{"type":"node","folder_id":"WORK","tag":"fc2"}]`)

	before, err := os.ReadFile(ff.path)
	if err != nil {
		t.Fatal(err)
	}
	const url = "/state/chains?tag=Route"
	two := func(first, second string) string { return `{"hops":[` + first + `,` + second + `]}` }
	const a, b = `{"tag":"A"}`, `{"tag":"B"}`
	for _, tc := range []struct {
		status             int
		method, path, body string
		field, want        string
	}{
		{422, "PATCH", url, `{"hops":[]}`, "hops", "hops: chain is empty: no positions set. Nothing was changed"},
		{422, "PATCH", url, `{"hops":[` + a + `]}`, "hops", "hops: chain has a single position: the core needs at least two. Nothing was changed"},
		{422, "PATCH", url, two(a, a), "hops", `hops: position 2 repeats "A". Nothing was changed`},
		{422, "PATCH", url, two(`{"tag":"Route"}`, a), "hops", "hops: position 1 references the chain itself"},
		{422, "POST", "/state/chains", `{"tag":"X","hops":[{"tag":"X"},{"tag":"A"}]}`, "hops", "hops: position 1 references the chain itself"},
		{422, "PATCH", url, two(`{"tag":"grp"}`, a), "hops", `"A" goes through "grp" in chain "Route", and "grp" already goes through "A": this is a circle`},
		{422, "PATCH", "/state/chains?tag=ch", two(`{"tag":"holds"}`, `{"tag":"G3"}`), "hops", `"ch" goes through "holds", and "holds" already goes through "ch": this is a circle`},
		{422, "PATCH", url, two(`{"tag":"proxy-out"}`, a), "hops", `"A" goes through "proxy-out" in chain "Route", and "proxy-out" already goes through "A": this is a circle`},
		{422, "PATCH", url, two(a, `{"tag":"ch"}`), "hops[1]", `hops[1]: "ch" is a chain, and a chain can only be the first hop`},
		{422, "PATCH", url, two(a, `{"tag":"Off"}`), "hops[1]", `hops[1]: "Off" is switched off`},
		{422, "PATCH", url, two(a, `{"folder_id":"WORK","tag":"w off"}`), "hops[1]", `hops[1]: "w off" is switched off`},
		{422, "PATCH", url, two(`{"folder_id":"WORK","tag":"gone"}`, a), "hops[0]", `hops[0]: there is no server "gone" in folder "Work"`},
		{422, "PATCH", url, two(a, `{"tag":"w1"}`), "hops[1]", `hops[1]: there is no separate server, chain or group "w1"`},
		{422, "PATCH", url, two(`{"folder_id":"WORK","tag":"fc2"}`, a), "hops[0]", `hops[0]: "fc2" is a chain inside a folder`},
		{422, "PATCH", url, two(a, `{"tag":"E"}`), "hops", `Chain "Route" would not get into the config. `},
		{422, "PATCH", url, `{"enabled":false,"hops":[` + a + `,{"tag":"E"}]}`, "hops", `Chain "Route" would not get into the config. `},
		{422, "PATCH", url, `{"rewrite":{"vless":{"detour":"B"}}}`, "rewrite", `Chain "Route" would not get into the config. rewrite[vless] cannot change detour`},
		{422, "PATCH", url, `{"rewrite":{"vless":"safari"}}`, "rewrite.vless", "rewrite.vless must be an object"},
		{422, "PATCH", url, `{"tag":"A"}`, "tag", `tag "A" is already taken`},
		{422, "PATCH", url, `{"tag":" "}`, "tag", "the chain needs a name"},
		{422, "PATCH", "/state/chains?tag=fc2&folder=Work", `{"tag":"w1"}`, "tag", `tag "w1" is already taken in folder "Work"`},
		{422, "POST", "/state/chains", `{"tag":"X"}`, "hops", "hops is required"},
		{422, "POST", "/state/chains", `{"hops":[]}`, "tag", "tag is required"},
		{400, "PATCH", url, `{"idle_timeout":"5m"}`, "", `invalid body: json: unknown field "idle_timeout"`},
		{400, "PATCH", url, `{"hops":[{"type":"node","tag":"A"}]}`, "", `invalid body: hops: json: unknown field "type"`},
		{400, "PATCH", url, `{"rewrite":[]}`, "", "invalid body: rewrite: "},
		{400, "PATCH", url, `{}`, "", "invalid body: send at least one of"},
		{404, "PATCH", "/state/chains?tag=nope", `{"enabled":false}`, "", `chain "nope" in root: not found`},
	} {
		out := call(tc.status, tc.method, tc.path, tc.body)
		field, _ := out["field"].(string)
		if msg, _ := out["error"].(string); !strings.HasPrefix(msg, tc.want) || field != tc.field {
			t.Errorf("%s %s %s: field %q, %q; want %q, %q", tc.method, tc.path, tc.body, field, msg, tc.field, tc.want)
		}
	}
	if after, err := os.ReadFile(ff.path); err != nil || string(after) != string(before) {
		t.Errorf("state.json changed by a refused edit (%v)", err)
	}
	call(422, "PATCH", "/remote/machines/m1/state/chains?tag=C", two(a, a))

	// О чём окно только предупреждает, то сохраняется с предупреждением.
	warned(call(200, "PATCH", url, two(`{"tag":"Through"}`, b)), "The first position (Through) dials through its own detour")
	call(200, "PATCH", url, two(a, b))
	call(200, "PATCH", "/state/servers/enabled?tag=B", `{"enabled":false}`)
	warned(call(200, "PATCH", url, two(b, a)), "These positions are no longer among the available targets: B.")
	call(200, "PATCH", "/state/servers/enabled?tag=B", `{"enabled":true}`)
	warned(call(200, "PATCH", "/state/chains?tag=ch", two(`{"tag":"Route"}`, `{"tag":"G3"}`)), "Chains Route are declared below this one")
}

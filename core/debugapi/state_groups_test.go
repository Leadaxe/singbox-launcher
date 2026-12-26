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
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestStateGroupsCreateAndChange — группа через API живёт как в окне: создаётся с
// его умолчаниями, меняется по полям, при переименовании ссылки идут за ней, отказ
// ничего не пишет; тот же путь у профиля машины.
func TestStateGroupsCreateAndChange(t *testing.T) {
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
	seed := func(st *state.State) error {
		sub := state.NewSubscriptionSource("Provider", "https://sub.example/abc")
		sub.ID, sub.Nodes = "SUB", []state.Node{node("s1", true)}
		work := state.NewFolderSource("Work")
		work.ID, work.Nodes = "WORK", []state.Node{node("w1", true), node("w off", false),
			{Kind: state.SourceKindAuto, Tag: "inner", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{{Type: "node", FolderID: "WORK", Tag: "w1"}}}}}
		ring := state.NewServerSource("R", socks)
		ring.Detour = &state.NodeLink{Tag: "grp"}
		st.Sources = []state.Source{state.NewServerSource("A", socks), state.NewServerSource("B", socks), sub, work,
			{ID: "GRP", Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{{Type: "node", Tag: "A"}}}}},
			{ID: "PICK", Node: state.Node{Kind: state.SourceKindAuto, Tag: "pick", Enabled: true, Group: &state.AutoGroup{GroupType: "selector", Default: &state.NodeLink{Tag: "A"}, Members: []state.NodeLink{{Type: "node", Tag: "A"}, {Type: "node", Tag: "B"}}}}},
			ring,
		}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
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
		if exp, _ := json.Marshal(w); string(g) != string(exp) {
			t.Errorf("%s = %s, want %s", what, g, exp)
		}
	}
	group := func(prefix, tag string) map[string]any {
		t.Helper()
		return call(200, "GET", prefix+"/state/groups?tag="+tag, "")["group"].(map[string]any)
	}

	for _, prefix := range []string{"", "/remote/machines/m1"} {
		// Создать: порядок членов и умолчания окна.
		members := `[{"type":"subscription","folder_id":"SUB","filter":"s","invert":true},{"type":"node","tag":"B"},{"type":"node","folder_id":"WORK","tag":"w1"},{"type":"direction","tag":"proxy-out-auto"},{"type":"node","tag":"direct-out"}]`
		out := call(200, "POST", prefix+"/state/groups", `{"tag":"G","members":`+members+`}`)
		if out["changed"] != true || out["config_rebuilt"] != (prefix == "") || len(out["diff_summary"].([]any)) != 1 {
			t.Errorf("%s: answer %v", prefix, out)
		}
		g := group(prefix, "G")
		same("members", g["members"], members)
		same("strategy", g["strategy"], `{"mode":"failover","url":"@urltest_url","interval":"@urltest_interval","tolerance":"@urltest_tolerance"}`)
		if g["broken_members"] != nil || g["enabled"] != true {
			t.Errorf("new group: %v", g)
		}

		// Прочитанное принимается обратно и ничего не меняет.
		echo, _ := json.Marshal(map[string]any{"members": g["members"], "strategy": g["strategy"]})
		if out := call(200, "PATCH", prefix+"/state/groups?tag=G", string(echo)); out["changed"] != false {
			t.Errorf("%s: the same values changed the group: %v", prefix, out)
		}

		// Режим и состав; остальное остаётся.
		call(200, "PATCH", prefix+"/state/groups?tag=G", `{"members":[{"type":"node","tag":"B"},{"type":"node","tag":"A"}],"strategy":{"mode":"balancer","interval":"5m"}}`)
		same("balancer", group(prefix, "G")["strategy"], `{"mode":"balancer","url":"@urltest_url","interval":"5m","tolerance":"@urltest_tolerance","pool":3,"sticky_hash":["process","base_domain|process|dest_ip"]}`)
		call(200, "PATCH", prefix+"/state/groups?tag=G", `{"strategy":{"mode":"fastest","interval":null}}`)
		g = group(prefix, "G")
		same("fastest", g["strategy"], `{"mode":"fastest","url":"@urltest_url","interval":"@urltest_interval","tolerance":"@urltest_tolerance"}`)
		same("members", g["members"], `[{"type":"node","tag":"B"},{"type":"node","tag":"A"}]`)
		call(200, "PATCH", prefix+"/state/groups?tag=pick", `{"members":[{"type":"node","tag":"B"}]}`)
		if rec := call(200, "GET", prefix+"/state/groups?tag=pick", "")["record"].(map[string]any)["group"].(map[string]any); rec["group_type"] != "selector" || rec["default"] != nil {
			t.Errorf("selector without its default member: %v", rec)
		}
	}
	var saved state.AutoGroup
	if st, err := state.Load(ff.path); err != nil {
		t.Fatal(err)
	} else {
		saved = *st.Sources[len(st.Sources)-1].Group
	}
	if saved.Strategy.Mode != "" {
		t.Errorf("fastest is saved as %q, want it left out", saved.Strategy.Mode)
	}

	// Переименование: за группой идёт всё, что её называло.
	n1000 := 1000
	if err := state.Update(ff.path, func(st *state.State) error {
		st.Rules = append(st.Rules, state.Rule{Kind: state.RuleKindInline, Name: "to G", Enabled: true, Num: &n1000, Body: json.RawMessage(`{"domain_suffix":["a.example"],"outbound":"G"}`)})
		through := state.NewServerSource("C", socks)
		through.Detour = &state.NodeLink{Tag: "G"}
		st.Sources = append(st.Sources, state.NewChainSource("ch", []state.NodeLink{{Tag: "G"}, {Tag: "R"}}), through)
		st.Directions = append(st.Directions, configtypes.Direction{Tag: "mine", Type: "selector", AddOutbounds: []string{"G", "direct-out"}, Options: map[string]interface{}{"default": "G"}})
		st.DNS.Servers = append(st.DNS.Servers, state.DNSServer{Kind: state.DNSServerKindUser, Tag: "d", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "1.1.1.1", "detour": "G"}})
		st.Vars = append(st.Vars, state.SettingVar{Name: "route_final", Value: "G"}, state.SettingVar{Name: state.VarSrsDownloadDetour, Value: "G"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	refs := func(name string) (n int) {
		t.Helper()
		st, err := state.Load(ff.path)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range state.RootNameRefs(st) {
			if r.Name == name {
				n++
			}
		}
		return n
	}
	had := refs("G")
	call(200, "PATCH", "/state/groups?tag=G", `{"tag":"Backup"}`)
	if left, now := refs("G"), refs("Backup"); had < 7 || left != 0 || now != had {
		t.Errorf("links after the rename: %d to the old name, %d to the new one, had %d", left, now, had)
	}
	call(404, "GET", "/state/groups?tag=G", "")

	// Член без цели виден и остаётся в составе, пока его не убрали.
	call(200, "PATCH", "/state/servers/enabled?tag=B", `{"enabled":false}`)
	if broken := group("", "Backup")["broken_members"].([]any); len(broken) != 1 || broken[0].(map[string]any)["tag"] != "B" {
		t.Errorf("broken_members = %v", broken)
	}
	call(200, "PATCH", "/state/groups?tag=Backup", `{"members":[{"type":"node","tag":"A"},{"type":"node","tag":"B"}]}`)

	before, err := os.ReadFile(ff.path)
	if err != nil {
		t.Fatal(err)
	}
	const url = "/state/groups?tag=Backup"
	one := func(member string) string { return `{"members":[` + member + `]}` }
	for _, tc := range []struct {
		status             int
		method, path, body string
		field, want        string
	}{
		{422, "PATCH", "/state/groups?tag=grp", one(`{"type":"node","tag":"R"}`), "members", `"grp" goes through "R", and "R" already goes through "grp": this is a circle`},
		{422, "PATCH", url, one(`{"type":"node","tag":"Backup"}`), "members", `"Backup" goes through itself: this is a circle`},
		{422, "PATCH", url, one(`{"type":"node","tag":"C"}`), "members", `"Backup" goes through "C", and "C" already goes through "Backup": this is a circle`},
		{422, "PATCH", url, one(``), "members", "a group needs at least one member"},
		{422, "PATCH", url, `{"tag":"A"}`, "tag", `tag "A" is already taken`},
		{422, "PATCH", url, `{"tag":" "}`, "tag", "the group needs a name"},
		{422, "POST", "/state/groups", `{"tag":"proxy-out","members":[{"type":"node","tag":"A"}]}`, "tag", `tag "proxy-out" is already taken`},
		{422, "POST", "/state/groups", `{"tag":"X"}`, "members", "members is required"},
		{422, "POST", "/state/groups", `{"members":[]}`, "tag", "tag is required"},
		{400, "POST", "/state/groups", `{"tag":"X","folder":"Work","members":[{"type":"node","tag":"A"}]}`, "", `invalid body: json: unknown field "folder"`},
		{400, "PATCH", url, `{"strategy":{"timeout":"1s"}}`, "", `invalid body: strategy: json: unknown field "timeout"`},
		{400, "PATCH", url, `{"members":[{"type":"node","tag":"A","weight":1}]}`, "", `invalid body: members: json: unknown field "weight"`},
		{400, "PATCH", url, `{}`, "", "invalid body: send at least one of"},
		{404, "PATCH", "/state/groups?tag=nope", `{"enabled":false}`, "", `auto "nope" in root: not found`},
		{422, "PATCH", "/state/groups?tag=inner&folder=Work", `{"enabled":false}`, "folder", "a group inside a folder"},
		{422, "PATCH", "/state/groups?tag=pick", `{"strategy":{"mode":"hold"}}`, "strategy", `"pick" is a selector`},
		{422, "PATCH", url, one(`{"type":"node","tag":"A"},{"type":"node","tag":"A"}`), "members[1]", `members[1]: "A" is already in the group: members[0]`},
		{422, "PATCH", url, one(`{"type":"node","folder_id":"WORK","tag":"w off"}`), "members[0]", `members[0]: "w off" is switched off`},
		{422, "PATCH", url, one(`{"type":"node","folder_id":"WORK","tag":"gone"}`), "members[0]", `members[0]: there is no server "gone" in folder "Work"`},
		{422, "PATCH", url, one(`{"type":"node","tag":"proxy-out"}`), "members[0]", `members[0]: "proxy-out" is a Direction: send type "direction"`},
		{422, "PATCH", url, one(`{"type":"folder","folder_id":"SUB"}`), "members[0]", `members[0]: "Provider" is a subscription: send type "subscription"`},
		{422, "PATCH", url, one(`{"type":"folder","folder_id":"WORK","tag":"w1"}`), "members[0]", `members[0]: type "folder" takes the whole folder and has no tag`},
		{422, "PATCH", url, one(`{"type":"folder","folder_id":"WORK","filter":"("}`), "members[0]", `members[0]: filter "(" is not a valid regular expression`},
		{422, "PATCH", url, `{"strategy":{"mode":"random"}}`, "strategy.mode", "strategy.mode must be fastest, balancer, hold or failover"},
		{422, "PATCH", url, `{"strategy":{"pool":2}}`, "strategy.pool", "strategy.pool works only in mode balancer"},
		{422, "PATCH", url, `{"strategy":{"interval":"soon"}}`, "strategy.interval", "strategy.interval must be a time"},
		{422, "PATCH", url, `{"strategy":{"mode":"balancer","sticky_hash":["port"]}}`, "strategy.sticky_hash", `strategy.sticky_hash: unknown "port"`},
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
	call(http.StatusUnprocessableEntity, "POST", "/remote/machines/m1/state/groups", `{"tag":"G","members":[{"type":"node","tag":"A"}]}`)
}

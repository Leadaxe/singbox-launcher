package core

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestDirectionIssuesAreShown — настройки Направления, которых сборка не
// выполняет: негодное выражение и сервер папки, показанной одной группой. Конфиг
// прежний, а причина названа в отчёте сборки и в GET /state/directions; API такую правку не принимает. Группа с таким членом законна.
func TestDirectionIssuesAreShown(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })

	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir(".."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	node := func(tag string) state.Node {
		return state.NewServerSource(tag, json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)).Node
	}
	filter := func(p string) map[string]interface{} { return map[string]interface{}{"tag": p} }
	n1000 := 1000
	f := &directionFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
	if err := state.UpdateOrCreate(f.path, func(st *state.State) error {
		work := state.NewFolderSource("Work")
		work.ID, work.Nodes = "WORK", []state.Node{node("w1"), node("w2")}
		work.Replace = &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "Work group"}
		st.Sources = []state.Source{{ID: "A", Node: node("a")}, {ID: "B", Node: node("b")}, work,
			{ID: "G", Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest",
				Members: []state.NodeLink{{Type: "node", FolderID: "WORK", Tag: "w1"}, {Type: "folder", FolderID: "WORK", Filter: "(w"}}}}}}
		st.Directions = []configtypes.Direction{
			{Tag: "proxy-out", Ref: configtypes.RefTemplate},
			{Tag: "folded", Type: "selector", Filters: filter("/w1/i")},
			{Tag: "folded+direct", Type: "selector", Filters: filter("w1"), AddOutbounds: []string{"direct-out"}},
			{Tag: "folded default", Type: "selector", PreferredDefault: filter("/w1/i")},
			{Tag: "group", Type: "selector", Filters: filter("/work/i")},
			{Tag: "bad", Type: "selector", Filters: filter("/(b/i"), PreferredDefault: filter("/(a/i")},
		}
		st.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets)), state.Rule{
			Kind: state.RuleKindInline, Name: "r", Enabled: true, Num: &n1000, Body: json.RawMessage(`{"domain_suffix":["a.example"],"outbound":"folded"}`)})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(f.path)
	if err != nil {
		t.Fatal(err)
	}

	// Собранный конфиг: каким он был, таким и остался.
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	snap, gen, err := buildSnapshotFromState(st, layout, nil, td)
	if err != nil {
		t.Fatal(err)
	}
	res, err := build.Build(stateBuildInputs(st, snap, td, layout.Data))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Outbounds []struct {
			Tag, Default string
			Outbounds    []string
		}
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatal(err)
	}
	groups := map[string]string{}
	for _, o := range cfg.Outbounds {
		if len(o.Outbounds) > 0 {
			groups[o.Tag] = strings.Join(o.Outbounds, ",") + "|" + o.Default
		}
	}
	for tag, want := range map[string]string{
		"folded":         "block-out,direct-out|block-out", // трафик правила блокируется
		"folded+direct":  "direct-out|",                    // трафик идёт мимо VPN
		"folded default": "a,b,grp,Work group|",
		"group":          "Work group|",
		"bad":            "a,b,grp,Work group|a",
		"grp":            "w1|",
	} {
		if groups[tag] != want {
			t.Errorf("%s in the config: %q, want %q", tag, groups[tag], want)
		}
	}
	if !strings.Contains(string(res.ConfigJSON), `"outbound":"folded"`) && !strings.Contains(string(res.ConfigJSON), `"outbound": "folded"`) {
		t.Errorf("the rule to the empty Direction is not in the config")
	}

	want := map[string][]string{
		"folded":         {`Direction "folded" takes no servers: "w1" is in "Work", which is shown as one group. Choose the group "Work group" in the node filter. Now the traffic of this Direction is blocked.`},
		"folded+direct":  {`Direction "folded+direct" takes no servers: "w1" is in "Work", which is shown as one group. Choose the group "Work group" in the node filter. Now it offers only: direct-out.`},
		"folded default": {`Direction "folded default" has no default node: "w1" is in "Work", which is shown as one group "Work group". Choose a server that is offered separately.`},
		"bad": {`Direction "bad": node filter "(b" is not a valid regular expression, so servers are taken without it. Correct it`,
			`Direction "bad": default node "(a" is not a valid regular expression, so the first server is the default. Correct it`},
	}
	check := func(where string, got map[string][]string) {
		t.Helper()
		for _, tag := range []string{"proxy-out", "folded", "folded+direct", "folded default", "group", "bad"} {
			if strings.Join(got[tag], "\n") != strings.Join(want[tag], "\n") {
				t.Errorf("%s, %s:\n%q\nwant\n%q", where, tag, got[tag], want[tag])
			}
		}
	}

	report, member := map[string][]string{}, false
	for _, w := range gen.EmissionWarnings {
		if w.DirectionTag != "" {
			report[w.DirectionTag] = append(report[w.DirectionTag], w.Text)
		}
		member = member || (w.Code == "group_member_dropped" && strings.Contains(w.Params["member"], "(w"))
	}
	check("report of the build", report)
	if !member {
		t.Errorf("a broken filter of a group member is not in the report: %v", gen.EmissionWarnings)
	}

	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return rec.Code, out
	}
	shown := map[string][]string{}
	_, list := call("GET", "/state/directions", "")
	for _, v := range list["directions"].([]any) {
		row := v.(map[string]any)
		if texts, ok := row["warnings"].([]any); ok {
			for _, text := range texts {
				shown[row["tag"].(string)] = append(shown[row["tag"].(string)], text.(string))
			}
		}
	}
	check("GET /state/directions", shown)

	// API: такой отбор не сохраняется, группа и прочие правки — да.
	for _, tc := range []struct {
		status            int
		body, field, want string
	}{
		{422, `{"filters":{"tag":"/w2/i"}}`, "filters", `Direction "group" takes no servers: "w2" is in "Work", which is shown as one group. Choose the group "Work group" in the node filter. Nothing was changed`},
		{422, `{"filters":{"tag":null},"preferredDefault":{"tag":"w2"}}`, "preferredDefault", `Direction "group" has no default node: "w2" is in "Work", which is shown as one group "Work group". Choose a server that is offered separately. Nothing was changed`},
		{200, `{"filters":{"tag":"/a|w1/i"}}`, "", ""},
	} {
		code, out := call("PATCH", "/state/directions?tag=group", tc.body)
		field, _ := out["field"].(string)
		if msg, _ := out["error"].(string); code != tc.status || field != tc.field || msg != tc.want {
			t.Errorf("%s: %d, %q, %q", tc.body, code, field, msg)
		}
	}
	if code, out := call("PATCH", "/state/directions?tag=folded", `{"comment":"x"}`); code != 200 {
		t.Errorf("another field of a Direction with an old problem: %d %v", code, out)
	}
}

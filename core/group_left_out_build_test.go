package core

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestServersLeftOutOfGroupAreNamed — сервер, который сам подключается через
// группу, в неё не входит: конфиг прежний, а группа, серверы и причина названы в
// отчёте сборки, у Направления и у авто-группы.
func TestServersLeftOutOfGroupAreNamed(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer; config.ResetBuildReport() })

	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir(".."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	node := func(tag string, detour *state.NodeLink) state.Node {
		n := state.NewServerSource(tag, json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)).Node
		n.Detour = detour
		return n
	}
	f := &directionFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
	if err := state.UpdateOrCreate(f.path, func(st *state.State) error {
		// Папка, показанная одной группой, идёт через proxy-out, куда эта группа
		// входит; у w0 свой detour, и он остаётся.
		work := state.NewFolderSource("Work")
		work.ID, work.Detour = "WORK", &state.NodeLink{Tag: "proxy-out"}
		work.Nodes = []state.Node{node("w0", &state.NodeLink{Tag: "a"})}
		for _, tag := range []string{"w1", "w2", "w3", "w4", "w5", "w6", "w7"} {
			work.Nodes = append(work.Nodes, node(tag, nil))
		}
		work.Replace = &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "Work group"}
		st.Sources = []state.Source{{ID: "A", Node: node("a", nil)}, {ID: "K", Node: node("k", &state.NodeLink{Tag: "vpn"})},
			{ID: "J", Node: node("j", &state.NodeLink{Tag: "grp"})}, work,
			{ID: "G", Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest",
				Members: []state.NodeLink{{Type: "node", Tag: "a"}, {Type: "node", Tag: "j"}}}}}}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate},
			{Tag: "vpn", Type: "selector", Filters: map[string]interface{}{"tag": "/^[ak]$/i"}}}
		st.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	snap, gen, err := buildSnapshotFromState(st, layout, nil, td)
	if err != nil {
		t.Fatal(err)
	}
	attempt := StartBuildReportFromNodes("", gen, st.Sources)
	res, err := BuildConfigReported(attempt, stateBuildInputs(st, snap, td, layout.Data))
	if err != nil {
		t.Fatal(err)
	}
	config.FinishBuildReport(attempt)
	var cfg struct {
		Outbounds []struct {
			Tag, Detour string
			Outbounds   []string
		}
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatal(err)
	}
	groups, detours := map[string]string{}, map[string]string{}
	for _, o := range cfg.Outbounds {
		groups[o.Tag], detours[o.Tag] = strings.Join(o.Outbounds, ","), o.Detour
	}
	if groups["Work group"] != "w0" || groups["grp"] != "a" || groups["vpn"] != "a" || detours["w7"] != "proxy-out" || detours["j"] != "grp" || detours["k"] != "vpn" {
		t.Errorf("config: groups %v, detours %v", groups, detours)
	}

	const (
		work = `Not in the group "Work group": w1, w2, w3, w4, w5, and 2 more. They connect through this group themselves (Detour: proxy-out). If this is what you want, nothing needs to be done. If you need them in the group, choose another Detour for them.`
		grp  = `Not in the group "grp": j. They connect through this group themselves (Detour: grp). If this is what you want, nothing needs to be done. If you need them in the group, choose another Detour for them.`
		vpn  = `Not in the group "vpn": k. They connect through this group themselves (Detour: vpn). If this is what you want, nothing needs to be done. If you need them in the group, choose another Detour for them.`
	)
	entries, _ := config.BuildReportFor("")
	seen := map[string]string{}
	for _, e := range entries {
		seen[e.Reason] += e.SourceID + ";"
	}
	if seen[work] != "WORK;" || seen[grp] != "G;" {
		t.Errorf("report: %+v", entries)
	}
	if n, texts := config.LeftOutOfDirection("", "vpn"); n != 1 || len(texts) != 1 || !strings.Contains(texts[0], "(k)") {
		t.Errorf("row of the Direction: %d %q", n, texts)
	}
	if n, texts := config.LeftOutOfDirection("", "proxy-out"); n != 0 {
		t.Errorf("proxy-out lost nobody: %d %q", n, texts)
	}

	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path, key string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return out[key].(map[string]any)
	}
	if got, _ := get("/state/directions?tag=vpn", "direction")["warnings"].([]any); len(got) != 1 || got[0] != vpn {
		t.Errorf("GET /state/directions: %q", got)
	}
	if got := get("/state/directions?tag=proxy-out", "direction")["warnings"]; got != nil {
		t.Errorf("GET /state/directions, proxy-out: %v", got)
	}
	broken, _ := get("/state/groups?tag=grp", "group")["broken_members"].([]any)
	if len(broken) != 1 || broken[0].(map[string]any)["tag"] != "j" ||
		broken[0].(map[string]any)["reason"] != `it connects through this group itself (detour "grp"): choose another detour for it if you need it here` {
		t.Errorf("GET /state/groups: %v", broken)
	}
}

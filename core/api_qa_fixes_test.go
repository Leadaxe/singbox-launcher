package core_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/ui/configurator/business"
)

// qaBench — Debug API над файлом состояния и сборка из него.
type qaBench struct {
	t   *testing.T
	f   *buildFacade
	srv *debugapi.Server
}

func newQABench(t *testing.T, seed func(*state.State)) *qaBench {
	t.Helper()
	prev := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.11-lx.61" }
	t.Cleanup(func() { config.CoreVersionProbe = prev })
	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	b := &qaBench{t: t, f: &buildFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}}
	if b.srv, err = debugapi.NewServer(b.f); err != nil {
		t.Fatal(err)
	}
	b.srv.EnableStateEdits(func() debugapi.StateEdits {
		return debugapi.StateEdits{Container: business.PatchContainerInState, FinalTargets: business.FinalTargetsInState}
	})
	b.srv.EnableStateCopies(func() debugapi.StateCopies { return debugapi.StateCopies{Rename: business.RenameNodeInState} })
	if err := state.UpdateOrCreate(b.f.path, func(st *state.State) error {
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
		st.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
		seed(st)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return b
}

// call — ответ want; при отказе файл обязан остаться прежним.
func (b *qaBench) call(want int, method, path, body string) map[string]any {
	b.t.Helper()
	before := b.raw()
	rec := httptest.NewRecorder()
	b.srv.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
		b.t.Errorf("%s %s %s: %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
		return map[string]any{}
	}
	b.t.Log(method, path, body, "→", rec.Code, out["error"], out["changed"])
	if (want >= 400 || out["changed"] == false) && b.raw() != before {
		b.t.Errorf("%s %s %s: state.json was written", method, path, body)
	}
	return out
}

func (b *qaBench) raw() string {
	b.t.Helper()
	raw, err := os.ReadFile(b.f.path)
	if err != nil {
		b.t.Fatal(err)
	}
	return string(raw)
}

func (b *qaBench) built() builtConfig {
	b.t.Helper()
	var c builtConfig
	if err := json.Unmarshal(core.BuildSavedState(b.t, b.f.path, b.f.td), &c); err != nil {
		b.t.Fatal(err)
	}
	return c
}

func qaServer(tag string) state.Node {
	return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(`{"type":"socks","server":"192.0.2.1","server_port":1080}`)}
}

// TestFolderThroughItsOwnGroup — папка и подписка, показанные одной группой, не
// идут через эту же группу: ни прямо, ни через её автовыбор, ни через другое
// Направление или группу, в каком бы порядке это ни включали. Один сервер из
// нескольких идёт: его сборка вынимает из группы.
func TestFolderThroughItsOwnGroup(t *testing.T) {
	both := &state.FolderReplace{Mode: state.FolderReplaceBoth, Tag: "Fold"}
	for _, kind := range []string{"folder", "subscription"} {
		for _, tc := range []struct {
			name    string
			replace *state.FolderReplace
			detour  string
			off     bool
			body    string
			ok      bool
		}{
			{name: "its group", replace: both, body: `{"detour":{"tag":"Fold"}}`},
			{name: "its auto-select", replace: both, body: `{"detour":{"tag":"Fold-auto"}}`},
			{name: "its selector", replace: &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "Fold"}, body: `{"detour":{"tag":"Fold"}}`},
			{name: "switched off", replace: both, off: true, body: `{"detour":{"tag":"Fold"}}`},
			{name: "a Direction with the group", replace: both, body: `{"detour":{"tag":"mine"}}`},
			{name: "the main Direction", replace: both, body: `{"detour":{"tag":"proxy-out"}}`},
			{name: "a group with the group", replace: both, body: `{"detour":{"tag":"grp"}}`},
			{name: "the group after detour", detour: "Fold", body: `{"replace":{"mode":"both","tag":"Fold"}}`},
			{name: "the group after detour to a Direction", detour: "mine", body: `{"replace":{"mode":"both","tag":"Fold"}}`},
			{name: "both at once", body: `{"replace":{"mode":"both","tag":"Fold"},"detour":{"tag":"mine"}}`},
			{name: "another server", replace: both, body: `{"detour":{"tag":"hop"}}`, ok: true},
			{name: "an old circle beside", replace: both, detour: "Fold", body: `{"tag_prefix":"x:"}`, ok: true},
			{name: "the old circle is broken", replace: both, detour: "Fold", body: `{"detour":null}`, ok: true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				b := newQABench(t, func(st *state.State) {
					src := state.NewFolderSource("Work")
					if kind == "subscription" {
						src = state.NewSubscriptionSource("Work", "https://sub.example/a")
					}
					src.Nodes = []state.Node{qaServer("a"), qaServer("b")}
					src.Replace, src.Enabled = tc.replace, !tc.off
					if tc.detour != "" {
						src.Detour = &state.NodeLink{Tag: tc.detour}
					}
					grp := state.Source{ID: "GRP", Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true,
						Group: &state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{{Type: "node", Tag: "Fold"}}}}}
					st.Sources = []state.Source{src, grp, {ID: "HOP", Node: qaServer("hop")}}
					st.Directions = append(st.Directions, configtypes.Direction{Tag: "mine", Type: "selector", AddOutbounds: []string{"Fold", "direct-out"},
						Filters: map[string]interface{}{"tag": "/^none$/i"}})
				})
				at := "/state/" + kind + "s?" + kind + "=Work"
				if tc.ok {
					b.call(200, "PATCH", at, tc.body)
					if c := b.built(); tc.name == "another server" && (c.get("Fold") == nil || c.get("a")["detour"] != "hop") {
						t.Errorf("config: %v, server %v", c.tags(), c.get("a"))
					}
					return
				}
				out := b.call(422, "PATCH", at, tc.body)
				text, _ := out["error"].(string)
				if !strings.Contains(text, `"a" goes through`) || !strings.HasSuffix(text, "this is a circle, the traffic would never get out. Nothing was changed.") {
					t.Errorf("refusal: %q", text)
				}
				if want := "replace"; !strings.Contains(tc.body, "detour") && out["field"] != want {
					t.Errorf("field %v, want %s", out["field"], want)
				}
			})
		}
	}

	b := newQABench(t, func(st *state.State) {
		src := state.NewFolderSource("Work")
		src.Nodes, src.Replace = []state.Node{qaServer("a"), qaServer("b")}, both
		st.Sources = []state.Source{src}
	})
	b.call(200, "PATCH", "/state/servers?tag=a&folder=Work", `{"detour":{"tag":"Fold"}}`)
	if c := b.built(); c.get("a")["detour"] != "Fold" || c.get("Fold") == nil {
		t.Errorf("one server through the group: %v", c.get("a"))
	}
	b.call(422, "PATCH", "/state/servers?tag=b&folder=Work", `{"detour":{"tag":"Fold"}}`)
}

// TestAutoSelectNameIsReserved — имя `<Направление>-auto` не достаётся никому и при
// выключенном автовыборе: ни Направлению, ни группе, ни цепочке, ни серверу, ни
// папке одной группой. Сохранённое раньше остаётся, а включить автовыбор при нём
// нельзя, и отказ говорит почему.
func TestAutoSelectNameIsReserved(t *testing.T) {
	seed := func(st *state.State) {
		work := state.NewFolderSource("Work")
		work.Nodes = []state.Node{qaServer("w1")}
		st.Sources = []state.Source{{ID: "A", Node: qaServer("a")}, {ID: "B", Node: qaServer("b")}, work}
		st.Directions = append(st.Directions, configtypes.Direction{Tag: "vpn ①", Ref: configtypes.RefTemplate},
			configtypes.Direction{Tag: "CDN", Type: "selector", AddOutbounds: []string{"direct-out"}},
			configtypes.Direction{Tag: "other", Type: "selector", AddOutbounds: []string{"direct-out"}})
	}
	b := newQABench(t, seed)
	b.call(200, "PATCH", "/state/directions?tag=proxy-out", `{"auto":null}`)
	b.call(200, "PATCH", "/state/directions?tag=vpn%20%E2%91%A0", `{"auto":null}`)
	for _, dir := range []string{"proxy-out", "vpn ①", "CDN"} {
		name := dir + "-auto"
		for _, c := range []struct{ method, path, body, field string }{
			{"POST", "/state/directions", `{"tag":"` + name + `"}`, "tag"},
			{"PATCH", "/state/directions?tag=other", `{"tag":"` + name + `"}`, "tag"},
			{"POST", "/state/groups", `{"tag":"` + name + `","members":[{"type":"node","tag":"a"}]}`, "tag"},
			{"POST", "/state/chains", `{"tag":"` + name + `","hops":[{"tag":"a"},{"tag":"b"}]}`, "tag"},
			{"PATCH", "/state/servers?tag=a", `{"tag":"` + name + `"}`, "tag"},
			{"PATCH", "/state/servers?tag=w1&folder=Work", `{"tag":"` + name + `"}`, "tag"},
			{"PATCH", "/state/folders?folder=Work", `{"replace":{"mode":"manual","tag":"` + name + `"}}`, "replace.tag"},
			{"PATCH", "/state/folders?folder=Work", `{"replace":{"mode":"both","tag":"` + dir + `"}}`, "replace.tag"},
		} {
			out := b.call(422, c.method, c.path, c.body)
			if text, _ := out["error"].(string); out["field"] != c.field || (!strings.Contains(text, `belongs to the auto-select of Direction "`+dir+`"`) && c.body != `{"replace":{"mode":"both","tag":"`+dir+`"}}`) {
				t.Errorf("%s %s: %v", c.path, c.body, out)
			}
		}
	}
	out := b.call(200, "POST", "/state/servers", `{"input":"socks5://9.9.9.9:1080#CDN-auto"}`)
	if added, _ := json.Marshal(out["added"]); !strings.Contains(string(added), "CDN-auto #2") {
		t.Errorf("a new server under the name of auto-select: %s", added)
	}
	b.call(200, "PATCH", "/state/directions?tag=CDN", `{"auto":{}}`)
	if c := b.built(); c.get("CDN-auto")["type"] != "urltest" {
		t.Errorf("auto-select of CDN: %v", c.get("CDN-auto"))
	}

	// Имя занято раньше.
	for what, held := range map[string]func(st *state.State){
		"Direction": func(st *state.State) {
			st.Directions = append(st.Directions, configtypes.Direction{Tag: "CDN-auto", Type: "selector", AddOutbounds: []string{"direct-out"}})
		},
		"server":    func(st *state.State) { st.Sources[0].Tag = "CDN-auto" },
		"in folder": func(st *state.State) { st.Sources[2].Nodes[0].Tag = "CDN-auto" },
		"fold":      func(st *state.State) { st.Sources[2].Replace = &state.FolderReplace{Mode: "manual", Tag: "CDN-auto"} },
	} {
		b := newQABench(t, func(st *state.State) { seed(st); held(st) })
		out := b.call(422, "PATCH", "/state/directions?tag=CDN", `{"auto":{}}`)
		if text, _ := out["error"].(string); out["field"] != "auto" || !strings.HasPrefix(text, `Auto-select of "CDN" needs the name "CDN-auto", and it is already taken: `) {
			t.Errorf("%s: %v", what, out)
		}
		b.call(200, "PATCH", "/state/directions?tag=CDN", `{"comment":"x"}`)
	}
	b = newQABench(t, func(st *state.State) {
		st.Sources = []state.Source{{ID: "A", Node: qaServer("a")}}
		st.Directions = append(st.Directions, configtypes.Direction{Tag: "CDN", Type: "selector", AddOutbounds: []string{"direct-out"}},
			configtypes.Direction{Tag: "CDN-auto", Type: "selector", AddOutbounds: []string{"direct-out"}})
	})
	b.call(200, "PATCH", "/state/directions?tag=CDN-auto", `{"tag":"Free","comment":"x"}`)
	b.call(200, "PATCH", "/state/directions?tag=CDN", `{"auto":{}}`)
	if c := b.built(); c.get("CDN-auto")["type"] != "urltest" {
		t.Errorf("auto-select after the name was freed: %v", c.get("CDN-auto"))
	}
}

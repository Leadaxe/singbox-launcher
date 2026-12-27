package core_test

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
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

// qaFacade — ядро не запущено: чтение Направлений об этом спрашивает.
type qaFacade struct{ *buildFacade }

func (qaFacade) IsRunning() bool { return false }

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
	if b.srv, err = debugapi.NewServer(qaFacade{b.f}); err != nil {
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
// идут прямо через эту же группу или её автовыбор, в каком бы порядке это ни
// включали. Через Направление или группу, куда она входит, — идут, как в 2.5.1, и
// ответ говорит, что станет с группой; кроме Направления, где других серверов нет. Один сервер из нескольких идёт: его сборка
// вынимает из группы.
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
			warn    string // конец предупреждения; через — имя, которое осталось у серверов
			through string
			alone   bool // отказ: кроме папки, в Направлении серверов нет
		}{
			{name: "its group", replace: both, body: `{"detour":{"tag":"Fold"}}`},
			{name: "its auto-select", replace: both, body: `{"detour":{"tag":"Fold-auto"}}`},
			{name: "its selector", replace: &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "Fold"}, body: `{"detour":{"tag":"Fold"}}`},
			{name: "switched off", replace: both, off: true, body: `{"detour":{"tag":"Fold"}}`},
			{name: "a Direction with the group", replace: both, body: `{"detour":{"tag":"mine"}}`, ok: true, warn: `The servers stay in the config and connect through "mine". If this is what you want, nothing needs to be done.`, through: "mine"},
			{name: "the main Direction", replace: both, body: `{"detour":{"tag":"proxy-out"}}`, ok: true, warn: `The servers stay in the config and connect through "proxy-out". If this is what you want, nothing needs to be done.`, through: "proxy-out"},
			{name: "a group with the group", replace: both, body: `{"detour":{"tag":"grp"}}`, ok: true, warn: `so they will connect directly: a, b.`},
			{name: "the group after detour", detour: "Fold", body: `{"replace":{"mode":"both","tag":"Fold"}}`},
			{name: "the group after detour to a Direction", detour: "mine", body: `{"replace":{"mode":"both","tag":"Fold"}}`, ok: true, warn: `The servers stay in the config and connect through "mine". If this is what you want, nothing needs to be done.`, through: "mine"},
			{name: "both at once", body: `{"replace":{"mode":"both","tag":"Fold"},"detour":{"tag":"mine"}}`, ok: true, warn: `The servers stay in the config and connect through "mine". If this is what you want, nothing needs to be done.`, through: "mine"},
			{name: "a Direction with nobody else", replace: both, body: `{"detour":{"tag":"alone"}}`, alone: true},
			{name: "the group after detour to a Direction with nobody else", detour: "alone", body: `{"replace":{"mode":"both","tag":"Fold"}}`, alone: true},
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
						Filters: map[string]interface{}{"tag": "/^hop$/i"}}, configtypes.Direction{Tag: "alone", Type: "selector", AddOutbounds: []string{"Fold", "direct-out"},
						Filters: map[string]interface{}{"tag": "/^none$/i"}})
				})
				at := "/state/" + kind + "s?" + kind + "=Work"
				if tc.ok {
					said, _ := b.call(200, "PATCH", at, tc.body)["warnings"].([]any)
					if tc.warn == "" && len(said) > 0 || tc.warn != "" && (len(said) != 1 || !strings.HasSuffix(said[0].(string), tc.warn) ||
						!strings.HasPrefix(said[0].(string), `The servers of "Fold" connect through "`)) {
						t.Errorf("warnings: %q", said)
					}
					if c := b.built(); tc.warn != "" {
						if detour, _ := c.get("a")["detour"].(string); c.get("a") == nil || c.get("Fold") != nil || detour != tc.through {
							t.Errorf("config: %v, server %v", c.tags(), c.get("a"))
						}
						// Сказанное не повторяется при другой правке, а прямой круг и теперь — отказ.
						if again := b.call(200, "PATCH", at, `{"name":"Work 2"}`)["warnings"]; again != nil {
							t.Errorf("said again: %v", again)
						}
						b.call(422, "PATCH", strings.Replace(at, "=Work", "=Work%202", 1), `{"detour":{"tag":"Fold"}}`)
						return
					}
					if c := b.built(); tc.name == "another server" && (c.get("Fold") == nil || c.get("a")["detour"] != "hop") {
						t.Errorf("config: %v, server %v", c.tags(), c.get("a"))
					}
					return
				}
				out := b.call(422, "PATCH", at, tc.body)
				text, _ := out["error"].(string)
				if tc.alone {
					if !strings.Contains(text, `cannot go through "alone": apart from it, "alone" has no servers, so its servers would connect directly, past the VPN.`) {
						t.Errorf("refusal: %q", text)
					}
					return
				}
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

// TestFoldOfEndpointsThroughDirection — у серверов WireGuard сборка рвёт тот же круг в
// другом месте: предупреждение говорит то, что вышло в конфиге.
func TestFoldOfEndpointsThroughDirection(t *testing.T) {
	const key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	b := newQABench(t, func(st *state.State) {
		src := state.NewFolderSource("Work")
		for _, tag := range []string{"a", "b"} {
			src.Nodes = append(src.Nodes, state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(`{"type":"wireguard","address":["10.0.0.2/32"],"private_key":"` + key + `",
				"peers":[{"address":"192.0.2.1","port":51820,"public_key":"` + key + `","allowed_ips":["0.0.0.0/0"]}]}`)})
		}
		src.Replace = &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "Fold"}
		st.Sources = []state.Source{src, {ID: "HOP", Node: qaServer("hop")}}
		st.Directions = append(st.Directions, configtypes.Direction{Tag: "mine", Type: "selector", AddOutbounds: []string{"Fold", "direct-out"},
			Filters: map[string]interface{}{"tag": "/^hop$/i"}})
	})
	said, _ := b.call(200, "PATCH", "/state/folders?folder=Work", `{"detour":{"tag":"mine"}}`)["warnings"].([]any)
	c := b.built()
	mine, _ := json.Marshal(c.get("mine")["outbounds"])
	want := `The servers of "Fold" connect through "mine", so the group itself is not part of "mine".`
	if len(said) != 1 || !strings.HasPrefix(said[0].(string), want) || c.get("Fold") == nil || strings.Contains(string(mine), "Fold") {
		t.Errorf("warnings %q, mine %s, Fold %v", said, mine, c.get("Fold"))
	}
}

// TestAutoSelectNameIsReserved — имя `<Направление>-auto` не достаётся никому и при
// выключенном автовыборе: ни Направлению, ни группе, ни цепочке, ни серверу, ни
// папке одной группой — ей можно, с предупреждением. Сохранённое раньше остаётся, а включить автовыбор при нём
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
			{"PATCH", "/state/folders?folder=Work", `{"replace":{"mode":"both","tag":"` + dir + `"}}`, "replace.tag"},
		} {
			out := b.call(422, c.method, c.path, c.body)
			if text, _ := out["error"].(string); out["field"] != c.field || (!strings.Contains(text, `belongs to the auto-select of Direction "`+dir+`"`) && c.body != `{"replace":{"mode":"both","tag":"`+dir+`"}}`) {
				t.Errorf("%s %s: %v", c.path, c.body, out)
			}
		}
		said, _ := b.call(200, "PATCH", "/state/folders?folder=Work", `{"replace":{"mode":"manual","tag":"`+name+`"}}`)["warnings"].([]any)
		if len(said) != 1 || !strings.HasPrefix(said[0].(string), `Tag "`+name+`" is the name of the auto-select of Direction "`+dir+`". It is off now`) {
			t.Errorf("%s as the name of a group: %q", name, said)
		}
		if b.built().get(name) == nil {
			t.Errorf("the group %s is not in the config", name)
		}
		b.call(200, "PATCH", "/state/folders?folder=Work", `{"replace":null}`)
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

// TestRestoreSkipsTakenName — Направление шаблона, чьё имя автовыбора занято,
// пропускается с причиной, остальные возвращаются.
func TestRestoreSkipsTakenName(t *testing.T) {
	b := newQABench(t, func(st *state.State) { st.Sources = []state.Source{{ID: "A", Node: qaServer("a")}} })
	var pc configtypes.ParserConfig
	if err := json.Unmarshal([]byte(b.f.td.ParserConfig), &pc); err != nil {
		t.Fatal(err)
	}
	withAuto, missing := "", len(pc.ParserConfig.Outbounds)-1
	for i := range pc.ParserConfig.Outbounds {
		if d := &pc.ParserConfig.Outbounds[i]; d.Tag != "proxy-out" && withAuto == "" {
			withAuto, d.Auto = d.Tag, &configtypes.DirectionAuto{}
		}
	}
	raw, err := json.Marshal(pc)
	if err != nil || missing < 2 {
		t.Fatal(missing, err)
	}
	b.f.td.ParserConfig = string(raw)
	if err := state.UpdateOrCreate(b.f.path, func(st *state.State) error {
		st.Sources[0].Tag = withAuto + "-auto"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	out := b.call(200, "POST", "/state/directions/restore", "")
	restored, _ := out["restored"].([]any)
	skipped, _ := out["skipped"].([]any)
	if len(restored) != missing-1 || len(skipped) != 1 || skipped[0].(map[string]any)["tag"] != withAuto ||
		!strings.HasSuffix(skipped[0].(map[string]any)["reason"].(string), `rename or delete what is called "`+withAuto+`-auto" first.`) {
		t.Errorf("restore: %v", out)
	}
	if again := b.call(200, "POST", "/state/directions/restore", ""); again["changed"] != false || again["skipped"] == nil {
		t.Errorf("restore again: %v", again)
	}
	b.call(422, "POST", "/state/directions/restore?tag="+url.QueryEscape(withAuto), "")
}

// TestBadFilterDoesNotBlockOtherEdits — негодное выражение, которое уже стоит, другой
// правке Направления не мешает; новое негодное — отказ.
func TestBadFilterDoesNotBlockOtherEdits(t *testing.T) {
	b := newQABench(t, func(st *state.State) {
		st.Sources = []state.Source{{ID: "A", Node: qaServer("a")}}
		st.Directions = append(st.Directions, configtypes.Direction{Tag: "mine", Type: "selector", Filters: map[string]interface{}{"tag": "/(?!NL/i"}})
	})
	const at = "/state/directions?tag=mine"
	for _, body := range []string{`{"addOutbounds":["direct-out"]}`, `{"filters":{"tag":"/(?!NL/i","host":"192.0.2.1"}}`, `{"filters":{"tag":"!/(?!NL/i"}}`} {
		out := b.call(200, "PATCH", at, body)
		if said, _ := out["direction"].(map[string]any)["warnings"].([]any); len(said) != 1 {
			t.Errorf("%s: %v", body, out)
		}
	}
	b.call(422, "PATCH", at, `{"filters":{"tag":"/(?!DE/i"}}`)
}

// TestReadBackIsNoChange — прочитанное, присланное обратно, ничего не меняет и не
// отвергается, даже если сегодня такое бы не приняли; новое значение судится.
func TestReadBackIsNoChange(t *testing.T) {
	const badURL = "192.0.2.1/check"
	b := newQABench(t, func(st *state.State) {
		work := state.NewFolderSource("Work")
		work.ID, work.Nodes = "WORK", []state.Node{qaServer("w1"), qaServer("w2")}
		work.Replace = &state.FolderReplace{Mode: state.FolderReplaceBoth, Tag: "Fold", Strategy: &state.AutoStrategy{URL: badURL, Interval: "3m"}}
		work.Detour = &state.NodeLink{Tag: "gone"}
		sub := state.NewSubscriptionSource("Provider", "https://sub.example/a")
		sub.Nodes, sub.Detour = []state.Node{qaServer("s1")}, &state.NodeLink{FolderID: "WORK", Tag: "gone"}
		same := state.NewSubscriptionSource("Same", "https://sub.example/a")
		grp := state.Source{ID: "GRP", Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest",
			Strategy: state.AutoStrategy{URL: badURL}, Members: []state.NodeLink{{Type: "node", Tag: "gone"}, {Type: "folder", FolderID: "WORK", Filter: "("}}}}}
		st.Sources = []state.Source{work, sub, same, grp, {ID: "HOP", Node: qaServer("hop")}}
		st.Directions = append(st.Directions, configtypes.Direction{Tag: "mine", Type: "selector", AddOutbounds: []string{"direct-out", "no such"},
			Filters: map[string]interface{}{"tag": "w1"}, PreferredDefault: map[string]interface{}{"tag": "w1"},
			Auto: &configtypes.DirectionAuto{URL: badURL}})
	})
	unchanged := func(path string, body any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		if out := b.call(200, "PATCH", path, string(raw)); out["changed"] != false {
			t.Errorf("%s %s: %v", path, raw, out)
		}
	}
	for _, tag := range []string{"proxy-out", "mine"} {
		at := "/state/directions?tag=" + tag
		body := b.call(200, "GET", at, "")["body"].(map[string]any)
		unchanged(at, body)
		for k, v := range body {
			unchanged(at, map[string]any{k: v})
		}
	}
	for _, name := range []string{"Provider", "Same"} {
		at := "/state/subscriptions?subscription=" + name
		out := b.call(200, "GET", at, "")
		record := out["record"].(map[string]any)
		send := map[string]any{"name": name, "url": record["url"]}
		if d := record["detour"]; d != nil {
			send["detour"] = d
		}
		unchanged(at, send)
	}
	record := b.call(200, "GET", "/state/folders?folder=Work", "")["record"].(map[string]any)
	unchanged("/state/folders?folder=Work", map[string]any{"replace": record["replace"], "detour": record["detour"], "name": record["name"]})
	group := b.call(200, "GET", "/state/groups?tag=grp", "")["group"].(map[string]any)
	unchanged("/state/groups?tag=grp", map[string]any{"tag": "grp", "enabled": true, "members": group["members"], "strategy": group["strategy"]})

	// Перемена судится по-прежнему, а рядом с нею прежнее не мешает.
	b.call(422, "PATCH", "/state/directions?tag=mine", `{"filters":{"tag":"w2"}}`)
	b.call(422, "PATCH", "/state/directions?tag=proxy-out", `{"required":false}`)
	b.call(422, "PATCH", "/state/directions?tag=mine", `{"disabled":true}`)
	b.call(422, "PATCH", "/state/directions?tag=mine", `{"auto":{"url":"other"}}`)
	b.call(200, "PATCH", "/state/directions?tag=mine", `{"filters":{"tag":"w1"},"auto":{"url":"`+badURL+`","interval":"4m"}}`)
	b.call(200, "PATCH", "/state/folders?folder=Work", `{"replace":{"mode":"both","tag":"Fold","auto":{"url":"`+badURL+`","interval":"5m"}}}`)
	b.call(422, "PATCH", "/state/groups?tag=grp", `{"strategy":{"url":"other"}}`)

	// Маршрут по умолчанию: тот, что действует, — не перемена.
	final := b.call(200, "GET", "/state/route", "")["final"].(string)
	unchanged("/state/route", map[string]any{"final": final})
	if out := b.call(200, "PATCH", "/state/route", `{"final":"mine"}`); out["changed"] != true {
		t.Errorf("another route: %v", out)
	}
	unchanged("/state/route", map[string]any{"final": "mine"})

	// Без единого поля — своё Направление с первым свободным именем.
	if out := b.call(200, "POST", "/state/directions", `{}`); out["direction"].(map[string]any)["tag"] != "vpn-1" {
		t.Errorf("POST {}: %v", out)
	}
	if b.built().get("vpn-1") == nil {
		t.Error("vpn-1 is not in the config")
	}
	b.call(400, "PATCH", "/state/directions?tag=mine", `{}`)
}

// TestRefusalsSayWhatIsWrong — отказ называет поле и нужный вид значения, без
// подстановок в скобках и без слов разборщика Go.
func TestRefusalsSayWhatIsWrong(t *testing.T) {
	b := newQABench(t, func(st *state.State) {
		ss := state.Node{Kind: state.SourceKindServer, Tag: "ss", Enabled: true, Body: json.RawMessage(`{"type":"shadowsocks","server":"192.0.2.1","server_port":1,"method":"aes-128-gcm","password":"p"}`)}
		sub := state.NewSubscriptionSource("Provider", "https://sub.example/a")
		sub.ID, sub.Nodes = "SUB", []state.Node{qaServer("NL one"), qaServer("FI two")}
		wg := state.Node{Kind: state.SourceKindServer, Tag: "wg", Enabled: true, Body: json.RawMessage(`{"type":"wireguard"}`)}
		st.Sources = []state.Source{{ID: "SS", Node: ss}, sub, {ID: "WG", Node: wg}}
	})
	for _, c := range []struct {
		code                      int
		method, path, body, field string
		want                      string
	}{
		{422, "PATCH", "/state/servers?tag=ss", `{"body":{"method":"zzz"}}`, "body", "body rejected: Unsupported encryption method zzz. Nothing was changed"},
		{422, "PATCH", "/state/subscriptions?subscription=SUB", `{"replace":"Fold"}`, "replace", "replace must be {mode, tag, auto} or null, got a string"},
		{422, "PATCH", "/state/subscriptions?subscription=SUB", `{"update_interval_hours":"4"}`, "update_interval_hours", "update_interval_hours must be a whole number of hours or null, got a string"},
		{422, "PATCH", "/state/subscriptions?subscription=SUB", `{"update_interval_hours":1.5}`, "update_interval_hours", "update_interval_hours must be a whole number of hours or null, got 1.5"},
		{422, "PATCH", "/state/subscriptions?subscription=SUB", `{"identity":7}`, "identity", "identity must be an object or null, got a number"},
		{422, "PATCH", "/state/subscriptions?subscription=SUB", `{"detour":{"tag":1}}`, "detour", `detour must be {"tag":…, "folder"?:…} or null: tag must be a string, got a number`},
		{422, "PATCH", "/state/servers?tag=wg", `{"allow_lan":"yes"}`, "allow_lan", "allow_lan must be true, false or null, got a string"},
		{400, "PATCH", "/state/groups?tag=x", `{"enabled":"yes"}`, "", "invalid body: enabled must be true or false, got a string"},
		{400, "PATCH", "/state/groups?tag=x", `[1]`, "", "invalid body: must be an object, got a list"},
	} {
		out := b.call(c.code, c.method, c.path, c.body)
		if text, _ := out["error"].(string); text != c.want || (c.field != "" && out["field"] != c.field) {
			t.Errorf("%s %s:\n got %q, field %v\nwant %q", c.path, c.body, text, out["field"], c.want)
		}
	}
	out := b.call(200, "POST", "/state/servers", `{"input":"ss://enp6OnB3@192.0.2.50:1#zz"}`)
	if raw, _ := json.Marshal(out["skipped"]); !strings.Contains(string(raw), "encryption method zzz, which") {
		t.Errorf("a link with an unknown method: %s", raw)
	}

	// Фильтр члена группы принимается и в форме отбора Направлений.
	out = b.call(200, "POST", "/state/groups", `{"tag":"g","members":[{"type":"subscription","folder_id":"SUB","filter":"!/NL|DE/i"}]}`)
	if raw, _ := json.Marshal(out["group"]); !strings.Contains(string(raw), `"filter":"NL|DE"`) || !strings.Contains(string(raw), `"invert":true`) {
		t.Errorf("filter of a member: %s", raw)
	}
	if raw, _ := json.Marshal(b.built().get("g")["outbounds"]); string(raw) != `["FI two"]` {
		t.Errorf("members of the group in the config: %s", raw)
	}
}

// TestSubscriptionIsNamedAsInTheList — подписку без своего имени предупреждения,
// отказы и места ссылок зовут именем от провайдера, а без него — хостом: полный
// адрес несёт ключ.
func TestSubscriptionIsNamedAsInTheList(t *testing.T) {
	for _, tc := range []struct{ name, title, want string }{{"Mine", "Liberty VPN", "Mine"}, {"", "Liberty VPN", "Liberty VPN"}, {"", "", "sub.example"}} {
		b := newQABench(t, func(st *state.State) {
			sub := state.NewSubscriptionSource(tc.name, "https://sub.example/SECRETKEY")
			sub.ID, sub.Nodes = "SUB", []state.Node{qaServer("s1")}
			sub.Replace = &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "Fold"}
			sub.Detour = &state.NodeLink{Tag: "hop"}
			if tc.title != "" {
				sub.Meta = &state.SubMeta{ProfileTitle: tc.title}
			}
			grp := state.Source{ID: "GRP", Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest",
				Members: []state.NodeLink{{Type: "node", FolderID: "SUB", Tag: "gone"}}}}}
			st.Sources = []state.Source{sub, {ID: "HOP", Node: qaServer("hop")}, grp}
			st.Directions = append(st.Directions, configtypes.Direction{Tag: "mine", Type: "selector", Filters: map[string]interface{}{"tag": "s1"}})
		})
		var answers []string
		note := func(out map[string]any, keys ...string) {
			var v any = out
			for _, k := range keys {
				m, _ := v.(map[string]any)
				v = m[k]
			}
			raw, _ := json.Marshal(v)
			answers = append(answers, string(raw))
		}
		note(b.call(200, "GET", "/state/directions?tag=mine", ""), "direction", "warnings")
		note(b.call(422, "PATCH", "/state/directions?tag=proxy-out", `{"filters":{"tag":"s1"}}`), "error")
		note(b.call(200, "GET", "/state/groups?tag=grp", ""), "group", "broken_members")
		note(b.call(422, "POST", "/state/subscriptions", `{"url":"https://sub.example/SECRETKEY"}`), "error")
		note(b.call(200, "PATCH", "/state/servers?tag=hop", `{"tag":"hop2"}`), "affected")
		note(b.call(200, "DELETE", "/state/servers?tag=hop2", ""), "deleted", "links_removed")
		for _, text := range answers {
			if !strings.Contains(text, tc.want) || strings.Contains(text, "SECRETKEY") {
				t.Errorf("want the name %q: %s", tc.want, text)
			}
		}
		st, err := state.Load(b.f.path)
		if err != nil {
			t.Fatal(err)
		}
		if got := st.Sources[0].ToProxySourceV4().Label; got != tc.want {
			t.Errorf("the build calls it %q, want %q", got, tc.want)
		}
	}
}

// TestFoldRingNamesTheChangedServer — второй сервер папки, пущенный через её же
// группу, опустошил бы её: отказ называет его, а не первый, которому это уже
// разрешено.
func TestFoldRingNamesTheChangedServer(t *testing.T) {
	b := newQABench(t, func(st *state.State) {
		f := state.NewFolderSource("F")
		f.ID, f.Nodes = "F", []state.Node{qaServer("f-one"), qaServer("f-two")}
		f.Replace = &state.FolderReplace{Mode: state.FolderReplaceBoth, Tag: "Fold"}
		st.Sources = []state.Source{f}
	})
	b.call(200, "PATCH", "/state/servers?tag=f-one&folder=F", `{"detour":{"tag":"Fold"}}`)
	out := b.call(422, "PATCH", "/state/servers?tag=f-two&folder=F", `{"detour":{"tag":"Fold"}}`)
	if text, _ := out["error"].(string); !strings.HasPrefix(text, `"f-two" goes through "Fold"`) {
		t.Errorf("the refusal names another server: %q", text)
	}
}

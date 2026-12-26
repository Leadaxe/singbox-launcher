package debugapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/ui/configurator/business"
)

// editFacade — copyFacade со своей папкой данных: в ней и settings.json.
type editFacade struct {
	copyFacade
	data string
}

func (f *editFacade) GetLayout() paths.Layout { return paths.Layout{Data: paths.DataDir(f.data)} }
func (f *editFacade) IsRunning() bool         { return false }

type editBench struct {
	t   *testing.T
	f   *editFacade
	api http.Handler
}

func newEditBench(t *testing.T, st func(*state.State)) *editBench {
	t.Helper()
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	f := &editFacade{data: t.TempDir()}
	f.path, f.td = filepath.Join(t.TempDir(), "state.json"), td
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableStateEdits(func() debugapi.StateEdits {
		return debugapi.StateEdits{Container: business.PatchContainerInState, FinalTargets: business.FinalTargetsInState}
	})
	if err := state.UpdateOrCreate(f.path, func(s *state.State) error { st(s); return nil }); err != nil {
		t.Fatal(err)
	}
	return &editBench{t: t, f: f, api: srv.Handler()}
}

func (b *editBench) call(want int, method, path, body string) map[string]any {
	b.t.Helper()
	rec := httptest.NewRecorder()
	b.api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
		b.t.Fatalf("%s %s %s: %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
	}
	return out
}

func (b *editBench) state() *state.State {
	b.t.Helper()
	st, err := state.Load(b.f.path)
	if err != nil {
		b.t.Fatal(err)
	}
	return st
}

func editServer(tag string) state.Node {
	return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true,
		Body: json.RawMessage(`{"type":"socks","server":"192.0.2.1","server_port":1080}`)}
}

func editRule(name, target string, num int) state.Rule {
	return state.Rule{Kind: state.RuleKindInline, Name: name, Enabled: true, Num: &num,
		Body: json.RawMessage(`{"domain_suffix":["` + name + `.example"],"outbound":"` + target + `"}`)}
}

func ruleTargetOf(t *testing.T, st *state.State, name string) string {
	t.Helper()
	for i := range st.Rules {
		if st.Rules[i].Name == name {
			body, err := st.Rules[i].BodyMap()
			if err != nil {
				t.Fatal(err)
			}
			out, _ := body["outbound"].(string)
			return out
		}
	}
	t.Fatalf("no rule %q", name)
	return ""
}

// TestSubscriptionPatchKeepsTheRest — правка одного поля подписки не меняет
// остальные, новый адрес не теряет узлов, а ссылки идут за именем группы.
func TestSubscriptionPatchKeepsTheRest(t *testing.T) {
	sub := state.NewSubscriptionSource("Provider", "https://sub.example/a")
	sub.TagPolicy = &state.TagPolicy{Prefix: "P:", Postfix: "!"}
	sub.Update = &state.UpdateSpec{IntervalHours: 7}
	sub.Replace = &state.FolderReplace{Mode: state.FolderReplaceBoth, Tag: "Group", Strategy: &state.AutoStrategy{Interval: "3m"}}
	sub.SetIdentityHWID("01234567-89ab-4def-8123-456789abcdef")
	sub.SetIdentityUserAgent("Agent/1")
	sub.Nodes = []state.Node{editServer("s1"), editServer("s2")}
	sub.Nodes[1].Enabled = false
	other := state.NewSubscriptionSource("Other", "https://sub.example/b")
	hop := state.NewServerSource("hop", editServer("hop").Body)
	hop.Detour = &state.NodeLink{Tag: "Group-auto"}
	b := newEditBench(t, func(st *state.State) {
		st.Sources = []state.Source{sub, other, hop}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate},
			{Tag: "mine", Type: "selector", AddOutbounds: []string{"Group", "direct-out"}}}
		st.Rules = []state.Rule{editRule("work", "Group", 1000)}
		st.Vars = append(st.Vars, state.SettingVar{Name: "route_final", Value: "Group"})
	})
	at := "/state/subscriptions?subscription=" + sub.ID

	before := b.state().Sources[0]
	b.call(200, "PATCH", at, `{"url":"https://new.example/x"}`)
	got := b.state().Sources[0]
	before.URL = "https://new.example/x"
	if !reflect.DeepEqual(before, got) {
		t.Errorf("a new address changed more than the address:\nwant %+v\ngot  %+v", before, got)
	}

	b.call(200, "PATCH", at, `{"identity":{"user_agent":null},"update_interval_hours":null}`)
	got = b.state().Sources[0]
	if got.IdentityUserAgent() != "" || got.IdentityHWID() == "" || got.Update != nil || got.TagPolicy == nil || got.TagPolicy.Prefix != "P:" {
		t.Errorf("null must bring back only its own default: %+v", got)
	}

	b.call(200, "PATCH", at, `{"replace":{"tag":"Work"}}`)
	st := b.state()
	rep := st.Sources[0].Replace
	if rep == nil || rep.Tag != "Work" || rep.Mode != state.FolderReplaceBoth || rep.Strategy == nil || rep.Strategy.Interval != "3m" {
		t.Errorf("group after the rename: %+v", rep)
	}
	b.call(200, "PATCH", at, `{"replace":{"auto":{"tolerance":70,"url":null}}}`)
	if a := b.state().Sources[0].Replace.Strategy; a.Interval != "3m" || a.URL != "@urltest_url" || fmt.Sprint(a.Tolerance.Value()) != "70" {
		t.Errorf("auto-select of the group: only the fields sent must change: %+v, tolerance %v", a, a.Tolerance.Value())
	}
	final := ""
	for _, v := range st.Vars {
		if v.Name == "route_final" {
			final = v.Value
		}
	}
	if to := ruleTargetOf(t, st, "work"); to != "Work" || final != "Work" || st.Directions[1].AddOutbounds[0] != "Work" || st.Sources[2].Detour.Tag != "Work-auto" {
		t.Errorf("links did not follow the group: rule %q, final %q, direction %v, detour %+v", to, final, st.Directions[1].AddOutbounds, st.Sources[2].Detour)
	}

	saved := b.state()
	for body, field := range map[string]string{
		`{"url":"https://sub.example/b"}`: "url",
		`{"name":"Other"}`:                "name",
		`{"replace":{"tag":"mine"}}`:      "replace.tag",
		`{"replace":{"mode":"weird"}}`:    "replace.mode",

		`{"replace":{"auto":{"tolerance":12.5}}}`:  "replace.auto.tolerance",
		`{"replace":{"auto":{"interval":"soon"}}}`: "replace.auto.interval",
		`{"replace":{"auto":{"url":"example"}}}`:   "replace.auto.url",
		`{"replace":{"auto":{"mode":"weird"}}}`:    "replace.auto.mode",
		`{"update_interval_hours":-1}`:             "update_interval_hours",
		`{"identity":{"device":"x"}}`:              "identity.device",
		`{"detour":{"tag":"no such server"}}`:      "detour.tag",
	} {
		if out := b.call(422, "PATCH", at, body); out["field"] != field {
			t.Errorf("%s: field %v, want %s", body, out["field"], field)
		}
	}
	if out := b.call(400, "PATCH", at, `{"prefix":"x"}`); !strings.Contains(out["error"].(string), `"prefix"`) {
		t.Errorf("an unknown field is not named: %v", out)
	}
	if !reflect.DeepEqual(saved.Sources, b.state().Sources) {
		t.Error("a refused change was written")
	}
}

// TestFolderPatchMovesTargets — новый префикс папки ведёт за её серверами правила,
// занятое имя заменяется свободным, остальное не меняется.
func TestFolderPatchMovesTargets(t *testing.T) {
	folder := state.NewFolderSource("Work")
	folder.TagPolicy = &state.TagPolicy{Prefix: "a:", Postfix: "!"}
	folder.Detour = &state.NodeLink{Tag: "hop"}
	folder.Nodes = []state.Node{editServer("DE"), editServer("NL")}
	b := newEditBench(t, func(st *state.State) {
		st.Sources = []state.Source{state.NewServerSource("hop", editServer("hop").Body), state.NewServerSource("b:NL!", editServer("x").Body), folder}
		st.Directions = append(st.Directions, configtypes.Direction{Tag: "alone", Type: "selector", AddOutbounds: []string{"direct-out"},
			Filters: map[string]interface{}{"tag": "/DE!/i"}})
		st.Rules = []state.Rule{editRule("work", "a:DE!", 1000), editRule("rest", "a:NL!", 1001)}
	})
	at := "/state/folders?folder=Work"
	b.call(200, "PATCH", at, `{"tag_prefix":"b:"}`)
	st := b.state()
	got := st.Sources[2]
	if got.TagPolicy.Prefix != "b:" || got.TagPolicy.Postfix != "!" || got.Name != "Work" || got.Detour == nil || len(got.Nodes) != 2 {
		t.Errorf("folder after a new prefix: %+v", got)
	}
	if to := ruleTargetOf(t, st, "work"); to != "b:DE!" {
		t.Errorf("rule leads to %q, want b:DE!", to)
	}
	final, _ := state.NodeLinkFinalTag(got.TagPolicy, got.Nodes[1].Tag)
	if to := ruleTargetOf(t, st, "rest"); final == "b:NL!" || to != final {
		t.Errorf("server with a taken name: tag %q, rule leads to %q", final, to)
	}
	// Папка идёт через Направление, где кроме неё серверов нет, — отказ.
	b.call(422, "PATCH", at, `{"detour":{"tag":"alone"}}`)
	b.call(200, "PATCH", at, `{"name":"Home","detour":null}`)
	b.call(404, "PATCH", at, `{"name":"x"}`)
	if got := b.state().Sources[2]; got.Name != "Home" || got.Detour != nil || got.TagPolicy.Prefix != "b:" {
		t.Errorf("folder after a rename: %+v", got)
	}
	b.call(422, "PATCH", "/state/folders?folder=Home", `{"name":null}`)
}

// TestReorderAndDefaultRoute — порядок источников, узлов папки и Направлений
// меняет только порядок; маршрут по умолчанию — одна из целей окна.
func TestReorderAndDefaultRoute(t *testing.T) {
	folder := state.NewFolderSource("Work")
	folder.Nodes = []state.Node{editServer("DE"), editServer("NL"), editServer("FR")}
	root := state.NewServerSource("root", editServer("root").Body)
	root.ID = "ROOT"
	b := newEditBench(t, func(st *state.State) {
		st.Sources = []state.Source{folder, root}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}, {Tag: "mine", Type: "selector", AddOutbounds: []string{"direct-out"}}}
	})
	before := b.state()
	if out := b.call(200, "POST", "/state/sources/reorder", `{"order":["ROOT","`+folder.ID+`"]}`); out["changed"] != true {
		t.Errorf("sources: %v", out)
	}
	b.call(200, "POST", "/state/folders/reorder?folder=Work", `{"order":["FR","DE","NL"]}`)
	b.call(200, "POST", "/state/directions/reorder", `{"order":["mine","proxy-out"]}`)
	st := b.state()
	want := before.Sources[0].Nodes
	if !reflect.DeepEqual(st.Sources[0], before.Sources[1]) || st.Sources[1].ID != folder.ID ||
		!reflect.DeepEqual(st.Sources[1].Nodes, []state.Node{want[2], want[0], want[1]}) {
		t.Errorf("order of sources: %+v", st.Sources)
	}
	if st.Directions[0].Tag != "mine" || st.Directions[1].Tag != "proxy-out" {
		t.Errorf("order of Directions: %+v", st.Directions)
	}
	for _, body := range []string{`{"order":["ROOT"]}`, `{"order":["ROOT","ROOT"]}`} {
		if out := b.call(422, "POST", "/state/sources/reorder", body); out["field"] != "order" {
			t.Errorf("%s: %v", body, out)
		}
	}

	b.call(200, "PATCH", "/state/route", `{"final":"mine"}`)
	if out := b.call(200, "GET", "/state/route", ""); out["final"] != "mine" {
		t.Errorf("GET /state/route: %v", out)
	}
	b.call(422, "PATCH", "/state/route", `{"final":"DE"}`)
	b.call(200, "PATCH", "/state/route", `{"final":null}`)
	if out := b.call(200, "GET", "/state/route", ""); out["final"] != b.f.td.DefaultFinal {
		t.Errorf("the default route after null: %v, want %q", out["final"], b.f.td.DefaultFinal)
	}
}

// TestSettingsPatchIsAllOrNothing — общие настройки: меняется присланное, отказ
// одному полю не меняет ничего, чужие ключи файла целы.
func TestSettingsPatchIsAllOrNothing(t *testing.T) {
	b := newEditBench(t, func(*state.State) {})
	bin := paths.DataDir(b.f.data).Bin()
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := locale.UpdateSettings(bin, func(s *locale.Settings) { s.SubscriptionUserAgent, s.DebugAPIToken = "Agent/1", "tok" }); err != nil {
		t.Fatal(err)
	}
	b.call(200, "PATCH", "/settings", `{"default_subscription_reload":"4h","default_subscription_max_nodes":50,"subscription_send_hwid":false,"subscription_auto_update_disabled":true}`)
	st := locale.LoadSettings(bin)
	if st.DefaultSubscriptionReload != "4h" || st.DefaultSubscriptionMaxNodes != 50 || st.ShouldSendHWID() || !st.SubscriptionAutoUpdateDisabled ||
		st.SubscriptionUserAgent != "Agent/1" || st.DebugAPIToken != "tok" {
		t.Errorf("settings after the change: %+v", st)
	}
	for body, field := range map[string]string{
		`{"default_subscription_max_nodes":10,"default_subscription_reload":"4x"}`: "default_subscription_reload",
		`{"default_subscription_max_nodes":-1}`:                                    "default_subscription_max_nodes",
		`{"hwid":"short"}`:                                                         "hwid",
		`{"ping_test_url":"abc"}`:                                                  "ping_test_url",
		`{"ping_test_all_concurrency":7}`:                                          "ping_test_all_concurrency",
		`{"autostart":true}`:                                                       "autostart",
	} {
		if out := b.call(422, "PATCH", "/settings", body); out["field"] != field {
			t.Errorf("%s: field %v, want %s", body, out["field"], field)
		}
	}
	if !reflect.DeepEqual(st, locale.LoadSettings(bin)) {
		t.Error("a refused change was written")
	}
	b.call(400, "PATCH", "/settings", `{"debug_api_port":1}`)
}

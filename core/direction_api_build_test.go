package core

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/configurator/autogroupform"
)

// directionFacade — state.json на диске и настоящий шаблон.
type directionFacade struct {
	debugapi.ControllerFacade
	path string
	td   *template.TemplateData
}

func (f *directionFacade) GetLayout() paths.Layout                       { return paths.Layout{} }
func (f *directionFacade) GetConfigPath() string                         { return "" }
func (f *directionFacade) IsRunning() bool                               { return false }
func (f *directionFacade) LoadState() (*state.State, error)              { return state.Load(f.path) }
func (f *directionFacade) LoadTemplate() (*template.TemplateData, error) { return f.td, nil }
func (f *directionFacade) RebuildConfigIfDirty() error                   { return nil }
func (f *directionFacade) NotifyStateChanged(target, machineID string)   {}
func (f *directionFacade) UpdateState(_ bool, mutate func(*state.State) error) error {
	return state.Update(f.path, mutate)
}

// TestDirectionsThroughAPI — Направление, созданное или изменённое Debug API: та же
// запись, что у окна, неприсланное остаётся за шаблоном, правка доходит до
// собранного конфига; за новым именем идут ссылки, отказ ничего не пишет. Тот же
// путь у профиля машины.
func TestDirectionsThroughAPI(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })
	test.NewTempApp(t)

	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	f := &directionFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	data := paths.DataDir(t.TempDir())
	if err := os.MkdirAll(data.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"m1","addr":"127.0.0.1:1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry := services.NewRemoteRegistry(data)
	srv.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: data})
	api := srv.Handler()

	n1000 := 1000
	seed := func(st *state.State) error {
		for _, tag := range []string{"NL 1", "NL 2", "DE 1", "RU 1"} {
			st.Sources = append(st.Sources, state.NewServerSource(tag, json.RawMessage(
				`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)))
		}
		st.Directions = []configtypes.Direction{
			{Tag: "proxy-out", Ref: configtypes.RefTemplate},
			{Tag: "vpn ①", Ref: configtypes.RefTemplate},
		}
		st.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets)), state.Rule{
			Kind: state.RuleKindInline, Name: "plain", Enabled: true, Num: &n1000,
			Body: json.RawMessage(`{"domain_suffix":["a.example"],"outbound":"proxy-out"}`)})
		return nil
	}
	if err := state.UpdateOrCreate(f.path, seed); err != nil {
		t.Fatal(err)
	}
	machinePath := platform.GetWizardStatePathFor(data, constants.ConfigTargetRemote, "m1")
	if err := os.MkdirAll(filepath.Dir(machinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.UpdateOrCreate(machinePath, func(st *state.State) error {
		st.Target, st.TargetPlatform, st.TargetArch = constants.ConfigTargetRemote, "linux", "arm64"
		return seed(st)
	}); err != nil {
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
	record := func(st *state.State, tag string) string {
		t.Helper()
		for i := range st.Directions {
			if st.Directions[i].Tag == tag {
				out, _ := json.Marshal(st.Directions[i])
				return string(out)
			}
		}
		t.Fatalf("no Direction %q in the state", tag)
		return ""
	}
	same := func(what, got, want string) {
		t.Helper()
		var g, w any
		if err := json.Unmarshal([]byte(got), &g); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(want), &w); err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(g)
		b, _ := json.Marshal(w)
		if string(a) != string(b) {
			t.Errorf("%s:\n%s\nwant\n%s", what, a, b)
		}
	}
	// built — собранный конфиг: группы по тегу и цели правил.
	built := func(path string) (groups map[string]string, rules string) {
		t.Helper()
		st := load(path)
		layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
		snap, _, err := buildSnapshotFromState(st, layout, nil, td)
		if err != nil {
			t.Fatal(err)
		}
		res, err := build.Build(stateBuildInputs(st, snap, td, layout.Data))
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Outbounds []map[string]any `json:"outbounds"`
			Route     struct {
				Rules []map[string]any `json:"rules"`
			} `json:"route"`
		}
		if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
			t.Fatal(err)
		}
		groups = map[string]string{}
		for _, o := range cfg.Outbounds {
			if o["type"] == "selector" || o["type"] == "urltest" {
				out, _ := json.Marshal(o)
				groups[o["tag"].(string)] = string(out)
			}
		}
		out, _ := json.Marshal(cfg.Route.Rules)
		return groups, string(out)
	}
	members := func(group string) string {
		var g struct{ Outbounds []string }
		_ = json.Unmarshal([]byte(group), &g)
		return strings.Join(g.Outbounds, ",")
	}

	// ── Направление шаблона: запись — как у окна ───────────────────
	setting := func(name string) autogroupform.VarChoices {
		return autogroupform.VarChoices{Labels: []string{"@" + name}, LabelToValue: map[string]string{"@" + name: "@" + name}}
	}
	// window — запись после Save окна, открытого на Направлении tag.
	window := func(st *state.State, tag string, edit func(form *stateedit.DirectionForm, auto *autogroupform.Form)) string {
		t.Helper()
		for i := range st.Directions {
			if st.Directions[i].Tag != tag {
				continue
			}
			target := build.TargetSpecFromState(st)
			body := build.MergeOutboundUpdates(st.Directions[i], td, target)
			auto := autogroupform.New(autogroupform.Choices{Interval: setting("urltest_interval"), Tolerance: setting("urltest_tolerance"), URL: setting("urltest_url")})
			auto.Content("", "Mode")
			auto.Load(body.Auto)
			form := stateedit.DirectionForm{Tag: tag, Options: body.AddOutbounds}
			form.Filter, form.Invert = configtypes.DirectionFilterTag(body.Filters)
			form.Default, _ = configtypes.DirectionFilterTag(body.PreferredDefault)
			edit(&form, auto)
			if body.Auto != nil {
				form.Auto = auto.Collect()
			}
			d := form.Body(&body)
			build.EditDirection(&d, st.Directions[i], td, target)
			st.Directions[i] = d
		}
		path := filepath.Join(t.TempDir(), "state.json")
		if err := st.Save(path); err != nil {
			t.Fatal(err)
		}
		return record(load(path), tag)
	}

	want := window(load(f.path), "proxy-out", func(form *stateedit.DirectionForm, _ *autogroupform.Form) { form.Filter = "NL|DE" })
	out := call(200, "PATCH", "/state/directions?tag=proxy-out", `{"filters":{"tag":"/NL|DE/i"}}`)
	same("one field of a template Direction", record(load(f.path), "proxy-out"), want)
	same("the patch", record(load(f.path), "proxy-out"), `{"tag":"proxy-out","ref":"#TEMPLATE#","updates":[{"ref":"#USER#","patch":{"filters":{"tag":"/NL|DE/i"}}}]}`)
	view := out["direction"].(map[string]any)
	if fields, _ := json.Marshal(view["changed_fields"]); string(fields) != `["filters"]` || view["source"] != "template" {
		t.Errorf("view after the change: %v", view)
	}
	groups, _ := built(f.path)
	if got := members(groups["proxy-out"]); got != "proxy-out-auto,direct-out,NL 1,NL 2,DE 1" {
		t.Errorf("proxy-out in the config: %s", groups["proxy-out"])
	}
	t.Log(groups["proxy-out"])

	// Прочитанное тело, присланное обратно, ничего не меняет.
	body := call(200, "GET", "/state/directions?tag=proxy-out", "")["body"].(map[string]any)
	echo := map[string]any{}
	for _, name := range stateedit.DirectionPatchFields {
		if v, ok := body[name]; ok && name != "tag" {
			echo[name] = v
		}
	}
	sent, _ := json.Marshal(echo)
	if out := call(200, "PATCH", "/state/directions?tag=proxy-out", string(sent)); out["changed"] != false {
		t.Errorf("the same values changed the Direction: %s → %s", sent, record(load(f.path), "proxy-out"))
	}

	want = window(load(f.path), "proxy-out", func(_ *stateedit.DirectionForm, auto *autogroupform.Form) { auto.ModeSelect.SetSelectedIndex(1) })
	call(200, "PATCH", "/state/directions?tag=proxy-out", `{"auto":{"mode":"balancer"}}`)
	same("mode of auto-select", record(load(f.path), "proxy-out"), want)
	if groups, _ = built(f.path); !strings.Contains(groups["proxy-out-auto"], `"pool":3`) {
		t.Errorf("balancer in the config: %s", groups["proxy-out-auto"])
	}
	call(200, "PATCH", "/state/directions?tag=proxy-out", `{"auto":null,"filters":null,"preferredDefault":{"tag":"/DE/i"}}`)
	same("auto-select off", record(load(f.path), "proxy-out"), `{"tag":"proxy-out","ref":"#TEMPLATE#","updates":[{"ref":"#USER#","patch":{"auto":null,"preferredDefault":{"tag":"/DE/i"}}}]}`)
	if groups, _ = built(f.path); groups["proxy-out-auto"] != "" || !strings.Contains(groups["proxy-out"], `"default":"DE 1"`) || !strings.Contains(groups["proxy-out"], "RU 1") {
		t.Errorf("no auto-select, a default: %v", groups)
	}
	call(200, "PATCH", "/state/directions?tag=proxy-out", `{"reset":true}`)
	same("reset", record(load(f.path), "proxy-out"), `{"tag":"proxy-out","ref":"#TEMPLATE#"}`)

	// ── Своё Направление, здесь и на машине ────────────────────────
	for _, at := range []struct{ prefix, path string }{{"", f.path}, {"/remote/machines/m1", machinePath}} {
		dirs := at.prefix + "/state/directions"
		if out := call(200, "POST", dirs, `{"enabled":true}`); out["direction"].(map[string]any)["tag"] != "vpn-1" {
			t.Errorf("the name of a new Direction: %v", out["direction"])
		}
		same("untouched new Direction", record(load(at.path), "vpn-1"), `{"tag":"vpn-1","type":"selector","prefer_block":true,"options":{"interrupt_exist_connections":true}}`)
		call(200, "POST", dirs, `{"tag":"mine","filters":{"tag":"!/RU/i"},"addOutbounds":["block-out","proxy-out"],"auto":{"mode":"hold","interval":"7m"}}`)
		same("own Direction", record(load(at.path), "mine"), `{"tag":"mine","type":"selector","prefer_block":true,"options":{"interrupt_exist_connections":true},"filters":{"tag":"!/RU/i"},"addOutbounds":["block-out","proxy-out"],"auto":{"mode":"hold","url":"@urltest_url","interval":"7m","tolerance":"@urltest_tolerance"}}`)

		if err := state.Update(at.path, func(st *state.State) error {
			st.Rules = append(st.Rules, state.Rule{Kind: state.RuleKindInline, Name: "to mine", Enabled: true, Num: &n1000,
				Body: json.RawMessage(`{"domain_suffix":["b.example"],"outbound":"mine"}`)})
			st.Sources = append(st.Sources, state.NewChainSource("ch", []state.NodeLink{{Tag: "RU 1"}, {Tag: "mine"}}),
				state.Source{ID: "GRP", Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true, Group: &state.AutoGroup{
					GroupType: "urltest", Members: []state.NodeLink{{Type: configtypes.LinkTypeDirection, Tag: "mine-auto"}}}}})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		out := call(200, "PATCH", dirs+"?tag=mine", `{"tag":"ours","auto":{"interval":null}}`)
		if places, _ := json.Marshal(out["affected"]); !strings.Contains(string(places), `rule \"to mine\"`) || !strings.Contains(string(places), "ch") || !strings.Contains(string(places), "grp") {
			t.Errorf("affected = %s", places)
		}
		st := load(at.path)
		for _, r := range state.RootNameRefs(st) {
			if r.Name == "mine" || r.Name == "mine-auto" {
				t.Errorf("%s: a link still names %q: %+v", at.path, r.Name, r)
			}
		}
		if g := st.Sources[len(st.Sources)-1].Group; g.Members[0].Tag != "ours-auto" || g.Members[0].Type != configtypes.LinkTypeDirection {
			t.Errorf("member of the group after the rename: %+v", g.Members)
		}
		groups, rules := built(at.path)
		if got := members(groups["ours"]); !strings.HasPrefix(got, "ours-auto,") || !strings.Contains(got, "NL 1") || strings.Contains(got, "RU 1") || groups["mine"] != "" {
			t.Errorf("%s: ours in the config: %v", at.path, groups)
		}
		if !strings.Contains(groups["ours-auto"], `"tolerance":false`) || !strings.Contains(rules, `"outbound":"ours"`) {
			t.Errorf("%s: hold %s, rules %s", at.path, groups["ours-auto"], rules)
		}
		call(200, "PATCH", dirs+"?tag=ours", `{"auto":null,"addOutbounds":[],"filters":{"tag":null}}`)
		same("fields cleared", record(load(at.path), "ours"), `{"tag":"ours","type":"selector","prefer_block":true,"options":{"interrupt_exist_connections":true}}`)
		if groups, _ = built(at.path); groups["ours-auto"] != "" || !strings.Contains(groups["ours"], "RU 1") || strings.Contains(groups["ours"], "proxy-out") {
			t.Errorf("%s: cleared in the config: %v", at.path, groups["ours"])
		}
	}

	// ── Отказы ─────────────────────────────────────────────────────
	// После перестановки «ours» предлагает того, кто ниже: прежнее остаётся, а
	// обратная ссылка замкнула бы круг.
	call(200, "PATCH", "/state/directions?tag=ours", `{"addOutbounds":["vpn-1"]}`)
	call(200, "POST", "/state/directions/reorder", `{"order":["proxy-out","vpn ①","ours","vpn-1"]}`)
	before, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	const own, tmpl = "/state/directions?tag=ours", "/state/directions?tag=proxy-out"
	for _, tc := range []struct {
		status             int
		method, path, body string
		field, want        string
	}{
		{422, "PATCH", "/state/directions?tag=vpn-1", `{"addOutbounds":["ours"]}`, "addOutbounds", `"vpn-1" goes through "ours", and "ours" already goes through "vpn-1": this is a circle`},
		{422, "PATCH", tmpl, `{"addOutbounds":["direct-out","vpn ①"]}`, "addOutbounds", `"vpn ①" stands below "proxy-out" in the list of Directions`},
		{422, "PATCH", own, `{"addOutbounds":["NL 1"]}`, "addOutbounds", `node "NL 1" cannot be added to a Direction directly — use a filter: send filters`},
		{422, "PATCH", own, `{"addOutbounds":["ghost"]}`, "addOutbounds", `option "ghost" not found: take names of`},
		{422, "PATCH", own, `{"tag":"proxy-out-auto"}`, "tag", `tag "proxy-out-auto" belongs to the auto-select of Direction "proxy-out"`},
		{422, "POST", "/state/directions", `{"tag":"DE 1"}`, "tag", `tag "DE 1" is already taken`},
		{422, "POST", "/state/directions", `{"tag":" "}`, "tag", "a Direction needs a name"},
		{422, "PATCH", tmpl, `{"tag":"main"}`, "tag", `"proxy-out" comes from the template, its name cannot be changed`},
		{422, "PATCH", own, `{"filters":{"tag":"/(NL/i"}}`, "filters.tag", `filters.tag: "/(NL/i" is not a valid regular expression`},
		{422, "PATCH", own, `{"filters":{"tag":"/NL"}}`, "filters.tag", `filters.tag: "/NL" starts with / and must end with /i`},
		{422, "PATCH", own, `{"filters":{"country":"NL"}}`, "filters.country", "filters.country: there is no such property of a server"},
		{422, "PATCH", own, `{"auto":{"mode":"random"}}`, "auto.mode", "auto.mode must be fastest, balancer, hold or failover"},
		{422, "PATCH", own, `{"auto":{"pool":2}}`, "auto.pool", "auto.pool works only in mode balancer"},
		{422, "PATCH", own, `{"type":"direct"}`, "type", "type must be selector or urltest"},
		{422, "PATCH", own, `{"reset":true}`, "reset", `"ours" is a Direction of your own`},
		{409, "PATCH", tmpl, `{"enabled":false}`, "", `"proxy-out" is the main direction: it cannot be switched off`},
		{400, "PATCH", own, `{"node_filter":"NL"}`, "", `unknown field "node_filter"`},
		{400, "PATCH", own, `{"auto":{"timeout":"1s"}}`, "", `invalid body: auto: json: unknown field "timeout"`},
		{400, "PATCH", own, `{}`, "", "nothing to change"},
		{404, "PATCH", "/state/directions?tag=nope", `{"comment":"x"}`, "", `direction "nope": not found`},
	} {
		out := call(tc.status, tc.method, tc.path, tc.body)
		field, _ := out["field"].(string)
		if msg, _ := out["error"].(string); !strings.HasPrefix(msg, tc.want) || field != tc.field {
			t.Errorf("%s %s %s: field %q, %q; want %q, %q", tc.method, tc.path, tc.body, field, msg, tc.field, tc.want)
		}
	}
	// Окно отказывает в негодном выражении тем же текстом; годное и литерал проходит.
	bad := stateedit.DirectionForm{Tag: "ours", Filter: "(NL"}.Body(nil)
	if got := stateedit.BadPatternText(&bad, nil); got != `Node filter: "(NL" is not a valid regular expression. Nothing was changed` {
		t.Errorf("refusal of the window: %q", got)
	}
	good := stateedit.DirectionForm{Tag: "ours", Filter: "NL|DE", Default: "NL"}.Body(nil)
	if got := stateedit.BadPatternText(&good, nil); got != "" {
		t.Errorf("a valid expression is refused: %q", got)
	}
	// Прежнее выражение другой правке не мешает, новое негодное — отказ.
	kept := stateedit.DirectionForm{Tag: "ours", Filter: "(NL", Invert: true, Options: []string{"direct-out"}}.Body(&bad)
	if got := stateedit.BadPatternText(&kept, &bad); got != "" {
		t.Errorf("the expression that was there is refused: %q", got)
	}
	other := stateedit.DirectionForm{Tag: "ours", Filter: "(DE"}.Body(&bad)
	if got := stateedit.BadPatternText(&other, &bad); got == "" {
		t.Error("a new wrong expression is saved")
	}
	if after, err := os.ReadFile(f.path); err != nil || string(after) != string(before) {
		t.Errorf("state.json changed by a refused edit (%v)", err)
	}
}

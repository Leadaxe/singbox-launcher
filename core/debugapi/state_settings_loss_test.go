package debugapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// shippedAPI — API над настоящими state.json и шаблоном.
func shippedAPI(t *testing.T) (*fileFacade, *Server) {
	t.Helper()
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
	return ff, srv
}

// serve — один вызов API; out — nil или куда разобрать ответ.
func serve(t *testing.T, api http.Handler, method, path, body string, out any) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	raw := rec.Body.String()
	if out != nil {
		if err := json.Unmarshal([]byte(raw), out); err != nil {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, raw)
		}
	}
	return rec.Code, raw
}

// TestStateDNSPatchReachesConfig — final, strategy и default_domain_resolver из
// PATCH /state/dns доходят до конфига и у состояния, которое сохранил
// Конфигуратор: там выбор лежит переменными. GET отвечает тем же, что в конфиге.
func TestStateDNSPatchReachesConfig(t *testing.T) {
	ff, srv := shippedAPI(t)
	api := srv.Handler()
	td := ff.templateValue

	if err := state.UpdateOrCreate(ff.path, func(st *state.State) error {
		for name, value := range map[string]string{
			"dns_final": "one", "dns_strategy": "ipv4_only", "dns_default_domain_resolver": "one", "tun_mtu": "1400",
			"route_final": "direct-out", // Направлений в состоянии нет
		} {
			st.Vars = append(st.Vars, state.SettingVar{Name: name, Value: value})
		}
		for tag, ip := range map[string]string{"one": "1.1.1.1", "two": "8.8.8.8"} {
			st.DNS.Servers = append(st.DNS.Servers, state.DNSServer{Kind: state.DNSServerKindUser, Tag: tag, Enabled: true,
				Body: map[string]interface{}{"type": "udp", "server": ip}})
		}
		state.ApplyRecordVars(st, srv.recordVarDeclsFor(st))
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	type scalars struct{ Final, Strategy, Resolver string }
	inConfig := func() scalars {
		t.Helper()
		st, err := state.Load(ff.path)
		if err != nil {
			t.Fatal(err)
		}
		state.PromoteDNSScalars(st) // как сборка: core.stateBuildInputs
		vars := map[string]string{}
		for _, v := range st.Vars {
			vars[v.Name] = v.Value
		}
		final, ok := vars["dns_final"]
		if !ok {
			final = template.VarValuesFor(td.Vars, vars, td.RawTemplate, build.TargetSpecFromState(st))["dns_final"]
		}
		res, err := build.Build(build.Inputs{Template: td, Target: build.TargetSpecFromState(st), Vars: vars,
			DNSFinal: final, DNSStrategy: vars["dns_strategy"],
			Rules: st.Rules, DNS: st.DNS, DataDir: paths.DataDir(t.TempDir())})
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			DNS   struct{ Final, Strategy string }
			Route struct {
				Resolver json.RawMessage `json:"default_domain_resolver"`
			}
		}
		if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
			t.Fatal(err)
		}
		out := scalars{Final: cfg.DNS.Final, Strategy: cfg.DNS.Strategy}
		var obj struct{ Server string }
		if json.Unmarshal(cfg.Route.Resolver, &out.Resolver) != nil && json.Unmarshal(cfg.Route.Resolver, &obj) == nil {
			out.Resolver = obj.Server
		}
		return out
	}
	section := func() map[string]any {
		t.Helper()
		var got map[string]any
		if status, raw := serve(t, api, "GET", "/state/dns", "", &got); status != 200 {
			t.Fatalf("GET /state/dns: %d %s", status, raw)
		}
		return got
	}
	check := func(step string, want scalars) {
		t.Helper()
		if got := inConfig(); got != want {
			t.Errorf("%s: config has %+v, want %+v", step, got, want)
		}
		got := section()
		text := func(key string) string { v, _ := got[key].(string); return v }
		if shown := (scalars{text("final"), text("strategy"), text("default_domain_resolver")}); shown != want {
			t.Errorf("%s: GET shows %+v, want %+v", step, shown, want)
		}
	}
	patch := func(change map[string]any) {
		t.Helper()
		body := section()
		if body["rules"] == nil {
			body["rules"] = []any{}
		}
		for k, v := range change {
			if body[k] = v; v == nil {
				delete(body, k)
			}
		}
		raw, _ := json.Marshal(body)
		if status, answer := serve(t, api, "PATCH", "/state/dns", string(raw), nil); status != 200 {
			t.Fatalf("PATCH /state/dns %v: %d %s", change, status, answer)
		}
	}

	check("saved by the window", scalars{"one", "ipv4_only", "one"})
	patch(map[string]any{"final": "two", "strategy": "prefer_ipv6", "default_domain_resolver": "two"})
	check("patched", scalars{"two", "prefer_ipv6", "two"})
	// Не присланное остаётся.
	patch(map[string]any{"final": "one", "strategy": nil, "default_domain_resolver": nil})
	check("only final", scalars{"one", "prefer_ipv6", "two"})
	// Пустое — выбор снят.
	defaults := template.VarValuesFor(td.Vars, nil, td.RawTemplate, template.LocalTarget())
	patch(map[string]any{"final": "", "strategy": "", "default_domain_resolver": ""})
	check("cleared", scalars{defaults["dns_final"], "", defaults["dns_default_domain_resolver"]})

	st, err := state.Load(ff.path)
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, v := range st.Vars {
		kept = kept || v == state.SettingVar{Name: "tun_mtu", Value: "1400"}
	}
	if !kept {
		t.Error("PATCH /state/dns lost a variable of another setting")
	}
}

// TestDNSSectionSentBackAsRead — прочитанный раздел DNS принимается обратно и
// ничего не меняет, пустой тоже; незнакомое поле — отказ с именем, без записи.
func TestDNSSectionSentBackAsRead(t *testing.T) {
	ff, srv := shippedAPI(t)
	api := srv.Handler()
	section := func() string {
		t.Helper()
		status, raw := serve(t, api, "GET", "/state/dns", "", nil)
		if status != 200 {
			t.Fatalf("GET /state/dns: %d %s", status, raw)
		}
		return raw
	}
	stored := func() state.DNSOptions {
		t.Helper()
		st, err := state.Load(ff.path)
		if err != nil {
			t.Fatal(err)
		}
		return st.DNS
	}
	back := func() {
		t.Helper()
		read := section()
		if status, answer := serve(t, api, "PATCH", "/state/dns", read, nil); status != 200 {
			t.Fatalf("the section sent back as read: %d %s\n%s", status, answer, read)
		}
	}
	// Первое сохранение заводит серверы шаблона, поэтому сверяется второе.
	if err := state.UpdateOrCreate(ff.path, func(*state.State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	back()
	const removed = "google_doh"
	if err := state.Update(ff.path, func(st *state.State) error {
		kept := []state.DNSServer{{Kind: state.DNSServerKindUser, Tag: "mine", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "192.0.2.53"}}}
		for _, srv := range st.DNS.Servers {
			if srv.Tag != removed {
				kept = append(kept, srv)
			}
		}
		st.DNS.Servers = kept
		st.DNS.Rules = []state.DNSRule{{Kind: state.DNSRuleKindUser, ID: "R1", Name: "lan", Enabled: true,
			Body: map[string]interface{}{"domain_suffix": []interface{}{"lan"}, "server": "mine"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	was := stored()
	back()
	if now := stored(); !reflect.DeepEqual(was, now) {
		t.Errorf("sent back as read, the section changed:\nwas %+v\nnow %+v", was, now)
	}
	if len(was.TemplateCatalog) == 0 || strings.Contains(fmt.Sprint(was.Servers), removed+" ") {
		t.Errorf("the test needs a catalog and a removed template server: %+v", was)
	}
	read, before := section(), stored()
	for body, name := range map[string]string{
		`{"servers":[],"rules":[],"fnal":"mine"}`:                                    "fnal",
		`{"servers":[],"rules":[],"Final":"mine"}`:                                   "Final",
		`{"servers":[{"kind":"user","tag":"a","body":{},"enabld":true}],"rules":[]}`: "enabld",
	} {
		if status, answer := serve(t, api, "PATCH", "/state/dns", body, nil); status != 400 || !strings.Contains(answer, "unknown field") || !strings.Contains(answer, name) {
			t.Errorf("%s: %d %s, want 400 with %s", body, status, answer, name)
		}
	}
	if section() != read || !reflect.DeepEqual(before, stored()) {
		t.Error("a refused change was written")
	}
}

// TestBackupImportHelpExampleKeepsSettings — пример из справки импорта можно
// отправить как есть: настройки подписок и папок, которые он называет, не
// теряются.
func TestBackupImportHelpExampleKeepsSettings(t *testing.T) {
	ff, srv := shippedAPI(t)
	var example json.RawMessage
	for _, r := range srv.HelpRoutes() {
		if r.Method == "POST" && r.Path == "/backup/import" {
			var body struct{ Example json.RawMessage }
			if err := json.Unmarshal(r.Body, &body); err != nil {
				t.Fatal(err)
			}
			example = body.Example
		}
	}
	var file struct {
		Sources []struct{ Kind, Name, URL string }
	}
	if err := json.Unmarshal(example, &file); err != nil {
		t.Fatalf("example of POST /backup/import: %v", err)
	}
	// У человека уже есть всё, что называет пример, и ещё одна подписка с папкой.
	sources := []state.Source{state.NewSubscriptionSource("Mine", "https://mine.example/sub"), state.NewFolderSource("Home")}
	for _, s := range file.Sources {
		switch state.SourceKind(s.Kind) {
		case state.SourceKindSubscription:
			sources = append(sources, state.NewSubscriptionSource(s.Name, s.URL))
		case state.SourceKindFolder:
			sources = append(sources, state.NewFolderSource(s.Name))
		}
	}
	for i := range sources {
		sources[i].TagPolicy = &state.TagPolicy{Prefix: "p:", Postfix: ":q"}
		if sources[i].Kind == state.SourceKindSubscription {
			sources[i].Update = &state.UpdateSpec{IntervalHours: 7}
		}
	}
	if err := state.UpdateOrCreate(ff.path, func(st *state.State) error { st.Sources = sources; return nil }); err != nil {
		t.Fatal(err)
	}
	before, err := state.Load(ff.path)
	if err != nil {
		t.Fatal(err)
	}
	if status, raw := serve(t, srv.Handler(), "POST", "/backup/import", string(example), nil); status != 200 {
		t.Fatalf("import: %d %s", status, raw)
	}
	after, err := state.Load(ff.path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Sources, after.Sources) {
		t.Errorf("the example of the help changed sources:\nbefore %+v\nafter  %+v", before.Sources, after.Sources)
	}
}

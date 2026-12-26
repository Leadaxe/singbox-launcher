package core_test

import (
	"encoding/json"
	"net/http"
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
	"singbox-launcher/internal/paths"
	"singbox-launcher/ui/configurator/business"
)

type buildFacade struct {
	debugapi.ControllerFacade
	path string
	td   *template.TemplateData
}

func (f *buildFacade) GetLayout() paths.Layout                       { return paths.Layout{} }
func (f *buildFacade) GetConfigPath() string                         { return "" }
func (f *buildFacade) LoadState() (*state.State, error)              { return state.Load(f.path) }
func (f *buildFacade) LoadTemplate() (*template.TemplateData, error) { return f.td, nil }
func (f *buildFacade) RebuildConfigIfDirty() error                   { return nil }
func (f *buildFacade) NotifyStateChanged(string, string)             {}
func (f *buildFacade) UpdateState(_ bool, mutate func(*state.State) error) error {
	return state.Update(f.path, mutate)
}

type builtConfig struct {
	Outbounds []map[string]any `json:"outbounds"`
	Endpoints []map[string]any `json:"endpoints"`
	Route     struct {
		Final string           `json:"final"`
		Rules []map[string]any `json:"rules"`
	} `json:"route"`
}

func (c builtConfig) tags() string {
	var out []string
	for _, o := range c.Outbounds {
		tag, _ := o["tag"].(string)
		out = append(out, tag)
	}
	return strings.Join(out, " ")
}

func (c builtConfig) get(tag string) map[string]any {
	for _, o := range append(append([]map[string]any{}, c.Outbounds...), c.Endpoints...) {
		if o["tag"] == tag {
			return o
		}
	}
	return nil
}

// ruleTo — куда ведёт правило маршрута с этим доменом.
func (c builtConfig) ruleTo(domain string) any {
	for _, r := range c.Route.Rules {
		if raw, _ := json.Marshal(r["domain_suffix"]); strings.Contains(string(raw), `"`+domain+`"`) {
			return r["outbound"]
		}
	}
	return nil
}

func (c builtConfig) rulesText() string {
	raw, _ := json.Marshal(c.Route.Rules)
	return string(raw)
}

// TestAPIEditsReachConfig — каждая правка источников, порядка, маршрута и
// настроек серверов через Debug API доходит от вызова до собранного конфига.
func TestAPIEditsReachConfig(t *testing.T) {
	prev := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prev })
	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	f := &buildFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableStateEdits(func() debugapi.StateEdits {
		return debugapi.StateEdits{Container: business.PatchContainerInState, FinalTargets: business.FinalTargetsInState}
	})
	api := srv.Handler()

	server := func(tag, body string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(body)}
	}
	socks := func(tag, ip string) state.Node {
		return server(tag, `{"type":"socks","server":"`+ip+`","server_port":1080}`)
	}
	rule := func(num int, domain, to string) state.Rule {
		return state.Rule{Kind: state.RuleKindInline, Name: domain, Enabled: true, Num: &num,
			Body: json.RawMessage(`{"domain_suffix":["` + domain + `"],"outbound":"` + to + `"}`)}
	}
	sub := state.NewSubscriptionSource("Provider", "https://sub.example/a")
	sub.Nodes = []state.Node{socks("s1", "192.0.2.1"), socks("s2", "192.0.2.2")}
	sub.Replace = &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "Group"}
	work := state.NewFolderSource("Work")
	work.Nodes = []state.Node{socks("w1", "192.0.2.3"), socks("w2", "192.0.2.4"),
		server("wg", `{"type":"wireguard","address":["10.0.0.2/32"],"private_key":"YNXtAzepDqRv9H52osJVDQnznT5AM11eCK3ESpwSt04=","peers":[{"address":"192.0.2.9","port":51820,"public_key":"Z1XXLsKYkYxuiYjJIkRvtIKFepCYHTgON+GwPq7SOV4=","allowed_ips":["10.0.0.0/24"]}]}`),
		server("ts", `{"type":"tailscale","hostname":"mac"}`),
		server("oc", `{"type":"openconnect","server":"vpn.example","server_port":443,"username":"u","password":"p","tls":{"enabled":true}}`)}
	hop := state.NewServerSource("hop", socks("hop", "192.0.2.5").Body)
	hop.ID = "HOP"
	if err := state.UpdateOrCreate(f.path, func(st *state.State) error {
		st.Sources = []state.Source{sub, work, hop}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}, {Tag: "mine", Type: "selector", AddOutbounds: []string{"Group", "direct-out"}}}
		st.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
		num := 900
		st.Rules = append(st.Rules, state.Rule{Kind: state.RuleKindPreset, Ref: "tunnel-ingress", Enabled: true, Num: &num},
			rule(1000, "group.example", "Group"), rule(1001, "work.example", "w1"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	call := func(method, path, body string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
		}
		return out
	}
	built := func() builtConfig {
		t.Helper()
		var cfg builtConfig
		if err := json.Unmarshal(core.BuildSavedState(t, f.path, td), &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	want := func(what string, got, expect any) {
		t.Helper()
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(expect)
		if string(g) != string(w) {
			t.Errorf("%s: %s, want %s", what, g, w)
		}
	}

	// Подписка: имена, группа со ссылками, detour.
	call("PATCH", "/state/subscriptions?subscription=Provider", `{"tag_prefix":"P-","tag_postfix":"+","replace":{"tag":"Team"},"detour":{"tag":"hop"}}`)
	cfg := built()
	if cfg.get("P-s1+") == nil || cfg.get("s1") != nil {
		t.Fatalf("prefix and postfix of the subscription: %s", cfg.tags())
	}
	want("detour of the subscription", cfg.get("P-s1+")["detour"], "hop")
	want("rule after the group was renamed", cfg.ruleTo("group.example"), "Team")
	if cfg.get("Team") == nil || cfg.get("Group") != nil {
		t.Errorf("group: %s", cfg.tags())
	}
	call("PATCH", "/state/subscriptions?subscription=Provider", `{"detour":null}`)

	// Detour узла подписки.
	call("PATCH", "/state/servers?tag=s2&folder=Provider", `{"detour":{"tag":"hop"}}`)
	cfg = built()
	want("detour of a subscription node", cfg.get("P-s2+")["detour"], "hop")
	want("its neighbour", cfg.get("P-s1+")["detour"], nil)

	// Папка: префикс ведёт правило за сервером.
	call("PATCH", "/state/folders?folder=Work", `{"tag_prefix":"W-"}`)
	want("rule after the prefix of the folder", built().ruleTo("work.example"), "W-w1")

	// Порядок источников и узлов папки — порядок серверов конфига.
	before := func(tags, first, second string) bool {
		a, b := strings.Index(" "+tags+" ", " "+first+" "), strings.Index(" "+tags+" ", " "+second+" ")
		return a >= 0 && b >= 0 && a < b
	}
	if tags := built().tags(); !before(tags, "P-s1+", "W-w1") || !before(tags, "W-w1", "W-w2") {
		t.Fatalf("order at the start: %s", tags)
	}
	call("POST", "/state/sources/reorder", `{"order":["`+work.ID+`","HOP","`+sub.ID+`"]}`)
	call("POST", "/state/folders/reorder?folder=Work", `{"order":["w2","w1","wg","ts","oc"]}`)
	if tags := built().tags(); !before(tags, "W-w1", "P-s1+") || !before(tags, "W-w2", "W-w1") {
		t.Errorf("order after: %s", tags)
	}

	// Маршрут по умолчанию и Направления.
	call("PATCH", "/state/route", `{"final":"mine"}`)
	want("route.final", built().Route.Final, "mine")
	call("PATCH", "/state/route", `{"final":null}`)
	want("route.final after null", built().Route.Final, td.DefaultFinal)
	// Импорт одних настроек: ответ их считает, непереносимую — нет.
	applied, _ := call("POST", "/backup/import", `{"lx_backup":4,"vars":{"tun_mtu":"1380","log_level":"trace","bind_interface":"en7"},"route":{"final":"mine"}}`)["applied"].(map[string]any)
	want("settings written by an import", applied["vars"], 3)
	want("route.final after an import", built().Route.Final, "mine")
	call("PATCH", "/state/route", `{"final":null}`)
	restored, _ := call("POST", "/state/directions/restore", "")["restored"].([]any)
	cfg = built()
	for _, tag := range restored {
		if cfg.get(tag.(string)) == nil {
			t.Errorf("restored Direction %v is not in the config: %s", tag, cfg.tags())
		}
	}
	if len(restored) == 0 {
		t.Error("the template has more Directions than the state, nothing was restored")
	}

	// Настройки серверов — в обе стороны.
	plain := built().rulesText()
	for _, flag := range []string{"allow_local", "allow_lan", "allow_gateway"} {
		call("PATCH", "/state/servers?tag=wg&folder=Work", `{"`+flag+`":true}`)
		if on := built().rulesText(); on == plain {
			t.Errorf("%s on: the rules of the config did not change", flag)
		}
		call("PATCH", "/state/servers?tag=wg&folder=Work", `{"`+flag+`":null}`)
		if off := built().rulesText(); off != plain {
			t.Errorf("%s off: the rules of the config did not come back", flag)
		}
	}
	call("PATCH", "/state/servers?tag=ts&folder=Work", `{"exit_node":"100.64.0.7","taildrop_double_copy":{"peer_id":"n1"},"disable_taildrop_commands":true}`)
	want("exit node", built().get("W-ts")["exit_node"], "100.64.0.7")
	call("PATCH", "/state/servers?tag=ts&folder=Work", `{"exit_node":null,"taildrop_double_copy":null,"disable_taildrop_commands":false}`)
	want("exit node after null", built().get("W-ts")["exit_node"], nil)
	const pin = "pin-sha256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	call("PATCH", "/state/servers/certificate?tag=oc&folder=Work", `{"pin":"`+pin+`"}`)
	if oc := built().get("W-oc"); oc == nil {
		t.Errorf("no OpenConnect server in the config: %s", built().tags())
	} else if tls, _ := oc["tls"].(map[string]any); tls == nil {
		t.Errorf("OpenConnect server without tls: %v", oc)
	} else {
		want("pinned certificate", tls["peer_fingerprint"], []string{pin})
	}
}

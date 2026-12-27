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
	"singbox-launcher/ui/configurator/business"
)

// Группа папки или подписки — цель правила и DNS-сервера (SPEC 205 §14): во всех
// трёх режимах правило доходит до конфига, а когда группу снимают или источник
// удаляют, цели переходят на замену.
func TestFoldGroupIsATarget(t *testing.T) {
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
	socks := func(tag, ip string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true,
			Body: json.RawMessage(`{"type":"socks","server":"` + ip + `","server_port":1080}`)}
	}

	type api struct {
		call  func(method, path, body string, code int) map[string]any
		built func() builtConfig
		path  string
	}
	start := func(t *testing.T, mode string) api {
		t.Helper()
		f := &buildFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
		srv, err := debugapi.NewServer(f)
		if err != nil {
			t.Fatal(err)
		}
		srv.EnableStateEdits(func() debugapi.StateEdits {
			return debugapi.StateEdits{Container: business.PatchContainerInState, FinalTargets: business.FinalTargetsInState}
		})
		if err := state.UpdateOrCreate(f.path, func(st *state.State) error {
			warp := state.NewFolderSource("WARP")
			warp.Nodes = []state.Node{socks("w1", "192.0.2.1"), socks("w2", "192.0.2.2")}
			warp.Replace = &state.FolderReplace{Mode: mode, Tag: "WARP"}
			if mode != state.FolderReplaceManual {
				warp.Replace.Strategy = &state.AutoStrategy{}
			}
			sub := state.NewSubscriptionSource("Provider", "https://sub.example/a")
			sub.Nodes = []state.Node{socks("s1", "192.0.2.3")}
			sub.Replace = &state.FolderReplace{Mode: mode, Tag: "Team"}
			st.Sources = []state.Source{warp, sub}
			st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}, {Tag: "mine", Type: "selector", AddOutbounds: []string{"direct-out"}}}
			st.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return api{path: f.path,
			call: func(method, path, body string, code int) map[string]any {
				t.Helper()
				rec := httptest.NewRecorder()
				srv.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
				var out map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != code {
					t.Fatalf("%s %s %s: %d, want %d: %s", method, path, body, rec.Code, code, rec.Body)
				}
				return out
			},
			built: func() builtConfig {
				t.Helper()
				var cfg builtConfig
				if err := json.Unmarshal(core.BuildSavedState(t, f.path, td), &cfg); err != nil {
					t.Fatal(err)
				}
				return cfg
			}}
	}
	addRule := func(a api, domain, to string) {
		a.call("POST", "/state/rules", `{"kind":"inline","name":"`+domain+`","body":{"domain_suffix":["`+domain+`"],"outbound":"`+to+`"}}`, http.StatusOK)
	}
	dnsDetour := func(a api) any {
		st, err := state.Load(a.path)
		if err != nil {
			t.Fatal(err)
		}
		for _, srv := range st.DNS.Servers {
			if srv.Tag == "corp" {
				return srv.Body["detour"]
			}
		}
		return "no server"
	}

	for _, mode := range []string{state.FolderReplaceManual, state.FolderReplaceAuto, state.FolderReplaceBoth} {
		t.Run(mode, func(t *testing.T) {
			a := start(t, mode)
			addRule(a, "warp.example", "WARP")
			addRule(a, "team.example", "Team")
			addRule(a, "one.example", "w1")
			a.call("POST", "/state/dns/servers", `{"tag":"corp","body":{"type":"udp","server":"1.1.1.1","detour":"WARP"}}`, http.StatusOK)
			cfg := a.built()
			if cfg.ruleTo("warp.example") != "WARP" || cfg.ruleTo("team.example") != "Team" || cfg.get("WARP") == nil || cfg.get("Team") == nil {
				t.Fatalf("rules lead to %v and %v; config: %s", cfg.ruleTo("warp.example"), cfg.ruleTo("team.example"), cfg.tags())
			}

			// Помощница видит группу; новая из той же папки создаётся, и ответ называет
			// готовую.
			listed, _ := json.Marshal(a.call("GET", "/state/groups", "", http.StatusOK)["groups"])
			for _, part := range []string{`"tag":"WARP"`, `"tag":"Team"`, `"mode":"` + mode + `"`, `"servers":2`} {
				if !strings.Contains(string(listed), part) {
					t.Errorf("GET /state/groups has no %s: %s", part, listed)
				}
			}
			folders := a.call("GET", "/state/folders", "", http.StatusOK)["folders"].([]any)
			id := folders[0].(map[string]any)["id"].(string)
			second := a.call("POST", "/state/groups", `{"tag":"Auto WARP","members":[{"type":"folder","folder_id":"`+id+`"}]}`, http.StatusOK)
			if note, _ := second["note"].(string); !strings.Contains(note, `"WARP"`) {
				t.Errorf("the ready group is not named: %v", second)
			}
			a.call("DELETE", "/state/groups?tag=WARP", "", http.StatusConflict)

			// Замену ставить некуда — менять нечего.
			a.call("PATCH", "/state/folders?folder=WARP&target=mine", `{"tag_prefix":"W-"}`, http.StatusUnprocessableEntity)
			// Снятая группа отдаёт цели замене, сервер папки остаётся целью.
			out := a.call("PATCH", "/state/folders?folder=WARP&target=mine", `{"replace":null}`, http.StatusOK)
			if out["moved"] == nil {
				t.Errorf("moved is not named: %v", out)
			}
			cfg = a.built()
			if cfg.ruleTo("warp.example") != "mine" || cfg.ruleTo("one.example") != "w1" || dnsDetour(a) != "mine" {
				t.Errorf("after replace was taken away: %v, %v, dns %v", cfg.ruleTo("warp.example"), cfg.ruleTo("one.example"), dnsDetour(a))
			}
			// Удалённая подписка — тоже; без target — основное Направление.
			a.call("DELETE", "/state/subscriptions?subscription=Provider", "", http.StatusOK)
			if to := a.built().ruleTo("team.example"); to != "proxy-out" {
				t.Errorf("after the subscription was deleted the rule leads to %v", to)
			}
		})
	}
}

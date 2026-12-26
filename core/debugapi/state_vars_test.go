package debugapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/build"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestStateVarsReadAndChange — поля вкладок Settings, Target и DNS через API:
// сохраняется то же, что в окне, с этим собирается конфиг, отказ не пишет ничего;
// у этого компьютера и у профиля машины.
func TestStateVarsReadAndChange(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	// Каскад on_change: сейчас в шаблоне его нет ни у одной переменной.
	for i := range td.Vars {
		if td.Vars[i].Name == "ipv6_enabled" {
			td.Vars[i].OnChange = map[string]json.RawMessage{"set": json.RawMessage(
				`{"@dns_strategy": {"#if": {"and": ["@ipv6_enabled"], "value": "prefer_ipv6", "else": "ipv4_only"}}}`)}
		}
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

	server := func(tag string, on bool) state.Source {
		s := state.NewServerSource(tag, json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`))
		s.Enabled = on
		return s
	}
	seed := func(target, platform string) func(st *state.State) error {
		return func(st *state.State) error {
			st.Target, st.TargetPlatform = target, platform
			st.Sources = []state.Source{server("NL", true), server("off", false)}
			// Узлов у сборки в этом тесте нет: трафик без правила — напрямую.
			st.Vars = []state.SettingVar{{Name: "route_final", Value: "direct-out"}}
			return nil
		}
	}
	if err := state.UpdateOrCreate(ff.path, seed("", "")); err != nil {
		t.Fatal(err)
	}
	machinePath := srv.machineStatePath("m1")
	if err := os.MkdirAll(filepath.Dir(machinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.UpdateOrCreate(machinePath, seed("remote", "linux")); err != nil {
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
	names := func(list any) (out []string) {
		items, _ := list.([]any)
		for _, x := range items {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m["name"].(string)+"="+m["effective"].(string))
			} else {
				out = append(out, x.(string))
			}
		}
		return out
	}
	same := func(what string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}
	// config — секции конфига, собранного из файла состояния.
	config := func(file string) (cfg map[string]any, tun, proxy map[string]any) {
		t.Helper()
		st, err := state.Load(file)
		if err != nil {
			t.Fatal(err)
		}
		vars := map[string]string{}
		for _, v := range st.Vars {
			vars[v.Name] = v.Value
		}
		scalars := stateedit.DNSScalars(st, td)
		res, err := build.Build(build.Inputs{
			Template: td, Target: build.TargetSpecFromState(st), Vars: vars, Nodes: &build.ParsedCache{},
			Rules: st.Rules, DNS: st.DNS, DNSFinal: scalars.Final, DNSStrategy: scalars.Strategy,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(jsonc.ToJSON(res.ConfigJSON), &cfg); err != nil {
			t.Fatal(err)
		}
		for _, in := range cfg["inbounds"].([]any) {
			switch m := in.(map[string]any); m["type"] {
			case "tun":
				tun = m
			case "mixed":
				proxy = m
			}
		}
		return cfg, tun, proxy
	}

	for _, side := range []struct{ prefix, file, tab string }{
		{"", ff.path, "Settings"}, {"/remote/machines/m1", machinePath, "Target"},
	} {
		url := side.prefix + "/state/vars"
		one := func(name string) map[string]any {
			t.Helper()
			return call(200, "GET", url+"?name="+name, "")["var"].(map[string]any)
		}
		machine := side.prefix != ""

		// Прочитать.
		tabs := map[string]any{}
		for _, x := range call(200, "GET", url, "")["vars"].([]any) {
			v := x.(map[string]any)
			tabs[v["name"].(string)] = v["tab"]
			if v["visible"] == true && v["enabled"] == false && v["why"] == nil {
				t.Errorf("%s: %v is not available and says no reason", side.prefix, v["name"])
			}
		}
		same("tab of gateway_mode", tabs["gateway_mode"], side.tab)
		same("tab of dns_cache_capacity", tabs["dns_cache_capacity"], "DNS")
		same("tab of route_final", tabs["route_final"], nil)
		if v := one("tun_mtu"); v["value"] != nil || v["effective"] != "9000" || v["default"] != "9000" || v["title"] != "TUN MTU" || v["section"] != "TUN" {
			t.Errorf("tun_mtu: %v", v)
		}
		same("clash_api is there", one("clash_api")["visible"], !machine)

		// Несколько сразу; адрес прослушивания следует за Gateway mode.
		out := call(200, "PATCH", url, `{"vars":{"tun_mtu":"1400","strict_route":"true","tun_stack":"gvisor","enable_proxy_in":"true",
			"proxy_in_listen_port":"7899","proxy_in_auth_enabled":"true","proxy_in_username":"me","gateway_mode":"true",
			"dns_final":"local_dns_resolver","dns_cache_capacity":"2048","srs_download_detour":"NL"}}`)
		same("changed", out["changed"], true)
		same("config_rebuilt", out["config_rebuilt"], !machine)
		also := strings.Join(names(out["also_changed"]), " ")
		if !strings.Contains(also, "proxy_in_listen=0.0.0.0") || !strings.Contains(also, "proxy_in_password=") {
			t.Errorf("also_changed: %s", also)
		}
		password := one("proxy_in_password")["value"]
		if p, _ := password.(string); len(p) < 16 {
			t.Errorf("proxy_in_password was not generated: %v", password)
		}
		cfg, tun, proxy := config(side.file)
		if tun["mtu"] != 1400.0 || tun["strict_route"] != true || tun["stack"] != "gvisor" {
			t.Errorf("%s: tun of the config: %v", side.prefix, tun)
		}
		users, _ := proxy["users"].([]any)
		if proxy["listen_port"] != 7899.0 || proxy["listen"] != "0.0.0.0" || len(users) != 1 || users[0].(map[string]any)["password"] != password {
			t.Errorf("%s: proxy-in of the config: %v", side.prefix, proxy)
		}
		if dns := cfg["dns"].(map[string]any); dns["final"] != "local_dns_resolver" || dns["cache_capacity"] != 2048.0 {
			t.Errorf("%s: dns of the config: %v", side.prefix, dns)
		}
		// Скаляр DNS — та же переменная, что у раздела DNS.
		same("final of /state/dns", call(200, "GET", side.prefix+"/state/dns", "")["final"], "local_dns_resolver")

		// Прочитанное принимается обратно и ничего не меняет.
		same("the same value", call(200, "PATCH", url, `{"vars":{"tun_mtu":"1400","tun_address":null}}`)["changed"], false)

		// Каскад и погасшее поле.
		out = call(200, "PATCH", url, `{"vars":{"ipv6_enabled":"false"}}`)
		same("cascade", names(out["also_changed"]), []string{"dns_strategy=ipv4_only"})
		same("now_disabled", names(out["now_disabled"]), []string{"tun_address6"})
		cfg, tun, _ = config(side.file)
		same("dns.strategy", cfg["dns"].(map[string]any)["strategy"], "ipv4_only")
		same("tun address", len(tun["address"].([]any)), 1)

		// Сброс.
		call(200, "PATCH", url, `{"vars":{"tun_mtu":null,"dns_final":null,"ipv6_enabled":null,"dns_strategy":null}}`)
		same("dns_final after the reset", one("dns_final")["value"], nil)
		cfg, tun, _ = config(side.file)
		same("mtu after the reset", tun["mtu"], 9000.0)
		same("dns.final after the reset", cfg["dns"].(map[string]any)["final"], "direct_dns_resolver")
		same("dns.strategy after the reset", cfg["dns"].(map[string]any)["strategy"], nil)

		// Отказ — целиком.
		before, err := os.ReadFile(side.file)
		if err != nil {
			t.Fatal(err)
		}
		type refusal struct{ vars, field, want string }
		refusals := []refusal{
			{`{"tun_mtu":"1300","strict_route":"maybe"}`, "strict_route", `strict_route: send "true", "false" or null for the default, not "maybe"`},
			{`{"strict_route":"false","tun_mtu":"big"}`, "tun_mtu", `tun_mtu: "big" must be a number`},
			{`{"tun_mtu":"1300","nope":"1"}`, "nope", `there is no setting "nope"`},
			{`{"tun_mtu":"1300","log_level":"loud"}`, "log_level", `log_level: "loud" is not among its values: "trace", "debug"`},
			{`{"tun_mtu":"1300","dns_cache_capacity":"10"}`, "dns_cache_capacity", `dns_cache_capacity: "10" must be a number from 1024 to 65535`},
			{`{"tun_mtu":"1300","dns_final":"nobody"}`, "dns_final", `dns_final: "nobody" cannot be chosen: send one of `},
			{`{"tun_mtu":"1300","srs_download_detour":"off"}`, "srs_download_detour", `srs_download_detour: "off" cannot be chosen: send one of `},
			{`{"tun_mtu":"1300","route_final":"proxy-out"}`, "route_final", `route_final cannot be changed: it is the default Direction`},
			{`{"tun_mtu":"1300","bind_interface":"en0"}`, "bind_interface", `bind_interface cannot be changed now: auto_detect_interface is on`},
			{`{"tun_mtu":"1300","tls_record_fragment":"true"}`, "tls_record_fragment", `tls_record_fragment cannot be changed now: it depends on tls_fragment (now false)`},
		}
		if machine {
			refusals = append(refusals, refusal{`{"tun_mtu":"1300","clash_api":"127.0.0.1:1"}`, "clash_api", `clash_api cannot be changed: there is no such setting for a connected machine with linux`})
		}
		for _, r := range refusals {
			out := call(422, "PATCH", url, `{"vars":`+r.vars+`}`)
			if msg, _ := out["error"].(string); !strings.HasPrefix(msg, r.want) || out["field"] != "vars."+r.field {
				t.Errorf("%s %s: %v %q, want %q", side.prefix, r.vars, out["field"], msg, r.want)
			}
		}
		for _, body := range []string{`{}`, `{"vars":{"tun_mtu":1400}}`, `{"vars":{},"tun_mtu":"1400"}`} {
			call(400, "PATCH", url, body)
		}
		if after, err := os.ReadFile(side.file); err != nil || string(after) != string(before) {
			t.Errorf("%s: state.json changed by a refused edit (%v)", side.prefix, err)
		}

		// TUN и proxy-in выключены: предупреждение окна, а не отказ. Пока ядро
		// этого компьютера работает, TUN на Mac не выключить; машины это не касается.
		ff.tunOffRefusal = "Stop the core first"
		if !machine {
			out := call(422, "PATCH", url, `{"vars":{"tun":"false"}}`)
			if out["error"] != "Stop the core first" || out["field"] != "vars.tun" || len(ff.tunCleanups) != 0 {
				t.Errorf("tun off while the core works: %v, cleanups %v", out, ff.tunCleanups)
			}
			ff.tunOffRefusal = ""
		}
		out = call(200, "PATCH", url, `{"vars":{"tun":"false","enable_proxy_in":"false"}}`)
		same("warning", out["warning"], stateedit.NoInboundWarning(false))
		if len(ff.tunCleanups) != 1 || !strings.Contains(ff.tunCleanups[0], "cache.db") {
			t.Errorf("%s: cleanups %v", side.prefix, ff.tunCleanups)
		}
		call(422, "PATCH", url, `{"vars":{"tun_mtu":"1300"}}`)
		out = call(200, "PATCH", url, `{"vars":{"tun_mtu":"1300","tun":"true"}}`)
		same("warning", out["warning"], nil)
		if _, tun, _ = config(side.file); tun["mtu"] != 1300.0 {
			t.Errorf("%s: tun after switching on: %v", side.prefix, tun)
		}
	}
}

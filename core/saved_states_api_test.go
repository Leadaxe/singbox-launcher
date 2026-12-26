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
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/configurator/business"
	"singbox-launcher/ui/configurator/presentation"
)

type layoutFacade struct {
	buildFacade
	data paths.DataDir
}

func (f *layoutFacade) GetLayout() paths.Layout { return paths.Layout{Data: f.data} }

// TestSavedStatesAndCloneOverAPI — сохранить, загрузить, начать заново и взять
// чужие настройки: от вызова через файл состояния до собранного конфига, здесь и
// на машине. Своё железо приёмника при копировании остаётся, прежние настройки
// можно вернуть, отказ ничего не меняет.
func TestSavedStatesAndCloneOverAPI(t *testing.T) {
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
	data := paths.DataDir(t.TempDir())
	f := &layoutFacade{buildFacade: buildFacade{path: platform.GetWizardStatePath(data), td: td}, data: data}
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableStateEdits(func() debugapi.StateEdits {
		return debugapi.StateEdits{Fresh: presentation.FreshState, Clone: business.CloneForProfile}
	})
	replaced := ""
	srv.EnableLauncherActions(debugapi.LauncherActions{StateReplaced: func(target, id string) { replaced += target + ":" + id + " " }})
	if err := os.MkdirAll(data.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data.Bin(), "remote-daemons.json"),
		[]byte(`[{"id":"m1","name":"Router","addr":"127.0.0.1:1","goos":"linux","goarch":"arm64"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	registry := services.NewRemoteRegistry(data)
	srv.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: data})
	api := srv.Handler()
	machinePath := platform.GetWizardStatePathFor(data, constants.ConfigTargetRemote, "m1")

	call := func(want int, method, path, body string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		t.Logf("%s %s %s → %d %.400s", method, path, body, rec.Code, rec.Body)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
			t.Fatalf("%s %s: %d, want %d", method, path, rec.Code, want)
		}
		return out
	}
	seed := func(path, tag string, vars ...state.SettingVar) {
		t.Helper()
		if err := state.UpdateOrCreate(path, func(st *state.State) error {
			st.Sources = []state.Source{state.NewServerSource(tag, json.RawMessage(`{"type":"socks","server":"192.0.2.1","server_port":1080}`))}
			st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
			st.Vars = vars
			if path == machinePath {
				st.Target, st.TargetPlatform, st.TargetArch = constants.ConfigTargetRemote, "linux", "mipsle"
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	load := func(path string) *state.State {
		t.Helper()
		st, err := state.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	names := func(path string) string {
		out := ""
		for _, s := range load(path).Sources {
			out += s.Tag + " "
		}
		return out
	}
	built := func(path string) string { return string(core.BuildSavedState(t, path, td)) }
	setting := func(path, name string) string {
		for _, v := range load(path).Vars {
			if v.Name == name {
				return v.Value
			}
		}
		return ""
	}
	seed(f.path, "home-server", state.SettingVar{Name: "tun_mtu", Value: "1390"}, state.SettingVar{Name: "bind_interface", Value: "en7"})
	seed(machinePath, "router-server", state.SettingVar{Name: "tun_mtu", Value: "1280"}, state.SettingVar{Name: "gateway_include_interface", Value: "br-lan"})

	// Сохранить: копия рядом, текущие настройки прежние.
	call(201, "POST", "/state/saved", `{"name":"home","comment":"at home"}`)
	call(409, "POST", "/state/saved", `{"name":"home"}`)
	call(422, "POST", "/state/saved", `{"name":"state"}`)
	call(422, "POST", "/remote/machines/m1/state/saved", `{"name":"config"}`)
	saved, _ := call(200, "GET", "/state/saved", "")["saved"].([]any)
	if row, _ := saved[0].(map[string]any); len(saved) != 1 || row["name"] != "home" || row["comment"] != "at home" {
		t.Fatalf("saved = %v", saved)
	}

	// New: шаблон без серверов, а прежнее возвращается загрузкой.
	call(409, "POST", "/state/new", `{"save_current_as":"home"}`)
	if got := names(f.path); got != "home-server " {
		t.Fatalf("a refusal changed the settings: %s", got)
	}
	call(200, "POST", "/state/new", `{"save_current_as":"before_new"}`)
	fresh := load(f.path)
	if len(fresh.Sources) != 0 || len(fresh.Directions) == 0 || len(fresh.Rules) == 0 || len(fresh.DNS.Servers) == 0 {
		t.Fatalf("new settings: %d sources, %d Directions, %d rules, %d DNS servers",
			len(fresh.Sources), len(fresh.Directions), len(fresh.Rules), len(fresh.DNS.Servers))
	}
	call(404, "POST", "/state/saved/load", `{"name":"nobody"}`)
	call(200, "POST", "/state/saved/load", `{"name":"before_new"}`)
	if got := names(f.path); got != "home-server " || !strings.Contains(built(f.path), "home-server") {
		t.Fatalf("after load: %s", got)
	}
	call(200, "DELETE", "/state/saved?name=before_new", "")
	call(404, "POST", "/state/saved/load", `{"name":"before_new"}`)

	// Настройки этого компьютера — на машину: своё железо и платформа при ней.
	call(422, "POST", "/state/copy-from", `{"from":"local"}`)
	call(422, "POST", "/state/copy-from", `{"from":"m2"}`)
	out := call(200, "POST", "/remote/machines/m1/state/copy-from", `{"from":"local"}`)
	m := load(machinePath)
	if names(machinePath) != "home-server " || setting(machinePath, "tun_mtu") != "1390" || setting(machinePath, "bind_interface") != "" ||
		setting(machinePath, "gateway_include_interface") != "br-lan" || m.Target != constants.ConfigTargetRemote || m.TargetArch != "mipsle" {
		t.Errorf("machine after the copy: %s vars=%v %s/%s", names(machinePath), m.Vars, m.Target, m.TargetArch)
	}
	if !strings.Contains(built(machinePath), "home-server") {
		t.Error("the copied server is not in the config of the machine")
	}
	back, _ := out["saved_as"].(string)
	call(200, "POST", "/remote/machines/m1/state/saved/load", `{"name":"`+back+`"}`)
	if got := names(machinePath); got != "router-server " {
		t.Fatalf("machine after the return: %s", got)
	}

	// И наоборот: машина → этот компьютер.
	call(200, "POST", "/state/copy-from", `{"from":"m1"}`)
	local := load(f.path)
	if names(f.path) != "router-server " || setting(f.path, "bind_interface") != "en7" || setting(f.path, "gateway_include_interface") != "" || local.Target != "" {
		t.Errorf("this computer after the copy: %s vars=%v target=%q", names(f.path), local.Vars, local.Target)
	}
	if !strings.Contains(built(f.path), "router-server") {
		t.Error("the copied server is not in the config")
	}
	call(200, "POST", "/remote/machines/m1/state/new", "")
	if m := load(machinePath); len(m.Sources) != 0 || m.Target != constants.ConfigTargetRemote || m.TargetArch != "arm64" {
		t.Errorf("new settings of the machine: %d sources, %s/%s", len(m.Sources), m.Target, m.TargetArch)
	}
	if replaced != "local: local: remote:m1 remote:m1 local: remote:m1 " {
		t.Errorf("the open Configurator was told: %s", replaced)
	}
}

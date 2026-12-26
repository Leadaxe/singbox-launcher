package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// TestRefreshOneSubscription — POST /state/subscriptions/refresh: качается одна
// подписка, её узлы доходят до состояния и config.json, соседняя прежняя; отказ
// провайдера узлов не трогает; у машины правится её профиль.
func TestRefreshOneSubscription(t *testing.T) {
	l := newSpec129Launcher(t)
	ac := l.ac
	ac.ConfigService = &ConfigService{ac: ac}
	t.Cleanup(ac.autoUpdate.sources.cancelAll)

	stub, other := newStubSub(t, vlessLine(1, "NL-1")+"\n"+vlessLine(2, "DE-2")), newStubSub(t, vlessLine(3, "FI-3"))
	src, neighbour := newFetchTestSource(stub.srv.URL+"/sub/SECRET"), newFetchTestSource(other.srv.URL)
	neighbour.ID, neighbour.Name = "01FETCHSUB0000000000000002", "second"
	for _, s := range []*state.Source{src, neighbour} {
		if !refreshOneSubscriptionSource(s, locale.Settings{}) {
			t.Fatal("seed fetch")
		}
	}
	s := state.New()
	s.Sources = []state.Source{*src, *neighbour}
	s.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	machinePath := platform.GetWizardStatePathFor(ac.FileService.Layout.Data, constants.ConfigTargetRemote, "m1")
	for _, path := range []string{l.statePath, machinePath} {
		if err := s.Save(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(ac.FileService.Layout.Data.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"Router","addr":"127.0.0.1:1"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := debugapi.NewServer(&debugAPIFacade{ac: ac})
	if err != nil {
		t.Fatal(err)
	}
	server.EnableLauncherActions(ac.debugAPILauncherActions())
	registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
	server.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: ac.FileService.Layout.Data})
	api := localAPI{server: server, handler: server.Handler()}
	call := func(want int, path string) map[string]any {
		t.Helper()
		status, _, raw := api.Call(context.Background(), http.MethodPost, path, nil)
		t.Logf("%d %s", status, raw)
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil || status != want {
			t.Fatalf("%s: %d %s, want %d", path, status, raw, want)
		}
		return out
	}
	nodes := func(path, id string) string {
		t.Helper()
		st, err := state.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return nodeTags(st.FindSource(id))
	}

	other.set("down", http.StatusInternalServerError)
	stub.set(vlessLine(2, "DE-2")+"\n"+vlessLine(4, "US-4"), http.StatusOK)
	out := call(200, "/state/subscriptions/refresh?subscription=sub&wait=30")
	if added, removed := asJSON(out["added"]), asJSON(out["removed"]); out["changed"] != true || added != `["US-4"]` || removed != `["NL-1"]` || out["config_rebuilt"] != true {
		t.Errorf("answer: %v", out)
	}
	if got := nodes(l.statePath, src.ID) + "|" + nodes(l.statePath, neighbour.ID); got != "DE-2,US-4|FI-3" {
		t.Errorf("state: %s", got)
	}
	if got := nodes(machinePath, src.ID); got != "NL-1,DE-2" {
		t.Errorf("the machine was touched: %s", got)
	}
	cfg, err := os.ReadFile(l.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(cfg); !strings.Contains(text, "US-4") || strings.Contains(text, "NL-1") || !strings.Contains(text, "FI-3") {
		t.Errorf("config.json: %s", text)
	}
	if out = call(200, "/state/subscriptions/refresh?subscription=sub"); out["changed"] != false || out["config_rebuilt"] != false {
		t.Errorf("the same answer of the provider: %v", out)
	}

	call(200, "/remote/machines/m1/state/subscriptions/refresh?subscription=sub")
	if got := nodes(machinePath, src.ID); got != "DE-2,US-4" {
		t.Errorf("machine: %s", got)
	}

	// Не загрузилась: причина без ключа адреса, узлы прежние.
	stub.set("down", http.StatusForbidden)
	out = call(502, "/state/subscriptions/refresh?subscription=sub")
	if text, _ := out["error"].(string); !strings.Contains(text, "403") || strings.Contains(text, "SECRET") {
		t.Errorf("reason: %v", out["error"])
	}
	if got := nodes(l.statePath, src.ID); got != "DE-2,US-4" {
		t.Errorf("nodes after a failure: %s", got)
	}
	call(404, "/state/subscriptions/refresh?subscription=nobody")

	// Ответ дольше wait: 504, а загрузка доходит до конца.
	hold := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-hold
		_, _ = w.Write([]byte(vlessLine(5, "SE-5")))
	}))
	t.Cleanup(slow.Close)
	if err := state.Update(l.statePath, func(s *state.State) error {
		s.FindSource(src.ID).URL = slow.URL
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	built := make(chan struct{}, 1)
	defer ac.EventBus.Subscribe(events.ConfigBuilt, func(events.Event) {
		select {
		case built <- struct{}{}:
		default:
		}
	})()
	call(504, "/state/subscriptions/refresh?subscription=sub&wait=1")
	close(hold)
	<-built
	if got := nodes(l.statePath, src.ID); got != "SE-5" {
		t.Errorf("after the wait: %s", got)
	}
}

func asJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
)

// TestUpdateSubsNamesFailures — POST /action/update-subs называет подписки,
// которые не обновились: по одному {"ok":true} вызывающий решал, что обновились
// все. Ключ из адреса подписки в ответ не попадает.
func TestUpdateSubsNamesFailures(t *testing.T) {
	l := newSpec129Launcher(t)
	ac := l.ac
	ac.ConfigService = &ConfigService{ac: ac}
	t.Cleanup(ac.autoUpdate.sources.cancelAll)

	good, bad := newStubSub(t, vlessLine(1, "NL-1")), newStubSub(t, "down")
	bad.set("down", http.StatusInternalServerError)
	first, second := newFetchTestSource(good.srv.URL+"/sub/SECRET-1"), newFetchTestSource(bad.srv.URL+"/sub/SECRET-2")
	second.ID, second.Name = "01FETCHSUB0000000000000002", "second"
	s := state.New()
	s.Sources = []state.Source{*first, *second}
	s.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	server, err := debugapi.NewServer(&debugAPIFacade{ac: ac})
	if err != nil {
		t.Fatal(err)
	}
	api := localAPI{server: server, handler: server.Handler()}
	type answer struct {
		OK        bool
		Error     string
		Refreshed *int
		Failed    []debugapi.SubscriptionFailure
	}
	update := func(want, refreshed int, failed ...string) answer {
		t.Helper()
		status, _, raw := api.Call(context.Background(), http.MethodPost, "/action/update-subs", nil)
		t.Logf("%d %s", status, raw)
		var out answer
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if status != want || out.OK != (want == 200) || (out.Error == "") != out.OK || out.Refreshed == nil || *out.Refreshed != refreshed {
			t.Fatalf("%d %s, want %d with %d refreshed", status, raw, want, refreshed)
		}
		if out.Failed == nil || len(out.Failed) != len(failed) {
			t.Fatalf("failed = %s, want %v", raw, failed)
		}
		for i, id := range failed {
			if f := out.Failed[i]; f.ID != id || f.Name == "" || f.Error == "" {
				t.Errorf("failed[%d] = %+v, want %s", i, f, id)
			}
		}
		if strings.Contains(string(raw), "SECRET") {
			t.Errorf("the key of the address is in the answer: %s", raw)
		}
		return out
	}

	if out := update(200, 1, second.ID); !strings.Contains(out.Failed[0].Error, "500") {
		t.Errorf("no reason: %+v", out.Failed)
	}
	// Второй отказ — без ответа вовсе, с переадресацией: ошибка HTTP называет
	// адрес, куда она вела.
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	redirect := httptest.NewServer(http.RedirectHandler(gone.URL+"/sub/SECRET-3?token=SECRET-4", http.StatusFound))
	t.Cleanup(redirect.Close)
	if err := state.Update(l.statePath, func(s *state.State) error {
		s.FindSource(second.ID).URL = strings.Replace(redirect.URL, "://", "://user:SECRET-5@", 1) + "/sub/SECRET-2"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	good.set("down", http.StatusInternalServerError)
	update(500, 0, first.ID, second.ID)

	good.set(vlessLine(1, "NL-1"), http.StatusOK)
	if err := state.Update(l.statePath, func(s *state.State) error {
		s.FindSource(second.ID).Enabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	update(200, 1)
}

//go:build darwin || (windows && !386)

package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/lxdclient"
)

// The service got a core of another line and refuses the config it had: the refusal
// names a healthy WARP server. Nobody is switched off, the config goes there anew in
// the form of the core that answers. A refusal the core has already got over is old
// news: its numbers point at other servers of the new config.
func TestDaemonCoreChangeBlamesNobody(t *testing.T) {
	l := newSpec129Launcher(t)
	ac := l.ac
	var mu sync.Mutex
	status, applied := "fatal", []string(nil)
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("/admin/status", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		answer(w, map[string]any{"status": status})
	})
	mux.HandleFunc("/admin/info", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"version": constants.PreviewCoreVersion, "state_dir": t.TempDir()})
	})
	mux.HandleFunc("/admin/apply", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		applied, status = append(applied, string(raw)), "started"
		answer(w, map[string]any{"status": "started"})
	})
	srv := httptest.NewServer(h2c.NewHandler(mux, &http2.Server{}))
	defer srv.Close()

	s := state.New()
	for tag, body := range map[string]string{
		"warp": `{"type":"masque","server":"162.159.198.2","server_port":443,"profile":"cloudflare","ip":"172.16.0.2/32","private_key":"MHcCAQEEICR0yfSQ/CqG6pIAIjmQYEBpi020XrBS5b2npw0Oyfl1oAoGCCqGSM49AwEHoUQDQgAECugL5Fbth4F9csoOFWRi1BNOxcT6CNs/bfuxOcyZc7YFBQBJEpH54Co7lZfmRrUo7bd8yLdMbSYR4Uxt4qcSyQ==","public_key":"MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAECugL5Fbth4F9csoOFWRi1BNOxcT6CNs/bfuxOcyZc7YFBQBJEpH54Co7lZfmRrUo7bd8yLdMbSYR4Uxt4qcSyQ=="}`,
		"http": `{"type":"http","server":"127.0.0.1","server_port":9}`,
	} {
		src := state.NewServerSource(tag, json.RawMessage(body))
		src.ID, src.Label = state.MakeULID(), tag
		s.Sources = append(s.Sources, src)
	}
	s.Directions = realCoreDirections()
	s.Vars = []state.SettingVar{{Name: "tun", Value: "false"}, {Name: "enable_proxy_in", Value: "true"}}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := &DaemonBackend{ac: ac, admin: lxdclient.New(lxdclient.Config{Addr: strings.TrimPrefix(srv.URL, "http://")}), ctx: ctx, cancel: cancel}
	ac.backend = b
	ac.RunningState = &RunningState{controller: ac}
	var err error // the launcher asks it for the list of nodes seconds after the start
	if ac.APIService, err = services.NewAPIService(l.configPath, ac.RunningState.IsRunning, nil, nil); err != nil {
		t.Fatal(err)
	}
	probe, target := config.CoreVersionProbe, build.CoreVersionForTarget
	config.CoreVersionProbe, build.CoreVersionForTarget = ac.coreVersionForBuildGate, ac.coreVersionForTarget
	defer func() { config.CoreVersionProbe, build.CoreVersionForTarget = probe, target }()
	NoteDaemonPassport(lxdclient.InfoData{Version: constants.RequiredCoreVersion})
	defer NoteDaemonPassport(lxdclient.InfoData{})
	if err := ac.RebuildConfigIfDirty(true); err != nil {
		t.Fatal(err)
	}
	if v := locale.LoadSettings(ac.FileService.Layout.Data.Bin()).ConfigCoreVersion; v != constants.RequiredCoreVersion {
		t.Fatalf("the config is built for %q", v)
	}

	healthy := func(when string) {
		t.Helper()
		saved, err := state.Load(l.statePath)
		if err != nil {
			t.Fatal(err)
		}
		for _, src := range saved.Sources {
			if !src.Enabled {
				t.Errorf("%s: %s is switched off", when, src.Tag)
			}
		}
	}
	b.retryAfterCoreFatal("decode config: outbounds[0]: unknown outbound type: masque")
	healthy("the core was changed")
	if len(applied) != 1 || !strings.Contains(applied[0], `"masque-client"`) {
		t.Fatalf("the config for the new core has not been sent: %v", applied)
	}
	b.retryAfterCoreFatal(`decode config: endpoints[0]: unknown endpoint type: masque-client`)
	healthy("an old refusal")
	if len(applied) != 1 {
		t.Errorf("an old refusal sent the config again")
	}
}

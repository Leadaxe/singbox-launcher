//go:build darwin || (windows && !386)

package core

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestPrepareConfigForDaemonSystemProxy — данные, уходящие демону (SPEC
// 141 §7): при «прокси ставит лаунчер» каждый set_system_proxy уходит как
// false, лаунчеру — адрес первого так, как его строит ядро; state_directory
// tailscale из DataDir переезжает в <StateDir>/tailscale/<тег>, явный
// каталог вне корня остаётся. Без платформенных шагов конфиг тот же.
func TestPrepareConfigForDaemonSystemProxy(t *testing.T) {
	localRoot := filepath.Join(testRuntimeDir, "..", "user-data", "tailscale")
	own, _ := json.Marshal(filepath.Join(localRoot, "ts-home"))
	outside, _ := json.Marshal(filepath.Join(testRuntimeDir, "..", "custom", "ts"))
	in := []byte(`{
  // JSONC
  "inbounds": [
    {"type": "mixed", "tag": "proxy-in", "listen": "0.0.0.0", "listen_port": 7890, "set_system_proxy": true},
    {"type": "http", "tag": "second", "listen": "::1", "listen_port": 8080, "set_system_proxy": true},
    {"type": "tun", "tag": "tun-in"}
  ],
  "endpoints": [
    {"type": "tailscale", "tag": "ts-home", "state_directory": ` + string(own) + `},
    {"type": "tailscale", "tag": "ts-custom", "state_directory": ` + string(outside) + `}
  ]
}`)

	out, server, err := prepareConfigForDaemonWith(in, testRuntimeDir, daemonPrepOptions{launcherSetsProxy: true, tailscaleLocalRoot: localRoot})
	if err != nil {
		t.Fatal(err)
	}
	if server != "http://127.0.0.1:7890" {
		t.Fatalf("proxy server = %q, want the first inbound as the core builds it", server)
	}
	var cfg struct {
		Inbounds []struct {
			Tag            string `json:"tag"`
			SetSystemProxy *bool  `json:"set_system_proxy"`
		} `json:"inbounds"`
		Endpoints []struct {
			Tag            string `json:"tag"`
			StateDirectory string `json:"state_directory"`
		} `json:"endpoints"`
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("result not valid JSON: %v", err)
	}
	for _, ib := range cfg.Inbounds {
		if ib.SetSystemProxy != nil && *ib.SetSystemProxy {
			t.Fatalf("inbound %s still asks the daemon for the system proxy", ib.Tag)
		}
	}
	if got, want := cfg.Endpoints[0].StateDirectory, filepath.Join(testRuntimeDir, "tailscale", "ts-home"); got != want {
		t.Fatalf("tailscale state_directory = %q, want %q", got, want)
	}
	var wantOutside string
	_ = json.Unmarshal(outside, &wantOutside)
	if got := cfg.Endpoints[1].StateDirectory; got != wantOutside {
		t.Fatalf("explicit state_directory moved: %q", got)
	}

	same, server, err := prepareConfigForDaemonWith(in, testRuntimeDir, daemonPrepOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if server != "" || string(same) != string(in) {
		t.Fatalf("without platform steps the config must stay as is (server %q)", server)
	}
}

// TestPrepareConfigForDaemonTailscaleExisting — SPEC 207 §4: путь узла
// уходит демону, только если его каталог уже лежит под демоном; новый узел
// и любой узел на macOS идут без state_directory и taildrop_directory —
// путь подставит демон (ядро lx.51). Явный каталог вне корня не трогается.
func TestPrepareConfigForDaemonTailscaleExisting(t *testing.T) {
	localRoot := filepath.Join(testRuntimeDir, "..", "user-data", "tailscale")
	path := func(p ...string) string {
		b, _ := json.Marshal(filepath.Join(append([]string{localRoot}, p...)...))
		return string(b)
	}
	outside, _ := json.Marshal(filepath.Join(testRuntimeDir, "..", "custom", "ts"))
	in := []byte(`{"endpoints": [
    {"type": "tailscale", "tag": "ts-home", "state_directory": ` + path("TS-Home") + `, "taildrop_directory": ` + path("TS-Home", "taildrop") + `},
    {"type": "tailscale", "tag": "ts-new", "state_directory": ` + path("ts-new") + `, "taildrop_directory": ` + path("ts-new", "taildrop") + `},
    {"type": "tailscale", "tag": "ts-custom", "state_directory": ` + string(outside) + `}
  ]}`)
	type ep struct {
		Tag      string  `json:"tag"`
		State    *string `json:"state_directory"`
		Taildrop *string `json:"taildrop_directory"`
	}
	run := func(opts daemonPrepOptions) map[string]ep {
		out, _, err := prepareConfigForDaemonWith(in, testRuntimeDir, opts)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Endpoints []ep `json:"endpoints"`
		}
		if err := json.Unmarshal(out, &cfg); err != nil {
			t.Fatal(err)
		}
		m := map[string]ep{}
		for _, e := range cfg.Endpoints {
			m[e.Tag] = e
		}
		return m
	}

	got := run(daemonPrepOptions{tailscaleLocalRoot: localRoot, tailscaleExisting: map[string]bool{"ts-home": true}})
	if e := got["ts-home"]; e.State == nil || *e.State != filepath.Join(testRuntimeDir, "tailscale", "TS-Home") ||
		e.Taildrop == nil || *e.Taildrop != filepath.Join(testRuntimeDir, "tailscale", "TS-Home", "taildrop") {
		t.Fatalf("existing directory (case-insensitive) must move under the daemon: %+v", e)
	}
	if e := got["ts-new"]; e.State != nil || e.Taildrop != nil {
		t.Fatalf("a node without a directory under the daemon must go without paths: %+v", e)
	}
	if e := got["ts-custom"]; e.State == nil || *e.State != filepath.Join(testRuntimeDir, "..", "custom", "ts") {
		t.Fatalf("explicit path outside the root changed: %+v", e)
	}

	got = run(daemonPrepOptions{tailscaleLocalRoot: localRoot, tailscaleDropAll: true})
	if got["ts-home"].State != nil || got["ts-new"].State != nil || got["ts-home"].Taildrop != nil {
		t.Fatalf("macOS: no path under the launcher root goes to the daemon: %+v", got)
	}
}

package config

import (
	"encoding/json"
	"testing"
)

// Два узла tailscale конфига машины уходят на проверку с разными каталогами: иначе
// ядро от 1.15.0-lx.1-rc.16 отвергло бы второй, и он выключился бы в состоянии.
func TestCheckViewGivesTailscaleNodesOwnDirs(t *testing.T) {
	cfg := StubNodesForCheck([]byte(`{"endpoints":[{"type":"tailscale","tag":"a"},{"type":"tailscale","tag":"b"},
		{"type":"tailscale","tag":"c","state_directory":"/etc/ts"}],"outbounds":[{"type":"direct","tag":"direct"}]}`), "1.15.0-lx.1-rc.16")
	var out struct {
		Endpoints []struct {
			Tag string `json:"tag"`
			Dir string `json:"state_directory"`
		} `json:"endpoints"`
	}
	if err := json.Unmarshal(cfg, &out); err != nil || len(out.Endpoints) != 3 {
		t.Fatalf("%v: %s", err, cfg)
	}
	dirs := map[string]string{}
	for _, e := range out.Endpoints {
		dirs[e.Tag] = e.Dir
	}
	if dirs["a"] == "" || dirs["b"] == "" || dirs["a"] == dirs["b"] || dirs["c"] != "/etc/ts" {
		t.Errorf("%v", dirs)
	}
}

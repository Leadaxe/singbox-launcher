package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/internal/constants"
)

// TestRealCoreWarpProfile — the official format of WARP, the core key `profile`: a
// core that does not know the key refuses the whole config, so the launcher writes
// it only for a core that takes it. The core itself is asked whether it does.
func TestRealCoreWarpProfile(t *testing.T) {
	requireRealCoreTest(t)
	for _, version := range []string{constants.RequiredCoreVersion, constants.PreviewCoreVersion} {
		t.Run(version, func(t *testing.T) {
			l := newRealCoreLauncher(t)
			installRealCore(t, l.ac, version)
			private, _ := wgKeyPair(t)
			body := func(more map[string]any) map[string]any {
				b := map[string]any{
					"type": "wireguard", "private_key": private, "address": []string{"172.16.0.2/32"}, "mtu": 1280,
					"peers": []any{map[string]any{"address": "162.159.192.1", "port": 2408, "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "allowed_ips": []string{"0.0.0.0/0"}}},
				}
				for k, v := range more {
					b[k] = v
				}
				return b
			}
			check := func(node map[string]any) error {
				raw, _ := json.Marshal(map[string]any{"outbounds": []any{map[string]any{"type": "direct", "tag": "direct-out"}}, "endpoints": []any{node}})
				path := filepath.Join(t.TempDir(), "config.json")
				if err := os.WriteFile(path, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				return validateConfigViaSingBox(l.ac.FileService.SingboxPath, path)
			}
			refusal := check(body(map[string]any{"tag": "warp", "profile": "cloudflare"}))
			knows := refusal == nil
			t.Logf("the core knows the key: %v (%v)", knows, refusal)
			for name, c := range map[string]struct {
				choice any
				more   map[string]any
				on     bool
			}{
				"on":                    {true, nil, true},
				"off":                   {false, map[string]any{"profile": "cloudflare"}, false},
				"not chosen":            {nil, nil, false},
				"in the body":           {nil, map[string]any{"profile": "cloudflare"}, true},
				"on, headers of AWG":    {true, map[string]any{"s1": 20, "s2": 30, "h1": 1234567, "h2": 2345678, "h3": 3456789, "h4": 4567890}, false},
				"on, junk packets only": {true, map[string]any{"jc": 4, "jmin": 40, "jmax": 70, "h1": 1, "h2": 2, "h3": 3, "h4": 4}, true},
			} {
				record := map[string]any{"kind": "server", "tag": "warp", "enabled": true, "body": body(c.more)}
				if c.choice != nil {
					record["warp_profile"] = c.choice
				}
				sources, _ := json.Marshal([]any{record})
				_, nodes, _ := buildNodesForCore(t, nodeBuildTemplate(t), version, sources, nil)
				node := nodes["warp"]
				if node == nil {
					t.Errorf("%s: the server is left out", name)
					continue
				}
				if got := node["profile"] == "cloudflare"; got != (knows && c.on) {
					t.Errorf("%s: the key in the config: %v, want %v", name, got, !got)
				}
				if err := check(node); err != nil {
					t.Errorf("%s: the core refuses: %s", name, strings.TrimSpace(err.Error()))
				}
			}
		})
	}
}

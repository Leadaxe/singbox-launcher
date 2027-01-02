package core

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/constants"
)

// TestRealCoreHandshakeWarmup — a WARP server over MASQUE with a jump server and the
// warm-up off, on and unset: each core accepts what the launcher writes for it, and
// only a core that knows the switch gets it.
func TestRealCoreHandshakeWarmup(t *testing.T) {
	requireRealCoreTest(t)
	const key = "handshake_detour_warmup"
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{constants.RequiredCoreVersion, constants.PreviewCoreVersion} {
		knows := version == constants.PreviewCoreVersion
		t.Run(version, func(t *testing.T) {
			l := newRealCoreLauncher(t)
			installRealCore(t, l.ac, version)
			for name, warmup := range map[string]any{"off": false, "on": true, "unset": nil} {
				body := map[string]any{
					"type": "masque", "server": "162.159.198.2", "server_port": 443, "profile": "cloudflare", "vhttp": "h3", "ip": "172.16.0.2/32",
					"private_key": base64.StdEncoding.EncodeToString(private), "public_key": base64.StdEncoding.EncodeToString(public),
				}
				if warmup != nil {
					body[key] = warmup
				}
				sources, _ := json.Marshal([]any{
					map[string]any{"kind": "server", "tag": "warp", "enabled": true, "handshake_detour": map[string]any{"tag": "jump"}, "body": body},
					map[string]any{"kind": "server", "tag": "jump", "enabled": true, "body": map[string]any{"type": "http", "server": "192.0.2.1", "server_port": 80}},
				})
				_, nodes, _ := buildNodesForCore(t, nodeBuildTemplate(t), version, sources, nil)
				cfg := map[string]any{"outbounds": []any{map[string]any{"type": "direct", "tag": "direct-out"}, nodes["jump"]}}
				// Core 1.14 cannot do a jump server for the handshake: there the server is left out.
				if warp := nodes["warp"]; warp != nil {
					cfg["endpoints"] = []any{warp}
				} else if version != constants.RequiredCoreVersion {
					t.Fatalf("%s: no WARP server", name)
				}
				raw, _ := json.Marshal(cfg)
				raw = config.GateConfigJSONForCore(raw, version)
				t.Logf("%s: %v", name, nodes["warp"]["type"])
				written, jump := key, `"handshake_detour":"jump"`
				if config.HandshakeOverUDP(version, config.HandshakeAuto) { // rc.19: the block handshake
					written, jump = `"warmup":`, `"handshake":{"detour":"jump"`
				}
				if got := strings.Contains(string(raw), written); got != (knows && warmup != nil) {
					t.Errorf("%s: the switch in the config: %v, want %v", name, got, !got)
				}
				if knows && !strings.Contains(string(raw), jump) {
					t.Errorf("%s: the jump server is lost", name)
				}
				path := filepath.Join(t.TempDir(), "config.json")
				if err := os.WriteFile(path, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := validateConfigViaSingBox(l.ac.FileService.SingboxPath, path); err != nil {
					t.Errorf("%s: the core refuses: %v", name, err)
				}
			}
		})
	}
}

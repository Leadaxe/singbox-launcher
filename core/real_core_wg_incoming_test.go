package core

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
)

// TestRealCoreWGIncomingPeer — a WireGuard .conf with ListenPort and a [Peer]
// without Endpoint: the peer connects to the launcher itself, and the traffic of
// the launcher goes through that peer.
func TestRealCoreWGIncomingPeer(t *testing.T) {
	requireRealCoreTest(t)
	for _, version := range []string{constants.RequiredCoreVersion, constants.PreviewCoreVersion} {
		t.Run(version, func(t *testing.T) {
			captureLauncherLog(t)
			l := newRealCoreLauncher(t)
			installRealCore(t, l.ac, version)
			binary := l.ac.FileService.SingboxPath
			mixed, wgPort, site := freeRealCorePort(t), freeRealCorePort(t), startNamedSite(t, "through the peer")
			private, public := wgKeyPair(t)
			peerPrivate, peerPublic := wgKeyPair(t)

			conf := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.9.0.2/32\nListenPort = %d\n\n[Peer]\nPublicKey = %s\nAllowedIPs = 0.0.0.0/0\n", private, wgPort, peerPublic)
			parsed, err := subscription.ParseSubscriptionBody([]byte(conf), nil, 0)
			if err != nil || len(parsed.Entries) != 1 {
				t.Fatalf("the .conf was not accepted: %v, rejected %+v", err, parsed.Rejected)
			}
			body, _ := json.Marshal(parsed.Entries[0].Node.Outbound)
			src := state.NewServerSource("wg", body)
			src.ID, src.Label = state.MakeULID(), "wg"
			s := state.New()
			s.Sources = append(s.Sources, src)
			s.Directions = realCoreDirections()
			s.Vars = []state.SettingVar{
				{Name: "tun", Value: "false"}, {Name: "enable_proxy_in", Value: "true"},
				{Name: "proxy_in_listen_port", Value: fmt.Sprint(mixed)}, {Name: "proxy_in_auth_enabled", Value: "false"},
				{Name: "clash_api", Value: fmt.Sprintf("127.0.0.1:%d", freeRealCorePort(t))}, {Name: "clash_secret", Value: "test-secret"},
				{Name: "route_final", Value: "wg"},
			}
			if err := s.Save(l.statePath); err != nil {
				t.Fatal(err)
			}
			if err := l.ac.RebuildConfigIfDirty(true); err != nil {
				t.Fatalf("build: %v", err)
			}
			// A socket bound to the network card does not reach this machine itself.
			var built map[string]any
			if raw, err := os.ReadFile(l.configPath); err != nil || json.Unmarshal(raw, &built) != nil {
				t.Fatalf("config.json: %v", err)
			}
			delete(built["route"].(map[string]any), "auto_detect_interface")
			raw, _ := json.Marshal(built)
			ownPath := filepath.Join(t.TempDir(), "launcher.json")
			if err := os.WriteFile(ownPath, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			startCoreConfig(t, binary, ownPath)

			// The other device: it knows the address and dials in.
			peerRaw, _ := json.Marshal(map[string]any{
				"log": map[string]any{"level": "debug"},
				"endpoints": []any{map[string]any{"type": "wireguard", "tag": "out", "private_key": peerPrivate, "address": []string{"10.9.0.1/32"},
					"peers": []any{map[string]any{"address": "127.0.0.1", "port": wgPort, "public_key": public,
						"allowed_ips": []string{"10.9.0.2/32"}, "persistent_keepalive_interval": 1}}}},
				"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
			})
			peerPath := filepath.Join(t.TempDir(), "peer.json")
			if err := os.WriteFile(peerPath, peerRaw, 0o600); err != nil {
				t.Fatal(err)
			}
			startCoreConfig(t, binary, peerPath)

			proxied := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true,
				Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", mixed)})}}
			var last error
			for deadline := time.Now().Add(40 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
				resp, err := proxied.Get(fmt.Sprintf("http://10.9.0.1:%d/", site))
				if last = err; err != nil {
					continue
				}
				got, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if string(got) == "through the peer" {
					return
				}
				last = fmt.Errorf("%s %q", resp.Status, got)
			}
			t.Fatalf("no answer through the incoming peer: %v\n%s", last, raw)
		})
	}
}

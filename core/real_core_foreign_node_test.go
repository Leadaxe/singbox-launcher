package core

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
)

// startLauncherNode builds the config of a launcher that has one node and runs the
// core on it. fromSubscription puts the node into a subscription exactly as an
// earlier version saved it. The answer is the config the core got.
func startLauncherNode(t *testing.T, version string, body map[string]any, fromSubscription bool, final string, mixed int, rules ...state.Rule) string {
	t.Helper()
	captureLauncherLog(t)
	l := newRealCoreLauncher(t)
	installRealCore(t, l.ac, version)
	raw, _ := json.Marshal(body)
	s := state.New()
	if fromSubscription {
		sub := state.NewSubscriptionSource("Provider", "https://sub.example/a")
		sub.Nodes = []state.Node{{Kind: state.SourceKindServer, Tag: "node", Enabled: true, Body: raw,
			Origin: &state.Origin{Kind: state.OriginKindSingbox, Raw: string(raw)}}}
		s.Sources = append(s.Sources, sub)
	} else {
		src := state.NewServerSource("node", raw)
		src.ID, src.Label = state.MakeULID(), "node"
		src.Origin = &state.Origin{Kind: state.OriginKindSingbox, Raw: string(raw)}
		s.Sources = append(s.Sources, src)
	}
	s.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	s.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(l.td.Presets)), rules...)
	s.Vars = []state.SettingVar{
		{Name: "tun", Value: "false"}, {Name: "enable_proxy_in", Value: "true"},
		{Name: "proxy_in_listen_port", Value: fmt.Sprint(mixed)}, {Name: "proxy_in_auth_enabled", Value: "false"},
		{Name: "clash_api", Value: fmt.Sprintf("127.0.0.1:%d", freeRealCorePort(t))}, {Name: "clash_secret", Value: "test-secret"},
		{Name: "route_final", Value: final},
	}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	if err := l.ac.RebuildConfigIfDirty(true); err != nil {
		t.Fatalf("build: %v", err)
	}
	var built map[string]any
	if raw, err := os.ReadFile(l.configPath); err != nil || json.Unmarshal(raw, &built) != nil {
		t.Fatalf("config.json: %v", err)
	}
	// A socket bound to the network card does not reach this machine itself.
	delete(built["route"].(map[string]any), "auto_detect_interface")
	raw, _ = json.Marshal(built)
	runCoreConfig(t, l.ac.FileService.SingboxPath, "launcher.json", raw)
	return string(raw)
}

func runCoreConfig(t *testing.T, binary, name string, raw []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	startCoreConfig(t, binary, path)
}

// siteThrough — what the site at address answers through the proxy on port.
func siteThrough(port int, address string) string {
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true,
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)})}}
	resp, err := client.Get("http://" + address + "/")
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return string(raw)
}

// firstLineThrough — the first line the service at address says by itself.
func firstLineThrough(port int, address string) string {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
	_, _ = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", address, address)
	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, &http.Request{Method: http.MethodConnect})
	if err != nil || resp.StatusCode != http.StatusOK {
		return ""
	}
	line, _ := r.ReadString('\n')
	return strings.TrimSpace(line)
}

// TestRealCoreTailscaleOwnOnly — `ssh_server` works on an own server and does not
// on the same node of a subscription. HEADSCALE_BIN is the control server.
func TestRealCoreTailscaleOwnOnly(t *testing.T) {
	requireRealCoreTest(t)
	headscale := os.Getenv("HEADSCALE_BIN")
	if headscale == "" {
		t.Skip("HEADSCALE_BIN is not set")
	}
	dir := t.TempDir()
	port := freeRealCorePort(t)
	control := fmt.Sprintf("http://127.0.0.1:%d", port)
	policy := filepath.Join(dir, "policy.json")
	if err := os.WriteFile(policy, []byte(`{"acls":[{"action":"accept","src":["*"],"dst":["*:*"]}],
"ssh":[{"action":"accept","src":["autogroup:member"],"dst":["autogroup:self"],"users":["autogroup:nonroot","root"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, []byte(fmt.Sprintf(`server_url: %s
listen_addr: 127.0.0.1:%d
grpc_listen_addr: 127.0.0.1:%d
grpc_allow_insecure: false
noise:
  private_key_path: %s/noise.key
prefixes:
  v4: 100.64.0.0/10
  v6: fd7a:115c:a1e0::/48
  allocation: sequential
derp:
  server:
    enabled: false
  urls: [https://controlplane.tailscale.com/derpmap/default]
  auto_update_enabled: false
database:
  type: sqlite
  sqlite:
    path: %s/db.sqlite
dns:
  magic_dns: false
  override_local_dns: false
  base_domain: test.internal
policy:
  mode: file
  path: %s
unix_socket: %s/h.sock
unix_socket_permission: "0770"
disable_check_updates: true
`, control, port, freeRealCorePort(t), dir, dir, policy, dir)), 0o600); err != nil {
		t.Fatal(err)
	}
	log := &lockedBuffer{}
	serve := exec.Command(headscale, "-c", cfg, "serve")
	serve.Stdout, serve.Stderr = log, log
	if err := serve.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = serve.Process.Kill()
		_ = serve.Wait()
		if t.Failed() {
			t.Logf("control server:\n%s", log.String())
		}
	})
	ask := func(args ...string) string {
		out, err := exec.Command(headscale, append([]string{"-c", cfg}, args...)...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	waitRealCore(t, "the control server has a user", 40*time.Second, func() bool {
		ask("users", "create", "u")
		return strings.Contains(ask("users", "list", "-o", "json"), `"u"`)
	})
	var key string
	waitRealCore(t, "the control server gives a key", 20*time.Second, func() bool {
		var answer struct{ Key string }
		_ = json.Unmarshal([]byte(ask("preauthkeys", "create", "-u", "1", "--reusable", "-o", "json")), &answer)
		key = answer.Key
		return key != ""
	})
	address := func(host string) string {
		var nodes []struct {
			Name        string
			GivenName   string   `json:"given_name"`
			IPAddresses []string `json:"ip_addresses"`
			Online      bool
		}
		_ = json.Unmarshal([]byte(ask("nodes", "list", "-o", "json")), &nodes)
		for _, n := range nodes {
			if (n.GivenName == host || n.Name == host) && len(n.IPAddresses) > 0 {
				return n.IPAddresses[0]
			}
		}
		return ""
	}

	// The other device of the tailnet.
	l := newRealCoreLauncher(t)
	installRealCore(t, l.ac, "")
	peerProxy := freeRealCorePort(t)
	raw, _ := json.Marshal(map[string]any{
		"log": map[string]any{"level": "info"},
		"endpoints": []any{map[string]any{"type": "tailscale", "tag": "ts", "control_url": control, "auth_key": key,
			"hostname": "peer", "state_directory": filepath.Join(dir, "peer")}},
		"inbounds":  []any{map[string]any{"type": "mixed", "listen": "127.0.0.1", "listen_port": peerProxy}},
		"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
		"route":     map[string]any{"final": "ts"},
	})
	runCoreConfig(t, l.ac.FileService.SingboxPath, "peer.json", raw)

	for _, version := range []string{constants.RequiredCoreVersion, constants.PreviewCoreVersion} {
		for name, fromSubscription := range map[string]bool{"own": false, "subscription": true} {
			t.Run(version+" "+name, func(t *testing.T) {
				host := fmt.Sprintf("%s-%d", name, freeRealCorePort(t))
				site := startNamedSite(t, host)
				built := startLauncherNode(t, version, map[string]any{"type": "tailscale", "control_url": control, "auth_key": key,
					"hostname": host, "ssh_server": map[string]any{"enabled": true}}, fromSubscription, "direct-out", freeRealCorePort(t))
				var ip string
				waitRealCore(t, "the device is in the tailnet", 60*time.Second, func() bool { ip = address(host); return ip != "" })
				waitRealCore(t, "the other device reaches it", 90*time.Second, func() bool {
					return siteThrough(peerProxy, fmt.Sprintf("%s:%d", ip, site)) == host
				})
				var banner string
				for deadline := time.Now().Add(20 * time.Second); banner == "" && time.Now().Before(deadline); {
					banner = firstLineThrough(peerProxy, ip+":22")
					time.Sleep(300 * time.Millisecond)
				}
				t.Logf("port 22 of %s says %q", name, banner)
				if got := strings.HasPrefix(banner, "SSH-"); got == fromSubscription {
					t.Errorf("SSH answers = %v", got)
				}
				if strings.Contains(built, "ssh_server") == fromSubscription {
					t.Errorf("ssh_server in the config = %v", !fromSubscription)
				}
			})
		}
	}
}

// TestRealCoreMasqueIngress — a connection the far end of a MASQUE tunnel opens
// reaches this computer only without the preset «Tunnel ingress».
func TestRealCoreMasqueIngress(t *testing.T) {
	requireRealCoreTest(t)
	version := constants.PreviewCoreVersion // the old core opens nothing from this tunnel
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "example.org"}, DNSNames: []string{"example.org"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))

	for name, closed := range map[string]bool{"without the preset": false, "with the preset": true} {
		t.Run(name, func(t *testing.T) {
			l := newRealCoreLauncher(t)
			installRealCore(t, l.ac, version)
			port, farProxy, ownProxy := freeRealCorePort(t), freeRealCorePort(t), freeRealCorePort(t)
			site := startNamedSite(t, "this computer")
			raw, _ := json.Marshal(map[string]any{
				"log": map[string]any{"level": "debug"},
				"endpoints": []any{map[string]any{"type": "masque-server", "tag": "far", "listen": "127.0.0.1", "listen_port": port,
					"users": []any{map[string]any{"username": "u", "password": "p"}}, "address": []string{"10.8.0.1/24"},
					"tls": map[string]any{"enabled": true, "server_name": "example.org", "certificate": []string{certPEM}, "key": []string{keyPEM}}}},
				"inbounds":  []any{map[string]any{"type": "mixed", "tag": "in", "listen": "127.0.0.1", "listen_port": farProxy}},
				"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
				"route": map[string]any{"rules": []any{map[string]any{"inbound": "in", "outbound": "far"},
					map[string]any{"ip_cidr": "203.0.113.7/32", "outbound": "direct", "override_address": "127.0.0.1"}}, "final": "direct"},
			})
			runCoreConfig(t, l.ac.FileService.SingboxPath, "far.json", raw)
			num, after := 940, 950 // «Private IPs» is on for everybody and leads to this computer
			startLauncherNode(t, version, map[string]any{"type": "masque-client", "server": "127.0.0.1", "server_port": port,
				"username": "u", "password": "p", "tls": map[string]any{"enabled": true, "server_name": "example.org", "certificate": []string{certPEM}}},
				true, "node", ownProxy, state.Rule{Kind: state.RuleKindPreset, Ref: "tunnel-ingress", Enabled: closed, Num: &num},
				state.Rule{Kind: state.RuleKindPreset, Ref: "private-ips", Enabled: true, Num: &after})
			waitRealCore(t, "the tunnel works", 40*time.Second, func() bool {
				return siteThrough(ownProxy, fmt.Sprintf("203.0.113.7:%d", site)) == "this computer"
			})
			reached := false
			for deadline := time.Now().Add(15 * time.Second); !reached && time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
				reached = siteThrough(farProxy, fmt.Sprintf("10.8.0.2:%d", site)) == "this computer"
			}
			if reached == closed {
				t.Errorf("the far end reaches a service of this computer = %v", reached)
			}
		})
	}
}

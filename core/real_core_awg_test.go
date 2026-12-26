package core

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/state"
)

func wgKeyPair(t *testing.T) (private, public string) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(key.Bytes()), base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

// startCoreConfig runs the core until the end of the test.
func startCoreConfig(t *testing.T, binary, path string) {
	t.Helper()
	out := &lockedBuffer{}
	cmd := exec.Command(binary, "run", "-c", path, "-D", t.TempDir())
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("core with %s:\n%s", filepath.Base(path), stripANSI(out.String()))
		}
	})
}

// startNamedSite — a site on this machine that answers with its name.
func startNamedSite(t *testing.T, name string) int {
	t.Helper()
	port := freeRealCorePort(t)
	srv := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", port), Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, name)
	})}
	go func() { _ = srv.ListenAndServe() }()
	t.Cleanup(func() { _ = srv.Close() })
	return port
}

// TestRealCoreAWGPacketLine — a line I1–I5 the core cannot read used to stop the
// whole VPN at the start. The launcher leaves the line out, and the server is
// reached through the tunnel without it: two cores, one of them on the config of
// the launcher.
func TestRealCoreAWGPacketLine(t *testing.T) {
	requireRealCoreTest(t)
	versions := []string{""}
	if v := os.Getenv("REAL_CORE_PREVIOUS"); v != "" {
		versions = append(versions, v)
	}
	const good = "<b 0x000100002112a442><r 12>"
	for _, version := range versions {
		for name, lines := range map[string]map[string]string{
			"good lines":           {"i1": good, "i2": "<t><rc 5>"},
			"unknown tag":          {"i1": good, "i3": "<zz>"},
			"packet counter":       {"i1": good, "i3": "<c>"},
			"the only line is bad": {"i1": "<b zz>"},
			"every form":           {"i1": "<b ABcd><b 0x01 rest><r 0><rc 10><rd 10><t>", "i2": "text", "i3": "<d><ds><dz 2>", "i4": "<r +5>", "i5": "<t 5>"},
			"line break":           {"i1": "<r 8>\nlisten_port=1"},
		} {
			t.Run(strings.TrimSpace(version+" "+name), func(t *testing.T) { runAWGPacketLine(t, version, lines) })
		}
	}
}

func runAWGPacketLine(t *testing.T, version string, lines map[string]string) {
	captureLauncherLog(t)
	l := newRealCoreLauncher(t)
	installRealCore(t, l.ac, version)
	binary := l.ac.FileService.SingboxPath
	mixed, wgPort, site := freeRealCorePort(t), freeRealCorePort(t), startNamedSite(t, "through the tunnel")
	private, public := wgKeyPair(t)
	serverPrivate, serverPublic := wgKeyPair(t)
	node := func(keys map[string]any) map[string]any {
		for k, v := range map[string]any{"type": "wireguard", "mtu": 1280, "jc": 4, "jmin": 40, "jmax": 70, "s1": 15, "s2": 33,
			"h1": 1234567, "h2": 2345678, "h3": 3456789, "h4": 4567890} {
			keys[k] = v
		}
		return keys
	}
	serverPath := filepath.Join(t.TempDir(), "server.json")
	raw, _ := json.Marshal(map[string]any{
		"log": map[string]any{"level": "debug"},
		"endpoints": []any{node(map[string]any{"tag": "in", "private_key": serverPrivate, "address": []string{"10.9.0.1/32"}, "listen_port": wgPort,
			"peers": []any{map[string]any{"public_key": public, "allowed_ips": []string{"10.9.0.2/32"}}}})},
		"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
	})
	if err := os.WriteFile(serverPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	startCoreConfig(t, binary, serverPath)

	client := node(map[string]any{"private_key": private, "address": []string{"10.9.0.2/32"},
		"peers": []any{map[string]any{"address": "127.0.0.1", "port": wgPort, "public_key": serverPublic, "allowed_ips": []string{"0.0.0.0/0"}}}})
	for k, v := range lines {
		client[k] = v
	}
	body, _ := json.Marshal(client)
	src := state.NewServerSource("awg", body)
	src.ID, src.Label = state.MakeULID(), "awg"
	s := state.New()
	s.Sources = append(s.Sources, src)
	s.Directions = realCoreDirections()
	s.Vars = []state.SettingVar{
		{Name: "tun", Value: "false"}, {Name: "enable_proxy_in", Value: "true"},
		{Name: "proxy_in_listen_port", Value: fmt.Sprint(mixed)}, {Name: "proxy_in_auth_enabled", Value: "false"},
		{Name: "clash_api", Value: fmt.Sprintf("127.0.0.1:%d", freeRealCorePort(t))}, {Name: "clash_secret", Value: "test-secret"},
		{Name: "route_final", Value: "awg"},
	}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	if err := l.ac.RebuildConfigIfDirty(true); err != nil {
		t.Fatalf("build: %v", err)
	}
	// A socket bound to the network card does not reach the server on this machine.
	var built map[string]any
	if raw, err := os.ReadFile(l.configPath); err != nil || json.Unmarshal(raw, &built) != nil {
		t.Fatalf("config.json: %v", err)
	}
	delete(built["route"].(map[string]any), "auto_detect_interface")
	raw, _ = json.Marshal(built)
	clientPath := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(clientPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	startCoreConfig(t, binary, clientPath)
	proxied := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true,
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", mixed)})}}
	var last error
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		resp, err := proxied.Get(fmt.Sprintf("http://10.9.0.1:%d/", site))
		if last = err; err != nil {
			continue
		}
		got, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(got) == "through the tunnel" {
			return
		}
		last = fmt.Errorf("%s %q", resp.Status, got)
	}
	t.Fatalf("no answer through the tunnel: %v\n%s", last, raw)
}

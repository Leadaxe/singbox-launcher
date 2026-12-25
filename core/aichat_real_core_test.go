package core

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// TestChatThroughRealCore — a request of the chat goes through a running core
// without TUN and leaves by its outbound; with the core stopped it goes
// directly. It starts a core, so it runs in CI only: CHAT_TEST_CORE is the path to
// the binary, and chat-core.example leads to 127.0.0.1 there.
func TestChatThroughRealCore(t *testing.T) {
	binary := os.Getenv("CHAT_TEST_CORE")
	if binary == "" {
		t.Skip("CHAT_TEST_CORE is not set")
	}
	const host, exit = "chat-core.example", "marked-exit"
	freePort := func() int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = l.Close() }()
		return l.Addr().(*net.TCPAddr).Port
	}
	mixed, api := freePort(), freePort()

	// While a request is being answered its connection is in the list of the core.
	seen := make(chan string, 4)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		found := string(body) + ": not in the core"
		if resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/connections", api)); err == nil {
			var list struct {
				Connections []struct {
					Chains   []string `json:"chains"`
					Metadata struct {
						Host string `json:"host"`
						Type string `json:"type"`
					} `json:"metadata"`
				} `json:"connections"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&list)
			_ = resp.Body.Close()
			for _, c := range list.Connections {
				if c.Metadata.Host == host {
					found = string(body) + ": " + strings.Join(c.Chains, ",") + " " + c.Metadata.Type
				}
			}
		}
		seen <- found
		time.Sleep(100 * time.Millisecond) // no model answers at once
	}))
	defer server.Close()

	data := t.TempDir()
	path := platform.GetConfigPath(paths.DataDir(data))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`{
		"log": {"level": "info"},
		"dns": {"servers": [{"type": "local", "tag": "local"}]},
		"inbounds": [{"type": "mixed", "tag": "proxy-in", "listen": "127.0.0.1", "listen_port": %d, "users": [{"username": "me", "password": "p:w"}]}],
		"outbounds": [{"type": "direct", "tag": "direct-out"}, {"type": "direct", "tag": %q}],
		"route": {"final": %q, "default_domain_resolver": "local"},
		"experimental": {"clash_api": {"external_controller": "127.0.0.1:%d"}}
	}`, mixed, exit, exit, api)
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	core := exec.Command(binary, "run", "-c", path, "-D", data)
	core.Stdout, core.Stderr = &log, &log
	if err := core.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			_ = core.Process.Kill()
			_ = core.Wait()
		}
	}
	defer stop()
	for began := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		if conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", mixed)); err == nil {
			_ = conn.Close()
			break
		}
		if time.Since(began) > 20*time.Second {
			stop()
			t.Fatalf("the core has not started:\n%s", log.String())
		}
	}

	ac := &AppController{
		RunningState: &RunningState{running: true},
		FileService:  &services.FileService{Layout: paths.Layout{Data: paths.DataDir(data)}},
		APIService:   &services.APIService{BaseURL: fmt.Sprintf("http://127.0.0.1:%d", api), Enabled: true},
	}
	transport := aiChatTransport()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // a server of the test
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	address := &url.URL{Scheme: "https", Host: net.JoinHostPort(host, port), Path: "/v1/chat"}
	ask := func(name string, lastResort bool, want string, wantWay aichat.PathKind) {
		t.Helper()
		client := &http.Client{Transport: newAIChatRoundTripper(transport, ac.aiChatProxy, lastResort).tellingWay(ac.aiChatWay), Timeout: 30 * time.Second}
		ctx, way := aichat.Traced(context.Background())
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, address.String(), strings.NewReader(name))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_ = resp.Body.Close()
		got := <-seen
		t.Log(got)
		if !strings.HasPrefix(got, name+": "+want) {
			t.Errorf("got %q, want %q", got, want)
		}
		// The core finds the connection by its port; the exit of the test is a
		// direct one.
		if kind, _ := way(); kind != wantWay {
			t.Errorf("%s: the way is %q, want %q", name, kind, wantWay)
		}
	}
	if way := ac.aiChatPath(address.String()); way != aichat.PathVPN {
		t.Errorf("the way is %q", way)
	}
	ask("own model", false, exit, aichat.PathDirect)
	ask("chat server", true, exit, aichat.PathDirect)
	stop()
	ask("own model, no core", false, "not in the core", aichat.PathOutside)
	ask("chat server, no core", true, "not in the core", aichat.PathOutside)
}

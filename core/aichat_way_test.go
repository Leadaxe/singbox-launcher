package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/traffic"
)

// TestWayOfARequest — the way is that of the very connection of the request, by
// its local port: a pool gives another server to every connection. A lost request
// through a group names no server, one through the server the person chose does.
func TestWayOfARequest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const text = `{"outbounds":[
		{"type":"direct","tag":"direct-out"},{"type":"vless","tag":"A"},{"type":"vless","tag":"B"},
		{"type":"urltest","tag":"auto","outbounds":["A","B","C"],"balancer":{"pool":2}},
		{"type":"urltest","tag":"all","outbounds":["A","B","C"],"balancer":{"pool":10}},
		{"type":"urltest","tag":"fast","outbounds":["A","B"]},
		{"type":"selector","tag":"AI NL","outbounds":["auto","A"]}],"endpoints":[{"type":"wireguard","tag":"W"}]}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	outbounds, err := config.OutboundsByTag(path)
	if err != nil {
		t.Fatal(err)
	}
	conn := func(port string, start int64, chain ...string) traffic.ClashConn {
		return traffic.ClashConn{Chains: chain, Start: time.Unix(start, 0), Metadata: traffic.ClashConnMeta{Network: "tcp", SourcePort: port}}
	}
	other := conn("999", 9, "B", "auto", "AI NL")
	for _, x := range []struct {
		name string
		conn traffic.ClashConn
		lost bool
		kind aichat.PathKind
		exit *aichat.PathExit
	}{
		{"a pool", conn("5", 1, "A", "auto", "AI NL"), false, aichat.PathVPN, &aichat.PathExit{Server: "A", Direction: "AI NL", Pool: 2}},
		{"a pool larger than the group", conn("5", 1, "A", "all"), false, aichat.PathVPN, &aichat.PathExit{Server: "A", Direction: "all", Pool: 3}},
		{"lost in a pool", conn("5", 1, "A", "auto", "AI NL"), true, aichat.PathVPN, &aichat.PathExit{Direction: "AI NL", Pool: 2}},
		{"lost in an auto group", conn("5", 1, "A", "fast"), true, aichat.PathVPN, &aichat.PathExit{Direction: "fast"}},
		{"lost, chosen by the person", conn("5", 1, "A", "AI NL"), true, aichat.PathVPN, &aichat.PathExit{Server: "A", Direction: "AI NL"}},
		{"a rule leads to a server", conn("5", 1, "W"), true, aichat.PathVPN, &aichat.PathExit{Server: "W"}},
		{"a rule leads past the VPN", conn("5", 1, "direct-out", "AI NL"), false, aichat.PathDirect, nil},
		{"not in the list", conn("6", 1, "A"), false, "", nil},
	} {
		kind, exit := wayOf([]traffic.ClashConn{conn("5", 0, "B", "fast"), other, x.conn}[btoi(x.name != "a pool"):], outbounds, "5", x.lost)
		if kind != x.kind || !reflect.DeepEqual(exit, x.exit) {
			t.Errorf("%s: %q %+v", x.name, kind, exit)
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestWayIsToldByTheTransport — through the local proxy of a core the exit is
// asked of the core by the port of the connection while it is open; the proxy not
// there — the request went past the VPN and it is said so; without the VPN the
// core is not asked. TUN does not take what stays on this computer.
func TestWayIsToldByTheTransport(t *testing.T) {
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		if os.Getenv(name) != "" {
			t.Skip("a proxy in the environment")
		}
	}
	// A connection ends with the answer, and a core with a Clash API forgets it.
	var open atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		open.Store(true)
		time.Sleep(100 * time.Millisecond)
		open.Store(false)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	proxy := newFakeCoreProxy(t, server.Listener.Addr().String())
	asked := 0
	ports := make(chan string, 4)
	clash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		list := []map[string]any{}
		for open.Load() && len(ports) > 0 {
			list = append(list, map[string]any{"id": "x", "start": time.Now(), "chains": []string{"A", "AI NL"},
				"metadata": map[string]any{"network": "tcp", "sourcePort": <-ports}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"connections": list})
	}))
	defer clash.Close()

	data := t.TempDir()
	path := platform.GetConfigPath(paths.DataDir(data))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(inbounds string) {
		t.Helper()
		text := `{"inbounds":[` + inbounds + `],"outbounds":[{"type":"vless","tag":"A"},{"type":"selector","tag":"AI NL","outbounds":["A"]}]}`
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	state := &RunningState{running: true}
	ac := &AppController{RunningState: state, FileService: &services.FileService{Layout: paths.Layout{Data: paths.DataDir(data)}},
		APIService: &services.APIService{BaseURL: clash.URL, Enabled: true}}
	direct := aiChatTransport()
	direct.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	direct.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a server of the test
	direct.DialContext = aiChatDialer(func(ctx context.Context, network, to string) (net.Conn, error) {
		if strings.HasPrefix(to, "model.example") {
			to = server.Listener.Addr().String()
		}
		conn, err := (&net.Dialer{}).DialContext(ctx, network, to)
		if err == nil && to == proxy.Addr().String() {
			_, port, _ := net.SplitHostPort(conn.LocalAddr().String())
			ports <- port
		}
		return conn, err
	})
	model := newAIChatRoundTripper(direct, ac.aiChatProxy, false).tellingWay(ac.aiChatWay)

	var got aichat.PathKind
	var exit *aichat.PathExit
	ask := func() {
		t.Helper()
		asked = 0
		got, exit = "", nil
		ctx, way := aichat.Traced(context.Background())
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://model.example/v1", strings.NewReader("hello"))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := (&http.Client{Transport: model}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		got, exit = way()
	}
	mixed := func(l net.Listener) string {
		return fmt.Sprintf(`{"type":"mixed","listen":"127.0.0.1","listen_port":%d}`, l.Addr().(*net.TCPAddr).Port)
	}
	write(mixed(proxy))
	ask()
	if got != aichat.PathVPN || !reflect.DeepEqual(exit, &aichat.PathExit{Server: "A", Direction: "AI NL"}) {
		t.Errorf("through the proxy: %q %+v", got, exit)
	}
	closed := newFakeCoreProxy(t, "")
	_ = closed.Close()
	write(mixed(closed))
	if ask(); got != aichat.PathOutside || asked != 0 {
		t.Errorf("nobody on the port: %q, the core was asked %d times", got, asked)
	}
	state.running = false
	write(mixed(proxy))
	if ask(); got != "" || asked != 0 {
		t.Errorf("without the VPN: %q, asked %d", got, asked)
	}
	state.running = true
	write(`{"type":"tun"}`)
	if way := ac.aiChatPath("http://localhost:11434/v1"); way != aichat.PathOutside {
		t.Errorf("a model on this computer with TUN: %q", way)
	}
	if way := ac.aiChatPath((&url.URL{Scheme: "https", Host: "model.example"}).String()); way != aichat.PathVPN {
		t.Errorf("TUN: %q", way)
	}
}

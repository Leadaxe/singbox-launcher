package core

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// fakeCoreProxy — a local proxy of the core: takes CONNECT, leads everything to
// target ("" — the VPN is dead: the connection is closed).
type fakeCoreProxy struct {
	net.Listener
	target string
	mu     sync.Mutex
	asked  []string // host and Proxy-Authorization
}

func newFakeCoreProxy(t *testing.T, target string) *fakeCoreProxy {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeCoreProxy{Listener: l, target: target}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go p.serve(conn)
		}
	}()
	return p
}

func (p *fakeCoreProxy) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	in := bufio.NewReader(conn)
	r, err := http.ReadRequest(in)
	if err != nil {
		return
	}
	p.mu.Lock()
	p.asked = append(p.asked, r.Method+" "+r.Host+" "+r.Header.Get("Proxy-Authorization"))
	p.mu.Unlock()
	_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
	if p.target == "" {
		return
	}
	out, err := net.Dial("tcp", p.target)
	if err != nil {
		return
	}
	defer func() { _ = out.Close() }()
	go func() { _, _ = io.Copy(out, in) }()
	_, _ = io.Copy(conn, out)
}

func (p *fakeCoreProxy) take() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.asked
	p.asked = nil
	return out
}

func writeConfig(t *testing.T, inbounds string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"inbounds":[`+inbounds+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestChatGoesThroughLocalProxy — with the VPN on and no TUN the chat and the own
// model go through the local proxy of the core, with its port and its password; the
// chat server is reached directly when the VPN has no way to it, the model is not;
// without the proxy both go directly, and a message is delivered once.
func TestChatGoesThroughLocalProxy(t *testing.T) {
	var got []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, string(body))
	}))
	defer server.Close()
	address := server.Listener.Addr().String()
	direct := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} //nolint:gosec // a server of the test
	var dialer net.Dialer
	proxies := map[string]bool{}
	direct.DialContext = nil
	direct.Dial = func(network, to string) (net.Conn, error) { //nolint:staticcheck // the test needs no context
		if !proxies[to] { // any host without the proxy is the server
			to = address
		}
		return dialer.Dial(network, to)
	}

	ask := func(inbounds string, lastResort bool) error {
		t.Helper()
		got = nil
		proxy, err := config.LocalHTTPProxy(writeConfig(t, inbounds))
		if err != nil {
			t.Fatal(err)
		}
		if proxy != nil {
			proxies[proxy.Host] = true
		}
		client := &http.Client{Transport: newAIChatRoundTripper(direct, func(*url.URL) *url.URL { return proxy }, lastResort)}
		resp, err := client.Post("https://model.example/v1/chat", "application/json", strings.NewReader("hello"))
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}
	mixed := func(p *fakeCoreProxy, more string) string {
		return fmt.Sprintf(`{"type":"mixed","listen":"0.0.0.0","listen_port":%d%s}`, p.Addr().(*net.TCPAddr).Port, more)
	}
	delivered := func(name string, err error, want bool) {
		t.Helper()
		if (err == nil) != want || len(got) != map[bool]int{true: 1, false: 0}[want] || want && got[0] != "hello" {
			t.Errorf("%s: %v, the server got %q", name, err, got)
		}
	}

	alive := newFakeCoreProxy(t, address)
	delivered("proxy", ask(mixed(alive, ""), false), true)
	if asked := alive.take(); len(asked) != 1 || !strings.HasPrefix(asked[0], "CONNECT model.example:443") {
		t.Errorf("the proxy was asked %q", asked)
	}
	delivered("password", ask(mixed(alive, `,"users":[{"username":"me","password":"p:w"}]`), false), true)
	if asked, auth := alive.take(), base64.StdEncoding.EncodeToString([]byte("me:p:w")); len(asked) != 1 || !strings.HasSuffix(asked[0], "Basic "+auth) {
		t.Errorf("the proxy with a password was asked %q", asked)
	}
	delivered("no proxy in the config", ask(`{"type":"direct","listen_port":1}`, false), true)
	if asked := alive.take(); len(asked) != 0 {
		t.Errorf("a proxy that is off was asked %q", asked)
	}

	dead := newFakeCoreProxy(t, "")
	delivered("chat server, dead VPN", ask(mixed(dead, ""), true), true)
	delivered("model, dead VPN", ask(mixed(dead, ""), false), false)
	if asked := dead.take(); len(asked) != 2 {
		t.Errorf("the dead proxy was asked %q", asked)
	}
	closed := newFakeCoreProxy(t, "")
	_ = closed.Close()
	delivered("chat server, nobody on the port", ask(mixed(closed, ""), true), true)
	delivered("model, nobody on the port", ask(mixed(closed, ""), false), true)

	two := `{"type":"mixed","listen":"127.0.0.1","listen_port":1},{"type":"http","listen":"::1","listen_port":2,"set_system_proxy":true},{"type":"socks","listen_port":3}`
	if p, err := config.LocalHTTPProxy(writeConfig(t, two)); err != nil || p == nil || p.String() != "http://[::1]:2" {
		t.Errorf("the system proxy comes first: %v %v", p, err)
	}
	for host, home := range map[string]bool{"localhost": true, "127.0.0.1": true, "192.168.1.5": true, "nas.local": true, "model.example": false, "8.8.8.8": false} {
		if isHomeHost(host) != home {
			t.Errorf("%s: home %v", host, !home)
		}
	}
}

// TestChatPathFollowsTheVPN — when the chat takes the local proxy and what the
// window says of the way.
func TestChatPathFollowsTheVPN(t *testing.T) {
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		if os.Getenv(name) != "" {
			t.Skip("a proxy in the environment")
		}
	}
	const mixed = `{"type":"mixed","listen":"127.0.0.1","listen_port":17891}`
	const model = "https://model.example/v1"
	for _, x := range []struct {
		name, inbounds, address string
		running                 bool
		proxy                   string
		path                    aichat.PathKind
	}{
		{"proxy mode", mixed, model, true, "http://127.0.0.1:17891", aichat.PathVPN},
		{"TUN", mixed + `,{"type":"tun"}`, model, true, "", aichat.PathVPN},
		{"VPN off", mixed, model, false, "", aichat.PathVPNOff},
		{"no proxy, no TUN", `{"type":"direct"}`, model, true, "", aichat.PathOutside},
		{"a model at home", mixed, "http://192.168.1.5:11434/v1", true, "", aichat.PathOutside},
	} {
		data := t.TempDir()
		path := platform.GetConfigPath(paths.DataDir(data))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"inbounds":[`+x.inbounds+`]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		ac := &AppController{
			RunningState: &RunningState{running: x.running},
			FileService:  &services.FileService{Layout: paths.Layout{Data: paths.DataDir(data)}},
		}
		address, _ := url.Parse(x.address)
		got := ""
		if p := ac.aiChatProxy(address); p != nil {
			got = p.String()
		}
		if way := ac.aiChatPath(x.address); got != x.proxy || way != x.path {
			t.Errorf("%s: proxy %q, way %q; want %q, %q", x.name, got, way, x.proxy, x.path)
		}
	}
}

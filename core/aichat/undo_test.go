package aichat

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// guardedLauncher — a launcher whose settings are the list of applied calls:
// the local API, the snapshots and the VPN.
type guardedLauncher struct {
	fakeAPI
	mu        sync.Mutex
	settings  string
	snapshots map[string]string
	vpn       VPNMark
	password  bool
	note      string // what a restore did not bring back
	refuse    error  // of a restore
}

func (g *guardedLauncher) Help() []Route {
	r := func(method, path string, class CallClass) Route {
		return Route{Method: method, Path: path, Class: string(class)}
	}
	return []Route{
		r("POST", "/state/rules", ClassChange), r("POST", startPath, ClassChange), r("POST", stopPath, ClassChange),
		r("POST", "/state/broken", ClassChange), r("POST", rebuildPath, ClassChange),
		r("POST", "/remote/machines/{id}/deploy", ClassDangerous),
	}
}

func (g *guardedLauncher) Call(ctx context.Context, method, path string, body []byte) (int, string, []byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch strings.Split(path, "?")[0] {
	case "/state/rules":
		g.settings += string(body)
	case startPath:
		g.vpn = VPNMark{On: true, Starts: g.vpn.Starts + 1}
	case stopPath:
		g.vpn.On = false
	case "/state/broken":
		return 400, "application/json", []byte(`{"error":"no"}`)
	}
	return g.fakeAPI.Call(ctx, method, path, body)
}

func (g *guardedLauncher) now() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.settings
}

func (g *guardedLauncher) set(s string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.settings = s
}

func (g *guardedLauncher) Take(name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.snapshots[name] = g.settings
	return nil
}

func (g *guardedLauncher) Restore(name string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refuse != nil {
		return "", g.refuse
	}
	s, ok := g.snapshots[name]
	if !ok {
		return "", errors.New("no such snapshot")
	}
	g.settings = s
	return g.note, nil
}

func (g *guardedLauncher) Has(name string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.snapshots[name]
	return ok
}

func (g *guardedLauncher) Delete(name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.snapshots, name)
	return nil
}

func (g *guardedLauncher) Print() (SettingsPrint, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return SettingsPrint{Settings: "s:" + g.settings, VPNOn: g.vpn.On}, nil
}

func (g *guardedLauncher) VPN() VPNMark {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.vpn
}

func (g *guardedLauncher) Applied() bool        { return false }
func (g *guardedLauncher) MayAskPassword() bool { return g.password }

// cutServer — the chat server with a link that breaks: ping gives the answers
// to the checks one by one, the last one stays.
type cutServer struct {
	fakeServer
	pingMu sync.Mutex
	pings  []bool
}

func (s *cutServer) link(answers ...bool) {
	s.pingMu.Lock()
	defer s.pingMu.Unlock()
	s.pings = answers
}

func (s *cutServer) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet {
		return s.fakeServer.RoundTrip(r)
	}
	if r.URL.Path != pathHealth {
		return nil, errors.New("no relay")
	}
	s.pingMu.Lock()
	defer s.pingMu.Unlock()
	ok := s.pings[0]
	if len(s.pings) > 1 {
		s.pings = s.pings[1:]
	}
	if !ok {
		return nil, errors.New("no connection")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Request: r}, nil
}

// TestLostLinkUndoesChanges — a change that cuts the chat off from its server
// is undone by itself and the assistant is told so; the changes of the person
// are never erased silently; a batch that broke with the VPN off gets it back.
func TestLostLinkUndoesChanges(t *testing.T) {
	launcher := &guardedLauncher{settings: "own;", snapshots: map[string]string{}, vpn: VPNMark{On: true, Starts: 1}}
	server := &cutServer{pings: []bool{true}}
	c := New(Options{
		API: launcher, Guard: launcher, Transport: server, Layout: paths.Layout{Data: paths.DataDir(t.TempDir())},
		Host: Host{Version: "test", Locale: func() string { return "en" }},
	})
	t.Cleanup(c.Close)
	ms := time.Millisecond
	c.times = guardTimes{pingEvery: ms, pingFor: ms, networkEvery: ms, networkFor: ms, lateEvery: time.Hour, vpnGrace: ms, vpnFor: time.Second, undoFor: time.Hour}
	c.network = func() bool { return true }
	c.Load()
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	idle := func(v View) bool { return !v.Busy && v.CanWrite }
	waitFor(t, c, "the greeting", func(v View) bool { return idle(v) && len(server.all()) == 1 })
	sent := func() string { all := server.all(); return all[len(all)-1] }
	step := func(items ...any) {
		t.Helper()
		n := len(server.all())
		server.script(answerOf(false, items...), answerOf(true))
		if !c.Send("go") {
			t.Fatal("the message was not taken")
		}
		waitFor(t, c, "the end of the step", func(v View) bool { return idle(v) && len(server.all()) == n+2 })
	}
	rule := func(text string) any { return callItem("POST", "/state/rules", text) }

	// Saved only, the VPN still works on the old config: the link is not to
	// blame on the change, nothing is undone.
	server.link(true, false, false, false, true)
	step(runItem("b1", rule("one;")))
	if launcher.now() != "own;one;" || strings.Contains(sent(), "rolled_back") {
		t.Fatalf("a change that is not in force was undone: %q %s", launcher.now(), sent())
	}
	if !strings.Contains(sent(), `"snapshots":true`) {
		t.Error("the step does not say that there are snapshots")
	}

	// The restart puts both to work and the link is gone: both are undone.
	server.link(true, false, false, false, true)
	step(runItem("b2", rule("two;"), callItem("POST", stopPath, nil), callItem("POST", startPath, nil)))
	if launcher.now() != "own;" {
		t.Errorf("the settings after the lost link: %q", launcher.now())
	}
	for _, want := range []string{`"rolled_back":true`, `"rollback_reason":"no_connection"`, `"type":"undone_all"`, `"runs":["b1"]`} {
		if !strings.Contains(sent(), want) {
			t.Errorf("the assistant is not told %s: %s", want, sent())
		}
	}

	// The person changed the settings while the link was being waited for: asked.
	launcher.set("own;mine;")
	server.link(true, false, false, false, true)
	c.mu.Lock()
	c.times.vpnGrace = 200 * ms
	c.mu.Unlock()
	go func() {
		for !strings.Contains(launcher.now(), "three;") || launcher.VPN().Starts < 3 {
			time.Sleep(ms)
		}
		time.Sleep(100 * ms)
		launcher.set(launcher.now() + "more;")
	}()
	step(runItem("b3", rule("three;"), callItem("POST", stopPath, nil), callItem("POST", startPath, nil)))
	if launcher.now() != "own;mine;three;more;" || !strings.Contains(sent(), `"rolled_back":false`) {
		t.Errorf("the edits of the person were erased or the assistant was told wrong: %q %s", launcher.now(), sent())
	}

	// No link before the batch: nothing to undo for.
	c.NewConversation()
	server.link(false)
	step(runItem("b1", rule("four;")))
	if !strings.HasSuffix(launcher.now(), "four;") || !strings.Contains(sent(), `"rollback_reason":"was_offline"`) {
		t.Errorf("a batch without a link: %q %s", launcher.now(), sent())
	}

	// The batch turned the VPN off and broke: the launcher turns it on, but not
	// where the system would ask for a password.
	server.link(true)
	broken := func(id string) any {
		return runItem(id, callItem("POST", stopPath, nil), callItem("POST", "/state/broken", nil), callItem("POST", startPath, nil))
	}
	step(broken("b2"))
	if !launcher.VPN().On || !strings.Contains(sent(), `"connection_restored":true`) {
		t.Errorf("the VPN is not back: %+v %s", launcher.VPN(), sent())
	}
	launcher.password = true
	step(broken("b3"))
	if launcher.VPN().On || !strings.Contains(sent(), `"connection_restored":false`) || !strings.Contains(sent(), NotePassword) {
		t.Errorf("the VPN was started with a password: %+v %s", launcher.VPN(), sent())
	}
}

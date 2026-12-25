package aichat

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// heldAPI — a local API whose calls may be held: the launcher is closed in the
// middle of them.
type heldAPI struct {
	mu   sync.Mutex
	hold chan struct{} // nil — answers at once
	made []string
}

func (a *heldAPI) Help() []Route {
	return []Route{
		{Method: "GET", Path: "/state/{name}", Class: "read"}, {Method: "GET", Path: "/logs", Class: "read"},
		{Method: "GET", Path: "/backup/export", Class: "read"}, {Method: "POST", Path: "/state/rules", Class: "change"},
	}
}

func (a *heldAPI) Call(_ context.Context, method, path string, _ []byte) (int, string, []byte) {
	a.mu.Lock()
	a.made = append(a.made, method+" "+path)
	hold := a.hold
	a.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return 200, "application/json", []byte(`{"ok":true}`)
}

func (a *heldAPI) block(hold chan struct{}) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hold, a.made = hold, nil
}

func (a *heldAPI) calls() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.made...)
}

// countedServer — every request that leaves, not only the steps.
type countedServer struct {
	fakeServer
	countMu sync.Mutex
	count   int
}

func (s *countedServer) RoundTrip(r *http.Request) (*http.Response, error) {
	s.countMu.Lock()
	s.count++
	s.countMu.Unlock()
	if r.Body == nil {
		r.Body = http.NoBody
	}
	return s.fakeServer.RoundTrip(r)
}

func (s *countedServer) total() int {
	s.countMu.Lock()
	defer s.countMu.Unlock()
	return s.count
}

// TestInterruptedReads — reads cut short by the end of the launcher go on once,
// when the window is opened and not before; cut short again, they go on again
// and are sent once. What changes something, was stopped or is not allowed any
// more does not go on.
func TestInterruptedReads(t *testing.T) {
	const settle = 60 * time.Millisecond
	reads := runItem("b1", callItem("GET", "/state/a", nil), callItem("GET", "/logs", nil))
	config := map[string]any{"type": "request", "what": []any{"config"}, "why": "to look"}
	set := func(change func(*Permissions)) func(*Controller) {
		return func(c *Controller) {
			p := Permissions{Logs: true, Config: true, Change: true, API: true, Keys: true}
			change(&p)
			c.SetPermissions(p)
		}
	}
	keep := func(c *Controller) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.keep()
	}
	for _, x := range []struct {
		name   string
		items  []any
		before func(c *Controller)    // before the end of the launcher
		file   func(f map[string]any) // the conversation on the disk
		after  func(c *Controller)    // before the window is opened
		calls  int                    // when it is; 0 — does not go on
	}{
		{name: "reads", items: []any{reads}, calls: 2},
		{name: "allowed one by one", items: []any{reads}, after: set(func(*Permissions) {}), calls: 2},
		{name: "a restart before the window", items: []any{reads}, after: keep, calls: 2},
		{name: "reads after reads", items: []any{reads, runItem("b2", callItem("GET", "/state/b", nil))}, calls: 3},
		{name: "a request for data", items: []any{config}, calls: 2},

		{name: "a mixed batch", items: []any{runItem("b1", callItem("GET", "/state/a", nil), callItem("POST", "/state/rules", nil))}},
		{name: "a change next in the answer", items: []any{reads, runItem("b2", callItem("POST", "/state/rules", nil))}},
		{name: "stopped", items: []any{reads}, before: func(c *Controller) { c.Stop() }},
		{name: "written to", items: []any{reads}, before: func(c *Controller) { c.Send("wait") }},
		{name: "turned off before", items: []any{reads}, before: func(c *Controller) { c.TurnOff() }},
		{name: "turned off after", items: []any{reads}, after: func(c *Controller) { c.TurnOff() }},
		{name: "a limit", items: []any{reads}, after: func(c *Controller) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.lockUntil(time.Now().Add(time.Hour))
		}},
		{name: "logs are not allowed", items: []any{reads}, after: set(func(p *Permissions) { p.Logs = false })},
		{name: "settings are not allowed", items: []any{reads}, after: set(func(p *Permissions) { p.Config = false })},
		{name: "the API is not allowed", items: []any{reads}, after: set(func(p *Permissions) { p.API = false })},
		{name: "data are not allowed", items: []any{config}, after: set(func(p *Permissions) { p.Config = false })},
		{name: "too old", items: []any{reads}, file: func(f map[string]any) {
			f["saved"] = time.Now().Add(-keepFor - time.Hour).UnixMilli()
		}},
	} {
		x := x
		t.Run(x.name, func(t *testing.T) {
			api, server := &heldAPI{}, &countedServer{}
			opts := Options{
				API: api, Transport: server, Layout: paths.Layout{Data: paths.DataDir(t.TempDir())},
				Host: Host{Version: "test", Locale: func() string { return "en" }},
			}
			start := func() *Controller {
				c := New(opts)
				t.Cleanup(c.Close)
				c.Load()
				return c
			}
			c := start()
			if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
				t.Fatalf("activation: %+v", r)
			}
			waitFor(t, c, "the greeting", func(v View) bool { return idle(v) && len(server.all()) == 1 })
			// hold keeps the calls inside; cut closes the launcher in the middle.
			hold := func() chan struct{} {
				ch := make(chan struct{})
				t.Cleanup(func() { close(ch) })
				api.block(ch)
				return ch
			}
			hold()
			server.script(answerOf(false, x.items...))
			c.Send("look")
			waitFor(t, c, "the reads", func(View) bool { return len(api.calls()) > 0 })
			if x.before != nil {
				x.before(c)
			}
			c.Close()
			if x.file != nil {
				path := filepath.Join(c.store.dir, conversationFileName)
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var f map[string]any
				if err := unmarshalNumbers(data, &f); err != nil {
					t.Fatal(err)
				}
				x.file(f)
				if err := os.WriteFile(path, marshalText(f), fileMode); err != nil {
					t.Fatal(err)
				}
			}

			// The launcher is started and sits in the tray, twice.
			api.block(nil)
			steps := len(server.all())
			c = start()
			if x.after != nil {
				x.after(c)
			}
			c.Close()
			c = start()
			if x.name == "a limit" {
				x.after(c) // of the process, not of the file
			}
			sent := server.total()
			time.Sleep(settle)
			if len(api.calls()) != 0 || server.total() != sent || len(server.all()) != steps {
				t.Fatalf("before the window: calls %q, requests %d", api.calls(), server.total()-sent)
			}
			if x.calls == 0 {
				c.Entered()
				time.Sleep(settle)
				if len(api.calls()) != 0 || server.total() != sent {
					t.Errorf("went on: calls %q, requests %d", api.calls(), server.total()-sent)
				}
				for _, e := range c.View().Entries {
					if e.Kind == EntryResumed {
						t.Error("a line about what did not happen")
					}
				}
				return
			}

			// Cut short once more in the middle of going on.
			hold()
			c.Entered()
			waitFor(t, c, "going on", func(View) bool { return len(api.calls()) > 0 })
			c.Close()
			api.block(nil)
			c = start()
			if time.Sleep(settle); len(api.calls()) != 0 || server.total() != sent {
				t.Fatalf("before the second window: calls %q", api.calls())
			}
			server.script(answerOf(true, map[string]any{"type": "text", "text": "Seen."}))
			var both sync.WaitGroup
			for n := 0; n < 2; n++ {
				both.Add(1)
				go func() { defer both.Done(); c.Entered() }()
			}
			both.Wait()
			v := waitFor(t, c, "the answer", func(v View) bool { return idle(v) && len(server.all()) > steps })
			c.Left()
			c.Entered()
			time.Sleep(settle)
			if made := api.calls(); len(made) != x.calls || len(server.all()) != steps+1 {
				t.Errorf("done: calls %q, steps %d", made, len(server.all())-steps)
			}
			var step struct {
				Events []map[string]any `json:"events"`
			}
			if err := json.Unmarshal([]byte(server.all()[steps]), &step); err != nil {
				t.Fatal(err)
			}
			if len(step.Events) != len(x.items) || strings.Contains(server.all()[steps], `"error"`) {
				t.Errorf("sent: %s", server.all()[steps])
			}
			lines, at := 0, 0
			for i, e := range v.Entries {
				if e.Kind == EntryResumed {
					lines, at = lines+1, i
				}
			}
			if lines != 1 || v.Entries[at+1].State != CardDone || v.Entries[len(v.Entries)-1].Text != "Seen." {
				t.Errorf("the conversation: %s", marshalText(v.Entries))
			}
			if c.mu.Lock(); len(c.consent) != 0 {
				t.Errorf("a consent nobody gave: %v", c.consent)
			}
			c.mu.Unlock()
		})
	}
}

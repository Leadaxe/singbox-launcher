package aichat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

const (
	wayDirect = "direct"
	wayRelay  = "relay"

	wayCut    = "cut"    // the request is lost at once
	waySilent = "silent" // the request is lost, the connection hangs
	wayLate   = "late"   // the request is taken, the answer is stuck
	wayRegion = "region"
)

// twoWays — the chat server with its relay. As the real one, it gives a repeat
// of a step the answer of the first time.
type twoWays struct {
	mu     sync.Mutex
	behave func(way string, n int) string // n — which request of the conversation by this way
	script []string
	given  map[string]string
	log    []string // "way seq"
	count  map[string]int
	bodies map[string]string
	bad    []string
}

func (s *twoWays) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	way, path := wayDirect, r.URL.Path
	if path == "/relay" {
		var envelope struct {
			Path string          `json:"path"`
			Body json.RawMessage `json:"body"`
		}
		_ = json.Unmarshal(body, &envelope)
		way, path, body = wayRelay, envelope.Path, envelope.Body
	}
	mode, answer := "", `{"v":1,"items":[],"done":true}`
	if path == pathChat {
		mode, answer = s.step(way, body)
	}
	switch mode {
	case wayCut:
		panic(http.ErrAbortHandler)
	case waySilent, wayLate:
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Second):
		}
	}
	if way == wayRelay {
		answer = `{"status":200,"body":` + answer + `}`
	}
	_, _ = io.WriteString(w, answer)
}

func (s *twoWays) step(way string, body []byte) (mode, answer string) {
	var q struct {
		Conversation string `json:"conversation"`
		Seq          int    `json:"seq"`
	}
	_ = json.Unmarshal(body, &q)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, fmt.Sprintf("%s %d", way, q.Seq))
	key := fmt.Sprintf("%s/%d", q.Conversation, q.Seq)
	if was, ok := s.bodies[key]; ok && was != string(body) {
		s.bad = append(s.bad, "a repeat with other bytes: "+key)
	}
	s.bodies[key] = string(body)
	s.count[way]++
	if s.behave != nil {
		mode = s.behave(way, s.count[way])
	}
	switch mode {
	case wayCut, waySilent:
		return mode, ""
	case wayRegion:
		return mode, `{"v":1,"error":{"code":"region_unsupported","message":"Not supported in your country."}}`
	}
	if _, ok := s.given[key]; !ok {
		s.given[key] = answerOf(true)
		if len(s.script) > 0 {
			s.given[key], s.script = s.script[0], s.script[1:]
		}
	}
	return mode, s.given[key]
}

func (s *twoWays) set(behave func(way string, n int) string, script ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.behave, s.script, s.log, s.count = behave, script, nil, map[string]int{}
}

func (s *twoWays) ways() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.log...)
}

// TestWayToServer — a step whose answer is stuck goes through the relay and its
// action runs once; the conversation then stays on the relay, after a restart
// too, until a new one; a cut of the relay after a refusal by country is not the
// end; silence in the middle of a batch ends by the one limit of the step.
func TestWayToServer(t *testing.T) {
	old := retryDelays
	retryDelays = []time.Duration{5 * time.Millisecond, 5 * time.Millisecond, 5 * time.Millisecond, 5 * time.Millisecond}
	defer func() { retryDelays = old }()
	const limit = 1500 * time.Millisecond

	server := &twoWays{given: map[string]string{}, bodies: map[string]string{}, count: map[string]int{}}
	stand := httptest.NewServer(server)
	defer stand.Close()
	api := &fakeAPI{state: []byte(`{}`)}
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	start := func() *Controller {
		c := New(Options{API: api, Layout: layout, Transport: &http.Transport{DisableKeepAlives: true}, Host: Host{
			Version: "test", Locale: func() string { return "en" },
		}})
		t.Cleanup(c.Close)
		c.client.otherWayAfter, c.client.stepLimit = 300*time.Millisecond, limit
		c.client.relayRetries = []time.Duration{5 * time.Millisecond, 5 * time.Millisecond}
		c.Load()
		c.mu.Lock()
		c.device.Server, c.device.Relay = stand.URL, stand.URL+"/relay"
		c.mu.Unlock()
		return c
	}
	c := start()
	idle := func(v View) bool { return !v.Busy && v.CanWrite }
	send := func(what string, want ...string) View {
		t.Helper()
		if !c.Send(what) {
			t.Fatalf("%s: the message was not taken", what)
		}
		// The view is taken after the request is seen: one from before it is idle too.
		waitFor(t, c, what, func(View) bool { return len(server.ways()) > 0 && idle(c.View()) })
		v := c.View()
		if got := server.ways(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: went %q, want %q", what, got, want)
		}
		return v
	}
	notices := func(v View) (out []NoticeKind) {
		for _, e := range v.Entries {
			if e.Kind == EntryNotice {
				out = append(out, e.Notice)
			}
		}
		return out
	}
	const action = "POST /action/rebuild-config"
	batch := func(id string) string {
		return answerOf(false, runItem(id, callItem("POST", "/action/rebuild-config", nil)))
	}
	saved := func() string {
		t.Helper()
		if err := c.store.flush(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(layout.Data.Bin(), dirName, conversationFileName))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	waitFor(t, c, "the greeting", func(v View) bool { return idle(v) && len(server.ways()) == 1 })

	// The server took the step, its direct answer is stuck.
	server.set(func(way string, n int) string {
		if way == wayDirect {
			return wayLate
		}
		return ""
	}, batch("b1"))
	send("a stuck answer", "direct 2", "relay 2", "relay 3")
	if got := api.made(action); len(got) != 1 {
		t.Errorf("the action ran %d times", len(got))
	}

	// The direct way works again, but the conversation stays on the relay: after
	// a restart and a cut of the relay too.
	c.Close()
	if !strings.Contains(saved(), `"relay":true`) {
		t.Error("the way is not kept with the conversation")
	}
	c = start()
	server.set(nil)
	send("after a restart", "relay 4")
	server.set(func(way string, n int) string {
		if n == 1 {
			return wayCut
		}
		return ""
	})
	send("a cut of the relay", "relay 5", "relay 5")

	// A new conversation tries the direct way; one saved without the mark, as by
	// a version before it, is read.
	if !c.NewConversation() {
		t.Fatal("no new conversation")
	}
	server.set(nil)
	send("a new conversation", "direct 1")
	c.Close()
	if strings.Contains(saved(), `"relay"`) {
		t.Error("a mark without the relay")
	}
	c = start()
	server.set(nil)
	if len(c.View().Entries) == 0 {
		t.Error("a conversation without the mark was not read")
	}
	send("without the mark", "direct 2")

	// The country is refused directly, the relay is cut once.
	c.NewConversation()
	server.set(func(way string, n int) string {
		if way == wayDirect {
			return wayRegion
		}
		if n == 1 {
			return wayCut
		}
		return ""
	})
	if v := send("a refusal by country", "direct 1", "relay 1", "relay 1"); len(notices(v)) != 0 {
		t.Errorf("a refusal is shown: %v", notices(v))
	}

	// Everything goes silent in the middle of a batch, after a cut.
	c.NewConversation()
	server.set(func(way string, n int) string {
		switch {
		case way == wayDirect && n == 1:
			return ""
		case way == wayDirect && n == 2, way == wayRelay && n == 1:
			return wayCut
		}
		return waySilent
	}, batch("b2"))
	began := time.Now()
	v := send("silence", "direct 1", "direct 2", "relay 2", "direct 2", "relay 2")
	if took := time.Since(began); took < limit || took > limit+limit/2 {
		t.Errorf("the step ended in %s, the limit is %s", took, limit)
	}
	if got := notices(v); !reflect.DeepEqual(got, []NoticeKind{NoticeOffline}) || !v.CanRetry {
		t.Errorf("silence is shown as %v", got)
	}
	server.set(nil)
	c.Retry()
	waitFor(t, c, "the repeat", func(v View) bool { return idle(v) && len(notices(v)) == 0 && len(server.ways()) > 0 })
	if got := api.made(action); len(got) != 2 {
		t.Errorf("the actions ran %d times, want 2", len(got))
	}
	if len(server.bad) > 0 {
		t.Error(server.bad)
	}
}

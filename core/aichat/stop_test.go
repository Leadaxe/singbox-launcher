package aichat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// slowServer — the chat server whose answer to a step may be held; a held one
// comes even when nobody waits for it any more.
type slowServer struct {
	cutServer
	hold chan struct{} // nil — answers at once
}

func (s *slowServer) RoundTrip(r *http.Request) (*http.Response, error) {
	body := []byte(nil)
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	copied := r.Clone(context.Background())
	copied.Body = io.NopCloser(strings.NewReader(string(body)))
	s.pingMu.Lock()
	hold := s.hold
	s.pingMu.Unlock()
	resp, err := s.cutServer.RoundTrip(copied)
	if hold != nil && r.URL.Path == pathChat {
		<-hold
	}
	return resp, err
}

func (s *slowServer) block(hold chan struct{}) {
	s.pingMu.Lock()
	defer s.pingMu.Unlock()
	s.hold = hold
}

// stopLauncher runs hook inside a call of the local API.
type stopLauncher struct {
	guardedLauncher
	hook func(path string)
}

func (l *stopLauncher) Call(ctx context.Context, method, path string, body []byte) (int, string, []byte) {
	if l.hook != nil {
		l.hook(path)
	}
	return l.guardedLauncher.Call(ctx, method, path, body)
}

// TestStop — Stop drops the step at once and its late answer never gets to the
// conversation, after a restart either; a waiting card is closed as by Cancel;
// the call that runs is finished, the next ones do not begin and nothing is
// undone; the next message goes in a step that begins with `stopped`. A message
// written while the assistant is at work is not lost and goes once, with the
// nearest step; what was not begun by then is not done.
func TestStop(t *testing.T) {
	launcher := &stopLauncher{guardedLauncher: guardedLauncher{settings: "own;", snapshots: map[string]string{}, vpn: VPNMark{On: true, Starts: 1}}}
	server := &slowServer{cutServer: cutServer{pings: []bool{true}}}
	opts := Options{
		API: launcher, Guard: launcher, Transport: server, Layout: paths.Layout{Data: paths.DataDir(t.TempDir())},
		Host: Host{Version: "test", Locale: func() string { return "en" }},
	}
	ms := time.Millisecond
	start := func() *Controller {
		c := New(opts)
		c.times = guardTimes{pingEvery: ms, pingFor: ms, networkEvery: ms, networkFor: ms, lateEvery: time.Hour, vpnGrace: ms, vpnFor: time.Second, undoFor: time.Hour}
		c.network = func() bool { return true }
		c.Load()
		return c
	}
	c := start()
	t.Cleanup(func() { c.Close() })
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	quiet := func(v View) bool { return !v.Busy && v.CanWrite }
	waitFor(t, c, "the greeting", func(v View) bool { return quiet(v) && len(server.all()) == 1 })
	type sentStep struct {
		Seq    int              `json:"seq"`
		Events []map[string]any `json:"events"`
	}
	// sent — step number i; kinds — the types of its events.
	sent := func(i int) (s sentStep, kinds []string) {
		t.Helper()
		if err := json.Unmarshal([]byte(server.all()[i]), &s); err != nil {
			t.Fatal(err)
		}
		for _, e := range s.Events {
			kinds = append(kinds, e["type"].(string))
		}
		return s, kinds
	}
	count := func(kind EntryKind, text string) (n int) {
		for _, e := range c.View().Entries {
			if e.Kind == kind && strings.Contains(e.Text, text) {
				n++
			}
		}
		return n
	}
	expect := func(what string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	say := func(text string) any { return map[string]any{"type": "text", "text": text} }
	rule := func(text string) any { return callItem("POST", "/state/rules", text) }
	if c.View().CanStop || c.Stop() {
		t.Fatal("there is nothing to stop yet")
	}

	// While the model thinks.
	hold := make(chan struct{})
	server.block(hold)
	server.script(answerOf(true, say("late answer")), answerOf(true, say("late answer")), answerOf(true, say("new answer")))
	c.Send("first")
	waitFor(t, c, "the step on its way", func(v View) bool { return v.CanStop && len(server.all()) == 2 })
	if !c.Stop() {
		t.Fatal("not stopped")
	}
	waitFor(t, c, "the chat to be free at once", quiet)
	server.block(nil)
	close(hold)
	time.Sleep(30 * ms)
	// The launcher is started again: nothing is sent and nothing is complained of.
	c.Close()
	c = start()
	v := c.View()
	expect("the last entry", v.Entries[len(v.Entries)-1].Kind, EntryStopped)
	expect("the notices", count(EntryNotice, ""), 0)
	expect("the steps before the next message", len(server.all()), 2)
	c.Send("second")
	waitFor(t, c, "the new answer", func(v View) bool { return quiet(v) && len(server.all()) == 4 })
	expect("late answers", count(EntryAnswer, "late"), 0)
	expect("new answers", count(EntryAnswer, "new"), 1)
	dropped, _ := sent(1)
	repeated, _ := sent(2)
	expect("the repeat of the dropped step", repeated, dropped)
	next, kinds := sent(3)
	expect("the next step", kinds, []string{evStopped, evMessage})
	expect("its number", next.Seq, dropped.Seq+1)

	// In the middle of a batch.
	launcher.hook = func(path string) {
		if path == "/state/rules" {
			launcher.hook = nil
			c.Stop()
		}
	}
	server.script(answerOf(false, runItem("b1", rule("one;"), rule("two;"))), answerOf(true, say("done")))
	c.Send("change")
	v = waitFor(t, c, "the end of the call", func(v View) bool { return quiet(v) && count(EntryStopped, "") == 2 })
	expect("the settings", launcher.now(), "own;one;")
	expect("the steps", len(server.all()), 5)
	expect("undone", count(EntryUndone, ""), 0)
	if !v.CanUndo {
		t.Error("Undo all must stay for what is done")
	}
	c.Send("go on")
	waitFor(t, c, "the answer", func(v View) bool { return quiet(v) && len(server.all()) == 6 })
	_, kinds = sent(5)
	expect("the step after the batch", kinds, []string{evStopped, evResults, evMessage})

	// A waiting card.
	server.script(answerOf(false, runItem("b2", callItem("POST", "/remote/machines/x/deploy", nil))))
	c.Send("deploy")
	waitFor(t, c, "the card", func(v View) bool { return quiet(v) && waitingCard(v) != nil && v.CanStop })
	c.Stop()
	v = waitFor(t, c, "the card closed", func(v View) bool { return quiet(v) && !v.CanStop })
	card := v.Entries[len(v.Entries)-2]
	expect("the card", []any{card.Kind, card.State}, []any{EntryRun, CardCancelled})
	time.Sleep(30 * ms)
	expect("the steps", len(server.all()), 7)
	c.Send("other")
	waitFor(t, c, "the last answer", func(v View) bool { return quiet(v) && len(server.all()) == 8 })
	_, kinds = sent(7)
	expect("the step after the card", kinds, []string{evStopped, evMessage})
	// Written while the model thinks: what it asks for in the late answer is not
	// done.
	hold = make(chan struct{})
	server.block(hold)
	server.script(answerOf(false, say("let me see"), runItem("b3", rule("three;"))), answerOf(true, say("both")))
	c.Send("one")
	waitFor(t, c, "the step on its way", func(v View) bool { return v.Busy && len(server.all()) == 9 })
	if !c.Send("two") || !c.Send("three") || !c.View().CanStop {
		t.Error("a message must be taken while the assistant is at work, and Stop must stay")
	}
	server.block(nil)
	close(hold)
	waitFor(t, c, "the answer to both", func(v View) bool { return quiet(v) && len(server.all()) == 10 })
	texts := func(i int) (out []any) {
		step, _ := sent(i)
		for _, e := range step.Events {
			out = append(out, e["text"])
		}
		return out
	}
	expect("the first step", texts(8), []any{"one"})
	expect("the nearest step", texts(9), []any{"two", "three"})

	// Written in the middle of a batch: the part that runs is finished, the next
	// one is not asked about.
	launcher.hook = func(path string) {
		if path == "/state/rules" {
			launcher.hook = nil
			c.Send("wait")
		}
	}
	server.script(answerOf(false, runItem("b4", rule("four;"), rule("five;"), callItem("POST", "/remote/machines/x/deploy", nil))))
	c.Send("change again")
	v = waitFor(t, c, "the answer to the message", func(v View) bool { return quiet(v) && len(server.all()) == 12 })
	batch, kinds := sent(11)
	expect("the step with the message", kinds, []string{evResults, evMessage})
	expect("the rest of the batch", batch.Events[0]["declined"], true)
	expect("the settings", launcher.now(), "own;one;four;five;")
	if waitingCard(v) != nil {
		t.Error("the next part must not be asked about")
	}
	if strings.Contains(strings.Join(server.all(), ""), "rolled_back") || launcher.now() != "own;one;four;five;" {
		t.Errorf("Stop is not a lost link, nothing is undone: %q", launcher.now())
	}
}

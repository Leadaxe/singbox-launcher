package aichat

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// chatPath — the file of the conversation on the screen.
func chatPath(c *Controller) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return filepath.Join(c.store.dir, chatFile(c.now.key))
}

// talksServer — the chat server that answers every conversation by its script:
// the answers go by the words of the person that begin them.
type talksServer struct {
	mu      sync.Mutex
	pings   []bool
	scripts map[string][]string      // by the message
	holds   map[string]chan struct{} // the answer to the message waits for it
	left    map[string][]string      // by the conversation
	sent    []stepRequest
	at      []string // the words every step belongs to
	raw     []string
	of      map[string]string // the words by the conversation
}

func newTalksServer() *talksServer {
	return &talksServer{
		pings: []bool{true}, scripts: map[string][]string{}, holds: map[string]chan struct{}{},
		left: map[string][]string{}, of: map[string]string{},
	}
}

func (s *talksServer) RoundTrip(r *http.Request) (*http.Response, error) {
	give := func(body string) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	if r.Method == http.MethodGet {
		if r.URL.Path != pathHealth {
			return nil, errors.New("no relay")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		ok := s.pings[0]
		if len(s.pings) > 1 {
			s.pings = s.pings[1:]
		}
		if !ok {
			return nil, errors.New("no connection")
		}
		return give(`{"ok":true}`)
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if r.URL.Path != pathChat {
		return give(`{"v":1}`)
	}
	var step stepRequest
	if err := unmarshalNumbers(data, &step); err != nil {
		return nil, err
	}
	s.mu.Lock()
	for _, e := range step.Events {
		if text, _ := e["text"].(string); e.kind() == evMessage {
			s.left[step.Conversation], s.of[step.Conversation] = s.scripts[text], text
		}
	}
	words := s.of[step.Conversation]
	s.sent, s.at, s.raw = append(s.sent, step), append(s.at, words), append(s.raw, string(data))
	answer, hold := said("Hi."), s.holds[words]
	if list := s.left[step.Conversation]; len(list) > 0 {
		answer, s.left[step.Conversation] = list[0], list[1:]
	}
	s.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	return give(answer)
}

func (s *talksServer) script(words string, answers ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scripts[words] = answers
}

// hold keeps the answers to the words until the result is called.
func (s *talksServer) hold(words string) (release func()) {
	ch := make(chan struct{})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holds[words] = ch
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.holds[words] == ch {
			delete(s.holds, words)
			close(ch)
		}
	}
}

func (s *talksServer) link(answers ...bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pings = answers
}

// steps — those of the conversation that began with the words.
func (s *talksServer) steps(words string) (out []stepRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, step := range s.sent {
		if s.at[i] == words {
			out = append(out, step)
		}
	}
	return out
}

func (s *talksServer) everything() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.raw, "\n")
}

// slowLauncher — guardedLauncher whose changes take time and are counted when
// two run at once.
type slowLauncher struct {
	guardedLauncher
	gate    sync.Mutex
	holds   chan struct{}
	running int32
	atOnce  int32
	works   int32 // 1 — Applied
}

func (l *slowLauncher) hold() (release func()) {
	ch := make(chan struct{})
	l.gate.Lock()
	defer l.gate.Unlock()
	l.holds = ch
	return func() {
		l.gate.Lock()
		defer l.gate.Unlock()
		if l.holds == ch {
			l.holds = nil
			close(ch)
		}
	}
}

func (l *slowLauncher) Call(ctx context.Context, method, path string, body []byte) (int, string, []byte) {
	if path == "/state/rules" {
		if atomic.AddInt32(&l.running, 1) > 1 {
			atomic.StoreInt32(&l.atOnce, 1)
		}
		defer atomic.AddInt32(&l.running, -1)
		l.gate.Lock()
		hold := l.holds
		l.gate.Unlock()
		if hold != nil {
			<-hold
		}
	}
	return l.guardedLauncher.Call(ctx, method, path, body)
}

func (l *slowLauncher) Applied() bool { return atomic.LoadInt32(&l.works) == 1 }

type chatStand struct {
	t        *testing.T
	server   *talksServer
	launcher *slowLauncher
	opts     Options
	c        *Controller
	tune     func(*Controller) // before Load
}

func newStand(t *testing.T) *chatStand {
	s := &chatStand{t: t, server: newTalksServer()}
	s.launcher = &slowLauncher{guardedLauncher: guardedLauncher{settings: "own;", snapshots: map[string]string{}, vpn: VPNMark{On: true, Starts: 1}}}
	s.opts = Options{
		API: s.launcher, Guard: s.launcher, Transport: s.server, Layout: paths.Layout{Data: paths.DataDir(t.TempDir())},
		Host: Host{Version: "test", Locale: func() string { return "en" }},
	}
	s.start()
	return s
}

func (s *chatStand) start() {
	if s.c != nil {
		s.c.Close()
	}
	c := New(s.opts)
	s.t.Cleanup(c.Close)
	ms := time.Millisecond
	c.times = guardTimes{pingEvery: ms, pingFor: ms, networkEvery: ms, networkFor: ms, lateEvery: time.Hour, vpnGrace: ms, vpnFor: time.Second, undoFor: time.Hour}
	c.network = func() bool { return true }
	if s.tune != nil {
		s.tune(c)
	}
	c.Load()
	s.c = c
}

func (s *chatStand) activate() {
	s.t.Helper()
	if r := s.c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		s.t.Fatalf("activation: %+v", r)
	}
	waitFor(s.t, s.c, "the greeting", func(v View) bool { return idle(v) && len(v.Entries) == 1 })
	if len(s.c.Chats()) > 0 && s.line(s.c.View().Chat).ID != "" {
		s.t.Error("a greeting alone is in the list")
	}
	s.ask("hello", said("Hello."))
	waitFor(s.t, s.c, "the first answer", func(v View) bool { return idle(v) && lastText(v) == "Hello." })
}

// ask begins a conversation; its number in the list.
func (s *chatStand) ask(words string, answers ...string) string {
	s.t.Helper()
	s.server.script(words, answers...)
	s.c.NewConversation()
	if !s.c.Send(words) {
		s.t.Fatalf("%s: the message was not taken", words)
	}
	return s.c.View().Chat
}

func (s *chatStand) line(id string) Chat {
	for _, x := range s.c.Chats() {
		if x.ID == id {
			return x
		}
	}
	return Chat{}
}

func (s *chatStand) open(id string) View {
	s.t.Helper()
	if !s.c.OpenChat(id) {
		s.t.Fatalf("no conversation %s", id)
	}
	return s.c.View()
}

func (s *chatStand) wait(what string, ok func() bool) {
	s.t.Helper()
	waitFor(s.t, s.c, what, func(View) bool { return ok() })
}

func said(text string) string { return answerOf(true, map[string]any{"type": "text", "text": text}) }

func lastText(v View) string {
	if len(v.Entries) == 0 {
		return ""
	}
	return v.Entries[len(v.Entries)-1].Text
}

func change(text string) any { return callItem("POST", "/state/rules", text) }

// Two conversations wait for their answers at once: each gets its own, the one
// left has a dot, and a card is decided on where it stands, a restart included.
func TestTwoConversationsWait(t *testing.T) {
	s := newStand(t)
	s.activate()
	s.c.SetPermissions(Permissions{Logs: true, Config: true, API: true})
	first, second := s.server.hold("one"), s.server.hold("two")
	one := s.ask("one", answerOf(false, runItem("b", change("1;"))), said("One is done."))
	two := s.ask("two", said("Two."))
	s.wait("both are asked", func() bool { return len(s.server.steps("one")) == 1 && len(s.server.steps("two")) == 1 })
	if !s.line(one).Busy || !s.line(two).Busy || s.line(one).Title != "one" {
		t.Errorf("the list: %+v", s.c.Chats())
	}
	first()
	s.wait("the card", func() bool { return s.line(one).Waits && s.line(one).Unseen })
	if v := s.c.View(); v.Chat != two || !v.Busy || len(v.Entries) != 1 || v.Unseen || !s.c.Unseen() {
		t.Errorf("the other conversation: %+v", v)
	}
	second()
	s.wait("the second answer", func() bool { return lastText(s.c.View()) == "Two." })

	s.start()
	if v := s.c.View(); v.Chat != two || !s.line(one).Waits || !s.line(one).Unseen {
		t.Errorf("after a restart: %+v", s.c.Chats())
	}
	card := s.open(one).Entries[1]
	if card.State != CardWaiting {
		t.Fatalf("the card: %+v", card)
	}
	s.c.MarkSeen()
	s.open(two)
	if s.line(one).Unseen || s.launcher.now() != "own;" {
		t.Errorf("before the decision: %+v %q", s.line(one), s.launcher.now())
	}
	s.c.Approve(card.ID)
	s.wait("the change", func() bool { return s.line(one).Unseen && !s.line(one).Busy })
	if s.launcher.now() != "own;1;" || len(s.c.View().Entries) != 2 {
		t.Errorf("the change: %q", s.launcher.now())
	}
	if v := s.open(one); lastText(v) != "One is done." {
		t.Errorf("the answer: %+v", v.Entries)
	}
	steps := s.server.steps("one")
	if last := steps[len(steps)-1]; last.Seq != 2 || last.Conversation != steps[0].Conversation || last.Delimiter != steps[0].Delimiter ||
		len(last.Recent) == 0 || last.Recent[0] != s.server.steps("two")[0].Conversation {
		t.Errorf("the step: %+v", last)
	}
}

// The settings are changed by one conversation at a time; "Undo all" is of the
// one that did it last and does not touch what was done before it.
func TestSettingsChangeInTurn(t *testing.T) {
	s := newStand(t)
	s.activate()
	release := s.launcher.hold()
	one := s.ask("one", answerOf(false, runItem("b", change("1;"))), said("One."))
	s.wait("the first change", func() bool { return atomic.LoadInt32(&s.launcher.running) == 1 })
	two := s.ask("two", answerOf(false, runItem("b", change("2;"))), said("Two."))
	waitFor(t, s.c, "the line", func(v View) bool { return v.Phase == PhaseInLine && v.CanStop })
	three := s.ask("three", answerOf(false, runItem("b", change("3;"))), said("Three."))
	waitFor(t, s.c, "the line", func(v View) bool { return v.Phase == PhaseInLine })
	if !s.c.Stop() {
		t.Error("the one in the line is not stopped")
	}
	waitFor(t, s.c, "the stop", idle)
	release()
	s.wait("both", func() bool { return !s.line(one).Busy && !s.line(two).Busy })
	if atomic.LoadInt32(&s.launcher.atOnce) != 0 || s.launcher.now() != "own;1;2;" {
		t.Errorf("at once %d, the settings %q", s.launcher.atOnce, s.launcher.now())
	}
	if v := s.open(three); v.Entries[1].State != CardCancelled || v.CanUndo {
		t.Errorf("the stopped one: %+v", v.Entries)
	}
	saved := func(v View) (e Entry) {
		for _, x := range v.Entries {
			if x.Kind == EntrySaved {
				e = x
			}
		}
		return e
	}
	if v := s.open(one); v.CanUndo || !saved(v).Elsewhere || lastText(v) != "One." {
		t.Errorf("the first one: %+v", v.Entries)
	}
	s.start()
	if v := s.open(one); v.CanUndo || !saved(v).Elsewhere || s.c.UndoAll() {
		t.Errorf("the first one after a restart: %+v", v.Entries)
	}
	if v := s.open(two); !v.CanUndo || saved(v).Elsewhere || !s.c.UndoAll() {
		t.Fatalf("no way back in the last one: %+v", v.Entries)
	}
	waitFor(t, s.c, "undone", idle)
	if s.launcher.now() != "own;1;" {
		t.Errorf("undone to %q", s.launcher.now())
	}
}

// A restore after a lost link undoes the changes of the conversation before too,
// when they did not prove to work: it is told so.
func TestLostLinkUndoesBothConversations(t *testing.T) {
	s := newStand(t)
	s.activate()
	one := s.ask("one", answerOf(false, runItem("b1", change("1;"))), said("One."))
	waitFor(t, s.c, "the first change", func(v View) bool { return idle(v) && lastText(v) == "One." })
	s.server.link(true, false, false, false, true)
	two := s.ask("two", answerOf(false, runItem("b2", change("2;"), callItem("POST", stopPath, nil), callItem("POST", startPath, nil))), said("Two."))
	waitFor(t, s.c, "the restore", func(v View) bool { return idle(v) && lastText(v) == "Two." })
	if s.launcher.now() != "own;" {
		t.Fatalf("the settings: %q %s", s.launcher.now(), marshalText(s.c.View().Entries))
	}
	if !s.line(one).Unseen || s.line(two).ReadOnly != "" {
		t.Errorf("the list: %+v", s.c.Chats())
	}
	v := s.open(one)
	undone := 0
	for _, e := range v.Entries {
		if e.Kind == EntryUndone || e.Undone {
			undone++
		}
	}
	if undone != 2 {
		t.Errorf("the first conversation: %s", marshalText(v.Entries))
	}
	s.server.script("more", said("Seen."))
	s.c.Send("more")
	s.wait("the news", func() bool { return len(s.server.steps("more")) == 1 })
	if e := s.server.steps("more")[0].Events[0]; e.kind() != evUndoneAll || string(marshalText(e["runs"])) != `["b1"]` {
		t.Errorf("the assistant is told: %v", e)
	}
}

// A deleted conversation does not come back with a late answer; a change that has
// begun in it is finished, checked and undone when the link is lost.
func TestDeletedConversation(t *testing.T) {
	s := newStand(t)
	s.activate()
	release := s.server.hold("one")
	one := s.ask("one", said("Late."))
	two := s.ask("two", said("Two."))
	waitFor(t, s.c, "the second answer", func(v View) bool { return idle(v) && len(v.Entries) == 2 })
	if !s.c.DeleteChat(one) || s.c.View().Chat != two {
		t.Error("the deletion of another one")
	}
	release()
	time.Sleep(50 * time.Millisecond)
	if !s.c.DeleteChat(two) || len(s.c.View().Entries) != 0 || s.c.DeleteChat(two) || s.c.OpenChat(two) {
		t.Error("the deletion of the one on the screen")
	}

	hold := s.launcher.hold()
	s.server.link(true, false, false, false, true)
	three := s.ask("three", answerOf(false, runItem("b", change("3;"), callItem("POST", stopPath, nil), callItem("POST", startPath, nil))), said("Three."))
	s.wait("the change", func() bool { return atomic.LoadInt32(&s.launcher.running) == 1 })
	// The rest of a stopped batch is not begun: the link breaks by itself.
	atomic.StoreInt32(&s.launcher.works, 1)
	if !s.c.DeleteChat(three) || s.line(three).ID != "" {
		t.Error("the deletion in the middle of a change")
	}
	hold()
	s.wait("the restore", func() bool { return s.launcher.now() == "own;" })
	s.wait("the end", func() bool {
		s.c.mu.Lock()
		defer s.c.mu.Unlock()
		return s.c.changing == nil && len(s.c.talks) <= 2
	})
	if len(s.server.steps("three")) != 1 {
		t.Error("the deleted conversation went on")
	}
	s.start()
	for _, x := range s.c.Chats() {
		if x.ID == one || x.ID == two || x.ID == three {
			t.Errorf("came back: %+v", x)
		}
	}
}

// The fifty-first conversation pushes out the oldest one, but not one that waits
// for an answer.
func TestOldestConversationGoes(t *testing.T) {
	s := newStand(t)
	s.activate()
	release := s.server.hold("0")
	defer release()
	ids := []string{s.ask("0", said("done"))}
	for i := 1; i <= maxChats+2; i++ {
		words := strconv.Itoa(i)
		ids = append(ids, s.ask(words, said("done")))
		waitFor(t, s.c, words, func(v View) bool { return idle(v) && len(v.Entries) == 2 })
		time.Sleep(2 * time.Millisecond) // the file keeps milliseconds
	}
	check := func(when string) {
		t.Helper()
		if list := s.c.Chats(); len(list) != maxChats || list[0].ID != ids[len(ids)-1] {
			t.Errorf("%s: %d conversations, the first is %q", when, len(list), list[0].Title)
		}
		if s.line(ids[0]).ID == "" || s.line(ids[1]).ID != "" || s.line(ids[3]).ID != "" || s.line(ids[4]).ID == "" {
			t.Errorf("%s: another one is gone", when)
		}
	}
	check("now")
	s.start()
	check("after a restart")
}

// The files: what the server needs to go on is there after a restart, in a
// conversation that was not opened too; a damaged file, another kind and an
// unknown field do no harm; TurnOff erases all of them with the keys.
func TestConversationFiles(t *testing.T) {
	s := newStand(t)
	s.activate()
	s.c.SetPermissions(Permissions{Logs: true, Config: true, Change: true, API: true})
	answered := func(v View) bool { return idle(v) && len(v.Entries) == 2 }
	one := s.ask("one "+testPastedURL, said("One."))
	waitFor(t, s.c, "one", answered)
	s.c.mu.Lock()
	labels := s.c.now.labels
	labels.mu.Lock()
	labels.open[withoutFragment(testSubURL)] = true
	labels.mu.Unlock()
	s.c.now.keep()
	before := s.c.now.labels.maskText("see " + testSubURL + " and " + testPastedURL)
	s.c.mu.Unlock()
	two := s.ask("two", said("Two."))
	waitFor(t, s.c, "two", answered)
	three := s.ask("three", said("Three."))
	waitFor(t, s.c, "three", answered)
	s.c.Close()

	dir := filepath.Join(s.c.store.dir, chatsDirName)
	edit := func(id string, f func(map[string]any)) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, id+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var file map[string]any
		if err := unmarshalNumbers(data, &file); err != nil {
			t.Fatal(err)
		}
		f(file)
		// The head goes first in the file.
		head := marshalText(file["head"])
		delete(file, "head")
		rest := marshalText(file)
		data = append(append(append([]byte(`{"head":`), head...), ','), rest[1:]...)
		if err := os.WriteFile(filepath.Join(dir, id+".json"), data, fileMode); err != nil {
			t.Fatal(err)
		}
	}
	edit(one, func(f map[string]any) {
		f["head"].(map[string]any)["mood"], f["later_field"] = "finished", map[string]any{"a": 1}
		message := map[string]any{"t": "letter", "id": "m_1", "from": "team", "text": "Hello", "at": "later", "link": []any{1}}
		f["seen"], f["entries"] = []any{"m_1"}, append(f["entries"].([]any), message, map[string]any{"t": "folded", "at": 5})
		f["entries"].([]any)[0].(map[string]any)["mark"] = 7
	})
	author := []byte(`{"head":{"kind":"author","last":1},"messages":[1]}`)
	for name, data := range map[string][]byte{"author.json": author, two + ".json": []byte(`{"head":{"last":`)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, fileMode); err != nil {
			t.Fatal(err)
		}
	}

	devicePath := filepath.Join(s.c.store.dir, deviceFileName)
	device, err := os.ReadFile(devicePath)
	if err != nil {
		t.Fatal(err)
	}
	const poll = `"survey":{"next":12345678901234567890,"step":2}`
	if err := os.WriteFile(devicePath, []byte("{"+poll+","+string(device[1:])), fileMode); err != nil {
		t.Fatal(err)
	}

	s.start()
	if list := s.c.Chats(); len(list) != 4 || s.line(two).ReadOnly != ReadOnlyBroken || s.line(three).ReadOnly != "" {
		t.Errorf("the list: %+v", list)
	}
	if v := s.open(two); v.CanWrite || v.ReadOnly != ReadOnlyBroken {
		t.Errorf("the damaged one: %+v", v)
	}
	if v := s.open(one); len(v.Entries) != 2 {
		t.Errorf("the records of a later build are shown: %+v", v.Entries)
	}
	s.c.mu.Lock()
	after := s.c.now.labels.maskText("see " + testSubURL + " and " + testPastedURL)
	s.c.mu.Unlock()
	if before != after || !strings.Contains(after, testSubURL) || strings.Contains(after, testPastedURL) {
		t.Errorf("the labels: %q, were %q", after, before)
	}
	s.server.script("go on", said("Yes."))
	s.c.Send("go on")
	waitFor(t, s.c, "going on", func(v View) bool { return idle(v) && lastText(v) == "Yes." })
	first := s.server.sent[2]
	if step := s.server.steps("go on")[0]; step.Seq != 2 || step.Conversation != first.Conversation || step.Delimiter != first.Delimiter {
		t.Errorf("the next step: %+v after %+v", step, first)
	}
	if err := s.c.store.flush(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, one+".json"))
	if err != nil || !strings.HasPrefix(string(data), `{"head":{"kind":"assistant"`) || !strings.Contains(string(data), `"mood":"finished"`) ||
		!strings.Contains(string(data), `"later_field":{"a":1}`) || !strings.Contains(string(data), "fedcba9876543210") {
		t.Errorf("the file: %v %s", err, data)
	}
	for _, want := range []string{
		`"seen":["m_1"]`, `{"at":"later","from":"team","id":"m_1","link":[1],"t":"letter","text":"Hello"}`, `{"at":5,"t":"folded"}`, `"mark":7`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("lost: %s", want)
		}
	}
	s.c.SetLevel(LevelLow)
	if err := s.c.store.flush(); err != nil {
		t.Fatal(err)
	}
	if device, err := os.ReadFile(devicePath); err != nil || !strings.Contains(string(device), poll) {
		t.Errorf("state.json: %v %s", err, device)
	}

	if !s.c.TurnOff() || len(s.c.Chats()) != 0 {
		t.Error("the conversations are in the list after turning off")
	}
	if err := s.c.store.flush(); err != nil {
		t.Fatal(err)
	}
	if err := filepath.WalkDir(s.c.store.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if name := d.Name(); name != deviceFileName && name != newsFileName && name != "author.json" || strings.Contains(string(data), "fedcba9876543210") {
			t.Errorf("left on the disk: %s", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "author.json")); string(data) != string(author) {
		t.Errorf("the file of a later build: %v %s", err, data)
	}
}

// The file of a build with one conversation becomes the first of the list with
// what was not sent and what waited.
func TestUnfinishedOfAnOlderBuild(t *testing.T) {
	for _, card := range []bool{true, false} {
		s := newStand(t)
		s.activate()
		s.c.SetPermissions(Permissions{Logs: true, Config: true, API: true})
		if card {
			s.ask("one", answerOf(false, runItem("b", change("1;"))), said("Done."))
			waitFor(t, s.c, "the card", func(v View) bool { return idle(v) && len(v.Entries) == 2 })
		} else {
			defer s.server.hold("one")()
			s.ask("one", said("Done."))
			s.wait("the step", func() bool { return len(s.server.steps("one")) == 1 })
		}
		id := s.c.View().Conversation
		s.c.Close()
		data, err := os.ReadFile(chatPath(s.c))
		if err != nil {
			t.Fatal(err)
		}
		var file map[string]any
		if err := unmarshalNumbers(data, &file); err != nil {
			t.Fatal(err)
		}
		delete(file, "head")
		delete(file, "used")
		if err := os.RemoveAll(filepath.Join(s.c.store.dir, chatsDirName)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.c.store.dir, oldFileName), marshalText(file), fileMode); err != nil {
			t.Fatal(err)
		}
		dev, _ := os.ReadFile(filepath.Join(s.c.store.dir, deviceFileName))
		var device map[string]any
		if err := unmarshalNumbers(dev, &device); err != nil {
			t.Fatal(err)
		}
		delete(device, "account")
		delete(device, "on_screen")
		if err := os.WriteFile(filepath.Join(s.c.store.dir, deviceFileName), marshalText(device), fileMode); err != nil {
			t.Fatal(err)
		}
		s.server.mu.Lock()
		s.server.holds = map[string]chan struct{}{}
		s.server.mu.Unlock()
		s.start()
		s.start() // twice: the second time from the new file
		v := s.c.View()
		if v.Conversation != id || s.line(id).Title != "one" || v.ReadOnly != "" || len(s.c.Chats()) != 1 {
			t.Fatalf("card %v: %+v", card, v)
		}
		if card {
			s.c.Approve(v.Entries[1].ID)
		} else {
			s.c.Retry()
		}
		s.wait("the end", func() bool { return len(s.server.steps("one")) == 2 && !s.line(id).Busy })
		steps := s.server.steps("one")
		if card && (steps[1].Seq != 2 || s.launcher.now() != "own;1;") || !card && !reflect.DeepEqual(steps[0], steps[1]) {
			t.Errorf("card %v: %+v", card, steps)
		}
	}
}

// The server does not know the conversation any more: it stays to be read, the
// message goes in a new one. One that is thirty days old is not sent at all.
func TestForgottenConversation(t *testing.T) {
	s := newStand(t)
	s.activate()
	one := s.ask("one", said("One."))
	waitFor(t, s.c, "one", func(v View) bool { return idle(v) && len(v.Entries) == 2 })
	s.server.script("two", `{"v":1,"error":{"code":"unknown_conversation","message":"Gone."}}`)
	release := s.server.hold("two")
	s.c.Send("two")
	s.wait("the step", func() bool { return len(s.server.steps("two")) == 1 })
	s.server.script("two", said("Two."))
	release()
	v := waitFor(t, s.c, "the answer", func(v View) bool { return idle(v) && lastText(v) == "Two." })
	if v.Chat == one || len(v.Entries) != 2 || v.Entries[0].Text != "two" || s.line(v.Chat).Title != "two" {
		t.Errorf("the new one: %+v", v.Entries)
	}
	s.start()
	v = s.open(one)
	if v.ReadOnly != ReadOnlyGone || v.CanWrite || v.CanRetry || s.c.Send("more") || len(v.Entries) != 3 || lastText(v) != "Gone." {
		t.Errorf("the old one: %+v", v)
	}
	if steps := s.server.steps("two"); len(steps) != 2 || steps[1].Seq != 1 {
		t.Errorf("the steps: %+v", steps)
	}
}

// While two conversations wait: another code leaves both to be read, a late
// answer with the old one does not close the chat again; an own model that is
// connected and taken away repeats the steps of both.
func TestAnotherWayWhileTwoWait(t *testing.T) {
	s := newStand(t)
	s.activate()
	first, second := s.server.hold("one"), s.server.hold("two")
	revoked := `{"v":1,"error":{"code":"code_revoked","message":"Revoked."}}`
	one := s.ask("one", revoked)
	two := s.ask("two", revoked)
	s.wait("both", func() bool { return len(s.server.steps("one")) == 1 && len(s.server.steps("two")) == 1 })
	first()
	waitFor(t, s.c, "the end of the code", func(v View) bool { return v.Closed && !v.CanWrite })
	s.c.EnterAnotherCode()
	s.activate()
	second()
	s.wait("the late refusal", func() bool { return !s.line(two).Busy })
	if v := s.c.View(); !v.Active || v.Closed || v.ReadOnly != "" {
		t.Errorf("the new code: %+v", v)
	}
	if s.line(one).ReadOnly != ReadOnlyCode || s.line(two).ReadOnly != ReadOnlyCode {
		t.Errorf("the old ones: %+v", s.c.Chats())
	}
	if v := s.open(two); v.CanWrite || v.CanRetry || v.Entries[0].Text != "two" {
		t.Errorf("an old one: %+v", v)
	}

	first, second = s.server.hold("three"), s.server.hold("four")
	three := s.ask("three", said("Three."))
	s.ask("four", said("Four."))
	s.wait("both", func() bool { return len(s.server.steps("three")) == 1 && len(s.server.steps("four")) == 1 })
	if r := s.c.ConnectOwn(OwnInput{Key: testOwnKey}); !r.OK {
		t.Fatalf("the own model: %+v", r)
	}
	if !s.c.RemoveOwn() {
		t.Error("the own model stays")
	}
	first()
	second()
	s.wait("both answers", func() bool { return !s.line(three).Busy && idle(s.c.View()) })
	if v := s.c.View(); lastText(v) != "Four." {
		t.Errorf("the fourth: %+v", v.Entries)
	}
	if v := s.open(three); lastText(v) != "Three." {
		t.Errorf("the third: %+v", v.Entries)
	}
	if strings.Contains(s.server.everything(), testOwnKey) {
		t.Error("the key went to the chat server")
	}
}

// The launcher was put back to a build with one conversation and then updated
// again: the conversations go on, that of the old build is added to them; what
// the old build has deleted, the way back, is not promised. A greeting without a
// question is not kept.
func TestOlderBuildInBetween(t *testing.T) {
	s := newStand(t)
	s.activate()
	one := s.ask("one", answerOf(false, runItem("b", change("1;"))), said("One."))
	waitFor(t, s.c, "one", func(v View) bool { return idle(v) && lastText(v) == "One." && v.CanUndo })
	s.c.Close()
	between := func(entries ...entryFile) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(s.c.store.dir, answersDirName)); err != nil {
			t.Fatal(err)
		}
		_, _ = s.launcher.Delete(SnapshotStep), s.launcher.Delete(SnapshotStart)
		path := filepath.Join(s.c.store.dir, deviceFileName)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var device map[string]any
		if err := unmarshalNumbers(data, &device); err != nil {
			t.Fatal(err)
		}
		delete(device, "account")
		delete(device, "on_screen")
		old := map[string]any{
			"v": 1, "saved": time.Now().Add(time.Second).UnixMilli(), "conversation": "c_old", "seq": 2,
			"labels": labelsFile{Delimiter: "abcdefghijkl"}, "entries": entries,
		}
		for path, v := range map[string]any{path: device, filepath.Join(s.c.store.dir, oldFileName): old} {
			if err := os.WriteFile(path, marshalText(v), fileMode); err != nil {
				t.Fatal(err)
			}
		}
	}
	between(entryFile{Kind: EntryUser, Text: "of the old build"}, entryFile{Kind: EntryAnswer, Text: "Yes.", Seq: 1})
	s.start()
	if v := s.c.View(); v.Chat != "c_old" || !v.CanWrite || len(s.c.Chats()) != 3 {
		t.Errorf("of the old build: %+v", s.c.Chats())
	}
	if v := s.open(one); !v.CanWrite || v.CanUndo || lastText(v) != "One." {
		t.Errorf("the one before: %+v", v)
	}
	if text, ok := s.c.StepAnswer(s.c.View().Entries[2].ID, 0); ok {
		t.Errorf("an answer that was deleted: %q", text)
	}

	if !s.c.DeleteChat("c_old") {
		t.Fatal("not deleted")
	}
	s.c.Close()
	between(entryFile{Kind: EntryAnswer, Text: "Hello, I am the assistant.", Seq: 1})
	s.start()
	if err := s.c.store.flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.c.store.dir, chatFile("c_old"))); err == nil || len(s.c.Chats()) != 2 {
		t.Errorf("a greeting is kept: %+v", s.c.Chats())
	}
}

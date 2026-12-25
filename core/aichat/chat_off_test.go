package aichat

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// closedServer — the chat server that may refuse, with the status of a refusal;
// posts — where every request went; Google refuses by the place.
type closedServer struct {
	cutServer
	// refuse — the answer to a path or, by "", to everything, the relay too.
	refuse map[string]string
	posts  []string
}

func (s *closedServer) RoundTrip(r *http.Request) (*http.Response, error) {
	give := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	if strings.HasPrefix(r.URL.String(), ownModelURL) {
		return give(400, `{"error":{"code":400,"message":"User location is not supported for the API use."}}`)
	}
	if r.Method == http.MethodGet {
		return s.cutServer.RoundTrip(r)
	}
	relay := !strings.HasPrefix(r.URL.Path, "/v1/")
	s.pingMu.Lock()
	where := r.URL.Path
	if relay {
		where = "relay"
	}
	s.posts = append(s.posts, where)
	body := s.refuse[""]
	if body == "" {
		body = s.refuse[where]
	}
	s.pingMu.Unlock()
	switch {
	case body != "" && relay:
		return give(200, `{"status":403,"body":`+body+`}`)
	case body != "":
		return give(403, body)
	}
	resp, err := s.cutServer.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(data), `"error"`) {
		return give(403, string(data))
	}
	return give(200, string(data))
}

func (s *closedServer) set(refuse map[string]string) {
	s.pingMu.Lock()
	defer s.pingMu.Unlock()
	s.refuse, s.posts = refuse, nil
}

func (s *closedServer) went() []string {
	s.pingMu.Lock()
	defer s.pingMu.Unlock()
	return append([]string(nil), s.posts...)
}

// TestChatOffKeepsTheStep — the chat closed on the server is an answer: its
// words are shown, nothing is undone or repeated, and the results of the batch
// go with the next message under the same number, after a restart too; the words
// stay on the screen after it, in place of "did not answer", and so does a used up
// limit with the time until which the input is closed. An own
// model closed on the server or refused by Google says why.
func TestChatOffKeepsTheStep(t *testing.T) {
	old := retryDelays
	retryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { retryDelays = old }()
	const offText, regionText = "The chat is closed <for now>.", "Not supported in your country."
	refusal := func(code, text string) string {
		return `{"v":1,"error":{"code":"` + code + `","message":"` + text + `","scope":"own"}}`
	}
	off := refusal("chat_off", offText)

	launcher := &guardedLauncher{settings: "own;", snapshots: map[string]string{}, vpn: VPNMark{On: true, Starts: 1}}
	server := &closedServer{cutServer: cutServer{pings: []bool{true}}}
	start := func(dir string) *Controller {
		c := New(Options{
			API: launcher, Guard: launcher, Transport: server, Layout: paths.Layout{Data: paths.DataDir(dir)},
			Host: Host{Version: "test", Locale: func() string { return "en" }},
		})
		t.Cleanup(c.Close)
		ms := time.Millisecond
		c.times = guardTimes{pingEvery: ms, pingFor: ms, networkEvery: ms, networkFor: ms, lateEvery: ms, vpnGrace: ms, vpnFor: time.Second, undoFor: time.Hour}
		c.network = func() bool { return true }
		c.Load()
		return c
	}
	free := func(v View) bool { return !v.Busy && v.CanWrite }
	// say sends a message; the requests it made and the last step.
	say := func(c *Controller, text string) (View, []string, stepRequest) {
		t.Helper()
		if !c.Send(text) {
			t.Fatalf("%s: the message was not taken", text)
		}
		waitFor(t, c, text, func(v View) bool { return free(v) && len(server.went()) > 0 })
		time.Sleep(50 * time.Millisecond) // a repeat or an undo would come now
		var last stepRequest
		if all := server.all(); len(all) > 0 {
			if err := unmarshalNumbers([]byte(all[len(all)-1]), &last); err != nil {
				t.Fatal(err)
			}
		}
		return c.View(), server.went(), last
	}
	kinds := func(s stepRequest) (out []string) {
		for _, e := range s.Events {
			out = append(out, e.kind())
		}
		return out
	}
	shows := func(v View, text string) bool {
		last := v.Entries[len(v.Entries)-1]
		return last.Kind == EntryNotice && last.Notice == NoticeMessage && last.Text == text
	}

	// notices — what the notices of the conversation say.
	notices := func(v View) (out []string) {
		for _, e := range v.Entries {
			if e.Kind == EntryNotice {
				out = append(out, string(e.Notice)+": "+e.Text)
			}
		}
		return out
	}
	const offNotice, regionNotice = "message: " + offText, "message: " + regionText
	// again starts the launcher anew: the notices are want.
	dir := t.TempDir()
	again := func(c *Controller, when string, want ...string) *Controller {
		t.Helper()
		c.Close()
		c = start(dir)
		if got := notices(c.View()); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the notices after a restart: %q, want %q", when, got, want)
		}
		return c
	}
	c := start(dir)
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	waitFor(t, c, "the greeting", func(v View) bool { return free(v) && len(server.all()) == 1 })

	// The step with the results is refused.
	server.set(nil)
	server.script(answerOf(false, runItem("b1", callItem("POST", "/state/rules", "one;"))), off)
	v, went, refused := say(c, "go")
	if !shows(v, offText) {
		t.Errorf("the words of the server are not shown: %+v", v.Entries[len(v.Entries)-1])
	}
	if want := []string{pathChat, pathChat}; !reflect.DeepEqual(went, want) {
		t.Errorf("the requests went to %q, want %q", went, want)
	}
	if !reflect.DeepEqual(kinds(refused), []string{evResults}) {
		t.Fatalf("the refused step: %q", kinds(refused))
	}
	keeps := func(v View) {
		t.Helper()
		if launcher.now() != "own;one;" || !v.CanUndo || !v.CanWrite || !v.Active || v.Conversation != refused.Conversation {
			t.Errorf("after the refusal: settings %q, undo %v, write %v, active %v, conversation %s", launcher.now(), v.CanUndo, v.CanWrite, v.Active, v.Conversation)
		}
	}
	keeps(v)

	// The launcher is started anew: nothing goes by itself, the results go with
	// the message; refused again, they go with the one after it.
	server.set(nil)
	c = again(c, "refused", offNotice)
	if v := c.View(); !shows(v, offText) {
		t.Errorf("the words are not the last: %+v", v.Entries[len(v.Entries)-1])
	}
	c = again(c, "refused, the second time", offNotice)
	time.Sleep(50 * time.Millisecond)
	if went := server.went(); len(went) != 0 {
		t.Errorf("sent by itself after a restart: %q", went)
	}
	keeps(c.View())
	server.script(off)
	v, _, last := say(c, "second")
	if last.Seq != refused.Seq || !reflect.DeepEqual(kinds(last), []string{evResults, evMessage}) || !reflect.DeepEqual(last.Events[0], refused.Events[0]) {
		t.Errorf("after a restart: seq %d of %d, %v", last.Seq, refused.Seq, last.Events)
	}
	keeps(v)
	server.set(nil)
	v, went, last = say(c, "third")
	if last.Seq != refused.Seq || !reflect.DeepEqual(kinds(last), []string{evResults, evMessage, evMessage}) || !reflect.DeepEqual(last.Events[0], refused.Events[0]) || len(went) != 1 {
		t.Errorf("the next message: seq %d of %d, %v, went %q", last.Seq, refused.Seq, last.Events, went)
	}
	keeps(v)
	c = again(c, "answered", offNotice, offNotice)

	// A refusal by country by both ways keeps the words too.
	server.set(map[string]string{"": refusal("region_unsupported", regionText)})
	if v, went, _ = say(c, "fourth"); !shows(v, regionText) || !reflect.DeepEqual(went, []string{pathChat, "relay"}) {
		t.Errorf("a refusal by country: %+v, went %q", v.Entries[len(v.Entries)-1], went)
	}
	server.set(nil)
	c = again(c, "refused by country", offNotice, offNotice, regionNotice)

	// A file of an earlier version has neither the words nor the mark.
	c.Close()
	path := filepath.Join(c.store.dir, conversationFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := unmarshalNumbers(data, &file); err != nil {
		t.Fatal(err)
	}
	if file["refused"] != true {
		t.Errorf("no mark in the file: %v", file["refused"])
	}
	delete(file, "refused")
	var earlier []any
	for _, e := range file["entries"].([]any) {
		if e.(map[string]any)["t"] != string(EntryNotice) {
			earlier = append(earlier, e)
		}
	}
	file["entries"] = earlier
	if err := os.WriteFile(path, marshalText(file), fileMode); err != nil {
		t.Fatal(err)
	}
	c = again(c, "a file without the mark", string(NoticeUpstream)+": ")
	if _, _, last = say(c, "fifth"); len(last.Events) != 2 || last.Events[0]["text"] != "fourth" {
		t.Errorf("the words after a refusal by country: %v", last.Events)
	}

	// A used up limit looks after a restart as before it, the input is closed
	// until the same time.
	for _, limit := range []struct {
		code   string
		kind   NoticeKind
		closes bool
	}{{"rate_limited", NoticeHourLimit, true}, {"budget_exhausted", NoticeDayLimit, true}, {"code_limit", NoticeCodeLimit, false}} {
		type look struct {
			notice             NoticeKind
			text, retry, until string
			limit              int
			write, again       bool
		}
		lookOf := func(v View) look {
			at := func(p *time.Time) string {
				if p == nil {
					return ""
				}
				return p.UTC().Format(time.RFC3339Nano)
			}
			last := v.Entries[len(v.Entries)-1]
			return look{last.Notice, last.Text, at(last.RetryAt), at(v.LockedUntil), last.Limit, v.CanWrite, v.CanRetry}
		}
		const text = "The limit is used up."
		body := `{"v":1,"error":{"code":"` + limit.code + `","message":"` + text + `"}}`
		if limit.closes {
			body = fmt.Sprintf(`{"v":1,"error":{"code":%q,"message":%q,"limit":30,"retry_at":%d}}`, limit.code, text, time.Now().Unix()+3)
		}
		server.set(map[string]string{pathChat: body})
		if !c.Send("over " + limit.code) {
			t.Fatalf("%s: the message was not taken", limit.code)
		}
		before := lookOf(waitFor(t, c, limit.code, func(v View) bool { return !v.Busy && len(server.went()) > 0 }))
		if before.notice != limit.kind || before.text != text || before.write == limit.closes || (before.until != "") != limit.closes {
			t.Errorf("%s: %+v", limit.code, before)
		}
		server.set(nil)
		c = again(c, limit.code, string(limit.kind)+": "+text)
		if after := lookOf(c.View()); after != before {
			t.Errorf("%s: after a restart %+v, before it %+v", limit.code, after, before)
		}
		if limit.closes {
			// The time has passed while the launcher was closed.
			waitFor(t, c, "the input opens", func(v View) bool { return v.CanWrite })
			before = lookOf(c.View())
			c = again(c, limit.code+" is over", string(limit.kind)+": "+text)
			if after := lookOf(c.View()); after != before || !after.write || after.until != "" {
				t.Errorf("%s: after its time %+v, before a restart %+v", limit.code, after, before)
			}
		}
		if went := server.went(); len(went) != 0 {
			t.Errorf("%s: sent by itself after a restart: %q", limit.code, went)
		}
		if _, _, last = say(c, "next"); len(last.Events) != 2 || last.Events[0]["text"] != "over "+limit.code {
			t.Errorf("%s: the next message: %v", limit.code, last.Events)
		}
		c = again(c, limit.code+", answered")
	}

	// The mode with an own key is closed: the reason, the chat stays off, the
	// promo code works.
	c = start(t.TempDir())
	in := OwnInput{Key: testOwnKey, Level: LevelLow}
	server.set(map[string]string{pathActivate: off})
	if r := c.ConnectOwn(in); r.OK || r.Offline || r.Message != offText {
		t.Errorf("connecting: %+v", r)
	}
	if m := c.CheckLink(&in, func(LinkCheck) {}).Model; m == nil || m.State != ModelFailed || m.Offline || m.Message != offText {
		t.Errorf("the check of a chat that is off: %+v", m)
	}
	if v := c.View(); v.Active || v.Own != nil {
		t.Errorf("the chat is on: %+v", v)
	}
	if went := server.went(); !reflect.DeepEqual(went, []string{pathActivate, pathActivate}) {
		t.Errorf("the activations went to %q", went)
	}
	server.set(nil)
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Errorf("the promo code: %+v", r)
	}
	waitFor(t, c, "the greeting", func(v View) bool { return free(v) && len(server.went()) == 2 })
	server.set(map[string]string{pathChat: off})
	if m := c.CheckLink(&in, func(LinkCheck) {}).Model; m == nil || m.State != ModelFailed || m.Offline || m.Message != offText {
		t.Errorf("the check: %+v", m)
	}
	if went := server.went(); !reflect.DeepEqual(went, []string{pathChat}) {
		t.Errorf("the check went to %q", went)
	}

	// Google refuses by the place: the words of the server, not of the launcher.
	const placeText = "Google says its API is not available in your location."
	place := `{"v":1,"error":{"code":"own_model_failed","message":"` + placeText + `","model_status":400}}`
	server.set(nil)
	server.script(modelAsk("m1"), place, modelAsk("m2"), place, modelAsk("m3"), place, modelAsk("m4"), place)
	if m := c.CheckLink(&in, func(LinkCheck) {}).Model; m == nil || m.State != ModelRefused || m.Message != placeText {
		t.Errorf("the check of a refused place: %+v", m)
	}
	if r := c.ConnectOwn(in); !r.OK {
		t.Fatalf("connecting: %+v", r)
	}
	v, _, _ = say(c, "hello")
	if last := v.Entries[len(v.Entries)-1]; last.Notice != NoticeOwnModel || last.Text != placeText || !last.Answered || last.AskServer != "Google" {
		t.Errorf("a refused place: %+v", last)
	}
}

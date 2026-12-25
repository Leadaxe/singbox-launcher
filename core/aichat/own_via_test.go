package aichat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"singbox-launcher/internal/paths"
)

// viaServer — the chat server by a script for each way, with the bodies of the
// steps, and the service of the model, whose key must be its own.
type viaServer struct {
	mu      sync.Mutex
	direct  []string
	relay   []string // empty — the relay is cut
	steps   []string // "direct <body>", "relay <body>"
	asked   []string // hosts of the services
	status  int      // of the service, 0 — an answer
	refusal string
	exits   []*PathExit
}

func (s *viaServer) RoundTrip(r *http.Request) (*http.Response, error) {
	raw := []byte{}
	if r.Body != nil {
		raw, _ = io.ReadAll(r.Body)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	give := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	const empty = `{"v":1,"items":[],"done":true}`
	switch {
	case r.Header.Get("Authorization") != "" && strings.HasSuffix(r.URL.Path, "/chat/completions"):
		s.asked = append(s.asked, r.URL.Host)
		if sent := SentOf(r.Context()); sent != nil && len(s.exits) > 0 {
			sent.Went(PathVPN, s.exits[0])
			s.exits = s.exits[1:]
		}
		if s.status != 0 {
			return give(s.status, s.refusal)
		}
		return give(200, `{"model":"m","choices":[],"usage":{"prompt_tokens":5,"completion_tokens":1}}`)
	case r.Method == http.MethodGet:
		return give(200, `{"ok":true}`)
	case strings.HasPrefix(r.URL.String(), "https://script.google.com"):
		var envelope struct {
			Path string          `json:"path"`
			Body json.RawMessage `json:"body"`
		}
		_ = json.Unmarshal(raw, &envelope)
		if envelope.Path != pathChat || len(s.relay) == 0 {
			return nil, io.ErrUnexpectedEOF
		}
		s.steps = append(s.steps, "relay "+string(envelope.Body))
		answer := s.relay[0]
		s.relay = s.relay[1:]
		return give(200, `{"status":200,"body":`+answer+`}`)
	case r.URL.Path == pathChat:
		s.steps = append(s.steps, "direct "+string(raw))
		if len(s.direct) == 0 {
			return give(200, empty)
		}
		answer := s.direct[0]
		s.direct = s.direct[1:]
		return give(200, answer)
	}
	return give(200, empty)
}

func (s *viaServer) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

func (s *viaServer) take() (steps, asked []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	steps, asked = s.steps, s.asked
	s.steps, s.asked = nil, nil
	return steps, asked
}

const googlePlace = `[{"error":{"code":400,"message":"User location is not supported for the API use.","status":"FAILED_PRECONDITION"}}]`

type viaStep struct {
	way     string
	Seq     int             `json:"seq"`
	Own     map[string]any  `json:"own_model"`
	Events  json.RawMessage `json:"events"`
	Results []any           `json:"model_results"`
}

func readStep(t *testing.T, raw string) viaStep {
	t.Helper()
	way, body, _ := strings.Cut(raw, " ")
	s := viaStep{way: way}
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func startVia(t *testing.T, server *viaServer, dir string) *Controller {
	t.Helper()
	c := New(Options{API: &fakeAPI{state: []byte(`{}`)}, Layout: paths.Layout{Data: paths.DataDir(dir)}, Transport: server,
		Host: Host{Version: "test", Locale: func() string { return "en" }, Path: func(string) PathKind { return PathVPN }}})
	t.Cleanup(c.Close)
	c.client.relayRetries = nil
	c.Load()
	return c
}

func connectVia(t *testing.T, server *viaServer, dir string, in OwnInput) *Controller {
	t.Helper()
	c := startVia(t, server, dir)
	if r := c.ConnectOwn(in); !r.OK {
		t.Fatalf("connection: %+v", r)
	}
	waitFor(t, c, "the greeting", func(v View) bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return idle(v) && len(server.steps) > 0
	})
	server.take()
	return c
}

func sayVia(t *testing.T, c *Controller, server *viaServer, text string) (View, []viaStep, []string) {
	t.Helper()
	if !c.Send(text) {
		t.Fatalf("%s: not taken", text)
	}
	return doneVia(t, c, server, text)
}

func doneVia(t *testing.T, c *Controller, server *viaServer, what string) (View, []viaStep, []string) {
	t.Helper()
	waitFor(t, c, what, func(View) bool {
		server.mu.Lock()
		began := len(server.steps) > 0
		server.mu.Unlock()
		return began && idle(c.View())
	})
	raw, asked := server.take()
	var steps []viaStep
	for _, s := range raw {
		steps = append(steps, readStep(t, s))
	}
	return c.View(), steps, asked
}

func lastOf(v View) Entry { return v.Entries[len(v.Entries)-1] }

func placed(message string) string {
	return `{"v":1,"error":{"code":"own_model_failed","message":"` + message + `","model_status":400,"detail":"User location is not supported for the API use.","region":true}}`
}

// TestViaServerIsAsked — a refusal by country is asked about: "Not now" leaves an
// ordinary refusal, the key has not gone to the L×Box server; with the consent the
// same step goes again, once, with the key, and the launcher asks the service no
// more. The question, the model and the way outlive a restart.
func TestViaServerIsAsked(t *testing.T) {
	server, dir := &viaServer{}, t.TempDir()
	c := connectVia(t, server, dir, OwnInput{Key: testOwnKey})
	exit := &PathExit{Server: "Amsterdam", Direction: "AI NL", Pool: 10}
	refuse := func() {
		server.set(func() {
			server.status, server.refusal, server.exits = 400, googlePlace, []*PathExit{exit}
			server.direct = []string{modelAsk("m1"), placed("No answer.")}
		})
	}
	refuse()
	v, steps, asked := sayVia(t, c, server, "hi")
	e := lastOf(v)
	if e.Notice != NoticeOwnModel || e.AskServer != "Google" || e.Model != "gemini-3.5-flash-lite" || !e.Answered ||
		!reflect.DeepEqual(e.Exit, exit) || e.Path != PathVPN || len(asked) != 1 {
		t.Fatalf("the card: %+v, asked %q", e, asked)
	}
	first := steps[0]
	want := map[string]any{"model": "gemini-3.5-flash-lite", "auto": true}
	if len(steps) != 2 || !reflect.DeepEqual(first.Own, want) || len(steps[1].Results) != 1 {
		t.Fatalf("the steps without the setting: %+v", steps)
	}

	c.Close()
	c = startVia(t, server, dir)
	if e = lastOf(c.View()); e.AskServer != "Google" || !reflect.DeepEqual(e.Exit, exit) || e.Model == "" || !e.Answered {
		t.Fatalf("after a restart: %+v", e)
	}
	c.NotViaServer(e.ID)
	if v = c.View(); lastOf(v).AskServer != "" || !v.CanRetry || v.Own.ViaServer || c.GoViaServer(e.ID) {
		t.Fatalf("after Not now: %+v", lastOf(v))
	}
	refuse()
	c.Retry()
	v, _, _ = doneVia(t, c, server, "the repeat")
	e = lastOf(v)

	server.set(func() { server.direct = []string{answerOf(true, map[string]any{"type": "text", "text": "Done."})} })
	if !c.GoViaServer(e.ID) || c.GoViaServer(e.ID) {
		t.Fatal("the consent was not taken once")
	}
	v, steps, asked = doneVia(t, c, server, "through the server")
	if len(steps) != 1 || len(asked) != 0 || lastOf(v).Text != "Done." || !v.Own.ViaServer {
		t.Fatalf("through the server: %+v, asked %q, %+v", steps, asked, lastOf(v))
	}
	want = map[string]any{"model": "gemini-3.5-flash-lite", "auto": true, "via": "server", "service": "google",
		"models": []any{"gemini-3.5-flash-lite", "gemini-3.1-flash-lite"}, "key": testOwnKey}
	if s := steps[0]; s.Seq != first.Seq || string(s.Events) != string(first.Events) || s.Results != nil || !reflect.DeepEqual(s.Own, want) {
		t.Errorf("the repeated step: %+v", s)
	}
	users := 0
	for _, x := range v.Entries {
		if x.Kind == EntryUser {
			users++
		}
	}
	if users != 1 {
		t.Errorf("the message is shown %d times", users)
	}
	c.Close()
	noKeyOnDisk(t, filepath.Join(paths.DataDir(dir).Bin(), dirName))
	if again := startVia(t, server, dir); !again.View().Own.ViaServer {
		t.Error("the setting is not kept")
	}
}

// TestViaServerWays — the key goes with every request of a step; a refusal of the
// service by country goes by the relay, the same step; refused there too, it is a
// card without a question; the requests of the server are counted once.
func TestViaServerWays(t *testing.T) {
	server := &viaServer{}
	c := connectVia(t, server, t.TempDir(), OwnInput{Key: testOwnKey, ViaServer: true})
	refused := func(requests, tokens int) string {
		return fmt.Sprintf(`{"v":1,"error":{"code":"region_unsupported","message":"Google refused.","region":true,"model_status":400,"detail":"no %s"},"own_used":{"a":{"requests":%d,"tokens":%d}}}`, testOwnKey, requests, tokens)
	}
	done := func(requests, tokens int) string {
		return fmt.Sprintf(`{"v":1,"items":[{"type":"text","text":"Done."}],"done":true,"own_used":{"a":{"requests":%d,"tokens":%d},"b":{"requests":1,"tokens":0}}}`, requests, tokens)
	}
	server.set(func() { server.direct, server.relay = []string{refused(1, 50)}, []string{refused(2, 100)} })
	v, steps, asked := sayVia(t, c, server, "hi "+testOwnKey)
	e := lastOf(v)
	if e.Notice != NoticeOwnModel || e.Text != "Google refused." || strings.Contains(e.Detail, testOwnKey) || e.AskServer != "" || e.Path != "" || !v.CanRetry || len(asked) != 0 {
		t.Fatalf("refused by both ways: %+v, asked %q", e, asked)
	}
	if len(steps) != 2 || steps[0].way != "direct" || steps[1].way != "relay" || steps[0].Seq != steps[1].Seq ||
		string(steps[0].Events) != string(steps[1].Events) || !reflect.DeepEqual(steps[0].Own, steps[1].Own) || steps[0].Own["key"] != testOwnKey {
		t.Fatalf("the ways: %+v", steps)
	}
	if strings.Contains(string(steps[0].Events), testOwnKey) {
		t.Error("the key is in the message")
	}
	if c.client.regionBlocked {
		t.Error("a refusal of the service is taken for one of the chat server")
	}
	if v.Own.Today != (Used{2, 100}) {
		t.Errorf("counted: %+v", v.Own.Today)
	}
	status := `{"v":1,"items":[{"type":"status","text":"Thinking"}],"status":true,"done":false,"own_used":{"a":{"requests":3,"tokens":150}}}`
	server.set(func() { server.direct, server.relay = []string{refused(3, 150)}, []string{status, done(1, 7)} })
	c.Retry()
	v, steps, _ = doneVia(t, c, server, "the repeat")
	if lastOf(v).Text != "Done." {
		t.Fatalf("the repeat: %+v", lastOf(v))
	}
	for _, s := range steps {
		if s.Own["key"] != testOwnKey || s.Own["via"] != "server" {
			t.Errorf("without the key: %+v", s)
		}
	}
	// 3 + 1 of the first step; the next one is counted anew: 1 + 1.
	if v.Own.Today != (Used{5, 157}) || v.Own.Conversation != (Used{5, 157}) || v.Own.TodayByModel["b"] != (Used{1, 0}) {
		t.Errorf("counted: %+v %+v", v.Own.Today, v.Own.TodayByModel)
	}

	// The check goes the same way and does not name a way of this computer.
	server.set(func() {
		fits := `{"v":1,"items":[],"done":true,"check":{"ok":true,"tools":true}}`
		server.relay = []string{fits, fits, fits} // the conversation is on it
	})
	in, _ := c.OwnForm()
	check := c.CheckLink(&in, func(LinkCheck) {})
	if m := check.Model; m == nil || !m.Tools || m.Path != PathServer || m.Took != 0 {
		t.Errorf("the check: %+v", m)
	}
	if _, asked = server.take(); len(asked) != 0 {
		t.Errorf("the service was asked from here: %q", asked)
	}
}

// TestViaServerOnlyByItsAddress — the setting does nothing for another address:
// the key stays here, there is no question. A known one is told by the exact
// address, and OpenAI refuses by country in its own words.
func TestViaServerOnlyByItsAddress(t *testing.T) {
	models := map[Level][]string{LevelLow: {"m", "n"}}
	for address, id := range map[string]string{
		"https://api.openai.com/v1": "openai", "api.openai.com/v1/": "openai", "https://api.openai.com/v1/chat/completions": "openai",
		"https://openrouter.ai/api/v1": "openrouter", "https://api.deepseek.com": "deepseek", "https://api.deepseek.com/v1": "deepseek",
		"http://api.openai.com/v1": "", "https://api.openai.com": "", "https://api.openai.com/v2": "", "https://api.openai.com:8443/v1": "",
		"https://api.openai.com.example.com/v1": "", "https://my.example.com/api.openai.com/v1": "", "https://openrouter.ai/v1": "", "https://deepseek.com": "",
	} {
		in := OwnInput{Service: ServiceCustom, Address: address, Key: testCustomKey, Models: models, ViaServer: true}
		told := in.model(true).forServer()
		if got, _ := told["service"].(string); got != id || (id == "") != (told["key"] == nil) {
			t.Errorf("%s: %v", address, told)
		}
	}

	server := &viaServer{}
	c := connectVia(t, server, t.TempDir(), OwnInput{Service: ServiceCustom, Address: "https://my.example.com/v1", Key: testCustomKey, Models: models, ViaServer: true})
	server.set(func() {
		server.status, server.refusal = 400, googlePlace
		server.direct = []string{modelAsk("m1"), placed("No answer.")}
	})
	v, steps, asked := sayVia(t, c, server, "hi")
	if e := lastOf(v); e.AskServer != "" || e.Notice != NoticeOwnModel || !reflect.DeepEqual(asked, []string{"my.example.com"}) {
		t.Errorf("another address: %+v, asked %q", lastOf(v), asked)
	}
	for _, s := range steps {
		if s.Own["via"] != nil || s.Own["key"] != nil {
			t.Errorf("the key of another address went to the server: %v", s.Own)
		}
	}

	// The keys of the same place do not take the setting of another one.
	if in, _ := c.OwnFormOf(ServiceGoogle, ""); in.ViaServer {
		t.Error("the setting went to another service")
	}
	if r := c.ConnectOwn(OwnInput{Service: ServiceCustom, Address: "https://api.openai.com/v1", Key: testCustomKey, Models: models}); !r.OK {
		t.Fatalf("connection: %+v", r)
	}
	server.set(func() {
		server.status, server.refusal = 403, `{"error":{"message":"Country, region, or territory not supported"}}`
		server.direct = []string{modelAsk("m1"), `{"v":1,"error":{"code":"own_model_key","message":"No answer.","model_status":403}}`}
	})
	v, _, asked = sayVia(t, c, server, "again")
	if e := lastOf(v); e.AskServer != "OpenAI" || len(asked) != 1 || e.Detail != "Country, region, or territory not supported" {
		t.Errorf("OpenAI: %+v, asked %q", e, asked)
	}

	// The check says it too; another refusal is without a question.
	server.set(func() { server.direct = []string{modelAsk("m1"), placed("No."), modelAsk("m2"), placed("No.")} })
	in, _ := c.OwnForm()
	if check := c.CheckLink(&in, func(LinkCheck) {}); len(check.Models) != 2 || check.Models[0].AskServer != "OpenAI" || check.Models[1].Stops {
		t.Errorf("the check: %+v", check.Models)
	}
	server.set(func() {
		server.status, server.refusal, server.exits = 500, `{"error":{"message":"busy"}}`, nil
		server.direct = []string{modelAsk("m1"), `{"v":1,"error":{"code":"own_model_failed","message":"No answer.","model_status":500,"detail":"busy"}}`}
		server.asked, server.steps = nil, nil
	})
	v, _, _ = sayVia(t, c, server, "third")
	if e := lastOf(v); e.AskServer != "" || e.Model != "n" || e.Path != "" || e.Answered {
		t.Errorf("busy: %+v", e)
	}
	if data, err := os.ReadFile(filepath.Join(c.store.dir, conversationFileName)); err == nil && strings.Contains(string(data), testCustomKey) {
		t.Error("the key is in the conversation")
	}
}

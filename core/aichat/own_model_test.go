package aichat

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

const testOwnKey = "AIzaSyTest-own_key.0123456789abcdefghijk"

// ownServers — the chat server by a script and, at the address of Google, a
// stand-in on a local port.
type ownServers struct {
	fakeServer
	google *url.URL
	real   http.RoundTripper
	direct string // requests with this beginning go to the network as they are

	mu   sync.Mutex
	chat []string // every byte that left for the chat server, headers too
}

func (s *ownServers) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasPrefix(r.URL.String(), ownModelURL) {
		to := r.Clone(r.Context())
		to.URL.Scheme, to.URL.Host, to.Host = s.google.Scheme, s.google.Host, ""
		return s.real.RoundTrip(to)
	}
	if s.direct != "" && strings.HasPrefix(r.URL.String(), s.direct) {
		return s.real.RoundTrip(r)
	}
	dump, err := httputil.DumpRequestOut(r, true)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.chat = append(s.chat, string(dump))
	s.mu.Unlock()
	if r.URL.Path == pathHealth {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Request: r}, nil
	}
	return s.fakeServer.RoundTrip(r)
}

func (s *ownServers) everything() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.chat, "\n")
}

// google — answers by the name of the model.
type google struct {
	mu     sync.Mutex
	status map[string]int // 0 — an answer
	asked  []string
	bad    []string
}

func (g *google) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model    string `json:"model"`
		Messages []any  `json:"messages"`
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	g.mu.Lock()
	defer g.mu.Unlock()
	if err != nil || r.URL.Path != "/v1beta/openai/chat/completions" || r.Header.Get("Authorization") != "Bearer "+testOwnKey || len(body.Messages) != 1 {
		g.bad = append(g.bad, fmt.Sprintf("%s %v %v", r.URL.Path, err, body))
	}
	g.asked = append(g.asked, body.Model)
	if status := g.status[body.Model]; status != 0 {
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"error":{"code":%d,"message":"refused for the key %s…","status":"RESOURCE_EXHAUSTED"}}`, status, testOwnKey[:20])
		return
	}
	_, _ = fmt.Fprintf(w, `{"model":%q,"choices":[{"message":{"role":"assistant","content":"seen %s"}}],"usage":{"prompt_tokens":100,"completion_tokens":11}}`, body.Model, testOwnKey)
}

func (g *google) take() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := g.asked
	g.asked = nil
	return out
}

func (g *google) refuse(status map[string]int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.status = status
}

func modelAsk(id string) string {
	return `{"v":1,"items":[],"done":false,"model_requests":[{"id":"` + id + `","path":"chat/completions","timeout_ms":120000,"body":{"model":"x","messages":[{"role":"user","content":"hi ` + id + `"}]}}]}`
}

// TestOwnModelKeepsItsKey — an own model answers without a promo code: the
// launcher asks Google with the key and returns the answers under the same
// number of the step; the queue goes down from the chosen strength and stops at
// a bad key; the key is in no byte sent to the chat server and in no file of the
// conversation; the requests and the tokens of the day are counted.
func TestOwnModelKeepsItsKey(t *testing.T) {
	g := &google{}
	stand := httptest.NewServer(g)
	defer stand.Close()
	address, err := url.Parse(stand.URL)
	if err != nil {
		t.Fatal(err)
	}
	server := &ownServers{google: address, real: &http.Transport{DisableKeepAlives: true}}
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	c := New(Options{API: &fakeAPI{state: []byte(`{}`)}, Layout: layout, Transport: server, Host: Host{
		Version: "test", Locale: func() string { return "en" }, Path: func(string) PathKind { return PathVPN },
	}})
	defer c.Close()

	// Saved without Connect; nothing has left.
	c.KeepOwn(OwnInput{Key: " " + testOwnKey[:10] + "\n" + testOwnKey[10:] + "\u200b", Level: LevelMedium})
	if in, connected := c.OwnForm(); connected || in.Key != testOwnKey || in.Level != LevelMedium || server.everything() != "" {
		t.Fatalf("the draft: %+v %v", in, connected)
	}

	// "Check connection" of a chat that is off: the server and the model.
	const good = `{"v":1,"items":[],"done":true,"check":{"ok":true,"tools":true}}`
	server.script(modelAsk("m0"), good, modelAsk("m0"), good, modelAsk("m0"), good)
	in, _ := c.OwnForm()
	check := c.CheckLink(&in, func(LinkCheck) {})
	if check.Server == nil || !check.Server.OK || check.Server.Path != PathVPN || check.Model == nil ||
		check.Model.State != ModelAnswers || !check.Model.Tools || check.Model.Path != PathVPN || c.View().Active {
		t.Fatalf("the check: %+v %+v", check.Server, check.Model)
	}
	if got := g.take(); !reflect.DeepEqual(got, []string{"gemini-3.5-flash-lite", "gemini-3.1-flash-lite", "gemini-3-flash-preview"}) || len(check.Models) != 3 {
		t.Fatalf("the check asked %q", got)
	}

	if r := c.ConnectOwn(in); !r.OK {
		t.Fatalf("connection: %+v", r)
	}
	if sent := server.everything(); !strings.Contains(sent, `"own_model":true`) || strings.Contains(sent, `"code"`) {
		t.Fatalf("the activation without a code: %s", sent)
	}
	v := waitFor(t, c, "the greeting", func(v View) bool { return idle(v) && len(server.all()) == 7 })
	if v.HasPromo || v.Own == nil || !v.Own.On || v.Permissions.Bypass || v.Permissions.Change || !v.Permissions.Logs {
		t.Fatalf("after the connection: %+v %+v", v.Own, v.Permissions)
	}

	ask := func(text string, script ...string) (View, []string) {
		t.Helper()
		n := len(server.all())
		server.script(script...)
		if !c.Send(text) {
			t.Fatal("the message was not taken")
		}
		v := waitFor(t, c, text, func(v View) bool { return idle(v) && len(server.all()) >= n+len(script) })
		return v, server.all()[n:]
	}
	fields := func(body string) (seq json.Number, results []map[string]any, own map[string]any) {
		t.Helper()
		var j struct {
			Seq     json.Number      `json:"seq"`
			Own     map[string]any   `json:"own_model"`
			Results []map[string]any `json:"model_results"`
		}
		if err := unmarshalNumbers([]byte(body), &j); err != nil {
			t.Fatal(err)
		}
		return j.Seq, j.Results, j.Own
	}

	// The queue: the first one is over its limit, the next has no such model, the
	// third answers and goes on within this message.
	g.refuse(map[string]int{"gemini-3-flash-preview": 429, "gemini-3.5-flash-lite": 404})
	v, sent := ask("my key is "+testOwnKey, modelAsk("m1"), modelAsk("m2"),
		`{"v":1,"items":[{"type":"text","text":"Done."}],"done":true,"model":"gemini-3.1-flash-lite"}`)
	if got := g.take(); !reflect.DeepEqual(got, []string{"gemini-3-flash-preview", "gemini-3.5-flash-lite", "gemini-3.1-flash-lite", "gemini-3.1-flash-lite"}) {
		t.Errorf("the queue: %q", got)
	}
	first, _, own := fields(sent[0])
	if own["model"] != "gemini-3-flash-preview" || own["auto"] != true {
		t.Errorf("the mode in the step: %v", own)
	}
	for i, id := range []string{"m1", "m2"} {
		seq, results, _ := fields(sent[i+1])
		if seq != first || len(results) != 1 || results[0]["id"] != id || results[0]["status"] != json.Number("200") {
			t.Errorf("the answer of the model: seq %v of %v, %v", seq, first, results)
		}
	}
	last := v.Entries[len(v.Entries)-1]
	if last.Text != "Done." || last.Model != "gemini-3.1-flash-lite" {
		t.Errorf("the answer: %+v", last)
	}

	// A lost step begins again, the model is not asked about the same twice.
	g.refuse(nil)
	_, sent = ask("again", modelAsk("m3"), `{"v":1,"error":{"code":"model_lost","message":""}}`,
		strings.Replace(modelAsk("m3"), `"id":"m3"`, `"id":"m4"`, 1), answerOf(true, map[string]any{"type": "text", "text": "Well."}))
	if got := g.take(); !reflect.DeepEqual(got, []string{"gemini-3-flash-preview"}) || sent[0] != sent[2] {
		t.Errorf("a lost step: asked %q", got)
	}
	if _, results, _ := fields(sent[3]); len(results) != 1 || results[0]["id"] != "m4" {
		t.Errorf("the kept answer: %v", results)
	}

	// A summary of the conversation: one request of the key, counted as any other.
	server.script(modelAsk("m7"), compressedAnswer)
	if why := c.CompressChat(c.View().Chat); why != "" {
		t.Errorf("not compressed: %s", why)
	}
	v = waitFor(t, c, "the summary", func(v View) bool { return idle(v) && v.Entries[len(v.Entries)-1].Kind == EntryCompressed })
	if got := g.take(); !reflect.DeepEqual(got, []string{"gemini-3-flash-preview"}) || v.Own.Today.Requests != 9 {
		t.Errorf("the summary: asked %q, %+v", got, v.Own.Today)
	}

	// A bad key stops the queue; the refusal is kept, the question too.
	g.refuse(map[string]int{"gemini-3-flash-preview": 403})
	v, sent = ask("third", modelAsk("m5"), `{"v":1,"error":{"code":"own_model_key","message":"The key was not accepted.","model_status":403}}`)
	if got := g.take(); len(got) != 1 {
		t.Errorf("a bad key does not stop the queue: %q", got)
	}
	if _, results, _ := fields(sent[1]); results[0]["body"] != nil || results[0]["status"] != json.Number("403") {
		t.Errorf("the refusal of a key: %v", results)
	}
	if last := v.Entries[len(v.Entries)-1]; last.Notice != NoticeOwnModel || !v.CanRetry || last.Path != "" ||
		last.Detail != "refused for the key ***…" {
		t.Errorf("the card of the refusal: %+v", last)
	}

	// Google is not reached: the way is named, nothing is counted.
	stand.Close()
	old := retryDelays
	retryDelays = nil
	defer func() { retryDelays = old }()
	v, _ = ask("fourth", modelAsk("m6"), `{"v":1,"error":{"code":"own_model_failed","message":"No answer.","model_status":0}}`)
	if last := v.Entries[len(v.Entries)-1]; last.Path != PathVPN {
		t.Errorf("no connection: %+v", last)
	}

	// 3 of the check, 4 of the queue, 1 of the repeat, 1 of the summary, 1 of the bad key.
	if v.Own.Today != (Used{10, 7 * 111}) || v.Own.Conversation != (Used{7, 4 * 111}) || v.Own.TodayByModel["gemini-3.1-flash-lite"] != (Used{3, 333}) {
		t.Errorf("the usage: %+v", v.Own)
	}
	if u := *c.device.OwnUsage; len(u.on(time.Now().AddDate(0, 0, 1))) != 0 {
		t.Error("the usage of yesterday is shown as of today")
	}

	if len(g.bad) > 0 {
		t.Errorf("requests to Google: %q", g.bad)
	}
	for _, piece := range []string{testOwnKey, testOwnKey[:20]} {
		if strings.Contains(server.everything(), piece) {
			t.Errorf("the key went to the chat server: %q", piece)
		}
	}
	if err := c.store.flush(); err != nil {
		t.Fatal(err)
	}
	noKeyOnDisk(t, filepath.Join(layout.Data.Bin(), dirName))

	// After a restart the refusal is there and the place of the key too; without
	// the key the chat is off and it is nowhere.
	again := New(c.opts)
	defer again.Close()
	again.Load()
	v = again.View()
	if last := v.Entries[len(v.Entries)-1]; last.Notice != NoticeOwnModel || last.Path != PathVPN || !v.CanRetry {
		t.Errorf("the refusal after a restart: %+v", last)
	}
	if !again.RemoveOwn() || again.View().Active {
		t.Error("the chat is on without a key and a code")
	}
	if in, connected := again.OwnForm(); in.Key != "" || connected {
		t.Errorf("the key was not deleted: %+v", in)
	}
}

// noKeyOnDisk — the key is only in the file of the settings of the chat.
func noKeyOnDisk(t *testing.T, dir string) {
	t.Helper()
	seen := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, answersExt) {
			z, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				return err
			}
			if data, err = io.ReadAll(z); err != nil {
				return err
			}
		}
		seen++
		if own := d.Name() == deviceFileName; own != bytes.Contains(data, []byte(testOwnKey)) {
			t.Errorf("the key in %s: %v", d.Name(), !own)
		}
		return nil
	})
	if err != nil || seen < 2 {
		t.Fatalf("the files of the chat: %d %v", seen, err)
	}
}

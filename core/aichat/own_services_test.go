package aichat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"singbox-launcher/internal/paths"
)

const testCustomKey = "sk-custom-TEST-0123456789abcdef"

// customService — a stand-in of a service at an address of the person. Its
// journal holds every request with the key it came with.
type customService struct {
	mu      sync.Mutex
	list    func(w http.ResponseWriter, path string)
	to      string         // of a redirect
	status  map[string]int // by the model; 0 — an answer
	journal []string
	asked   []string
	efforts []bool // reasoning_effort was in the body
}

func (s *customService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.journal = append(s.journal, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
	if r.Method == http.MethodGet {
		s.list(w, r.URL.Path)
		return
	}
	model, _ := body["model"].(string)
	_, effort := body["reasoning_effort"]
	s.asked, s.efforts = append(s.asked, model), append(s.efforts, effort)
	if status := s.status[model]; status != 0 {
		if s.to != "" {
			w.Header().Set("Location", s.to+r.URL.Path)
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"error":{"message":"%s is not for %s"}}`, model, testCustomKey)
		return
	}
	_, _ = fmt.Fprintf(w, `{"model":%q,"choices":[]}`, model)
}

func (s *customService) take() (asked []string, efforts []bool, journal string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	asked, efforts, journal = s.asked, s.efforts, strings.Join(s.journal, "\n")
	s.asked, s.efforts, s.journal = nil, nil, nil
	return asked, efforts, journal
}

// TestOwnKeysStayWithTheirServices — the file of the build that knew Google only
// is read as it is; every key is saved with its service and address and goes
// there only: not with a check, a list, a step or a redirect. The fields that
// build reads hold nothing of another service and no Google that is on while a
// custom address answers. A custom address goes on after 402 and 403, its last
// words are shown without the key.
func TestOwnKeysStayWithTheirServices(t *testing.T) {
	g := &google{}
	googleStand := httptest.NewServer(g)
	defer googleStand.Close()
	googleURL, _ := url.Parse(googleStand.URL)
	custom, foreign := &customService{}, &customService{}
	listed := func(w http.ResponseWriter, _ string) {
		_, _ = w.Write([]byte(`{"data":[{"id":"models/a","supported_parameters":["tools"]},{"id":"b","supported_parameters":[],"context_length":32768},{"id":"c","supported_parameters":null,"context_length":128000},{"id":"bad name"}]}`))
	}
	custom.list, foreign.list = listed, listed
	stand, far := httptest.NewServer(custom), httptest.NewServer(foreign)
	defer stand.Close()
	defer far.Close()

	server := &ownServers{google: googleURL, real: &http.Transport{DisableKeepAlives: true}, direct: "http://127.0.0.1"}
	dir := t.TempDir()
	layout := paths.Layout{Data: paths.DataDir(dir)}
	file := filepath.Join(layout.Data.Bin(), dirName, deviceFileName)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"token":"tokentokentoken","active":true,"own_only":true,"level":"high","permissions":{"logs":true},"own_model":{"key":"` + testOwnKey + `","level":"medium","on":true}}`
	if err := os.WriteFile(file, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	start := func() *Controller {
		c := New(Options{API: &fakeAPI{state: []byte(`{}`)}, Layout: layout, Transport: server,
			Host: Host{Version: "test", Locale: func() string { return "en" }}})
		t.Cleanup(c.Close)
		c.Load()
		return c
	}
	c := start()
	in, connected := c.OwnForm()
	if !connected || in.Key != testOwnKey || in.Level != LevelMedium || in.Service != ServiceGoogle || !c.View().Own.On || in.Changed() {
		t.Fatalf("the file of the old build: %+v %v", in, connected)
	}
	// What the old build would read: its own two fields.
	oldBuild := func() (now, draft *googleRecord, all string) {
		t.Helper()
		if err := c.store.flush(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Now   *googleRecord `json:"own_model"`
			Draft *googleRecord `json:"own_draft"`
		}
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		return f.Now, f.Draft, string(data)
	}

	// Another service: an empty key, nothing went anywhere.
	address := stand.URL
	if in, _ = c.OwnFormOf(ServiceCustom, address+"/v1"); in.Key != "" || in.Ready() {
		t.Fatalf("a new address begins with %+v", in)
	}
	c.KeepOwn(in)
	c.CheckLink(&in, func(LinkCheck) {})
	if _, _, journal := custom.take(); journal != "" {
		t.Fatalf("without a model: %s", journal)
	}

	// The list: on the path of the API when the entered one has none.
	custom.list = func(w http.ResponseWriter, path string) {
		if path != "/v1/models" {
			http.NotFound(w, nil)
			return
		}
		listed(w, path)
	}
	in.Address, in.Key = address+"/models/", " "+testCustomKey+"\n"
	got := c.ListModels(context.Background(), in)
	if got.State != ListReceived || got.Address != address+"/v1" || len(got.Models) != 3 || got.Models[0].Name != "a" ||
		!*got.Models[0].Tools || *got.Models[1].Tools || got.Models[2].Tools != nil ||
		got.Models[0].SmallContext() || !got.Models[1].SmallContext() || got.Models[2].SmallContext() {
		t.Fatalf("the list: %+v", got)
	}
	// An address without a path: the refusal of a guessed path is not the end, that
	// of the entered one is.
	bare := in
	bare.Address = address
	for _, x := range []struct {
		name                string
		entered, v1, v1beta int
		state               ListState
		answered            string
		asked               int
	}{
		{"as Google answers", 404, 401, 200, ListReceived, address + "/v1beta/openai", 3},
		{"the entered address refused", 401, 200, 200, ListKeyRefused, address, 1},
		{"nothing but a refusal", 404, 401, 404, ListKeyRefused, address, 3},
		{"no list anywhere", 404, 404, 404, ListNone, address, 3},
	} {
		_, _, _ = custom.take()
		custom.list = func(w http.ResponseWriter, path string) {
			status := map[string]int{"/models": x.entered, "/v1/models": x.v1, "/v1beta/openai/models": x.v1beta}[path]
			if status == http.StatusOK {
				listed(w, path)
				return
			}
			w.WriteHeader(status)
		}
		got = c.ListModels(context.Background(), bare)
		_, _, journal := custom.take()
		if got.State != x.state || got.Address != x.answered || strings.Count(journal, "GET ") != x.asked {
			t.Errorf("%s: %+v, asked:\n%s", x.name, got, journal)
		}
	}
	custom.list = func(w http.ResponseWriter, _ string) { w.WriteHeader(http.StatusForbidden) }
	if got = c.ListModels(context.Background(), in); got.State != ListKeyRefused {
		t.Errorf("a refused key: %+v", got)
	}
	custom.list = func(w http.ResponseWriter, _ string) {
		w.Header().Set("Location", far.URL+"/v1/models")
		w.WriteHeader(http.StatusFound)
	}
	if got = c.ListModels(context.Background(), in); got.State != ListNone {
		t.Errorf("a redirect: %+v", got)
	}

	// Every model has its outcome; 403 does not stop the others.
	in.Address = address + "/v1"
	in.Models = map[Level][]string{LevelLow: {"gemini-x", "b"}, LevelHigh: {"c"}}
	custom.status = map[string]int{"gemini-x": 403}
	ask := strings.Replace(modelAsk("m"), `"model":"x"`, `"model":"x","reasoning_effort":"low"`, 1)
	fits := `{"v":1,"items":[],"done":true,"check":{"ok":true,"tools":true}}`
	refused := func(status int) string {
		return fmt.Sprintf(`{"v":1,"error":{"code":"own_model_key","message":"Refused.","model_status":%d}}`, status)
	}
	server.script(ask, refused(403), ask, fits, ask, strings.Replace(fits, `"tools":true`, `"tools":false`, 1))
	check := c.CheckLink(&in, func(LinkCheck) {})
	if len(check.Models) != 3 || check.Models[0].State != ModelRefused || check.Models[0].Stops || !strings.Contains(check.Models[0].Detail, "gemini-x is not for ***") ||
		!check.Models[1].Tools || check.Models[2].State != ModelAnswers || check.Models[2].Tools || check.Model.Model != "b" {
		t.Fatalf("the check: %+v", check.Models)
	}
	if asked, _, _ := custom.take(); !reflect.DeepEqual(asked, []string{"gemini-x", "b", "c"}) {
		t.Errorf("the check asked %q", asked)
	}

	// Connected: Google steps aside with its key.
	if r := c.ConnectOwn(in); !r.OK {
		t.Fatalf("connection: %+v", r)
	}
	now, draft, all := oldBuild()
	if now != nil || draft == nil || draft.Key != testOwnKey || draft.On || strings.Count(all, testCustomKey) != 1 {
		t.Fatalf("the old build would see %+v %+v", now, draft)
	}
	say := func(text string, script ...string) View {
		t.Helper()
		n := len(server.all())
		server.script(script...)
		c.Send(text)
		return waitFor(t, c, text, func(v View) bool { return idle(v) && len(server.all()) >= n+len(script) })
	}
	c.SetOwnLevel(LevelLow)
	say("hi "+testOwnKey+" "+testCustomKey, ask, answerOf(true, map[string]any{"type": "text", "text": "Hello."}))
	asked, efforts, journal := custom.take()
	if !reflect.DeepEqual(asked, []string{"gemini-x", "b"}) || !reflect.DeepEqual(efforts, []bool{true, false}) {
		t.Errorf("the queue after 403: %q %v", asked, efforts)
	}
	custom.status["b"] = 402
	v := say("again", ask, refused(402))
	if last := v.Entries[len(v.Entries)-1]; last.Provider != stand.Listener.Addr().String() || last.Detail != "b is not for ***" {
		t.Errorf("the refusal: %+v", last)
	}

	// A key that is not accepted stops the queue and the check.
	custom.status = map[string]int{"gemini-x": 401}
	_, _, _ = custom.take()
	server.script(ask, refused(401))
	if check = c.CheckLink(&in, func(LinkCheck) {}); len(check.Models) != 1 || !check.Model.Stops ||
		check.Model.Detail != "gemini-x is not for ***" {
		t.Errorf("the check after a bad key: %+v", check.Models)
	}
	say("third", ask, refused(401))
	if asked, _, _ = custom.take(); !reflect.DeepEqual(asked, []string{"gemini-x", "gemini-x"}) {
		t.Errorf("a bad key does not stop the queue: %q", asked)
	}

	custom.status = nil
	server.script(ask, fits, `{"v":1,"error":{"code":"budget_exhausted","message":"No more today."}}`)
	if check = c.CheckLink(&in, func(LinkCheck) {}); len(check.Models) != 2 || check.Models[0].Stops || !check.Model.Stops || check.Model.State != ModelFailed {
		t.Errorf("the check after a refusal of the chat server: %+v", check.Models)
	}
	_, _, _ = custom.take()

	// A redirect of a step is not followed either.
	custom.status = map[string]int{"gemini-x": 302}
	custom.to = far.URL
	say("fourth", ask, refused(302))
	if _, _, went := foreign.take(); went != "" {
		t.Errorf("a foreign host was asked: %s", went)
	}
	if len(g.take()) != 0 || strings.Contains(journal, testOwnKey) {
		t.Error("the key of Google went to another service or Google was asked")
	}

	// The keys come back with their services, after a restart too; the scheme, the
	// host and the port make another place.
	c.KeepOwn(OwnInput{Service: ServiceCustom, Address: far.URL, Key: "sk-another-key-000"})
	c.Close()
	c = start()
	for _, x := range []struct{ service, address, key string }{
		{ServiceGoogle, "", testOwnKey}, {ServiceCustom, address + "/other", testCustomKey}, {ServiceCustom, "", testCustomKey},
		{ServiceCustom, far.URL + "/v1", "sk-another-key-000"}, {ServiceCustom, strings.Replace(address, "http:", "https:", 1), ""},
		{ServiceCustom, "http://localhost:1", ""},
	} {
		if in, _ := c.OwnFormOf(x.service, x.address); in.Key != x.key {
			t.Errorf("the key of %s %s: %q", x.service, x.address, in.Key)
		}
	}
	if in, connected = c.OwnForm(); !connected || in.Service != ServiceCustom || in.Address != address+"/v1" || !reflect.DeepEqual(in.Queue(LevelHigh), []string{"c"}) {
		t.Errorf("after a restart: %+v %v", in, connected)
	}
	for _, key := range []string{testOwnKey, testCustomKey, "sk-another-key-000"} {
		if strings.Contains(server.everything(), key) || strings.Contains(c.WithoutOwnKey("x "+key), key) {
			t.Errorf("the key leaves: %s", key)
		}
	}
	if strings.Contains(server.everything(), stand.Listener.Addr().String()) {
		t.Error("the chat server was told the address")
	}

	// A key that is not connected is deleted alone, with all that is of it on the
	// disk; the connected one and the chat stay.
	far1 := OwnInput{Service: ServiceCustom, Address: far.URL + "/v1"}
	c.mu.Lock()
	c.now.keep() // its place is in the table of labels
	c.mu.Unlock()
	if !c.DeleteOwn(far1) || c.DeleteOwn(far1) {
		t.Error("a key that is not connected was not deleted once")
	}
	if in, _ = c.OwnFormOf(ServiceCustom, far.URL); in.Key != "" {
		t.Errorf("the deleted key: %q", in.Key)
	}
	_, draft, _ = oldBuild()
	if v = c.View(); !v.Active || v.Own == nil || v.Own.Address != address+"/v1" || draft == nil || draft.Key != testOwnKey {
		t.Errorf("deleting another key touched the others: %+v %+v", v.Own, draft)
	}
	for _, name := range []string{deviceFileName, chatFile(c.now.key)} {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(file), name))
		if err != nil || strings.Contains(string(data), "sk-another-key-000") || strings.Contains(string(data), far.Listener.Addr().String()) {
			t.Errorf("the deleted key or its address is in %s: %v", name, err)
		}
	}

	// Google again, its own queue and key; the custom one is kept.
	in, _ = c.OwnFormOf(ServiceGoogle, "")
	if r := c.ConnectOwn(in); !r.OK {
		t.Fatalf("connection: %+v", r)
	}
	if now, draft, _ = oldBuild(); now == nil || now.Key != testOwnKey || !now.On || draft != nil {
		t.Errorf("the old build would see %+v %+v", now, draft)
	}
	if !c.RemoveOwn() {
		t.Error("the key of Google was not deleted")
	}
	if in, _ = c.OwnFormOf(ServiceGoogle, ""); in.Key != "" {
		t.Error("the deleted key is there")
	}
	if in, _ = c.OwnFormOf(ServiceCustom, address); in.Key != testCustomKey {
		t.Error("the key of another service was deleted too")
	}
	if !c.TurnOff() {
		t.Fatal("the chat is on")
	}
	if _, _, all = oldBuild(); strings.Contains(all, "sk-") {
		t.Errorf("keys are left after the chat is off: %s", all)
	}
}

// TestAddressIsNotWords — only what may be an address gets the key.
func TestAddressIsNotWords(t *testing.T) {
	for raw, want := range map[string]string{
		" https://A.dev:443/v1/chat/completions/\n": "https://a.dev/v1", "a.dev/v1/models": "https://a.dev/v1",
		"abc def": "", "https://a.dev/v 1": "", "a.dev\n/v1": "", "abc": "", "abc/v1": "", "ftp://a.dev": "", "https://u:p@a.dev": "",
		"http://abc/v1": "http://abc/v1", "abc:8080": "http://abc:8080", "localhost": "http://localhost",
		"localhost:11434/v1": "http://localhost:11434/v1", "192.168.1.5:1234/v1": "http://192.168.1.5:1234/v1", "nas.local": "http://nas.local",
	} {
		if got := CleanAddress(raw); got != want {
			t.Errorf("%q: %q, want %q", raw, got, want)
		}
	}
}

// TestFieldsOfGeminiStayWithGemini — reasoning_effort and extra_content of the
// calls go to Gemini as they came and to no other model, whatever the order of
// the queue; nothing else in the request is touched.
func TestFieldsOfGeminiStayWithGemini(t *testing.T) {
	const whole = `{"model":"x","reasoning_effort":"low","extra_content":"top","messages":[{"role":"user","content":"hi"},` +
		`{"role":"assistant","extra_content":"kept","tool_calls":[{"id":"1","extra_content":{"google":{"thought_signature":"s1"}},"function":{"name":"f","arguments":"{}"}},` +
		`{"id":"2","extra_content":{"google":{"thought_signature":"s2"}}}]},{"role":"tool","tool_call_id":"1","content":"12345678901234567890"}],"tools":[{"type":"function"}]}`
	bare := strings.NewReplacer(`"reasoning_effort":"low",`, "", `,"extra_content":{"google":{"thought_signature":"s1"}}`, "",
		`,"extra_content":{"google":{"thought_signature":"s2"}}`, "").Replace(whole)
	parse := func(s string) map[string]any {
		v, err := decodeJSON([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return v.(map[string]any)
	}
	var got []map[string]any
	stand := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got = append(got, parse(string(raw)))
		if len(got) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer stand.Close()
	caller := newModelCaller(&http.Transport{DisableKeepAlives: true}, "test", func(string, int, string) {})
	for _, queue := range [][]string{{"gemini-a", "other"}, {"other", "gemini-a"}, {"other"}, {"other", "google/gemini-a"}} {
		got = nil
		request := map[string]any{"id": "m", "path": "chat/completions", "body": parse(whole)}
		own := ownModel{Service: ServiceCustom, Address: stand.URL, Key: testCustomKey, Level: LevelLow, Models: map[Level][]string{LevelLow: queue}}
		caller.ask(own, request, &modelQueue{}, false, "")
		if len(got) != len(queue) {
			t.Fatalf("%q: asked %d times", queue, len(got))
		}
		for i, model := range queue {
			want := parse(bare)
			if strings.HasPrefix(model, "gemini-") {
				want = parse(whole)
			}
			want["model"] = model
			if !reflect.DeepEqual(got[i], want) {
				t.Errorf("%q, %s got %s", queue, model, marshalText(got[i]))
			}
		}
		if !reflect.DeepEqual(request["body"], parse(whole)) {
			t.Errorf("%q: the request of the server was changed", queue)
		}
	}
}

// TestCustomAddressWithoutKey — a custom address works without a key: the list, the
// check and a step go to it with no Authorization at all; it is kept over a
// restart and beside another service and is deleted as a key is. Google and an
// address asked through the L×Box server still need a key.
func TestCustomAddressWithoutKey(t *testing.T) {
	custom := &customService{list: func(w http.ResponseWriter, _ string) { _, _ = w.Write([]byte(`{"data":[{"id":"local"}]}`)) }}
	stand := httptest.NewServer(custom)
	defer stand.Close()
	server, dir := &ownServers{real: &http.Transport{DisableKeepAlives: true}, direct: "http://127.0.0.1"}, t.TempDir()
	start := func() *Controller {
		c := New(Options{API: &fakeAPI{state: []byte(`{}`)}, Layout: paths.Layout{Data: paths.DataDir(dir)}, Transport: server,
			Host: Host{Version: "test", Locale: func() string { return "en" }}})
		t.Cleanup(c.Close)
		c.Load()
		return c
	}
	models := map[Level][]string{LevelLow: {"local"}}
	in := OwnInput{Service: ServiceCustom, Address: stand.URL + "/v1", Models: models}
	for _, x := range []struct {
		in    OwnInput
		ready bool
	}{
		{in, true}, {OwnInput{Service: ServiceGoogle}, false}, {OwnInput{Service: ServiceCustom, Address: in.Address}, false},
		{OwnInput{Service: ServiceCustom, Address: "https://api.openai.com/v1", Models: models, ViaServer: true}, false},
	} {
		if x.in.Ready() != x.ready {
			t.Errorf("ready %+v: %v", x.in, x.in.Ready())
		}
	}
	noKey := func(what string, wantAsked int) {
		t.Helper()
		asked, _, journal := custom.take()
		if len(asked) != wantAsked || journal == "" || strings.Contains(journal, "Bearer") {
			t.Errorf("%s: asked %q, journal:\n%s", what, asked, journal)
		}
	}
	c := start()
	if list := c.ListModels(context.Background(), in); list.State != ListReceived || len(list.Models) != 1 {
		t.Errorf("the list: %+v", list)
	}
	noKey("the list", 0)
	server.script(modelAsk("m1"), `{"v":1,"check":{"model":"local","tools":true}}`)
	if check := c.CheckLink(&in, func(LinkCheck) {}); check.Model == nil || check.Model.State != ModelAnswers {
		t.Errorf("the check: %+v", check.Model)
	}
	noKey("the check", 1)
	if r := c.ConnectOwn(in); !r.OK {
		t.Fatalf("connection: %+v", r)
	}
	c.KeepOwn(OwnInput{Service: ServiceGoogle, Key: testOwnKey})
	c.Close()
	c = start()
	if got, connected := c.OwnForm(); !connected || got.Address != in.Address || got.Key != "" || !got.Ready() {
		t.Fatalf("after a restart: %+v %v", got, connected)
	}
	google, _ := c.OwnFormOf(ServiceGoogle, "")
	if r := c.ConnectOwn(google); !r.OK {
		t.Fatalf("Google: %+v", r)
	}
	c.KeepOwn(OwnInput{Service: ServiceCustom, Address: "http://localhost:1"})
	if got, _ := c.OwnFormOf(ServiceCustom, stand.URL); !got.Ready() {
		t.Errorf("the address without a key is forgotten beside others: %+v", got)
	}
	if !c.DeleteOwn(in) || c.DeleteOwn(in) {
		t.Error("the address without a key was not deleted once")
	}
}

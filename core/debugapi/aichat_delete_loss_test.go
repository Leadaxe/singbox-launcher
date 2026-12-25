package debugapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/paths"
)

// chatAPI — обработчики Debug API, какими их зовёт чат.
type chatAPI struct{ srv *Server }

func (a chatAPI) Help() (out []aichat.Route) {
	for _, r := range a.srv.HelpRoutes() {
		out = append(out, aichat.Route{Method: r.Method, Path: r.Path, Class: r.Class})
	}
	return out
}

func (a chatAPI) Call(_ context.Context, method, path string, body []byte) (int, string, []byte) {
	rec := httptest.NewRecorder()
	a.srv.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(body)))
	return rec.Code, "application/json", rec.Body.Bytes()
}

// oneAnswer — сервер чата: на следующий шаг отвечает answer, на остальные пусто.
type oneAnswer struct {
	mu     sync.Mutex
	answer string
}

func (s *oneAnswer) set(answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer = answer
}

func (s *oneAnswer) RoundTrip(r *http.Request) (*http.Response, error) {
	answer := `{"v":1,"items":[],"done":true}`
	if strings.HasSuffix(r.URL.Path, "/chat") {
		s.mu.Lock()
		if s.answer != "" {
			answer, s.answer = s.answer, ""
		}
		s.mu.Unlock()
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

// TestChatDeletionLoss — карточка удаления называет ровно те серверы, которые
// уйдут с папкой или подпиской; об удалении, которому откажут, и о машине не
// сказано ничего (SPEC 223).
func TestChatDeletionLoss(t *testing.T) {
	ff := &fileFacade{path: filepath.Join(t.TempDir(), "state.json")}
	srv, err := NewServer(ff)
	if err != nil {
		t.Fatal(err)
	}
	node := func(kind state.SourceKind, tag string) state.Node {
		n := state.Node{Kind: kind, Tag: tag, Enabled: true}
		switch kind {
		case state.SourceKindServer:
			n.Body = json.RawMessage(`{"type":"socks","server":"5.6.7.8","server_port":1080}`)
		case state.SourceKindAuto:
			n.Group = &state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{{Tag: "w1"}}}
		}
		return n
	}
	folder := func(name string, nodes ...state.Node) state.Source {
		f := state.NewFolderSource(name)
		f.Nodes = nodes
		return f
	}
	server := state.SourceKindServer
	work, off := folder("Work", node(server, "w1"), node(server, "w2"), node(state.SourceKindAuto, "pick")), folder("Off", node(server, "o1"))
	off.Enabled = false
	sub, unnamed := state.NewSubscriptionSource("Provider", "https://sub.example/abc"), state.NewSubscriptionSource("", "https://noname.example/secret")
	sub.Nodes = []state.Node{node(server, "s1"), node(server, "s2"), node(server, "s3")}
	unnamed.Nodes = []state.Node{node(server, "u1")}
	reset := func() {
		t.Helper()
		if err := state.UpdateOrCreate(ff.path, func(st *state.State) error {
			st.Sources = []state.Source{work, off, folder("Empty"), folder("Groups", node(state.SourceKindAuto, "only")), sub, unnamed}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	reset()

	chat := &oneAnswer{}
	c := aichat.New(aichat.Options{
		API: chatAPI{srv}, Transport: chat, Layout: paths.Layout{Data: paths.DataDir(t.TempDir())},
		Host: aichat.Host{Version: "test", Locale: func() string { return "en" }},
	})
	t.Cleanup(c.Close)
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	wait := func(ok func(aichat.View) bool) aichat.View {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if v := c.View(); ok(v) {
				return v
			}
		}
		t.Fatal("timeout")
		return aichat.View{}
	}
	asks := func(v aichat.View) bool {
		n := len(v.Entries)
		return !v.Busy && n > 0 && v.Entries[n-1].State == aichat.CardWaiting
	}
	loss := func(sub bool, name string, n int) []aichat.DeleteLoss {
		return []aichat.DeleteLoss{{Subscription: sub, Name: name, Servers: n}}
	}

	for _, x := range []struct {
		api  string
		body any
		want []aichat.DeleteLoss
	}{
		{"/state/folders?folder=Work&with_nodes=1", nil, loss(false, "Work", 2)},
		{"/state/folders?with_nodes=true&folder=" + work.ID, nil, loss(false, "Work", 2)},
		{"/state/folders", map[string]any{"folder": "Work", "with_nodes": 1}, loss(false, "Work", 2)},
		{"/state/folders?folder=Off&with_nodes=1", nil, loss(false, "Off", 1)},
		{"/state/subscriptions?subscription=Provider", nil, loss(true, "Provider", 3)},
		{"/state/subscriptions", `{"subscription":"` + sub.ID + `"}`, loss(true, "Provider", 3)},
		{"/state/subscriptions?subscription=" + unnamed.ID, nil, loss(true, "noname.example", 1)},

		{"/state/folders?folder=Work", nil, nil}, // откажут: в папке есть серверы
		{"/state/folders?folder=Work&with_nodes=0", map[string]any{"with_nodes": true}, nil},
		{"/state/folders", map[string]any{"folder": "Work", "with_nodes": 1, "extra": 1}, nil},
		{"/state/folders?folder=Provider&with_nodes=1", nil, nil},
		{"/state/folders?folder=No&with_nodes=1", nil, nil},
		{"/state/folders?folder=Empty&with_nodes=1", nil, nil},
		{"/state/folders?folder=Groups&with_nodes=1", nil, nil},
		{"/state/subscriptions", nil, nil},
		{"/state/rules?name=Work", nil, nil},
		{"/remote/machines/m1/state/folders?folder=Work&with_nodes=1", nil, nil},
	} {
		reset()
		answer, err := json.Marshal(map[string]any{"v": 1, "done": false, "items": []any{map[string]any{
			"type": "run", "id": "b", "calls": []any{map[string]any{"method": "DELETE", "api": x.api, "body": x.body}}}}})
		if err != nil {
			t.Fatal(err)
		}
		wait(func(v aichat.View) bool { return !v.Busy })
		chat.set(string(answer))
		if !c.Send("delete") {
			t.Fatal("the message was not taken")
		}
		v := wait(asks)
		card := v.Entries[len(v.Entries)-1]
		if !reflect.DeepEqual(card.Loss, x.want) {
			t.Errorf("%s %v: %+v, want %+v", x.api, x.body, card.Loss, x.want)
		}
		// Настоящее удаление уносит столько же.
		if len(x.want) > 0 {
			count := func() (n int) {
				st, err := state.Load(ff.path)
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range st.Sources {
					for _, m := range s.Nodes {
						if m.Kind == server {
							n++
						}
					}
				}
				return n
			}
			before := count()
			if !c.Approve(card.ID) {
				t.Fatalf("%s: not approved", x.api)
			}
			wait(func(v aichat.View) bool { return !v.Busy })
			if gone := before - count(); gone != x.want[0].Servers {
				t.Errorf("%s: %d servers are gone, the card said %d", x.api, gone, x.want[0].Servers)
			}
			for _, e := range c.View().Entries {
				if len(e.Loss) > 0 {
					t.Errorf("%s: said about what is done", x.api)
				}
			}
		} else {
			c.Decline(card.ID)
		}
	}
}

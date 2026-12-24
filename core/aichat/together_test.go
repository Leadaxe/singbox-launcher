package aichat

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// pacedAPI — answers with the path it was asked for; hook runs inside a call.
type pacedAPI struct {
	hook func(path string) int // the status

	mu     sync.Mutex
	events []string // "+path" and "-path"
}

func (a *pacedAPI) Help() []Route {
	return []Route{
		{Method: "GET", Path: "/state/{name}", Class: "read"}, {Method: "GET", Path: "/logs", Class: "read"},
		{Method: "GET", Path: "/remote/machines/{id}/health", Class: "read"},
		{Method: "POST", Path: "/remote/machines/{id}/assistant/check-exit", Class: "read"},
		{Method: "POST", Path: "/proxies/switch", Class: "change"},
	}
}

func (a *pacedAPI) note(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, s)
}

func (a *pacedAPI) Call(_ context.Context, _, path string, _ []byte) (int, string, []byte) {
	a.note("+" + path)
	status := a.hook(path)
	a.note("-" + path)
	return status, "application/json", marshalText(path)
}

// before — nothing of `later` begins until `earlier` is over.
func (a *pacedAPI) before(t *testing.T, earlier, later string) {
	t.Helper()
	all := strings.Join(a.events, " ") + " "
	end, start := strings.LastIndex(all, "-"+earlier+" "), strings.Index(all, "+"+later+" ")
	if end < 0 || start < 0 || start < end {
		t.Errorf("%s must wait for %s: %v", later, earlier, a.events)
	}
}

// TestReadsTogether — reads of a batch run at the same time and their results
// keep the order of the calls; a change waits for the reads before it, what
// follows a change waits for it, a look waits for the checks before it; after
// a failed read of an approved batch and after Stop nothing more is done.
func TestReadsTogether(t *testing.T) {
	const change = "/proxies/switch"
	exit := func(id string) string { return "/remote/machines/" + id + "/assistant/check-exit" }
	run := func(hook func(string) int, stop func() bool, approved bool, paths ...string) (*pacedAPI, []any) {
		t.Helper()
		api := &pacedAPI{hook: hook}
		r := &batchRunner{api: api, labels: newSecretLabels(), collect: func() {}, classifier: newClassifier(api)}
		calls := make([]Call, len(paths))
		for i, p := range paths {
			method := http.MethodPost
			if p != change && !strings.HasSuffix(p, "check-exit") {
				method = http.MethodGet
			}
			calls[i] = r.newCall(map[string]any{"method": method, "api": p})
		}
		consent := kindSet{KindLogs: true, KindConfig: true, KindDevice: true, KindNetwork: true}
		var shown []int
		results := r.run(calls, consent, approved, false, stop, func(i int, _ CallResult) { shown = append(shown, i) })
		got := make([]any, len(results))
		for i, res := range results {
			got[i] = res.Body
			if i < len(shown) && shown[i] != i {
				t.Errorf("shown in the order %v", shown)
			}
		}
		return api, got
	}
	expect := func(got []any, want ...any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("results %v, want %v", got, want)
		}
	}
	never := func() bool { return false }

	// All three are inside at once, or this waits for ever; the first is the last
	// to end.
	var inside sync.WaitGroup
	inside.Add(3)
	api, got := run(func(path string) int {
		if path != "/logs" {
			inside.Done()
			inside.Wait()
		}
		if path == exit("a") {
			time.Sleep(20 * time.Millisecond)
		}
		return 200
	}, never, false, exit("a"), exit("b"), exit("c"), "/logs")
	expect(got, exit("a"), exit("b"), exit("c"), "/logs")
	api.before(t, exit("a"), "/logs")

	slow := func(path string) int {
		if path == "/state/a" || path == change {
			time.Sleep(20 * time.Millisecond)
		}
		if path == "/state/bad" {
			return 500
		}
		return 200
	}
	api, got = run(slow, never, true, "/state/a", "/state/b", change, "/state/c", "/state/d")
	expect(got, "/state/a", "/state/b", change, "/state/c", "/state/d")
	api.before(t, "/state/a", change)
	api.before(t, change, "/state/c")
	api.before(t, "/state/c", "/state/d")

	api, got = run(slow, never, true, "/state/a", "/state/bad", "/state/c", change)
	expect(got, "/state/a", "/state/bad", nil, nil)
	if strings.Contains(strings.Join(api.events, " "), change) {
		t.Error("a change after a failed read")
	}

	// Stop in the first call: what has begun is finished, the rest is not done.
	var mu sync.Mutex
	stopped := false
	isStopped := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return stopped
	}
	api, got = run(func(path string) int {
		mu.Lock()
		stopped = true
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		return 200
	}, isStopped, true, "/state/1", "/state/2", "/state/3", "/state/4", "/state/5", change)
	begun := 0
	for _, body := range got {
		if body != nil {
			begun++
		}
	}
	if begun < 1 || begun > readsPerCore || len(api.events) != 2*begun || got[4] != nil || got[5] != nil {
		t.Errorf("after Stop: results %v, calls %v", got, api.events)
	}
}

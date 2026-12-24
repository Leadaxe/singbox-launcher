package aichat

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// ruleAPI — a rule that is on: switched off or deleted by the commands.
type ruleAPI struct {
	fakeAPI
	off, deleted bool
}

func (a *ruleAPI) Help() []Route {
	r := func(method, path string, class CallClass) Route {
		return Route{Method: method, Path: path, Class: string(class)}
	}
	return []Route{
		r("POST", "/state/rules", ClassChange), r("DELETE", "/state/rules", ClassDangerous),
		r("PATCH", "/state/rules/enabled", ClassChange), r("POST", "/action/rebuild-config", ClassChange),
	}
}

func (a *ruleAPI) Call(ctx context.Context, method, path string, body []byte) (int, string, []byte) {
	a.mu.Lock()
	switch {
	case strings.Contains(path, "dry_run"):
		defer a.mu.Unlock()
		return 200, "application/json", marshalText(map[string]any{"dry_run": true, "changed": !a.off && !a.deleted})
	case method == http.MethodPatch:
		a.off = true
	case method == http.MethodDelete:
		a.deleted = true
	}
	a.mu.Unlock()
	return a.fakeAPI.Call(ctx, method, path, body)
}

// TestBatchPartsAndChoice — a change, a deletion and a change are three parts
// with one `results`; "switch off" does not delete; a refusal of a later part
// is told as `declined`.
func TestBatchPartsAndChoice(t *testing.T) {
	batch := runItem("b1",
		callItem("POST", "/state/rules", map[string]any{"name": "first"}),
		callItem("DELETE", "/state/rules?name=old", nil),
		callItem("POST", "/state/rules", map[string]any{"name": "last"}))
	run := func(t *testing.T, decide func(c *Controller, id int64) bool) (api *ruleAPI, v View, results map[string]any) {
		layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
		api = &ruleAPI{}
		server := &fakeServer{}
		opts := Options{API: api, Layout: layout, Transport: server,
			Host: Host{Version: "v2.4.12", Locale: func() string { return "en" }}}
		c := New(opts)
		if r := c.Activate("abcd efgh jkmn"); !r.OK {
			t.Fatalf("activation: %+v", r)
		}
		waitFor(t, c, "the start", func(v View) bool { return idle(v) && len(server.all()) == 1 })
		server.script(answerOf(false, batch))
		c.Send("clean up")
		v = waitFor(t, c, "the card of the deletion", func(v View) bool { return idle(v) && waitingCard(v) != nil })
		if card := waitingCard(v); len(card.Calls) != 1 || !card.DeletesOnly || card.Offset != 1 || !card.CanDisable ||
			card.Next == nil || card.Next.Calls != 1 || card.Next.Deletes {
			t.Fatalf("the card of the deletion: %+v", card)
		}
		if got := api.made("POST /state/rules "); len(got) != 1 || !strings.Contains(got[0], "first") || len(server.all()) != 2 {
			t.Fatalf("before the decision only the first part runs and nothing is sent: %q", got)
		}
		// The launcher is started again while the card waits.
		c.Close()
		c = New(opts)
		t.Cleanup(c.Close)
		c.Load()
		v = waitFor(t, c, "the card after a restart", func(v View) bool { card := waitingCard(v); return card != nil && card.CanDisable })
		time.Sleep(50 * time.Millisecond) // the person thinks
		if !decide(c, waitingCard(v).ID) {
			t.Fatal("the decision was not taken")
		}
		v = waitFor(t, c, "the results", func(v View) bool { return idle(v) && len(server.all()) == 3 })
		var req struct {
			DeleteChoice string           `json:"delete_choice"`
			Events       []map[string]any `json:"events"`
		}
		if err := json.Unmarshal([]byte(server.all()[2]), &req); err != nil {
			t.Fatal(err)
		}
		if req.DeleteChoice != "all" || len(req.Events) != 1 || req.Events[0]["type"] != "results" || req.Events[0]["run"] != "b1" {
			t.Fatalf("one results for the whole batch expected: %+v", req)
		}
		ms, timed := req.Events[0]["ms"].(float64)
		if card, _ := req.Events[0]["card_ms"].(float64); !timed || card < 50 || ms < 0 || ms > 5000 {
			t.Errorf("the time of the batch %v and of the card %v", req.Events[0]["ms"], req.Events[0]["card_ms"])
		}
		for _, e := range v.Entries {
			if e.Kind != EntryRun {
				continue
			}
			for i, call := range e.Calls {
				if _, ok := c.StepAnswer(e.ID, i); ok != (call.Done && !call.Skipped) {
					t.Errorf("the answer of %s %s: %v", call.Method, call.API, ok)
				}
			}
		}
		return api, v, req.Events[0]
	}

	t.Run("disable", func(t *testing.T) {
		api, _, ev := run(t, (*Controller).Disable)
		list := ev["results"].([]any)
		if len(list) != 3 || ev["declined"] != nil {
			t.Fatalf("results: %+v", ev)
		}
		choice := list[1].(map[string]any)
		delete(choice, "rebuild")
		want := map[string]any{"status": 0.0, "skipped": true, "user_choice": "disable", "deleted": false,
			"disable": map[string]any{"status": 200.0, "body": map[string]any{"ok": true, "echo": map[string]any{"enabled": false}}}}
		if !reflect.DeepEqual(choice, want) {
			t.Errorf("the choice: %+v\nwant %+v", choice, want)
		}
		if api.deleted || !api.off {
			t.Errorf("the rule must be off and not deleted: %+v", api)
		}
		if got := api.made("POST /state/rules "); len(got) != 2 || !strings.Contains(got[1], "last") {
			t.Errorf("the changes must run in order: %q", got)
		}
	})
	t.Run("declined", func(t *testing.T) {
		api, v, ev := run(t, (*Controller).Decline)
		list := ev["results"].([]any)
		skipped := map[string]any{"status": 0.0, "skipped": true}
		if len(list) != 3 || ev["declined"] != true || list[0].(map[string]any)["status"] != 200.0 ||
			!reflect.DeepEqual(list[1], skipped) || !reflect.DeepEqual(list[2], skipped) {
			t.Errorf("results: %+v", ev)
		}
		// The window makes one card of the parts: the calls after the refused one
		// are on it too.
		var parts []Entry
		for _, e := range v.Entries {
			if e.Kind == EntryRun {
				parts = append(parts, e)
			}
		}
		if len(parts) != 2 || parts[0].Run != "b1" || parts[1].Run != "b1" || len(parts[0].Rest) != 0 ||
			parts[1].State != CardCancelled || len(parts[1].Rest) != 1 || parts[1].Rest[0].Done {
			t.Errorf("the parts of the batch: %+v", parts)
		}
		if api.deleted || api.off || len(api.made("POST /state/rules ")) != 1 {
			t.Error("the refused calls ran")
		}
	})
}

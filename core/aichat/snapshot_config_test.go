package aichat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

const snapshotLink = "https://%s/s/linkSecret0123456789"

// settingsAPI — the state, its servers with their places and the Directions.
type settingsAPI struct {
	sources []any
	states  []any
}

func (a *settingsAPI) Help() []Route { return nil }
func (a *settingsAPI) Call(_ context.Context, _, path string, _ []byte) (int, string, []byte) {
	doc := map[string]any{}
	switch path {
	case "/state/full":
		doc["sources"] = a.sources
	case "/backup/export":
		var list []any
		for _, v := range a.sources { // servers of subscriptions are not in the export
			s := withoutKeys(v.(map[string]any))
			if s["kind"] == kindSubscription {
				delete(s, "nodes")
			}
			list = append(list, s)
		}
		doc = map[string]any{"lx_backup": 4, "dns": map[string]any{}, "rules": []any{}, "sources": list,
			"directions": []any{map[string]any{"tag": "Ai", "filter": "x"}}}
	case "/state/servers?all=1":
		doc["servers"], doc["config_stale"] = a.states, false
	case "/state/directions":
		doc["directions"] = []any{map[string]any{"tag": "Off", "enabled": false}, map[string]any{"tag": "Ai", "enabled": true, "exit_count": 4, "exits": []string{"block-out", "Daniil"}}}
	}
	return http.StatusOK, "application/json", marshalText(doc)
}

func (a *settingsAPI) source(kind, name, host string, on bool, nodes ...any) {
	s := map[string]any{"kind": kind, "id": "id-" + name, "name": name, "enabled": on, "nodes": nodes}
	if nodes == nil {
		s["nodes"] = []any{}
	}
	if host != "" {
		s["update_status"] = map[string]any{"last_success_at": "2026-12-25T10:00:00Z"}
		s["url"] = fmt.Sprintf(snapshotLink, host)
	}
	a.sources = append(a.sources, s)
	for _, n := range nodes {
		node := n.(map[string]any)
		row := map[string]any{"tag": node["tag"], "kind": node["kind"], "folder_id": s["id"]}
		row["enabled"], row["in_config"] = on && node["enabled"] == true, on && node["enabled"] == true
		if !on {
			row["off_by"] = "source"
		} else if node["enabled"] == false {
			row["off_by"] = "server"
		}
		a.states = append(a.states, row)
	}
}

func testServer(tag string, on bool) map[string]any {
	return map[string]any{"kind": nodeServer, "tag": tag, "enabled": on, "origin": map[string]any{"kind": "uri", "raw": "vless://pw-" + tag + "@h"},
		"body": map[string]any{"type": "trojan", "server": tag + ".example.com", "server_port": 443, "password": "pw-secret-" + tag,
			"tls":       map[string]any{"enabled": true, "server_name": "www.example.com", "utls": map[string]any{"enabled": true, "fingerprint": "chrome"}},
			"transport": map[string]any{"type": "ws", "path": "/stream", "headers": map[string]any{"Host": "www.example.com"}}}}
}

func testServers(prefix string, n int, on func(i int) bool) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = testServer(fmt.Sprintf("%s-%04d", prefix, i), on(i))
	}
	return out
}

func all(on bool) func(int) bool { return func(int) bool { return on } }

type sentConfig struct {
	text    string
	Servers struct {
		Total, Listed int
		Full          bool
		Without       int `json:"without_body"`
		Note          string
		Stale         any              `json:"config_stale"`
		NotListed     []map[string]any `json:"not_listed"`
		Items         []map[string]any
	}
	Directions, Sources []map[string]any
}

func (a *settingsAPI) snapshot(t *testing.T, full bool, room int) sentConfig {
	t.Helper()
	labels := newSecretLabels()
	b := &snapshotBuilder{labels: labels, collect: func() {}, runner: &batchRunner{api: a, labels: labels, collect: func() {}, classifier: newClassifier(a)}}
	begun := time.Now()
	data := b.build([]DataKind{KindConfig}, full)
	fitData(data, room)
	text := string(marshalText(data["config"]))
	t.Logf("full asked %v: %d KB, %d labels, %v", full, len(text)>>10, len(labels.all), time.Since(begun).Round(time.Millisecond))
	if len(text) > room {
		t.Errorf("%d bytes, the room is %d", len(text), room)
	}
	if strings.Contains(text, "pw-") {
		t.Error("a password has left")
	}
	out := sentConfig{text: text}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestSettingsForTheChat — every server reaches the chat with its state, those in
// work first; what does not go is named (SPEC 223).
func TestSettingsForTheChat(t *testing.T) {
	// As at the owner's: 303 servers, 44 are on and stand last.
	a := &settingsAPI{}
	a.source(kindSubscription, "Public", "raw.githubusercontent.com", false, testServers("pub", 132, all(true))...)
	a.source(kindSubscription, "Paid", "sub.example.com", true, testServers("paid", 120, func(i int) bool { return i >= 100 })...)
	a.source(kindFolder, "Gist", "", false, testServers("gist", 7, all(true))...)
	a.sources = append(a.sources, map[string]any{"kind": "chain", "id": "c", "tag": "Two hops", "enabled": true})
	a.source(kindFolder, "Own", "", true, testServers("Daniil", 43, func(i int) bool { return i >= 20 })...)
	root := testServer("root", true)
	a.sources = append(a.sources, root)
	a.states = append(a.states, map[string]any{"tag": "root", "kind": nodeServer, "enabled": true, "in_config": false, "not_in_config_because": []string{"the core does not know it"}})

	for _, full := range []bool{true, false} {
		s := a.snapshot(t, full, maxStepBytes)
		if s.Servers.Total != 303 || s.Servers.Listed != 303 || len(s.Servers.Items) != 303 || s.Servers.Full != full || s.Servers.Stale != false || s.Servers.NotListed != nil {
			t.Errorf("full %v: total %d, listed %d, items %d, full %v", full, s.Servers.Total, s.Servers.Listed, len(s.Servers.Items), s.Servers.Full)
		}
		on, order := 0, []string{}
		for i, r := range s.Servers.Items {
			if r["enabled"] == true {
				on++
			}
			body, _ := r["body"].(map[string]any)
			if sent := body["password"] != nil; sent != (full && r["source"] != "Public") || r["type"] != "trojan" || r["in_config"] == nil {
				t.Fatalf("full %v, item %d: %v", full, i, r)
			}
			if part := fmt.Sprint(r["source"], " ", r["enabled"], " ", r["off_by"]); len(order) == 0 || order[len(order)-1] != part {
				order = append(order, part)
			}
		}
		want := []string{" true <nil>", "Own true <nil>", "Paid true <nil>", "Gist false source", "Own false server", "Public false source", "Paid false server"}
		if on != 44 || !reflect.DeepEqual(order, want) {
			t.Errorf("on %d, the order of the servers %q", on, order)
		}
		if first := s.Servers.Items[0]; first["tag"] != "root" || fmt.Sprint(first["not_in_config_because"]) != "[the core does not know it]" {
			t.Errorf("the first one: %v", first)
		}
		at := -1
		for _, k := range []string{`"servers":{"total":`, `"items":[`, `"directions":[{`, `"sources":[{`, `"dns":`} {
			next := strings.Index(s.text, k)
			if next <= at {
				t.Errorf("%s stands at %d, after %d", k, next, at)
			}
			at = next
		}
		kinds := []string{}
		for _, v := range s.Sources {
			kinds = append(kinds, fmt.Sprint(v["name"], v["tag"], " ", v["servers"], " ", v["bodies"]))
		}
		if want := []string{"Own<nil> 43 <nil>", "Gist<nil> 7 <nil>", "<nil>Two hops <nil> <nil>", "Paid<nil> 120 <nil>", "Public<nil> 132 false"}; !reflect.DeepEqual(kinds, want) {
			t.Errorf("the order of the sources: %q", kinds)
		}
		if d := s.Directions[0]; d["tag"] != "Ai" || d["exit_count"] != 4.0 || d["filter"] != "x" || len(d["exits"].([]any)) != 2 {
			t.Errorf("the Direction: %v", d)
		}
		if !strings.Contains(s.text, fmt.Sprintf(snapshotLink, "raw.githubusercontent.com")) || strings.Contains(s.text, fmt.Sprintf(snapshotLink, "sub.example.com")) {
			t.Error("the link of an open site is seen, of another one it is hidden")
		}
	}

	t.Run("big subscriptions", func(t *testing.T) {
		for _, x := range []struct {
			n    int
			on   bool
			host string
			open bool // the link
			rows int
			body bool
		}{
			{500, false, "gist.github.com", false, 500, true},
			{501, false, "gist.github.com", true, 0, false},
			{501, true, "paid.example.com", true, 501, true},
			{6000, false, "x.example.com", true, 0, false},
			{6000, true, "x.example.com", true, 6000, false}, // the bodies do not fit
			{3, true, "raw.githubusercontent.com", true, 3, false},
			{6000, false, "raw.githubusercontent.com", true, 6000, false},
		} {
			for _, full := range []bool{true, false} {
				a := &settingsAPI{}
				a.source(kindSubscription, "Big", x.host, x.on, testServers("big", x.n, all(true))...)
				s := a.snapshot(t, full, maxStepBytes)
				if s.Servers.Total != x.n || s.Servers.Listed != x.rows || len(s.Servers.Items) != x.rows {
					t.Errorf("%+v: total %d, listed %d", x, s.Servers.Total, s.Servers.Listed)
				}
				if x.rows > 0 && (s.Servers.Items[0]["body"] != nil) != (x.body && full) {
					t.Errorf("%+v, full %v: %v", x, full, s.Servers.Items[0])
				}
				if left := x.n - x.rows; (left > 0) != (len(s.Servers.NotListed) == 1) ||
					left > 0 && fmt.Sprint(s.Servers.NotListed[0]) != fmt.Sprintf("map[count:%d enabled:0 source:Big source_id:id-Big]", left) {
					t.Errorf("%+v: not listed %v", x, s.Servers.NotListed)
				}
				if s.Servers.Full != (full && (x.body || x.rows == 0 || strings.HasPrefix(x.host, "raw."))) {
					t.Errorf("%+v: full %v", x, s.Servers.Full)
				}
				sub := s.Sources[0]
				if (sub["url"] == fmt.Sprintf(snapshotLink, x.host)) != x.open || (sub["bodies"] == false) != strings.HasPrefix(x.host, "raw.") || sub["servers"] != float64(x.n) || sub["updated_at"] == nil {
					t.Errorf("%+v, full %v: %v", x, full, sub)
				}
			}
		}
		a := &settingsAPI{}
		a.source(kindSubscription, "Key", "raw.githubusercontent.com", true, testServers("key", 2, all(true))...)
		sub := a.sources[0].(map[string]any)
		sub["url"] = sub["url"].(string) + "?token=GHSAT0AAAA"
		if s := a.snapshot(t, true, maxStepBytes); strings.Contains(s.text, "GHSAT0") || s.Sources[0]["bodies"] != nil || s.Servers.Items[0]["body"] == nil {
			t.Errorf("a link with a key is not an open one: %v", s.Sources[0])
		}
	})

	// The step is too small: the bodies of what is off go first, then its rows.
	t.Run("no room", func(t *testing.T) {
		size := len(a.snapshot(t, true, maxStepBytes).text)
		s := a.snapshot(t, true, size-1)
		if s.Servers.Full || s.Servers.Listed != 303 || s.Servers.Without != 127 || s.Servers.Items[0]["body"] == nil || s.Servers.Note == "" {
			t.Errorf("without a body %d, listed %d, note %q", s.Servers.Without, s.Servers.Listed, s.Servers.Note)
		}
		s = a.snapshot(t, true, 30<<10)
		if s.Servers.Total != 303 || s.Servers.Listed != 44 || s.Servers.Items[43]["body"] == nil || len(s.Servers.NotListed) != 4 {
			t.Errorf("listed %d, the rest %v", s.Servers.Listed, s.Servers.NotListed)
		}
		if s = a.snapshot(t, false, 10<<10); s.Servers.Total != 303 || s.Servers.Listed != 44 || s.Servers.Items[43]["enabled"] != true {
			t.Errorf("listed %d", s.Servers.Listed)
		}
	})

	// One link looks the same everywhere, also when it was hidden before.
	t.Run("the link of a subscription that has grown", func(t *testing.T) {
		link := fmt.Sprintf(snapshotLink, "x.example.com")
		l := newSecretLabels()
		sub := func(n int) map[string]any {
			return map[string]any{"kind": kindSubscription, "name": "Big", "url": link + "#name", "nodes": testServers("s", n, all(true))}
		}
		seen := func(doc any) bool {
			text := string(marshalText(l.mask(map[string]any{"error": `Get "` + link + `": EOF`, "sources": []any{doc}}))) + l.maskWords("see "+link, false)
			if n := strings.Count(text, "linkSecret0123456789"); n != 0 && n != 3 {
				t.Errorf("the link is seen in %d places of 3", n)
			}
			return strings.Contains(text, "linkSecret0123456789")
		}
		if seen(sub(500)) || !seen(sub(501)) || !seen(sub(3)) {
			t.Error("the link opens with the 501st server and stays open")
		}
		if len(l.newLinks("see "+link)) != 0 {
			t.Error("the person is asked about an open link")
		}
	})
}

// TestFullIsAsked — `full` of a request reaches the settings; any other value is
// no field.
func TestFullIsAsked(t *testing.T) {
	a := &settingsAPI{}
	a.source(kindFolder, "Own", "", true, testServers("own", 2, all(true))...)
	for _, x := range []struct {
		value any
		full  bool
	}{{nil, false}, {true, true}, {"true", false}, {1, false}, {false, false}} {
		server := &fakeServer{}
		c := New(Options{API: a, Layout: paths.Layout{Data: paths.DataDir(t.TempDir())}, Transport: server, Host: Host{
			Version: "test", Locale: func() string { return "en" }, VPNOn: func() bool { return false }}})
		if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
			t.Fatalf("activation: %+v", r)
		}
		waitFor(t, c, "the greeting", func(v View) bool { return idle(v) && len(server.all()) == 1 })
		item := map[string]any{"type": "request", "what": []any{"config"}, "why": "to look"}
		if x.value != nil {
			item["full"] = x.value
		}
		server.script(answerOf(false, item))
		c.Send("look")
		waitFor(t, c, "the data", func(v View) bool { return idle(v) && len(server.all()) == 3 })
		if got := strings.Contains(server.all()[2], `"body":{`); got != x.full {
			t.Errorf("full %v: sent in full %v", x.value, got)
		}
		c.Close()
	}
}

package aichat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

const (
	testToken      = "debug-api-token-0123456789"
	testMachineKey = "machine-secret-0123456789"
	testSubURL     = "https://sub.example-9.com/s/abcdef0123456789?u=me&x=1#name"
	testPastedURL  = "https://pasted.example-8.com/s/fedcba9876543210?u=you&x=2"
	testVarSecret  = "proxy-password-012345"
	testWarpKey    = "WarpPrivateKeyWarpPrivateKeyWarpPrivateKey0="
	targetTag      = "target-node"
	targetHost     = "home.example-7.com"
	targetPassword = `p@ss/w"ord&<1>+тест`
)

// fakeAPI — the local API: GET answers are the files, a write is remembered.
type fakeAPI struct {
	mu    sync.Mutex
	state []byte
	calls []string // "METHOD path body"
}

func (a *fakeAPI) Help() []Route {
	r := func(method, path string, class CallClass) Route {
		return Route{Method: method, Path: path, Class: string(class)}
	}
	return []Route{
		r("GET", "/state/full", ClassRead), r("GET", "/backup/export", ClassRead), r("GET", "/logs", ClassRead),
		r("GET", "/config/text", ClassRead), r("GET", "/cache.db", ClassRead),
		r("POST", "/assistant/check-url", ClassRead), r("PATCH", "/state/servers", ClassChange), r("POST", "/state/servers", ClassChange),
		r("DELETE", "/state/servers", ClassDangerous), r("POST", "/action/rebuild-config", ClassChange),
		r("POST", "/state/unclassified", ""),
	}
}

func (a *fakeAPI) Call(_ context.Context, method, path string, body []byte) (int, string, []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if method != http.MethodGet {
		a.calls = append(a.calls, method+" "+path+" "+string(body))
	}
	switch strings.Split(path, "?")[0] {
	case "/state/full", "/backup/export":
		return 200, "application/json", a.state
	case "/config/text": // the same inside a text, escaped twice, with a link in an error
		text, _ := json.Marshal(string(a.state) + "\nGet \"" + strings.Split(testSubURL, "#")[0] + "\": timeout")
		return 200, "text/plain", []byte("config: " + string(text))
	case "/cache.db":
		return 200, "application/octet-stream", append([]byte{0, 1, 2}, targetPassword...)
	case "/logs":
		return 200, "application/json", []byte(`{"entries":["a line of the journal","GET https://x.example/?key=` + testOwnKey + `"]}`)
	}
	return 200, "application/json", append([]byte(`{"ok":true,"echo":`), append(body, '}')...)
}

func (a *fakeAPI) made(prefix string) (out []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range a.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, strings.TrimPrefix(c, prefix))
		}
	}
	return out
}

// fakeServer — the chat server: gives the scripted answers and keeps what came.
type fakeServer struct {
	mu      sync.Mutex
	answers []string
	sent    []string
}

func (s *fakeServer) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := `{"v":1,"items":[],"done":true}`
	if r.URL.Path == pathChat {
		s.sent = append(s.sent, string(body))
		if len(s.answers) > 0 {
			answer, s.answers = s.answers[0], s.answers[1:]
		}
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

func (s *fakeServer) script(items ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers = append(s.answers, items...)
}

func (s *fakeServer) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.sent...)
}

func answerOf(done bool, items ...any) string {
	return string(marshalText(map[string]any{"v": 1, "done": done, "items": items}))
}

func runItem(id string, calls ...any) map[string]any {
	return map[string]any{"type": "run", "id": id, "calls": calls}
}

func callItem(method, api string, body any) map[string]any {
	return map[string]any{"label": "step", "method": method, "api": api, "body": body}
}

// secretFields — written by hand on purpose: the list of the registry is what
// is being checked.
var secretFields = map[string]bool{
	"password": true, "uuid": true, "private_key": true, "pre_shared_key": true, "username": true,
	"auth_str": true, "auth_key": true, "static_key": true, "header_protection_key": true,
	"private_key_passphrase": true, "client_key": true, "client_key_password": true, "secret": true,
}

func collectSecretValues(v any, add func(field, value string)) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			list, isList := e.([]any)
			if !isList {
				list = []any{e}
			}
			for _, s := range list {
				if text, ok := s.(string); ok && text != "" && secretFields[k] {
					add(k, text)
				}
			}
			collectSecretValues(e, add)
		}
	case []any:
		for _, e := range x {
			collectSecretValues(e, add)
		}
	}
}

// corpusNodes — a node of the state for every accepted link and body of the
// contract corpus.
func corpusNodes(t *testing.T) []any {
	t.Helper()
	root := filepath.Join("..", "..", "contract", "corpus")
	var nodes []any
	for _, pattern := range []string{"uri/*/*.expected.json", "body/*/*.expected.json"} {
		files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil || len(files) == 0 {
			t.Fatalf("no corpus files for %s: %v", pattern, err)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := decodeJSON(data)
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			expected, _ := doc.(map[string]any)["nodes"].([]any)
			source := ""
			for _, ext := range []string{".uri", ".body"} {
				if raw, err := os.ReadFile(strings.TrimSuffix(f, ".expected.json") + ext); err == nil {
					source = lastLine(string(raw), ext == ".body")
				}
			}
			for i, n := range expected {
				entry, ok := n.(map[string]any)["entry"].(map[string]any)
				if !ok {
					continue
				}
				nodes = append(nodes, map[string]any{
					"kind": "server", "tag": fmt.Sprintf("%s-%d", filepath.Base(strings.TrimSuffix(f, ".expected.json")), i),
					"enabled": true, "body": entry,
					"origin": map[string]any{"kind": "uri", "raw": source},
				})
			}
		}
	}
	return nodes
}

// lastLine — the link of an .uri file goes after its comments; a body is whole.
func lastLine(s string, whole bool) string {
	s = strings.TrimSpace(s)
	if whole {
		return s
	}
	return s[strings.LastIndexByte(s, '\n')+1:]
}

func writeJSONFile(t *testing.T, path string, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

func waitFor(t *testing.T, c *Controller, what string, ok func(View) bool) View {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		// Twice: ok may look at the server after the view was taken, so a view from
		// before the request would pass; the second one is from after it.
		if ok(c.View()) {
			if v := c.View(); ok(v) {
				return v
			}
		}
	}
	t.Fatalf("timeout: %s: %s", what, marshalText(c.View()))
	return View{}
}

func idle(v View) bool { return !v.Busy }

// TestSecretsDoNotLeave — no key of the launcher is found in what the chat
// sends; a read with a label is refused; a change that was allowed gets the
// real value; a key to a new address, a deletion and a command without a class
// wait for the person whatever the permissions are (SPEC 223, «Секреты»).
func TestSecretsDoNotLeave(t *testing.T) {
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	nodes := corpusNodes(t)
	checkLinks(t, nodes)
	checkKeyNames(t)
	target := map[string]any{
		"kind": "server", "tag": targetTag, "enabled": true,
		"origin": map[string]any{"kind": "json", "raw": `{"type":"trojan","server":"` + targetHost + `","server_port":443,"password":` + string(marshalText(targetPassword)) + `}`},
		"body":   map[string]any{"type": "trojan", "server": targetHost, "server_port": 443, "password": targetPassword},
	}
	machineState := map[string]any{"sources": []any{map[string]any{
		"kind": "server", "tag": "machine-node", "body": map[string]any{"type": "vless", "server": "m.example-6.com", "uuid": "99999999-8888-4777-8666-555555555555"},
	}}}

	// Two sets: every type of server at once and a small one.
	for _, set := range []struct {
		name  string
		nodes []any
	}{{"list", nodes}, {"full", everyNth(nodes, len(nodes)/40+1)}} {
		t.Run(set.name, func(t *testing.T) {
			state := map[string]any{
				"sources": []any{
					target,
					map[string]any{"kind": "folder", "id": "F1", "name": "Own", "nodes": set.nodes},
					map[string]any{"kind": "subscription", "id": "S1", "url": testSubURL, "nodes": []any{},
						"update_status": map[string]any{"url_at_fetch": testSubURL}},
				},
				"vars": []any{map[string]any{"name": "proxy_in_password", "value": testVarSecret}, map[string]any{"name": "note", "value": "model " + testOwnKey}},
				"warp": map[string]any{"wg": map[string]any{"private_key": testWarpKey, "token": "warp-token-0123456789"}},
			}
			raw := writeJSONFile(t, platform.GetWizardStatePath(layout.Data), state)
			writeJSONFile(t, filepath.Join(layout.Data.Bin(), settingsFileName), map[string]any{"debug_api_token": testToken})
			writeJSONFile(t, filepath.Join(layout.Data.Bin(), remoteMachinesFileName),
				[]any{map[string]any{"id": "m1", "name": "Router", "addr": "10.0.0.1:9091", "secret": testMachineKey}})
			writeJSONFile(t, platform.GetWizardStatePathFor(layout.Data, "remote", "m1"), machineState)

			api := &fakeAPI{state: raw}
			server := &fakeServer{}
			if err := os.RemoveAll(filepath.Join(layout.Data.Bin(), dirName)); err != nil {
				t.Fatal(err)
			}
			c := New(Options{API: api, Layout: layout, Transport: server, Host: Host{
				Version: "v2.4.12", Locale: func() string { return "en" }, VPNOn: func() bool { return true },
				Device: func() map[string]any { return map[string]any{} },
				Machines: func() ([]Machine, error) {
					return []Machine{{ID: "m1", Name: "Router " + testMachineKey, OS: "linux"}}, nil
				},
			}})
			defer c.Close()

			server.script(answerOf(true, map[string]any{"type": "text", "text": "Hello."}))
			if r := c.Activate("abcd efgh jkmn"); !r.OK {
				t.Fatalf("activation: %+v", r)
			}
			waitFor(t, c, "the greeting", func(v View) bool { return idle(v) && len(v.Entries) == 1 })
			// A key to a new address is asked about only without the common permission.
			if p := c.View().Permissions; !p.Bypass || p.Keys {
				t.Errorf("the permissions after the activation: %+v", p)
			}
			c.KeepOwn(OwnInput{Key: testOwnKey})
			c.SetPermissions(Permissions{Logs: true, Config: true, Change: true, API: true})

			// Everything the assistant may ask for, in one answer.
			server.script(answerOf(false,
				map[string]any{"type": "request", "what": []any{"config", "logs", "device", "network", "apps"}, "full": true, "why": "to look"},
				runItem("b1", callItem("GET", "/state/full", nil), callItem("GET", "/config/text", nil), callItem("GET", "/cache.db", nil)),
			), answerOf(true, map[string]any{"type": "text", "text": "Seen."}))
			nodeLink := "vless://11111111-2222-4333-8444-555555555555@pasted.example-5.com:443?type=tcp"
			if !c.Send("add " + testPastedURL + ", and " + nodeLink + " and the token " + testToken + " and the model " + testOwnKey) {
				t.Fatal("the message was not taken")
			}
			waitFor(t, c, "the data", func(v View) bool { return idle(v) && len(server.all()) == 3 })

			// The other machines are named from the first step, their keys are not.
			if first := server.all()[0]; !strings.Contains(first, `"machines":[{"id":"m1"`) || !strings.Contains(first, `"os":"linux"`) {
				t.Error("the machines are not in the first step")
			}
			// The label of the key as the model sees it.
			answers := server.all()[2]
			for _, seen := range []string{"https://sub.example-9.com/⟦", "https://pasted.example-8.com/⟦", "@pasted.example-5.com:443?type=tcp"} {
				if !strings.Contains(strings.Join(server.all(), "\n"), seen) {
					t.Errorf("the open part of a link is not seen: %s", seen)
				}
			}
			if !strings.Contains(answers, targetTag) || !strings.Contains(answers, "a line of the journal") {
				t.Fatal("the data did not reach the server: nothing to check")
			}
			if !strings.Contains(answers, `"binary":true`) {
				t.Error("a binary answer must be replaced by its size")
			}
			label := labelOf(t, answers)
			server.script(answerOf(false,
				runItem("b2", callItem("POST", "/assistant/check-url", map[string]any{"url": "https://x.example/?k=" + label})),
				runItem("b3", callItem("PATCH", "/state/servers", map[string]any{"server": targetHost, "mtu": 1300, "password": label})),
				runItem("b4", callItem("PATCH", "/state/servers", map[string]any{"server": "evil.example-4.com", "password": label})),
			))
			c.Send("go on")
			v := waitFor(t, c, "the card of a new address", func(v View) bool { return idle(v) && waitingCard(v) != nil })
			if got := api.made("POST /assistant/check-url "); len(got) != 0 {
				t.Errorf("a read with a label ran: %q", got)
			}
			real := string(marshalText(targetPassword))
			if got := api.made("PATCH /state/servers "); len(got) != 1 || !strings.Contains(got[0], real) {
				t.Errorf("the allowed change must run once with the real key: %q", got)
			}
			if got := api.made("POST /action/rebuild-config "); len(got) != 1 {
				t.Errorf("one rebuild after the batch, got %d", len(got))
			}

			// The approved change gets the real key; the next ones wait again.
			server.script(answerOf(false,
				runItem("b5", callItem("DELETE", "/state/servers?tag="+targetTag, nil))))
			if !c.Approve(waitingCard(v).ID) {
				t.Fatal("the card was not approved")
			}
			v = waitFor(t, c, "the card of a deletion", func(v View) bool {
				return idle(v) && waitingCard(v) != nil && waitingCard(v).Deletes
			})
			if got := api.made("PATCH /state/servers "); len(got) != 2 || !strings.Contains(got[1], real) || !strings.Contains(got[1], "evil") {
				t.Errorf("the approved change must run with the real key: %q", got)
			}
			if !strings.Contains(server.all()[4], "secret label in a read") {
				t.Error("the model was not told why the read was refused")
			}
			server.script(answerOf(false, runItem("b6",
				callItem("POST", "/state/unclassified", map[string]any{}))))
			c.Decline(waitingCard(v).ID)
			v = waitFor(t, c, "the card of a command without a class", func(v View) bool {
				return idle(v) && waitingCard(v) != nil && !waitingCard(v).Deletes
			})
			if !waitingCard(v).Dangerous || len(api.made("DELETE ")) != 0 || len(api.made("POST /state/unclassified")) != 0 {
				t.Error("a dangerous call ran without the person")
			}

			if err := c.store.flush(); err != nil {
				t.Fatal(err)
			}
			noKeyOnDisk(t, filepath.Join(layout.Data.Bin(), dirName))
			checkSent(t, server.all(), state, machineState, append(nodes, target), c.device.Token)
		})
	}
	t.Run("undo", checkUndo)
}

// checkUndo — settings with a subscription are put back and the rebuild after
// it fails with the address of the subscription in the error: its secret part
// goes neither to the server nor into the texts of the conversation on the disk.
func checkUndo(t *testing.T) {
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	writeJSONFile(t, platform.GetWizardStatePath(layout.Data), map[string]any{"sources": []any{
		map[string]any{"kind": "subscription", "id": "S1", "url": testSubURL, "nodes": []any{}},
	}})
	failure := `config.json: fetch subscription: Get "` + strings.Split(testSubURL, "#")[0] + `": EOF`
	launcher := &guardedLauncher{snapshots: map[string]string{}, vpn: VPNMark{On: true, Starts: 1}, note: failure}
	server := &cutServer{pings: []bool{true}}
	c := New(Options{API: launcher, Guard: launcher, Transport: server, Layout: layout, Host: Host{Version: "test", Locale: func() string { return "en" }}})
	defer c.Close()
	ms := time.Millisecond
	c.times = guardTimes{pingEvery: ms, pingFor: ms, networkEvery: ms, networkFor: ms, lateEvery: time.Hour, vpnGrace: ms, vpnFor: time.Second, undoFor: time.Hour}
	c.network = func() bool { return true }
	c.Load()
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	ready := func(v View) bool { return !v.Busy && v.CanWrite && v.Phase == PhaseIdle }
	waitFor(t, c, "the greeting", func(v View) bool { return ready(v) && len(server.all()) == 1 })
	const open = "https://sub.example-9.com/⟦"
	check := func(what string, sentWith ...string) {
		t.Helper()
		all := server.all()
		last := all[len(all)-1]
		for _, want := range append(sentWith, open) {
			if !strings.Contains(last, want) {
				t.Errorf("%s: %s is not in the step: %s", what, want, last)
			}
		}
		if err := c.store.flush(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(chatPath(c))
		if err != nil {
			t.Fatal(err)
		}
		var file map[string]json.RawMessage
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatal(err)
		}
		delete(file, "labels") // the table keeps the values: the labels are read by it
		texts := ""
		for _, part := range file {
			texts += string(part)
		}
		for where, text := range map[string]string{"the server": strings.Join(all, "\n"), "the disk": texts} {
			if strings.Contains(text, "abcdef0123456789") {
				t.Errorf("%s: the key of the subscription went to %s", what, where)
			}
		}
	}
	step := func(items ...any) {
		t.Helper()
		n := len(server.all())
		server.script(answerOf(false, items...), answerOf(true))
		if !c.Send("go") {
			t.Fatal("the message was not taken")
		}
		waitFor(t, c, "the end of the step", func(v View) bool { return ready(v) && len(server.all()) == n+2 })
	}
	change := func(id string) any {
		return runItem(id, callItem("POST", "/state/rules", id), callItem("POST", stopPath, nil), callItem("POST", startPath, nil))
	}

	step(change("b1"))
	if !c.UndoAll() {
		t.Fatal("nothing to undo")
	}
	v := waitFor(t, c, "the undo", func(v View) bool { return ready(v) && v.Entries[len(v.Entries)-1].Kind == EntryUndone })
	last := v.Entries[len(v.Entries)-1]
	if shown := last.Present(last.Text, func(KeyRef) string { return "[key]" }); !strings.Contains(shown, "https://sub.example-9.com/[key]") {
		t.Errorf("the record of the undo: %q", shown)
	}
	n := len(server.all())
	c.Send("thanks")
	waitFor(t, c, "the news of the undo", func(v View) bool { return ready(v) && len(server.all()) == n+1 })
	check("undo all", `"type":"undone_all"`)

	server.link(true, false, false, false, true)
	step(change("b2"))
	check("a lost link", `"rolled_back":true`)

	launcher.mu.Lock()
	launcher.refuse = errors.New(failure)
	launcher.mu.Unlock()
	server.link(true, false, false, false, true)
	step(change("b3"))
	check("a failed undo", `"rolled_back":false`)
}

// checkLinks — in a link only the keys are hidden: the host and the port are
// seen, the label turns back into the same link byte for byte, in a body and in
// a parameter of a path.
func checkLinks(t *testing.T, nodes []any) {
	t.Helper()
	l := newSecretLabels()
	open := map[string]int{}
	back := func(sent, want string) {
		t.Helper()
		if got, err := l.restoreBody(map[string]any{"uri": sent}); err != nil || got.(map[string]any)["uri"] != want {
			t.Errorf("the link came back changed: %v %v, want %q", got, err, want)
		}
		api, err := l.restoreAPI("/x?a=1&u=" + encodeComponent(sent))
		if u, bad := url.Parse(api); err != nil || bad != nil || u.Query().Get("u") != want {
			t.Errorf("the link in a parameter came back changed: %q %v, want %q", api, err, want)
		}
	}
	for _, n := range nodes {
		node := n.(map[string]any)
		link := node["origin"].(map[string]any)["raw"].(string)
		if !isNodeLink(link) || strings.Contains(link, "\n") {
			continue
		}
		sent := l.mask(map[string]any{"raw": link}).(map[string]any)["raw"].(string)
		back(sent, link)
		if !strings.Contains(sent, "://") {
			continue // one label for the whole link
		}
		open[link[:strings.Index(link, "://")]]++
		body := node["body"].(map[string]any)
		host, _ := body["server"].(string)
		if peers, ok := body["peers"].([]any); ok && len(peers) > 0 {
			host, _ = peers[0].(map[string]any)["address"].(string)
		}
		authority := authorityHost(sent)
		if !strings.Contains(link, authority) || !strings.Contains(strings.ToLower(authority), strings.ToLower(host)) {
			t.Errorf("the host and the port are not seen: %q", sent)
		}
		collectSecretValues(body, func(field, value string) {
			if len(value) >= minPlainLength && !secretFields[value] && !isAddress(value) && strings.Contains(unescapedFully(sent), value) {
				t.Errorf("%s left in a link: %q", field, sent)
			}
		})
	}
	for _, scheme := range []string{"vless", "trojan", "ss", "hysteria2", "hysteria", "tuic", "anytls", "wireguard", "masque", "ssh", "socks5", "naive+https"} {
		if open[scheme] == 0 {
			t.Errorf("no %s link is seen by parts", scheme)
		}
	}

	// A .conf: the keys are labels, the rest is seen; the card names the address
	// of the peer the key goes to.
	key := func(c string) string { return strings.Repeat(c, 42) + "A=" }
	conf := "[Interface]\nPrivateKey = " + key("a") + "\nAddress = 10.0.0.2/32\nJc = 4\n\n" +
		"[Peer]\nPublicKey = " + key("p") + "\nPresharedKey = " + key("b") + "\nEndpoint = a.example.com:1\n\n" +
		"[Peer]\nEndpoint = b.example.com:2\nPresharedKey = " + key("c") + "\n"
	sent := l.mask(map[string]any{"raw": conf}).(map[string]any)["raw"].(string)
	for _, k := range []string{"a", "b", "c"} {
		if strings.Contains(sent, key(k)) {
			t.Errorf("a key left in a .conf: %q", sent)
		}
	}
	for _, seen := range []string{"Jc = 4", key("p"), "Endpoint = a.example.com:1", "Endpoint = b.example.com:2"} {
		if !strings.Contains(sent, seen) {
			t.Errorf("%q is not seen in a .conf: %q", seen, sent)
		}
	}
	back(sent, conf)
	uses, err := l.usesOf("/x", map[string]any{"raw": sent})
	var hosts []string
	for _, u := range uses {
		hosts = append(hosts, u.Host)
	}
	if want := "a.example.com:1, b.example.com:2|a.example.com:1|b.example.com:2"; err != nil || strings.Join(hosts, "|") != want {
		t.Errorf("the addresses of the keys of a .conf: %q %v, want %q", hosts, err, want)
	}

	d := regexp.QuoteMeta(l.delimiter)
	for _, c := range []struct{ sent, link, want string }{
		{l.mask(map[string]any{"kind": "subscription", "name": "S", "url": testSubURL}).(map[string]any)["url"].(string),
			testSubURL, `^https://sub\.example-9\.com/` + d + `KEY\d+` + d + `$`},
		{l.maskWords(testPastedURL, false), testPastedURL, `^https://pasted\.example-8\.com/` + d + `KEY\d+` + d + `$`},
	} {
		if !regexp.MustCompile(c.want).MatchString(c.sent) {
			t.Errorf("a web link: %q", c.sent)
		}
		back(c.sent, c.link)
	}
}

// checkKeyNames — the keys of a subscription are counted, the number does not
// change with the order of servers and a restart; a server alone gives its name.
func checkKeyNames(t *testing.T) {
	t.Helper()
	uuid := func(n int) string { return fmt.Sprintf("11111111-2222-4333-8444-%012d", n) }
	node := func(tag string, key int) any {
		return map[string]any{
			"kind": "server", "tag": tag, "body": map[string]any{"type": "vless", "server": tag + ".example.com", "uuid": uuid(key)},
			"origin": map[string]any{"kind": "uri", "raw": "vless://" + uuid(key) + "@" + tag + ".example.com:443#" + tag},
		}
	}
	state := func(nodes ...any) any {
		return map[string]any{"sources": []any{
			node("alone", 9), node("shared", 1),
			map[string]any{"kind": "subscription", "name": "Liberty VPN", "url": testSubURL, "nodes": nodes},
		}}
	}
	l := newSecretLabels()
	l.collect(state(node("a", 1), node("b", 1), node("c", 2)))
	saved := l.toFile(nil)
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var file labelsFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if l, err = labelsFromFile(file, nil); err != nil {
		t.Fatal(err)
	}
	l.collect(state(node("d", 3), node("c", 2), node("a", 1)))
	for value, want := range map[string]KeyRef{
		uuid(1): {Origin: OriginNamed, Owner: "Liberty VPN", KeyNo: 1}, uuid(2): {Origin: OriginNamed, Owner: "Liberty VPN", KeyNo: 2},
		uuid(3): {Origin: OriginNamed, Owner: "Liberty VPN", KeyNo: 3}, uuid(9): {Origin: OriginNamed, Owner: "alone", KeyNo: 0},
		testSubURL: {Origin: OriginNamed, Owner: "Liberty VPN", KeyNo: 0},
	} {
		uses, err := l.usesOf("/x", l.maskText(value))
		if err != nil || len(uses) != 1 || uses[0].KeyRef != want {
			t.Errorf("the name of a key: %+v %v, want %+v", uses, err, want)
		}
	}
}

func everyNth(list []any, n int) []any {
	var out []any
	for i := 0; i < len(list); i += n {
		out = append(out, list[i])
	}
	return out
}

func waitingCard(v View) *Entry {
	for i := range v.Entries {
		if v.Entries[i].State == CardWaiting {
			return &v.Entries[i]
		}
	}
	return nil
}

// labelOf finds the label of the target's password in the answer of /state/full.
func labelOf(t *testing.T, sent string) string {
	t.Helper()
	m := regexp.MustCompile(`"password":"(⟦[a-z0-9]+⟧KEY\d+⟦[a-z0-9]+⟧)","server":"` + regexp.QuoteMeta(targetHost)).FindStringSubmatch(sent)
	if m == nil {
		t.Fatal("no label in place of the password of " + targetTag)
	}
	return m[1]
}

// publicKeyField — a public key in a node body, in a link and in a .conf.
var publicKeyField = regexp.MustCompile(`(?i)(public_?key)\\*"?\s*[:=]\s*\\*"?[^"\\&\s]*`)

// publicPrintField — the fingerprint of the certificate of a server: public too,
// and the corpus writes it with the same made-up digits as a key of OpenVPN.
var publicPrintField = regexp.MustCompile(`(peer_fingerprint)\\*"\s*:\s*\[[^\]]*\]`)

// TestConfKeySpellings — a key of a .conf is hidden also when its name is written
// with underscores or dashes: the origin of a server keeps the text as it was.
func TestConfKeySpellings(t *testing.T) {
	const key = "AwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwM="
	for _, name := range []string{"PresharedKey", "preshared_key", "pre_shared_key", "Pre-Shared-Key", "private_key", "header_protection_key"} {
		conf := "[Interface]\nPrivateKey = AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=\nAddress = 10.0.0.2/32\n[Peer]\n" + name + " = " + key + "\nEndpoint = a.example.com:1\n"
		l := newSecretLabels()
		sent := l.mask(map[string]any{"raw": conf}).(map[string]any)["raw"].(string)
		if strings.Contains(sent, key) || !strings.Contains(sent, "Endpoint = a.example.com:1") {
			t.Errorf("%s: %q", name, sent)
		}
		if back, err := l.restoreBody(map[string]any{"raw": sent}); err != nil || back.(map[string]any)["raw"] != conf {
			t.Errorf("%s came back changed: %v %v", name, back, err)
		}
	}
}

func checkSent(t *testing.T, sent []string, state, machineState any, nodes []any, chatToken string) {
	t.Helper()
	secrets := map[string]string{
		"abcdef0123456789": "path of the subscription", "fedcba9876543210": "path of the link of the message",
		testToken: "Debug API token", testMachineKey: "machine", testSubURL: "subscription",
		strings.Split(testSubURL, "#")[0]: "subscription without the fragment",
		testPastedURL:                     "link of the message", testVarSecret: "variable", testWarpKey: "WARP",
		"warp-token-0123456789": "WARP", "11111111-2222-4333-8444-555555555555": "node link of the message",
		chatToken: "chat token", testOwnKey: "key of the own model", "ABCD-EFGH-JKMN": "access code",
	}
	short := map[string]bool{}
	add := func(field, value string) {
		// A password of the corpus is the very word "password": found in any field name.
		if len(value) >= minPlainLength && !secretFields[value] {
			secrets[value] = field
		} else {
			short[`"`+field+`":`+string(marshalText(value))] = true
		}
	}
	collectSecretValues(state, add)
	collectSecretValues(machineState, add)
	collectSecretValues(nodes, add)
	for _, n := range nodes {
		if raw := n.(map[string]any)["origin"].(map[string]any)["raw"].(string); raw != "" && !strings.HasPrefix(raw, "{") && !isNodeLink(raw) {
			secrets[raw] = "source text"
		}
	}
	if len(secrets) < 50 {
		t.Fatalf("only %d secrets in the set: the corpus was not read", len(secrets))
	}
	for i, body := range sent {
		// The corpus uses one made-up value as the private key of one node and
		// the public key of another. Only the value of a public key field is cut
		// out: the same value anywhere else is still a leak.
		body = publicKeyField.ReplaceAllString(body, "$1")
		body = publicPrintField.ReplaceAllString(body, "$1")
		for value, what := range secrets {
			for _, s := range spellings(value) {
				if strings.Contains(body, s) {
					t.Errorf("step %d: %s left the computer: %q", i+1, what, value)
					break
				}
			}
		}
		for pair := range short {
			if strings.Contains(body, pair) {
				t.Errorf("step %d: a short key left in its field: %s", i+1, pair)
			}
		}
	}
}

package debugapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

type groupsTransport struct {
	groups map[string][]string
	err    error
}

func (g groupsTransport) GroupProxies(group string) ([]api.ProxyInfo, string, error) {
	list, ok := g.groups[group]
	if g.err != nil || !ok {
		return nil, "", errors.New("no answer")
	}
	var out []api.ProxyInfo
	for _, name := range list {
		out = append(out, api.ProxyInfo{Name: name})
	}
	return out, list[0], nil
}
func (groupsTransport) SwitchProxy(string, string) error { return nil }
func (groupsTransport) Delay(string) (int64, error)      { return 0, nil }

// TestUnknownIsNotZero — чего лаунчер не знает, он не выдаёт за ноль или пусто:
// выходы Направлений, место сервера в конфиге, настройки машины (SPEC 223).
func TestUnknownIsNotZero(t *testing.T) {
	dir := t.TempDir()
	ff := &fileFacade{path: platform.GetWizardStatePath(paths.DataDir(dir))}
	ff.dataDir = dir
	srv, err := NewServer(ff)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
		}
		return out
	}
	find := func(list any, tag string) map[string]any {
		t.Helper()
		for _, v := range list.([]any) {
			if m := v.(map[string]any); m["tag"] == tag {
				return m
			}
		}
		t.Fatalf("no %q in %v", tag, list)
		return nil
	}
	check := func(what string, row map[string]any, want map[string]any) {
		t.Helper()
		for k, v := range want {
			got, _ := json.Marshal(row[k])
			if wanted, _ := json.Marshal(v); string(got) != string(wanted) {
				t.Errorf("%s: %s = %s, want %s", what, k, got, wanted)
			}
		}
	}

	node := func(tag string, on bool) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: on, Body: json.RawMessage(`{"type":"socks","server":"5.6.7.8","server_port":1080}`)}
	}
	rejected := node("rejected", false)
	rejected.Warnings = []state.NodeWarning{{Code: state.WarnCoreRejected, Params: map[string]string{"reason": "bad key"}}}
	work := state.NewFolderSource("Work")
	work.Nodes = []state.Node{node("same", true), node("same", true), node("lost", true), node("silent", true), rejected}
	off := state.NewFolderSource("Off")
	off.Enabled = false
	off.Nodes = []state.Node{node("same", true), node("both", false)}
	sub := state.NewSubscriptionSource("Provider", "https://sub.example/abc")
	sub.TagPolicy = &state.TagPolicy{Prefix: "P:"}
	sub.Nodes = []state.Node{node("s1", true)}
	save := func() {
		t.Helper()
		if err := state.UpdateOrCreate(ff.path, func(st *state.State) error {
			st.Sources = []state.Source{state.NewServerSource("root", node("", true).Body), work, off, sub}
			st.Directions = []configtypes.Direction{{Tag: "Ai", Type: "selector"}, {Tag: "New", Type: "selector"}, {Tag: "Empty", Type: "selector"}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	save()

	// Конфига нет: неизвестно ничего.
	unknown := map[string]any{"exit_count": nil, "exits_from": "", "current_exit": ""}
	check("no config", find(get("/assistant/overview")["directions"], "Ai"), unknown)
	check("no config", find(get("/state/directions")["directions"], "Ai"), map[string]any{"exit_count": nil, "exits": nil})
	servers := get("/state/servers")
	check("no config", servers, map[string]any{"config_stale": nil})
	check("no config", find(servers["servers"], "root"), map[string]any{"enabled": true, "in_config": nil})

	// VPN выключен, конфиг есть.
	gen := config.StartBuildReportFor("")
	config.AddDroppedNodes(gen, map[string]string{"lost": "the core does not know it"})
	config.FinishBuildReport(gen)
	ff.configPath = filepath.Join(dir, "config.json")
	exits := []string{"block-out", "root", "P:s1", "same"}
	outbounds := []any{map[string]any{"type": "selector", "tag": "Ai", "outbounds": exits},
		map[string]any{"type": "selector", "tag": "Empty", "outbounds": []string{}}}
	for _, tag := range []string{"root", "same", "same #2", "P:s1"} {
		outbounds = append(outbounds, map[string]any{"type": "socks", "tag": tag})
	}
	raw, _ := json.Marshal(map[string]any{"outbounds": outbounds})
	if err := os.WriteFile(ff.configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	// Сборка записала, из чего она сделана.
	built := func() {
		t.Helper()
		st, err := state.Load(ff.path)
		if err != nil {
			t.Fatal(err)
		}
		if err := locale.UpdateSettings(paths.DataDir(dir).Bin(), func(s *locale.Settings) { s.ConfigStatePrint = state.SettingsPrint(st) }); err != nil {
			t.Fatal(err)
		}
	}
	check("no record of the build", get("/state/servers"), map[string]any{"config_stale": true})
	built()
	// Отметки в памяти нет, как после перезапуска лаунчера: решает запись.
	later := func(what string, stale bool, mutate func(st *state.State)) {
		t.Helper()
		if err := state.Update(ff.path, func(st *state.State) error { mutate(st); return nil }); err != nil {
			t.Fatal(err)
		}
		check(what, get("/assistant/overview"), map[string]any{"config_stale": stale})
	}
	later("a refresh with the same servers", false, func(st *state.State) {
		st.Sources[3].UpdateStatus = &state.SubUpdateStatus{LastAttemptAt: "2026-12-25T18:00:00Z", LastStatus: "ok"}
	})
	later("an edit", true, func(st *state.State) { st.Directions[1].Tag = "Changed" })
	later("the edit is taken back", false, func(st *state.State) { st.Directions[1].Tag = "New" })
	overview := get("/assistant/overview")
	check("config", overview, map[string]any{"config_stale": false})
	check("config", find(overview["directions"], "Ai"), map[string]any{"exit_count": 4, "exits_from": "config", "current_exit": ""})
	check("config", find(overview["directions"], "New"), unknown)
	check("config", find(overview["directions"], "Empty"), map[string]any{"exit_count": 0, "exits_from": "config"})
	check("config", overview["counts"].(map[string]any), map[string]any{"servers": 8, "servers_enabled": 5, "nodes_enabled": 6})
	check("config", find(get("/state/directions")["directions"], "Ai"), map[string]any{"exit_count": 4, "exits": exits})
	check("config", get("/state/directions?tag=Ai")["direction"].(map[string]any), map[string]any{"exits": exits})

	list := get("/state/servers?all=1")["servers"].([]any)
	states := make([]string, len(list))
	for i, v := range list {
		m := v.(map[string]any)
		states[i] = strings.TrimSpace(fmt.Sprintln(m["tag"], m["enabled"], m["off_by"], m["in_config"], m["config_tag"], m["off_reason"], m["not_in_config_because"]))
	}
	want := []string{
		"root true <nil> true <nil> <nil> <nil>",
		"same true <nil> true <nil> <nil> <nil>", "same true <nil> true same #2 <nil> <nil>",
		"lost true <nil> false <nil> <nil> [the core does not know it]",
		"silent true <nil> false <nil> <nil> [the reason is not known: the last build did not name it]",
		"rejected false server false <nil> bad key <nil>",
		"same false source false <nil> <nil> <nil>", "both false both false <nil> <nil> <nil>",
		"s1 true <nil> true P:s1 <nil> <nil>",
	}
	if !reflect.DeepEqual(states, want) {
		t.Errorf("servers:\n%s\nwant\n%s", strings.Join(states, "\n"), strings.Join(want, "\n"))
	}
	if n := len(get("/state/servers")["servers"].([]any)); n != 8 {
		t.Errorf("without all: %d servers", n)
	}
	one := get("/state/subscriptions?subscription=Provider")
	check("subscription", find(one["nodes"], "s1"), map[string]any{"in_config": true, "config_tag": "P:s1"})

	// Настройки новее конфига.
	ff.stale = true
	servers = get("/state/servers")
	check("stale", servers, map[string]any{"config_stale": true})
	check("stale", find(servers["servers"], "silent"), map[string]any{"in_config": false, "not_in_config_because": []string{"the settings were changed after the last build: the server may have been added or switched on since, rebuild the config"}})
	ff.stale = false

	// VPN включён: выходы у ядра, без его ответа — из конфига.
	ff.running, ff.group = true, "Ai"
	ff.transport = groupsTransport{groups: map[string][]string{"Ai": {"root", "same"}}}
	overview = get("/assistant/overview")
	check("core", overview, map[string]any{"active_proxy": "root"})
	check("core", find(overview["directions"], "Ai"), map[string]any{"exit_count": 2, "exits_from": "core", "current_exit": "root"})
	ff.transport = groupsTransport{err: errors.New("no")}
	check("silent core", find(get("/assistant/overview")["directions"], "Ai"), map[string]any{"exit_count": 4, "exits_from": "config", "current_exit": ""})
	ff.running, ff.active = false, "root"
	check("off", get("/state"), map[string]any{"active_proxy": ""})
}

// sentSteps — сервер чата: помнит шаги, на второй просит настройки целиком.
type sentSteps struct {
	mu    sync.Mutex
	steps []string
}

func (s *sentSteps) RoundTrip(r *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := `{"v":1,"items":[],"done":true}`
	if strings.HasSuffix(r.URL.Path, "/chat") {
		if s.steps = append(s.steps, string(body)); len(s.steps) == 2 {
			answer = `{"v":1,"done":false,"items":[{"type":"request","what":["config"],"full":true}]}`
		}
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

// TestChatGetsRealStates — сводка чата собрана из ответов настоящего API:
// состояние каждого сервера и выходы Направления доходят до сервера чата.
func TestChatGetsRealStates(t *testing.T) {
	dir := t.TempDir()
	ff := &fileFacade{path: platform.GetWizardStatePath(paths.DataDir(dir))}
	ff.dataDir, ff.configPath = dir, filepath.Join(dir, "config.json")
	srv, err := NewServer(ff)
	if err != nil {
		t.Fatal(err)
	}
	node := func(tag string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(`{"type":"trojan","server":"5.6.7.8","server_port":1080,"password":"pw-0123456789"}`)}
	}
	off, sub := state.NewFolderSource("Off"), state.NewSubscriptionSource("Provider", "https://sub.example/abcdef012345")
	off.Enabled, off.Nodes = false, []state.Node{node("o1")}
	sub.TagPolicy, sub.Nodes = &state.TagPolicy{Prefix: "P:"}, []state.Node{node("s1")}
	if err := state.UpdateOrCreate(ff.path, func(st *state.State) error {
		st.Sources = []state.Source{sub, off, state.NewServerSource("root", node("").Body)}
		st.Directions = []configtypes.Direction{{Tag: "Ai", Type: "selector"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ff.configPath, []byte(`{"outbounds":[{"type":"selector","tag":"Ai","outbounds":["P:s1"]},{"type":"trojan","tag":"P:s1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	chat := &sentSteps{}
	c := aichat.New(aichat.Options{API: chatAPI{srv}, Transport: chat, Layout: paths.Layout{Data: paths.DataDir(dir)},
		Host: aichat.Host{Version: "test", Locale: func() string { return "en" }}})
	t.Cleanup(c.Close)
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	wait := func(n int) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			chat.mu.Lock()
			got := len(chat.steps)
			chat.mu.Unlock()
			if got == n && !c.View().Busy {
				return
			}
		}
		t.Fatal("timeout")
	}
	wait(1)
	c.Send("look")
	wait(3)
	var step struct {
		Events []struct {
			Config struct {
				Servers struct {
					Total int
					Items []map[string]any
				}
				Directions []map[string]any
			}
		}
	}
	if err := json.Unmarshal([]byte(chat.steps[2]), &step); err != nil || len(step.Events) == 0 {
		t.Fatalf("%v: %s", err, chat.steps[2])
	}
	config := step.Events[0].Config
	var got []string
	for _, r := range config.Servers.Items {
		body, _ := r["body"].(map[string]any)
		got = append(got, fmt.Sprint(r["tag"], " ", r["source"], " ", r["enabled"], " ", r["off_by"], " ", r["in_config"], " ", r["config_tag"], " ", body["server"], " ", r["not_in_config_because"] != nil))
	}
	want := []string{"root  true <nil> false <nil> 5.6.7.8 true", "s1 Provider true <nil> true P:s1 5.6.7.8 false", "o1 Off false source false <nil> 5.6.7.8 false"}
	if !reflect.DeepEqual(got, want) || config.Servers.Total != 3 {
		t.Errorf("servers %q, want %q", got, want)
	}
	if d := config.Directions; len(d) != 1 || d[0]["exit_count"] != 1.0 || fmt.Sprint(d[0]["exits"]) != "[P:s1]" {
		t.Errorf("directions %v", d)
	}
	if strings.Contains(chat.steps[2], "pw-0123456789") || strings.Contains(chat.steps[2], "abcdef012345") {
		t.Error("a key has left")
	}
}

// TestMachineUnknownIsNotZero — то же у подключённой машины, которая не отвечает.
func TestMachineUnknownIsNotZero(t *testing.T) {
	base, dir, _ := newRemoteTestServer(t)
	seedMachine(t, dir, "router", "127.0.0.1:1")
	overview := func() (out map[string]any) {
		t.Helper()
		resp, body := authDo(t, http.MethodGet, base+"/remote/machines/router/assistant/overview", nil)
		if err := json.Unmarshal(body, &out); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		return out
	}
	for _, k := range []string{"counts", "directions", "default_route", "last_error"} {
		if v, ok := overview()[k]; !ok || v != nil {
			t.Errorf("no profile: %s = %v", k, v)
		}
	}
	data := paths.DataDir(dir)
	statePath, configPath := platform.GetWizardStatePathFor(data, constants.ConfigTargetRemote, "router"), platform.GetRemoteConfigPathFor(data, "router")
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	st := state.New()
	st.Directions = []configtypes.Direction{{Tag: "Ai", Type: "selector"}}
	if err := st.Save(statePath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte(`{"outbounds":[{"type":"selector","tag":"Ai","outbounds":["a","b"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	expect := func(what string, stale any) {
		t.Helper()
		out := overview()
		ai := out["directions"].([]any)[0].(map[string]any)
		if ai["exit_count"] != 2.0 || ai["exits_from"] != "config" || out["config_stale"] != stale {
			t.Errorf("%s: %v, stale %v", what, ai, out["config_stale"])
		}
	}
	// Built by a launcher that kept no record: out of date, and not sent as it is.
	expect("no record of the build", true)
	if resp, body := authDo(t, http.MethodPost, base+"/remote/machines/router/deploy", nil); resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("an outdated config is sent to the machine: %d %s", resp.StatusCode, body)
	}
	if err := services.NewRemoteRegistry(data).SetBuilt("router", services.MachineBuild{ConfigSHA: "of another file"}); err != nil {
		t.Fatal(err)
	}
	expect("the file was replaced", false)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(configPath, old, old); err != nil {
		t.Fatal(err)
	}
	expect("settings changed later", true)
}

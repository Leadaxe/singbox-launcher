package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/mixin"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// fakeEngine — движок без ядра: запуск и остановка — только отметки.
type fakeEngine struct {
	ac   *AppController
	mode BackendMode
}

func (e *fakeEngine) Mode() BackendMode { return e.mode }
func (e *fakeEngine) StartVPN(...bool) {
	if e.ac.RebuildConfigIfDirty() == nil {
		e.ac.RunningState.Set(true)
		e.ac.noteCoreStarted(true)
	}
}
func (e *fakeEngine) StopVPN()        { e.ac.RunningState.Set(false) }
func (e *fakeEngine) RestartVPN()     { e.StartVPN() }
func (e *fakeEngine) OnAppExit() bool { return false }
func (e *fakeEngine) Close()          {}

// chatServer — сервер чата: на сообщения отвечает заготовленными шагами.
type chatServer struct {
	mu      sync.Mutex
	answers []string
	sent    []string
}

func (s *chatServer) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := `{"v":1,"items":[],"done":true,"ok":true}`
	if strings.HasSuffix(r.URL.Path, "/chat") {
		s.sent = append(s.sent, string(body))
		if len(s.answers) > 0 {
			answer, s.answers = s.answers[0], s.answers[1:]
		}
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

func (s *chatServer) last() (n int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent), s.sent[len(s.sent)-1]
}

// TestSnapshotBringsSettingsBack — снимок возвращает state.json байт в байт и
// тот же config.json, что был до правок; Undo all в чате возвращает к началу
// разговора и сообщает об этом помощнице; изменение на подключённой машине
// помечено и остаётся; без действия человека обычный режим VPN не трогает.
func TestSnapshotBringsSettingsBack(t *testing.T) {
	l := newSpec129Launcher(t)
	ac := l.ac
	s := state.New()
	s.Sources = []state.Source{spec129ServerSource(`{"type":"socks","tag":"srv-1","server":"192.0.2.1","server_port":1080}`)}
	second := spec129ServerSource(`{"type":"socks","server":"192.0.2.2","server_port":1080}`)
	second.Tag, second.Label = "srv-2", "srv-2"
	s.Sources = append(s.Sources, second)
	s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
	// Без значения в состоянии каждая сборка берёт новый случайный секрет.
	s.Mixins = []mixin.Mixin{{ID: "MX1", Name: "log", Enabled: true, Target: "log", Op: "merge", Value: json.RawMessage(`{"level":"warn"}`)}}
	s.Vars = []state.SettingVar{{Name: "clash_secret", Value: "0123456789abcdef"}}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	ac.RunningState = &RunningState{controller: ac}
	engine := &fakeEngine{ac: ac, mode: BackendDaemon}
	ac.backend = engine
	configBefore := l.rebuild(t, "до правок")
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	stateBefore := read(l.statePath)

	registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
	const machineID = "router"
	if err := os.WriteFile(filepath.Join(ac.FileService.Layout.Data.Bin(), "remote-daemons.json"),
		[]byte(`[{"id":"router","name":"router","addr":"192.0.2.9:19091"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	machineState := platform.GetWizardStatePathFor(ac.FileService.Layout.Data, constants.ConfigTargetRemote, machineID)
	if err := s.Save(machineState); err != nil {
		t.Fatal(err)
	}
	server, err := debugapi.NewServer(&debugAPIFacade{ac: ac})
	if err != nil {
		t.Fatal(err)
	}
	server.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: ac.FileService.Layout.Data})
	api := localAPI{server: server, handler: server.Handler()}
	call := func(want int, method, path, body string) map[string]any {
		t.Helper()
		status, _, raw := api.Call(context.Background(), method, path, []byte(body))
		if status != want {
			t.Fatalf("%s %s: %d %s, ожидался %d", method, path, status, raw, want)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	same := func(stage string) {
		t.Helper()
		if !bytes.Equal(read(l.statePath), stateBefore) {
			t.Errorf("%s: state.json не тот же до байта", stage)
		}
		if !bytes.Equal(read(l.configPath), configBefore) {
			t.Errorf("%s: config.json собран не таким, каким был:\n%s\nбыл:\n%s", stage, read(l.configPath), configBefore)
		}
		if ua := locale.LoadSettings(ac.FileService.Layout.Data.Bin()).SubscriptionUserAgent; ua != "" {
			t.Errorf("%s: User-Agent остался %q", stage, ua)
		}
	}
	edit := func() {
		call(200, "POST", "/state/folders", `{"name":"Work"}`)
		call(200, "POST", "/state/rules", `{"kind":"inline","name":"Direct","enabled":true,"refs":[],"body":{"domain_suffix":["example.org"],"outbound":"direct-out"}}`)
		call(200, "DELETE", "/state/servers?tag=srv-1", "")
		call(200, "PATCH", "/settings/user-agent", `{"user_agent":"Test/1"}`)
	}

	// Команды: снимок, правки, возврат; VPN включён — ядро перезапущено.
	if r := call(200, "POST", "/action/start?wait=5", ""); r["connected"] != true {
		t.Errorf("start: %v", r)
	}
	if r := call(200, "POST", "/action/start", ""); r["already_running"] != true {
		t.Errorf("второй start: %v", r)
	}
	call(400, "POST", "/action/start?wait=61", "")
	call(409, "POST", "/snapshots", `{"name":"ai_step"}`)
	call(201, "POST", "/snapshots", `{"name":"before"}`)
	call(409, "POST", "/snapshots", `{"name":"before"}`)
	edit()
	call(200, "POST", "/action/reconnect?wait=5", "")
	if bytes.Equal(read(l.statePath), stateBefore) || bytes.Equal(read(l.configPath), configBefore) {
		t.Fatal("правки не дошли до файлов: проверять нечего")
	}
	starts := ac.coreStarts()
	if r := call(200, "POST", "/snapshots/before/restore", ""); r["vpn_up"] != true || r["vpn_error"] != nil {
		t.Errorf("restore: %v", r)
	}
	same("возврат снимка")
	if ac.coreStarts() != starts+1 || !ac.coreOnSavedConfig() {
		t.Error("ядро не перезапущено на вернувшихся настройках")
	}
	call(404, "POST", "/snapshots/none/restore", "")

	// Обычный режим: VPN сам не трогается, причина названа.
	if r := call(200, "POST", "/action/stop", ""); r["already_stopped"] != false {
		t.Errorf("stop: %v", r)
	}
	if r := call(200, "POST", "/action/stop?wait=2", ""); r["already_stopped"] != true {
		t.Errorf("второй stop: %v", r)
	}
	engine.mode = BackendClassic
	if r := call(200, "POST", "/snapshots/before/restore", ""); r["vpn_error"] != aichat.NoteStartVPN || ac.RunningState.IsRunning() {
		t.Errorf("обычный режим: %v, VPN %v", r, ac.RunningState.IsRunning())
	}
	same("возврат в обычном режиме")
	engine.mode = BackendDaemon

	// Просроченный снимок убирается сам.
	old, size, err := ac.readSnapshot("before")
	if err != nil || size == 0 {
		t.Fatal(err)
	}
	old.SavedAt = time.Now().Add(-aichat.SnapshotKeep)
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := ac.snapshotPath("before")
	if err := state.WriteFile(path, raw); err != nil {
		t.Fatal(err)
	}
	if list, err := ac.Snapshots(); err != nil || len(list) != 0 {
		t.Errorf("снимок старше суток остался: %v %v", list, err)
	}

	// Чат: две пачки, вторая — ещё и на машине, затем Undo all.
	remote := &chatServer{}
	chat := aichat.New(aichat.Options{
		API: api, Layout: ac.FileService.Layout, Guard: &chatGuard{ac: ac}, Transport: remote,
		Host: aichat.Host{Version: "test", Locale: func() string { return "en" }},
	})
	t.Cleanup(chat.Close)
	wait := func(what string, ok func(aichat.View) bool) aichat.View {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			v := chat.View()
			if ok(v) {
				return v
			}
			if time.Now().After(deadline) {
				t.Fatalf("не дождались: %s: %+v", what, v)
			}
		}
	}
	idle := func(v aichat.View) bool { return !v.Busy && v.CanWrite }
	chat.Load()
	if r := chat.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("активация: %+v", r)
	}
	wait("приветствие", func(v aichat.View) bool { return idle(v) && len(remote.sent) == 1 })
	remote.answers = []string{
		`{"v":1,"done":false,"items":[{"type":"run","id":"b1","calls":[
			{"label":"folder","method":"POST","api":"/state/folders","body":{"name":"One"}},
			{"label":"mixin","method":"POST","api":"/state/mixins","body":{"target":"log.level","op":"set","value":"error"}},
			{"label":"agent","method":"PATCH","api":"/settings/user-agent","body":{"user_agent":"Chat/1"}}]}]}`,
		fmt.Sprintf(`{"v":1,"done":false,"items":[{"type":"run","id":"b2","calls":[
			{"label":"folder","method":"POST","api":"/state/folders","body":{"name":"Two"}},
			{"label":"mixin","method":"DELETE","api":"/state/mixins?id=MX1"},
			{"label":"machine","method":"POST","api":"/remote/machines/%s/state/folders","body":{"name":"Far"}}]}]}`, machineID),
	}
	chat.Send("change it")
	var card *aichat.Entry
	v := wait("красную карточку машины", func(v aichat.View) bool {
		card = nil
		for i := range v.Entries {
			if v.Entries[i].State == aichat.CardWaiting {
				card = &v.Entries[i]
			}
		}
		return idle(v) && card != nil
	})
	if !card.Dangerous || !card.CannotUndo {
		t.Errorf("карточка машины: %+v", card)
	}
	saved := 0
	for _, e := range v.Entries {
		if e.Kind == aichat.EntrySaved {
			saved++
		}
	}
	if saved != 1 {
		t.Errorf("строк о сохранённых настройках %d, ожидалась одна", saved)
	}
	chat.Approve(card.ID)
	wait("конец второй пачки", func(v aichat.View) bool { n, _ := remote.last(); return idle(v) && n == 4 })
	if _, body := remote.last(); strings.Count(body, `"no_rollback":true`) != 1 {
		t.Errorf("действие на машине не помечено или помечено лишнее: %s", body)
	}
	if bytes.Equal(read(l.statePath), stateBefore) {
		t.Fatal("правки чата не дошли до файла")
	}
	if now, err := state.Load(l.statePath); err != nil || len(now.Mixins) != 1 || now.Mixins[0].ID == "MX1" {
		t.Fatalf("чат добавил один миксин и удалил прежний, а стало: %+v, %v", now, err)
	}
	if !chat.UndoAll() {
		t.Fatal("Undo all не принят")
	}
	wait("конец Undo all", idle)
	same("Undo all")
	if !bytes.Contains(read(machineState), []byte(`"Far"`)) {
		t.Error("Undo all задел подключённую машину")
	}
	if n, _ := remote.last(); n != 4 {
		t.Error("весть об отмене ушла сама, без следующего шага")
	}
	chat.Send("and now?")
	wait("ответ", func(v aichat.View) bool { n, _ := remote.last(); return idle(v) && n == 5 })
	if _, body := remote.last(); !strings.Contains(body, `{"runs":["b1","b2"],"type":"undone_all"}`) {
		t.Errorf("помощница не знает об отмене: %s", body)
	}
	if list, err := ac.Snapshots(); err != nil || len(list) != 0 {
		t.Errorf("после Undo all остались снимки: %v %v", list, err)
	}
}

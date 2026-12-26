package debugapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// fakeFacade lets tests drive the server without booting a whole controller.
type fakeFacade struct {
	notified    []string
	running     bool
	proxies     []api.ProxyInfo
	active      string
	group       string
	version     string
	lastSuccess time.Time
	updateErr   error
	dataDir     string // optional; portable layout root for snapshot/state tests

	// state surface (SPEC 053/056/057/058 endpoints)
	stateValue    *state.State
	stateLoadErr  error
	saveStateErr  error
	savedState    *state.State
	templateValue *template.TemplateData
	templateErr   error
	logLevel      string
	logLevelSet   bool
	logLevelErr   error
	applyLevelErr error
	appliedLevel  string

	// rebuilds — сколько раз позвали RebuildConfigIfDirty. Нужен импорту
	// бэкапа (SPEC 127 W2.9): он обязан довести состояние до config.json тем
	// же путём, что UI, и «позвали ли пересборку» — часть контракта ручки,
	// а не деталь.
	rebuilds    int
	rebuildErrV error

	// tunOffRefusal — ответ TunOffRefusal; tunCleanups — вызовы RemoveTunLeftovers.
	tunOffRefusal string
	tunCleanups   []string

	configPath string // "" — собранного конфига нет
	stale      bool

	transport services.ProxyTransport
	coreLog   []string
}

func (f *fakeFacade) IsRunning() bool                 { return f.running }
func (f *fakeFacade) GetProxiesList() []api.ProxyInfo { return f.proxies }
func (f *fakeFacade) GetActiveProxyName() string      { return f.active }
func (f *fakeFacade) GetSelectedClashGroup() string   { return f.group }
func (f *fakeFacade) GetSingboxVersion() string       { return f.version }
func (f *fakeFacade) GetConfigPath() string           { return f.configPath }
func (f *fakeFacade) ConfigStale() bool               { return f.stale }
func (f *fakeFacade) GetLayout() paths.Layout {
	return paths.Layout{App: paths.AppDir(f.dataDir), Data: paths.DataDir(f.dataDir)}
}
func (f *fakeFacade) GetPathsInfo() paths.PathsInfo {
	return paths.PathsInfo{Layout: f.GetLayout()}
}
func (f *fakeFacade) GetLauncherVersion() string          { return "v-test" }
func (f *fakeFacade) GetLastUpdateSucceededAt() time.Time { return f.lastSuccess }
func (f *fakeFacade) StartSingBox() error                 { return nil }
func (f *fakeFacade) CoreState() string {
	if f.running {
		return "connected"
	}
	return "disconnected"
}
func (f *fakeFacade) StartCoreWait(time.Duration) error            { return nil }
func (f *fakeFacade) ReconnectCore(time.Duration) error            { return nil }
func (f *fakeFacade) StopCore(time.Duration) (bool, error)         { return !f.running, nil }
func (f *fakeFacade) Snapshots() ([]SnapshotInfo, error)           { return nil, nil }
func (f *fakeFacade) TakeSnapshot(string) error                    { return nil }
func (f *fakeFacade) RestoreSnapshot(string) (bool, string, error) { return false, "", nil }
func (f *fakeFacade) DeleteSnapshot(string) error                  { return nil }
func (f *fakeFacade) UpdateSubscriptions() (SubscriptionsUpdate, error) {
	return SubscriptionsUpdate{}, f.updateErr
}
func (f *fakeFacade) PingAllProxies() error { return nil }
func (f *fakeFacade) RebuildConfigIfDirty() error {
	f.rebuilds++
	return f.rebuildErrV
}

func (f *fakeFacade) LoadState() (*state.State, error) {
	if f.stateLoadErr != nil {
		return nil, f.stateLoadErr
	}
	if f.stateValue == nil {
		return state.New(), nil
	}
	return f.stateValue, nil
}

func (f *fakeFacade) UpdateState(create bool, mutate func(*state.State) error) error {
	s, err := f.LoadState()
	if create && errors.Is(err, state.ErrNotFound) {
		s, err = state.New(), nil
	}
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	if err := mutate(s); err != nil {
		if errors.Is(err, state.ErrUnchanged) {
			return nil
		}
		return err
	}
	if f.saveStateErr != nil {
		return fmt.Errorf("save state: %w", f.saveStateErr)
	}
	f.savedState = s
	f.stateValue = s
	return nil
}

func (f *fakeFacade) LoadTemplate() (*template.TemplateData, error) {
	if f.templateErr != nil {
		return nil, f.templateErr
	}
	if f.templateValue == nil {
		return &template.TemplateData{}, nil
	}
	return f.templateValue, nil
}

func (f *fakeFacade) TunOffRefusal() string { return f.tunOffRefusal }
func (f *fakeFacade) RemoveTunLeftovers(experimental json.RawMessage) error {
	f.tunCleanups = append(f.tunCleanups, string(experimental))
	return nil
}

func (f *fakeFacade) ApplyLogLevelAndReload(level string) error {
	f.appliedLevel = level
	return f.applyLevelErr
}

func (f *fakeFacade) ReadCurrentLogLevel() (string, bool, error) {
	return f.logLevel, f.logLevelSet, f.logLevelErr
}

func (f *fakeFacade) NotifyStateChanged(target, machineID string) {}
func (f *fakeFacade) NotifyProfileCopied(string)                  {}
func (f *fakeFacade) SendNotification(title, body string) string {
	f.notified = append(f.notified, title+"|"+body)
	return "system"
}
func (f *fakeFacade) EngineMode() string { return "classic" }
func (f *fakeFacade) LocalTransport() services.ProxyTransport {
	if f.transport != nil {
		return f.transport
	}
	return services.NewClashTransport("", "")
}
func (f *fakeFacade) SwitchProxy(group, name string) error {
	return f.LocalTransport().SwitchProxy(group, name)
}
func (f *fakeFacade) CoreLogLines(int) ([]string, error) { return f.coreLog, nil }

// freeLocalPort binds :0 then closes, returning the port. Good enough for
// server-under-test tests on a dev box.
func freeLocalPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func TestServerAuthAndState(t *testing.T) {
	port := freeLocalPort(t)
	ff := &fakeFacade{running: true, active: "JP-01", group: "auto-proxy-out", version: "1.12.12"}
	s, err := New(ff, port, "s3cr3t-token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	s.Start()
	defer s.Stop()
	base := "http://127.0.0.1:" + itoa(port)

	// /ping is unauthenticated.
	resp, err := http.Get(base + "/ping")
	if err != nil {
		t.Fatalf("ping: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Errorf("ping: status %d, want 200", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// /state without auth → 401.
	resp, err = http.Get(base + "/state")
	if err != nil {
		t.Fatalf("state noauth: %v", err)
	}
	if resp.StatusCode != 401 {
		t.Errorf("state noauth: status %d, want 401", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// /state with wrong token → 401.
	req, _ := http.NewRequest("GET", base+"/state", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("state wrong: %v", err)
	}
	if resp.StatusCode != 401 {
		t.Errorf("state wrong: status %d, want 401", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// /state with correct token → 200 + body contains "JP-01".
	req, _ = http.NewRequest("GET", base+"/state", nil)
	req.Header.Set("Authorization", "Bearer s3cr3t-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("state ok: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("state ok: status %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(body), `"active_proxy":"JP-01"`) {
		t.Errorf("state body: %s", string(body))
	}

	// Action endpoints require POST.
	req, _ = http.NewRequest("GET", base+"/action/start", nil)
	req.Header.Set("Authorization", "Bearer s3cr3t-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("action get: %v", err)
	}
	if resp.StatusCode != 405 {
		t.Errorf("action GET: status %d, want 405", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

// TestRebuildConfigEndpoint — POST /action/rebuild-config: 200 OK на успех,
// 405 на GET, 401 без токена, 500 на ошибку фасада.
func TestRebuildConfigEndpoint(t *testing.T) {
	port := freeLocalPort(t)
	ff := &fakeFacade{}
	srv, err := New(ff, port, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	srv.Start()
	defer srv.Stop()

	base := "http://127.0.0.1:" + itoa(port)
	// Дать listener'у время.
	time.Sleep(50 * time.Millisecond)

	// 1. POST с токеном — 200.
	req, _ := http.NewRequest("POST", base+"/action/rebuild-config", nil)
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Errorf("rebuild-config: status %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(body), `"ok":true`) {
		t.Errorf("rebuild-config body: %s", string(body))
	}

	// 2. GET — 405.
	req, _ = http.NewRequest("GET", base+"/action/rebuild-config", nil)
	req.Header.Set("Authorization", "Bearer tok")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if resp.StatusCode != 405 {
		t.Errorf("rebuild-config GET: status %d, want 405", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 3. POST без токена — 401.
	req, _ = http.NewRequest("POST", base+"/action/rebuild-config", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("noauth: %v", err)
	}
	if resp.StatusCode != 401 {
		t.Errorf("rebuild-config noauth: status %d, want 401", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func TestGenerateTokenUnique(t *testing.T) {
	a, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	b, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	if a == b {
		t.Error("two generated tokens are equal — entropy broken")
	}
	if len(a) < 32 {
		t.Errorf("token unexpectedly short: %q", a)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	buf := make([]byte, 0, 10)
	for i > 0 {
		buf = append([]byte{byte('0' + i%10)}, buf...)
		i /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}

// TestDebugNotify — POST /debug/notify отдаёт уведомление фасаду (тот же путь,
// что у лаунчера), пустые поля заменяются тестовым текстом.
func TestDebugNotify(t *testing.T) {
	f := &fakeFacade{}
	port := freeLocalPort(t)
	s, err := New(f, port, "remote-test-token")
	if err != nil {
		t.Fatal(err)
	}
	s.Start()
	t.Cleanup(s.Stop)
	base := "http://127.0.0.1:" + itoa(port)
	resp, body := authDo(t, http.MethodPost, base+"/debug/notify", map[string]any{"title": "T", "body": "B"})
	if resp.StatusCode != http.StatusOK || len(f.notified) != 1 || f.notified[0] != "T|B" {
		t.Fatalf("notify: %d %s, sent %v", resp.StatusCode, body, f.notified)
	}
	if resp, _ := authDo(t, http.MethodPost, base+"/debug/notify", nil); resp.StatusCode != http.StatusOK || len(f.notified) != 2 || f.notified[1] == "|" {
		t.Errorf("default notify: %d, sent %v", resp.StatusCode, f.notified)
	}
}

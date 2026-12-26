// Package debugapi exposes a small, localhost-only HTTP surface for tools
// (scripts, automation, other GUIs) to introspect and nudge the launcher.
// Modeled on LxBox's spec 031 Debug API but trimmed to the most essential
// endpoints. Single-entry state edits mirror the Configurator's add/delete
// buttons (SPEC 160): servers, folders, subscriptions, chains, auto groups,
// Directions, rules, DNS servers and rules.
//
// Safety posture:
//   - Bind strictly to 127.0.0.1. No 0.0.0.0 / no LAN. Users who want
//     remote access must adb-forward or ssh-tunnel.
//   - Off by default. User explicitly enables in Diagnostics tab. First
//     enable generates a random bearer token; it's shown in the UI with
//     a Copy button and persisted in bin/settings.json.
//   - All endpoints require "Authorization: Bearer <token>". No CORS.
//   - Action endpoints (state-mutating) are POST only.
//   - The Server object exists without a listener too: the AI chat (SPEC 223)
//     calls the same handlers inside the process through Handler. A port is
//     opened only by Listen, that is only when the user switched the API on.
package debugapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
)

// DefaultPort — desktop debug-API default. Mobile LxBox uses 9269; we
// chose a separate port so a single host can run both in parallel
// without `lsof: address in use`.
const DefaultPort = 9263

// ControllerFacade is the narrow surface the debug-api needs from the
// singleton AppController. Declared here (not in core) to keep debugapi
// import-free of the full controller — no cycles, easier to test.
type ControllerFacade interface {
	IsRunning() bool
	GetProxiesList() []api.ProxyInfo
	GetActiveProxyName() string
	GetSelectedClashGroup() string
	GetSingboxVersion() string
	GetConfigPath() string
	// ConfigStale — отметка «config.json устарел». Правку настроек видно и без
	// неё, по отпечатку сборки (Server.configStale).
	ConfigStale() bool
	GetLastUpdateSucceededAt() time.Time
	GetLauncherVersion() string
	// GetLayout — data layout (SPEC 135): /debug/snapshot, /state and
	// /settings resolve canonical file paths from it via internal/platform
	// helpers (SUB_SPEC_SNAPSHOT.md §2.2).
	GetLayout() paths.Layout
	// GetPathsInfo — the paths block (SPEC 135 §4.1) served by /debug/paths:
	// layout plus the core and template actually in use.
	GetPathsInfo() paths.PathsInfo

	// Actions — may be no-ops if the facade doesn't want to expose them.
	StartSingBox() error
	// CoreState — connected, connecting (запуск идёт) или disconnected.
	CoreState() string
	// StartCoreWait, ReconnectCore и StopCore ждут итога до срока; nil — ядро
	// работает (ReconnectCore — поднято заново) или остановлено. ReconnectCore
	// со сроком 0 не ждёт.
	StartCoreWait(wait time.Duration) error
	ReconnectCore(wait time.Duration) error
	StopCore(limit time.Duration) (already bool, err error)
	// Снимки настроек этого компьютера (/snapshots). note у возврата — что
	// вернулось не так, настройки при этом уже на месте.
	Snapshots() ([]SnapshotInfo, error)
	TakeSnapshot(name string) error
	RestoreSnapshot(name string) (vpnUp bool, note string, err error)
	DeleteSnapshot(name string) error
	// UpdateSubscriptions waits for the download and the build. The outcome of
	// the subscriptions is filled in when the error is not nil too.
	UpdateSubscriptions() (SubscriptionsUpdate, error)
	// PingAllProxies kicks the same ping-all flow as the Servers-tab
	// "test" button. Returns after the sweep completes (may be slow with
	// many nodes — callers should expect seconds).
	PingAllProxies() error
	// RebuildConfigIfDirty — re-emit config.json from current state +
	// outbounds cache + template, without restarting sing-box (SPEC 045
	// invariant: same call as the pre-Start hook in ProcessService).
	// No-op if dirty markers are clean. Useful for scripts/agents that
	// want config to reflect state changes without disturbing the running
	// sing-box process. The file write is atomic; on error nothing is
	// committed.
	RebuildConfigIfDirty() error

	// State / config surface (SPEC 053/056/057/058 endpoints).
	//
	// LoadState reads state.json from the canonical path; UpdateState is
	// state.Update on it (create = state.UpdateOrCreate): read, mutate and
	// atomic write under the file lock shared with the rest of the app, then
	// the dirty markers.
	// LogLevel helpers proxy to core.{Read,Apply}LogLevel* — used by
	// /traffic/verbose. Template loader exposes preset bundles so
	// /state/outbounds/resolved can render merged bodies.
	LoadState() (*state.State, error)
	UpdateState(create bool, mutate func(*state.State) error) error
	LoadTemplate() (*template.TemplateData, error)
	// TunOffRefusal — почему TUN на этом компьютере сейчас не выключить, теми же
	// словами, что в Конфигураторе; пусто — можно. RemoveTunLeftovers убирает
	// после выключения то, что ядро оставило под root; experimental — секция
	// конфига, с которой оно работало. Оба — только macOS.
	TunOffRefusal() string
	RemoveTunLeftovers(experimental json.RawMessage) error
	ApplyLogLevelAndReload(level string) error
	ReadCurrentLogLevel() (string, bool, error)
	// NotifyStateChanged — announce a successful state write made through
	// the API (SPEC 160 §E): publishes events.StateChanged with
	// Source = events.StateSourceDebugAPI so an open Configurator window of
	// the same target (constants.ConfigTargetLocal / ConfigTargetRemote +
	// machine id) can offer to reload. Called only after the save succeeded.
	NotifyStateChanged(target, machineID string)
	// NotifyProfileCopied — machineID's settings were replaced with another
	// machine's: the same event as the copy button, so an open Configurator
	// window does not merge the copied nodes into its own sources.
	NotifyProfileCopied(machineID string)

	// SendNotification — системное уведомление тем же путём, что у самого
	// лаунчера (macOS — свой путь с откатом на osascript, иначе Fyne).
	// Возвращает, каким путём ушло: "system" или "fyne".
	SendNotification(title, body string) string

	// EngineMode — как запускается ядро: "classic" (процесс лаунчера) или
	// "daemon" (служба).
	EngineMode() string
	// LocalTransport — транспорт групп и проверок ядра ЭТОГО компьютера, на
	// какую бы машину ни смотрело окно. Проверки (services.ConnectionTestSource,
	// services.URLViaOutboundSource) умеет только транспорт службы.
	LocalTransport() services.ProxyTransport
	// SwitchProxy — выбрать узел группы ядра этого компьютера, тем же путём,
	// что вкладка Servers.
	SwitchProxy(group, name string) error
	// CoreLogLines — последние max строк журнала ядра, старые первыми: из
	// буфера службы или из файла журнала.
	CoreLogLines(max int) ([]string, error)
}

// Server owns the endpoint table and, while the API is switched on, the
// listener, shutdown context, and auth config.
type Server struct {
	mu       sync.Mutex
	listener net.Listener
	httpSrv  *http.Server
	token    string
	facade   ControllerFacade

	// remote — remote-machines API group (SPEC 100). nil = group off (the
	// endpoints are not registered and don't show up in / or /help).
	remote *RemoteAPI
	// daemon — local lxd-daemon API group (SPEC 100). Non-nil only on
	// platforms where the daemon engine exists (darwin wiring).
	daemon DaemonFacade
	// ui — инспектор окон Fyne (стек overlay-ев, фокус, аварийная очистка).
	// nil = группа /debug/ui/* выключена; подключается из wiring через EnableUI.
	ui UIInspector
	// copies — копирование сервера и папки (state_copy_endpoints.go).
	copies func() StateCopies
	// edits — правки со ссылками и именами (state_container_endpoints.go).
	edits func() StateEdits
	// launcher — действия лаунчера и его общие настройки (launcher_endpoints.go).
	launcher LauncherActions
	// mixinBase — конфиг до миксинов (mixin_endpoints.go).
	mixinBase func(*state.State) ([]byte, error)
	// editCheck — проверка правки ядром до записи (state_core_check.go).
	editCheck EditCheck
	// warp — получение WARP (warp_endpoints.go).
	warp warpWork
	// ruleSets — поиск адреса в наборах правил (diagnostics_endpoints.go).
	ruleSets RuleSetFinder
	// coreChoice — выбор ядра этого компьютера (core_choice_endpoints.go).
	coreChoice *CoreChoiceAPI
	// chatEndpoints — управление AI-чатом (/aichat/*, SPEC 223). Держится
	// отдельно от остальных: слушатель их отдаёт, а Handler и HelpRoutes —
	// нет, потому что помощнице они не показываются и ей не исполняются.
	// Задаётся до Start.
	chatEndpoints []apiEndpoint

	// health — опросы машин, которые идут сейчас, см. machineHealth.
	health sharedHealth
}

// EnableRemote turns the /remote/* endpoint group on. Call before Start.
func (s *Server) EnableRemote(r *RemoteAPI) { s.remote = r }

// EnableDaemon turns the /daemon/* endpoint group on. Call before Start.
// Wiring passes the facade only on platforms with a daemon engine (darwin).
func (s *Server) EnableDaemon(d DaemonFacade) { s.daemon = d }

// capabilities reports which optional endpoint groups this build/session
// exposes — the manifest carries it so an agent knows up front whether
// /remote/* and /daemon/* exist here (SPEC 100 §5).
func (s *Server) capabilities() map[string]bool {
	return map[string]bool{
		"remote":   s.remote != nil,
		"daemon":   s.daemon != nil,
		"raw_grpc": s.remote != nil || s.daemon != nil,
		"ui":       s.ui != nil,
	}
}

// NewServer constructs a Server without a listener: Handler and HelpRoutes
// work, no port is open. Enable* go next, then (when the API is switched on)
// Listen and Start.
func NewServer(facade ControllerFacade) (*Server, error) {
	if facade == nil {
		return nil, errors.New("debugapi: nil facade")
	}
	return &Server{facade: facade}, nil
}

// New constructs a Server bound to 127.0.0.1:port: NewServer + Listen.
func New(facade ControllerFacade, port int, token string) (*Server, error) {
	s, err := NewServer(facade)
	if err != nil {
		return nil, err
	}
	if err := s.Listen(port, token); err != nil {
		return nil, err
	}
	return s, nil
}

// Listen binds the server to 127.0.0.1:port; Start then serves it.
// token must be non-empty; callers generate/persist it. After Stop the same
// server can Listen again, with another port or token.
func (s *Server) Listen(port int, token string) error {
	if strings.TrimSpace(token) == "" {
		return errors.New("debugapi: empty token")
	}
	if port <= 0 {
		port = DefaultPort
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return errors.New("debugapi: already listening")
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("debugapi: listen on %s: %w", addr, err)
	}
	s.listener = ln
	s.token = token
	// Handler намеренно НЕ собирается здесь: между Listen и Start wiring может
	// включить опциональные группы (EnableRemote/EnableDaemon, SPEC 100), а
	// таблица endpoints() снимается при сборке роутера.
	s.httpSrv = &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
	}
	return nil
}

// Start runs the HTTP server in a goroutine. Returns immediately. No-op
// without Listen.
func (s *Server) Start() {
	// Snapshot under the mutex: Stop() nils out s.httpSrv, and the Serve
	// goroutine must not race that write (nil deref would crash the app).
	s.mu.Lock()
	srv, ln := s.httpSrv, s.listener
	if srv != nil && srv.Handler == nil {
		srv.Handler = s.routes(s.token)
	}
	s.mu.Unlock()
	if srv == nil || ln == nil {
		return
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			debuglog.WarnLog("debugapi: Serve: %v", err)
		}
	}()
	debuglog.InfoLog("debugapi: listening on %s", ln.Addr())
}

// Stop gracefully shuts the listener down (5s deadline). The server itself
// stays usable: Handler keeps working, Listen opens the port again.
func (s *Server) Stop() {
	s.mu.Lock()
	srv, ln := s.httpSrv, s.listener
	s.httpSrv, s.listener = nil, nil
	s.mu.Unlock()
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	// Shutdown закрывает только слушатель, который уже обслуживался; без Start
	// порт остался бы занят. Повторное закрытие — ошибка без последствий.
	_ = ln.Close()
	debuglog.InfoLog("debugapi: stopped")
}

// GenerateToken returns a random URL-safe token suitable for Bearer auth.
// 32 bytes of entropy, base64-std-no-padding.
func GenerateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("debugapi: rand: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// endpoints is everything the listener serves: apiEndpoints plus the control of
// the AI chat, which only a human or a script may call.
func (s *Server) endpoints() []apiEndpoint {
	return append(s.apiEndpoints(), s.chatEndpoints...)
}

// apiEndpoints is the single source of truth for the debug-API surface (SPEC 078):
// routes() registers handlers from it, and GET / + GET /help document it. A path
// can't be documented without being wired, or wired without showing up in /help.
//
// "/" (the manifest) and "/help" are intentionally NOT in this list — they
// describe the list and would be self-referential; routes() wires them directly.
//
// One row is one method (SPEC 223): a class belongs to a call, and GET and
// DELETE of the same path differ in it. Rows of one path may share a handler.
func (s *Server) apiEndpoints() []apiEndpoint {
	eps := []apiEndpoint{
		{"GET", "/ping", ClassRead, false, "Liveness probe (no auth)", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		}},
		{"GET", "/version", ClassRead, true, "Launcher, core and API-spec versions", s.handleVersion},
		{"GET", "/state", ClassRead, true, "Core run state + active proxy/group", s.handleState},
		{"GET", "/proxies", ClassRead, true, "Proxy list with latencies", s.handleProxies},
		{"GET", "/debug/snapshot", ClassRead, true, "Diagnostic snapshot (state/config/template)", s.handleSnapshot},
		{"GET", "/debug/paths", ClassRead, true, "Data layout: program/data/logs dirs, core and template in use", s.handlePaths},
		{"POST", "/debug/notify", ClassChange, true, "Show a test system notification the way the launcher does: {\"title\"?, \"body\"?}", s.handleDebugNotify},
		{"GET", "/debug/goroutines", ClassRead, true, "Stack dump of all goroutines (text/plain, like SIGQUIT)", s.handleGoroutines},
		{"POST", "/action/update-subs", ClassChange, true, "Re-fetch subscriptions and rebuild config", s.handleUpdateSubs},
		{"POST", "/action/start", ClassChange, true, "Start the core (?wait=)", s.handleStart},
		{"POST", "/action/reconnect", ClassChange, true, "Restart the core (?wait=)", s.handleReconnect},
		{"POST", "/action/stop", ClassDangerous, true, "Stop the core and wait for it (?wait=)", s.handleStop},
		{"POST", "/action/ping-all", ClassRead, true, "Latency-test all proxies", s.handlePingAll},
		{"POST", "/action/rebuild-config", ClassChange, true, "Rebuild config.json from state", s.handleRebuildConfig},

		// SPEC 053/056/057/058: structured state read + targeted mutations.
		// There is a row for every verb the handler accepts, so an agent reading
		// /help sees the full picture.
		{"GET", "/state/full", ClassRead, true, "Full wizard state JSON", s.handleStateFull},
		{"GET", "/state/rules", ClassRead, true, "Routing rules", s.handleStateRules},
		{"PATCH", "/state/rules", ClassDangerous, true, "Replace the whole rule list, or append to it", s.handleStateRules},
		{"POST", "/state/rules", ClassChange, true, "Add one rule", s.handleStateRules},
		{"DELETE", "/state/rules", ClassDangerous, true, "Delete one rule (?num=|name=|ref=)", s.handleStateRules},
		{"GET", "/state/dns", ClassRead, true, "The dns section: servers, rules, final", s.handleStateDNS},
		{"PATCH", "/state/dns", ClassDangerous, true, "Replace the whole dns section (both servers and rules required)", s.handleStateDNS},
		{"POST", "/state/dns/servers", ClassChange, true, "Add a user DNS server", s.handleStateDNSServers},
		{"DELETE", "/state/dns/servers", ClassDangerous, true, "Delete a user DNS server (?tag=&target=)", s.handleStateDNSServers},
		{"GET", "/state/dns/rules", ClassRead, true, "DNS rules: the user's as text, all with their keys", s.handleStateDNSRules},
		{"PATCH", "/state/dns/rules", ClassDangerous, true, "Replace all USER dns rules (text)", s.handleStateDNSRules},
		{"POST", "/state/dns/rules", ClassChange, true, "Add one user DNS rule", s.handleStateDNSRules},
		{"DELETE", "/state/dns/rules", ClassDangerous, true, "Delete one user DNS rule (?key=|index=)", s.handleStateDNSRules},
		{"GET", "/state/servers", ClassRead, true, "List servers: root ones and folder members", s.handleStateServers},
		{"POST", "/state/servers", ClassChange, true, "Add servers from links, .conf, .ovpn, vpn://, JSON (detour optional)", s.handleStateServers},
		{"PATCH", "/state/servers", ClassChange, true, "Rename one server, set or clear detour or handshake_detour of one server (?tag=&folder=, {\"detour\":{…}|null})", s.handleStateServers},
		{"DELETE", "/state/servers", ClassDangerous, true, "Delete one server (?tag=&folder=)", s.handleStateServers},
		{"GET", "/state/folders", ClassRead, true, "List folders", s.handleStateFolders},
		{"POST", "/state/folders", ClassChange, true, "Create an empty folder", s.handleStateFolders},
		{"DELETE", "/state/folders", ClassDangerous, true, "Delete one folder (?folder=&with_nodes=1|keep_servers=1)", s.handleStateFolders},
		{"GET", "/state/outbounds/resolved", ClassRead, true, "Resolved outbound tags", s.handleStateOutboundsResolved},
		{"GET", "/state/log-level", ClassRead, true, "sing-box log.level", s.handleStateLogLevel},
		{"PATCH", "/state/log-level", ClassChange, true, "Set sing-box log.level (restarts core)", s.handleStateLogLevel},

		// bin/settings.json — launcher-level preferences (subscription UA, etc).
		{"GET", "/settings/user-agent", ClassRead, true, "Subscription User-Agent", s.handleSettingsUserAgent},
		{"PATCH", "/settings/user-agent", ClassChange, true, "Set subscription User-Agent", s.handleSettingsUserAgent},
		{"GET", "/settings/core", ClassRead, true, "Core of this computer: chosen version, installed, download in progress", s.handleSettingsCore},
		{"PATCH", "/settings/core", ClassDangerous, true, "Download and install a core for this computer (1.14 or 1.15)", s.handleSettingsCore},

		// SPEC 059: Traffic Profiler.
		{"GET", "/traffic/status", ClassRead, true, "Traffic profiler status", s.handleTrafficStatus},
		{"GET", "/traffic/live", ClassRead, true, "Live traffic counters", s.handleTrafficLive},
		{"GET", "/traffic/sessions", ClassRead, true, "Captured sessions", s.handleTrafficSessions},
		{"GET", "/traffic/sessions/", ClassRead, true, "Get a session by ID (path suffix)", s.handleTrafficSessionByID},
		{"DELETE", "/traffic/sessions/", ClassDangerous, true, "Delete a session by ID (path suffix)", s.handleTrafficSessionByID},
		{"GET", "/traffic/processes", ClassRead, true, "Per-process traffic", s.handleTrafficProcesses},
		{"POST", "/traffic/start", ClassChange, true, "Start traffic capture", s.handleTrafficStart},
		{"POST", "/traffic/stop", ClassChange, true, "Stop traffic capture", s.handleTrafficStop},
		{"POST", "/traffic/clear", ClassDangerous, true, "Clear captured traffic", s.handleTrafficClear},
		{"GET", "/traffic/verbose", ClassRead, true, "Verbose capture state", s.handleTrafficVerbose},
		{"POST", "/traffic/verbose", ClassChange, true, "Toggle verbose capture (restarts core)", s.handleTrafficVerbose},
	}
	// SPEC 223: одна запись состояния — включить, выключить, прочитать, удалить.
	eps = append(eps, s.stateItemEndpoints()...)
	// SPEC 127 W2.9: перенос настроек — паритет с кнопками «Экспорт…» /
	// «Импорт…» вкладки «Файлы». Группа не опциональна: она не зависит ни от
	// какой обвязки wiring, только от состояния, которое у сборки есть всегда.
	eps = append(eps, s.backupEndpoints()...)
	// SPEC 223: журналы, переключение выхода, проверки и сводка для помощницы.
	eps = append(eps, s.assistantEndpoints()...)
	eps = append(eps, s.diagnosticsEndpoints()...)
	eps = append(eps, s.snapshotEndpoints()...)
	eps = append(eps, s.launcherEndpoints()...)
	eps = append(eps, s.storageEndpoints()...)
	eps = append(eps, s.warpEndpoints()...)
	// SPEC 100: optional groups — registered (and therefore documented in
	// / and /help) only when the wiring enabled them.
	if s.remote != nil {
		eps = append(eps, s.remoteEndpoints()...)
		eps = append(eps, s.remoteStateItemEndpoints()...)
		// SPEC 223: проверки и сводка помощницы для другой машины.
		eps = append(eps, s.remoteAssistantEndpoints()...)
		eps = append(eps, s.remoteDiagnosticsEndpoints()...)
		eps = append(eps, s.remoteWarpEndpoints()...)
		eps = append(eps, s.remoteTaildropEndpoints()...)
	}
	if s.daemon != nil {
		eps = append(eps, s.daemonEndpoints()...)
		// SPEC 110: цепочки читаются из работающего ядра по gRPC, поэтому
		// группа висит на том же условии, что и /daemon/* — без демона
		// спрашивать нечего.
		eps = append(eps, s.chainEndpoints()...)
		// SPEC 164 ядра: impair на лету — тот же gRPC демона; только для
		// тестов, в UI его нет.
		eps = append(eps, s.impairEndpoints()...)
		// Замеры у своего ядра (URL-тест узла, пул, узел в ядре) — пара к
		// /remote/machines/{id}/… удалённой машины.
		eps = append(eps, s.daemonObserveEndpoints()...)
		eps = append(eps, s.taildropEndpoints()...)
	}
	// Инспектор окон Fyne — подключается из wiring (core), без него группы нет.
	if s.ui != nil {
		eps = append(eps, s.uiEndpoints()...)
	}
	if s.remote != nil || s.daemon != nil {
		eps = append(eps, apiEndpoint{"GET", "/grpc/methods", ClassRead, true,
			"Discovery: daemon.* gRPC methods for raw calls", s.handleGRPCMethods})
	}
	return eps
}

// routes wires the endpoints for the listener. auth middleware guards
// everything except /ping (which is still bound to 127.0.0.1 so it's not a real
// leak vector). The manifest (/) and /help discovery endpoints are auth-guarded
// too.
func (s *Server) routes(token string) http.Handler {
	var open, guarded []apiEndpoint
	eps := s.endpoints()
	for _, e := range eps {
		if e.Auth {
			guarded = append(guarded, e)
		} else {
			open = append(open, e)
		}
	}
	mux := http.NewServeMux()
	registerEndpoints(mux, open)
	protected := http.NewServeMux()
	registerEndpoints(protected, guarded)
	s.registerDiscovery(protected, eps)

	// SPEC 160 C: every write call leaves one line in the launcher log —
	// outside auth, so rejected writes are visible too.
	mux.Handle("/", logMutations(authMiddleware(token, protected)))
	return mux
}

// Handler serves the same endpoints inside the process (SPEC 223): no token
// check, no listener, no mutation log — the caller keeps its own record. It
// works whether the API is switched on or not. The /aichat/* group is absent.
// The table is taken at the call, so call it after Enable*.
func (s *Server) Handler() http.Handler {
	eps := s.apiEndpoints()
	mux := http.NewServeMux()
	registerEndpoints(mux, eps)
	s.registerDiscovery(mux, eps)
	return recoverPanics(mux)
}

// recoverPanics — a panic of a handler is a 500, as behind the listener:
// there net/http recovers it, and without this an in-process call would take
// the whole launcher down.
func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				debuglog.ErrorLog("debugapi: %s %s panicked: %v\n%s", r.Method, r.URL.Path, p, debug.Stack())
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": fmt.Sprintf("internal error: %v", p)})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// methodRoutes dispatches one path to the handlers of its rows. A method with
// no row goes to the first one: handlers answer 405 themselves.
type methodRoutes struct {
	byMethod map[string]http.HandlerFunc
	fallback http.HandlerFunc
}

func (m *methodRoutes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h, ok := m.byMethod[r.Method]; ok {
		h(w, r)
		return
	}
	m.fallback(w, r)
}

// registerEndpoints registers each path once (ServeMux panics on a repeat),
// however many method rows it has.
func registerEndpoints(mux *http.ServeMux, eps []apiEndpoint) {
	paths := map[string]*methodRoutes{}
	for _, e := range eps {
		m := paths[e.Path]
		if m == nil {
			m = &methodRoutes{byMethod: map[string]http.HandlerFunc{}, fallback: e.handler}
			paths[e.Path] = m
			mux.Handle(e.Path, m)
		}
		m.byMethod[e.Method] = withBodyParams(e)
	}
}

// registerDiscovery — SPEC 078 self-description of eps: "/" → manifest,
// "/help" → endpoint list. "/" is an exact-match catch-all (ServeMux routes any
// unknown path to "/"); the manifest handler distinguishes the real root from
// 404s.
func (s *Server) registerDiscovery(mux *http.ServeMux, eps []apiEndpoint) {
	mux.HandleFunc("/help", s.helpHandler(eps))
	mux.HandleFunc("/", s.manifestHandler(eps))
}

// manifestHandler serves the GET / self-description manifest (SPEC 078): API
// identity, versions, auth scheme, a version-pinned docs link, and the endpoint
// list. Because "/" is the ServeMux catch-all, any unknown path lands here too —
// those get a 404 with the same docs pointer so an agent isn't left guessing.
func (s *Server) manifestHandler(eps []apiEndpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		launcher := s.facade.GetLauncherVersion()
		if r.URL.Path != "/" {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": "unknown endpoint",
				"path":  r.URL.Path,
				"docs":  DocsURL(launcher),
				"hint":  "GET / for the manifest, GET /help for the endpoint list.",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"api":          APIDisplayName,
			"spec":         APISpec,
			"launcher":     launcher,
			"core":         s.facade.GetSingboxVersion(),
			"auth":         APIAuthScheme,
			"docs":         DocsURL(launcher),
			"hint":         APIHint,
			"capabilities": s.capabilities(),
			"endpoints":    endpointViews(eps),
		})
	}
}

// helpHandler serves GET /help — just the endpoint list, for an agent to
// discover the surface and take it from there; ?format=json — the full
// reference: classes, parameters and bodies (SPEC 223).
func (s *Server) helpHandler(eps []apiEndpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch format := r.URL.Query().Get("format"); format {
		case "":
			writeJSON(w, http.StatusOK, map[string]any{"endpoints": endpointViews(eps)})
		case "json":
			writeJSON(w, http.StatusOK, map[string]any{
				"api":       APIDisplayName,
				"spec":      APISpec,
				"launcher":  s.facade.GetLauncherVersion(),
				"classes":   classMeanings,
				"endpoints": helpRoutes(eps),
			})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": `format must be "json" or absent, got ` + strconv.Quote(format)})
		}
	}
}

// HelpRoutes is the full reference of what Handler serves, one entry per
// method. Without /aichat/*, like Handler.
func (s *Server) HelpRoutes() []HelpRoute {
	return helpRoutes(s.apiEndpoints())
}

// authMiddleware requires "Authorization: Bearer <token>" on every protected
// route. 401 with a JSON body, not HTML — this API is for machine callers.
// Comparison is constant-time so an attacker on the same host can't learn
// token bytes by timing the 401 response. On a real loopback interface this
// leak is theoretical, but ConstantTimeCompare costs nothing and removes the
// class of bug outright.
func authMiddleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(h, prefix) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		got := strings.TrimSpace(h[len(prefix):])
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"launcher": s.facade.GetLauncherVersion(),
		"singbox":  s.facade.GetSingboxVersion(),
		"api":      "debugapi/v1",
	})
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{
		"running":                s.facade.IsRunning(),
		"active_proxy":           s.activeProxy(),
		"selected_group":         s.facade.GetSelectedClashGroup(),
		"singbox_version":        s.facade.GetSingboxVersion(),
		"subs_last_updated_unix": unixOrNull(s.facade.GetLastUpdateSucceededAt()),
	}
	writeJSON(w, http.StatusOK, out)
}

// activeProxy — выбранный узел; "" — VPN выключен или список ещё не загружен.
func (s *Server) activeProxy() string {
	if !s.facade.IsRunning() {
		return ""
	}
	return s.facade.GetActiveProxyName()
}

func (s *Server) handleProxies(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.facade.GetProxiesList())
}

// SubscriptionsUpdate — the outcome of POST /action/update-subs.
type SubscriptionsUpdate struct {
	Refreshed int
	Failed    []SubscriptionFailure
}

// SubscriptionFailure — a subscription that was not refreshed: its nodes stayed
// as they were.
type SubscriptionFailure struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

func (s *Server) handleUpdateSubs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	res, err := s.facade.UpdateSubscriptions()
	if res.Failed == nil {
		res.Failed = []SubscriptionFailure{}
	}
	out := map[string]any{"refreshed": res.Refreshed, "failed": res.Failed}
	if err != nil {
		out["error"] = err.Error()
		writeJSON(w, http.StatusInternalServerError, out)
		return
	}
	out["ok"] = true
	writeJSON(w, http.StatusOK, out)
}

// handleRebuildConfig — POST /action/rebuild-config
//
// Дёргает RebuildConfigIfDirty в обход restart sing-box: пересобирает
// config.json из current state + outbounds cache + template, если
// CacheStale или ConfigStale взведён. Собран или пересобирать нечего —
// 200 `{"ok":true}`. Не собран или отвергнут ядром (на диске прежний
// config.json) — 500 `{"error":"…","config_rebuilt":false}`.
//
// Useful for scripts/agents которые хотят увидеть новый config.json на
// диске, не дёргая running sing-box. После rebuild маркеры дырти
// сбрасываются (как и в обычном pre-Start path), чтобы UI знал что
// state и config теперь согласованы.
func (s *Server) handleRebuildConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	if err := s.facade.RebuildConfigIfDirty(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "config_rebuilt": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePingAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	if err := s.facade.PingAllProxies(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Addr returns the literal "127.0.0.1:N" the server is bound to — useful
// for building a pastable example URL in the UI. Empty while not listening.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	// This is a localhost API consumed by curl/agents, never embedded in HTML.
	// Default HTML-escaping turns "<token>" into "<token>" and & into
	// & — valid JSON but ugly to read. Disable it so responses (e.g. the
	// manifest's auth scheme "Authorization: Bearer <token>") stay readable.
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func unixOrNull(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Unix()
}

// handleDebugNotify — POST /debug/notify: тестовое системное уведомление тем
// же путём, что у самого лаунчера. Нужен, чтобы проверить, доходят ли
// уведомления до центра уведомлений (на macOS — разрешение у приложения).
func (s *Server) handleDebugNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = "singbox-launcher"
	}
	if strings.TrimSpace(req.Body) == "" {
		req.Body = "Test notification from the debug API"
	}
	via := s.facade.SendNotification(req.Title, req.Body)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "via": via, "title": req.Title, "body": req.Body})
}

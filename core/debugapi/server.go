// Package debugapi exposes a small, localhost-only HTTP surface for tools
// (scripts, automation, other GUIs) to introspect and nudge the launcher.
// Modeled on LxBox's spec 031 Debug API but trimmed to the most essential
// endpoints. Single-entry state edits mirror the Configurator's add/delete
// buttons (servers, rules, DNS servers and rules — SPEC 160); subscriptions,
// folders, chains and Directions are not managed here.
//
// Safety posture:
//   - Bind strictly to 127.0.0.1. No 0.0.0.0 / no LAN. Users who want
//     remote access must adb-forward or ssh-tunnel.
//   - Off by default. User explicitly enables in Diagnostics tab. First
//     enable generates a random bearer token; it's shown in the UI with
//     a Copy button and persisted in bin/settings.json.
//   - All endpoints require "Authorization: Bearer <token>". No CORS.
//   - Action endpoints (state-mutating) are POST only.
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
	"strings"
	"sync"
	"time"

	"singbox-launcher/api"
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
	StopSingBox() error
	UpdateSubscriptions() error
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
	// LoadState reads state.json from canonical path; SaveState writes it
	// atomically (.tmp + Rename, fsync) — matches StateService semantics.
	// LogLevel helpers proxy to core.{Read,Apply}LogLevel* — used by
	// /traffic/verbose. Template loader exposes preset bundles so
	// /state/outbounds/resolved can render merged bodies.
	LoadState() (*state.State, error)
	SaveState(*state.State) error
	LoadTemplate() (*template.TemplateData, error)
	ApplyLogLevelAndReload(level string) error
	ReadCurrentLogLevel() (string, bool, error)
	// NotifyStateChanged — announce a successful state write made through
	// the API (SPEC 160 §E): publishes events.StateChanged with
	// Source = events.StateSourceDebugAPI so an open Configurator window of
	// the same target (constants.ConfigTargetLocal / ConfigTargetRemote +
	// machine id) can offer to reload. Called only after the save succeeded.
	NotifyStateChanged(target, machineID string)

	// SendNotification — системное уведомление тем же путём, что у самого
	// лаунчера (macOS — свой путь с откатом на osascript, иначе Fyne).
	// Возвращает, каким путём ушло: "system" или "fyne".
	SendNotification(title, body string) string
}

// Server owns the listener, shutdown context, and auth config.
type Server struct {
	mu       sync.Mutex
	listener net.Listener
	httpSrv  *http.Server
	token    string
	facade   ControllerFacade

	// stateMu serializes load-modify-save cycles of the PATCH /state/*
	// handlers; without it two concurrent PATCHes lose one side's edit.
	stateMu sync.Mutex
	// settingsMu — то же для PATCH /settings/* (bin/settings.json).
	settingsMu sync.Mutex

	// remote — remote-machines API group (SPEC 100). nil = group off (the
	// endpoints are not registered and don't show up in / or /help).
	remote *RemoteAPI
	// daemon — local lxd-daemon API group (SPEC 100). Non-nil only on
	// platforms where the daemon engine exists (darwin wiring).
	daemon DaemonFacade
	// ui — инспектор окон Fyne (стек overlay-ев, фокус, аварийная очистка).
	// nil = группа /debug/ui/* выключена; подключается из wiring через EnableUI.
	ui UIInspector

	// machineMu — per-machine mutexes for PATCH /remote/machines/{id}/state/*
	// load-modify-save cycles. Per machine, not global: two agents patching
	// two different machines must not queue behind each other.
	machineMuMu sync.Mutex
	machineMu   map[string]*sync.Mutex
}

// EnableRemote turns the /remote/* endpoint group on. Call before Start.
func (s *Server) EnableRemote(r *RemoteAPI) { s.remote = r }

// EnableDaemon turns the /daemon/* endpoint group on. Call before Start.
// Wiring passes the facade only on platforms with a daemon engine (darwin).
func (s *Server) EnableDaemon(d DaemonFacade) { s.daemon = d }

// machineMutex returns the per-machine state mutex, creating it lazily.
func (s *Server) machineMutex(id string) *sync.Mutex {
	// SPEC 164: общий с обходом авто-деплоя мьютекс, если wiring его дал.
	if s.remote != nil && s.remote.MachineStateLock != nil {
		return s.remote.MachineStateLock(id)
	}
	s.machineMuMu.Lock()
	defer s.machineMuMu.Unlock()
	if s.machineMu == nil {
		s.machineMu = map[string]*sync.Mutex{}
	}
	m, ok := s.machineMu[id]
	if !ok {
		m = &sync.Mutex{}
		s.machineMu[id] = m
	}
	return m
}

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

// New constructs a Server bound to 127.0.0.1:port.
// token must be non-empty; callers generate/persist it.
func New(facade ControllerFacade, port int, token string) (*Server, error) {
	if facade == nil {
		return nil, errors.New("debugapi: nil facade")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("debugapi: empty token")
	}
	if port <= 0 {
		port = DefaultPort
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("debugapi: listen on %s: %w", addr, err)
	}

	s := &Server{
		listener: ln,
		token:    token,
		facade:   facade,
	}
	// Handler намеренно НЕ собирается здесь: между New и Start wiring может
	// включить опциональные группы (EnableRemote/EnableDaemon, SPEC 100), а
	// таблица endpoints() снимается при сборке роутера.
	s.httpSrv = &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s, nil
}

// Start runs the HTTP server in a goroutine. Returns immediately.
func (s *Server) Start() {
	// Snapshot under the mutex: Stop() nils out s.httpSrv, and the Serve
	// goroutine must not race that write (nil deref would crash the app).
	s.mu.Lock()
	srv, ln := s.httpSrv, s.listener
	if srv != nil && srv.Handler == nil {
		srv.Handler = s.routes()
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

// Stop gracefully shuts the server down (5s deadline).
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.httpSrv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.httpSrv.Shutdown(ctx)
	s.httpSrv = nil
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

// endpoints is the single source of truth for the debug-API surface (SPEC 078):
// routes() registers handlers from it, and GET / + GET /help document it. A path
// can't be documented without being wired, or wired without showing up in /help.
//
// "/" (the manifest) and "/help" are intentionally NOT in this list — they
// describe the list and would be self-referential; routes() wires them directly.
func (s *Server) endpoints() []apiEndpoint {
	eps := []apiEndpoint{
		{"GET", "/ping", false, "Liveness probe (no auth)", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		}},
		{"GET", "/version", true, "Launcher, core and API-spec versions", s.handleVersion},
		{"GET", "/state", true, "Core run state + active proxy/group", s.handleState},
		{"GET", "/proxies", true, "Proxy list with latencies", s.handleProxies},
		{"GET", "/debug/snapshot", true, "Diagnostic snapshot (state/config/template)", s.handleSnapshot},
		{"GET", "/debug/paths", true, "Data layout: program/data/logs dirs, core and template in use", s.handlePaths},
		{"POST", "/debug/notify", true, "Show a test system notification the way the launcher does: {\"title\"?, \"body\"?}", s.handleDebugNotify},
		{"GET", "/debug/goroutines", true, "Stack dump of all goroutines (text/plain, like SIGQUIT)", s.handleGoroutines},
		{"POST", "/action/update-subs", true, "Re-fetch subscriptions and rebuild config", s.handleUpdateSubs},
		{"POST", "/action/start", true, "Start the core", s.handleStart},
		{"POST", "/action/stop", true, "Stop the core", s.handleStop},
		{"POST", "/action/ping-all", true, "Latency-test all proxies", s.handlePingAll},
		{"POST", "/action/rebuild-config", true, "Rebuild config.json from state", s.handleRebuildConfig},

		// SPEC 053/056/057/058: structured state read + targeted mutations.
		// Methods reflect every verb the handler accepts (GET read + PATCH write)
		// so an agent reading /help sees the full picture.
		{"GET", "/state/full", true, "Full wizard state JSON", s.handleStateFull},
		{"GET/PATCH/POST/DELETE", "/state/rules", true, "Get / replace|append rules; add one (POST) / delete one (?num=|name=|ref=)", s.handleStateRules},
		{"GET/PATCH", "/state/dns", true, "Get / replace whole dns_options (both servers and rules required)", s.handleStateDNS},
		{"POST/DELETE", "/state/dns/servers", true, "Add a user DNS server / delete one (?tag=)", s.handleStateDNSServers},
		{"GET/PATCH/POST/DELETE", "/state/dns/rules", true, "Get / replace USER dns rules (text); add one (POST) / delete one (?index=)", s.handleStateDNSRules},
		{"GET/POST/PATCH/DELETE", "/state/servers", true, "List servers / add from links, .conf, vpn://, JSON (detour optional) / set or clear detour of one (PATCH ?tag=&folder=, {\"detour\":{…}|null}) / delete one (?tag=&folder=)", s.handleStateServers},
		{"GET/POST/DELETE", "/state/folders", true, "List folders / create an empty one / delete one (?folder=&with_nodes=1)", s.handleStateFolders},
		{"GET", "/state/outbounds/resolved", true, "Resolved outbound tags", s.handleStateOutboundsResolved},
		{"GET/PATCH", "/state/log-level", true, "Get / set sing-box log.level (restarts core)", s.handleStateLogLevel},

		// bin/settings.json — launcher-level preferences (subscription UA, etc).
		{"GET/PATCH", "/settings/user-agent", true, "Get / set subscription User-Agent", s.handleSettingsUserAgent},

		// SPEC 059: Traffic Profiler.
		{"GET", "/traffic/status", true, "Traffic profiler status", s.handleTrafficStatus},
		{"GET", "/traffic/live", true, "Live traffic counters", s.handleTrafficLive},
		{"GET", "/traffic/sessions", true, "Captured sessions", s.handleTrafficSessions},
		{"GET/DELETE", "/traffic/sessions/", true, "Get / delete a session by ID (path suffix)", s.handleTrafficSessionByID},
		{"GET", "/traffic/processes", true, "Per-process traffic", s.handleTrafficProcesses},
		{"POST", "/traffic/start", true, "Start traffic capture", s.handleTrafficStart},
		{"POST", "/traffic/stop", true, "Stop traffic capture", s.handleTrafficStop},
		{"POST", "/traffic/clear", true, "Clear captured traffic", s.handleTrafficClear},
		{"GET/POST", "/traffic/verbose", true, "Get / toggle verbose capture", s.handleTrafficVerbose},
	}
	// SPEC 127 W2.9: перенос настроек — паритет с кнопками «Экспорт…» /
	// «Импорт…» вкладки «Файлы». Группа не опциональна: она не зависит ни от
	// какой обвязки wiring, только от состояния, которое у сборки есть всегда.
	eps = append(eps, s.backupEndpoints()...)
	// SPEC 100: optional groups — registered (and therefore documented in
	// / and /help) only when the wiring enabled them.
	if s.remote != nil {
		eps = append(eps, s.remoteEndpoints()...)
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
	}
	// Инспектор окон Fyne — подключается из wiring (core), без него группы нет.
	if s.ui != nil {
		eps = append(eps, s.uiEndpoints()...)
	}
	if s.remote != nil || s.daemon != nil {
		eps = append(eps, apiEndpoint{"GET", "/grpc/methods", true,
			"Discovery: daemon.* gRPC methods for raw calls", s.handleGRPCMethods})
	}
	return eps
}

// routes wires the endpoints. auth middleware guards everything except /ping
// (which is still bound to 127.0.0.1 so it's not a real leak vector). The
// manifest (/) and /help discovery endpoints are auth-guarded too.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	protected := http.NewServeMux()

	for _, e := range s.endpoints() {
		if e.Auth {
			protected.HandleFunc(e.Path, e.handler)
		} else {
			mux.HandleFunc(e.Path, e.handler)
		}
	}

	// SPEC 078: self-description. "/" → manifest, "/help" → endpoint list.
	// "/" is an exact-match catch-all in protected (ServeMux routes any unknown
	// path to "/"); handleManifest distinguishes the real root from 404s.
	protected.HandleFunc("/help", s.handleHelp)
	protected.HandleFunc("/", s.handleManifest)

	// SPEC 160 C: every write call leaves one line in the launcher log —
	// outside auth, so rejected writes are visible too.
	mux.Handle("/", logMutations(s.authMiddleware(protected)))
	return mux
}

// handleManifest serves the GET / self-description manifest (SPEC 078): API
// identity, versions, auth scheme, a version-pinned docs link, and the endpoint
// list. Because "/" is the ServeMux catch-all, any unknown path lands here too —
// those get a 404 with the same docs pointer so an agent isn't left guessing.
func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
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
		"endpoints":    endpointViews(s.endpoints()),
	})
}

// handleHelp serves GET /help — just the endpoint list, for an agent to
// discover the surface and take it from there.
func (s *Server) handleHelp(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"endpoints": endpointViews(s.endpoints()),
	})
}

// authMiddleware requires "Authorization: Bearer <token>" on every protected
// route. 401 with a JSON body, not HTML — this API is for machine callers.
// Comparison is constant-time so an attacker on the same host can't learn
// token bytes by timing the 401 response. On a real loopback interface this
// leak is theoretical, but ConstantTimeCompare costs nothing and removes the
// class of bug outright.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(h, prefix) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		got := strings.TrimSpace(h[len(prefix):])
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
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
		"active_proxy":           s.facade.GetActiveProxyName(),
		"selected_group":         s.facade.GetSelectedClashGroup(),
		"singbox_version":        s.facade.GetSingboxVersion(),
		"subs_last_updated_unix": unixOrNull(s.facade.GetLastUpdateSucceededAt()),
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleProxies(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.facade.GetProxiesList())
}

func (s *Server) handleUpdateSubs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	if err := s.facade.UpdateSubscriptions(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	if err := s.facade.StartSingBox(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	if err := s.facade.StopSingBox(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Addr returns the literal "127.0.0.1:N" the server is bound to — useful
// for building a pastable example URL in the UI.
func (s *Server) Addr() string {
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

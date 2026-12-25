// File remote_assistant_endpoints.go — команды AI-помощницы для другой машины
// (SPEC 223, REMOTE_PARITY.md): то же, что у этого компьютера. Обработчики
// общие, отличается только ядро, к которому идёт вызов.
package debugapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	daemonpb "singbox-launcher/internal/daemonpb"
)

// remoteAssistantEndpoints — таблица группы.
func (s *Server) remoteAssistantEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"POST", "/remote/machines/{id}/assistant/check-url", ClassRead, true, "Does an address open from the machine: {\"url\", \"outbound\"?}", s.handleRemoteCheckURL},
		{"POST", "/remote/machines/{id}/assistant/check-exit", ClassRead, true, "Address and country an exit of the machine really has: {\"outbound\"}", s.handleRemoteCheckExit},
		{"GET", "/remote/machines/{id}/assistant/overview", ClassRead, true, "Summary of the machine: reachable, core, exits, counts", s.handleRemoteAssistantOverview},

		{"GET", "/remote/machines/{id}/state/log-level", ClassRead, true, "Machine: log.level saved in its profile", s.handleRemoteStateLogLevel},
		{"PATCH", "/remote/machines/{id}/state/log-level", ClassDangerous, true, "Machine: save log.level in its profile", s.handleRemoteStateLogLevel},
		{"POST", "/remote/machines/{id}/action/ping-all", ClassRead, true, "Latency-test every node of a group on the machine: {\"group\"?}", s.handleRemotePingAll},
		{"GET", "/remote/machines/{id}/outbounds/{node}/config", ClassRead, true, "One node as the machine's core runs it: original, effective, changes", s.onMachineCore(s.outboundConfigOn)},
		{"GET", "/remote/machines/{id}/chains", ClassRead, true, "Chain runtime state on the machine (positions, resolved node, clones)", s.onMachineCore(s.chainsOn)},
		{"POST", "/remote/machines/{id}/chains/{tag}/probe", ClassRead, true, "Layer-by-layer latency probe of one chain, measured on the machine", s.onMachineCore(s.chainProbeOn)},
		{"GET", "/remote/machines/{id}/impair/{outbound}", ClassRead, true, "Status of an impair test outbound of the machine", s.onMachineCore(s.impairStatusOn)},
		{"POST", "/remote/machines/{id}/impair/{outbound}/set", ClassDangerous, true, "Apply one schedule entry to an impair outbound of the machine now", s.onMachineCore(s.impairSetOn)},
		{"POST", "/remote/machines/{id}/impair/{outbound}/schedule", ClassDangerous, true, "Replace the schedule of an impair outbound of the machine", s.onMachineCore(s.impairScheduleOn)},
	}
}

// machineAnswerTimeout — сколько ждать ответа машины до проверки.
const machineAnswerTimeout = 15 * time.Second

// sharedHealth — опрос машины, один на всех, кто спросил, пока он идёт: AI-чат
// проверяет несколько выходов машины разом, а каждый опрос — новое соединение
// с ней и два запроса.
type sharedHealth struct {
	mu      sync.Mutex
	running map[string]*healthCall
}

type healthCall struct {
	done chan struct{}
	h    services.RemoteHealth
}

func (s *Server) machineHealth(id string) services.RemoteHealth {
	s.health.mu.Lock()
	call := s.health.running[id]
	if call != nil {
		s.health.mu.Unlock()
		<-call.done
		return call.h
	}
	call = &healthCall{done: make(chan struct{}), h: services.RemoteHealth{Err: "the check of the machine failed"}}
	if s.health.running == nil {
		s.health.running = map[string]*healthCall{}
	}
	s.health.running[id] = call
	s.health.mu.Unlock()
	defer func() {
		s.health.mu.Lock()
		delete(s.health.running, id)
		s.health.mu.Unlock()
		close(call.done)
	}()
	call.h = s.remote.Registry.HealthWithin(id, machineAnswerTimeout)
	return call.h
}

const machineCoreOffText = "The core of this machine is not running. Start it with POST /remote/machines/{id}/core/start, then repeat the check."

// machineCore — ядро машины для проверки. Доступность выясняется заранее:
// иначе обрыв связи с машиной выглядел бы как «сайт не открывается».
func (s *Server) machineCore(w http.ResponseWriter, id string) coreResolver {
	return func() (checkedCore, bool) {
		h := s.machineHealth(id)
		if !h.Reachable {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "machine is unreachable: " + h.Err})
			return checkedCore{}, false
		}
		t, ok := s.remoteTransport(w, id)
		if !ok {
			return checkedCore{}, false
		}
		text := strings.Replace(machineCoreOffText, "{id}", id, 1)
		return checkedCore{
			transport: t, running: h.CoreStatus == coreStatusStarted,
			offText: text, offAdvice: text, name: "machine " + id,
		}, true
	}
}

// coreStatusStarted — ядро машины работает (idle | started | fatal).
const coreStatusStarted = "started"

func (s *Server) handleRemoteCheckURL(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.remoteMachineID(w, r); ok {
		s.checkURLOn(w, r, s.machineCore(w, id))
	}
}

func (s *Server) handleRemoteCheckExit(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.remoteMachineID(w, r); ok {
		s.checkExitOn(w, r, s.machineCore(w, id))
	}
}

// onMachineCore — команда ядра, отнесённая к машине из пути.
func (s *Server) onMachineCore(run func(http.ResponseWriter, *http.Request, coreClientOpener)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if id, ok := s.remoteMachineID(w, r); ok {
			run(w, r, s.machineCoreClient(id))
		}
	}
}

func (s *Server) machineCoreClient(id string) coreClientOpener {
	return func(w http.ResponseWriter, _ *http.Request) (daemonpb.StartedServiceClient, func(), bool) {
		t, ok := s.remoteTransport(w, id)
		if !ok {
			return nil, nil, false
		}
		conn, err := t.GRPCConn()
		if err != nil {
			writeRemoteError(w, err)
			return nil, nil, false
		}
		// Соединением владеет транспорт машины, закрывать его нельзя.
		return daemonpb.NewStartedServiceClient(conn), func() {}, true
	}
}

// handleRemoteAssistantOverview — GET …/assistant/overview: поля локальной
// сводки и reachable. Машина не ответила — это тоже ответ: настройки лежат у
// лаунчера, не известно только то, что знает её ядро.
func (s *Server) handleRemoteAssistantOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	d, _, err := s.remote.Registry.Get(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h := s.machineHealth(id)
	status := "unknown"
	switch {
	case h.CoreStatus == coreStatusStarted:
		status = "started"
	case h.Reachable:
		status = "stopped"
	}
	out := map[string]any{
		"machine":        map[string]any{"id": d.ID, "name": d.Name},
		"reachable":      h.Reachable,
		"error":          h.Err,
		"last_error":     h.LastError,
		"launcher":       s.facade.GetLauncherVersion(),
		"core":           h.Version,
		"engine":         "daemon",
		"vpn_status":     status,
		"selected_group": "",
		"active_proxy":   "",
	}
	overviewBuild(out, id)

	var lookup groupLookup
	if status == "started" {
		t, ok := s.remoteTransport(w, id)
		if !ok {
			return
		}
		// Список групп и их состав — два запроса, и друг друга они не ждут.
		snapshot := make(chan groupLookup, 1)
		go func() { snapshot <- services.GroupLookup(t) }()
		groups, err := t.Groups()
		if err != nil {
			out["error"] = err.Error()
		} else {
			lookup = <-snapshot
			if len(groups) > 0 {
				out["selected_group"] = groups[0]
				if _, selected, err := lookup(groups[0]); err == nil {
					out["active_proxy"] = selected
				}
			}
		}
	}

	acc := s.machineStateAccess(id)
	st, err := acc.load()
	known := err == nil
	if err != nil {
		// Ядро машины может работать на конфиге, собранном не здесь.
		out["state_error"] = err.Error()
		if errors.Is(err, state.ErrNotFound) {
			out["state_error"] = "this launcher has no profile of the machine yet"
		}
		st = state.New()
		target := d.Target()
		st.Target, st.TargetPlatform, st.TargetArch = constants.ConfigTargetRemote, target.GOOS, target.GOARCH
	}
	out["subs_last_updated_unix"] = unixOrNull(lastSubscriptionSuccess(st))
	if !h.Reachable {
		out["last_error"] = nil
	}
	s.overviewState(out, acc, st, known, lookup)
	writeJSON(w, http.StatusOK, out)
}

// lastSubscriptionSuccess — последнее удачное обновление среди подписок.
func lastSubscriptionSuccess(st *state.State) time.Time {
	var last time.Time
	for _, src := range st.GetSubscriptionSources() {
		if src.UpdateStatus == nil {
			continue
		}
		if at, err := time.Parse(time.RFC3339, src.UpdateStatus.LastSuccessAt); err == nil && at.After(last) {
			last = at
		}
	}
	return last
}

// handleRemoteStateLogLevel — GET/PATCH …/state/log-level: уровень из профиля.
// PATCH, как любая правка машины, меняет только профиль: до ядра уровень
// доходит со сборкой и деплоем.
func (s *Server) handleRemoteStateLogLevel(w http.ResponseWriter, r *http.Request) {
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	acc := s.machineStateAccess(id)
	switch r.Method {
	case http.MethodGet:
	case http.MethodPatch:
		level, ok := readLogLevel(w, r)
		if !ok || !guardStateSchema(w, acc) {
			return
		}
		if s.editState(w, acc, func(st *state.State) error {
			setStateVar(st, logLevelVar, level)
			return nil
		}) {
			out := map[string]any{"level": level}
			s.finishStateEdit(acc, out)
			writeJSON(w, http.StatusOK, out)
		}
		return
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET or PATCH required"})
		return
	}
	st, err := acc.load()
	if err != nil {
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
		return
	}
	for _, v := range st.Vars {
		if v.Name == logLevelVar {
			writeLogLevel(w, strings.TrimSpace(v.Value), true)
			return
		}
	}
	writeLogLevel(w, "", false)
}

func setStateVar(st *state.State, name, value string) {
	for i := range st.Vars {
		if st.Vars[i].Name == name {
			st.Vars[i].Value = value
			return
		}
	}
	st.Vars = append(st.Vars, state.SettingVar{Name: name, Value: value})
}

// machinePingBudget — срок замера всей группы: чат ждёт вызов пять минут, а
// группа на тысячи узлов в них может не уложиться.
const machinePingBudget = 4 * time.Minute

type machinePingResult struct {
	Name    string `json:"name"`
	DelayMs int64  `json:"delay_ms"`
	Error   string `json:"error,omitempty"`
}

// handleRemotePingAll — POST …/action/ping-all {group?}: замер каждого узла
// группы на стороне машины, столько разом, сколько у кнопки на вкладке Servers.
// Итоги — в ответе: своего списка задержек машины у Debug API нет.
func (s *Server) handleRemotePingAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	var req struct {
		Group string `json:"group"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
	}
	core, ok := s.machineCore(w, id)()
	if !ok {
		return
	}
	if !core.running {
		writeJSON(w, http.StatusConflict, map[string]any{"error": core.offText})
		return
	}
	t, ok := s.remoteTransport(w, id)
	if !ok {
		return
	}
	groups, err := t.Groups()
	if err != nil {
		writeRemoteError(w, err)
		return
	}
	group := strings.TrimSpace(req.Group)
	if group == "" && len(groups) > 0 {
		group = groups[0]
	}
	if group == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "the core of the machine has no groups"})
		return
	}
	members, _, err := t.GroupProxies(group)
	if _, isRPC := status.FromError(err); err != nil && !isRPC {
		// Ядро ответило, но такой группы у него нет.
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	if err != nil {
		writeRemoteError(w, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), machinePingBudget)
	defer cancel()
	results := make([]machinePingResult, len(members))
	measured := make([]bool, len(members))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var lostMu sync.Mutex
	var lost error
	workers := api.GetPingTestAllConcurrency()
	if workers > len(members) {
		workers = len(members)
	}
	for n := 0; n < workers; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				res := machinePingResult{Name: members[i].Name}
				delay, err := t.Delay(members[i].Name)
				if err != nil {
					res.Error = err.Error()
					if st, isRPC := status.FromError(err); isRPC && st.Code() == codes.Unavailable {
						// Пропала сама машина: остальные узлы ответят тем же.
						lostMu.Lock()
						lost = err
						lostMu.Unlock()
						cancel()
						continue
					}
				} else {
					res.DelayMs = delay
				}
				results[i], measured[i] = res, true
			}
		}()
	}
feed:
	for i := range members {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if lost != nil {
		writeRemoteError(w, lost)
		return
	}
	out := make([]machinePingResult, 0, len(members))
	failed := 0
	for i, done := range measured {
		if !done {
			continue
		}
		out = append(out, results[i])
		if results[i].Error != "" {
			failed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "group": group, "results": out,
		"failed": failed, "not_measured": len(members) - len(out),
	})
}

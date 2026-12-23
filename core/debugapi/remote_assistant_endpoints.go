// File remote_assistant_endpoints.go — команды AI-помощницы для другой машины
// (SPEC 223, REMOTE_PARITY.md): то же, что у этого компьютера. Обработчики
// общие, отличается только ядро, к которому идёт вызов.
package debugapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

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

const machineCoreOffText = "The core of this machine is not running. Start it with POST /remote/machines/{id}/core/start, then repeat the check."

// machineCore — ядро машины для проверки. Доступность выясняется заранее:
// иначе обрыв связи с машиной выглядел бы как «сайт не открывается».
func (s *Server) machineCore(w http.ResponseWriter, id string) coreResolver {
	return func() (checkedCore, bool) {
		h := s.remote.Registry.HealthWithin(id, machineAnswerTimeout)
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
	h := s.remote.Registry.HealthWithin(id, machineAnswerTimeout)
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
		// Отчёт сборки у лаунчера один на процесс, чей он — не записано: выдать
		// его за отчёт машины нельзя.
		"build_checked": false,
		"build_errors":  []overviewBuildError{},
	}

	var lookup groupLookup
	if status == "started" {
		t, ok := s.remoteTransport(w, id)
		if !ok {
			return
		}
		groups, err := t.Groups()
		if err != nil {
			out["error"] = err.Error()
		} else {
			lookup = services.GroupLookup(t)
			if len(groups) > 0 {
				out["selected_group"] = groups[0]
				if _, selected, err := lookup(groups[0]); err == nil {
					out["active_proxy"] = selected
				}
			}
		}
	}

	st, err := s.machineStateAccess(id).load()
	if err != nil {
		// Без пометки нули в counts читались бы как «на машине пусто», хотя её
		// ядро может работать на конфиге, собранном не здесь.
		out["state_error"] = err.Error()
		if errors.Is(err, state.ErrNotFound) {
			out["state_error"] = "this launcher has no profile of the machine yet"
		}
		st = state.New()
		target := d.Target()
		st.Target, st.TargetPlatform, st.TargetArch = constants.ConfigTargetRemote, target.GOOS, target.GOARCH
	}
	out["subs_last_updated_unix"] = unixOrNull(lastSubscriptionSuccess(st))
	s.overviewState(out, st, lookup)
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

// handleRemoteStateLogLevel — GET …/state/log-level: уровень из профиля. Менять
// его отсюда нечем: у машины это правка профиля, сборка и деплой.
func (s *Server) handleRemoteStateLogLevel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	st, err := s.machineStateAccess(id).load()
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

// File core_wait.go — /action/start, /action/reconnect, /action/stop: параметр
// wait и ответы по образцу L×Box.
package debugapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"
)

const (
	maxCoreWaitSeconds = 60
	// coreStopSeconds — сколько ждёт остановка без wait.
	coreStopSeconds = 10
)

var errCoreWait = errors.New("\"wait\" must be a whole number of seconds, 1..60")

// coreWait — срок из параметра wait; 0 — параметра нет.
func coreWait(r *http.Request) (time.Duration, error) {
	raw := r.URL.Query().Get("wait")
	if raw == "" && !r.URL.Query().Has("wait") {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxCoreWaitSeconds {
		return 0, errCoreWait
	}
	return time.Duration(n) * time.Second, nil
}

// coreCommand — общее начало команд: метод и wait; false — ответ записан.
func coreCommand(w http.ResponseWriter, r *http.Request) (time.Duration, bool) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return 0, false
	}
	wait, err := coreWait(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return 0, false
	}
	return wait, true
}

// writeCoreTimeout — 504: ядро не пришло в нужное состояние.
func (s *Server) writeCoreTimeout(w http.ResponseWriter, code string, err error, began time.Time) {
	writeJSON(w, http.StatusGatewayTimeout, map[string]any{
		"error": map[string]any{"code": code, "message": err.Error()},
		"state": s.facade.CoreState(), "reason": err.Error(), "waited_ms": time.Since(began).Milliseconds(),
	})
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	wait, ok := coreCommand(w, r)
	if !ok {
		return
	}
	began := time.Now()
	out := map[string]any{"ok": true, "already_running": false}
	switch s.facade.CoreState() {
	case "connected":
		out["already_running"] = true
	case "connecting":
		out["already_connecting"] = true
	}
	switch {
	case wait > 0:
		if err := s.facade.StartCoreWait(wait); err != nil {
			s.writeCoreTimeout(w, "not_connected", err, began)
			return
		}
		out["connected"], out["waited_ms"] = true, time.Since(began).Milliseconds()
	case out["already_running"] == true || out["already_connecting"] != nil:
	default:
		if err := s.facade.StartSingBox(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReconnect(w http.ResponseWriter, r *http.Request) {
	wait, ok := coreCommand(w, r)
	if !ok {
		return
	}
	began := time.Now()
	err := s.facade.ReconnectCore(wait)
	switch {
	case err != nil && wait > 0:
		s.writeCoreTimeout(w, "not_connected", err, began)
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	case wait > 0:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "connected": true, "waited_ms": time.Since(began).Milliseconds()})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	wait, ok := coreCommand(w, r)
	if !ok {
		return
	}
	if wait == 0 {
		wait = coreStopSeconds * time.Second
	}
	began := time.Now()
	already, err := s.facade.StopCore(wait)
	if err != nil {
		s.writeCoreTimeout(w, "not_stopped", err, began)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "already_stopped": already, "waited_ms": time.Since(began).Milliseconds()})
}

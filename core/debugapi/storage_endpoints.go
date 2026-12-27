// File storage_endpoints.go — /settings/storage: где лежат данные лаунчера и
// переносимый режим, раздел Storage вкладки Settings.
package debugapi

import (
	"encoding/json"
	"net/http"

	"singbox-launcher/core/stateedit"
)

// Storage — раскладка данных. Reason — почему режим сейчас не сменить; MoveTo —
// куда переедут данные при смене.
type Storage struct {
	Portable  bool   `json:"portable"`
	CanChange bool   `json:"can_change"`
	Reason    string `json:"reason,omitempty"`
	Data      string `json:"data"`
	MoveTo    string `json:"move_to,omitempty"`
	// Leftover — что осталось от прошлого переезда на старом месте.
	Leftover string `json:"leftover,omitempty"`
	// LastError — почему не удалась последняя смена, о которой попросили здесь.
	LastError string `json:"last_error,omitempty"`
}

func (s *Server) storageEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/settings/storage", ClassRead, true, "Where the data of the launcher is, portable mode", s.storageGet},
		{"PATCH", "/settings/storage", ClassDangerous, true, "Switch portable mode: the data moves, the launcher restarts", s.storagePatch},
	}
}

func (s *Server) storageGet(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	if s.launcher.Storage == nil {
		writeNoAction(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"storage": s.launcher.Storage()})
}

// storagePatch отвечает до переезда: после него лаунчер перезапускается, и
// ответ уже некому отдать. Неудача видна в GET (last_error).
func (s *Server) storagePatch(w http.ResponseWriter, r *http.Request) {
	const field = "portable"
	fields, ok := readFields(w, r, http.MethodPatch, field)
	if !ok {
		return
	}
	var on *bool
	if err := json.Unmarshal(fields[field], &on); err != nil || on == nil {
		writeStateEditError(w, &stateedit.FieldError{Field: field, Msg: "portable must be true or false"})
		return
	}
	if s.launcher.Storage == nil || s.launcher.SwitchPortable == nil {
		writeNoAction(w)
		return
	}
	now := s.launcher.Storage()
	if now.Portable == *on {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "changed": false, "restarting": false, "storage": now})
		return
	}
	if !now.CanChange {
		writeJSON(w, http.StatusConflict, map[string]any{"error": now.Reason + ". Nothing was changed", "storage": now})
		return
	}
	s.launcher.SwitchPortable(*on)
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "changed": true, "restarting": true, "from": now.Data, "to": now.MoveTo})
}

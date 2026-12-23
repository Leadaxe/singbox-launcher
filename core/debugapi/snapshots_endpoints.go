// File snapshots_endpoints.go — /snapshots/*: настройки этого компьютера под
// именем и возврат к ним (SPEC 223), по образцу L×Box. Снимки ai_step и
// ai_start ведёт AI-чат: их видно и можно вернуть, создать и удалить нельзя.
package debugapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/state"
)

// ErrSnapshotNotFound — снимка с таким именем нет.
var ErrSnapshotNotFound = errors.New("no such snapshot")

// SnapshotInfo — снимок в списке.
type SnapshotInfo struct {
	Name    string    `json:"name"`
	SavedAt time.Time `json:"saved_at"`
	// ExpiresAt — когда лаунчер уберёт его сам.
	ExpiresAt time.Time `json:"expires_at"`
	VPNUp     bool      `json:"vpn_up"`
	SizeBytes int64     `json:"size_bytes"`
}

func (s *Server) snapshotEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/snapshots", ClassRead, true, "Snapshots of the settings", s.handleSnapshots},
		{"POST", "/snapshots", ClassChange, true, "Take a snapshot of the settings: {\"name\"}", s.handleSnapshots},
		{"POST", "/snapshots/{snapshot}/restore", ClassDangerous, true, "Put the settings back as in the snapshot", s.handleSnapshotRestore},
		{"DELETE", "/snapshots/{snapshot}", ClassDangerous, true, "Delete a snapshot", s.handleSnapshotDelete},
	}
}

func ownedByChat(name string) bool {
	return name == aichat.SnapshotStep || name == aichat.SnapshotStart
}

func (s *Server) listSnapshots(w http.ResponseWriter, status int) {
	list, err := s.facade.Snapshots()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, status, map[string]any{"snapshots": list})
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listSnapshots(w, http.StatusOK)
		return
	case http.MethodPost:
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET or POST required"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	name := strings.TrimSpace(req.Name)
	if err := state.ValidateStateID(name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid snapshot name: up to 50 characters, A-Z, a-z, 0-9, - and _"})
		return
	}
	if ownedByChat(name) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "snapshot \"" + name + "\" belongs to the AI chat"})
		return
	}
	list, err := s.facade.Snapshots()
	if err == nil {
		for _, x := range list {
			if x.Name == name {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "snapshot \"" + name + "\" already exists"})
				return
			}
		}
		err = s.facade.TakeSnapshot(name)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.listSnapshots(w, http.StatusCreated)
}

func (s *Server) handleSnapshotRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	name := pathParam(r, "snapshot")
	vpnUp, note, err := s.facade.RestoreSnapshot(name)
	if err != nil {
		writeSnapshotError(w, err)
		return
	}
	out := map[string]any{"ok": true, "restored": name, "vpn_up": vpnUp}
	if note != "" {
		out["vpn_error"] = note
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSnapshotDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "DELETE required"})
		return
	}
	name := pathParam(r, "snapshot")
	if ownedByChat(name) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "snapshot \"" + name + "\" belongs to the AI chat"})
		return
	}
	if err := s.facade.DeleteSnapshot(name); err != nil {
		writeSnapshotError(w, err)
		return
	}
	s.listSnapshots(w, http.StatusOK)
}

func writeSnapshotError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, ErrSnapshotNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

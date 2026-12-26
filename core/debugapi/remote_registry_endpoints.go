// File remote_registry_endpoints.go — список машин целиком: порядок и перенос из
// другой папки данных; платформа машины в её сохранённых настройках.
package debugapi

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
)

// setProfilePlatform пишет платформу в профиль машины: сборка берёт её оттуда и
// лишь без профиля — из списка машин.
func (s *Server) setProfilePlatform(id string, goos, goarch *string) error {
	err := s.machineStateAccess(id).update(false, func(st *state.State) error {
		if st.Target != constants.ConfigTargetRemote {
			return state.ErrUnchanged // платформы в профиле нет: действует список
		}
		next := *st
		if goos != nil {
			next.TargetPlatform = strings.TrimSpace(*goos)
		}
		if goarch != nil {
			next.TargetArch = strings.TrimSpace(*goarch)
		}
		if next.TargetPlatform == st.TargetPlatform && next.TargetArch == st.TargetArch {
			return state.ErrUnchanged
		}
		st.TargetPlatform, st.TargetArch = next.TargetPlatform, next.TargetArch
		return nil
	})
	if errors.Is(err, state.ErrNotFound) {
		return nil // машину ещё не настраивали
	}
	return err
}

// writeMachines отвечает списком машин.
func (s *Server) writeMachines(w http.ResponseWriter, out map[string]any) {
	list, err := s.remote.Registry.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	views := make([]machineView, 0, len(list))
	for _, d := range list {
		views = append(views, machineViewOf(d))
	}
	out["ok"], out["machines"] = true, views
	writeJSON(w, http.StatusOK, out)
}

// handleRemoteReorder — POST {"order":[id, …]}; пустой список — порядок
// добавления.
func (s *Server) handleRemoteReorder(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Order []string `json:"order"`
	}
	if err := decodeJSONBody(r, &req); err != nil || req.Order == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": `body must be {"order": ["<id>", …]}; an empty list — the order they were added in`})
		return
	}
	list, err := s.remote.Registry.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	left := map[string]bool{}
	for _, d := range list {
		left[d.ID] = true
	}
	for _, id := range req.Order {
		if !left[id] {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "order must contain the ids of all the machines, each exactly once: check " + id, "field": "order"})
			return
		}
		delete(left, id)
	}
	if len(left) > 0 && len(req.Order) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "order must contain the ids of all the machines, each exactly once: some are missing", "field": "order"})
		return
	}
	if err := s.remote.Registry.SetOrder(req.Order); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.writeMachines(w, map[string]any{})
}

// handleRemoteImport — POST {"path": "…/remote-daemons.json"}: файл этого
// компьютера, ключи машин лежат рядом с ним.
func (s *Server) handleRemoteImport(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	err := decodeJSONBody(r, &req)
	if err != nil || !filepath.IsAbs(strings.TrimSpace(req.Path)) {
		text := "path must be the full path of remote-daemons.json of the other copy (its data folder, bin)"
		if err != nil {
			text = "invalid body: " + err.Error()
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": text})
		return
	}
	added, err := s.remote.Registry.ImportFrom(strings.TrimSpace(req.Path))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "field": "path"})
		return
	}
	s.writeMachines(w, map[string]any{"added": added})
}

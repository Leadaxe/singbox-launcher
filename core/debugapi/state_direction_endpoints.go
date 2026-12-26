// File state_direction_endpoints.go — создать и изменить Направление: POST и PATCH
// /state/directions. Смысл — core/stateedit (direction_edit.go), общий с окном.
package debugapi

import (
	"fmt"
	"net/http"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// readDirectionFields — присланные поля; незнакомое поле, и внутри auto, — 400,
// ответ уже написан.
func readDirectionFields(w http.ResponseWriter, r *http.Request, method string, allowed []string) (stateedit.Fields, bool) {
	fields, ok := readFieldsWith(w, r, method, method == http.MethodPost, stateedit.DirectionReadFields, allowed)
	if !ok {
		return nil, false
	}
	if err := stateedit.CheckAutoFields(fields); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return nil, false
	}
	return fields, true
}

func (s *Server) directionAdd(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	fields, ok := readDirectionFields(w, r, http.MethodPost, stateedit.DirectionAddFields)
	if !ok {
		return
	}
	s.changeGroup(w, s.coreChecked(acc, onlyField(fields)), func(st *state.State) (change, error) {
		view, body, err := stateedit.AddDirection(st, s.editTemplate(), fields)
		if err != nil {
			return change{}, err
		}
		return change{
			out:     map[string]any{"direction": view, "body": body},
			summary: fmt.Sprintf("directions: +1 %q", view.Tag), changed: true,
		}, nil
	})
}

func (s *Server) directionPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	fields, ok := readDirectionFields(w, r, http.MethodPatch, stateedit.DirectionPatchFields)
	if !ok {
		return
	}
	old := strings.TrimSpace(r.URL.Query().Get("tag"))
	s.changeGroup(w, s.coreChecked(acc, onlyField(fields)), func(st *state.State) (change, error) {
		res, err := stateedit.PatchDirection(st, s.editTemplate(), old, fields)
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"direction": res.View, "body": res.Body}
		summary := fmt.Sprintf("directions: %q changed: %s", old, fieldNames(fields, stateedit.DirectionPatchFields))
		if res.View.Tag != old {
			out["affected"] = append([]string{}, res.Affected...)
			summary += fmt.Sprintf(", now %q", res.View.Tag)
		}
		return change{out: out, summary: summary, changed: res.Changed}, nil
	})
}

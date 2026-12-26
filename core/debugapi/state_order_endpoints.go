// File state_order_endpoints.go — порядок источников, узлов папки и
// Направлений, возврат Направлений шаблона, маршрут по умолчанию.
package debugapi

import (
	"fmt"
	"net/http"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

func sourcesGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if st, ok := readState(w, r, acc); ok {
		writeJSON(w, http.StatusOK, map[string]any{"sources": stateedit.ListSources(st)})
	}
}

// reorderWith — POST {"order":[…]}; set ставит порядок и называет, что
// переставлено.
func (s *Server) reorderWith(set func(st *state.State, r *http.Request, order []string) (what string, changed bool, err error)) stateHandler {
	return func(w http.ResponseWriter, r *http.Request, acc stateAccess) {
		if !methodAllowed(w, r, http.MethodPost) {
			return
		}
		var req struct {
			Order []string `json:"order"`
		}
		err := decodeJSONBody(r, &req)
		if err != nil || req.Order == nil {
			text := `body must be {"order": […]}`
			if err != nil {
				text = "invalid body: " + err.Error()
			}
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": text})
			return
		}
		s.changeItem(w, acc, func(st *state.State) (change, error) {
			what, changed, err := set(st, r, req.Order)
			if err != nil {
				return change{}, err
			}
			return change{out: map[string]any{"order": req.Order}, summary: what + ": reordered", changed: changed}, nil
		})
	}
}

func reorderSources(st *state.State, _ *http.Request, order []string) (string, bool, error) {
	changed, err := stateedit.ReorderSources(st, order)
	return "sources", changed, err
}

func reorderFolderNodes(st *state.State, r *http.Request, order []string) (string, bool, error) {
	id, changed, err := stateedit.ReorderFolderNodes(st, r.URL.Query().Get("folder"), order)
	return "folder " + id, changed, err
}

func reorderDirections(st *state.State, _ *http.Request, order []string) (string, bool, error) {
	changed, err := stateedit.ReorderDirections(st, order)
	return "directions", changed, err
}

func (s *Server) directionsRestore(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		restored, skipped, err := stateedit.RestoreDirections(st, s.editTemplate(), r.URL.Query().Get("tag"))
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"restored": restored}
		if len(skipped) > 0 {
			out["skipped"] = skipped
		}
		return change{
			out:     out,
			summary: fmt.Sprintf("directions: +%d from the template (%s)", len(restored), strings.Join(restored, ", ")),
			changed: len(restored) > 0,
		}, nil
	})
}

// routeGet — маршрут по умолчанию и цели, которые предлагает окно.
func (s *Server) routeGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	td := s.editTemplate()
	out := map[string]any{"final": stateedit.DefaultRoute(st, td)}
	if targets := s.stateEdits().FinalTargets; targets != nil {
		out["choices"] = targets(st, td)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) routePatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	fields, ok := readFields(w, r, http.MethodPatch, "final")
	if !ok {
		return
	}
	targets := s.stateEdits().FinalTargets
	if targets == nil {
		writeEditUnavailable(w)
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		td := s.editTemplate()
		tag, err := fields.Text("final")
		if err != nil {
			return change{}, err
		}
		changed, err := stateedit.SetDefaultRoute(st, td, tag, targets(st, td))
		if err != nil {
			return change{}, err
		}
		final := stateedit.DefaultRoute(st, td)
		return change{out: map[string]any{"final": final}, summary: fmt.Sprintf("route.final → %q", final), changed: changed}, nil
	})
}

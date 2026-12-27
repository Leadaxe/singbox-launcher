// File mixin_endpoints.go — миксины: /state/mixins.
package debugapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"singbox-launcher/core/mixin"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// EnableMixinPreview подключает сборку конфига до миксинов: ядро приложения
// этот пакет импортировать не может.
func (s *Server) EnableMixinPreview(base func(*state.State) ([]byte, error)) { s.mixinBase = base }

func mixinFields(req func(name, typ, desc string) helpField) []helpField {
	return []helpField{
		may("name", "string", "any text"),
		may("enabled", "boolean", "true when left out of a new mixin"),
		req("target", "string", "path to what is edited"),
		req("op", "string", strings.Join(mixin.Ops, ", ")),
		may("value", "any JSON", "what is put in; for remove — true (the whole node) or a list of keys"),
	}
}

func findMixin(st *state.State, id string) (int, error) {
	for i := range st.Mixins {
		if st.Mixins[i].ID == id {
			return i, nil
		}
	}
	return -1, fmt.Errorf("%w: mixin %q", stateedit.ErrNotFound, id)
}

func mixinsGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusOK, map[string]any{"mixins": append([]mixin.Mixin{}, st.Mixins...)})
		return
	}
	at, err := findMixin(st, id)
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mixin": st.Mixins[at]})
}

type mixinReq struct {
	Name    *string         `json:"name"`
	Enabled *bool           `json:"enabled"`
	Target  *string         `json:"target"`
	Op      *string         `json:"op"`
	Value   json.RawMessage `json:"value"`
}

func (q mixinReq) apply(m mixin.Mixin) (mixin.Mixin, error) {
	if q.Name != nil {
		m.Name = *q.Name
	}
	if q.Enabled != nil {
		m.Enabled = *q.Enabled
	}
	if q.Target != nil {
		m.Target = *q.Target
	}
	if q.Op != nil {
		m.Op = *q.Op
	}
	if len(q.Value) > 0 {
		m.Value = q.Value
	}
	if err := m.Validate(); err != nil {
		return m, &stateedit.FieldError{Field: strings.SplitN(err.Error(), ":", 2)[0], Msg: err.Error()}
	}
	return m, nil
}

func readMixinBody(w http.ResponseWriter, r *http.Request, method string) (mixinReq, bool) {
	var req mixinReq
	if !methodAllowed(w, r, method) {
		return req, false
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return req, false
	}
	return req, true
}

func (s *Server) mixinAdd(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	req, ok := readMixinBody(w, r, http.MethodPost)
	if !ok {
		return
	}
	if req.Target == nil || req.Op == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body must contain target and op"})
		return
	}
	s.changeItem(w, s.coreChecked(acc, "value"), func(st *state.State) (change, error) {
		m, err := req.apply(mixin.Mixin{ID: state.MakeULID(), Enabled: true, Value: json.RawMessage("null")})
		if err != nil {
			return change{}, err
		}
		st.Mixins = append(st.Mixins, m)
		return change{out: map[string]any{"mixin": m}, summary: "mixins: added " + m.DisplayName(), changed: true, status: http.StatusCreated}, nil
	})
}

func (s *Server) mixinPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	req, ok := readMixinBody(w, r, http.MethodPatch)
	if !ok {
		return
	}
	s.changeItem(w, s.coreChecked(acc, "value"), func(st *state.State) (change, error) {
		at, err := findMixin(st, r.URL.Query().Get("id"))
		if err != nil {
			return change{}, err
		}
		m, err := req.apply(st.Mixins[at])
		if err != nil {
			return change{}, err
		}
		old := st.Mixins[at]
		st.Mixins[at] = m
		return change{out: map[string]any{"mixin": m}, summary: "mixins: changed " + m.DisplayName(),
			changed: old.Name != m.Name || old.Enabled != m.Enabled || !old.SameBody(m)}, nil
	})
}

func (s *Server) mixinDelete(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodDelete) {
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		at, err := findMixin(st, r.URL.Query().Get("id"))
		if err != nil {
			return change{}, err
		}
		gone := st.Mixins[at]
		st.Mixins = append(st.Mixins[:at:at], st.Mixins[at+1:]...)
		return change{out: map[string]any{"deleted": gone}, summary: "mixins: deleted " + gone.DisplayName(), changed: true}, nil
	})
}

func (s *Server) mixinReorder(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Order []string `json:"order"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		bad := &stateedit.FieldError{Field: "order", Msg: "order must contain the ids of all the mixins, each exactly once"}
		if len(req.Order) != len(st.Mixins) {
			return change{}, bad
		}
		next, used, changed := make([]mixin.Mixin, 0, len(st.Mixins)), map[string]bool{}, false
		for i, id := range req.Order {
			at, err := findMixin(st, id)
			if err != nil || used[id] {
				return change{}, bad
			}
			used[id], changed = true, changed || at != i
			next = append(next, st.Mixins[at])
		}
		st.Mixins = next
		return change{out: map[string]any{"order": req.Order}, summary: "mixins: reordered", changed: changed}, nil
	})
}

func (s *Server) mixinPreview(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("id") == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "id is required"})
		return
	}
	st, ok := readState(w, r, s.localStateAccess(r))
	if !ok {
		return
	}
	at, err := findMixin(st, r.URL.Query().Get("id"))
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	if s.mixinBase == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "the config builder is not available"})
		return
	}
	text, err := s.mixinBase(st)
	var base *mixin.Config
	if err == nil {
		base, err = mixin.ParseConfig(text)
	}
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "the config was not built: " + err.Error()})
		return
	}
	p := base.Before(st.Mixins, at).PreviewMixin(st.Mixins[at])
	out := map[string]any{"id": st.Mixins[at].ID, "matches": p.Matches, "issue": nil, "fragment": p.Fragment}
	if p.Issue != nil {
		out["issue"] = map[string]string{"reason": p.Issue.Reason, "message": p.Issue.Text()}
	}
	writeJSON(w, http.StatusOK, out)
}

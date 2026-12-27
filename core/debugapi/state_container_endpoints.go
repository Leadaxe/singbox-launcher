// File state_container_endpoints.go — изменить подписку и папку: PATCH
// /state/subscriptions и /state/folders. Меняются только присланные поля.
package debugapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// StateEdits — правки, за которыми идут ссылки и имена: их код живёт в
// Конфигураторе, и подключается он так же, как StateCopies.
type StateEdits struct {
	// Container меняет папку или подписку — запись at. affected — где
	// переписаны ссылки, warnings — что сохранено, но не подействует, moved —
	// цели, перешедшие со снятой группы на target.
	Container func(st *state.State, td *template.TemplateData, at int, fields stateedit.Fields, target string) (affected, warnings []string, moved *stateedit.Moved, err error)
	// FinalTargets — цели, которые окно предлагает маршрутом по умолчанию.
	FinalTargets func(st *state.State, td *template.TemplateData) []string
	// Fresh — настройки, с которых начинает Конфигуратор без сохранённых:
	// machineID "" — этот компьютер; empty — пустой профиль этой цели.
	Fresh func(td *template.TemplateData, dataDir paths.DataDir, machineID string, empty *state.State) (*state.State, error)
	Clone CloneFunc
}

// EnableStateEdits подключает правки. get читается на каждый вызов: UI ставит
// функции позже, чем стартует API.
func (s *Server) EnableStateEdits(get func() StateEdits) { s.edits = get }

func writeEditUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "this change is unavailable: launcher is headless or the UI is not initialized yet"})
}

func (s *Server) stateEdits() StateEdits {
	if s.edits == nil {
		return StateEdits{}
	}
	return s.edits()
}

// readFields — присланные поля правки. Пустое тело и незнакомое поле — 400,
// ответ уже написан.
func readFields(w http.ResponseWriter, r *http.Request, method string, allowed ...string) (stateedit.Fields, bool) {
	return readFieldsWith(w, r, method, false, nil, allowed)
}

// readFieldsWith — readFields; empty — пустое тело годится, silent — поля, которые
// принимаются, но в подсказке не называются.
func readFieldsWith(w http.ResponseWriter, r *http.Request, method string, empty bool, silent, allowed []string) (stateedit.Fields, bool) {
	if !methodAllowed(w, r, method) {
		return nil, false
	}
	fields := stateedit.Fields{}
	refuse := func(text string) (stateedit.Fields, bool) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": text})
		return nil, false
	}
	if err := decodeJSONBody(r, &fields); err != nil {
		return refuse("invalid body: " + err.Error())
	}
	for name := range fields {
		if !contains(allowed, name) && !contains(silent, name) {
			return refuse(fmt.Sprintf("unknown field %q: this command takes %s", name, strings.Join(allowed, ", ")))
		}
	}
	if len(fields) == 0 && !empty {
		return refuse("nothing to change: send one or more of " + strings.Join(allowed, ", "))
	}
	return fields, true
}

// linkField — к чему относится отказ из-за круга: правка, которая ставит detour,
// судится строже.
func linkField(fields stateedit.Fields) string {
	if raw, ok := fields["detour"]; ok && string(bytes.TrimSpace(raw)) != "null" {
		return stateedit.DetourField
	}
	if raw, ok := fields[stateedit.FoldField]; ok && string(bytes.TrimSpace(raw)) != "null" {
		return stateedit.FoldField
	}
	return enabledField
}

func (s *Server) subscriptionPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	s.containerPatch(w, r, acc, "subscription", stateedit.SubscriptionPatchFields)
}

func (s *Server) folderPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	s.containerPatch(w, r, acc, "folder", stateedit.FolderPatchFields)
}

func (s *Server) containerPatch(w http.ResponseWriter, r *http.Request, acc stateAccess, key string, allowed []string) {
	fields, ok := readFields(w, r, http.MethodPatch, allowed...)
	if !ok {
		return
	}
	edit := s.stateEdits().Container
	if edit == nil {
		writeEditUnavailable(w)
		return
	}
	sub := key == "subscription"
	s.changeItemField(w, s.coreChecked(acc, onlyField(fields)), linkField(fields), func(st *state.State) (change, error) {
		at, err := stateedit.ContainerPlace(st, r.URL.Query().Get(key), sub)
		if err != nil {
			return change{}, err
		}
		id := st.Sources[at].ID
		before, err := json.Marshal(st.Sources[at])
		if err != nil {
			return change{}, err
		}
		affected, warnings, moved, err := edit(st, s.editTemplate(), at, fields, r.URL.Query().Get("target"))
		if err != nil {
			return change{}, err
		}
		after, err := json.Marshal(st.Sources[at])
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"affected": append([]string{}, affected...)}
		if len(warnings) > 0 {
			out["warnings"] = warnings
		}
		if moved != nil {
			out["moved"] = moved
		}
		if sub {
			out[key], _, err = stateedit.GetSubscription(st, id)
		} else {
			out[key], _, err = stateedit.GetFolder(st, id)
		}
		return change{
			out:     out,
			summary: fmt.Sprintf("%ss: %s changed: %s", key, id, fieldNames(fields, allowed)),
			changed: !bytes.Equal(before, after) || len(affected) > 0,
		}, err
	})
}

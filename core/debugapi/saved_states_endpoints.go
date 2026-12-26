// File saved_states_endpoints.go — сохранённые состояния Конфигуратора (Save
// State, Load State, New) и Clone from: этот компьютер и профиль машины. Всё
// это файлы рядом с state.json профиля; снимки /snapshots — отдельная вещь.
package debugapi

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
)

// CloneFunc копирует настройки донора from ("" — этот компьютер) для профиля
// own: значения, привязанные к своей машине, остаются от own.
type CloneFunc func(dataDir paths.DataDir, from string, own *state.State) (CloneResult, error)

// CloneResult — готовое состояние и сводка окна Clone from: сколько чего
// скопировано и что осталось своим.
type CloneResult struct {
	State     *state.State
	Copied    map[string]int
	NotCopied []string
}

type savedStateView struct {
	Name      string `json:"name,omitempty"`
	Comment   string `json:"comment,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func savedStateViewOf(v state.SavedInfo) savedStateView {
	return savedStateView{Name: v.Name, Comment: v.Comment,
		CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: v.UpdatedAt.UTC().Format(time.RFC3339)}
}

// listSaved — сохранённые состояния, новые первыми, и текущее (nil — его нет).
func listSaved(acc stateAccess) ([]savedStateView, *savedStateView, error) {
	list, err := state.ListSaved(filepath.Dir(acc.path), !acc.local)
	if err != nil {
		return nil, nil, err
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].UpdatedAt.After(list[j].UpdatedAt) })
	var current *savedStateView
	out := []savedStateView{}
	for _, v := range list {
		view := savedStateViewOf(v)
		if v.Name == "" {
			current = &view
			continue
		}
		out = append(out, view)
	}
	return out, current, nil
}

func writeSavedList(w http.ResponseWriter, acc stateAccess, status int, out map[string]any) {
	list, current, err := listSaved(acc)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	out["saved"], out["current"] = list, current
	writeJSON(w, status, out)
}

func (s *Server) savedStatesGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if methodAllowed(w, r, http.MethodGet) {
		writeSavedList(w, acc, http.StatusOK, map[string]any{})
	}
}

const savedNameRule = "up to 50 characters: A-Z, a-z, 0-9, - and _"

// saveCurrentAs сохраняет текущие настройки под именем name — то же, что кнопка
// Save State. field — поле запроса с именем.
func saveCurrentAs(acc stateAccess, field, name, comment string, overwrite bool) error {
	name = strings.TrimSpace(name)
	if err := state.ValidateStateID(name); err != nil {
		return &stateedit.FieldError{Field: field, Msg: field + " must be " + savedNameRule + ". Nothing was changed"}
	}
	if state.SavedNameTaken(name, !acc.local) {
		return &stateedit.FieldError{Field: field, Msg: fmt.Sprintf("the name %q is used by the launcher itself, take another one. Nothing was changed", name)}
	}
	if list, _, err := listSaved(acc); err != nil {
		return err
	} else if !overwrite {
		for _, v := range list {
			if strings.EqualFold(v.Name, name) {
				return &stateedit.ConflictError{Msg: fmt.Sprintf("a saved state %q already exists: take another name. Nothing was changed", v.Name)}
			}
		}
	}
	st, err := acc.load()
	if err != nil {
		return err
	}
	path, err := state.SavedPath(filepath.Dir(acc.path), name)
	if err != nil {
		return err
	}
	st.Comment, st.CreatedAt = comment, time.Now().UTC()
	return st.Save(path)
}

func writeSavedError(w http.ResponseWriter, err error) {
	if errors.Is(err, state.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "there are no settings yet, nothing to save: " + err.Error()})
		return
	}
	writeStateEditError(w, err)
}

func (s *Server) savedStateAdd(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) || !guardStateSchema(w, acc) {
		return
	}
	var req struct {
		Name      string `json:"name"`
		Comment   string `json:"comment"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	if err := saveCurrentAs(acc, "name", req.Name, req.Comment, req.Overwrite); err != nil {
		var taken *stateedit.ConflictError
		if errors.As(err, &taken) {
			taken.Msg = strings.Replace(taken.Msg, "take another name", "take another name or send overwrite: true", 1)
		}
		writeSavedError(w, err)
		return
	}
	writeSavedList(w, acc, http.StatusCreated, map[string]any{"ok": true})
}

// savedStateFile — файл сохранённого состояния name; его нет — ErrNotFound.
func savedStateFile(acc stateAccess, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", &stateedit.FieldError{Field: "name", Msg: "name is required: a name from GET /state/saved"}
	}
	list, _, err := listSaved(acc)
	if err != nil {
		return "", err
	}
	for _, v := range list {
		if v.Name == name {
			return state.SavedPath(filepath.Dir(acc.path), name)
		}
	}
	return "", fmt.Errorf("saved state %q: %w", name, stateedit.ErrNotFound)
}

func (s *Server) savedStateDelete(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodDelete) {
		return
	}
	path, err := savedStateFile(acc, r.URL.Query().Get("name"))
	if err == nil {
		err = state.RemoveFile(path)
	}
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	writeSavedList(w, acc, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) savedStateLoad(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Name          string `json:"name"`
		SaveCurrentAs string `json:"save_current_as"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	path, err := savedStateFile(acc, req.Name)
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	if !guardStateSchema(w, stateAccess{path: path}) {
		return
	}
	next, err := state.Load(path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "the saved state was not read, nothing was changed: " + err.Error()})
		return
	}
	s.replaceSettings(w, acc, next, req.SaveCurrentAs, "", map[string]any{"loaded": strings.TrimSpace(req.Name)})
}

func (s *Server) stateNew(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		SaveCurrentAs string `json:"save_current_as"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	fresh := s.stateEdits().Fresh
	if fresh == nil {
		writeEditUnavailable(w)
		return
	}
	td, err := s.facade.LoadTemplate()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "the template was not read, nothing was changed: " + err.Error()})
		return
	}
	own, err := s.emptyProfile(acc)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	next, err := fresh(td, s.dataDir(acc), acc.owner, own)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "the settings were not made, nothing was changed: " + err.Error()})
		return
	}
	s.replaceSettings(w, acc, next, req.SaveCurrentAs, "", map[string]any{})
}

// copyFromLocal — этот компьютер в поле from.
const copyFromLocal = "local"

func (s *Server) stateCopyFrom(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		From          string `json:"from"`
		SaveCurrentAs string `json:"save_current_as"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	refuse := func(text string) {
		writeStateEditError(w, &stateedit.FieldError{Field: "from", Msg: text + ". Nothing was changed"})
	}
	donor, from := stateAccess{}, strings.TrimSpace(req.From)
	switch {
	case from == "":
		refuse(`from is required: "local" — this computer, or the id of a machine from GET /remote/machines`)
		return
	case strings.EqualFold(from, copyFromLocal):
		from, donor = "", s.localStateAccess(r)
	default:
		if s.remote == nil {
			refuse("there are no machines in this launcher")
			return
		}
		if _, ok, err := s.remote.Registry.Get(from); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		} else if !ok {
			refuse(fmt.Sprintf("unknown machine %q: the ids are in GET /remote/machines, this computer is \"local\"", from))
			return
		}
		donor = s.machineStateAccess(from)
	}
	if donor.owner == acc.owner {
		refuse("these are the settings being changed: name another machine")
		return
	}
	clone := s.stateEdits().Clone
	if clone == nil {
		writeEditUnavailable(w)
		return
	}
	if !guardStateSchema(w, donor) || !guardStateSchema(w, acc) {
		return
	}
	own, err := acc.load()
	if errors.Is(err, state.ErrNotFound) {
		own, err = s.emptyProfile(acc)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	res, err := clone(s.dataDir(acc), from, own)
	if errors.Is(err, state.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "there is nothing to copy: " + strings.TrimSpace(req.From) + " has no saved settings yet. Nothing was changed", "field": "from"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.replaceSettings(w, acc, res.State, req.SaveCurrentAs, state.BeforeCloneName(time.Now()), map[string]any{
		"copied": res.Copied, "not_copied": append([]string{}, res.NotCopied...),
	})
}

func (s *Server) dataDir(acc stateAccess) paths.DataDir {
	if acc.local {
		return s.facade.GetLayout().Data
	}
	return s.remote.DataDir
}

// emptyProfile — состояние без настроек, помеченное своей машиной: платформа
// берётся из списка машин.
func (s *Server) emptyProfile(acc stateAccess) (*state.State, error) {
	st := state.New()
	if acc.local {
		return st, nil
	}
	d, _, err := s.remote.Registry.Get(acc.owner)
	if err != nil {
		return nil, err
	}
	target := d.Target()
	st.Target, st.TargetPlatform, st.TargetArch = constants.ConfigTargetRemote, target.GOOS, target.GOARCH
	return st, nil
}

// replaceSettings ставит next вместо всех настроек профиля. Прежние перед этим
// сохраняются под именем saveAs; defaultName — имя, когда его не прислали, ""
// — тогда не сохраняются.
func (s *Server) replaceSettings(w http.ResponseWriter, acc stateAccess, next *state.State, saveAs, defaultName string, out map[string]any) {
	if !guardStateSchema(w, acc) {
		return
	}
	if saveAs = strings.TrimSpace(saveAs); saveAs == "" {
		saveAs = defaultName
	}
	if saveAs != "" {
		switch err := saveCurrentAs(acc, "save_current_as", saveAs, "", false); {
		case err == nil:
			out["saved_as"] = saveAs
		case errors.Is(err, state.ErrNotFound): // настроек ещё не было
		default:
			writeStateEditError(w, err)
			return
		}
	}
	if err := acc.write(true, func(cur *state.State) error {
		*cur = *next
		return nil
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	target := constants.ConfigTargetLocal
	if !acc.local {
		target = constants.ConfigTargetRemote
	}
	if s.launcher.StateReplaced != nil {
		s.launcher.StateReplaced(target, acc.owner)
	}
	s.finishStateEdit(acc, out)
	writeJSON(w, http.StatusOK, out)
}

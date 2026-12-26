// File state_copy_endpoints.go — копия сервера и папки: пункты «Duplicate» и
// «Duplicate folder» Конфигуратора. Ключ сервера не нужен ни в запросе, ни в
// ответе: копию делает лаунчер из своего состояния.
package debugapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
)

// StateCopies — копирование из Конфигуратора (ui/configurator/business). Пакет
// его импортировать не может: business → core → debugapi. at — индекс
// источника; name пусто и prefix nil — имена по умолчанию; to — id папки, пусто —
// корень. Здесь же имя и место узла (state_move_endpoints.go): affected — где
// переписаны ссылки.
type StateCopies struct {
	Server func(st *state.State, td *template.TemplateData, at int, tag, name string) (string, error)
	Folder func(st *state.State, td *template.TemplateData, at int, name string, prefix *string) (int, error)
	// ServerTo — копия в другое место.
	ServerTo func(st *state.State, td *template.TemplateData, at int, tag, name, to string) (string, error)
	Rename   func(st *state.State, td *template.TemplateData, at int, tag, name string) (affected []string, err error)
	Move     func(st *state.State, td *template.TemplateData, at int, tag, to string) (name string, affected []string, err error)
	// Extract выносит узлы папки at в корень: moved — пары «имя в папке → имя в
	// корне».
	Extract func(st *state.State, td *template.TemplateData, at int) (moved [][2]string, affected []string)
	// Fill заливает узлы подписки subID в папку folderID.
	Fill func(st *state.State, td *template.TemplateData, folderID, subID string) (changed bool, warnings []string, err error)
}

// EnableStateCopies подключает копирование. get читается на каждый вызов: UI
// ставит функции позже, чем стартует API.
func (s *Server) EnableStateCopies(get func() StateCopies) { s.copies = get }

func (s *Server) stateCopies() StateCopies {
	if s.copies == nil {
		return StateCopies{}
	}
	return s.copies()
}

func writeCopyUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "copying is unavailable: launcher is headless or the UI is not initialized yet"})
}

// copyName — необязательное имя копии; пустая строка — ошибка, а не умолчание.
func copyName(name *string) (string, error) {
	if name == nil {
		return "", nil
	}
	v := strings.TrimSpace(*name)
	if v == "" {
		return "", errors.New("name must be a non-empty string")
	}
	return v, nil
}

func (s *Server) serverCopy(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Name *string         `json:"name"`
		To   json.RawMessage `json:"to"`
	}
	err := decodeJSONBody(r, &req)
	var name, to string
	var elsewhere bool
	if err == nil {
		name, err = copyName(req.Name)
	}
	if err == nil {
		to, elsewhere, err = destination(req.To)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	copies := s.stateCopies()
	if copies.Server == nil || elsewhere && copies.ServerTo == nil {
		writeCopyUnavailable(w)
		return
	}
	q := r.URL.Query()
	tag := strings.TrimSpace(q.Get("tag"))
	if elsewhere {
		s.serverCopyTo(w, acc, tag, q.Get("folder"), name, to)
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		at, err := stateedit.ServerPlace(st, tag, q.Get("folder"))
		if err != nil {
			return change{}, err
		}
		folder := ""
		if st.Sources[at].Kind == state.SourceKindFolder {
			folder = st.Sources[at].ID
		}
		copied, err := copies.Server(st, s.editTemplate(), at, tag, name)
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"from": tag, "tag": copied, "enabled": false}
		if folder != "" {
			out["folder"] = folder
		}
		return change{out: out, summary: fmt.Sprintf("servers: +1 %q, a copy of %q", copied, tag), changed: true, status: http.StatusCreated}, nil
	})
}

// serverCopyTo — копия в папку to (пусто — в корень): включена, как оригинал.
func (s *Server) serverCopyTo(w http.ResponseWriter, acc stateAccess, tag, folder, name, to string) {
	s.changeItemField(w, acc, "to", func(st *state.State) (change, error) {
		at, err := stateedit.NodePlace(st, tag, folder)
		if err != nil {
			return change{}, err
		}
		toID, err := destinationID(st, to)
		if err != nil {
			return change{}, err
		}
		through := stateedit.FolderDetour(&st.Sources[at], tag)
		copied, err := s.stateCopies().ServerTo(st, s.editTemplate(), at, tag, name, toID)
		if err != nil {
			return change{}, err
		}
		if at, err = stateedit.NodePlace(st, copied, toID); err != nil {
			return change{}, err
		}
		src := &st.Sources[at]
		enabled := src.Enabled
		for i := range src.Nodes {
			if src.Nodes[i].Tag == copied {
				enabled = src.Nodes[i].Enabled
			}
		}
		out := map[string]any{"from": tag, "tag": copied, "enabled": enabled}
		if text := stateedit.PathChange(copied, through, stateedit.FolderDetour(src, copied)); text != "" {
			out["warnings"] = []string{text}
		}
		if toID != "" {
			out["folder"] = toID
		}
		return change{out: out, summary: fmt.Sprintf("servers: +1 %q, a copy of %q", copied, tag), changed: true, status: http.StatusCreated}, nil
	})
}

func (s *Server) folderCopy(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Name      *string `json:"name"`
		TagPrefix *string `json:"tag_prefix"`
	}
	err := decodeJSONBody(r, &req)
	var name string
	if err == nil {
		name, err = copyName(req.Name)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	copies := s.stateCopies()
	if copies.Folder == nil {
		writeCopyUnavailable(w)
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		at, err := stateedit.FolderPlace(st, r.URL.Query().Get("folder"))
		if err != nil {
			return change{}, err
		}
		from := st.Sources[at].ID
		pos, err := copies.Folder(st, s.editTemplate(), at, name, req.TagPrefix)
		if err != nil {
			return change{}, err
		}
		cp := &st.Sources[pos]
		prefix, servers := "", 0
		if cp.TagPolicy != nil {
			prefix = cp.TagPolicy.Prefix
		}
		for i := range cp.Nodes {
			if cp.Nodes[i].Kind == state.SourceKindServer {
				servers++
			}
		}
		return change{
			out: map[string]any{
				"from": from, "folder": cp.ID, "name": cp.Name, "tag_prefix": prefix, "servers": servers, "enabled": false,
			},
			summary: fmt.Sprintf("folders: +1 %q (%s) with %d server(s), a copy of %s", cp.Name, cp.ID, servers, from),
			changed: true, status: http.StatusCreated,
		}, nil
	})
}

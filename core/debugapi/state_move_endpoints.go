// File state_move_endpoints.go — имя и место узла: PATCH /state/servers с tag,
// POST /state/servers/move, DELETE /state/folders с keep_servers и POST
// /state/folders/fill. Сам перенос делает код Конфигуратора (StateCopies).
package debugapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// bodyNames — прислано ли поле name; тело остаётся непрочитанным для обработчика.
func bodyNames(r *http.Request, name string) bool {
	if r.Body == nil {
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	_, ok := fields[name]
	return ok
}

// destination — поле to: id или имя папки; null — корень (""). given — прислано.
func destination(raw json.RawMessage) (to string, given bool, err error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "", false, nil
	}
	if string(raw) == "null" {
		return "", true, nil
	}
	if json.Unmarshal(raw, &to) != nil || strings.TrimSpace(to) == "" {
		return "", true, errors.New("to must be the id or the name of a folder, or null — out of folders")
	}
	return strings.TrimSpace(to), true, nil
}

// destinationID — id папки to; "" — корень.
func destinationID(st *state.State, to string) (string, error) {
	if to == "" {
		return "", nil
	}
	at, err := stateedit.DestinationFolder(st, to, "to")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(st.Sources[at].ID), nil
}

// relocate — changeItem для правки, которая меняет имя или место узлов.
func (s *Server) relocate(w http.ResponseWriter, acc stateAccess, field string, edit func(st *state.State) (change, error)) bool {
	return s.changeItemBy(w, acc, func(st *state.State) (change, error) {
		links := stateedit.WatchRelink(st, s.editTemplate(), field)
		res, err := edit(st)
		if err == nil && res.changed {
			err = links.Check(st)
		}
		return res, err
	}, func(run func(st *state.State) error) bool { return s.editStateChecked(w, acc, run) })
}

// relocated — общая часть ответа: куда ссылки пошли и где остались.
func relocated(affected, dangling, warnings []string) map[string]any {
	out := map[string]any{"affected": append([]string{}, affected...), "dangling": append([]string{}, dangling...)}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return out
}

// serverRename — PATCH /state/servers с полем tag: новое имя сервера.
func (s *Server) serverRename(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	var fields map[string]json.RawMessage
	var name string
	if err := decodeJSONBody(r, &fields); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	if len(fields) != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "tag is sent alone: change the other settings with another request. Nothing was changed"})
		return
	}
	if json.Unmarshal(fields["tag"], &name) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "tag must be a string: the new name of the server. Nothing was changed"})
		return
	}
	copies := s.stateCopies()
	if copies.Rename == nil {
		writeCopyUnavailable(w)
		return
	}
	name = strings.TrimSpace(name)
	q := r.URL.Query()
	tag, folder := strings.TrimSpace(q.Get("tag")), q.Get("folder")
	s.relocate(w, acc, "tag", func(st *state.State) (change, error) {
		at, err := stateedit.ServerPlace(st, tag, folder)
		if err != nil {
			return change{}, err
		}
		was := stateedit.ConfigTag(&st.Sources[at], tag)
		affected, err := copies.Rename(st, s.editTemplate(), at, tag, name)
		if err != nil {
			return change{}, err
		}
		server, _, err := stateedit.GetNode(st, state.SourceKindServer, name, folder)
		if err != nil {
			return change{}, err
		}
		var left []string
		if name != tag {
			left = stateedit.LeftNames(st, was)
		}
		out := relocated(affected, left, nil)
		out["server"], out["previous"] = server, tag
		return change{out: out, summary: fmt.Sprintf("servers: %q renamed to %q, links changed in %d place(s)", tag, name, len(affected)), changed: name != tag}, nil
	})
}

// serverMove — POST /state/servers/move: узел в папку to или, с null, в корень.
func (s *Server) serverMove(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		To json.RawMessage `json:"to"`
	}
	err := decodeJSONBody(r, &req)
	var to string
	if err == nil {
		var given bool
		if to, given, err = destination(req.To); err == nil && !given {
			err = errors.New("to is required: the id or the name of a folder, or null — out of folders")
		}
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	copies := s.stateCopies()
	if copies.Move == nil {
		writeCopyUnavailable(w)
		return
	}
	q := r.URL.Query()
	tag, folder := strings.TrimSpace(q.Get("tag")), q.Get("folder")
	s.relocate(w, acc, "to", func(st *state.State) (change, error) {
		at, err := stateedit.NodePlace(st, tag, folder)
		if err != nil {
			return change{}, err
		}
		toID, err := destinationID(st, to)
		if err != nil {
			return change{}, err
		}
		src := &st.Sources[at]
		fromID := ""
		if src.Kind == state.SourceKindFolder || src.Kind == state.SourceKindSubscription {
			fromID = strings.TrimSpace(src.ID)
		}
		was, through := stateedit.ConfigTag(src, tag), stateedit.FolderDetour(src, tag)
		name, affected, err := copies.Move(st, s.editTemplate(), at, tag, toID)
		if err != nil {
			return change{}, err
		}
		if fromID == toID {
			return change{out: movedTo(map[string]any{}, tag, tag, toID)}, nil
		}
		var now *state.NodeLink
		where := "the root"
		if toID != "" {
			for i := range st.Sources {
				if strings.TrimSpace(st.Sources[i].ID) == toID {
					now, where = stateedit.FolderDetour(&st.Sources[i], name), fmt.Sprintf("folder %q", st.Sources[i].Name)
				}
			}
		}
		var warnings []string
		if text := stateedit.PathChange(name, through, now); text != "" {
			warnings = append(warnings, text)
		}
		out := relocated(affected, stateedit.LeftNames(st, was), warnings)
		return change{out: movedTo(out, tag, name, toID), summary: fmt.Sprintf("servers: %q moved to %s as %q, links changed in %d place(s)", tag, where, name, len(affected)), changed: true}, nil
	})
}

// movedTo — имя узла до и после, папка — если он в ней.
func movedTo(out map[string]any, from, tag, folder string) map[string]any {
	out["from"], out["tag"] = from, tag
	if folder != "" {
		out["folder"] = folder
	}
	return out
}

// movedServer — узел папки, вынесенный в корень.
type movedServer struct {
	From string `json:"from"`
	Tag  string `json:"tag"`
}

// folderDeleteKeeping — DELETE /state/folders с keep_servers: «Move nodes to root».
func (s *Server) folderDeleteKeeping(w http.ResponseWriter, acc stateAccess, ref string) {
	copies := s.stateCopies()
	if copies.Extract == nil {
		writeCopyUnavailable(w)
		return
	}
	s.relocate(w, acc, "keep_servers", func(st *state.State) (change, error) {
		at, err := stateedit.FolderPlace(st, ref)
		if err != nil {
			return change{}, err
		}
		folder := st.Sources[at]
		var warnings []string
		for i := range folder.Nodes {
			tag := folder.Nodes[i].Tag
			if text := stateedit.PathChange(tag, stateedit.FolderDetour(&folder, tag), nil); text != "" {
				warnings = append(warnings, text)
			}
		}
		pairs, affected := copies.Extract(st, s.editTemplate(), at)
		moved := make([]movedServer, 0, len(pairs))
		for _, p := range pairs {
			moved = append(moved, movedServer{From: p[0], Tag: p[1]})
		}
		res, err := stateedit.DeleteFolder(st, folder.ID, false)
		if err != nil {
			return change{}, err
		}
		for _, p := range pairs {
			res.Dangling = append(res.Dangling, stateedit.LeftNames(st, stateedit.ConfigTag(&folder, p[0]))...)
		}
		out := map[string]any{"deleted": res, "moved": moved, "affected": append([]string{}, affected...)}
		if len(warnings) > 0 {
			out["warnings"] = warnings
		}
		return change{out: out, summary: fmt.Sprintf("folders: -1 %q (%s), %d node(s) moved to the root", res.Name, res.ID, len(moved)), changed: true}, nil
	})
}

// folderFill — POST /state/folders/fill: узлы подписки — в папку.
func (s *Server) folderFill(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Subscription string `json:"subscription"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.Subscription) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: subscription is required: its id or name"})
		return
	}
	copies := s.stateCopies()
	if copies.Fill == nil {
		writeCopyUnavailable(w)
		return
	}
	// Негодный узел подписки папку не портит: его выключит сборка.
	id := ""
	own := ownNodes{has: func(l state.NodeLink) bool { return id != "" && l.FolderID == id }}
	s.changeItemField(w, s.coreCheckedNodes(acc, "subscription", own), "subscription", func(st *state.State) (change, error) {
		at, err := stateedit.FolderPlace(st, r.URL.Query().Get("folder"))
		if err != nil {
			return change{}, err
		}
		sub, _, err := stateedit.GetSubscription(st, req.Subscription)
		if errors.Is(err, stateedit.ErrNotFound) {
			return change{}, &stateedit.FieldError{Field: "subscription", Msg: fmt.Sprintf("there is no subscription %q: GET /state/subscriptions lists them. Nothing was changed", req.Subscription)}
		}
		if err != nil {
			return change{}, err
		}
		id = st.Sources[at].ID
		before := len(st.Sources[at].Nodes)
		changed, warnings, err := copies.Fill(st, s.editTemplate(), id, sub.ID)
		if err != nil {
			return change{}, err
		}
		folder, _, err := stateedit.GetFolder(st, id)
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"folder": folder, "added": folder.Nodes - before}
		if len(warnings) > 0 {
			out["warnings"] = warnings
		}
		return change{out: out, summary: fmt.Sprintf("folders: %q filled from subscription %q, +%d node(s)", folder.Name, sub.Name, folder.Nodes-before), changed: changed}, nil
	})
}

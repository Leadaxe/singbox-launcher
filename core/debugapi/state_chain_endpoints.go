// File state_chain_endpoints.go — цепочки состояния: прочитать, создать,
// изменить. Смысл — core/stateedit/chains.go; удаление и включение — общие с
// авто-группами (state_item_endpoints.go).
package debugapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// placedChain — цепочка и её место в конфиге.
type placedChain struct {
	stateedit.ChainDetail
	stateedit.InConfig
}

func (s *Server) chainsGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	q := r.URL.Query()
	if q.Get("tag") == "" {
		list := stateedit.ListChains(st, s.editTemplate())
		rows, stale := s.nodeStates(acc, st)
		out := make([]placedChain, len(list))
		for i, v := range list {
			out[i] = placedChain{v, takePlace(rows, v.ServerView)}
		}
		writeJSON(w, http.StatusOK, map[string]any{"chains": out, "config_stale": stale})
		return
	}
	view, record, err := stateedit.GetChain(st, s.editTemplate(), q.Get("tag"), q.Get("folder"))
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	rows, stale := s.nodeStates(acc, st)
	writeJSON(w, http.StatusOK, map[string]any{"chain": placedChain{view, takePlace(rows, view.ServerView)}, "record": record, "config_stale": stale})
}

// readChainBody — тело POST и PATCH /state/chains. false — ответ 400 уже написан.
func readChainBody(w http.ResponseWriter, r *http.Request) (stateedit.ChainRequest, bool) {
	var req struct {
		Tag       *string         `json:"tag"`
		Enabled   *bool           `json:"enabled"`
		Hops      json.RawMessage `json:"hops"`
		Interrupt json.RawMessage `json:"interrupt_exist_connections"`
		Rewrite   json.RawMessage `json:"rewrite"`
	}
	read := func(name string, raw json.RawMessage, dst any) error {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(dst); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	out := stateedit.ChainRequest{}
	err := decodeJSONBody(r, &req)
	out.Tag, out.Enabled = req.Tag, req.Enabled
	if err == nil && len(req.Hops) > 0 {
		var list []struct {
			FolderID string `json:"folder_id"`
			Tag      string `json:"tag"`
		}
		if err = read("hops", req.Hops, &list); err == nil && list == nil {
			err = errors.New("hops must be a list")
		}
		hops := make([]state.NodeLink, 0, len(list))
		for _, l := range list {
			hops = append(hops, state.NodeLink{FolderID: l.FolderID, Tag: l.Tag})
		}
		out.Hops = &hops
	}
	// null у обоих — умолчание: выключено и без переопределений.
	if err == nil && len(req.Interrupt) > 0 {
		out.Interrupt = new(bool)
		err = read("interrupt_exist_connections", req.Interrupt, out.Interrupt)
	}
	if err == nil && len(req.Rewrite) > 0 {
		out.Rewrite = &map[string]interface{}{}
		err = read("rewrite", req.Rewrite, out.Rewrite)
	}
	if err == nil && out == (stateedit.ChainRequest{}) {
		err = errors.New("send at least one of tag, enabled, hops, interrupt_exist_connections, rewrite")
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return out, false
	}
	return out, true
}

// changeChain — changeItem для правки цепочки: круги она проверяет сама.
func (s *Server) changeChain(w http.ResponseWriter, acc stateAccess, edit func(st *state.State) (change, error)) {
	s.changeItemBy(w, acc, edit, func(run func(st *state.State) error) bool { return s.editStateChecked(w, acc, run) })
}

// chainField — чему в запросе приписать отказ ядра.
func chainField(req stateedit.ChainRequest) string {
	if req.Rewrite == nil && req.Hops != nil {
		return stateedit.HopsField
	}
	return stateedit.RewriteField
}

func (s *Server) chainAdd(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	req, ok := readChainBody(w, r)
	if !ok {
		return
	}
	s.changeChain(w, s.coreChecked(acc, chainField(req)), func(st *state.State) (change, error) {
		chain, err := stateedit.AddChain(st, s.editTemplate(), req)
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"chain": chain}, summary: fmt.Sprintf("chains: +1 %q", chain.Tag), changed: true}, nil
	})
}

func (s *Server) chainPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	req, ok := readChainBody(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	s.changeChain(w, s.coreChecked(acc, chainField(req)), func(st *state.State) (change, error) {
		chain, changed, err := stateedit.PatchChain(st, s.editTemplate(), q.Get("tag"), q.Get("folder"), req)
		if err != nil {
			return change{}, err
		}
		summary := fmt.Sprintf("chains: %q changed", chain.Tag)
		if old := strings.TrimSpace(q.Get("tag")); old != chain.Tag {
			summary = fmt.Sprintf("chains: %q changed, now %q", old, chain.Tag)
		}
		return change{out: map[string]any{"chain": chain}, summary: summary, changed: changed}, nil
	})
}

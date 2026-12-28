// Package debugapi — SPEC 160: правка состояния по одной записи, как кнопки
// Конфигуратора «добавить/удалить».
//
//	GET    /state/servers               — корневые серверы и члены папок
//	POST   /state/servers               — {input, folder?, tag?} → узлы из ссылок/.conf/vpn:///JSON
//	DELETE /state/servers?tag=&folder=  — узел + NodeLink на него + include Направлений
//	GET    /state/folders               — папки (kind=folder), включая пустые
//	POST   /state/folders               — {name, enabled?} → пустая папка
//	DELETE /state/folders?folder=&with_nodes=&keep_servers= — папка (непустая — с узлами или вынося их)
//	POST   /state/rules                 — одна запись правила v8
//	DELETE /state/rules?num=|name=|ref= — ровно одно правило
//	POST   /state/dns/servers           — DNS-сервер kind=user
//	DELETE /state/dns/servers?tag=&target= — DNS-сервер kind=user; занятый — с заменой
//	POST   /state/dns/rules             — {rule} → DNS-правило kind=user в конец
//	DELETE /state/dns/rules?key=|index= — DNS-правило kind=user
//
// Смысл операций живёт в core/stateedit; здесь — HTTP-обвязка общего вида:
// гейт мажора схемы → разбор тела → editState (чтение, операция, нормы записи,
// запись под блокировкой файла) → пересборка config.json у локального состояния
// (как POST /backup/import). Идентификаторы DELETE — query-параметрами: маршруты с
// `{…}` на Win7-сборке (go1.20) недостижимы.
//
// Ошибки: 400 — тело/query не разобраны, 404 — цели нет, 409 — схема файла
// новее, селектор неоднозначен или запись занята (`conflicts`), 422 — запрос по смыслу неприменим (с
// `field`).
package debugapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
)

// writeStateEditError — отказ операции stateedit в коде ответа.
func writeStateEditError(w http.ResponseWriter, err error) {
	var fe *stateedit.FieldError
	var ae *stateedit.AmbiguousError
	var ce *stateedit.ConflictError
	switch {
	case errors.As(err, &fe):
		out := map[string]any{"error": fe.Msg}
		if fe.Field != "" {
			out["field"] = fe.Field
		}
		writeJSON(w, http.StatusUnprocessableEntity, out)
	case errors.As(err, &ae):
		out := map[string]any{"error": ae.Msg}
		if len(ae.Nums) > 0 {
			out["nums"] = ae.Nums
		}
		writeJSON(w, http.StatusConflict, out)
	case errors.As(err, &ce):
		out := map[string]any{"error": ce.Msg}
		if len(ce.UsedBy) > 0 {
			out["conflicts"] = ce.UsedBy
		}
		writeJSON(w, http.StatusConflict, out)
	case errors.Is(err, stateedit.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
}

// editTemplate — шаблон для проверок операции; nil, если не прочитался
// (stateedit тогда проверяет тем, что знает состояние).
func (s *Server) editTemplate() *template.TemplateData {
	td, err := s.facade.LoadTemplate()
	if err != nil {
		return nil
	}
	return td
}

// finishStateEdit дополняет ответ записанной правки полем `ok` и у локального
// состояния пересобирает config.json. Зовётся ПОСЛЕ editState: сборка сама
// пишет состояние. Ошибка пересборки правку не отменяет (она уже на диске) и
// едет отдельным полем — иначе агент решил бы, что состояние не изменилось, и
// повторил вызов.
func (s *Server) finishStateEdit(acc stateAccess, out map[string]any) {
	out["ok"] = true
	out["config_rebuilt"] = false
	if acc.local {
		if err := s.facade.RebuildConfigIfDirty(); err != nil {
			out["config_rebuild_error"] = err.Error()
		} else {
			out["config_rebuilt"] = true
		}
	}
}

// ── /state/servers ───────────────────────────────────────────────

// addServersReq — тело POST /state/servers.
type addServersReq struct {
	Input  string `json:"input"`
	Folder string `json:"folder"`
	Tag    string `json:"tag"`
	// Detour — цель дозвона добавленных узлов: корневое имя (folder пуст)
	// или узел папки/подписки (folder — ULID или имя).
	Detour *struct {
		Tag    string `json:"tag"`
		Folder string `json:"folder"`
	} `json:"detour"`
}

func (s *Server) handleStateServers(w http.ResponseWriter, r *http.Request) {
	s.stateServersWith(w, r, s.localStateAccess(r))
}

func (s *Server) stateServersWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	switch r.Method {
	case http.MethodGet:
		st, err := acc.load()
		if err != nil {
			writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
			return
		}
		rows, stale := s.nodeStates(acc, st)
		if tag := r.URL.Query().Get("tag"); tag != "" {
			s.serverGet(w, r, st, rows, stale)
			return
		}
		all := r.URL.Query().Get("all") == "1"
		servers := make([]stateedit.NodeState, 0, len(rows))
		for _, row := range rows {
			kind := st.Sources[row.Source].Kind
			if all || kind == state.SourceKindServer || kind == state.SourceKindFolder {
				servers = append(servers, row)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"servers": servers, "config_stale": stale})

	case http.MethodPost:
		if !guardStateSchema(w, acc) {
			return
		}
		var req addServersReq
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		var res *stateedit.AddServersResult
		checked := s.coreCheckedNodes(acc, "input", ownNodes{
			has: func(l state.NodeLink) bool {
				for _, a := range res.Added {
					if a.Tag == l.Tag && a.FolderID == l.FolderID {
						return true
					}
				}
				return false
			},
			rejected: func(st *state.State, list []RejectedNode) error {
				for _, n := range list {
					res.Refuse(st, n.Link, "the core does not accept it: "+n.Reason)
				}
				return unlessChanged(len(res.Added) > 0, nil)
			},
		})
		if !s.editStateField(w, checked, stateedit.DetourField, func(st *state.State) error {
			addReq := stateedit.AddServersRequest{Input: req.Input, Folder: req.Folder, Tag: req.Tag}
			if req.Detour != nil {
				addReq.Detour = &stateedit.DetourRef{Tag: req.Detour.Tag, Folder: req.Detour.Folder}
			}
			var err error
			if res, err = stateedit.AddServers(st, s.editTemplate(), addReq); err != nil {
				return err
			}
			return unlessChanged(len(res.Added) > 0, nil)
		}) {
			return
		}
		where := "root"
		if len(res.Added) > 0 && res.Added[0].FolderID != "" {
			where = "folder " + res.Added[0].FolderID
		}
		out := map[string]any{
			"diff_summary": []string{fmt.Sprintf("servers: +%d (%s), %d skipped", len(res.Added), where, len(res.Skipped))},
			"added":        res.Added,
			"skipped":      res.Skipped,
		}
		if len(res.LinksRemoved) > 0 {
			out["links_removed"] = res.LinksRemoved
		}
		if len(res.Added) == 0 {
			// Состояние не тронуто, конфиг пересобирать незачем.
			out["ok"] = true
			out["config_rebuilt"] = false
			writeJSON(w, http.StatusOK, out)
			return
		}
		s.finishStateEdit(acc, out)
		writeJSON(w, http.StatusOK, out)

	case http.MethodPatch:
		if bodyNames(r, stateedit.BodyField) || bodyNames(r, stateedit.RawField) {
			s.serverBodyPatch(w, r, acc)
			return
		}
		if bodyNames(r, "tag") {
			s.serverRename(w, r, acc)
			return
		}
		if !onlyDetour(r) {
			s.serverSettingsPatch(w, r, acc)
			return
		}
		// Смена detour существующего узла: {"detour":{"tag","folder"}} ставит,
		// {"detour":null} снимает; так же handshake_detour — jump-сервер узла
		// WARP. Нужна тестам с impair (SPEC 164 ядра):
		// повесить узлы на тестовый узел и снять.
		if !guardStateSchema(w, acc) {
			return
		}
		q := r.URL.Query()
		tag := strings.TrimSpace(q.Get("tag"))
		if tag == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "query parameter tag is required (folder optional)"})
			return
		}
		var req struct {
			Detour    json.RawMessage `json:"detour"`
			Handshake json.RawMessage `json:"handshake_detour"`
		}
		if err := decodeJSONBody(r, &req); err != nil || (len(req.Detour) == 0) == (len(req.Handshake) == 0) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body must have one of detour and handshake_detour: {\"tag\":…,\"folder\":…} to set or null to clear"})
			return
		}
		raw, name, field := req.Detour, "detour", stateedit.DetourField
		if len(req.Handshake) > 0 {
			raw, name, field = req.Handshake, "handshake_detour", stateedit.HandshakeDetourField
		}
		var ref *stateedit.DetourRef
		if string(raw) != "null" {
			var d struct {
				Tag    string `json:"tag"`
				Folder string `json:"folder"`
			}
			if err := json.Unmarshal(raw, &d); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": name + " must be {\"tag\":…,\"folder\":…} or null"})
				return
			}
			ref = &stateedit.DetourRef{Tag: d.Tag, Folder: d.Folder}
		}
		var out map[string]any
		if !s.editStateField(w, acc, field, func(st *state.State) error {
			var server any
			var set *state.NodeLink
			if name == "detour" {
				res, err := stateedit.SetServerDetour(st, s.editTemplate(), tag, q.Get("folder"), ref)
				if err != nil {
					return err
				}
				server, set = res, res.Detour
			} else {
				res, err := stateedit.SetHandshakeDetour(st, s.editTemplate(), tag, q.Get("folder"), ref)
				if err != nil {
					return err
				}
				server, set = res, res.HandshakeDetour
			}
			summary := fmt.Sprintf("servers: %q %s cleared", tag, name)
			if set != nil {
				summary = fmt.Sprintf("servers: %q %s → %q", tag, name, set.Tag)
			}
			out = map[string]any{"diff_summary": []string{summary}, "server": server}
			return nil
		}) {
			return
		}
		s.finishStateEdit(acc, out)
		writeJSON(w, http.StatusOK, out)

	case http.MethodDelete:
		if !guardStateSchema(w, acc) {
			return
		}
		q := r.URL.Query()
		tag := strings.TrimSpace(q.Get("tag"))
		if tag == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "query parameter tag is required (folder optional)"})
			return
		}
		var res *stateedit.DeleteServerResult
		var out map[string]any
		if !s.editState(w, acc, func(st *state.State) error {
			var err error
			res, err = stateedit.DeleteServer(st, tag, q.Get("folder"))
			if err != nil {
				return err
			}
			where := "root"
			if res.FolderID != "" {
				where = "folder " + res.FolderID
			}
			out = map[string]any{
				"diff_summary": []string{fmt.Sprintf("servers: -1 %q (%s), %d links removed, %d direction includes removed, %d dangling",
					res.Tag, where, len(res.LinksRemoved), len(res.DirectionsUpdated), len(res.Dangling))},
				"deleted": res,
			}
			return nil
		}) {
			return
		}
		s.finishStateEdit(acc, out)
		// Каталог состояния tailnet-узла — после сохранения (узел точно
		// удалён) и только у локального состояния: корень каталогов —
		// локальная машина, у профиля удалённой одноимённый каталог чужой.
		if acc.local && res.TailscaleStateDir != "" {
			config.RemoveTailscaleStateDir(res.TailscaleStateDir)
			// Под демоном каталог удалит демон по тегу после apply (SPEC 207).
			config.QueueTailscaleStateDelete("", res.Tag)
		}
		writeJSON(w, http.StatusOK, out)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET, POST, PATCH or DELETE required"})
	}
}

// ── /state/folders ───────────────────────────────────────────────

// addFolderReq — тело POST /state/folders; Enabled — как у addRuleReq.
type addFolderReq struct {
	Name    string `json:"name"`
	Enabled *bool  `json:"enabled"`
}

func (s *Server) handleStateFolders(w http.ResponseWriter, r *http.Request) {
	s.stateFoldersWith(w, r, s.localStateAccess(r))
}

func (s *Server) stateFoldersWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	switch r.Method {
	case http.MethodGet:
		st, err := acc.load()
		if err != nil {
			writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
			return
		}
		if ref := r.URL.Query().Get("folder"); ref != "" {
			folder, record, err := stateedit.GetFolder(st, ref)
			if err != nil {
				writeStateEditError(w, err)
				return
			}
			out := map[string]any{"folder": folder, "record": record}
			s.fillSourceTargets(acc, st, out)
			writeJSON(w, http.StatusOK, out)
			return
		}
		out := map[string]any{"folders": stateedit.ListFolders(st)}
		s.fillSourceTargets(acc, st, out)
		writeJSON(w, http.StatusOK, out)

	case http.MethodPost:
		if !guardStateSchema(w, acc) {
			return
		}
		var req addFolderReq
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		var out map[string]any
		if !s.editState(w, acc, func(st *state.State) error {
			folder, err := stateedit.AddFolder(st, req.Name, req.Enabled == nil || *req.Enabled)
			if err != nil {
				return err
			}
			out = map[string]any{
				"diff_summary": []string{fmt.Sprintf("folders: +1 %q (%s)", folder.Name, folder.ID)},
				"folder":       folder,
			}
			s.fillSourceTargets(acc, st, out)
			return nil
		}) {
			return
		}
		s.finishStateEdit(acc, out)
		writeJSON(w, http.StatusOK, out)

	case http.MethodDelete:
		if !guardStateSchema(w, acc) {
			return
		}
		q := r.URL.Query()
		ref := strings.TrimSpace(q.Get("folder"))
		if ref == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "query parameter folder is required (ULID or name)"})
			return
		}
		withNodes, err := boolParam(r, "with_nodes")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		keep, err := boolParam(r, "keep_servers")
		if err == nil && keep && withNodes {
			err = errors.New("send one of with_nodes and keep_servers: the first deletes the servers of the folder, the second moves them out of it")
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if keep {
			s.folderDeleteKeeping(w, acc, ref, q.Get("target"))
			return
		}
		var res *stateedit.DeleteFolderResult
		var out map[string]any
		if !s.editState(w, acc, func(st *state.State) error {
			var err error
			res, err = stateedit.DeleteFolder(st, s.editTemplate(), ref, withNodes, q.Get("target"))
			if err != nil {
				return err
			}
			out = map[string]any{
				"diff_summary": []string{fmt.Sprintf("folders: -1 %q (%s) with %d node(s), %d links removed, %d direction includes removed, %d dangling",
					res.Name, res.ID, len(res.NodesRemoved), len(res.LinksRemoved), len(res.DirectionsUpdated), len(res.Dangling))},
				"deleted": res,
			}
			return nil
		}) {
			return
		}
		s.finishStateEdit(acc, out)
		// Каталоги tailnet-узлов — как у DELETE /state/servers.
		if acc.local {
			for _, dir := range res.TailscaleStateDirs {
				config.RemoveTailscaleStateDir(dir)
			}
		}
		writeJSON(w, http.StatusOK, out)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET, POST or DELETE required"})
	}
}

// ── /state/rules (POST / DELETE) ─────────────────────────────────

// addRuleReq — тело POST /state/rules: запись правила v8. Enabled — указатель
// поверх поля записи (неглубокое поле перекрывает встроенное в encoding/json),
// чтобы отличить «не задано» (= true) от явного false.
type addRuleReq struct {
	state.Rule
	Enabled *bool `json:"enabled"`
}

// UnmarshalJSON — state.Rule has its own decoder (record field `resolve`),
// which the embedding would promote over Enabled: decode both explicitly.
func (q *addRuleReq) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &q.Rule); err != nil {
		return err
	}
	var e struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	q.Enabled = e.Enabled
	return nil
}

func (s *Server) stateRuleAddWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !guardStateSchema(w, acc) {
		return
	}
	var req addRuleReq
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	rule := req.Rule
	rule.Enabled = req.Enabled == nil || *req.Enabled
	var out map[string]any
	if !s.editState(w, s.coreChecked(acc, "body"), func(st *state.State) error {
		num, err := stateedit.AddRule(st, s.editTemplate(), s.recordVarDeclsFor(st), rule)
		if err != nil {
			return err
		}
		name := rule.Name
		if rule.Kind == state.RuleKindPreset {
			name = rule.Ref
		}
		out = map[string]any{
			"diff_summary": []string{fmt.Sprintf("rules: +1 %s %q at num %d, %d entries", rule.Kind, name, num, len(st.Rules))},
			"num":          num,
		}
		return nil
	}) {
		return
	}
	s.finishStateEdit(acc, out)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) stateRuleDeleteWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !guardStateSchema(w, acc) {
		return
	}
	q := r.URL.Query()
	sel := stateedit.RuleSelector{Name: q.Get("name"), Ref: q.Get("ref")}
	given := 0
	if raw := q.Get("num"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "num must be an integer"})
			return
		}
		sel.Num = &n
		given++
	}
	if sel.Name != "" {
		given++
	}
	if sel.Ref != "" {
		given++
	}
	if given != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "exactly one of query parameters num, name, ref is required"})
		return
	}
	var out map[string]any
	if !s.editState(w, acc, func(st *state.State) error {
		removed, err := stateedit.DeleteRule(st, s.editTemplate(), sel)
		if err != nil {
			return err
		}
		num := 0
		if removed.Num != nil {
			num = *removed.Num
		}
		name := removed.Name
		if removed.Kind == state.RuleKindPreset {
			name = removed.Ref
		}
		out = map[string]any{
			"diff_summary": []string{fmt.Sprintf("rules: -1 %s %q (num %d), %d entries", removed.Kind, name, num, len(st.Rules))},
			"deleted":      removed,
		}
		return nil
	}) {
		return
	}
	s.finishStateEdit(acc, out)
	writeJSON(w, http.StatusOK, out)
}

// ── /state/dns/servers ───────────────────────────────────────────

// addDNSServerReq — тело POST /state/dns/servers; Enabled — как у addRuleReq.
type addDNSServerReq struct {
	state.DNSServer
	Enabled *bool `json:"enabled"`
}

func (s *Server) handleStateDNSServers(w http.ResponseWriter, r *http.Request) {
	s.stateDNSServersWith(w, r, s.localStateAccess(r))
}

func (s *Server) stateDNSServersWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	switch r.Method {
	case http.MethodPost:
		if !guardStateSchema(w, acc) {
			return
		}
		var req addDNSServerReq
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		srv := req.DNSServer
		srv.Enabled = req.Enabled == nil || *req.Enabled
		var out map[string]any
		if !s.editState(w, s.coreChecked(acc, "body"), func(st *state.State) error {
			if err := stateedit.AddDNSServer(st, s.editTemplate(), srv); err != nil {
				return err
			}
			added := st.DNS.Servers[len(st.DNS.Servers)-1]
			out = map[string]any{
				"diff_summary": []string{fmt.Sprintf("dns.servers: +1 %q, %d entries", added.Tag, len(st.DNS.Servers))},
				"tag":          added.Tag,
			}
			return nil
		}) {
			return
		}
		s.finishStateEdit(acc, out)
		writeJSON(w, http.StatusOK, out)

	case http.MethodDelete:
		if !guardStateSchema(w, acc) {
			return
		}
		tag := strings.TrimSpace(r.URL.Query().Get("tag"))
		if tag == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "query parameter tag is required"})
			return
		}
		var out map[string]any
		if !s.editState(w, acc, func(st *state.State) error {
			res, err := s.dnsEditor(st).DeleteServer(tag, r.URL.Query().Get("target"))
			if err != nil {
				return err
			}
			out = map[string]any{
				"diff_summary": []string{fmt.Sprintf("dns.servers: -1 %q, %d entries", res.Tag, len(st.DNS.Servers))},
				"deleted":      res,
			}
			return nil
		}) {
			return
		}
		s.finishStateEdit(acc, out)
		writeJSON(w, http.StatusOK, out)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST or DELETE required"})
	}
}

// ── /state/dns/rules (POST / DELETE) ─────────────────────────────

// addDNSRuleReq — тело POST /state/dns/rules: одно DNS-правило sing-box.
type addDNSRuleReq struct {
	Rule map[string]interface{} `json:"rule"`
}

func (s *Server) stateDNSRuleAddWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !guardStateSchema(w, acc) {
		return
	}
	var req addDNSRuleReq
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	var out map[string]any
	if !s.editState(w, s.coreChecked(acc, "rule"), func(st *state.State) error {
		idx, err := stateedit.AddDNSRule(st, req.Rule)
		if err != nil {
			return err
		}
		out = map[string]any{
			"diff_summary": []string{fmt.Sprintf("dns.rules: +1 at #%d, %d entries", idx, len(st.DNS.Rules))},
			"index":        idx,
			"key":          stateedit.ListDNSRules(st)[idx].Key,
		}
		return nil
	}) {
		return
	}
	s.finishStateEdit(acc, out)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) stateDNSRuleDeleteWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !guardStateSchema(w, acc) {
		return
	}
	key := r.URL.Query().Get("key")
	idx, err := strconv.Atoi(r.URL.Query().Get("index"))
	if (key == "") == (err != nil) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "exactly one of query parameters key, index (integer) is required"})
		return
	}
	var out map[string]any
	if !s.editState(w, acc, func(st *state.State) error {
		var removed state.DNSRule
		where := key
		var err error
		if key != "" {
			removed, err = stateedit.DeleteDNSRule(st, key)
		} else {
			where = fmt.Sprintf("#%d", idx)
			removed, err = stateedit.DeleteDNSRuleAt(st, idx)
		}
		if err != nil {
			return err
		}
		out = map[string]any{
			"diff_summary": []string{fmt.Sprintf("dns.rules: -1 %s, %d entries", where, len(st.DNS.Rules))},
			"deleted":      removed,
		}
		return nil
	}) {
		return
	}
	s.finishStateEdit(acc, out)
	writeJSON(w, http.StatusOK, out)
}

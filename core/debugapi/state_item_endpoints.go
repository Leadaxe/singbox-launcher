// File state_item_endpoints.go — одна запись состояния: включить и выключить,
// прочитать, изменить, передвинуть, удалить (SPEC 223, волна A).
//
// Включить и выключить любую вещь — одной формой: PATCH <путь вещи>/enabled с
// тем же адресом в запросе, что у её DELETE, и телом {"enabled": bool}. Путь
// отдельный, потому что класс команды принадлежит паре «метод и путь»: у
// правил и DNS-правил PATCH самого пути заменяет весь список.
//
// Смысл операций — core/stateedit, обвязка — та же, что у
// state_crud_endpoints.go. Каждая строка таблицы заводится дважды: для этого
// компьютера и для профиля подключённой машины.
package debugapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

type stateHandler func(w http.ResponseWriter, r *http.Request, acc stateAccess)

// stateItemRows — строки этой группы; путь — от /state.
func (s *Server) stateItemRows() []struct {
	method, path, class, summary string
	handle                       stateHandler
} {
	return []struct {
		method, path, class, summary string
		handle                       stateHandler
	}{
		{"PATCH", "/rules/enabled", ClassChange, "Switch one rule on or off (?num=|name=|ref=)", s.enabledWith(s.enableRule)},
		{"GET", "/rule", ClassRead, "One routing rule with the fields of its window (?num=|name=|ref=)", s.ruleGet},
		{"PATCH", "/rule", ClassChange, "Change one routing rule (?num=|name=|ref=)", s.rulePatch},
		{"POST", "/rules/move", ClassChange, "Move a routing rule", s.ruleMove},
		{"POST", "/rules/convert", ClassDangerous, "Turn a preset rule into your own rules (?num=|ref=)", s.ruleConvert},
		{"POST", "/rules/import/preview", ClassRead, "What a rules link would add", s.rulesLinkPreview},
		{"POST", "/rules/import", ClassChange, "Add rules from a link", s.rulesLinkImport},
		{"PATCH", "/servers/enabled", ClassChange, "Switch one server on or off (?tag=&folder=)", s.enabledWith(enableNode(state.SourceKindServer, "server"))},
		{"PATCH", "/servers/certificate", ClassChange, "Fix the certificate of an OpenConnect server (?tag=&folder=)", s.certificatePatch},
		{"POST", "/servers/copy", ClassChange, "Copy one server, its key stays here (?tag=&folder=)", s.serverCopy},
		{"POST", "/servers/move", ClassChange, "Move one server to a folder or out of folders (?tag=&folder=)", s.serverMove},
		{"POST", "/folders/fill", ClassChange, "Put the nodes of a subscription into a folder (?folder=)", s.folderFill},
		{"POST", "/folders/copy", ClassChange, "Copy a folder with its servers (?folder=)", s.folderCopy},
		{"POST", "/folders/reorder", ClassChange, "Set the order of the members of a folder (?folder=)", s.reorderWith(reorderFolderNodes)},
		{"PATCH", "/folders", ClassChange, "Change a folder: name, tag prefix and postfix, group, detour (?folder=)", s.folderPatch},
		{"PATCH", "/folders/enabled", ClassChange, "Switch a folder on or off (?folder=)", s.enabledWith(enableFolder)},

		{"GET", "/subscriptions", ClassRead, "List subscriptions; ?subscription= — one with its nodes", s.subscriptionsGet},
		{"POST", "/subscriptions", ClassChange, "Add a subscription", s.subscriptionAdd},
		{"PATCH", "/subscriptions", ClassChange, "Change a subscription: address, interval, name, prefix, group, detour, identity, import rules (?subscription=)", s.subscriptionPatch},
		{"POST", "/subscriptions/refresh", ClassChange, "Download one subscription again (?subscription=&wait=)", s.subscriptionRefresh},
		{"DELETE", "/subscriptions", ClassDangerous, "Delete a subscription with its nodes (?subscription=)", s.subscriptionDelete},
		{"PATCH", "/subscriptions/enabled", ClassChange, "Switch a subscription on or off (?subscription=)", s.enabledWith(enableSubscription)},

		{"GET", "/sources", ClassRead, "Everything of the Sources tab in its order: servers, folders, subscriptions, chains, groups", sourcesGet},
		{"POST", "/sources/reorder", ClassChange, "Set the order of the Sources tab", s.reorderWith(reorderSources)},

		{"GET", "/chains", ClassRead, "List chains; ?tag=&folder= — one", s.chainsGet},
		{"POST", "/chains", ClassChange, "Add a chain", s.chainAdd},
		{"PATCH", "/chains", ClassChange, "Change one chain (?tag=&folder=)", s.chainPatch},
		{"DELETE", "/chains", ClassDangerous, "Delete a chain (?tag=&folder=&target=)", s.nodeDelete(state.SourceKindChain, "chain")},
		{"PATCH", "/chains/enabled", ClassChange, "Switch a chain on or off (?tag=&folder=)", s.enabledWith(enableNode(state.SourceKindChain, "chain"))},

		{"GET", "/groups", ClassRead, "List auto groups made by hand; ?tag=&folder= — one", s.nodesGet(state.SourceKindAuto, "group")},
		{"POST", "/groups", ClassChange, "Add an auto group", s.groupAdd},
		{"PATCH", "/groups", ClassChange, "Change one auto group (?tag=)", s.groupPatch},
		{"DELETE", "/groups", ClassDangerous, "Delete an auto group (?tag=&folder=&target=)", s.nodeDelete(state.SourceKindAuto, "group")},
		{"PATCH", "/groups/enabled", ClassChange, "Switch an auto group on or off (?tag=&folder=)", s.enabledWith(enableNode(state.SourceKindAuto, "group"))},

		{"GET", "/directions", ClassRead, "List Directions; ?tag= — one", s.directionsGet},
		{"POST", "/directions", ClassChange, "Add a Direction", s.directionAdd},
		{"PATCH", "/directions", ClassChange, "Change one Direction (?tag=)", s.directionPatch},
		{"DELETE", "/directions", ClassDangerous, "Delete a Direction (?tag=&target=)", s.directionDelete},
		{"PATCH", "/directions/enabled", ClassChange, "Switch a Direction on or off (?tag=)", s.enabledWith(s.enableDirection)},

		{"POST", "/directions/reorder", ClassChange, "Set the order of Directions", s.reorderWith(reorderDirections)},
		{"POST", "/directions/restore", ClassChange, "Bring back deleted Directions of the template (?tag=)", s.directionsRestore},

		{"GET", "/route", ClassRead, "The default Direction: where traffic without a rule goes", s.routeGet},
		{"PATCH", "/route", ClassChange, "Set the default Direction", s.routePatch},

		{"POST", "/rules/update-sets", ClassChange, "Download the rule sets of the rules again now", s.ruleSetsUpdate},
		{"POST", "/dns/cache/clear", ClassChange, "Drop the cached DNS answers of the running core", s.dnsCacheClear},
		{"GET", "/vars", ClassRead, "Fields of the Settings, Target and DNS tabs with their values; ?name= — one", s.varsGet},
		{"PATCH", "/vars", ClassChange, "Change fields of the Settings, Target and DNS tabs, several at once", s.varsPatch},

		{"GET", "/saved", ClassRead, "Saved states of the Configurator and the current one", s.savedStatesGet},
		{"POST", "/saved", ClassChange, "Save the current settings under a name", s.savedStateAdd},
		{"DELETE", "/saved", ClassDangerous, "Delete a saved state (?name=)", s.savedStateDelete},
		{"POST", "/saved/load", ClassDangerous, "Replace all settings with a saved state", s.savedStateLoad},
		{"POST", "/new", ClassDangerous, "Replace all settings with the ones of the template, without servers", s.stateNew},
		{"POST", "/copy-from", ClassDangerous, "Replace all settings with the ones of a machine or of this computer", s.stateCopyFrom},

		{"GET", "/mixins", ClassRead, "List mixins in the order they are applied; ?id= — one", mixinsGet},
		{"POST", "/mixins", ClassChange, "Add a mixin to the end of the list", s.mixinAdd},
		{"PATCH", "/mixins", ClassChange, "Change one mixin (?id=)", s.mixinPatch},
		{"DELETE", "/mixins", ClassDangerous, "Delete a mixin (?id=)", s.mixinDelete},
		{"POST", "/mixins/reorder", ClassChange, "Set the order of mixins", s.mixinReorder},

		{"GET", "/dns/servers", ClassRead, "List DNS servers with who uses them; ?tag= — one", s.dnsServersGet},
		{"PATCH", "/dns/servers", ClassChange, "Change one DNS server (?tag=)", s.dnsServerPatch},
		{"PATCH", "/dns/servers/enabled", ClassChange, "Switch a DNS server on or off (?tag=&target=)", s.enabledWith(s.enableDNSServer)},
		{"GET", "/dns/servers/template", ClassRead, "DNS servers of the template: which are in the list", s.dnsTemplateGet},
		{"POST", "/dns/servers/template", ClassChange, "Bring back DNS servers of the template, or copy one", s.dnsTemplateAdd},

		{"GET", "/dns/rule", ClassRead, "One DNS rule (?key=)", dnsRuleGet},
		{"PATCH", "/dns/rule", ClassChange, "Change one DNS rule (?key=)", s.dnsRulePatch},
		{"PATCH", "/dns/rules/enabled", ClassChange, "Switch a DNS rule on or off (?key=|index=)", s.enabledWith(enableDNSRule)},
		{"POST", "/dns/rules/move", ClassChange, "Move a DNS rule", s.dnsRuleMove},
	}
}

func (s *Server) stateItemEndpoints() []apiEndpoint {
	eps := []apiEndpoint{{"GET", "/state/mixins/preview", ClassRead, true, "What one mixin does to the config (?id=)", s.mixinPreview}}
	for _, row := range s.stateItemRows() {
		handle := row.handle
		eps = append(eps, apiEndpoint{row.method, "/state" + row.path, row.class, true, row.summary,
			func(w http.ResponseWriter, r *http.Request) { handle(w, r, s.localStateAccess(r)) }})
	}
	return eps
}

// remoteStateItemEndpoints — те же команды над профилем машины; любое
// изменение на ней — ClassDangerous.
func (s *Server) remoteStateItemEndpoints() []apiEndpoint {
	var eps []apiEndpoint
	for _, row := range s.stateItemRows() {
		handle, class := row.handle, row.class
		if class == ClassChange {
			class = ClassDangerous
		}
		eps = append(eps, apiEndpoint{row.method, remoteMachinePrefix + "/state" + row.path, class, true, "Machine: " + row.summary,
			func(w http.ResponseWriter, r *http.Request) {
				if id, ok := s.remoteMachineID(w, r); ok {
					handle(w, r, s.machineStateAccess(id))
				}
			}})
	}
	return eps
}

// methodAllowed — путь обслуживает только method; иначе ответ 405 уже написан.
func methodAllowed(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": method + " required"})
	return false
}

// readState — состояние для чтения; false — ответ с ошибкой уже написан.
func readState(w http.ResponseWriter, r *http.Request, acc stateAccess) (*state.State, bool) {
	if !methodAllowed(w, r, http.MethodGet) {
		return nil, false
	}
	st, err := acc.load()
	if err != nil {
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
		return nil, false
	}
	return st, true
}

// change — исход правки одной записи: что отдать и одна строка о сделанном.
type change struct {
	out     map[string]any
	summary string
	changed bool
	// saved — что сделать, когда правка записана, до пересборки.
	saved func()
	// status — код ответа; 0 — 200.
	status int
}

// changeItem — общий ход изменяющей команды: гейт схемы, правка под
// блокировкой файла, пересборка. Ничего не изменилось — файл не
// переписывается и конфиг не пересобирается. false — отказ уже написан.
func (s *Server) changeItem(w http.ResponseWriter, acc stateAccess, edit func(st *state.State) (change, error)) bool {
	return s.changeItemField(w, acc, enabledField, edit)
}

// changeItemField — changeItem; field — поле запроса, к которому относится отказ
// из-за круга (stateedit.WatchLinks).
func (s *Server) changeItemField(w http.ResponseWriter, acc stateAccess, field string, edit func(st *state.State) (change, error)) bool {
	return s.changeItemBy(w, acc, edit, func(run func(st *state.State) error) bool {
		return s.editStateField(w, acc, field, run)
	})
}

// changeItemBy — changeItem, где правку под блокировкой выполняет apply.
func (s *Server) changeItemBy(w http.ResponseWriter, acc stateAccess, edit func(st *state.State) (change, error), apply func(run func(st *state.State) error) bool) bool {
	if !guardStateSchema(w, acc) {
		return false
	}
	var res change
	if !apply(func(st *state.State) error {
		folds := stateedit.WatchFolds(st, s.editTemplate())
		var err error
		if res, err = edit(st); err != nil {
			return err
		}
		if !res.changed {
			s.fillSourceTargets(acc, st, res.out)
			return state.ErrUnchanged
		}
		if notices := folds.Notices(st, false); len(notices) > 0 {
			said, _ := res.out["warnings"].([]string)
			res.out["warnings"] = append(append([]string(nil), said...), notices...)
		}
		s.fillSourceTargets(acc, st, res.out)
		return nil
	}) {
		return false
	}
	if res.changed {
		if res.saved != nil {
			res.saved()
		}
		res.out["diff_summary"] = []string{res.summary}
		s.finishStateEdit(acc, res.out)
	} else {
		res.out["ok"], res.out["config_rebuilt"] = true, false
	}
	res.out["changed"] = res.changed
	status := res.status
	if status == 0 {
		status = http.StatusOK
	}
	writeJSON(w, status, res.out)
	return true
}

// ── Включить и выключить ─────────────────────────────────────────

// enabledField — поле тела этих команд; только включение и замыкает круг среди
// команд changeItem.
const enabledField = "enabled"

type enableOp func(st *state.State, q url.Values, on bool) (change, error)

// enabledWith — PATCH <вещь>/enabled с телом {"enabled": bool}. С ?dry_run=1
// ничего не пишется: ответ говорит, изменится ли вещь, а отказ — тот же, что у
// настоящего вызова, кроме слов ядра: его спрашивает только настоящий. Так
// карточка AI-чата узнаёт, предлагать ли «Выключить».
func (s *Server) enabledWith(op enableOp) stateHandler {
	return func(w http.ResponseWriter, r *http.Request, acc stateAccess) {
		if !methodAllowed(w, r, http.MethodPatch) {
			return
		}
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := decodeJSONBody(r, &req); err != nil || req.Enabled == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": `body must be {"enabled": true} or {"enabled": false}`})
			return
		}
		q := r.URL.Query()
		if q.Get("dry_run") == "1" {
			s.tryItem(w, acc, func(st *state.State) (change, error) { return op(st, q, *req.Enabled) })
			return
		}
		// Негодный сервер включаемой папки или подписки выключит сборка, остальные
		// работают; ответ его называет.
		container, out := "", map[string]any(nil)
		if !*req.Enabled {
			acc = s.withoutCoreCheck(acc) // выключить можно всегда
		} else {
			acc = s.coreCheckedNodes(acc, enabledField, ownNodes{
				has: func(l state.NodeLink) bool { return container != "" && l.FolderID == container },
				rejected: func(_ *state.State, list []RejectedNode) error {
					rows := make([]map[string]string, len(list))
					for i, n := range list {
						rows[i] = map[string]string{"tag": n.Link.Tag, "reason": n.Reason}
					}
					out["core_rejected"] = rows
					return nil
				},
			})
		}
		s.changeItem(w, acc, func(st *state.State) (change, error) {
			c, err := op(st, q, *req.Enabled)
			out = c.out
			if v, ok := c.out["folder"].(stateedit.FolderView); ok {
				container = v.ID
			}
			if v, ok := c.out["subscription"].(stateedit.SubscriptionView); ok {
				container = v.ID
			}
			return c, err
		})
	}
}

// tryItem выполняет правку над прочитанной копией состояния и ничего не пишет.
func (s *Server) tryItem(w http.ResponseWriter, acc stateAccess, edit func(st *state.State) (change, error)) {
	if !guardStateSchema(w, acc) {
		return
	}
	st, err := acc.load()
	if err != nil {
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
		return
	}
	links := stateedit.WatchLinks(st, s.editTemplate(), enabledField)
	res, err := edit(st)
	if err == nil {
		err = links.Check(st)
	}
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	s.fillSourceTargets(acc, st, res.out)
	res.out["ok"], res.out["dry_run"], res.out["changed"] = true, true, res.changed
	writeJSON(w, http.StatusOK, res.out)
}

func switched(key string, view any, name string, on, changed bool) change {
	word := "off"
	if on {
		word = "on"
	}
	return change{out: map[string]any{key: view}, summary: fmt.Sprintf("%s %q: switched %s", key, name, word), changed: changed}
}

func (s *Server) enableRule(st *state.State, q url.Values, on bool) (change, error) {
	sel, err := ruleSelector(q)
	if err != nil {
		return change{}, err
	}
	rule, changed, err := stateedit.SetRuleEnabled(st, s.editTemplate(), sel, on)
	if err != nil {
		return change{}, err
	}
	return switched("rule", rule, ruleTitle(rule), on, changed), nil
}

func enableNode(kind state.SourceKind, key string) enableOp {
	return func(st *state.State, q url.Values, on bool) (change, error) {
		node, changed, err := stateedit.SetNodeEnabled(st, kind, q.Get("tag"), q.Get("folder"), on)
		if err != nil {
			return change{}, err
		}
		return switched(key, node, node.Tag, on, changed), nil
	}
}

func enableFolder(st *state.State, q url.Values, on bool) (change, error) {
	folder, changed, err := stateedit.SetFolderEnabled(st, q.Get("folder"), on)
	if err != nil {
		return change{}, err
	}
	return switched("folder", folder, folder.Name, on, changed), nil
}

func enableSubscription(st *state.State, q url.Values, on bool) (change, error) {
	sub, changed, err := stateedit.SetSubscriptionEnabled(st, q.Get("subscription"), on)
	if err != nil {
		return change{}, err
	}
	return switched("subscription", sub, sub.Name, on, changed), nil
}

func (s *Server) enableDirection(st *state.State, q url.Values, on bool) (change, error) {
	d, changed, err := stateedit.SetDirectionEnabled(st, s.editTemplate(), q.Get("tag"), on)
	if err != nil {
		return change{}, err
	}
	return switched("direction", d, d.Tag, on, changed), nil
}

func (s *Server) enableDNSServer(st *state.State, q url.Values, on bool) (change, error) {
	res, err := s.dnsEditor(st).SetServerEnabled(q.Get("tag"), on, q.Get("target"))
	if err != nil {
		return change{}, err
	}
	c := switched("server", res.Server, res.Server.Tag, on, res.Changed)
	dnsServerExtras(c.out, res)
	return c, nil
}

func enableDNSRule(st *state.State, q url.Values, on bool) (change, error) {
	key := q.Get("key")
	if raw := q.Get("index"); key == "" && raw != "" {
		// Тот же адрес, что у DELETE /state/dns/rules.
		rules := stateedit.ListDNSRules(st)
		i, err := strconv.Atoi(raw)
		if err != nil {
			return change{}, &stateedit.FieldError{Field: "index", Msg: "index must be an integer"}
		}
		if i < 0 || i >= len(rules) {
			return change{}, fmt.Errorf("dns rule #%d: %w", i, stateedit.ErrNotFound)
		}
		key = rules[i].Key
	}
	rule, changed, err := stateedit.SetDNSRuleEnabled(st, key, on)
	if err != nil {
		return change{}, err
	}
	return switched("rule", rule, rule.Key, on, changed), nil
}

// ── Подписки ─────────────────────────────────────────────────────

func (s *Server) subscriptionsGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	ref := r.URL.Query().Get("subscription")
	if ref == "" {
		out := map[string]any{"subscriptions": stateedit.ListSubscriptions(st)}
		s.fillSourceTargets(acc, st, out)
		writeJSON(w, http.StatusOK, out)
		return
	}
	view, record, err := stateedit.GetSubscription(st, ref)
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	rows, stale := s.nodeStates(acc, st)
	nodes := []stateedit.NodeState{}
	for _, row := range rows {
		if row.FolderID == view.ID {
			nodes = append(nodes, row)
		}
	}
	out := map[string]any{"subscription": view, "nodes": nodes, "record": record, "config_stale": stale}
	s.fillSourceTargets(acc, st, out)
	writeJSON(w, http.StatusOK, out)
}

// addSubscriptionReq — тело POST /state/subscriptions.
type addSubscriptionReq struct {
	URL                 string  `json:"url"`
	Name                string  `json:"name"`
	TagPrefix           *string `json:"tag_prefix"`
	UpdateIntervalHours int     `json:"update_interval_hours"`
	Enabled             *bool   `json:"enabled"`
}

func (s *Server) subscriptionAdd(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	var req addSubscriptionReq
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		sub, err := stateedit.AddSubscription(st, stateedit.AddSubscriptionRequest{
			URL: req.URL, Name: req.Name, TagPrefix: req.TagPrefix,
			UpdateIntervalHours: req.UpdateIntervalHours, Enabled: req.Enabled == nil || *req.Enabled,
		})
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"subscription": sub}, summary: fmt.Sprintf("subscriptions: +1 (%s)", sub.ID), changed: true}, nil
	})
}

func (s *Server) subscriptionDelete(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	var res *stateedit.DeleteFolderResult
	done := s.changeItem(w, acc, func(st *state.State) (change, error) {
		var err error
		q := r.URL.Query()
		if res, err = stateedit.DeleteSubscription(st, s.editTemplate(), q.Get("subscription"), q.Get("target")); err != nil {
			return change{}, err
		}
		return change{
			out:     map[string]any{"deleted": res},
			summary: fmt.Sprintf("subscriptions: -1 %q (%s) with %d node(s)", res.Name, res.ID, len(res.NodesRemoved)),
			changed: true,
		}, nil
	})
	// Каталоги tailnet-узлов — как у DELETE /state/folders.
	if done && acc.local {
		for _, dir := range res.TailscaleStateDirs {
			config.RemoveTailscaleStateDir(dir)
		}
	}
}

// ── Цепочки и авто-группы ────────────────────────────────────────

// placedNode — цепочка или авто-группа и её место в конфиге.
type placedNode struct {
	stateedit.NodeDetail
	stateedit.InConfig
}

func (s *Server) nodesGet(kind state.SourceKind, key string) stateHandler {
	return func(w http.ResponseWriter, r *http.Request, acc stateAccess) {
		st, ok := readState(w, r, acc)
		if !ok {
			return
		}
		q := r.URL.Query()
		if q.Get("tag") == "" {
			list := stateedit.ListNodes(st, kind)
			if kind == state.SourceKindAuto {
				stateedit.FillBrokenMembers(st, s.editTemplate(), list)
			}
			out := make([]any, len(list))
			rows, stale := s.nodeStates(acc, st)
			for i, v := range list {
				out[i] = placedNode{v, takePlace(rows, v.ServerView)}
			}
			if kind == state.SourceKindAuto {
				for _, v := range stateedit.FoldGroups(st) {
					out = append(out, v)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{key + "s": out, "config_stale": stale})
			return
		}
		if kind == state.SourceKindAuto && q.Get("folder") == "" {
			if view, record, ok := stateedit.FoldGroup(st, q.Get("tag")); ok {
				writeJSON(w, http.StatusOK, map[string]any{key: view, "record": record})
				return
			}
		}
		view, record, err := stateedit.GetNode(st, kind, q.Get("tag"), q.Get("folder"))
		if err != nil {
			writeStateEditError(w, err)
			return
		}
		if kind == state.SourceKindAuto {
			one := []stateedit.NodeDetail{view}
			stateedit.FillBrokenMembers(st, s.editTemplate(), one)
			view = one[0]
		}
		rows, stale := s.nodeStates(acc, st)
		writeJSON(w, http.StatusOK, map[string]any{key: placedNode{view, takePlace(rows, view.ServerView)}, "record": record, "config_stale": stale})
	}
}

// takePlace — место узла v; тёзки забирают свои строки по порядку.
func takePlace(rows []stateedit.NodeState, v stateedit.ServerView) stateedit.InConfig {
	for i := range rows {
		if r := &rows[i]; r.Source >= 0 && r.Tag == v.Tag && r.Kind == v.Kind && r.FolderID == v.FolderID {
			r.Source = -1
			return r.InConfig
		}
	}
	return stateedit.InConfig{}
}

func (s *Server) nodeDelete(kind state.SourceKind, key string) stateHandler {
	return func(w http.ResponseWriter, r *http.Request, acc stateAccess) {
		q := r.URL.Query()
		s.changeItem(w, acc, func(st *state.State) (change, error) {
			res, err := stateedit.DeleteNode(st, s.editTemplate(), kind, q.Get("tag"), q.Get("folder"), q.Get("target"))
			if err != nil {
				return change{}, err
			}
			return change{out: map[string]any{"deleted": res}, summary: fmt.Sprintf("%ss: -1 %q", key, res.Tag), changed: true}, nil
		})
	}
}

// readGroupBody — тело POST и PATCH /state/groups. false — ответ 400 уже написан.
func readGroupBody(w http.ResponseWriter, r *http.Request) (stateedit.GroupRequest, bool) {
	var req struct {
		Tag      *string         `json:"tag"`
		Enabled  *bool           `json:"enabled"`
		Members  json.RawMessage `json:"members"`
		Strategy json.RawMessage `json:"strategy"`
	}
	out := stateedit.GroupRequest{}
	strict := func(name string, raw json.RawMessage, dst any) error {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(dst); err != nil {
			return fmt.Errorf("%s: %w", name, stateedit.PlainJSON(err))
		}
		return nil
	}
	err := decodeJSONBody(r, &req)
	out.Tag, out.Enabled = req.Tag, req.Enabled
	if err == nil && len(req.Members) > 0 {
		list := []state.NodeLink(nil)
		if err = strict("members", req.Members, &list); err == nil && list == nil {
			err = errors.New("members must be a list")
		}
		out.Members = &list
	}
	switch {
	case err != nil || len(req.Strategy) == 0:
	case string(req.Strategy) == "null":
		out.Strategy = stateedit.ResetGroupStrategy()
	default:
		out.Strategy = &stateedit.AutoSelectRequest{}
		err = strict("strategy", req.Strategy, out.Strategy)
	}
	if err == nil && out == (stateedit.GroupRequest{}) {
		err = errors.New("send at least one of tag, enabled, members, strategy")
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return out, false
	}
	return out, true
}

// changeGroup — changeItem для правки группы: круги она проверяет сама, потому что
// переименованный круг читался бы новым.
func (s *Server) changeGroup(w http.ResponseWriter, acc stateAccess, edit func(st *state.State) (change, error)) {
	s.changeItemBy(w, acc, edit, func(run func(st *state.State) error) bool { return s.editStateChecked(w, acc, run) })
}

func (s *Server) groupAdd(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	req, ok := readGroupBody(w, r)
	if !ok {
		return
	}
	s.changeGroup(w, acc, func(st *state.State) (change, error) {
		group, err := stateedit.AddGroup(st, s.editTemplate(), req)
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"group": group}
		if note := stateedit.ReadyFoldNote(st, group.Members); note != "" {
			out["note"] = note
		}
		return change{out: out, summary: fmt.Sprintf("groups: +1 %q", group.Tag), changed: true}, nil
	})
}

func (s *Server) groupPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	req, ok := readGroupBody(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	s.changeGroup(w, acc, func(st *state.State) (change, error) {
		group, changed, err := stateedit.PatchGroup(st, s.editTemplate(), q.Get("tag"), q.Get("folder"), req)
		if err != nil {
			return change{}, err
		}
		summary := fmt.Sprintf("groups: %q changed", group.Tag)
		if old := strings.TrimSpace(q.Get("tag")); old != group.Tag {
			summary = fmt.Sprintf("groups: %q changed, now %q", old, group.Tag)
		}
		return change{out: map[string]any{"group": group}, summary: summary, changed: changed}, nil
	})
}

// ── Направления ──────────────────────────────────────────────────

func (s *Server) directionsGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	built, groups := s.builtConfigOf(acc, st)
	exits := exitsSource{groups: groups}
	if acc.local && s.facade.IsRunning() {
		exits.lookup = services.GroupLookup(s.facade.LocalTransport())
	}
	tag := r.URL.Query().Get("tag")
	if tag == "" {
		list := stateedit.ListDirections(st, s.editTemplate())
		rows := make([]directionRow, len(list))
		for i, v := range list {
			rows[i] = exits.row(v, listedExits)
		}
		writeJSON(w, http.StatusOK, map[string]any{"directions": rows, "config_stale": built.Stale})
		return
	}
	view, body, err := stateedit.GetDirection(st, s.editTemplate(), tag)
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"direction": exits.row(view, listedExitsOne), "body": body, "config_stale": built.Stale})
}

func (s *Server) directionDelete(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	q := r.URL.Query()
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		res, err := stateedit.DeleteDirection(st, s.editTemplate(), q.Get("tag"), q.Get("target"))
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"deleted": res}, summary: fmt.Sprintf("directions: -1 %q", res.Tag), changed: true}, nil
	})
}

// ── DNS ──────────────────────────────────────────────────────────

func (s *Server) dnsEditor(st *state.State) *stateedit.DNSEditor {
	return stateedit.NewDNSEditor(st, s.editTemplate(), s.recordVarDeclsFor(st))
}

func dnsServerExtras(out map[string]any, res *stateedit.DNSServerChange) {
	if res.Moved != nil {
		out["moved"] = res.Moved
	}
	if len(res.AlsoEnabled) > 0 {
		out["also_enabled"] = res.AlsoEnabled
	}
}

func (s *Server) dnsServersGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	tag := r.URL.Query().Get("tag")
	if tag == "" {
		writeJSON(w, http.StatusOK, map[string]any{"servers": s.dnsEditor(st).Servers()})
		return
	}
	srv, err := s.dnsEditor(st).Server(tag)
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"server": srv})
}

// decodeBodyPatch — поле body правки: объект, но не null.
func decodeBodyPatch(raw json.RawMessage) (map[string]interface{}, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, errors.New("body must be an object")
	}
	return out, nil
}

func (s *Server) dnsServerPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	var req struct {
		Kind    *string            `json:"kind"`
		Ref     *string            `json:"ref"`
		Enabled *bool              `json:"enabled"`
		Tag     *string            `json:"tag"`
		Body    json.RawMessage    `json:"body"`
		Vars    map[string]*string `json:"vars"`
	}
	err := decodeJSONBody(r, &req)
	var body map[string]interface{}
	if err == nil {
		body, err = decodeBodyPatch(req.Body)
	}
	if err == nil && req.Kind == nil && req.Ref == nil && req.Enabled == nil && req.Tag == nil && body == nil && req.Vars == nil {
		err = errors.New("nothing to change: send enabled, tag, body or vars")
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	q := r.URL.Query()
	field := "body"
	if body == nil && req.Vars != nil {
		field = "vars"
	}
	s.changeItem(w, s.coreChecked(acc, field), func(st *state.State) (change, error) {
		res, err := s.dnsEditor(st).PatchServer(q.Get("tag"), stateedit.DNSServerPatch{
			Kind: req.Kind, Ref: req.Ref,
			Enabled: req.Enabled, Tag: req.Tag, Body: body, Vars: req.Vars, Target: strings.TrimSpace(q.Get("target")),
		})
		if err != nil {
			return change{}, err
		}
		c := change{out: map[string]any{"server": res.Server}, summary: fmt.Sprintf("dns.servers: %q changed", res.Server.Tag), changed: res.Changed}
		dnsServerExtras(c.out, res)
		return c, nil
	})
}

func dnsRuleGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	rule, err := stateedit.GetDNSRule(st, r.URL.Query().Get("key"))
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (s *Server) dnsRulePatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	var req struct {
		Kind    *string         `json:"kind"`
		ID      *string         `json:"id"`
		Ref     *string         `json:"ref"`
		Enabled *bool           `json:"enabled"`
		Name    *string         `json:"name"`
		Body    json.RawMessage `json:"body"`
	}
	err := decodeJSONBody(r, &req)
	var body map[string]interface{}
	if err == nil {
		body, err = decodeBodyPatch(req.Body)
	}
	if err == nil && req.Kind == nil && req.ID == nil && req.Ref == nil && req.Enabled == nil && req.Name == nil && body == nil {
		err = errors.New("nothing to change: send enabled, name or body")
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	s.changeItem(w, s.coreChecked(acc, "body"), func(st *state.State) (change, error) {
		rule, changed, err := s.dnsEditor(st).PatchRule(r.URL.Query().Get("key"), stateedit.DNSRulePatch{
			Kind: req.Kind, ID: req.ID, Ref: req.Ref, Enabled: req.Enabled, Name: req.Name, Body: body,
		})
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"rule": rule}, summary: fmt.Sprintf("dns.rules: #%d changed", rule.Index), changed: changed}, nil
	})
}

func (s *Server) dnsRuleMove(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Rule  string          `json:"rule"`
		After json.RawMessage `json:"after"`
	}
	err := decodeJSONBody(r, &req)
	var after *string
	if err == nil && len(req.After) == 0 {
		err = errors.New("after is required: the key of a rule, or null for the first place")
	}
	if err == nil {
		err = json.Unmarshal(req.After, &after)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		order, changed, err := stateedit.MoveDNSRule(st, req.Rule, after)
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"order": order}, summary: fmt.Sprintf("dns.rules: %s moved", req.Rule), changed: changed}, nil
	})
}

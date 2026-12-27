// Package debugapi — SPEC 053/056/057/058 state endpoints.
//
// These expose the post-SPEC-060 State surfaces that landed after the
// original SPEC 050 debug-API contract was drafted. The intent is parity
// with the in-process StateService: external callers (CI scripts, MCP
// agents, regression fixtures) can read structured slices of state and
// patch the new sections atomically.
//
//	GET   /state/full                  — full marshalled State as JSON
//	GET   /state/rules                 — SPEC 053 rules[] only
//	PATCH /state/rules                 — body {mode: replace|append, rules}
//	GET   /state/dns                   — SPEC 056 dns_options section
//	PATCH /state/dns                   — replace whole dns_options
//	GET   /state/dns/rules             — USER rules as wizard text + every rule with its key
//	PATCH /state/dns/rules             — body {text} → replace USER rules
//	GET   /state/outbounds/resolved    — SPEC 057+058 merged outbounds view
//
// SPEC 160 adds single-entry POST/DELETE on /state/rules and /state/dns/rules
// plus /state/servers and /state/dns/servers (state_crud_endpoints.go); those
// DO rebuild config.json of the local state after saving.
//
// All mutations follow the SPEC 050 contract: validate → Save → respond.
// We do NOT touch config.json — callers wanting the rebuilt file should
// follow up with POST /action/rebuild-config (existing endpoint).
//
// SPEC 100: every handler body is parameterized with a stateAccess (loader +
// locked read-modify-write), so the same code serves both the LOCAL wizard state and the
// per-machine remote profiles (/remote/machines/{id}/state/*). The handlers
// below are thin local-scope wrappers.
package debugapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/platform"
)

// stateAccess — доступ к одному state-файлу: чтение и правка. Правка —
// state.Update: чтение, изменение и запись под общей блокировкой файла.
// Local-scope несёт facade-обвязку (dirty markers после записи).
type stateAccess struct {
	load func() (*state.State, error)
	// update правит файл и извещает открытое окно Конфигуратора. create —
	// при отсутствии файла начать с чистого состояния.
	update func(create bool, mutate func(*state.State) error) error
	// write — update без извещения окна: о замене всех настроек оно узнаёт
	// отдельно (replaceSettings).
	write stateUpdateFunc
	// path — файл, за которым стоит этот доступ. Нужен ТОЛЬКО гейту мажора
	// схемы (SPEC 118 Т10): Load мигрирует и потому наблюдать версию через
	// него нельзя — вопрос «какой схемой файл написан» задаётся файлу.
	path string
	// local — это состояние ЭТОЙ машины: после правки CRUD-точек (SPEC 160)
	// пересобирается её config.json, а каталоги состояния узлов (Tailscale)
	// лежат здесь же. У профиля удалённой машины false: её конфиг собирает
	// её визард (SPEC 100 §3.3), и локальная пересборка была бы пересборкой
	// не той машины.
	local bool
	// configPath — собранный из этого состояния конфиг; owner — чей отчёт
	// сборки к нему относится: "" или id машины.
	configPath string
	owner      string
	// check — проверка правки ядром (state_core_check.go), unchecked — update без
	// неё; nil — проверки у этой команды нет.
	check     *coreCheck
	unchecked stateUpdateFunc
}

// localStateAccess — доступ к state.json локального визарда через facade
// (запись взводит dirty-маркеры StateService — SPEC 050 invariant 3).
// Успешная запись извещает открытое окно Конфигуратора (SPEC 160 §E):
// здесь — единственное место, через которое пишут все локальные
// PATCH/POST/DELETE /state/* и POST /backup/import. Здесь же правка команды r
// получает проверку ядром.
func (s *Server) localStateAccess(r *http.Request) stateAccess {
	return s.checkByCore(stateAccess{
		load:   s.facade.LoadState,
		update: s.notifyingUpdate(s.facade.UpdateState, constants.ConfigTargetLocal, ""),
		write:  s.facade.UpdateState,
		path:   platform.GetWizardStatePath(s.facade.GetLayout().Data),
		local:  true,

		configPath: s.facade.GetConfigPath(),
	}, r)
}

type stateUpdateFunc = func(create bool, mutate func(*state.State) error) error

// notifyingUpdate — правка с извещением после записи. Мутатор, ответивший
// ErrUnchanged, ничего не записал, и извещать не о чем.
func (s *Server) notifyingUpdate(update stateUpdateFunc, target, machineID string) stateUpdateFunc {
	return func(create bool, mutate func(*state.State) error) error {
		written := false
		err := update(create, func(st *state.State) error {
			err := mutate(st)
			written = err == nil
			return err
		})
		if err == nil && written {
			s.facade.NotifyStateChanged(target, machineID)
		}
		return err
	}
}

// editState — правка состояния одним запросом: чтение, edit, нормы записи
// (SPEC 129), запись. edit работает под блокировкой файла: в сеть не ходит и
// config.json не пересобирает. false — ответ с ошибкой уже написан. Правка,
// которая замыкает круг ссылок, не записывается.
func (s *Server) editState(w http.ResponseWriter, acc stateAccess, edit func(st *state.State) error) bool {
	return s.editStateField(w, acc, "", edit)
}

// editStateField — editState; field — поле запроса, к которому относится отказ
// из-за круга.
func (s *Server) editStateField(w http.ResponseWriter, acc stateAccess, field string, edit func(st *state.State) error) bool {
	return s.editStateChecked(w, acc, func(st *state.State) error {
		links := stateedit.WatchLinks(st, s.editTemplate(), field)
		if err := edit(st); err != nil {
			return err
		}
		return links.Check(st)
	})
}

// editStateChecked — editState для правки, которая проверяет круги сама.
func (s *Server) editStateChecked(w http.ResponseWriter, acc stateAccess, edit func(st *state.State) error) bool {
	loaded := false
	var editErr error
	err := acc.update(false, func(st *state.State) error {
		loaded = true
		if editErr = edit(st); editErr != nil {
			return editErr
		}
		state.ApplyRecordVars(st, s.recordVarDeclsFor(st))
		return nil
	})
	switch {
	case err == nil:
		return true
	case !loaded:
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
	case editErr != nil:
		writeStateEditError(w, editErr)
	default:
		writeStateEditError(w, err)
	}
	return false
}

// guardStateSchema — гейт мажора схемы перед ЧАСТИЧНОЙ правкой состояния
// (SPEC 118 Т10, §4.G).
//
// PATCH правил и DNS — это load-modify-save: прочитать чужой файл, заменить
// секцию, записать целиком. Если файл написан БОЛЕЕ НОВОЙ схемой, чтение
// выронит всё незнакомое, а запись зафиксирует потерю — молча и необратимо.
// Поэтому такой PATCH отвергается 409 с ОБЕИМИ версиями в тексте: это не
// поломка запроса (400) и не отсутствие цели (404), а несовместимость
// состояний двух сторон.
//
// GET не гейтуется: чтение ничего не переписывает, а отказ в диагностике
// ровно в тот момент, когда пользователь выясняет причину, — худшее из
// возможных поведений.
//
// Отсутствие файла гейтом не считается: его судьбу решает сам обработчик
// (load вернёт ErrNotFound → 404). Пустой path означает «файл неизвестен» —
// такой доступ не гейтуется, а не отвергается: гадать не о чем.
func guardStateSchema(w http.ResponseWriter, acc stateAccess) bool {
	if acc.path == "" {
		return true
	}
	err := state.CheckSchemaCompatible(acc.path)
	if err == nil || errors.Is(err, state.ErrSchemaFileMissing) {
		return true
	}
	var mism *state.SchemaMismatchError
	if errors.As(err, &mism) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":            mism.Error(),
			"schema_found":     mism.Found,
			"schema_supported": mism.Supported,
		})
		return false
	}
	// Шапку прочитать не удалось (битый JSON, не наш файл) — правка вслепую
	// запрещена по той же причине: неизвестную форму нельзя переписывать.
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":            "state schema check failed: " + err.Error(),
		"schema_supported": state.SchemaMajor,
	})
	return false
}

// handleStateFull — GET /state/full. Returns the full in-memory State as
// JSON. The response is serialized the same way as state.json, so it follows
// the CURRENT schema (state.SchemaVersion): flat `sources[]` (kind union with
// materialized `nodes[]`) plus `directions[]`, `rules[]`, `dns`, `vars`. This
// is a local debug surface, not a contract: it tracks the schema without
// backward-compatibility promises (the transfer contract is LX Backup).
func (s *Server) handleStateFull(w http.ResponseWriter, r *http.Request) {
	s.stateFullWith(w, r, s.localStateAccess(r))
}

func (s *Server) stateFullWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	st, err := acc.load()
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "state.json not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	// Отдаём форму файла state.json, а не Go-структуру State: у неё нет
	// json-тегов, и прямой marshal показывал PascalCase-ключи вместе с
	// мёртвыми легаси-полями загрузчика (Defaults, SelectableRuleStates,
	// ParserConfig). Одна сериализация с файлом — единственный способ не
	// расходиться с ним.
	raw, err := st.MarshalV8()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, json.RawMessage(raw))
}

// patchRulesReq — body for PATCH /state/rules.
//
// mode=replace overwrites Rules[] wholesale; mode=append concatenates.
// One rule is changed by PATCH /state/rule and moved by POST
// /state/rules/move (state_rule_endpoints.go).
type patchRulesReq struct {
	Mode  string       `json:"mode"`
	Rules []state.Rule `json:"rules"`
}

func (s *Server) handleStateRules(w http.ResponseWriter, r *http.Request) {
	s.stateRulesWith(w, r, s.localStateAccess(r))
}

func (s *Server) stateRulesWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	switch r.Method {
	case http.MethodGet:
		st, err := acc.load()
		if err != nil {
			writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
			return
		}
		if r.URL.Query().Get("brief") == "1" {
			writeJSON(w, http.StatusOK, map[string]any{"rules": stateedit.ListRuleRows(st, s.editTemplate())})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rules": st.Rules})

	case http.MethodPatch:
		if !guardStateSchema(w, acc) {
			return
		}
		var req patchRulesReq
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		if req.Mode != "replace" && req.Mode != "append" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "mode must be 'replace' or 'append'"})
			return
		}
		// Per-rule validation: kind discriminator + body decode round-trip.
		// Bad shape → 422 (SPEC 050 semantic-error code). Запись старой формы
		// (`refs` на записи) сначала приводится к норме 1.1.179 — ссылки в
		// тело, вид из дерева (SPEC 188), иначе проверка и сохранение
		// разошлись бы с тем, что читает загрузка.
		for i := range req.Rules {
			state.NormalizeRuleRecord(&req.Rules[i])
			decoded, err := (&req.Rules[i]).DecodeBody()
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error": fmt.Sprintf("rules[%d]: %s", i, err.Error()),
					"field": fmt.Sprintf("rules[%d]", i),
				})
				return
			}
			// Правило из частей (контракт 1.1.215): `refs` в части не
			// поддерживается — та же проверка, что у окна правила.
			if pb, ok := decoded.(*state.PartsBody); ok {
				for j, part := range pb.Parts {
					if state.RulePartHasRefs(part) {
						writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
							"error": fmt.Sprintf("rules[%d].body[%d]: \"refs\" works only in a single-rule body", i, j),
							"field": fmt.Sprintf("rules[%d].body[%d]", i, j),
						})
						return
					}
				}
				// Части с `@outbound` (контракт 1.1.216): выбор — тег
				// outbound'а; пусто, reject, drop — отказ, как у L×Box.
				if state.PartsUseOut(pb.Parts) && !state.PartsOutUsable(pb.Out) {
					writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
						"error": fmt.Sprintf("rules[%d].vars.outbound: %q is not an outbound tag; the parts with \"outbound\": \"@outbound\" need one (not reject or drop)", i, pb.Out),
						"field": fmt.Sprintf("rules[%d].vars.outbound", i),
					})
					return
				}
			}
		}
		acc = s.coreChecked(acc, "rules")
		before, after := 0, 0
		if !s.editState(w, acc, func(st *state.State) error {
			before = len(st.Rules)
			next := append([]state.Rule(nil), st.Rules...)
			// Пропавшая цель, которая стояла и раньше, списку не мешает; у
			// добавляемых правил прежних нет.
			var old []state.Rule
			if req.Mode == "replace" {
				old = st.Rules
			}
			if err := stateedit.CheckNewRuleTargets(st, s.editTemplate(), old, req.Rules); err != nil {
				return err
			}
			if err := stateedit.CheckNewRules(st, s.editTemplate(), s.recordVarDeclsFor(st), req.Rules, req.Mode == "append"); err != nil {
				return err
			}
			switch req.Mode {
			case "replace":
				next = req.Rules
			case "append":
				// Правила без `num` получают следующий номер пользовательской
				// зоны (SPEC 106) — иначе MarkRuleOrder при загрузке раздал бы им
				// 1000, 1001…, дублируя номера уже существующих правил.
				for _, rule := range req.Rules {
					if rule.Num == nil {
						n := state.NextUserRuleNum(next)
						rule.Num = &n
					}
					next = append(next, rule)
				}
			}
			// Закон оси: массив всегда отсортирован.
			stateedit.SetRules(st, s.editTemplate(), state.SortRulesByNum(next))
			after = len(st.Rules)
			return nil
		}) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"diff_summary": []string{fmt.Sprintf("rules: %s, %d → %d entries", req.Mode, before, after)},
		})

	case http.MethodPost:
		s.stateRuleAddWith(w, r, acc)

	case http.MethodDelete:
		s.stateRuleDeleteWith(w, r, acc)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET, PATCH, POST or DELETE required"})
	}
}

// handleStateDNS — GET /state/dns / PATCH /state/dns.
//
// PATCH replaces the entire `dns` section (state v8: records are
// metadata + `body`; до v8 секция называлась dns_options и тела были плоскими).
// Final, strategy и default_domain_resolver не потерять молчанием: не присланы —
// остаются. We don't merge the lists — mirrors PUT /state/dns/servers semantics from SPEC 050.
// Callers wanting field-level edits should GET → mutate → PATCH.
func (s *Server) handleStateDNS(w http.ResponseWriter, r *http.Request) {
	s.stateDNSWith(w, r, s.localStateAccess(r))
}

// dnsSection — секция DNS в ответе: final, strategy и default_domain_resolver —
// те, с которыми собирается конфиг, где бы они ни хранились.
type dnsSection struct {
	state.DNSOptions
	// Servers и Rules стоят и пустыми: PATCH требует оба ключа, а прочитанное
	// принимается обратно как есть.
	Servers               []state.DNSServer `json:"servers"`
	Rules                 []state.DNSRule   `json:"rules"`
	Final                 string            `json:"final"`
	Strategy              string            `json:"strategy"`
	DefaultDomainResolver string            `json:"default_domain_resolver"`
}

// dnsSectionFields — что принимает PATCH /state/dns.
var dnsSectionFields = []string{"servers", "rules", "final", "strategy", "default_domain_resolver", "template_catalog"}

func (s *Server) stateDNSWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	switch r.Method {
	case http.MethodGet:
		st, err := acc.load()
		if err != nil {
			writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
			return
		}
		scalars := stateedit.DNSScalars(st, s.editTemplate())
		writeJSON(w, http.StatusOK, dnsSection{
			DNSOptions: st.DNS, Servers: append([]state.DNSServer{}, st.DNS.Servers...), Rules: append([]state.DNSRule{}, st.DNS.Rules...),
			Final: scalars.Final, Strategy: scalars.Strategy, DefaultDomainResolver: scalars.DefaultDomainResolver,
		})

	case http.MethodPatch:
		if !guardStateSchema(w, acc) {
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "read body: " + err.Error()})
			return
		}
		// Guard against silent wipe: PATCH replaces the WHOLE dns section, so
		// a body that names only one of the two lists would clear the other and
		// still return 200 (the same trap as a backup file without `rules`,
		// SPEC 160). Require BOTH keys, each spelled out: `{"servers": [...],
		// "rules": []}` is an explicit wipe of the rules list, `{"servers":
		// [...]}` is a caller who forgot the rules → 422, state untouched.
		// Callers adding or removing one entry have POST/DELETE
		// /state/dns/servers and /state/dns/rules.
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(body, &probe); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		// Имена сверяются точно: разбор JSON регистра не различает, и «Final» был бы
		// прочитан, но не применён.
		for name := range probe {
			if !contains(dnsSectionFields, name) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("unknown field %q: this command takes %s. Nothing was changed", name, strings.Join(dnsSectionFields, ", "))})
				return
			}
		}
		var req state.DNSOptions
		strict := json.NewDecoder(bytes.NewReader(body))
		strict.DisallowUnknownFields()
		if err := strict.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		_, hasServers := probe["servers"]
		_, hasRules := probe["rules"]
		if !hasServers || !hasRules {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": `body must include both "servers" and "rules" (PATCH replaces the whole dns section; pass an empty list to clear one on purpose, or use POST/DELETE /state/dns/servers and /state/dns/rules for single entries)`,
				"field": "dns",
			})
			return
		}
		// Light validation: kinds must be in the known set.
		for i, srv := range req.Servers {
			switch srv.Kind {
			case state.DNSServerKindTemplate, state.DNSServerKindPreset, state.DNSServerKindUser:
			default:
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error": fmt.Sprintf("servers[%d]: unknown kind %q", i, srv.Kind),
					"field": fmt.Sprintf("dns.servers[%d].kind", i),
				})
				return
			}
			// SPEC 129 Н1: значения переменных бывают только у записи
			// шаблонного сервера — у user маршрут в body.detour, у preset
			// переменные в записи правила пресета.
			if len(srv.Vars) > 0 && srv.Kind != state.DNSServerKindTemplate {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error": fmt.Sprintf("servers[%d]: vars are allowed only on kind %q", i, state.DNSServerKindTemplate),
					"field": fmt.Sprintf("dns.servers[%d].vars", i),
				})
				return
			}
		}
		for i, rl := range req.Rules {
			switch rl.Kind {
			case state.DNSRuleKindPreset, state.DNSRuleKindUser:
			default:
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error": fmt.Sprintf("rules[%d]: unknown kind %q", i, rl.Kind),
					"field": fmt.Sprintf("dns.rules[%d].kind", i),
				})
				return
			}
		}
		sent := func(key, value string) *string {
			if _, ok := probe[key]; !ok {
				return nil
			}
			return &value
		}
		acc, changed := s.coreChecked(acc, "dns"), false
		if !s.editState(w, acc, func(st *state.State) error {
			var err error
			changed, err = stateedit.ReplaceDNS(st, s.editTemplate(), s.recordVarDeclsFor(st), req, stateedit.DNSScalarsPatch{
				Final: sent("final", req.Final), Strategy: sent("strategy", req.Strategy),
				DefaultDomainResolver: sent("default_domain_resolver", req.DefaultDomainResolver),
			})
			return unlessChanged(changed, err)
		}) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"changed": changed,
			"diff_summary": []string{fmt.Sprintf("dns: replace, %d servers / %d rules",
				len(req.Servers), len(req.Rules))},
		})

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET or PATCH required"})
	}
}

// patchDNSRulesReq — body for PATCH /state/dns/rules.
//
// Тот же текст-формат, что принимает редактор визарда (`build.ParseDNSRulesText`):
// {"rules":[...]}, голый массив, одиночный объект или legacy-многострочный.
// Пустая строка → стереть все USER rules.
type patchDNSRulesReq struct {
	Text string `json:"text"`
}

// handleStateDNSRules — GET/PATCH /state/dns/rules.
//
// Это **текстовый вид только USER-правил** (kind=user) — тот же, что
// показывает визард. PRESET-правила (toggle-ссылки на template.presets[*].dns_rule)
// в текст не попадают и при PATCH сохраняются как есть. Этим эндпоинт
// отличается от `PATCH /state/dns`, который заменяет всю секцию.
//
// SPEC 050 контракт: bad JSON → 400, парсинг текста → 422, save → 200.
func (s *Server) handleStateDNSRules(w http.ResponseWriter, r *http.Request) {
	s.stateDNSRulesWith(w, r, s.localStateAccess(r))
}

func (s *Server) stateDNSRulesWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	switch r.Method {
	case http.MethodGet:
		st, err := acc.load()
		if err != nil {
			writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
			return
		}
		// Соберём текст из USER-правил. Body — map[string]interface{},
		// именно его принимает DNSRulesToText.
		userRules := make([]interface{}, 0)
		for _, rl := range st.DNS.Rules {
			if rl.Kind == state.DNSRuleKindUser && rl.Body != nil {
				userRules = append(userRules, rl.Body)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"text":  build.DNSRulesToText(userRules),
			"rules": stateedit.ListDNSRules(st),
		})

	case http.MethodPatch:
		if !guardStateSchema(w, acc) {
			return
		}
		var req patchDNSRulesReq
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		parsed, perr := build.ParseDNSRulesText(req.Text)
		if perr != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": "dns rules text: " + perr.Error(),
				"field": "text",
			})
			return
		}
		// USER-правила из parsed становятся новыми DNSRule с enabled=true
		// (text-формат не несёт enabled-флаг — это совместимо с визардом,
		// где переключатели у user-правил отсутствуют).
		added := make([]state.DNSRule, 0, len(parsed))
		for _, p := range parsed {
			m, ok := p.(map[string]interface{})
			if !ok {
				// build.ParseDNSRulesText гарантирует, что элементы — объекты,
				// но защитимся от регресса.
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error": "dns rules text: non-object entry after parse",
					"field": "text",
				})
				return
			}
			added = append(added, state.DNSRule{Kind: state.DNSRuleKindUser, Enabled: true, Body: m})
		}
		// Сколько USER-правил было до — для diff_summary.
		beforeUser, changed := 0, false
		if !s.editState(w, s.coreChecked(acc, "text"), func(st *state.State) error {
			beforeUser = 0
			kept := make([]state.DNSRule, 0, len(st.DNS.Rules)+len(added))
			for _, rl := range st.DNS.Rules {
				if rl.Kind == state.DNSRuleKindUser {
					beforeUser++
					continue
				}
				kept = append(kept, rl)
			}
			var err error
			changed, err = stateedit.SetDNSRules(st, append(kept, added...))
			return unlessChanged(changed, err)
		}) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"changed": changed,
			"diff_summary": []string{fmt.Sprintf("dns.rules[user]: replace, %d → %d entries",
				beforeUser, len(parsed))},
		})

	case http.MethodPost:
		s.stateDNSRuleAddWith(w, r, acc)

	case http.MethodDelete:
		s.stateDNSRuleDeleteWith(w, r, acc)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET, PATCH, POST or DELETE required"})
	}
}

// handleStateOutboundsResolved — GET /state/outbounds/resolved.
//
// Returns the merged outbound bodies (post-MergeOutboundUpdatesInPlace +
// resolveBaseBody for #TEMPLATE# / preset refs) so consumers see exactly
// what the build emit will produce. Useful for fixtures and asserting
// that a SPEC 058 USER patch lands correctly.
//
// We don't write anywhere — purely a read endpoint over the resolved
// view. Template load failures map to 500 (no usable template = nothing
// meaningful to resolve against).
func (s *Server) handleStateOutboundsResolved(w http.ResponseWriter, r *http.Request) {
	s.stateOutboundsResolvedWith(w, r, s.localStateAccess(r))
}

func (s *Server) stateOutboundsResolvedWith(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	st, err := acc.load()
	if err != nil {
		writeJSON(w, stateErrStatus(err), map[string]any{"error": "load state: " + err.Error()})
		return
	}
	td, err := s.facade.LoadTemplate()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "load template: " + err.Error()})
		return
	}
	// MergeOutboundUpdatesInPlace mutates a ParserConfig in place; copy
	// the outbound slice into a fresh ParserConfig so we don't affect
	// any state cached by the facade.
	//
	// TargetSpecFromState читает платформу из самого state — для профиля
	// удалённой машины это её goos/goarch (SPEC 098), поэтому machine-scope
	// резолвится под её платформу без дополнительных параметров.
	pc := configtypes.ParserConfig{}
	pc.ParserConfig.Outbounds = append([]configtypes.Direction(nil), st.Directions...)
	build.MergeOutboundUpdatesInPlace(&pc, td, build.TargetSpecFromState(st))
	writeJSON(w, http.StatusOK, map[string]any{"outbounds": pc.ParserConfig.Outbounds})
}

// unlessChanged — ответ правки: ничего не сменилось — файл не переписывается.
func unlessChanged(changed bool, err error) error {
	if err == nil && !changed {
		return state.ErrUnchanged
	}
	return err
}

// stateErrStatus maps state.ErrNotFound to 404 (same contract as /state/full);
// everything else stays 500.
func stateErrStatus(err error) int {
	if errors.Is(err, state.ErrNotFound) {
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

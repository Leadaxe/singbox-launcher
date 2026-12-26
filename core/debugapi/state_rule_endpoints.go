// File state_rule_endpoints.go — одно правило маршрута: прочитать, изменить,
// передвинуть. Смысл операций — core/stateedit/rule_item.go.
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

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// ruleSelector — адрес правила в запросе: num, name или ref.
func ruleSelector(q url.Values) (stateedit.RuleSelector, error) {
	sel := stateedit.RuleSelector{Name: q.Get("name"), Ref: q.Get("ref")}
	if raw := q.Get("num"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return sel, &stateedit.FieldError{Field: "num", Msg: "num must be an integer"}
		}
		sel.Num = &n
	}
	return sel, nil
}

func ruleTitle(r state.Rule) string {
	if r.Kind == state.RuleKindPreset {
		return r.Ref
	}
	return r.Name
}

func (s *Server) ruleGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	sel, err := ruleSelector(r.URL.Query())
	var view stateedit.RuleView
	if err == nil {
		view, err = stateedit.GetRule(st, s.editTemplate(), sel)
	}
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// nullToDefault — поле прислано ли и чем: null — значение по умолчанию.
func nullToDefault(raw json.RawMessage, byDefault string) (json.RawMessage, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	if string(raw) == "null" {
		return json.RawMessage(byDefault), true
	}
	return raw, true
}

// decodeStrict разбирает поле name; незнакомый ключ — ошибка с его именем.
func decodeStrict(name string, raw json.RawMessage, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// ruleDNSDefaults — поля dns и их «не задано»: им становится null.
var ruleDNSDefaults = map[string]string{
	"enabled": "false", "serverTag": `""`, "forceIpv4": "false", "blockHttps": "false", "fixedIps": "[]",
}

func decodeRuleDNS(raw json.RawMessage) (*stateedit.RuleDNSPatch, error) {
	fields := map[string]json.RawMessage{}
	if string(raw) == "null" {
		for name, value := range ruleDNSDefaults {
			fields[name] = json.RawMessage(value)
		}
	} else if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("dns: %w", err)
	}
	for name, value := range fields {
		if byDefault, known := ruleDNSDefaults[name]; known {
			fields[name], _ = nullToDefault(value, byDefault)
		}
	}
	full, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("dns: %w", err)
	}
	out := &stateedit.RuleDNSPatch{}
	return out, decodeStrict("dns", full, out)
}

// readRulePatch — тело PATCH /state/rule. false — ответ 400 уже написан.
func readRulePatch(w http.ResponseWriter, r *http.Request) (stateedit.RulePatch, bool) {
	var req struct {
		Kind    *string            `json:"kind"`
		ID      *string            `json:"id"`
		Ref     *string            `json:"ref"`
		Num     *int               `json:"num"`
		Enabled *bool              `json:"enabled"`
		Name    *string            `json:"name"`
		Body    json.RawMessage    `json:"body"`
		Vars    map[string]*string `json:"vars"`

		SrsMode             json.RawMessage `json:"srs_mode"`
		UpdateIntervalHours json.RawMessage `json:"update_interval_hours"`
		DownloadDetour      json.RawMessage `json:"download_detour"`
		DNS                 json.RawMessage `json:"dns"`
		Resolve             json.RawMessage `json:"resolve"`
	}
	read := func() (p stateedit.RulePatch, err error) {
		if err = decodeJSONBody(r, &req); err != nil {
			return p, err
		}
		p.Enabled, p.Name, p.Vars = req.Enabled, req.Name, req.Vars
		p.Same = stateedit.RuleSameFields{Kind: req.Kind, ID: req.ID, Ref: req.Ref, Num: req.Num}
		if state.RuleBodyIsArray(req.Body) {
			p.Parts = req.Body
		} else if p.Body, err = decodeBodyPatch(req.Body); err != nil {
			return p, fmt.Errorf("body: %w", err)
		}
		for _, f := range []struct {
			name string
			raw  json.RawMessage
			to   **string
		}{{"srs_mode", req.SrsMode, &p.SrsMode}, {"download_detour", req.DownloadDetour, &p.DownloadDetour}} {
			if raw, sent := nullToDefault(f.raw, `""`); sent {
				*f.to = new(string)
				if err = decodeStrict(f.name, raw, *f.to); err != nil {
					return p, err
				}
			}
		}
		if len(req.UpdateIntervalHours) > 0 {
			var hours *int // null — общая настройка
			if err = decodeStrict("update_interval_hours", req.UpdateIntervalHours, &hours); err != nil {
				return p, err
			}
			p.UpdateIntervalHours = &hours
		}
		if len(req.DNS) > 0 {
			if p.DNS, err = decodeRuleDNS(req.DNS); err != nil {
				return p, err
			}
		}
		if raw, sent := nullToDefault(req.Resolve, `{}`); sent {
			var resolve struct {
				Strategy string `json:"strategy"`
			}
			if err = decodeStrict("resolve", raw, &resolve); err != nil {
				return p, err
			}
			p.IPStrategy = &resolve.Strategy
		}
		if p.Enabled == nil && p.Name == nil && p.Body == nil && p.Parts == nil && p.Vars == nil && p.SrsMode == nil &&
			p.UpdateIntervalHours == nil && p.DownloadDetour == nil && p.DNS == nil && p.IPStrategy == nil && p.Same == (stateedit.RuleSameFields{}) {
			return p, errors.New("nothing to change: send enabled, name, body, vars, dns, resolve, srs_mode, update_interval_hours or download_detour")
		}
		return p, nil
	}
	p, err := read()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return p, false
	}
	return p, true
}

func (s *Server) rulePatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	p, ok := readRulePatch(w, r)
	if !ok {
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		sel, err := ruleSelector(r.URL.Query())
		if err != nil {
			return change{}, err
		}
		rule, changed, err := stateedit.PatchRule(st, s.editTemplate(), s.recordVarDeclsFor(st), sel, p)
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"rule": rule}, summary: fmt.Sprintf("rules: %q changed", ruleTitle(rule)), changed: changed}, nil
	})
}

// bodyRuleSelector — адрес правила в теле: число — num, строка — имя своего
// правила или id пресета.
func bodyRuleSelector(field string, raw json.RawMessage) (stateedit.RuleSelector, error) {
	sel := stateedit.RuleSelector{}
	var num int
	if json.Unmarshal(raw, &num) == nil && string(raw) != "null" {
		sel.Num = &num
		return sel, nil
	}
	if json.Unmarshal(raw, &sel.Key) != nil || strings.TrimSpace(sel.Key) == "" {
		return sel, fmt.Errorf("%s must be the num of a rule, its name or the id of its preset", field)
	}
	return sel, nil
}

func (s *Server) ruleMove(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Rule  json.RawMessage `json:"rule"`
		After json.RawMessage `json:"after"`
	}
	err := decodeJSONBody(r, &req)
	var rule stateedit.RuleSelector
	var after *stateedit.RuleSelector
	if err == nil {
		rule, err = bodyRuleSelector("rule", req.Rule)
	}
	switch {
	case err != nil:
	case len(req.After) == 0:
		err = errors.New("after is required: the num, the name or the preset id of a rule, or null for the first place")
	case string(req.After) != "null":
		var sel stateedit.RuleSelector
		sel, err = bodyRuleSelector("after", req.After)
		after = &sel
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		order, changed, err := stateedit.MoveRule(st, s.editTemplate(), rule, after)
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"order": order}, summary: fmt.Sprintf("rules: %s moved", req.Rule), changed: changed}, nil
	})
}

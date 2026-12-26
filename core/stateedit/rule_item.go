package stateedit

// Одно правило маршрута: прочитать, изменить присланные поля, передвинуть — как
// в окне правила и перетаскиванием строки. Остальные правила не меняются.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

const nothingChanged = ". Nothing was changed"

// refuseRule — отказ в правке: что не так и что сделать.
func refuseRule(field, format string, args ...interface{}) error {
	return fieldErr(field, "%s", fmt.Sprintf(format, args...)+nothingChanged)
}

// ── Чтение ───────────────────────────────────────────────────────

// RuleView — одно правило и то, что о нём знает окно.
type RuleView struct {
	Rule state.Rule `json:"rule"`
	// CanMove — правило можно передвинуть.
	CanMove bool            `json:"can_move"`
	Preset  *PresetRuleView `json:"preset,omitempty"`
}

// PresetRuleView — готовое правило шаблона.
type PresetRuleView struct {
	Title string `json:"title"`
	// AlwaysOn — не выключается и не удаляется.
	AlwaysOn bool `json:"always_on"`
	// RuleSets — у правила есть наборы, которые качают: действуют srs_mode,
	// update_interval_hours и download_detour.
	RuleSets bool `json:"rule_sets"`
	// DNSRule — ключ его DNS-правил: ими DNS-часть включают и выключают.
	DNSRule string          `json:"dns_rule,omitempty"`
	Vars    []PresetVarView `json:"vars"`
}

// PresetVarView — поле окна готового правила; в записи — vars.<name>, если
// значение отличается от умолчания.
type PresetVarView struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	Value   string `json:"value"`
	Default string `json:"default"`
	// Options — весь список значений; нет — список не закрыт.
	Options []string `json:"options,omitempty"`
	// OffBecause — почему поле сейчас не действует.
	OffBecause string `json:"off_because,omitempty"`
}

// GetRule — одно правило.
func GetRule(st *state.State, td *template.TemplateData, sel RuleSelector) (RuleView, error) {
	i, err := matchRule(st.Rules, sel)
	if err != nil {
		return RuleView{}, err
	}
	r := st.Rules[i]
	view := RuleView{Rule: r, CanMove: ruleSortable(td)(r)}
	if r.Kind != state.RuleKindPreset || td == nil {
		return view, nil
	}
	tpl := template.PresetByID(td.Presets, r.Ref)
	if tpl == nil {
		return view, nil
	}
	form := newPresetForm(st, td, tpl)
	view.Preset = &PresetRuleView{Title: tpl.DisplayLabel(), AlwaysOn: !tpl.IsSortable(),
		RuleSets: len(tpl.RemoteRuleSets(r.Vars)) > 0, Vars: []PresetVarView{}}
	if tpl.PresetHasDNSRule() {
		view.Preset.DNSRule = presetDNSRuleKey(r.Ref)
	}
	for i := range tpl.Vars {
		v := &tpl.Vars[i]
		if !form.has(v) {
			continue
		}
		title := v.Title
		if title == "" {
			title = v.Name
		}
		view.Preset.Vars = append(view.Preset.Vars, PresetVarView{Name: v.Name, Title: title, Type: v.Type,
			Value: tpl.FormValue(r.Vars, v.Name), Default: v.Default, Options: form.options(v), OffBecause: form.off(v, r.Vars)})
	}
	return view, nil
}

func presetDNSRuleKey(ref string) string { return "preset:" + ref }

// ── Правка ───────────────────────────────────────────────────────

// RulePatch — присланные поля правила; nil — поле не прислано.
type RulePatch struct {
	Enabled *bool
	Name    *string
	// Body — объект сливается в тело по ключам, null убирает ключ; Parts —
	// правило из нескольких частей, весь список.
	Body  map[string]interface{}
	Parts json.RawMessage
	// Vars — переменные готового правила (у правила из частей — outbound);
	// nil-значение — к умолчанию.
	Vars map[string]*string
	// Настройки наборов: "" и nil внутри — общая настройка.
	SrsMode             *string
	UpdateIntervalHours **int
	DownloadDetour      *string
	DNS                 *RuleDNSPatch
	// IPStrategy — resolve.strategy, «IP version» окна; "" — не задана.
	IPStrategy *string
	// Same — поля записи, которые здесь не меняются: принимаются, только если
	// совпадают с записью (прочитанное можно прислать обратно).
	Same RuleSameFields
}

// RuleSameFields — kind, id, ref и num записи.
type RuleSameFields struct {
	Kind, ID, Ref *string
	Num           *int
}

// RuleDNSPatch — присланные поля dns; имена — записи правила.
type RuleDNSPatch struct {
	Enabled    *bool     `json:"enabled"`
	ServerTag  *string   `json:"serverTag"`
	ForceIPv4  *bool     `json:"forceIpv4"`
	BlockHTTPS *bool     `json:"blockHttps"`
	FixedIPs   *[]string `json:"fixedIps"`
}

func (p *RulePatch) setOptions() bool {
	return p.SrsMode != nil || p.UpdateIntervalHours != nil || p.DownloadDetour != nil
}

func (p *RulePatch) setOptionField() string {
	switch {
	case p.SrsMode != nil:
		return "srs_mode"
	case p.UpdateIntervalHours != nil:
		return "update_interval_hours"
	}
	return "download_detour"
}

func (p *RulePatch) dnsField() string {
	if p.DNS != nil {
		return "dns"
	}
	return "resolve"
}

// PatchRule меняет одно правило: присланные поля, остальные — как были. Отказы —
// те же, что у окна правила. false — всё уже так.
func PatchRule(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, sel RuleSelector, p RulePatch) (state.Rule, bool, error) {
	i, err := matchRule(st.Rules, sel)
	if err != nil {
		return state.Rule{}, false, err
	}
	was := st.Rules[i]
	r := was
	if was.Vars != nil {
		r.Vars = make(map[string]string, len(was.Vars))
		for k, v := range was.Vars {
			r.Vars[k] = v
		}
	}
	if r.Kind == state.RuleKindPreset {
		err = patchPresetRule(st, td, &r, p)
	} else {
		err = patchOwnRule(st, td, decls, &r, p)
	}
	if err == nil {
		err = p.Same.check(was, r)
	}
	if err == nil && p.Enabled != nil && *p.Enabled != r.Enabled {
		err = switchRule(td, &r, *p.Enabled)
	}
	if err != nil {
		return state.Rule{}, false, err
	}
	if sameJSON(was, r) {
		return was, false, nil
	}
	next := append([]state.Rule(nil), st.Rules...)
	next[i] = r
	resync := false
	if r.Kind == state.RuleKindPreset && td != nil && !reflect.DeepEqual(was.Vars, r.Vars) {
		// Выключенное «Allow moving this rule» сразу возвращает правило наверх.
		state.PinRequiredRuleNums(next, template.RuleOrderSpecs(td.Presets))
		r = next[i]
		next = state.SortRulesByNum(next)
		resync = r.Enabled
	}
	setRules(st, td, next, resync)
	return r, true, nil
}

func sameJSON(a, b state.Rule) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}

func (s RuleSameFields) check(was, now state.Rule) error {
	const fixed = "%s of a rule is not changed here"
	switch {
	case s.Num != nil && *s.Num != ruleNum(was):
		return refuseRule("num", fixed+": move the rule with POST /state/rules/move", "num")
	case s.Kind != nil && *s.Kind != string(was.Kind) && *s.Kind != string(now.Kind):
		return refuseRule("kind", fixed+": it follows from body, with rule sets in refs it is srs, without them inline", "kind")
	case s.Ref != nil && *s.Ref != was.Ref:
		return refuseRule("ref", fixed+": add the other preset with POST /state/rules", "ref")
	case s.ID != nil && *s.ID != was.ID:
		return refuseRule("id", fixed, "id")
	}
	return nil
}

// ── Своё правило ─────────────────────────────────────────────────

func patchOwnRule(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, r *state.Rule, p RulePatch) error {
	was := *r
	if p.Name != nil {
		name := strings.TrimSpace(*p.Name)
		if name == "" {
			return refuseRule("name", "the rule needs a name")
		}
		if name != strings.TrimSpace(r.Name) {
			if other := state.RuleNameConflict(otherRuleNames(st, r), name); other != "" {
				return refuseRule("name", nameTakenText, other)
			}
			r.Name = name
		}
	}
	if p.Body != nil || p.Parts != nil {
		if err := patchRuleBody(r, p); err != nil {
			return err
		}
	}
	if p.Vars != nil {
		if err := patchPartsOut(r, p.Vars); err != nil {
			return err
		}
	}
	if p.Body != nil || p.Parts != nil || p.Vars != nil {
		// Прежняя цель остаётся, даже если её уже нет: окно её не подменяет.
		known := RuleTargets(st, td)
		for _, t := range lostRuleTargets(was, known) {
			known[t] = true
		}
		if err := checkOwnRule(*r, known); err != nil {
			return err
		}
	}
	return patchOwnOptions(st, td, decls, r, p)
}

// patchOwnOptions — DNS, IP version и настройки наборов своего правила.
func patchOwnOptions(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, r *state.Rule, p RulePatch) error {
	if r.IsMultiPart() {
		field := ""
		switch {
		case p.setOptions():
			field = p.setOptionField()
		case p.DNS != nil || p.IPStrategy != nil:
			field = p.dnsField()
		}
		if field != "" {
			return refuseRule(field, "a rule of several parts has no %s: these are only for a rule with one body object", field)
		}
		return nil
	}
	if p.setOptions() {
		refs := state.RuleRefs(*r)
		if len(refs) == 0 {
			return refuseRule(p.setOptionField(), "the rule has no rule sets: %s works only with refs in body", p.setOptionField())
		}
		if err := patchSetOptions(st, td, r, p, services.RuleRefsHaveFile(refs)); err != nil {
			return err
		}
	}
	if p.DNS != nil || p.IPStrategy != nil {
		return patchRuleDNS(NewDNSEditor(st, td, decls), r, p.DNS, p.IPStrategy)
	}
	return nil
}

// checkAddedRule — проверки нового своего правила: те же, что у правки, в
// которой прислано всё.
func checkAddedRule(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, r *state.Rule) error {
	r.Name = strings.TrimSpace(r.Name)
	var names []string
	for _, o := range st.Rules {
		if o.Kind != state.RuleKindPreset {
			names = append(names, o.Name)
		}
	}
	if other := state.RuleNameConflict(names, r.Name); other != "" {
		return refuseRule("name", nameTakenText, other)
	}
	if err := checkOwnRule(*r, RuleTargets(st, td)); err != nil || r.IsMultiPart() {
		return err
	}
	body, err := r.BodyMap()
	if err != nil {
		return fieldErr("body", "body: %s", err.Error())
	}
	if refs := state.BodyRefs(body); len(refs) > 0 {
		if err := normalizeRefs([]map[string]interface{}{body}, &state.Rule{}); err != nil {
			return err
		}
		if !reflect.DeepEqual(refs, state.BodyRefs(body)) {
			if r.Body, err = json.Marshal(body); err != nil {
				return fieldErr("body", "body: %s", err.Error())
			}
		}
	}
	// Опции записи — теми же полями, что у PATCH, поверх правила без них.
	options, p := *r, RulePatch{}
	if r.DNS != nil {
		d := *r.DNS
		strategy := state.RuleIPStrategy(&d)
		p.IPStrategy = &strategy
		p.DNS = &RuleDNSPatch{Enabled: &d.Enabled, ServerTag: &d.ServerTag, BlockHTTPS: &d.BlockHTTPS, FixedIPs: &d.FixedIPs}
	}
	addSetOptions(&p, *r)
	options.DNS, options.SrsMode, options.UpdateIntervalHours, options.DownloadDetour = nil, "", nil, ""
	if err := patchOwnOptions(st, td, decls, &options, p); err != nil {
		return err
	}
	*r = options
	return nil
}

// checkAddedPreset — поля нового готового правила: те, что есть в его окне.
func checkAddedPreset(st *state.State, td *template.TemplateData, r *state.Rule) error {
	bare, p := *r, RulePatch{Vars: map[string]*string{}}
	for name, value := range r.Vars {
		v := value
		p.Vars[name] = &v
	}
	addSetOptions(&p, *r)
	bare.Vars, bare.SrsMode, bare.UpdateIntervalHours, bare.DownloadDetour = nil, "", nil, ""
	if err := patchPresetRule(st, td, &bare, p); err != nil {
		return err
	}
	*r = bare
	return nil
}

// addSetOptions — настройки наборов записи как присланные поля.
func addSetOptions(p *RulePatch, r state.Rule) {
	if r.SrsMode != "" {
		p.SrsMode = &r.SrsMode
	}
	if r.UpdateIntervalHours != nil {
		p.UpdateIntervalHours = &r.UpdateIntervalHours
	}
	if r.DownloadDetour != "" {
		p.DownloadDetour = &r.DownloadDetour
	}
}

const nameTakenText = "the name conflicts with the rule %q: choose another one"

// otherRuleNames — имена прочих своих правил.
func otherRuleNames(st *state.State, self *state.Rule) []string {
	var out []string
	skipped := false
	for _, o := range st.Rules {
		switch {
		case o.Kind == state.RuleKindPreset:
		case !skipped && sameJSON(o, *self):
			skipped = true
		default:
			out = append(out, o.Name)
		}
	}
	return out
}

// patchRuleBody кладёт в правило присланное тело. Тело, которое по смыслу
// прежнее, остаётся байт в байт.
func patchRuleBody(r *state.Rule, p RulePatch) error {
	if p.Parts != nil {
		next := *r
		next.Body = p.Parts
		parts, ok := next.RuleParts()
		if !ok || len(parts) == 0 {
			return refuseRule("body", "body: a rule of several parts is a non-empty list of JSON objects")
		}
		if was, multi := r.RuleParts(); multi && reflect.DeepEqual(was, parts) {
			return nil
		}
		if err := normalizeRefs(parts, r); err != nil {
			return err
		}
		raw, err := json.Marshal(parts)
		if err != nil {
			return fieldErr("body", "body: %s", err.Error())
		}
		r.Body = raw
		state.NormalizeRuleRecord(r)
		return nil
	}
	if r.IsMultiPart() {
		parts, _ := r.RuleParts()
		return refuseRule("body", "the rule holds %d parts: send body as the whole list of parts, one object in the list makes it an ordinary rule", len(parts))
	}
	was, err := r.BodyMap()
	if err != nil {
		return fieldErr("body", "body: %s", err.Error())
	}
	body := mergeRuleBody(was, p.Body)
	if reflect.DeepEqual(was, body) {
		return nil
	}
	if err := normalizeRefs([]map[string]interface{}{body}, r); err != nil {
		return err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fieldErr("body", "body: %s", err.Error())
	}
	r.Body = raw
	state.NormalizeRuleRecord(r)
	r.SetRuleSetOptions(r.RuleSetOptions()) // наборов не осталось — их настроек тоже
	return nil
}

// mergeRuleBody — mergeBody, где цель — одно целое: новый `outbound` снимает
// прежний отказ (`action`, `method`), а новое `action` — прежний выход, как
// выбор Direction в окне. Своё действие правила (sniff, resolve…) выходом не
// снимается: об этом — отказ.
func mergeRuleBody(was, patch map[string]interface{}) map[string]interface{} {
	out := mergeBody(was, patch)
	drop := func(keys ...string) {
		for _, k := range keys {
			if _, sent := patch[k]; !sent {
				delete(out, k)
			}
		}
	}
	if patch["outbound"] != nil && state.RuleOwnAction(was) == "" {
		drop("action", "method")
	}
	if action := patch["action"]; action != nil && action != "route" {
		drop("outbound", "method")
	}
	return out
}

// normalizeRefs приводит новые ссылки на наборы к форме окна и проверяет
// файлы; прежние ссылки правила was не проверяются.
func normalizeRefs(bodies []map[string]interface{}, was *state.Rule) error {
	kept := map[string]bool{}
	for _, ref := range state.RuleRefs(*was) {
		kept[ref] = true
	}
	var bad error
	for _, body := range bodies {
		state.WalkRuleTree(body, func(_ []int, node map[string]interface{}, _ bool) bool {
			refs := state.NodeRefs(node)
			if len(refs) == 0 {
				return true
			}
			out := make([]interface{}, len(refs))
			for i, ref := range refs {
				if !kept[ref] {
					checked, err := services.RuleSetRef(strings.TrimSpace(ref))
					if err != nil {
						bad = refuseRule("body.refs", "body.refs: %s", err.Error())
						return false
					}
					ref = checked
				}
				out[i] = ref
			}
			node[state.RuleKeyRefs] = out
			return true
		})
		if bad != nil {
			return bad
		}
	}
	return nil
}

// checkOwnRule — то, без чего окно правило не сохраняет: условие, цель только у
// корня и известная.
func checkOwnRule(r state.Rule, known map[string]bool) error {
	if !r.IsMultiPart() {
		body, err := r.BodyMap()
		if err != nil {
			return fieldErr("body", "body: %s", err.Error())
		}
		conditions := 0
		for k := range body {
			if !state.IsRuleTargetKey(k) {
				conditions++
			}
		}
		if conditions == 0 {
			return refuseRule("body", "add at least one condition: without it the rule would catch all traffic")
		}
		if state.RuleHasNestedTarget(body) {
			return refuseRule("body", "only the rule itself has a target (outbound or action): remove it from the rules inside groups")
		}
		if _, has := body["outbound"]; has && state.RuleOwnAction(body) != "" {
			return refuseRule("body.outbound", "a rule with the action %q has no Direction: remove outbound, or send \"action\": null with it", state.RuleOwnAction(body))
		}
	}
	var fe *FieldError
	if err := checkRuleTarget(r, known); errors.As(err, &fe) {
		return refuseRule(fe.Field, "%s", fe.Msg)
	}
	if _, err := r.DecodeBody(); err != nil {
		return refuseRule("body", "%s", err.Error())
	}
	return nil
}

// patchPartsOut — vars своего правила: только Направление частей с `@outbound`.
func patchPartsOut(r *state.Rule, vars map[string]*string) error {
	parts, _ := r.RuleParts()
	for _, name := range sortedNames(vars) {
		if name != state.RulePartOutVar || !state.PartsUseOut(parts) {
			return refuseRule("vars."+name, "vars are the fields of a preset rule; your own rule has only vars.%s, and only when a part of it holds \"outbound\": %q", state.RulePartOutVar, state.RulePartOutRef)
		}
	}
	if v, sent := vars[state.RulePartOutVar]; sent {
		out := ""
		if v != nil {
			out = strings.TrimSpace(*v)
		}
		r.SetPartsOut(out)
	}
	return nil
}

func patchSetOptions(st *state.State, td *template.TemplateData, r *state.Rule, p RulePatch, file bool) error {
	if p.SrsMode != nil && *p.SrsMode != r.SrsMode {
		switch *p.SrsMode {
		case "", state.SrsModeLocal, state.SrsModeRemote:
		default:
			return refuseRule("srs_mode", "srs_mode must be %s, %s or null for the common setting, got %q", state.SrsModeLocal, state.SrsModeRemote, *p.SrsMode)
		}
		if file && *p.SrsMode == state.SrsModeRemote {
			return refuseRule("srs_mode", "a rule with a rule set from a file always works in mode %s", state.SrsModeLocal)
		}
		r.SrsMode = *p.SrsMode
	}
	if p.UpdateIntervalHours != nil {
		hours := *p.UpdateIntervalHours
		if hours != nil && *hours < 0 {
			return refuseRule("update_interval_hours", "update_interval_hours must be 0 (never) or more, null for the common setting")
		}
		r.UpdateIntervalHours = hours
	}
	if p.DownloadDetour != nil {
		tag := strings.TrimSpace(*p.DownloadDetour)
		if known := KnownRuleTargets(st, td); tag != "" && tag != r.DownloadDetour && !known[tag] {
			return refuseRule("download_detour", "%s", unknownOutbound("", tag, known).Msg)
		}
		r.DownloadDetour = tag
	}
	return nil
}

// patchRuleDNS — вкладка DNS окна: ответ — DNS Final, свой сервер или
// адреса, что-то одно; присланное поле одного ответа снимает другой.
func patchRuleDNS(e *DNSEditor, r *state.Rule, p *RuleDNSPatch, strategy *string) error {
	d := state.RuleDNS{}
	if r.DNS != nil {
		d = *r.DNS
	}
	// Старая галка Force IPv4 читается как IPv4 only.
	d.Strategy, d.ForceIPv4 = state.RuleIPStrategy(r.DNS), false
	if p != nil {
		if p.FixedIPs != nil {
			ips := []string{}
			for i, raw := range *p.FixedIPs {
				ip := strings.TrimSpace(raw)
				if net.ParseIP(ip) == nil {
					field := fmt.Sprintf("dns.fixedIps[%d]", i)
					return refuseRule(field, "%s: %q is not an IPv4 or IPv6 address", field, raw)
				}
				ips = append(ips, ip)
			}
			d.FixedIPs = ips
			if len(ips) > 0 && p.Enabled == nil {
				d.Enabled = false
			}
		}
		if p.ServerTag != nil {
			tag := strings.TrimSpace(*p.ServerTag)
			if tag != "" && tag != d.ServerTag {
				srv, err := e.Server(tag)
				if err != nil {
					return refuseRule("dns.serverTag", "unknown dns server %q: take the tag from GET /state/dns/servers", tag)
				}
				if !srv.Enabled {
					return refuseRule("dns.serverTag", "dns server %q is switched off: switch it on first", tag)
				}
			}
			d.ServerTag = tag
		}
		if p.Enabled != nil {
			d.Enabled = *p.Enabled
			if d.Enabled && p.FixedIPs == nil {
				d.FixedIPs = nil
			}
		}
		if p.BlockHTTPS != nil {
			d.BlockHTTPS = *p.BlockHTTPS
		}
		if p.ForceIPv4 != nil {
			switch {
			case *p.ForceIPv4 && strategy != nil && *strategy != "ipv4_only":
				return refuseRule("dns.forceIpv4", "dns.forceIpv4 is the old form of resolve.strategy ipv4_only: send only resolve")
			case *p.ForceIPv4:
				d.Strategy = "ipv4_only"
			case d.Strategy == "ipv4_only":
				d.Strategy = ""
			}
		}
	}
	if d.Enabled && d.ServerTag == "" && !d.FixedActive() {
		return refuseRule("dns.serverTag", "dns.enabled needs a server: send dns.serverTag too")
	}
	if strategy != nil {
		known := *strategy == ""
		for _, s := range state.RuleIPStrategies {
			known = known || s == *strategy
		}
		if !known {
			return refuseRule("resolve.strategy", "resolve.strategy must be %s, or null for not set, got %q", strings.Join(state.RuleIPStrategies, ", "), *strategy)
		}
		d.Strategy = *strategy
	}
	r.DNS = state.CloneRuleDNS(&d)
	return nil
}

// ── Готовое правило ──────────────────────────────────────────────

func patchPresetRule(st *state.State, td *template.TemplateData, r *state.Rule, p RulePatch) error {
	field := ""
	switch {
	case p.Name != nil:
		field = "name"
	case p.Body != nil || p.Parts != nil:
		field = "body"
	case p.DNS != nil || p.IPStrategy != nil:
		field = p.dnsField()
	}
	switch {
	case field == "dns":
		return refuseRule(field, "%q is a ready rule of the template and has no dns options: its fields are in vars, see GET /state/rule?ref=%s; its DNS part, when it has one, is switched with PATCH /state/dns/rules/enabled?key=%s", r.Ref, r.Ref, presetDNSRuleKey(r.Ref))
	case field != "":
		return refuseRule(field, "%q is a ready rule of the template: its %s comes from there. What can be changed is in vars, see GET /state/rule?ref=%s", r.Ref, field, r.Ref)
	case p.Vars == nil && !p.setOptions():
		return nil
	case td == nil:
		return refuseRule("ref", "the template is not available: preset %q cannot be checked", r.Ref)
	}
	tpl := template.PresetByID(td.Presets, r.Ref)
	if tpl == nil {
		return refuseRule("ref", "the template no longer has preset %q: the rule does nothing, delete it", r.Ref)
	}
	if p.Vars != nil {
		if err := newPresetForm(st, td, tpl).patch(r, p.Vars); err != nil {
			return err
		}
	}
	if p.setOptions() {
		if len(tpl.RemoteRuleSets(r.Vars)) == 0 {
			return refuseRule(p.setOptionField(), "%q downloads no rule sets: %s does not apply to it", r.Ref, p.setOptionField())
		}
		return patchSetOptions(st, td, r, p, false)
	}
	return nil
}

// presetForm — поля окна готового правила при этом состоянии.
type presetForm struct {
	st     *state.State
	td     *template.TemplateData
	tpl    *template.Preset
	target template.TargetSpec
	vars   map[string]string // переменные шаблона
}

func newPresetForm(st *state.State, td *template.TemplateData, tpl *template.Preset) *presetForm {
	f := &presetForm{st: st, td: td, tpl: tpl, target: build.TargetSpecFromState(st)}
	f.vars = templateValues(st, td)
	return f
}

// has — поле есть в окне: не служебное и по силам ядру.
func (f *presetForm) has(v *template.PresetVar) bool {
	return !v.IsInternal() && (v.Name != build.FastFailVar || build.FastFailAvailable(f.target))
}

// off — почему поле сейчас скрыто или погашено; пусто — действует.
func (f *presetForm) off(v *template.PresetVar, vars map[string]string) string {
	if f.tpl.VarShown(v, vars) && f.tpl.VarEnabled(v, vars, f.vars, f.target) {
		return ""
	}
	names := []string{}
	for _, d := range template.NormalizeGate(v.EnableRaw(), v.If, v.IfOr).Deps() {
		names = append(names, strings.TrimPrefix(d, "@"))
	}
	return "it depends on " + strings.Join(names, ", ")
}

// options — закрытый список значений; nil — список не закрыт.
func (f *presetForm) options(v *template.PresetVar) []string {
	enum, tags, _ := v.DecodeOptions()
	switch v.Type {
	case "bool":
		return []string{"true", "false"}
	case "enum":
		out := make([]string, len(enum))
		for i, e := range enum {
			out[i] = e.Value
		}
		return out
	case "outbound":
		return tags
	case "dns_server":
		known := make([]string, len(f.st.DNS.Servers))
		for i, srv := range f.st.DNS.Servers {
			known[i] = dnsServerTag(srv)
		}
		return f.tpl.DNSServerChoices(v, known)
	}
	return nil
}

func (f *presetForm) patch(r *state.Rule, sent map[string]*string) error {
	next := make(map[string]string, len(r.Vars)+len(sent))
	for k, v := range r.Vars {
		next[k] = v
	}
	fields := map[string]*template.PresetVar{}
	var names []string
	for i := range f.tpl.Vars {
		if v := &f.tpl.Vars[i]; f.has(v) {
			fields[v.Name] = v
			names = append(names, v.Name)
		}
	}
	for _, name := range sortedNames(sent) {
		field := "vars." + name
		v := fields[name]
		if v == nil {
			if len(names) == 0 {
				return refuseRule(field, "preset %q has no field %q: it has no fields at all, it is only switched on, off and moved", r.Ref, name)
			}
			return refuseRule(field, "preset %q has no field %q; it has: %s", r.Ref, name, strings.Join(names, ", "))
		}
		value := ""
		if sent[name] != nil {
			value = strings.TrimSpace(*sent[name])
		}
		if value == "" { // пустое — умолчание, как в окне
			delete(next, name)
			continue
		}
		if value != f.tpl.FormValue(r.Vars, name) {
			if err := f.checkValue(v, field, value); err != nil {
				return err
			}
		}
		next[name] = value
	}
	// Поле, которое в окне погашено, не меняют: значение ни на что не влияло бы.
	// Условие смотрится по итогу — включатель можно прислать вместе с полем.
	for _, name := range sortedNames(sent) {
		if f.tpl.FormValue(next, name) == f.tpl.FormValue(r.Vars, name) {
			continue
		}
		if why := f.off(fields[name], next); why != "" {
			return refuseRule("vars."+name, "vars.%s does not work now: %s", name, why)
		}
	}
	f.tpl.UniqueTextLists(next)
	r.Vars, _, _ = state.NormalizeRecordVarMap(next, template.PresetRecordVarDecls(f.tpl), "")
	return nil
}

func (f *presetForm) checkValue(v *template.PresetVar, field, value string) error {
	if value == v.Default {
		return nil
	}
	switch v.Type {
	case "number":
		if _, err := strconv.Atoi(value); err != nil {
			return refuseRule(field, "%s must be a whole number, got %q", field, value)
		}
		return nil
	case "outbound":
		if f.options(v) == nil {
			known := RuleTargets(f.st, f.td)
			known["reject"], known["drop"] = true, true
			if !known[value] {
				return refuseRule(field, "%s: %s", field, unknownOutbound("", value, known).Msg)
			}
			return nil
		}
	}
	options := f.options(v)
	if options == nil {
		return nil
	}
	for _, o := range options {
		if o == value {
			return nil
		}
	}
	return refuseRule(field, "%s must be one of %s, got %q", field, strings.Join(options, ", "), value)
}

func sortedNames(m map[string]*string) []string {
	out := make([]string, 0, len(m))
	for name := range m {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// ── Порядок ──────────────────────────────────────────────────────

// RuleAt — место правила в списке.
type RuleAt struct {
	Num  int    `json:"num"`
	Name string `json:"name,omitempty"`
	Ref  string `json:"ref,omitempty"`
}

// ruleSortable — можно ли двигать правило; без шаблона голову выдаёт номер.
func ruleSortable(td *template.TemplateData) func(state.Rule) bool {
	if td == nil {
		return func(r state.Rule) bool { return !fixedHead(nil, r) }
	}
	return func(r state.Rule) bool { return template.RuleSortable(td.Presets, r) }
}

// MoveRule ставит правило сразу после другого, after == nil — на первое место,
// какое ему можно занять: под закреплённой головой. Номера меняет тот же
// перенос, что у перетаскивания в окне (state.MoveRule). Возвращает список в
// новом порядке.
func MoveRule(st *state.State, td *template.TemplateData, sel RuleSelector, after *RuleSelector) ([]RuleAt, bool, error) {
	// Место считается по списку, каким его видит окно: досеянная голова в нём
	// есть, даже если в файле её нет.
	rules := append([]state.Rule(nil), st.Rules...)
	if td != nil {
		rules = state.NormalizeRuleOrder(rules, template.RuleOrderSpecs(td.Presets))
	} else {
		state.MarkRuleOrder(rules, nil)
	}
	sortable := ruleSortable(td)
	from, err := matchRule(rules, sel)
	if err != nil {
		return nil, false, err
	}
	if r := rules[from]; !sortable(r) {
		hint := ""
		if tpl := presetOf(td, r.Ref); tpl != nil && tpl.DeclaresVar(state.MoveEnabledVar) {
			hint = fmt.Sprintf(": allow moving it first, PATCH /state/rule?ref=%s with {\"vars\":{\"%s\":\"true\"}}", r.Ref, state.MoveEnabledVar)
		}
		return nil, false, refuseRule("rule", "%q is fixed at the head of the list%s", r.Ref, hint)
	}
	to := 0
	if after != nil {
		k, err := matchRule(rules, *after)
		if err != nil {
			return nil, false, fmt.Errorf("after: %w", err)
		}
		if k == from {
			return nil, false, refuseRule("after", "a rule cannot stand after itself")
		}
		to = k + 1
		if from < k {
			to = k // правило сначала уходит со своего места
		}
	}
	if first := state.FirstSortableRule(rules, sortable); to < first {
		to = first
	}
	order, moved := state.MoveRule(rules, from, to, sortable)
	if moved {
		next := make([]state.Rule, 0, len(rules))
		for _, k := range order {
			next = append(next, rules[k])
		}
		rules = next
		// Досеянное на диск не пишется: это дело загрузки.
		saved := map[string]bool{}
		for _, r := range st.Rules {
			if r.Kind == state.RuleKindPreset {
				saved[r.Ref] = true
			}
		}
		kept := make([]state.Rule, 0, len(rules))
		for _, r := range rules {
			if r.Kind != state.RuleKindPreset || saved[r.Ref] {
				kept = append(kept, r)
			}
		}
		SetRules(st, td, kept)
	}
	out := make([]RuleAt, len(rules))
	for i, r := range rules {
		out[i] = RuleAt{Num: ruleNum(r), Name: r.Name, Ref: r.Ref}
	}
	return out, moved, nil
}

func presetOf(td *template.TemplateData, ref string) *template.Preset {
	if td == nil {
		return nil
	}
	return template.PresetByID(td.Presets, ref)
}

package stateedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// directOutTag — системный прямой выход шаблона лаунчера; известен всегда,
// даже когда шаблон не прочитался (как умолчание импорта бэкапа).
const directOutTag = "direct-out"

// KnownRuleTargets — корневые имена, на которые законно метят правило,
// detour DNS-сервера и которые заняты для нового корневого узла: занятые
// имена состояния (state.TakenRootTags), Направления после слияния с
// шаблоном и пресетами с их `-auto` и опциями `include`, системные теги
// шаблона (`direct-out`, тег блокировки, outbound'ы и endpoint'ы `config`).
// Тот же состав, что у KnownRuleTargetTags Конфигуратора. td == nil —
// шаблон не прочитался: остаются имена состояния и умолчания системных.
func KnownRuleTargets(st *state.State, td *template.TemplateData) map[string]bool {
	known := state.TakenRootTags(st)
	add := func(tag string) {
		if tag = strings.TrimSpace(tag); tag != "" {
			known[tag] = true
		}
	}
	for _, d := range build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st)) {
		add(d.Tag)
		if d.Auto != nil {
			add(d.AutoTag())
		}
		for _, o := range d.AddOutbounds {
			add(o)
		}
	}
	add(directOutTag)
	if td == nil {
		add(template.DefaultDirectionBlockTag)
		return known
	}
	add(td.DirectionBlockTag())
	for _, t := range td.SystemOutboundTags() {
		add(t)
	}
	return known
}

// RuleTargets — KnownRuleTargets и серверы папок, годные в цели (SPEC 205
// §13). Только для цели правила и detour DNS-сервера: занятых имён и целей
// route.final серверы папок не прибавляют.
func RuleTargets(st *state.State, td *template.TemplateData) map[string]bool {
	known := KnownRuleTargets(st, td)
	for tag := range state.FolderTargets(st.Sources) {
		known[tag] = true
	}
	return known
}

// AddRule ставит одно правило на ось и возвращает его номер.
//
// Проверки — те, что у окна правила и у PatchRule: запись разбирается
// DecodeBody; у inline/srs имя свободно, есть условие и известная цель, верны
// DNS и настройки наборов; у preset `ref` — пресет шаблона, которого ещё нет
// среди правил и который не голова оси, а значения полей — те, что даёт окно.
//
// Номер без значения: у пресета — его якорь из шаблона (так пресет встаёт и
// из библиотеки UI, и при загрузке — MarkRuleOrder), у inline/srs —
// NextUserRuleNum. Массив остаётся отсортированным по оси. После пресета
// DNS-записи и Направления пресетов синхронизируются, как при сохранении в
// Конфигураторе.
func AddRule(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, r state.Rule) (int, error) {
	// SPEC 188: запись старой формы (`refs` на записи) — к норме 1.1.179 до
	// проверок: ссылки в тело корня, вид из дерева.
	state.NormalizeRuleRecord(&r)
	if _, err := r.DecodeBody(); err != nil {
		return 0, fieldErr("rule", "%s", err.Error())
	}
	var specs map[string]state.RuleOrderSpec
	if td != nil {
		specs = template.RuleOrderSpecs(td.Presets)
	}
	switch r.Kind {
	case state.RuleKindInline, state.RuleKindSrs:
		if err := checkAddedRule(st, td, decls, &r); err != nil {
			return 0, err
		}
	case state.RuleKindPreset:
		if td == nil {
			return 0, fieldErr("ref", "template is not available: preset %q cannot be checked", r.Ref)
		}
		spec, ok := specs[r.Ref]
		if !ok {
			return 0, fieldErr("ref", "unknown preset %q", r.Ref)
		}
		if !spec.Sortable {
			return 0, fieldErr("ref", "preset %q is a fixed head of the rule axis; the loader seeds it itself", r.Ref)
		}
		for i := range st.Rules {
			if st.Rules[i].Kind == state.RuleKindPreset && st.Rules[i].Ref == r.Ref {
				return 0, fieldErr("ref", "preset %q is already in rules (num %d)", r.Ref, ruleNum(st.Rules[i]))
			}
		}
		if err := checkAddedPreset(st, td, &r); err != nil {
			return 0, err
		}
		if r.Num == nil {
			n := spec.Num
			r.Num = &n
		}
	}
	if r.Num == nil {
		n := state.NextUserRuleNum(st.Rules)
		r.Num = &n
	}
	if *r.Num < state.MinSortableRuleNum {
		return 0, fieldErr("num", "num must be >= %d: lower positions belong to the fixed head of the axis", state.MinSortableRuleNum)
	}
	num := *r.Num
	next := state.SortRulesByNum(append(append([]state.Rule(nil), st.Rules...), r))
	SetRules(st, td, next)
	return num, nil
}

// RuleSelector — какое правило взять: ровно одно из полей.
type RuleSelector struct {
	Num  *int
	Name string
	Ref  string
	// Key — имя своего правила или id пресета.
	Key string
}

// findRule — индекс ровно одного правила, которое можно удалить и выключить:
// голова оси (несортируемый пресет) — отказ, удалить её нельзя, загрузчик
// досеет её снова, а выключить не даёт и Конфигуратор.
func findRule(st *state.State, td *template.TemplateData, sel RuleSelector) (int, error) {
	i, err := matchRule(st.Rules, sel)
	if err == nil {
		err = refuseFixedHead(td, st.Rules[i])
	}
	if err != nil {
		return -1, err
	}
	return i, nil
}

// matchRule — индекс ровно одного правила. Совпало несколько — *AmbiguousError
// с их номерами (повторять тогда по num); ни одного — ErrNotFound.
func matchRule(rules []state.Rule, sel RuleSelector) (int, error) {
	set := 0
	for _, given := range []bool{sel.Num != nil, sel.Name != "", sel.Ref != "", sel.Key != ""} {
		if given {
			set++
		}
	}
	if set != 1 {
		return -1, fieldErr("selector", "exactly one of num, name, ref is required")
	}
	var hits []int
	for i := range rules {
		r := &rules[i]
		preset := r.Kind == state.RuleKindPreset
		switch {
		case sel.Num != nil && r.Num != nil && *r.Num == *sel.Num,
			sel.Name != "" && !preset && r.Name == sel.Name,
			sel.Ref != "" && preset && r.Ref == sel.Ref,
			sel.Key != "" && ruleKey(*r) == sel.Key:
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 0:
		return -1, fmt.Errorf("rule: %w", ErrNotFound)
	case 1:
		return hits[0], nil
	}
	nums := make([]int, 0, len(hits))
	for _, i := range hits {
		nums = append(nums, ruleNum(rules[i]))
	}
	return -1, &AmbiguousError{Msg: fmt.Sprintf("%d rules match; repeat with num", len(hits)), Nums: nums}
}

// ruleKey — имя своего правила или id пресета.
func ruleKey(r state.Rule) string {
	if r.Kind == state.RuleKindPreset {
		return r.Ref
	}
	return r.Name
}

// fixedHead — правило — голова оси: несортируемый пресет, включён всегда.
func fixedHead(td *template.TemplateData, r state.Rule) bool {
	if r.Kind != state.RuleKindPreset {
		return false
	}
	if td == nil {
		// Без шаблона голову выдаёт номер; с шаблоном номер 0 может стоять и у
		// обычного пресета, поднятого над головой («Allow moving this rule»).
		return ruleNum(r) < state.MinSortableRuleNum
	}
	p := template.PresetByID(td.Presets, r.Ref)
	return p != nil && !p.IsSortable()
}

func refuseFixedHead(td *template.TemplateData, r state.Rule) error {
	if !fixedHead(td, r) {
		return nil
	}
	return fieldErr("selector", "preset %q is a fixed head of the rule axis: it is always on and cannot be deleted", r.Ref)
}

// DeleteRule снимает ровно одно правило (findRule).
func DeleteRule(st *state.State, td *template.TemplateData, sel RuleSelector) (state.Rule, error) {
	i, err := findRule(st, td, sel)
	if err != nil {
		return state.Rule{}, err
	}
	r := st.Rules[i]
	next := append(append([]state.Rule(nil), st.Rules[:i]...), st.Rules[i+1:]...)
	SetRules(st, td, next)
	return r, nil
}

// SetRuleEnabled включает или выключает ровно одно правило. У пресета следом
// меняются его DNS-записи и Направления (SetRules), как от галки в
// Конфигураторе. Пресет, которого нет в шаблоне, не включается.
func SetRuleEnabled(st *state.State, td *template.TemplateData, sel RuleSelector, enabled bool) (state.Rule, bool, error) {
	i, err := findRule(st, td, sel)
	if err != nil {
		return state.Rule{}, false, err
	}
	r := st.Rules[i]
	if r.Enabled == enabled {
		return r, false, nil
	}
	if err := switchRule(td, &r, enabled); err != nil {
		return state.Rule{}, false, err
	}
	next := append([]state.Rule(nil), st.Rules...)
	next[i] = r
	SetRules(st, td, next)
	return r, true, nil
}

// switchRule включает или выключает правило в самой записи.
func switchRule(td *template.TemplateData, r *state.Rule, enabled bool) error {
	if err := refuseFixedHead(td, *r); err != nil {
		return err
	}
	if enabled && r.Kind == state.RuleKindPreset && td != nil && template.PresetByID(td.Presets, r.Ref) == nil {
		return fieldErr("ref", "preset %q is not in the template: it cannot be switched on", r.Ref)
	}
	r.Enabled = enabled
	return nil
}

// SetRules ставит состоянию правила. Если при этом сменился набор пресетов
// (добавлен, удалён, включён, выключен), делает то же, что Конфигуратор:
// DNS-записи и Направления пресетов следуют за включёнными, а группа, на
// которую ещё ведут, остаётся собственным Направлением
// (build.SyncPresetGroups). Набор прежний — DNS и Направления не меняются.
//
// Сравниваются и синхронизируются правила такими, какими их увидит загрузка:
// неотчуждаемый пресет, которого нет в списке, она досеет, и его DNS-записи и
// группы уходить не должны.
//
// Записи старой формы переводятся в ссылки по ПРЕЖНИМ правилам, как при
// загрузке в окно: пресеты, под которыми они записаны, — прежние. Без шаблона
// синхронизировать не с чем.
func SetRules(st *state.State, td *template.TemplateData, rules []state.Rule) {
	setRules(st, td, rules, false)
}

// setRules — SetRules; resync — привести DNS-записи и Направления пресетов и
// при прежнем их наборе: от переменных пресета зависят состав и имена групп.
func setRules(st *state.State, td *template.TemplateData, rules []state.Rule, resync bool) {
	if td == nil {
		st.Rules = rules
		return
	}
	specs := template.RuleOrderSpecs(td.Presets)
	loaded := func(rules []state.Rule) []state.Rule {
		return state.NormalizeRuleOrder(append([]state.Rule(nil), rules...), specs)
	}
	before, after := loaded(st.Rules), loaded(rules)
	if !resync && samePresets(before, after) {
		st.Rules = rules
		return
	}
	target := build.TargetSpecFromState(st)
	build.MigrateOutboundsToReferencedShape(&st.Directions, before, td, target)
	state.SyncDNSOptionsWithActivePresets(after, &st.DNS, template.PresetLiteMap(td.Presets))
	st.Rules = after
	build.SyncPresetGroups(st, td, target)
	st.Rules = rules // досеянное на диск не пишется: это дело загрузки
}

// samePresets — в списках одни и те же пресеты в одном состоянии. Порядок и
// переменные не сравниваются.
func samePresets(a, b []state.Rule) bool {
	enabled := func(rules []state.Rule) map[string]bool {
		out := map[string]bool{}
		for i := range rules {
			if rules[i].Kind == state.RuleKindPreset {
				out[rules[i].Ref] = rules[i].Enabled
			}
		}
		return out
	}
	return reflect.DeepEqual(enabled(a), enabled(b))
}

func ruleNum(r state.Rule) int {
	if r.Num == nil {
		return state.DefaultRuleNum
	}
	return *r.Num
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// checkRuleTarget — у правила есть цель, и она известна: тело несёт `outbound`
// или `action`, а `outbound` — из known. known[""] — годится и без цели.
func checkRuleTarget(r state.Rule, known map[string]bool) error {
	if r.IsMultiPart() {
		return checkRuleParts(r, known)
	}
	body, err := r.BodyMap()
	if err != nil {
		return fieldErr("body", "body: %s", err.Error())
	}
	out, _ := body["outbound"].(string)
	action, _ := body["action"].(string)
	if strings.TrimSpace(out) == "" && strings.TrimSpace(action) == "" && !known[""] {
		return fieldErr("body", "body must carry outbound or action")
	}
	if out != "" && !known[out] {
		return unknownOutbound("body.outbound", out, known)
	}
	return nil
}

func unknownOutbound(field, out string, known map[string]bool) *FieldError {
	names := make([]string, 0, len(known))
	for _, name := range sortedSet(known) {
		if name != "" {
			names = append(names, name)
		}
	}
	return &FieldError{Field: field, Msg: fmt.Sprintf("unknown outbound %q; known: %s", out, strings.Join(names, ", "))}
}

// checkRuleParts — проверка записи-правила из частей (контракт 1.1.215):
// части не разбираются, но `refs` в части не поддерживается, а цель
// `outbound` части — известное корневое имя, как у тела-объекта.
func checkRuleParts(r state.Rule, known map[string]bool) error {
	parts, ok := r.RuleParts()
	if !ok || len(parts) == 0 {
		return fieldErr("body", "body: enter at least one rule object")
	}
	for i, p := range parts {
		if state.RulePartHasRefs(p) {
			return fieldErr("body", "body[%d]: \"refs\" works only in a single-rule body", i)
		}
		if out, _ := p["outbound"].(string); out != "" {
			if out == state.RulePartOutRef {
				// Направление правила (контракт 1.1.216): выбор — vars.outbound.
				out = r.PartsOut()
				if !state.PartsOutUsable(out) {
					return fieldErr("vars.outbound", "body[%d].outbound is %q: choose the rule's outbound in vars.outbound (an outbound tag, not reject or drop)", i, state.RulePartOutRef)
				}
			}
			if !known[out] {
				return unknownOutbound(fmt.Sprintf("body[%d].outbound", i), out, known)
			}
		}
	}
	return nil
}

// lostRuleTargets — цели правила не из known; "" — цели нет вовсе.
func lostRuleTargets(r state.Rule, known map[string]bool) []string {
	var targets, lost []string
	switch {
	case r.Kind != state.RuleKindInline && r.Kind != state.RuleKindSrs:
		return nil
	case r.IsMultiPart():
		targets = r.RulePartOutbounds()
	default:
		body, err := r.BodyMap()
		if err != nil {
			return nil
		}
		out, _ := body["outbound"].(string)
		if action, _ := body["action"].(string); out == "" && strings.TrimSpace(action) != "" {
			return nil
		}
		targets = []string{out}
	}
	for _, t := range targets {
		if !known[t] {
			lost = append(lost, t)
		}
	}
	return lost
}

// CheckNewRules — новые правила присланного списка, теми же проверками, что у
// AddRule: имя свободно, условие есть, настройки годны. Правило, которое уже стоит в
// настройках таким же, не судится. add — список дописывается, а не заменяет прежний.
// Поле отказа — rules[i]….
func CheckNewRules(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, sent []state.Rule, add bool) error {
	print := func(r state.Rule) string {
		r.Num, r.Enabled = nil, false // передвинуть и включить — не новое правило
		if raw, err := json.Marshal(r); err == nil {
			var plain interface{}
			if json.Unmarshal(raw, &plain) == nil { // порядок ключей тела не важен
				raw, _ = json.Marshal(plain)
			}
			return string(raw)
		}
		return ""
	}
	stood := map[string]int{}
	others := *st
	others.Rules = nil
	if add {
		others.Rules = append(others.Rules, st.Rules...)
	} else {
		for _, r := range st.Rules {
			stood[print(r)]++
		}
	}
	var fresh []int
	for i, r := range sent {
		if key := print(r); stood[key] > 0 {
			stood[key]--
			others.Rules = append(others.Rules, r)
		} else {
			fresh = append(fresh, i)
		}
	}
	for _, i := range fresh {
		r, err := sent[i], error(nil)
		switch {
		case r.Kind != state.RuleKindPreset:
			err = checkAddedRule(&others, td, decls, &r)
		case td != nil:
			for _, o := range others.Rules {
				if o.Kind == state.RuleKindPreset && o.Ref == r.Ref {
					err = refuseRule("ref", "preset %q is already in rules", r.Ref)
				}
			}
			if err == nil && presetOf(td, r.Ref) != nil {
				err = checkAddedPreset(&others, td, &r)
			}
		}
		var fe *FieldError
		if errors.As(err, &fe) {
			return fieldErr(fmt.Sprintf("rules[%d].%s", i, fe.Field), "rules[%d] %q: %s", i, ruleKey(sent[i]), fe.Msg)
		}
		if err != nil {
			return err
		}
		others.Rules = append(others.Rules, r)
	}
	return nil
}

// CheckNewRuleTargets — цели правил next, которые встанут вместо прежних old:
// проверка та же, что у AddRule, но отказ — только за новую негодную цель.
// Список возвращают таким, каким прочитали, и цель, пропавшая до того, правке
// соседнего правила не мешает. Поле отказа — rules[i]….
func CheckNewRuleTargets(st *state.State, td *template.TemplateData, old, next []state.Rule) error {
	known := RuleTargets(st, td)
	type at struct{ rule, target string }
	byRule, byTarget := map[at]int{}, map[string]int{}
	for _, r := range old {
		for _, t := range lostRuleTargets(r, known) {
			byRule[at{r.Name, t}]++
			byTarget[t]++
		}
	}
	type lost struct {
		rule   int
		target string
	}
	// Сначала правила со своей прежней целью, затем переименованные: иначе
	// отказ назвал бы не то правило.
	var rest []lost
	for i, r := range next {
		for _, t := range lostRuleTargets(r, known) {
			if key := (at{r.Name, t}); byRule[key] > 0 {
				byRule[key]--
				byTarget[t]--
				continue
			}
			rest = append(rest, lost{i, t})
		}
	}
	for _, l := range rest {
		if byTarget[l.target] > 0 {
			byTarget[l.target]--
			continue
		}
		for _, t := range lostRuleTargets(next[l.rule], known) {
			if t != l.target {
				known[t] = true // о ней — своим отказом
			}
		}
		var fe *FieldError
		if err := checkRuleTarget(next[l.rule], known); errors.As(err, &fe) {
			return fieldErr(fmt.Sprintf("rules[%d].%s", l.rule, fe.Field), "rules[%d] %q: %s. Nothing was changed", l.rule, next[l.rule].Name, fe.Msg)
		}
	}
	return nil
}

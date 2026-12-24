package stateedit

import (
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
// Проверки — те, что не пропускает форма правила Конфигуратора: запись
// разбирается DecodeBody; у inline/srs тело несёт `outbound` или `action`, и
// цель `outbound` — известная (RuleTargets); у preset `ref`
// — пресет шаблона, которого ещё нет среди правил и который не голова оси.
//
// Номер без значения: у пресета — его якорь из шаблона (так пресет встаёт и
// из библиотеки UI, и при загрузке — MarkRuleOrder), у inline/srs —
// NextUserRuleNum. Массив остаётся отсортированным по оси. После пресета
// DNS-записи и Направления пресетов синхронизируются, как при сохранении в
// Конфигураторе.
func AddRule(st *state.State, td *template.TemplateData, r state.Rule) (int, error) {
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
		if r.IsMultiPart() {
			if err := checkRuleParts(st, td, r); err != nil {
				return 0, err
			}
			break
		}
		body, err := r.BodyMap()
		if err != nil {
			return 0, fieldErr("body", "body: %s", err.Error())
		}
		out, _ := body["outbound"].(string)
		action, _ := body["action"].(string)
		if strings.TrimSpace(out) == "" && strings.TrimSpace(action) == "" {
			return 0, fieldErr("body", "body must carry outbound or action")
		}
		if out != "" {
			if known := RuleTargets(st, td); !known[out] {
				return 0, fieldErr("body.outbound", "unknown outbound %q; known: %s", out, strings.Join(sortedSet(known), ", "))
			}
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
}

// findRule — индекс ровно одного правила. Совпало несколько — *AmbiguousError
// с их номерами (повторять тогда по num); ни одного — ErrNotFound. Голова оси
// (несортируемый пресет) — отказ: удалить её нельзя, загрузчик досеет её снова,
// а выключить не даёт и Конфигуратор.
func findRule(st *state.State, td *template.TemplateData, sel RuleSelector) (int, error) {
	set := 0
	if sel.Num != nil {
		set++
	}
	if sel.Name != "" {
		set++
	}
	if sel.Ref != "" {
		set++
	}
	if set != 1 {
		return -1, fieldErr("selector", "exactly one of num, name, ref is required")
	}
	var hits []int
	for i := range st.Rules {
		r := &st.Rules[i]
		switch {
		case sel.Num != nil && r.Num != nil && *r.Num == *sel.Num,
			sel.Name != "" && r.Kind != state.RuleKindPreset && r.Name == sel.Name,
			sel.Ref != "" && r.Kind == state.RuleKindPreset && r.Ref == sel.Ref:
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 0:
		return -1, fmt.Errorf("rule: %w", ErrNotFound)
	case 1:
	default:
		nums := make([]int, 0, len(hits))
		for _, i := range hits {
			nums = append(nums, ruleNum(st.Rules[i]))
		}
		return -1, &AmbiguousError{Msg: fmt.Sprintf("%d rules match; repeat with num", len(hits)), Nums: nums}
	}
	i := hits[0]
	r := st.Rules[i]
	if r.Kind == state.RuleKindPreset {
		// Без шаблона голову выдаёт номер; с шаблоном номер 0 может стоять и у
		// обычного пресета, поднятого над головой («Allow moving this rule»).
		head := ruleNum(r) < state.MinSortableRuleNum
		if td != nil {
			spec, ok := template.RuleOrderSpecs(td.Presets)[r.Ref]
			head = ok && !spec.Sortable
		}
		if head {
			return -1, fieldErr("selector", "preset %q is a fixed head of the rule axis: it is always on and cannot be deleted", r.Ref)
		}
	}
	return i, nil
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
	if enabled && r.Kind == state.RuleKindPreset && td != nil {
		if _, ok := template.RuleOrderSpecs(td.Presets)[r.Ref]; !ok {
			return state.Rule{}, false, fieldErr("ref", "preset %q is not in the template: it cannot be switched on", r.Ref)
		}
	}
	r.Enabled = enabled
	next := append([]state.Rule(nil), st.Rules...)
	next[i] = r
	SetRules(st, td, next)
	return r, true, nil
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
	if td == nil {
		st.Rules = rules
		return
	}
	specs := template.RuleOrderSpecs(td.Presets)
	loaded := func(rules []state.Rule) []state.Rule {
		return state.NormalizeRuleOrder(append([]state.Rule(nil), rules...), specs)
	}
	before, after := loaded(st.Rules), loaded(rules)
	if samePresets(before, after) {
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

// checkRuleParts — проверка записи-правила из частей (контракт 1.1.215):
// части не разбираются, но `refs` в части не поддерживается, а цель
// `outbound` части — известное корневое имя, как у тела-объекта.
func checkRuleParts(st *state.State, td *template.TemplateData, r state.Rule) error {
	parts, ok := r.RuleParts()
	if !ok || len(parts) == 0 {
		return fieldErr("body", "body: enter at least one rule object")
	}
	var known map[string]bool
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
			if known == nil {
				known = RuleTargets(st, td)
			}
			if !known[out] {
				return fieldErr(fmt.Sprintf("body[%d].outbound", i), "unknown outbound %q; known: %s", out, strings.Join(sortedSet(known), ", "))
			}
		}
	}
	return nil
}

// Package importrules — правила импорта подписки (SPEC 213): «если узел
// такой — выключи / включи / замени поле», которые применяются к каждому
// разбору тела подписки.
//
// Поведение — L×Box (app/lib/models/import_rule.dart,
// app/lib/services/subscription/import_rules.dart), форма хранения —
// контракт (import_rules подписки, contract/docs/BACKUP.md §2). Правила
// работают над телом узла sing-box, а не над текстом подписки, поэтому одно
// правило одинаково действует на ссылки, Xray JSON и INI.
//
// Пакет чистый: ни state, ни config он не импортирует — оба импортируют его.
// go1.20-совместимо (Win7-сборка).
package importrules

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Op — оператор условия.
type Op string

const (
	OpContains Op = "contains"
	OpEquals   Op = "equals"
	OpMatches  Op = "matches"
)

// Match — объединение условий.
type Match string

const (
	MatchAll Match = "all"
	MatchAny Match = "any"
)

// Action — действие правила.
type Action string

const (
	ActionReplace Action = "replace"
	ActionDisable Action = "disable"
	ActionEnable  Action = "enable"
)

// ReplaceMode — режим записи у replace.
type ReplaceMode string

const (
	ModeSet        ReplaceMode = "set"
	ModeSubstitute ReplaceMode = "substitute"
)

// Condition — одно условие: «путь, оператор, образец».
type Condition struct {
	// Path — путь в JSON узла через точку; пусто — весь узел текстом.
	Path          string
	Op            Op
	Pattern       string
	Negate        bool
	CaseSensitive bool

	// extra — ключи, которых эта версия не знает: уезжают обратно как есть.
	extra map[string]json.RawMessage
}

// Rule — одно правило.
type Rule struct {
	Conditions  []Condition
	Match       Match
	Action      Action
	TargetPath  string
	Replacement string
	ReplaceMode ReplaceMode
	// Substitute — что искать внутри значения в режиме substitute: текст, не
	// регулярка (так в L×Box). Пусто — образец условия по тому же пути.
	Substitute string
	// OnlyExisting — режим set меняет поле, только если оно в узле есть; в
	// файле это create_missing: false. Ноль значения — прежнее поведение:
	// поля нет — оно создаётся.
	OnlyExisting bool
	Enabled      bool

	extra map[string]json.RawMessage
}

// Clone — полная копия правила вместе с условиями и незнакомыми ключами. nil
// остаётся nil.
func (r Rule) Clone() Rule {
	if r.Conditions != nil {
		r.Conditions = append(make([]Condition, 0, len(r.Conditions)), r.Conditions...)
		for i := range r.Conditions {
			r.Conditions[i].extra = cloneExtra(r.Conditions[i].extra)
		}
	}
	r.extra = cloneExtra(r.extra)
	return r
}

func cloneExtra(in map[string]json.RawMessage) map[string]json.RawMessage {
	if in == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(in))
	for k, v := range in {
		out[k] = append(json.RawMessage(nil), v...)
	}
	return out
}

// NewRule — заготовка нового правила: одно пустое условие, Replace/set.
func NewRule() Rule {
	return Rule{
		Conditions:  []Condition{{Op: OpContains}},
		Match:       MatchAll,
		Action:      ActionReplace,
		ReplaceMode: ModeSet,
		Enabled:     true,
	}
}

// ── JSON ─────────────────────────────────────────────────────────

// MarshalJSON пишет форму контракта: умолчания не пишутся, незнакомые ключи
// возвращаются на место.
func (c Condition) MarshalJSON() ([]byte, error) {
	w := newObjWriter()
	w.put("path", c.Path)
	w.put("op", string(c.Op))
	w.put("pattern", c.Pattern)
	if c.Negate {
		w.put("negate", true)
	}
	if c.CaseSensitive {
		w.put("case_sensitive", true)
	}
	return w.finish(c.extra)
}

// UnmarshalJSON читает условие терпимо: незнакомый оператор — contains.
func (c *Condition) UnmarshalJSON(data []byte) error {
	m, err := rawMap(data)
	if err != nil {
		return err
	}
	*c = Condition{
		Path:          takeString(m, "path"),
		Op:            Op(takeString(m, "op")),
		Pattern:       takeString(m, "pattern"),
		Negate:        takeBool(m, "negate", false),
		CaseSensitive: takeBool(m, "case_sensitive", false),
	}
	if c.Op != OpEquals && c.Op != OpMatches {
		c.Op = OpContains
	}
	c.extra = leftover(m)
	return nil
}

// MarshalJSON пишет форму контракта (порядок ключей — как у L×Box).
func (r Rule) MarshalJSON() ([]byte, error) {
	w := newObjWriter()
	conds := r.Conditions
	if conds == nil {
		conds = []Condition{}
	}
	w.put("conditions", conds)
	if r.Match == MatchAny {
		w.put("match", string(MatchAny))
	}
	w.put("action", string(r.Action))
	if r.TargetPath != "" {
		w.put("target_path", r.TargetPath)
	}
	if r.Replacement != "" {
		w.put("replacement", r.Replacement)
	}
	if r.ReplaceMode == ModeSubstitute {
		w.put("replace_mode", string(ModeSubstitute))
	}
	if r.Substitute != "" {
		w.put("substitute", r.Substitute)
	}
	if r.OnlyExisting {
		w.put("create_missing", false)
	}
	if !r.Enabled {
		w.put("enabled", false)
	}
	return w.finish(r.extra)
}

// UnmarshalJSON читает правило терпимо: запись чужой формы становится
// непригодным правилом, а не ошибкой — из-за неё не должно пропасть всё
// состояние или весь файл бэкапа. Читается и старая форма без conditions
// ({pattern, is_regex?, case_sensitive?, action, replacement?}): её образец
// становится условием по tag, а замена — заменой внутри tag.
func (r *Rule) UnmarshalJSON(data []byte) error {
	m, err := rawMap(data)
	if err != nil {
		*r = Rule{Action: ActionReplace, Match: MatchAll, ReplaceMode: ModeSet}
		return nil
	}
	*r = Rule{
		Action:      Action(takeString(m, "action")),
		Replacement: takeString(m, "replacement"),
		Enabled:     takeBool(m, "enabled", true),
		Match:       MatchAll,
		ReplaceMode: ModeSet,
	}
	if r.Action != ActionDisable && r.Action != ActionEnable {
		r.Action = ActionReplace
	}
	var conds []json.RawMessage
	if raw, ok := m["conditions"]; ok {
		_ = json.Unmarshal(raw, &conds)
		delete(m, "conditions")
	}
	if _, legacy := m["pattern"]; legacy && conds == nil {
		r.readLegacy(m)
		return nil
	}
	for _, raw := range conds {
		var c Condition
		if c.UnmarshalJSON(raw) == nil {
			r.Conditions = append(r.Conditions, c)
		}
	}
	if takeString(m, "match") == string(MatchAny) {
		r.Match = MatchAny
	}
	r.TargetPath = takeString(m, "target_path")
	if takeString(m, "replace_mode") == string(ModeSubstitute) {
		r.ReplaceMode = ModeSubstitute
	}
	r.Substitute = takeString(m, "substitute")
	r.OnlyExisting = !takeBool(m, "create_missing", true)
	r.extra = leftover(m)
	return nil
}

// readLegacy — старая форма. Образец замены берётся у самого условия
// (Substitute пуст), поэтому регулярка остаётся регуляркой.
func (r *Rule) readLegacy(m map[string]json.RawMessage) {
	c := Condition{Path: "tag", Op: OpContains, Pattern: takeString(m, "pattern")}
	if takeBool(m, "is_regex", false) {
		c.Op = OpMatches
	}
	c.CaseSensitive = takeBool(m, "case_sensitive", false)
	r.Conditions = []Condition{c}
	if r.Action == ActionReplace {
		r.TargetPath = "tag"
		r.ReplaceMode = ModeSubstitute
	}
	r.extra = leftover(m)
}

func rawMap(data []byte) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// takeString / takeBool забирают знакомый ключ из карты; значение чужого
// типа читается умолчанием — битое поле не стоит потери всего файла.
func takeString(m map[string]json.RawMessage, key string) string {
	var s string
	if raw, ok := m[key]; ok {
		_ = json.Unmarshal(raw, &s)
		delete(m, key)
	}
	return s
}

func takeBool(m map[string]json.RawMessage, key string, def bool) bool {
	raw, ok := m[key]
	delete(m, key)
	var b *bool
	if !ok || json.Unmarshal(raw, &b) != nil || b == nil {
		return def
	}
	return *b
}

func leftover(m map[string]json.RawMessage) map[string]json.RawMessage {
	if len(m) == 0 {
		return nil
	}
	return m
}

// ── Пригодность ──────────────────────────────────────────────────

// compile — регулярка образца; без учёта регистра, если не сказано иначе.
func compile(pattern string, caseSensitive bool) (*regexp.Regexp, error) {
	if !caseSensitive {
		pattern = "(?i)" + pattern
	}
	return regexp.Compile(pattern)
}

// usable — условие можно вычислить: образец есть, регулярка собирается.
func (c Condition) usable() bool {
	if c.Pattern == "" {
		return false
	}
	if c.Op == OpMatches {
		_, err := compile(c.Pattern, c.CaseSensitive)
		return err == nil
	}
	return true
}

// Problem — почему правило не применяется; тумблер Enabled сюда не входит.
type Problem string

const (
	ProblemNone        Problem = ""
	ProblemNoCondition Problem = "no_condition" // нет ни одного заполненного условия
	ProblemBadRegex    Problem = "bad_regex"    // регулярка не собирается
	ProblemNoTarget    Problem = "no_target"    // set без пути
	ProblemNoNeedle    Problem = "no_needle"    // substitute: искать нечего
	ProblemBadTarget   Problem = "bad_target"   // пустой сегмент пути или //
)

// Problem проверяет правило целиком.
//
// Условие с битой регуляркой делает непригодным всё правило, хотя L×Box такое
// условие молча пропускает: у лаунчера движок регулярок беднее (RE2), и
// пропуск условия, которое на телефоне работает, расширил бы правило на узлы,
// которых оно не касается.
func (r Rule) Problem() Problem {
	usable := false
	for _, c := range r.Conditions {
		if c.usable() {
			usable = true
			continue
		}
		if c.Pattern != "" {
			return ProblemBadRegex
		}
	}
	if !usable {
		return ProblemNoCondition
	}
	if r.Action != ActionReplace {
		return ProblemNone
	}
	if r.TargetPath == "" && r.ReplaceMode != ModeSubstitute {
		return ProblemNoTarget
	}
	if r.TargetPath != "" && !validTarget(r.TargetPath) {
		return ProblemBadTarget
	}
	if r.ReplaceMode == ModeSubstitute && r.Substitute == "" && r.conditionFor(r.TargetPath) == nil {
		return ProblemNoNeedle
	}
	return ProblemNone
}

// validTarget — сегмент //… создал бы ключ-комментарий, на котором ядро
// отвергает весь конфиг; пустой сегмент не адресует ничего.
func validTarget(path string) bool {
	for _, seg := range strings.Split(path, ".") {
		if seg == "" || strings.HasPrefix(seg, "//") {
			return false
		}
	}
	return true
}

// conditionFor — первое пригодное условие по этому пути.
func (r Rule) conditionFor(path string) *Condition {
	for i := range r.Conditions {
		if r.Conditions[i].Path == path && r.Conditions[i].usable() {
			return &r.Conditions[i]
		}
	}
	return nil
}

// Active — правила, которые применяются: включённые и пригодные.
func Active(rules []Rule) []Rule {
	var out []Rule
	for _, r := range rules {
		if r.Enabled && r.Problem() == ProblemNone {
			out = append(out, r)
		}
	}
	return out
}

// Summary — строка правила для списка: «server_port equals 52006 →
// tls.server_name = example.com». Пустой путь показывается звёздочкой.
func (r Rule) Summary() string {
	star := func(p string) string {
		if p == "" {
			return "*"
		}
		return p
	}
	parts := make([]string, 0, len(r.Conditions))
	for _, c := range r.Conditions {
		not := ""
		if c.Negate {
			not = "not "
		}
		parts = append(parts, star(c.Path)+" "+not+string(c.Op)+" "+c.Pattern)
	}
	sep := " AND "
	if r.Match == MatchAny {
		sep = " OR "
	}
	cond := strings.Join(parts, sep)
	switch r.Action {
	case ActionDisable:
		return cond + " → Disable"
	case ActionEnable:
		return cond + " → Enable"
	}
	return cond + " → " + star(r.TargetPath) + " = " + r.Replacement
}

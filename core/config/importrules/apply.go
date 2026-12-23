package importrules

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// NodeInput — узел на входе правил: сырой тег и тело без тега (так узел
// хранит состояние). Для правил тег — поле tag тела, вторым после type.
type NodeInput struct {
	Tag  string
	Body json.RawMessage
}

// Outcome — что правила сделали с узлом.
type Outcome struct {
	// Disabled — итог enable/disable: последнее сработавшее побеждает; nil —
	// такие правила узла не касались.
	Disabled *bool
	// Body — новое тело без тега; nil — тело не менялось.
	Body json.RawMessage
	// Tag — новое имя узла; "" — имя не менялось.
	Tag string
	// Trail — следы замен «путь: было → стало».
	Trail []string
	// Matched — сработало хотя бы одно правило (для предпросмотра).
	Matched bool
}

// compiled — правило с собранными регулярками: правил единицы, узлов тысячи.
type compiled struct {
	Rule
	conds []compiledCond
	// needle — что искать в режиме substitute; nil — искать нечего.
	needle *regexp.Regexp
}

type compiledCond struct {
	Condition
	re *regexp.Regexp
}

// Set — набор правил, готовый к применению.
type Set struct{ rules []compiled }

// Compile отбирает действующие правила (Active) и собирает их регулярки.
func Compile(rules []Rule) *Set {
	s := &Set{}
	for _, r := range Active(rules) {
		c := compiled{Rule: r}
		for _, cond := range r.Conditions {
			if !cond.usable() {
				continue
			}
			cc := compiledCond{Condition: cond}
			if cond.Op == OpMatches {
				cc.re, _ = compile(cond.Pattern, cond.CaseSensitive)
			}
			c.conds = append(c.conds, cc)
		}
		if r.Action == ActionReplace && r.ReplaceMode == ModeSubstitute {
			c.needle = needleOf(r)
		}
		s.rules = append(s.rules, c)
	}
	return s
}

// needleOf — образец поиска внутри значения: явный текст либо образец
// условия по тому же пути (регулярка, если условие — matches).
func needleOf(r Rule) *regexp.Regexp {
	pattern, caseSensitive := regexp.QuoteMeta(r.Substitute), false
	if cond := r.conditionFor(r.TargetPath); cond != nil {
		caseSensitive = cond.CaseSensitive
		if r.Substitute == "" {
			pattern = cond.Pattern
			if cond.Op != OpMatches {
				pattern = regexp.QuoteMeta(pattern)
			}
		}
	}
	re, err := compile(pattern, caseSensitive)
	if err != nil {
		return nil
	}
	return re
}

// Empty — применять нечего.
func (s *Set) Empty() bool { return s == nil || len(s.rules) == 0 }

// Apply прогоняет правила по узлу сверху вниз: следующее правило видит тело
// уже изменённым предыдущим. Вход не правится.
func (s *Set) Apply(in NodeInput) (Outcome, error) {
	var out Outcome
	if s.Empty() {
		return out, nil
	}
	root, err := decodeObject(in.Body)
	if err != nil {
		return out, err
	}
	injectTag(root, in.Tag)

	patched := false
	for i := range s.rules {
		r := &s.rules[i]
		matched, pockets := r.evaluate(root)
		if !matched {
			continue
		}
		out.Matched = true
		if r.Action != ActionReplace {
			off := r.Action == ActionDisable
			out.Disabled = &off
			continue
		}
		if r.TargetPath == "" {
			if changes := r.substituteEverywhere(root); len(changes) > 0 {
				patched = true
				out.Trail = append(out.Trail, changes...)
			}
			continue
		}
		before, had := readPath(root, r.TargetPath)
		next, ok := r.newValue(before, had, pockets)
		if !ok || (had && next == before) || !writePath(root, r.TargetPath, next) {
			continue
		}
		patched = true
		if !had {
			before = "(none)"
		}
		out.Trail = append(out.Trail, fmt.Sprintf("%s: %s → %s", r.TargetPath, before, next))
	}
	if !patched {
		return out, nil
	}
	// Тег в теле узла не хранится: новое имя уходит отдельным полем.
	if tag, ok := root.vals["tag"].(string); ok {
		if tag = strings.TrimSpace(tag); tag != "" && tag != in.Tag {
			out.Tag = tag
		}
	}
	root.remove("tag")
	out.Body = json.RawMessage(encodeString(root))
	return out, nil
}

// injectTag ставит тег вторым ключом, после type, — там же он стоит в
// config.json и в теле узла L×Box.
func injectTag(root *object, tag string) {
	root.remove("tag")
	at := 0
	if len(root.keys) > 0 && root.keys[0] == "type" {
		at = 1
	}
	keys := make([]string, 0, len(root.keys)+1)
	keys = append(keys, root.keys[:at]...)
	keys = append(keys, "tag")
	root.keys = append(keys, root.keys[at:]...)
	root.vals["tag"] = tag
}

// evaluate — сработало ли правило, и карманы $1…$9: группы matches-условия по
// пути цели, а если такого нет — первого сработавшего matches-условия.
func (r *compiled) evaluate(root *object) (bool, []string) {
	anyHit, allHit := false, true
	var first, own []string
	for i := range r.conds {
		c := &r.conds[i]
		hit, groups := c.test(root)
		if groups != nil {
			if first == nil {
				first = groups
			}
			if c.Path == r.TargetPath {
				own = groups
			}
		}
		anyHit = anyHit || hit
		allHit = allHit && hit
	}
	if own == nil {
		own = first
	}
	if r.Match == MatchAny {
		return anyHit, own
	}
	return allHit, own
}

func (c *compiledCond) test(root *object) (hit bool, groups []string) {
	value, ok := readPath(root, c.Path)
	if !ok {
		// Пути нет — условие ложно, с отрицанием истинно («поля нет»).
		return c.Negate, nil
	}
	switch {
	case c.re != nil:
		if m := c.re.FindStringSubmatch(value); m != nil {
			hit, groups = true, m[1:]
		}
	case c.Op == OpEquals:
		hit = fold(value, c.CaseSensitive) == fold(c.Pattern, c.CaseSensitive)
	default:
		hit = strings.Contains(fold(value, c.CaseSensitive), fold(c.Pattern, c.CaseSensitive))
	}
	return hit != c.Negate, groups
}

func fold(s string, caseSensitive bool) string {
	if caseSensitive {
		return s
	}
	return strings.ToLower(s)
}

// newValue — новое значение цели; false — менять нечего.
func (r *compiled) newValue(before string, had bool, pockets []string) (string, bool) {
	if r.ReplaceMode != ModeSubstitute {
		if !had && r.OnlyExisting {
			return "", false
		}
		return expand(r.Replacement, pockets), true
	}
	if !had || r.needle == nil {
		return "", false
	}
	return r.substitute(before), true
}

func (r *compiled) substitute(s string) string {
	var out strings.Builder
	pos := 0
	for _, loc := range r.needle.FindAllStringSubmatchIndex(s, -1) {
		out.WriteString(s[pos:loc[0]])
		groups := make([]string, 0, len(loc)/2)
		for g := 2; g+1 < len(loc); g += 2 {
			if loc[g] < 0 {
				groups = append(groups, "")
				continue
			}
			groups = append(groups, s[loc[g]:loc[g+1]])
		}
		out.WriteString(expand(r.Replacement, groups))
		pos = loc[1]
	}
	out.WriteString(s[pos:])
	return out.String()
}

// substituteEverywhere — пустая цель: образец ищется в каждом листе узла.
func (r *compiled) substituteEverywhere(root *object) []string {
	if r.needle == nil {
		return nil
	}
	var trail []string
	var visit func(v interface{}, path string) interface{}
	visit = func(v interface{}, path string) interface{} {
		switch x := v.(type) {
		case nil:
			return nil
		case *object:
			for _, k := range x.keys {
				p := k
				if path != "" {
					p = path + "." + k
				}
				x.vals[k] = visit(x.vals[k], p)
			}
			return x
		case *array:
			for i := range x.items {
				x.items[i] = visit(x.items[i], path+"."+strconv.Itoa(i))
			}
			return x
		}
		before := text(v)
		after := r.substitute(before)
		if after == before {
			return v
		}
		trail = append(trail, fmt.Sprintf("%s: %s → %s", path, before, after))
		return coerceLike(v, after)
	}
	visit(root, "")
	return trail
}

// expand подставляет карманы $1…$9; $$ — знак доллара, карман без группы —
// пустая строка.
func expand(tpl string, pockets []string) string {
	var out strings.Builder
	for i := 0; i < len(tpl); i++ {
		if tpl[i] != '$' || i+1 >= len(tpl) {
			out.WriteByte(tpl[i])
			continue
		}
		next := tpl[i+1]
		switch {
		case next == '$':
			out.WriteByte('$')
			i++
		case next >= '1' && next <= '9':
			if n := int(next - '0'); n <= len(pockets) {
				out.WriteString(pockets[n-1])
			}
			i++
		default:
			out.WriteByte('$')
		}
	}
	return out.String()
}

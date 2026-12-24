// File suggest.go — подсказки поля Target по позиции курсора: ключи, поля
// элементов списка, их значения. Префикс, который не разбирается, подсказок не
// даёт.
package mixin

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Suggestions — Items заменяют text[Start:cursor].
type Suggestions struct {
	Start int
	Items []string
}

// Apply подставляет подсказку: новый текст и курсор за ней (в байтах).
func (s Suggestions) Apply(text string, cursor int, item string) (string, int) {
	return text[:s.Start] + item + text[cursor:], s.Start + len(item)
}

// Suggest — подсказки для курсора cursor (в байтах).
func (c *Config) Suggest(text string, cursor int) Suggestions {
	if cursor < 0 || cursor > len(text) {
		cursor = len(text)
	}
	prefix := text[:cursor]
	if strings.HasPrefix(prefix, "$") {
		return Suggestions{}
	}
	open := strings.LastIndexByte(prefix, '[')
	switch {
	case open > strings.LastIndexByte(prefix, ']'):
		return c.suggestInBrackets(prefix, open)
	case strings.HasSuffix(prefix, "]"):
		return Suggestions{cursor, []string{"."}}
	}
	return c.suggestKeys(prefix)
}

// uniq — строки без повторов в порядке появления.
type uniq struct {
	items []string
	seen  map[string]bool
}

func (u *uniq) add(s string) {
	if u.seen == nil {
		u.seen = map[string]bool{}
	}
	if !u.seen[s] {
		u.seen[s] = true
		u.items = append(u.items, s)
	}
}

// filterTyped — сначала начинающиеся с набранного, затем содержащие его.
func filterTyped(all []string, typed string) []string {
	t := strings.ToLower(typed)
	var starts, contains []string
	for _, s := range all {
		l := strings.ToLower(s)
		if strings.HasPrefix(l, t) {
			starts = append(starts, s)
		} else if strings.Contains(l, t) {
			contains = append(contains, s)
		}
	}
	return append(starts, contains...)
}

func indexes(n int, suffix string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = strconv.Itoa(i) + suffix
	}
	return out
}

func (c *Config) suggestKeys(prefix string) Suggestions {
	dot := strings.LastIndexByte(prefix, '.')
	parent, typed := "", prefix[dot+1:]
	if dot >= 0 {
		parent = prefix[:dot]
	}
	path, perr := ParsePath(parent)
	if perr != nil {
		return Suggestions{}
	}
	var keys uniq
	length := 0
	whole := "" // набранный целиком ключ продолжается скобкой или точкой
	for _, m := range path.resolve(c.root) {
		switch v := m.value.(type) {
		case *Object:
			for _, k := range v.keys {
				keys.add(k)
			}
			switch v.vals[typed].(type) {
			case *List:
				whole = typed + "["
			case *Object:
				whole = typed + "."
			}
		case *List:
			if len(v.Items) > length {
				length = len(v.Items)
			}
		}
	}
	items := append(filterTyped(keys.items, typed), filterTyped(indexes(length, ""), typed)...)
	if whole != "" {
		items = append(items, whole)
	}
	return Suggestions{dot + 1, items}
}

func (c *Config) suggestInBrackets(prefix string, open int) Suggestions {
	path, perr := ParsePath(prefix[:open])
	if perr != nil {
		return Suggestions{}
	}
	var elements []interface{}
	for _, m := range path.resolve(c.root) {
		if l, ok := m.value.(*List); ok {
			elements = append(elements, l.Items...)
		}
	}
	inner := prefix[open+1:]
	comma := strings.LastIndexByte(inner, ',')
	current := inner[comma+1:]
	start := open + 1 + comma + 1

	if eq := strings.IndexByte(current, '='); eq >= 0 {
		field := strings.Split(strings.TrimSpace(current[:eq]), ".")
		raw := current[eq+1:]
		typed := strings.TrimLeft(raw, " ")
		var values uniq
		for _, el := range elements {
			v, ok := fieldValue(el, field)
			if !ok {
				continue
			}
			for _, s := range insertable(v) {
				if t := scalarText(s); t != "" && !strings.ContainsAny(t, ",][") {
					values.add(t)
				}
			}
		}
		return Suggestions{start + eq + 1 + len(raw) - len(typed), filterTyped(values.items, typed)}
	}

	used := map[string]bool{}
	if comma >= 0 {
		for _, cond := range strings.Split(inner[:comma], ",") {
			if eq := strings.IndexByte(cond, '='); eq >= 0 {
				used[strings.TrimSpace(cond[:eq])] = true
			}
		}
	}
	typedField := strings.TrimLeft(current, " ")
	start += len(current) - len(typedField)
	dot := strings.LastIndexByte(typedField, '.')
	var base []string
	if dot >= 0 {
		base = strings.Split(typedField[:dot], ".")
	}
	typed := typedField[dot+1:]
	var fields uniq
	for _, el := range elements {
		v, _ := fieldValue(el, base)
		o, ok := v.(*Object)
		if !ok {
			continue
		}
		for _, k := range o.keys {
			if used[strings.Join(append(append([]string(nil), base...), k), ".")] {
				continue
			}
			if _, isObj := o.vals[k].(*Object); isObj {
				fields.add(k + ".")
			} else if scalars(o.vals[k]) {
				fields.add(k + "=")
			}
		}
	}
	items := filterTyped(fields.items, typed)
	if comma < 0 && len(base) == 0 {
		items = append(items, filterTyped(indexes(len(elements), "]"), typed)...)
	}
	return Suggestions{start + dot + 1, items}
}

func insertable(v interface{}) []interface{} {
	if l, ok := v.(*List); ok {
		return l.Items
	}
	return []interface{}{v}
}

func scalarText(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number, bool:
		return fmt.Sprint(t)
	}
	return ""
}

func scalars(v interface{}) bool {
	for _, x := range insertable(v) {
		switch x.(type) {
		case string, json.Number, bool:
		default:
			return false
		}
	}
	return true
}

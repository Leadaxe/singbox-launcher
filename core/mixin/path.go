// File path.go — язык пути миксина: разбор и поиск узлов в конфиге.
//
// Свой, не JSONPath; тот же, что в L×Box (docs/MIXINS.md). Путь обозначает
// набор узлов, а не первое совпадение:
//
//	path       = "" | segment ("." segment)*
//	segment    = name | name "[" N "]" | name "[" conditions "]"
//	conditions = condition ("," condition)*
//	condition  = field "=" value
//	field      = name ("." name)*
package mixin

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type condition struct {
	field []string
	value string
}

type segment struct {
	name  string
	index int // -1 — индекса нет
	conds []condition
}

// Path — разобранный путь.
type Path struct{ segments []segment }

// PathError — путь не разбирается; Offset — байт, где разбор остановился.
type PathError struct {
	Offset  int
	Message string
}

func (e *PathError) Error() string { return e.Message }

// match — найденный узел и его место. parent — *Object или *List, nil у корня.
type match struct {
	parent     interface{}
	key        string
	index      int // -1 — не элемент списка
	value      interface{}
	path       string
	parentPath string
}

func (m match) isRoot() bool { return m.parent == nil }

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// listIndex — номер элемента; число длиннее int ни с чем не совпадает.
func listIndex(s string, length int) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n < length
}

// ParsePath разбирает путь.
func ParsePath(text string) (*Path, *PathError) {
	if text == "" {
		return &Path{}, nil
	}
	if text[0] == '$' {
		return nil, &PathError{0, `paths starting with "$" are reserved (JSONPath)`}
	}
	p := &pathParser{s: text}
	var out Path
	for {
		seg, err := p.segment()
		if err != nil {
			return nil, err
		}
		out.segments = append(out.segments, seg)
		if p.end() {
			return &out, nil
		}
		if p.s[p.i] != '.' {
			return nil, p.fail("unexpected " + p.quoted())
		}
		p.i++
		if p.end() {
			return nil, p.fail(`name expected after "."`)
		}
	}
}

type pathParser struct {
	s string
	i int
}

func (p *pathParser) end() bool { return p.i >= len(p.s) }

func (p *pathParser) fail(msg string) *PathError { return &PathError{p.i, msg} }

func (p *pathParser) quoted() string {
	r, _ := utf8.DecodeRuneInString(p.s[p.i:])
	return `"` + string(r) + `"`
}

func (p *pathParser) name(what string) (string, *PathError) {
	rest := p.s[p.i:]
	n := strings.IndexFunc(rest, func(r rune) bool {
		return strings.ContainsRune(".[],=", r) || unicode.IsSpace(r)
	})
	if n < 0 {
		n = len(rest)
	}
	if n == 0 {
		if p.end() {
			return "", p.fail(what + " expected")
		}
		return "", p.fail(what + " expected, got " + p.quoted())
	}
	p.i += n
	return rest[:n], nil
}

func (p *pathParser) spaces() {
	rest := p.s[p.i:]
	p.i += len(rest) - len(strings.TrimLeftFunc(rest, unicode.IsSpace))
}

func (p *pathParser) segment() (segment, *PathError) {
	seg := segment{index: -1}
	name, err := p.name("name")
	if err != nil {
		return seg, err
	}
	seg.name = name
	if p.end() || p.s[p.i] != '[' {
		return seg, nil
	}
	p.i++
	n := strings.IndexByte(p.s[p.i:], ']')
	if n < 0 {
		return seg, &PathError{len(p.s), `"]" expected`}
	}
	inner := strings.TrimSpace(p.s[p.i : p.i+n])
	if inner == "" {
		return seg, p.fail("index or condition expected")
	}
	if isDigits(inner) {
		idx, convErr := strconv.Atoi(inner)
		if convErr != nil {
			return seg, p.fail("index is too large")
		}
		seg.index = idx
		p.i += n + 1
		return seg, nil
	}
	for {
		p.spaces()
		var c condition
		for {
			f, err := p.name("field")
			if err != nil {
				return seg, err
			}
			c.field = append(c.field, f)
			if p.end() || p.s[p.i] != '.' {
				break
			}
			p.i++
		}
		p.spaces()
		if p.end() {
			return seg, p.fail(`"]" expected`)
		}
		if p.s[p.i] != '=' {
			return seg, p.fail(`"=" expected, got ` + p.quoted())
		}
		p.i++
		stop := strings.IndexAny(p.s[p.i:], ",][")
		if stop < 0 {
			p.i = len(p.s)
			return seg, p.fail(`"]" expected`)
		}
		c.value = strings.TrimSpace(p.s[p.i : p.i+stop])
		p.i += stop
		if p.s[p.i] == '[' {
			return seg, p.fail(`"[" is not allowed in a condition value`)
		}
		seg.conds = append(seg.conds, c)
		last := p.s[p.i] == ']'
		p.i++
		if last {
			return seg, nil
		}
	}
}

// resolve — все узлы, на которые указывает путь, в порядке документа.
func (p *Path) resolve(root interface{}) []match {
	cur := []match{{index: -1, value: root}}
	for _, seg := range p.segments {
		var next []match
		for _, m := range cur {
			ch, ok := child(m, seg.name)
			if !ok {
				continue
			}
			if seg.index < 0 && seg.conds == nil {
				next = append(next, ch)
				continue
			}
			list, ok := ch.value.(*List)
			if !ok {
				continue
			}
			for i, el := range list.Items {
				if seg.index >= 0 && i != seg.index || !holds(el, seg.conds) {
					continue
				}
				next = append(next, element(list, i, ch.path))
			}
		}
		cur = next
	}
	return cur
}

func element(l *List, i int, listPath string) match {
	return match{parent: l, index: i, value: l.Items[i],
		path: fmt.Sprintf("%s[%d]", listPath, i), parentPath: listPath}
}

func child(m match, name string) (match, bool) {
	switch v := m.value.(type) {
	case *Object:
		c, ok := v.vals[name]
		path := name
		if m.path != "" {
			path = m.path + "." + name
		}
		return match{parent: v, key: name, index: -1, value: c, path: path, parentPath: m.path}, ok
	case *List:
		if isDigits(name) {
			if i, ok := listIndex(name, len(v.Items)); ok {
				return element(v, i, m.path), true
			}
		}
	}
	return match{}, false
}

func fieldValue(el interface{}, field []string) (interface{}, bool) {
	m := match{value: el}
	for _, f := range field {
		var ok bool
		if m, ok = child(m, f); !ok {
			return nil, false
		}
	}
	return m.value, true
}

func holds(el interface{}, conds []condition) bool {
	for _, c := range conds {
		v, ok := fieldValue(el, c.field)
		if !ok {
			return false
		}
		if l, isList := v.(*List); isList {
			ok = false
			for _, x := range l.Items {
				ok = ok || scalarMatches(x, c.value)
			}
		} else {
			ok = scalarMatches(v, c.value)
		}
		if !ok {
			return false
		}
	}
	return true
}

func scalarMatches(v interface{}, text string) bool {
	switch t := v.(type) {
	case json.Number:
		return sameNumber(t.String(), text)
	case bool:
		return text == strconv.FormatBool(t)
	case string:
		return t == text
	}
	return false
}

func sameNumber(a, b string) bool {
	if a == b {
		return true
	}
	// Показатель степени ограничен: «1e999999999» не должно занимать память.
	x, _, errA := big.ParseFloat(a, 10, 128, big.ToNearestEven)
	y, _, errB := big.ParseFloat(b, 10, 128, big.ToNearestEven)
	return errA == nil && errB == nil && x.Cmp(y) == 0
}

// File apply.go — применение миксинов к собранному конфигу.
package mixin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/muhammadmuzzammil1998/jsonc"
)

// Причины отказа — общие с L×Box тексты.
const (
	reasonNoMatch      = "no match"
	reasonSingleList   = "needs a single list"
	reasonNotElement   = "not a list element"
	reasonNotObject    = "not an object"
	reasonMergeValue   = "merge needs an object value"
	reasonRootSet      = "the root can only be set to an object"
	reasonRootRemove   = "cannot remove the root"
	reasonRemoveValue  = "remove expects true or a list of keys"
	reasonSyntaxPrefix = "syntax: "
)

// Issue — отказ одного миксина.
type Issue struct {
	MixinID string
	Name    string
	Target  string
	Reason  string
	// AboutTarget — причина про цель; дубль тега — нет.
	AboutTarget bool
}

// Text — отказ одной строкой.
func (i Issue) Text() string {
	if i.AboutTarget {
		return fmt.Sprintf("Mixin %q: %s: %s", i.Name, targetText(i.Target), i.Reason)
	}
	return fmt.Sprintf("Mixin %q: %s", i.Name, i.Reason)
}

func newIssue(m Mixin, reason string, aboutTarget bool) Issue {
	return Issue{MixinID: m.ID, Name: m.DisplayName(), Target: m.Target, Reason: reason, AboutTarget: aboutTarget}
}

// Error — конфиг не собран: миксины не применились.
type Error struct{ Issues []Issue }

func (e *Error) Error() string {
	lines := make([]string, len(e.Issues))
	for i := range e.Issues {
		lines[i] = e.Issues[i].Text()
	}
	return strings.Join(lines, "\n")
}

// Config — разобранный конфиг, над которым работают миксины.
type Config struct{ root *Object }

// ParseConfig читает собранный конфиг; комментарии допустимы.
func ParseConfig(text []byte) (*Config, error) {
	v, err := decode(jsonc.ToJSON(text))
	if err != nil {
		return nil, err
	}
	root, ok := v.(*Object)
	if !ok {
		return nil, fmt.Errorf("the config is not a JSON object")
	}
	return &Config{root: root}, nil
}

// JSON — конфиг с отступами.
func (c *Config) JSON() ([]byte, error) {
	var b bytes.Buffer
	if err := json.Indent(&b, compact(c.root), "", "  "); err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

func (c *Config) clone() *Config { return &Config{root: clone(c.root).(*Object)} }

// OutboundTags — теги outbounds и endpoints.
func (c *Config) OutboundTags() map[string]bool {
	out := map[string]bool{}
	for _, key := range []string{"outbounds", "endpoints"} {
		eachTag(c.root.vals[key], func(tag string) { out[tag] = true })
	}
	return out
}

// Apply применяет включённые миксины по порядку, каждый видит результат
// предыдущих. Миксин с отказом конфиг не меняет, следующие применяются. После
// каждого проверяются дубли тегов.
func (c *Config) Apply(list []Mixin) []Issue {
	var issues []Issue
	dups := duplicateTags(c.root)
	for _, m := range list {
		if !m.Enabled {
			continue
		}
		if _, reason := c.applyOne(m); reason != "" {
			issues = append(issues, newIssue(m, reason, true))
			continue
		}
		now := duplicateTags(c.root)
		issues = append(issues, newDuplicates(m, dups, now)...)
		dups = now
	}
	return issues
}

func newDuplicates(m Mixin, before, now []string) []Issue {
	had := map[string]int{}
	for _, d := range before {
		had[d]++
	}
	var out []Issue
	for _, d := range now {
		if had[d] > 0 {
			had[d]--
			continue
		}
		out = append(out, newIssue(m, d, false))
	}
	return out
}

func eachTag(list interface{}, f func(string)) {
	l, ok := list.(*List)
	if !ok {
		return
	}
	for _, el := range l.Items {
		if o, ok := el.(*Object); ok {
			if tag, ok := o.vals["tag"].(string); ok {
				f(tag)
			}
		}
	}
}

// duplicateTags — по строке на каждый повтор тега. outbounds и endpoints —
// одно пространство имён ядра.
func duplicateTags(root *Object) []string {
	var out []string
	var dnsServers interface{}
	if dns, ok := root.vals["dns"].(*Object); ok {
		dnsServers = dns.vals["servers"]
	}
	type labelled struct {
		label string
		list  interface{}
	}
	for _, group := range [][]labelled{
		{{"inbounds", root.vals["inbounds"]}},
		{{"outbounds", root.vals["outbounds"]}, {"endpoints", root.vals["endpoints"]}},
		{{"dns.servers", dnsServers}},
	} {
		seen := map[string]bool{}
		for _, l := range group {
			eachTag(l.list, func(tag string) {
				if seen[tag] {
					out = append(out, fmt.Sprintf("duplicate tag %q in %s", tag, l.label))
				}
				seen[tag] = true
			})
		}
	}
	return out
}

func removeKeys(v interface{}) ([]string, bool) {
	l, ok := v.(*List)
	if !ok {
		return nil, false
	}
	keys := make([]string, 0, len(l.Items))
	for _, x := range l.Items {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		keys = append(keys, s)
	}
	return keys, true
}

// insertItems — что вставляет миксин: список — по элементам.
func insertItems(v interface{}) []interface{} {
	if l, ok := v.(*List); ok {
		return clone(l).(*List).Items
	}
	return []interface{}{clone(v)}
}

func (l *List) insert(at int, items []interface{}) {
	next := make([]interface{}, 0, len(l.Items)+len(items))
	next = append(next, l.Items[:at]...)
	next = append(next, items...)
	l.Items = append(next, l.Items[at:]...)
}

// applyOne — один миксин на месте. Непустая причина — конфиг не тронут.
func (c *Config) applyOne(m Mixin) ([]match, string) {
	path, perr := ParsePath(m.Target)
	if perr != nil {
		return nil, reasonSyntaxPrefix + perr.Message
	}
	found := path.resolve(c.root)
	value, err := decode(m.Value)
	if err != nil {
		return found, "value: " + err.Error()
	}
	if len(found) == 0 {
		return nil, reasonNoMatch
	}
	return found, c.apply(m.Op, value, found)
}

func (c *Config) apply(op string, value interface{}, found []match) string {
	allObjects, anyRoot := true, false
	for _, x := range found {
		_, isObj := x.value.(*Object)
		allObjects = allObjects && isObj
		anyRoot = anyRoot || x.isRoot()
	}
	switch op {
	case OpAppend, OpPrepend:
		list, ok := found[0].value.(*List)
		if !ok || len(found) != 1 {
			return reasonSingleList
		}
		at := 0
		if op == OpAppend {
			at = len(list.Items)
		}
		list.insert(at, insertItems(value))

	case OpBefore, OpAfter:
		for _, x := range found {
			if x.index < 0 {
				return reasonNotElement
			}
		}
		x, shift := found[0], 0
		if op == OpAfter {
			x, shift = found[len(found)-1], 1
		}
		x.parent.(*List).insert(x.index+shift, insertItems(value))

	case OpSet:
		if anyRoot {
			obj, ok := clone(value).(*Object)
			if !ok {
				return reasonRootSet
			}
			c.root = obj
			return ""
		}
		for _, x := range found {
			switch p := x.parent.(type) {
			case *Object:
				p.set(x.key, clone(value))
			case *List:
				p.Items[x.index] = clone(value)
			}
		}

	case OpMerge:
		src, ok := value.(*Object)
		if !ok {
			return reasonMergeValue
		}
		if !allObjects {
			return reasonNotObject
		}
		for _, x := range found {
			deepMerge(x.value.(*Object), src)
		}

	case OpRemove:
		if value == true {
			if anyRoot {
				return reasonRootRemove
			}
			removeNodes(found)
			return ""
		}
		keys, ok := removeKeys(value)
		if !ok {
			return reasonRemoveValue
		}
		if !allObjects {
			return reasonNotObject
		}
		for _, x := range found {
			for _, k := range keys {
				removeKey(x.value.(*Object), k)
			}
		}

	default:
		return fmt.Sprintf("unknown action %q", op)
	}
	return ""
}

// deepMerge: объект в объект — вглубь, остальное заменяется целиком.
func deepMerge(dst, src *Object) {
	for _, k := range src.keys {
		have, okHave := dst.vals[k].(*Object)
		add, okAdd := src.vals[k].(*Object)
		if okHave && okAdd {
			deepMerge(have, add)
			continue
		}
		dst.set(k, clone(src.vals[k]))
	}
}

// removeNodes: элементы списка снимаются с конца, чтобы номера не съезжали.
func removeNodes(found []match) {
	sorted := append([]match(nil), found...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].index > sorted[j].index })
	for _, x := range sorted {
		switch p := x.parent.(type) {
		case *Object:
			p.remove(x.key)
		case *List:
			p.Items = append(p.Items[:x.index:x.index], p.Items[x.index+1:]...)
		}
	}
}

func removeKey(o *Object, dotted string) {
	parts := strings.Split(dotted, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := o.vals[p].(*Object)
		if !ok {
			return
		}
		o = next
	}
	o.remove(parts[len(parts)-1])
}

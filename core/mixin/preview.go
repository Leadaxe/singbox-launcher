// File preview.go — предпросмотр одного миксина: число совпадений, отказ и
// родитель цели после применения построчно. Общий для формы и Debug API.
package mixin

import "encoding/json"

// Метки строк предпросмотра.
const (
	RowSame    = " "
	RowAdded   = "+"
	RowChanged = "~"
	RowRemoved = "-"
)

// PreviewRow — элемент списка или поле объекта одной строкой.
type PreviewRow struct {
	Marker string          `json:"marker"`
	Text   string          `json:"text"`
	Value  json.RawMessage `json:"value"`
}

// Fragment — показанный узел: его путь и строки.
type Fragment struct {
	ParentPath string       `json:"parent_path"`
	Rows       []PreviewRow `json:"rows"`
}

// Preview — итог предпросмотра. Fragment nil — показывать нечего.
type Preview struct {
	Matches  int
	Issue    *Issue
	Fragment *Fragment
}

// Before — конфиг, который увидит миксин номер at: base с применёнными
// включёнными миксинами выше него. base не меняется.
func (c *Config) Before(list []Mixin, at int) *Config {
	out := c.clone()
	if at < 0 || at > len(list) {
		at = len(list)
	}
	out.Apply(list[:at])
	return out
}

// PreviewMixin показывает, что миксин сделает с конфигом; выключенный — тоже.
func (c *Config) PreviewMixin(m Mixin) Preview {
	work := c.clone()
	path, perr := ParsePath(m.Target)
	if perr != nil {
		is := newIssue(m, reasonSyntaxPrefix+perr.Message, true)
		return Preview{Issue: &is}
	}
	before := path.resolve(work.root)
	oldRoot := clone(work.root).(*Object)
	oldFound := path.resolve(oldRoot)
	dups := duplicateTags(work.root)

	if _, reason := work.applyOne(m); reason != "" {
		is := newIssue(m, reason, true)
		return Preview{Matches: len(before), Issue: &is}
	}
	out := Preview{Matches: len(before)}
	if is := newDuplicates(m, dups, duplicateTags(work.root)); len(is) > 0 {
		out.Issue = &is[0]
	}
	out.Fragment = fragment(m, before, oldFound, work.root, oldRoot)
	return out
}

func fragment(m Mixin, found, old []match, root, oldRoot *Object) *Fragment {
	i := 0
	if m.Op == OpAfter {
		i = len(found) - 1
	}
	at, was := found[i], old[i]
	if at.isRoot() {
		return &Fragment{Rows: objectRows(oldRoot, root)}
	}
	if m.Op == OpAppend || m.Op == OpPrepend {
		return &Fragment{at.path, listRows(m.Op, 0, nil, was.value.(*List), at.value.(*List))}
	}
	if m.Op == OpSet && !isContainer(was.value) {
		v, _ := decode(m.Value)
		return &Fragment{at.path, []PreviewRow{{RowChanged,
			string(compact(was.value)) + " → " + string(compact(v)), compact(v)}}}
	}
	if o, ok := at.parent.(*Object); ok {
		return &Fragment{at.parentPath, objectRows(was.parent.(*Object), o)}
	}
	hit := map[int]bool{}
	for _, x := range found {
		if x.parent == at.parent {
			hit[x.index] = true
		}
	}
	pos := at.index
	if m.Op == OpAfter {
		pos++
	}
	return &Fragment{at.parentPath, listRows(m.Op, pos, hit, was.parent.(*List), at.parent.(*List))}
}

func isContainer(v interface{}) bool {
	switch v.(type) {
	case *Object, *List:
		return true
	}
	return false
}

func listRows(op string, pos int, hit map[int]bool, before, after *List) []PreviewRow {
	row := func(marker string, v interface{}) PreviewRow {
		c := compact(v)
		return PreviewRow{marker, string(c), c}
	}
	rows := []PreviewRow{}
	grown := len(after.Items) - len(before.Items)
	switch {
	case grown > 0:
		if op == OpAppend {
			pos = len(before.Items)
		}
		for i, v := range after.Items {
			if i >= pos && i < pos+grown {
				rows = append(rows, row(RowAdded, v))
			} else {
				rows = append(rows, row(RowSame, v))
			}
		}
	case grown < 0:
		for i, v := range before.Items {
			if hit[i] {
				rows = append(rows, row(RowRemoved, v))
			} else {
				rows = append(rows, row(RowSame, v))
			}
		}
	default:
		for i, v := range after.Items {
			if equal(before.Items[i], v) {
				rows = append(rows, row(RowSame, v))
			} else {
				rows = append(rows, row(RowChanged, v))
			}
		}
	}
	return rows
}

func objectRows(before, after *Object) []PreviewRow {
	row := func(marker, key string, v interface{}) PreviewRow {
		c := compact(v)
		return PreviewRow{marker, string(compact(key)) + ": " + string(c), c}
	}
	rows := []PreviewRow{}
	for _, k := range before.keys {
		now, ok := after.vals[k]
		switch {
		case !ok:
			rows = append(rows, row(RowRemoved, k, before.vals[k]))
		case equal(before.vals[k], now):
			rows = append(rows, row(RowSame, k, now))
		default:
			rows = append(rows, row(RowChanged, k, now))
		}
	}
	for _, k := range after.keys {
		if _, ok := before.vals[k]; !ok {
			rows = append(rows, row(RowAdded, k, after.vals[k]))
		}
	}
	return rows
}

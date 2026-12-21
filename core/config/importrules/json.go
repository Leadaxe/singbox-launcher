package importrules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// object — JSON-объект с порядком ключей. Порядок тела узла — порядок ключей
// в config.json, и правка одного поля не должна переставлять остальные.
// Значения дерева: *object, *array, json.Number, string, bool, nil.
type object struct {
	keys []string
	vals map[string]interface{}
}

type array struct{ items []interface{} }

func (o *object) set(key string, v interface{}) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

func (o *object) remove(key string) {
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			return
		}
	}
}

// decodeObject разбирает объект; числа хранятся текстом (52006 не
// превращается в 52006.0).
func decodeObject(raw []byte) (*object, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	o, ok := v.(*object)
	if !ok {
		return nil, fmt.Errorf("node body is not a JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("node body has trailing data")
	}
	return o, nil
}

func decodeValue(dec *json.Decoder) (interface{}, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	if d == '[' {
		a := &array{}
		for dec.More() {
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			a.items = append(a.items, v)
		}
		_, err := dec.Token()
		return a, err
	}
	o := &object{vals: map[string]interface{}{}}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return nil, err
		}
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		key, _ := k.(string)
		o.set(key, v)
	}
	_, err = dec.Token()
	return o, err
}

// encode — компактный JSON без HTML-экранирования: этот же текст видят
// условия с пустым путём, и «&» в нём обязан быть «&».
func encode(buf *bytes.Buffer, v interface{}) {
	switch x := v.(type) {
	case *object:
		buf.WriteByte('{')
		for i, k := range x.keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			encode(buf, k)
			buf.WriteByte(':')
			encode(buf, x.vals[k])
		}
		buf.WriteByte('}')
	case *array:
		buf.WriteByte('[')
		for i, it := range x.items {
			if i > 0 {
				buf.WriteByte(',')
			}
			encode(buf, it)
		}
		buf.WriteByte(']')
	default:
		enc := json.NewEncoder(buf)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(x)
		buf.Truncate(buf.Len() - 1) // Encoder дописывает перевод строки
	}
}

func encodeString(v interface{}) string {
	var buf bytes.Buffer
	encode(&buf, v)
	return buf.String()
}

// text — значение как текст: лист как есть, поддерево компактным JSON.
func text(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	return encodeString(v)
}

// listIndex — сегмент пути как номер элемента списка.
func listIndex(a *array, seg string) (int, bool) {
	i, err := strconv.Atoi(seg)
	return i, err == nil && i >= 0 && i < len(a.items)
}

// readPath — текст значения по пути; false — пути нет (или там null).
func readPath(root *object, path string) (string, bool) {
	if path == "" {
		return encodeString(root), true
	}
	var cur interface{} = root
	for _, seg := range strings.Split(path, ".") {
		switch x := cur.(type) {
		case *object:
			v, ok := x.vals[seg]
			if !ok {
				return "", false
			}
			cur = v
		case *array:
			i, ok := listIndex(x, seg)
			if !ok {
				return "", false
			}
			cur = x.items[i]
		default:
			return "", false
		}
	}
	if cur == nil {
		return "", false
	}
	return text(cur), true
}

// writePath записывает значение, создавая недостающие объекты. false — путь
// упирается в лист или в номер вне списка; тело тогда не меняется.
func writePath(root *object, path, value string) bool {
	if !validTarget(path) {
		return false
	}
	segs := strings.Split(path, ".")
	last := segs[len(segs)-1]
	var cur interface{} = root
	for i, seg := range segs[:len(segs)-1] {
		var next interface{}
		switch x := cur.(type) {
		case *object:
			next = x.vals[seg]
			if next == nil {
				// Дальше пути нет вовсе: остаток создаётся целиком и
				// подвешивается одним движением.
				var sub interface{} = value
				for j := len(segs) - 1; j > i; j-- {
					sub = &object{keys: []string{segs[j]}, vals: map[string]interface{}{segs[j]: sub}}
				}
				x.set(seg, sub)
				return true
			}
		case *array:
			n, ok := listIndex(x, seg)
			if !ok {
				return false
			}
			next = x.items[n]
		}
		switch next.(type) {
		case *object, *array:
			cur = next
		default:
			return false
		}
	}
	switch x := cur.(type) {
	case *object:
		x.set(last, coerceLike(x.vals[last], value))
		return true
	case *array:
		n, ok := listIndex(x, last)
		if !ok {
			return false
		}
		x.items[n] = coerceLike(x.items[n], value)
		return true
	}
	return false
}

// coerceLike сохраняет тип прежнего значения: порт остаётся числом.
func coerceLike(prev interface{}, value string) interface{} {
	switch p := prev.(type) {
	case json.Number:
		if _, err := p.Int64(); err == nil {
			if n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
				return json.Number(strconv.FormatInt(n, 10))
			}
			return value
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
			return json.Number(strconv.FormatFloat(f, 'f', -1, 64))
		}
	case bool:
		if value == "true" || value == "false" {
			return value == "true"
		}
	}
	return value
}

// FieldPaths — пути листьев тел узлов для подсказок редактора: частые первыми.
func FieldPaths(nodes []NodeInput, limit int) []string {
	count := map[string]int{"tag": len(nodes)}
	var walk func(v interface{}, prefix string)
	walk = func(v interface{}, prefix string) {
		switch x := v.(type) {
		case *object:
			for _, k := range x.keys {
				p := k
				if prefix != "" {
					p = prefix + "." + k
				}
				walk(x.vals[k], p)
			}
		case *array:
			// Список значений (адреса, allowed_ips) — путь самого списка.
			plain := false
			for i, it := range x.items {
				switch it.(type) {
				case *object, *array:
					walk(it, prefix+"."+strconv.Itoa(i))
				default:
					plain = true
				}
			}
			if plain {
				count[prefix]++
			}
		default:
			if prefix != "type" {
				count[prefix]++
			}
		}
	}
	for _, n := range nodes {
		if o, err := decodeObject(n.Body); err == nil {
			o.remove("tag")
			walk(o, "")
		}
	}
	out := make([]string, 0, len(count))
	for p := range count {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if count[out[i]] != count[out[j]] {
			return count[out[i]] > count[out[j]]
		}
		return out[i] < out[j]
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// objWriter — объект JSON с заданным порядком ключей.
type objWriter struct {
	buf bytes.Buffer
	err error
	n   int
}

func newObjWriter() *objWriter {
	w := &objWriter{}
	w.buf.WriteByte('{')
	return w
}

func (w *objWriter) put(key string, v interface{}) {
	raw, err := json.Marshal(v)
	if err != nil {
		w.err = err
		return
	}
	if w.n > 0 {
		w.buf.WriteByte(',')
	}
	w.n++
	k, _ := json.Marshal(key)
	w.buf.Write(k)
	w.buf.WriteByte(':')
	w.buf.Write(raw)
}

func (w *objWriter) finish(extra map[string]json.RawMessage) ([]byte, error) {
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w.put(k, extra[k])
	}
	w.buf.WriteByte('}')
	return w.buf.Bytes(), w.err
}

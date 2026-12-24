// File ordered.go — JSON-дерево с порядком ключей: конфиг после миксинов
// остаётся в том порядке секций и полей, в каком его написала сборка.
package mixin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Object — объект JSON с порядком ключей.
type Object struct {
	keys []string
	vals map[string]interface{}
}

// List — список JSON. Указатель: вставка меняет список на месте.
type List struct{ Items []interface{} }

func newObject() *Object { return &Object{vals: map[string]interface{}{}} }

// Keys — ключи в порядке документа.
func (o *Object) Keys() []string { return append([]string(nil), o.keys...) }

// Get — значение ключа.
func (o *Object) Get(key string) (interface{}, bool) {
	v, ok := o.vals[key]
	return v, ok
}

func (o *Object) set(key string, v interface{}) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

func (o *Object) remove(key string) {
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			return
		}
	}
}

// MarshalJSON пишет ключи в порядке документа.
func (o *Object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(compact(k))
		b.WriteByte(':')
		b.Write(compact(o.vals[k]))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// MarshalJSON пишет элементы списка.
func (l *List) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, v := range l.Items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(compact(v))
	}
	b.WriteByte(']')
	return b.Bytes(), nil
}

// compact — компактный JSON без HTML-экранирования.
func compact(v interface{}) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return []byte("null")
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}

// decode читает один документ JSON. Числа остаются json.Number: большие целые
// не теряют разрядов.
func decode(data []byte) (interface{}, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after the JSON value")
	}
	return v, nil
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
	if d == '{' {
		o := newObject()
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			o.set(k.(string), v)
		}
		_, err := dec.Token()
		return o, err
	}
	l := &List{}
	for dec.More() {
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		l.Items = append(l.Items, v)
	}
	_, err = dec.Token()
	return l, err
}

func clone(v interface{}) interface{} {
	switch t := v.(type) {
	case *Object:
		out := newObject()
		for _, k := range t.keys {
			out.set(k, clone(t.vals[k]))
		}
		return out
	case *List:
		out := &List{Items: make([]interface{}, len(t.Items))}
		for i := range t.Items {
			out.Items[i] = clone(t.Items[i])
		}
		return out
	}
	return v
}

func equal(a, b interface{}) bool {
	switch x := a.(type) {
	case *Object:
		y, ok := b.(*Object)
		if !ok || len(x.keys) != len(y.keys) {
			return false
		}
		for k, v := range x.vals {
			w, ok := y.vals[k]
			if !ok || !equal(v, w) {
				return false
			}
		}
		return true
	case *List:
		y, ok := b.(*List)
		if !ok || len(x.Items) != len(y.Items) {
			return false
		}
		for i := range x.Items {
			if !equal(x.Items[i], y.Items[i]) {
				return false
			}
		}
		return true
	case json.Number:
		y, ok := b.(json.Number)
		return ok && sameNumber(x.String(), y.String())
	}
	switch b.(type) {
	case *Object, *List:
		return false
	}
	return a == b
}

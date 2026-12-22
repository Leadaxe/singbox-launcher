package state

import (
	"encoding/json"
	"reflect"
	"testing"
	"unsafe"
)

// TestCloneSharesNothing — у копии узла и источника нет общих с оригиналом
// указателей, карт и срезов, nil остаётся nil, пустой список — пустым. Поля
// заполняются обходом типа, поэтому новое ссылочное поле, забытое в Clone,
// роняет тест.
func TestCloneSharesNothing(t *testing.T) {
	var src Source
	fillRefs(reflect.ValueOf(&src).Elem())
	assertDetached(t, "Source", reflect.ValueOf(&src).Elem(), src.Clone())
	assertDetached(t, "Node", reflect.ValueOf(&src.Node).Elem(), src.Node.Clone())

	if got := (Source{}).Clone(); !reflect.DeepEqual(got, Source{}) {
		t.Errorf("пустой источник после Clone: %+v", got)
	}
	empty := Source{Nodes: []Node{{Hops: []NodeLink{}, Group: &AutoGroup{Members: []NodeLink{}}}}}
	if got := empty.Clone(); !reflect.DeepEqual(got, empty) {
		t.Errorf("пустые списки не сохранились: %+v", got)
	}
}

func assertDetached(t *testing.T, name string, orig reflect.Value, clone interface{}) {
	t.Helper()
	if !reflect.DeepEqual(orig.Interface(), clone) {
		t.Errorf("%s: копия отличается от оригинала", name)
	}
	c := reflect.New(orig.Type()).Elem()
	c.Set(reflect.ValueOf(clone))
	walkShared(t, name, orig, c)
}

// open снимает запрет reflect на неэкспортируемое поле.
func open(v reflect.Value) reflect.Value {
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

func fillRefs(v reflect.Value) {
	switch v.Kind() {
	case reflect.Ptr:
		v.Set(reflect.New(v.Type().Elem()))
		fillRefs(v.Elem())
	case reflect.Slice:
		if v.Type() == reflect.TypeOf(json.RawMessage(nil)) {
			v.SetBytes([]byte(`7`))
			return
		}
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillRefs(v.Index(0))
	case reflect.Map:
		val := reflect.New(v.Type().Elem()).Elem()
		fillRefs(val)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.ValueOf("k").Convert(v.Type().Key()), val)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			fillRefs(open(v.Field(i)))
		}
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	}
}

func walkShared(t *testing.T, path string, a, b reflect.Value) {
	t.Helper()
	switch a.Kind() {
	case reflect.Ptr, reflect.Slice, reflect.Map:
		if a.IsNil() || b.IsNil() {
			t.Errorf("%s: не заполнено", path)
			return
		}
		if a.Pointer() == b.Pointer() {
			t.Errorf("%s: общий с оригиналом", path)
			return
		}
	}
	switch a.Kind() {
	case reflect.Ptr:
		walkShared(t, path, a.Elem(), b.Elem())
	case reflect.Slice:
		for i := 0; i < a.Len(); i++ {
			walkShared(t, path+"[]", a.Index(i), b.Index(i))
		}
	case reflect.Map:
		for _, k := range a.MapKeys() {
			walkShared(t, path+"{}", a.MapIndex(k), b.MapIndex(k))
		}
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			walkShared(t, path+"."+a.Type().Field(i).Name, open(a.Field(i)), open(b.Field(i)))
		}
	}
}

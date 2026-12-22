package models

import (
	"encoding/json"
	"reflect"
	"testing"
	"unsafe"
)

// Общие с моделью поля снимка: их не правят на месте, а заменяют целиком.
var snapshotShared = map[string]string{
	"TemplateData":         "шаблон; смена цели ставит новый (ForTarget)",
	"GeneratedOutbounds":   "результат разбора; пишет applyParseResult",
	"GeneratedEndpoints":   "результат разбора; пишет applyParseResult",
	"NodeLinks":            "результат разбора; пишет applyParseResult",
	"GeneratedRecordFlags": "результат разбора; пишет applyParseResult",
	"GeneratedNodeOrigins": "результат разбора; пишет applyParseResult",
}

// Производные для окна: в снимке их нет, сборка их не читает.
var snapshotAbsent = map[string]bool{
	"NodePool": true, "NodePoolBySource": true, "SourceNodeCounts": true,
	"AvailableOutboundsMemoRev": true, "AvailableOutboundsMemoTags": true,
	"FinalTagHoldersMemoRev": true, "FinalTagHoldersMemoSystem": true, "FinalTagHoldersMemo": true,
}

// TestModelSnapshotSharesNothing — у снимка нет общих с моделью указателей,
// карт и срезов, кроме snapshotShared, и сам он от модели не отличается. Поля
// заполняются обходом типа: новое ссылочное поле, забытое в Snapshot, роняет
// тест.
func TestModelSnapshotSharesNothing(t *testing.T) {
	var m WizardModel
	v := reflect.ValueOf(&m).Elem()
	skip := func(name string) bool { return snapshotShared[name] != "" || snapshotAbsent[name] }
	for i := 0; i < v.NumField(); i++ {
		if !skip(v.Type().Field(i).Name) {
			fillModelRefs(v.Field(i))
		}
	}
	s := reflect.ValueOf(m.Snapshot()).Elem()
	for i := 0; i < v.NumField(); i++ {
		name := v.Type().Field(i).Name
		if skip(name) {
			continue
		}
		if !reflect.DeepEqual(v.Field(i).Interface(), s.Field(i).Interface()) {
			t.Errorf("%s: снимок отличается от модели", name)
		}
		walkModelShared(t, name, v.Field(i), s.Field(i))
	}
	for name := range snapshotShared {
		if _, ok := v.Type().FieldByName(name); !ok {
			t.Errorf("%s: такого поля у модели нет", name)
		}
	}

	// Замена цели ведёт на копию правила, а не на правило модели.
	r := &RuleState{Enabled: true}
	linked := (&WizardModel{CustomRules: []*RuleState{r}, RuleTargetResets: []RuleTargetReset{{Rule: r}}}).Snapshot()
	if linked.CustomRules[0] == r || linked.RuleTargetResets[0].Rule != linked.CustomRules[0] {
		t.Error("замена цели в снимке потеряла своё правило")
	}
	if got := (&WizardModel{}).Snapshot(); !reflect.DeepEqual(*got, WizardModel{}) {
		t.Errorf("пустая модель после Snapshot: %+v", got)
	}
}

func openField(v reflect.Value) reflect.Value {
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

func fillModelRefs(v reflect.Value) {
	switch v.Kind() {
	case reflect.Interface:
		v.Set(reflect.ValueOf(map[string]interface{}{"k": []interface{}{map[string]interface{}{"d": "x"}}}))
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fillModelRefs(v.Elem())
	case reflect.Slice:
		if v.Type() == reflect.TypeOf(json.RawMessage(nil)) {
			v.SetBytes([]byte(`7`))
			return
		}
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillModelRefs(v.Index(0))
	case reflect.Map:
		val := reflect.New(v.Type().Elem()).Elem()
		fillModelRefs(val)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.ValueOf("k").Convert(v.Type().Key()), val)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			fillModelRefs(openField(v.Field(i)))
		}
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	}
}

func walkModelShared(t *testing.T, path string, a, b reflect.Value) {
	t.Helper()
	switch a.Kind() {
	case reflect.Interface:
		walkModelShared(t, path, a.Elem(), b.Elem())
		return
	case reflect.Pointer, reflect.Slice, reflect.Map:
		if a.IsNil() || b.IsNil() {
			t.Errorf("%s: не заполнено", path)
			return
		}
		if a.Pointer() == b.Pointer() {
			t.Errorf("%s: общее с моделью", path)
			return
		}
	}
	switch a.Kind() {
	case reflect.Pointer:
		walkModelShared(t, path, a.Elem(), b.Elem())
	case reflect.Slice:
		for i := 0; i < a.Len(); i++ {
			walkModelShared(t, path+"[]", a.Index(i), b.Index(i))
		}
	case reflect.Map:
		for _, k := range a.MapKeys() {
			walkModelShared(t, path+"{}", a.MapIndex(k), b.MapIndex(k))
		}
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			walkModelShared(t, path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i))
		}
	}
}

package stateedit

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestPresetRuleBodyMixedSets — встроенный набор из нескольких условий в одно
// простое правило не складывается: тело становится деревом, цель — на корне.
func TestPresetRuleBodyMixedSets(t *testing.T) {
	obj := func(s string) map[string]interface{} {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	c := presetRuleConverter{
		sets: map[string]map[string]interface{}{
			"p:srs": obj(`{"type":"remote","url":"https://example.com/a.srs"}`),
			"p:mix": obj(`{"type":"inline","rules":[{"domain":["a"],"port":[443]}]}`),
		},
		setKeys:  map[string]bool{"domain": true},
		condKeys: map[string]bool{"domain": true, "port": true, "network": true},
	}
	got := c.body(obj(`{"rule_set":["p:srs","p:mix"],"network":["tcp"],"action":"resolve","strategy":"ipv4_only"}`))
	raw, _ := json.Marshal(got)
	want := obj(`{"type":"logical","mode":"and","action":"resolve","strategy":"ipv4_only","rules":[
		{"network":["tcp"]},
		{"type":"logical","mode":"or","rules":[{"refs":["https://example.com/a.srs"]},{"domain":["a"],"port":[443]}]}]}`)
	if !reflect.DeepEqual(obj(string(raw)), want) {
		t.Errorf("тело: %s", raw)
	}
}

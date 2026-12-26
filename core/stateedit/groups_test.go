package stateedit

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/state"
)

// TestGroupFromFormKeepsSelector — сохранение окна не меняет вид импортированного
// selector, его настройки и сервер по умолчанию; умолчание, которого в составе
// больше нет, снимается. Своя группа берёт автовыбор формы.
func TestGroupFromFormKeepsSelector(t *testing.T) {
	a, b := state.NodeLink{Type: "node", Tag: "A"}, state.NodeLink{Type: "node", FolderID: "F", Tag: "B"}
	form := &state.AutoStrategy{Mode: "failover", Interval: "3m"}
	interrupt := true
	selector := &state.AutoGroup{GroupType: "selector", Default: &state.NodeLink{FolderID: "F", Tag: "B"},
		Members: []state.NodeLink{a, b}, Strategy: state.AutoStrategy{InterruptExistConnections: &interrupt}}
	for _, tc := range []struct {
		name    string
		was     *state.AutoGroup
		members []state.NodeLink
		want    state.AutoGroup
	}{
		{"selector, order changed", selector, []state.NodeLink{b, a},
			state.AutoGroup{GroupType: "selector", Default: selector.Default, Members: []state.NodeLink{b, a}, Strategy: selector.Strategy}},
		{"selector without its default", selector, []state.NodeLink{a},
			state.AutoGroup{GroupType: "selector", Members: []state.NodeLink{a}, Strategy: selector.Strategy}},
		{"own group", &state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{a}}, []state.NodeLink{b},
			state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{b}, Strategy: *form}},
	} {
		got, err := json.Marshal(GroupFromForm(tc.was, tc.members, form))
		if err != nil {
			t.Fatal(err)
		}
		if want, _ := json.Marshal(tc.want); string(got) != string(want) {
			t.Errorf("%s:\n%s\nwant\n%s", tc.name, got, want)
		}
	}
}

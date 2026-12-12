package tabs

import "testing"

// SPEC 212: пометка включённой группы без включённых участников и место
// состава в строке — после меток.
func TestDNSGroupHasNoEnabledMembers(t *testing.T) {
	group := map[string]interface{}{"type": "group", "servers": []interface{}{"a", "b"}}
	cases := []struct {
		name    string
		obj     map[string]interface{}
		enabled map[string]bool
		want    bool
	}{
		{"все выключены", group, map[string]bool{"a": false, "b": false}, true},
		{"участников нет в списке", group, map[string]bool{}, true},
		{"один включён", group, map[string]bool{"a": false, "b": true}, false},
		{"не группа", map[string]interface{}{"type": "udp"}, nil, false},
		{"группа без состава", map[string]interface{}{"type": "group"}, nil, false},
	}
	for _, c := range cases {
		if got := dnsGroupHasNoEnabledMembers(c.obj, c.enabled); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDNSGroupMembersAfterMarks(t *testing.T) {
	if got := dnsGroupMembersAfterMarks(":  a, b", "g  ·  group"); got != ":  a, b" {
		t.Errorf("без меток: %q", got)
	}
	if got := dnsGroupMembersAfterMarks(":  a, b", "g  ·  group  🔒  ⚠"); got != "  ·  a, b" {
		t.Errorf("после меток: %q", got)
	}
	if got := dnsGroupMembersAfterMarks("", "g  ·  udp  🔒"); got != "" {
		t.Errorf("не группа: %q", got)
	}
}

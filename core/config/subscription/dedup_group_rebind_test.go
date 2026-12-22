package subscription

import (
	"testing"
)

// SPEC 113-A §4 — группа не теряет схлопнутых членов (находка аудита M1).
//
// Дедуп выбрасывает байт-копию ДО простановки тегов, а состав группы
// перечисляет членов исходными тегами. Раньше выброшенный член просто не
// находился в карте «исходный → итоговый» и выпадал из состава; группа,
// собранная целиком из копий, теряла ВСЕХ членов и удалялась с warning'ом,
// хотя её узлы живы под другими именами.

// Группа перечисляет только копии — обязана выжить с составом из выживших
// оригиналов.
func TestGroupOfCollapsedMembersSurvivesWithSurvivors(t *testing.T) {
	withContentSignatureHook(t)

	body := `{
	  "outbounds":[
	    {"type":"vless","tag":"a","server":"a.com","server_port":443,"uuid":"u1"},
	    {"type":"vless","tag":"b","server":"b.com","server_port":443,"uuid":"u1"},
	    {"type":"vless","tag":"a2","server":"a.com","server_port":443,"uuid":"u1"},
	    {"type":"vless","tag":"b2","server":"b.com","server_port":443,"uuid":"u1"},
	    {"type":"urltest","tag":"auto","outbounds":["a2","b2"]}
	  ]
	}`

	res := parseInlineBody(t, body, nil)

	groups := groupEntriesOf(res)
	if len(groups) != 1 {
		t.Fatalf("получено %d групп, ожидалась 1 — группа из одних копий не должна умирать (узлы: %v)",
			len(groups), rawTagsOf(res))
	}
	members := groups[0].MemberRawTags
	if len(members) != 2 || members[0] != "a" || members[1] != "b" {
		t.Fatalf("состав группы = %v, ожидался [a b] — теги выживших копий", members)
	}
}

// Повтор члена после перепривязки схлопывается: и оригинал, и его копия
// указывают на один выживший тег, а дубль тега в outbounds ядро отвергает.
func TestGroupMembersDeduplicatedAfterRebind(t *testing.T) {
	withContentSignatureHook(t)

	body := `{
	  "outbounds":[
	    {"type":"vless","tag":"a","server":"a.com","server_port":443,"uuid":"u1"},
	    {"type":"vless","tag":"a2","server":"a.com","server_port":443,"uuid":"u1"},
	    {"type":"urltest","tag":"auto","outbounds":["a","a2"]}
	  ]
	}`

	res := parseInlineBody(t, body, nil)

	groups := groupEntriesOf(res)
	if len(groups) != 1 {
		t.Fatalf("получено %d групп, ожидалась 1", len(groups))
	}
	members := groups[0].MemberRawTags
	if len(members) != 1 || members[0] != "a" {
		t.Fatalf("состав группы = %v, ожидался [a] без повтора", members)
	}
}

// default группы, указывающий на схлопнутую копию, тоже переезжает на
// выжившего: снятый default молча меняет поведение группы.
func TestGroupDefaultFollowsCollapsedMember(t *testing.T) {
	withContentSignatureHook(t)

	body := `{
	  "outbounds":[
	    {"type":"vless","tag":"a","server":"a.com","server_port":443,"uuid":"u1"},
	    {"type":"vless","tag":"a2","server":"a.com","server_port":443,"uuid":"u1"},
	    {"type":"selector","tag":"pick","outbounds":["a2"],"default":"a2"}
	  ]
	}`

	res := parseInlineBody(t, body, nil)

	groups := groupEntriesOf(res)
	if len(groups) != 1 {
		t.Fatalf("получено %d групп, ожидалась 1", len(groups))
	}
	if def := groups[0].GroupDefaultRaw; def != "a" {
		t.Fatalf("default = %q, ожидался тег выжившей копии %q", def, "a")
	}
}

package state

import "testing"

// SPEC 212: членство в группе держит сервер от удаления, но не от
// выключения; остальные ссылки держат от обоих.
func TestDNSServerDisableHoldersSkipGroupMembership(t *testing.T) {
	user := func(tag string, body map[string]interface{}) DNSServer {
		body["tag"] = tag
		return DNSServer{Kind: DNSServerKindUser, Tag: tag, Enabled: true, Body: body}
	}
	tmpl := func(tag string) DNSServer {
		return DNSServer{Kind: DNSServerKindTemplate, Tag: tag, Enabled: true}
	}
	s := &State{DNS: DNSOptions{
		Final: "final_srv",
		Servers: []DNSServer{
			user("member", map[string]interface{}{"type": "udp"}),
			user("hosts_member", map[string]interface{}{"type": "hosts"}),
			user("member_and_resolver", map[string]interface{}{"type": "udp"}),
			user("final_srv", map[string]interface{}{"type": "udp"}),
			user("my_group", map[string]interface{}{
				"type":    "group",
				"servers": []interface{}{"member", "member_and_resolver", "final_srv"},
				"hosts":   "hosts_member",
			}),
			user("doh", map[string]interface{}{"type": "https", "domain_resolver": "member_and_resolver"}),
			tmpl("tmpl_member"),
			tmpl("tmpl_group"),
		},
	}}
	decls := &RecordVarDecls{DNSServerLinks: map[string]DNSServerLinks{
		"tmpl_group": {Group: []string{"tmpl_member"}},
	}}

	del := DNSServerHolders(s, decls)
	off := DNSServerDisableHolders(s, decls)

	cases := []struct{ tag, wantDelete, wantDisable string }{
		{"member", "group:my_group", ""},
		{"hosts_member", "group:my_group", ""},
		{"tmpl_member", "group:tmpl_group", ""},
		{"member_and_resolver", "group:my_group", "server:doh"},
		{"final_srv", "final", "final"},
		{"my_group", "", ""},
	}
	for _, c := range cases {
		if got := del[c.tag]; got != c.wantDelete {
			t.Errorf("удаление %q: держит %q, want %q", c.tag, got, c.wantDelete)
		}
		if got := off[c.tag]; got != c.wantDisable {
			t.Errorf("выключение %q: держит %q, want %q", c.tag, got, c.wantDisable)
		}
	}
}

package stateedit

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
)

// TestWarpNames — the site name of MASQUE and the masquerade of WireGuard in a ready WARP
// server: set and removed by the window and by body of the API, the rest stays.
func TestWarpNames(t *testing.T) {
	const keys = `"private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","server":"162.159.198.2","server_port":443,"profile":"cloudflare","mtu":1290`
	s, err := state.Parse([]byte(`{"meta":{"version":10},"sources":[
		{"kind":"server","tag":"old","enabled":true,"body":{"type":"masque","ip":"172.16.0.2/32","tls":{"server_name":"a.example","insecure":true},` + keys + `}},
		{"kind":"server","tag":"alias","enabled":true,"body":{"type":"masque","ip":"172.16.0.2/32","sni":"a.example",` + keys + `}},
		{"kind":"server","tag":"new","enabled":true,"body":{"type":"masque-client","address":["172.16.0.2/32"],"tls":{"server_name":"a.example"},` + keys + `}},
		{"kind":"server","tag":"wg","enabled":true,"body":{"type":"wireguard","address":["172.16.0.2/32"],"private_key":"cHJpdmF0ZS1rZXktcHJpdmF0ZS1rZXktcHJpdmF0ZS0=","mtu":1280,"jc":4,"jmin":40,"jmax":70,"ip":"quic","id":"a.example","ib":"chrome",
			"peers":[{"address":"162.159.192.1","port":2408,"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=","allowed_ips":["0.0.0.0/0"]}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	node := func(tag string) *state.Node {
		for i := range s.Sources {
			if s.Sources[i].Tag == tag {
				return &s.Sources[i].Node
			}
		}
		t.Fatal(tag)
		return nil
	}
	body := func(tag string) map[string]any {
		var b map[string]any
		_ = json.Unmarshal(node(tag).Body, &b)
		return b
	}
	api := func(tag, patch string) error {
		_, err := PatchServerBody(s, tag, "", BodyPatch{Body: json.RawMessage(patch)})
		return err
	}
	for _, tag := range []string{"old", "alias", "new"} {
		if got := config.WarpSNI(node(tag).Body); got != "a.example" {
			t.Errorf("%s reads %q", tag, got)
		}
		for _, name := range []string{"2gis.com", "my_own.example", ""} {
			if err := SetWarpSNI(node(tag), name); err != nil || config.WarpSNI(node(tag).Body) != name || body(tag)["mtu"] != 1290.0 {
				t.Errorf("%s, the window, %q: %v %v", tag, name, err, body(tag))
			}
		}
		if err := api(tag, `{"tls":{"server_name":"vk.ru"}}`); err != nil || config.WarpSNI(node(tag).Body) != "vk.ru" {
			t.Errorf("%s, the API: %v %v", tag, err, body(tag))
		}
		before := string(node(tag).Body)
		for _, bad := range []string{"a b", "https://vk.ru", "-"} {
			if err := SetWarpSNI(node(tag), bad); err == nil || string(node(tag).Body) != before {
				t.Errorf("%s takes %q: %v", tag, bad, err)
			}
		}
		if err := api(tag, `{"tls":{"server_name":null}}`); err != nil || config.WarpSNI(node(tag).Body) != "" {
			t.Errorf("%s, removed by the API: %v %v", tag, err, body(tag))
		}
	}
	if tls, _ := body("old")["tls"].(map[string]any); tls["insecure"] != true {
		t.Errorf("the rest of tls is lost: %v", body("old"))
	}
	if err := api("wg", `{"id":"vk.ru"}`); err != nil || body("wg")["id"] != "vk.ru" || body("wg")["ip"] != "quic" {
		t.Errorf("the domain: %v %v", err, body("wg"))
	}
	if err := api("wg", `{"ip":null,"id":null,"ib":null}`); err != nil || body("wg")["id"] != nil || body("wg")["ip"] != nil || body("wg")["jc"] != 4.0 {
		t.Errorf("without the masquerade: %v %v", err, body("wg"))
	}
}

// TestWarpNoIPv6Warning — the warning about IPv6 appears only when the address needs it,
// this network has none, and nothing else brings it.
func TestWarpNoIPv6Warning(t *testing.T) {
	const gateway = "2a00:1098:2b::1:a29f:c602"
	node := func(server, more string) string {
		return `{"kind":"server","tag":"` + server + more + `","enabled":true` + map[string]string{"": "", "+": `,"detour":{"tag":"x"}`, "~": `,"handshake_detour":{"tag":"x"}`}[more] +
			`,"body":{"type":"masque","ip":"172.16.0.2/32","private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","profile":"cloudflare","server":"` + server + `","server_port":443}}`
	}
	s, err := state.Parse([]byte(`{"meta":{"version":10},"sources":[` + node("162.159.198.2", "") + `,` + node("2606:4700:103::2", "") + `,` + node(gateway, "") + `,` +
		node(gateway, "+") + `,` + node(gateway, "~") + `,` + node("162.159.198.2", "~") + `,{"kind":"folder","id":"F","name":"Folder","enabled":true,"detour":{"tag":"x"},"nodes":[` + node("2606:4700:103::1", "") + `]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	no, yes := func() bool { return false }, func() bool { return true }
	for _, c := range []struct {
		tag, folder string
		machine     bool
		ipv6        func() bool
		want        string
	}{
		{"162.159.198.2", "", false, no, ""},
		{"2606:4700:103::2", "", false, no, NoIPv6WarningText},
		{"2606:4700:103::2", "", false, yes, ""},
		{"2606:4700:103::2", "", true, no, ""},
		{gateway, "", false, no, NoIPv6WarningText},
		{gateway + "+", "", false, no, ""},
		{gateway + "~", "", false, no, NoIPv6HandshakeText},
		{gateway + "~", "", false, yes, ""},
		{gateway + "~", "", true, no, ""},
		{"162.159.198.2~", "", false, no, ""},
		{"2606:4700:103::1", "F", false, no, ""},
	} {
		if got := WarpNoIPv6(s, c.tag, c.folder, c.machine, c.ipv6); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	// The hint at Detour does not advise a detour either.
	for machine, want := range map[bool]string{false: NoIPv6HandshakeText, true: HintNetworkText} {
		if _, hint, err := WarpServerFacts(s, gateway+"~", "", machine, no); err != nil || hint == nil || hint.Text() != want || hint.Bridge != nil {
			t.Errorf("machine %v: %+v, %v", machine, hint, err)
		}
	}
}

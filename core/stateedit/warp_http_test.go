package stateedit

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/warp"
)

// TestWarpHTTPVersion — the HTTP version of a ready WARP server over MASQUE, both forms
// of the record: read, changed there and back, refused where it does not work; the rest
// of the server stays.
func TestWarpHTTPVersion(t *testing.T) {
	const keys = `"private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","server":"162.159.198.1","server_port":443,"profile":"cloudflare"`
	s, err := state.Parse([]byte(`{"meta":{"version":10},"sources":[
		{"kind":"server","tag":"old","enabled":true,"body":{"type":"masque","ip":"172.16.0.2/32","vhttp":"h3","mtu":1290,` + keys + `}},
		{"kind":"server","tag":"new","enabled":true,"body":{"type":"masque-client","address":["172.16.0.2/32"],"mtu":1290,` + keys + `}},
		{"kind":"server","tag":"soft","enabled":true,"body":{"type":"masque-client","address":["172.16.0.2/32"],"version":3,` + keys + `}},
		{"kind":"server","tag":"jump","enabled":true,"handshake_detour":{"tag":"old"},"body":{"type":"masque","ip":"172.16.0.2/32","vhttp":"auto",` + keys + `}},
		{"kind":"server","tag":"other","enabled":true,"body":{"type":"trojan","server":"example-1.com","server_port":443,"password":"p"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	body := func(tag string) map[string]any {
		for i := range s.Sources {
			if s.Sources[i].Tag == tag {
				var b map[string]any
				_ = json.Unmarshal(s.Sources[i].Body, &b)
				return b
			}
		}
		t.Fatal(tag)
		return nil
	}
	http := func(tag string) config.WarpHTTP {
		raw, _ := json.Marshal(body(tag))
		at, _ := config.WarpServerOf(raw)
		return at.HTTP
	}
	for tag, want := range map[string]config.WarpHTTP{"old": "h3", "new": "auto", "soft": "auto", "jump": "auto"} {
		if got := http(tag); got != want {
			t.Errorf("%s is %q, want %q", tag, got, want)
		}
	}
	patch := func(tag, value string) error {
		var f Fields
		if err := json.Unmarshal([]byte(`{"vhttp":`+value+`}`), &f); err != nil {
			t.Fatal(err)
		}
		_, _, err := PatchServerSettings(s, tag, "", f)
		return err
	}
	for _, tag := range []string{"old", "new"} {
		for value, want := range map[string]config.WarpHTTP{`"h2"`: "h2", `"h3"`: "h3", `"auto"`: "auto", `null`: "auto"} {
			if err := patch(tag, value); err != nil || http(tag) != want {
				t.Errorf("%s %s: %v, %v", tag, value, err, body(tag))
			}
			if b := body(tag); b["mtu"] != 1290.0 || b["server"] != "162.159.198.1" {
				t.Errorf("%s %s changed the rest: %v", tag, value, b)
			}
		}
	}
	// Блок вместо адреса: пишется случайный адрес из него; у WireGuard и чужих блоков нет.
	for i, value := range []string{"162.159.198.0/24", "10.0.0.0/24"} {
		_, _, err := PatchServerSettings(s, "old", "", Fields{"server": json.RawMessage(`"` + value + `"`)})
		if (err == nil) != (i == 0) || (warp.ServerLists{Masque: true}).BlockOf(body("old")["server"].(string)) != "162.159.198.0/24" {
			t.Errorf("block %s: %v, %v", value, err, body("old")["server"])
		}
	}
	if b := body("new"); b["version"] != nil && http("new") == "auto" {
		t.Errorf("auto keeps the version: %v", b)
	}
	for tag, value := range map[string]string{"jump": `"h2"`, "other": `"h3"`, "old": `"h1"`} {
		before, _ := json.Marshal(body(tag))
		if err := patch(tag, value); err == nil || !strings.Contains(err.Error(), "Nothing was changed") {
			t.Errorf("%s %s: %v", tag, value, err)
		}
		if after, _ := json.Marshal(body(tag)); string(after) != string(before) {
			t.Errorf("%s changed: %s", tag, after)
		}
	}
	if err := patch("jump", `"h3"`); err != nil || http("jump") != "h3" {
		t.Errorf("h3 with a handshake detour: %v", err)
	}
}

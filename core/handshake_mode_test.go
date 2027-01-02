package core

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/stateedit"
)

// The mode of a handshake detour (contract 1.1.308): flat in the state, a block
// `handshake` for a core since rc.19, nothing for an older one; a built config follows
// the core that runs it, both ways.
func TestHandshakeMode(t *testing.T) {
	sources := json.RawMessage(`[
		{"kind":"server","tag":"warp","enabled":true,"handshake_detour":{"tag":"de"},"body":{"type":"masque","server":"162.159.198.2","server_port":443,"private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","ip":"172.16.0.2/32","profile":"cloudflare","vhttp":"h3"}},
		{"kind":"server","tag":"de","enabled":true,"body":{"type":"trojan","server":"example-1.com","server_port":443,"password":"testpass123"}}]`)
	td := nodeBuildTemplate(t)
	const rc18, rc19 = "1.15.0-lx.1-rc.18", "1.15.0-lx.1-rc.19"
	s, _, _ := buildNodesForCore(t, td, rc19, sources, nil)
	patch := func(body, want string) {
		t.Helper()
		if _, err := stateedit.PatchServerBody(s, "warp", "", stateedit.BodyPatch{Body: json.RawMessage(body)}); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		var got map[string]interface{}
		if err := json.Unmarshal(s.Sources[0].Body, &got); err != nil {
			t.Fatal(err)
		}
		if mode, _ := got["handshake_detour_mode"].(string); mode != want || got["handshake"] != nil {
			t.Fatalf("%s: the body is %s", body, s.Sources[0].Body)
		}
	}
	patch(`{"handshake_detour_mode":"h2"}`, "h2")
	patch(`{"handshake_detour_mode":"auto"}`, "")
	patch(`{"handshake":{"mode":"h3","warmup":false}}`, "h3")
	patch(`{"mtu":1300}`, "h3")
	for _, bad := range []string{`{"handshake_detour_mode":"udp"}`, `{"handshake":{"detour":"de"}}`, `{"handshake":{"later":1}}`} {
		if _, err := stateedit.PatchServerBody(s, "warp", "", stateedit.BodyPatch{Body: json.RawMessage(bad)}); err == nil {
			t.Errorf("%s: accepted", bad)
		}
	}

	set := func(value string) error {
		_, _, err := stateedit.PatchServerSettings(s, "warp", "", stateedit.Fields{"handshake_detour_mode": json.RawMessage(value)})
		return err
	}
	for _, c := range []struct{ value, want string }{{`"h2"`, "h2"}, {`null`, ""}, {`"h3"`, "h3"}, {`"auto"`, ""}, {`"h3"`, "h3"}} {
		if err := set(c.value); err != nil {
			t.Fatalf("%s: %v", c.value, err)
		}
		if got := config.JudgeHandshake(s.Sources[0].Body, false, rc19).Mode; string(got) != c.want && !(c.want == "" && got == config.HandshakeAuto) {
			t.Errorf("%s: mode %q", c.value, got)
		}
	}
	if set(`"udp"`) == nil {
		t.Error("a mode that does not exist is accepted")
	}
	if _, _, err := stateedit.PatchServerSettings(s, "de", "", stateedit.Fields{"handshake_detour_mode": json.RawMessage(`"h2"`)}); err == nil {
		t.Error("not a WARP server: accepted")
	}
	for core, old := range map[string]bool{rc18: true, rc19: false, "1.15.0-lx.1": false, "1.14.11-lx.61": true, "": true} {
		v := config.JudgeHandshake(s.Sources[0].Body, false, core)
		if v.ModeOldCore != old || v.ModeMinCore != rc19 || config.HandshakeOverUDP(core, config.HandshakeAuto) == old || config.HandshakeOverUDP(core, config.HandshakeH2) {
			t.Errorf("core %q: %+v", core, v)
		}
	}

	_, nodes, _ := buildStateForCore(t, td, rc19, s)
	block := map[string]interface{}{"detour": "de", "mode": "h3", "warmup": false}
	if !reflect.DeepEqual(nodes["warp"]["handshake"], block) {
		t.Fatalf("core rc.19: %v", nodes["warp"])
	}
	cfg, _ := json.Marshal(map[string]interface{}{"outbounds": []interface{}{nodes["de"]}, "endpoints": []interface{}{nodes["warp"]}})
	if out, changed := config.ConfirmConfigForCore(cfg, rc19); changed {
		t.Errorf("the same core: the config is changed: %s", out)
	}
	down, _ := config.ConfirmConfigForCore(cfg, rc18)
	if text := string(down); strings.Contains(text, `"handshake":`) || strings.Contains(text, "mode") ||
		!strings.Contains(text, `"handshake_detour":"de"`) || !strings.Contains(text, `"handshake_detour_warmup":false`) {
		t.Errorf("core rolled back to rc.18: %s", text)
	}
	up, _ := config.ConfirmConfigForCore(down, rc19)
	if text := string(up); !strings.Contains(text, `"handshake":{"detour":"de","warmup":false}`) || strings.Contains(text, "handshake_detour") {
		t.Errorf("core updated to rc.19: %s", text)
	}
	// A core that knows no jump server, or an unknown one, must not get the node without it.
	for _, core := range []string{"1.14.11-lx.61", ""} {
		out, _ := config.ConfirmConfigForCore(cfg, core)
		if text := string(out); !strings.Contains(text, `"tag":"warp","type":"block"`) || strings.Contains(text, "handshake") {
			t.Errorf("core %q: %s", core, text)
		}
	}
	// The own core checks a config built for a newer one.
	checked := config.GateConfigJSONForCore(config.StubNodesForCheck(cfg, rc18), rc18)
	if strings.Contains(string(checked), `"handshake":`) {
		t.Errorf("local check: %s", checked)
	}
}

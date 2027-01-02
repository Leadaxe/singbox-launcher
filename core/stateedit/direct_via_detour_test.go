package stateedit

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// TestDirectViaDetour — the switch and the API field judge a Tailscale server alike: when
// it is shown, when it cannot be changed and why, set, cleared, kept without effect.
func TestDirectViaDetour(t *testing.T) {
	was := build.CoreVersionForTarget
	defer func() { build.CoreVersionForTarget = was }()
	core := "1.15.0-lx.1-rc.18"
	build.CoreVersionForTarget = func(template.TargetSpec) string { return core }

	s, err := state.Parse([]byte(`{"meta":{"version":10},"sources":[
		{"kind":"server","tag":"ts","enabled":true,"detour":{"tag":"jump"},"body":{"type":"tailscale","hostname":"a"}},
		{"kind":"server","tag":"bare","enabled":true,"body":{"type":"tailscale","hostname":"b"}},
		{"kind":"server","tag":"port","enabled":true,"detour":{"tag":"jump"},"body":{"type":"tailscale","hostname":"c","listen_port":41641}},
		{"kind":"server","tag":"own","enabled":true,"detour":{"tag":"jump"},"body":{"type":"tailscale","hostname":"d","wireguard_dialer":{"detour":"x"}}},
		{"kind":"server","tag":"jump","enabled":true,"body":{"type":"trojan","server":"example-1.com","server_port":443,"password":"p"}},
		{"kind":"folder","id":"F","name":"Folder","enabled":true,"detour":{"tag":"jump"},"nodes":[
			{"kind":"server","tag":"member","enabled":true,"body":{"type":"tailscale","hostname":"e"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	row := func(tag, folder, ver string) DirectDetourRow {
		n, src, err := findNode(s, state.SourceKindServer, tag, folder)
		if err != nil {
			t.Fatal(err)
		}
		id := ""
		if src != nil {
			id = src.ID
		}
		return DirectDetourOf(s.Sources, n, id, ver)
	}
	for _, c := range []struct {
		tag, folder, core string
		visible, on       bool
		why               string
	}{
		{"ts", "", core, true, false, ""},
		{"ts", "", "1.14.12-lx.65", true, false, "needs VPN core 1.15.0-lx.1-rc.12"},
		{"bare", "", core, false, false, ""},
		{"port", "", core, true, false, DirectDetourPortText},
		{"own", "", core, true, true, DirectDetourOwnText},
		{"jump", "", core, false, false, ""},
		{"member", "F", core, true, false, ""},
	} {
		if r := row(c.tag, c.folder, c.core); r.Visible != c.visible || r.On != c.on || (c.why == "") != (r.Why == "") || !strings.Contains(r.Text(), c.why) {
			t.Errorf("%s on %s: %+v", c.tag, c.core, r)
		}
	}

	patch := func(tag, folder, value string) error {
		_, _, err := PatchServerSettings(s, tag, folder, Fields{"direct_via_detour": json.RawMessage(value)})
		return err
	}
	for _, c := range [][2]string{{"ts", ""}, {"member", "F"}} {
		if err := patch(c[0], c[1], "true"); err != nil || !row(c[0], c[1], core).On || DirectDetourWarning(s, c[0], c[1]) != "" {
			t.Errorf("%s is not switched on: %v", c[0], err)
		}
	}
	core = "1.14.12-lx.65"
	if w := DirectDetourWarning(s, "ts", ""); !strings.Contains(w, "1.15.0-lx.1-rc.12") {
		t.Errorf("old core: %q", w)
	}
	for _, off := range []string{"false", "null"} {
		if err := patch("ts", "", "true"); err != nil {
			t.Error(err)
		}
		if err := patch("ts", "", off); err != nil || row("ts", "", "1.15.0").On || DirectDetourWarning(s, "ts", "") != "" {
			t.Errorf("%s does not clear it: %v", off, err)
		}
	}
	if err := patch("bare", "", "true"); err != nil || !strings.Contains(DirectDetourWarning(s, "bare", ""), "no detour") {
		t.Errorf("without a detour: %v", err)
	}
	for tag, why := range map[string]string{"port": DirectDetourPortText, "own": DirectDetourOwnText, "jump": "Tailscale"} {
		if err := patch(tag, "", "true"); err == nil || !strings.Contains(err.Error(), why) || !strings.Contains(err.Error(), "Nothing was changed") {
			t.Errorf("%s: %v", tag, err)
		}
		if err := patch(tag, "", "false"); err != nil {
			t.Errorf("%s cannot be switched off: %v", tag, err)
		}
	}
}

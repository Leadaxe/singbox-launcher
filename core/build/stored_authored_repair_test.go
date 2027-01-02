package build

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/state"
)

// TestStoredAuthoredBodyGetsHardRule — a server written by hand and saved when its rule only
// warned: a rule that became hard corrects it on load, a soft one still only warns.
func TestStoredAuthoredBodyGetsHardRule(t *testing.T) {
	const pin = `["AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="]`
	node := func(tag, tls, warnings string) string {
		body := `{"type":"naive","server":"example-2.com","server_port":443,"username":"user","password":"p","foo":"bar","tls":{"enabled":true,"server_name":"example-2.com"` + tls + `}}`
		raw, _ := json.Marshal(body)
		return `{"kind":"server","tag":"` + tag + `","enabled":true,"origin":{"kind":"singbox","raw":` + string(raw) + `},"body":` + body + `,"warnings":[` + warnings + `]}`
	}
	const soft = `{"code":"unknown_key","path":"foo","value":"bar","applied":false}`
	s, err := state.Parse([]byte(`{"meta":{"version":10},"sources":[` +
		node("pins", `,"certificate_sha256":`+pin+`,"certificate_public_key_sha256":`+pin,
			`{"code":"tls_field_unsupported_naive","path":"tls.certificate_sha256","applied":false},{"code":"tls_field_unsupported_naive","path":"tls.certificate_public_key_sha256","applied":false},`+soft) + `,` +
		node("soft", "", soft) + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	for i := range s.Sources {
		n := &s.Sources[i].Node
		if !n.Authored() {
			t.Fatalf("%s is not written by hand", n.Tag)
		}
		var b map[string]any
		_ = json.Unmarshal(n.Body, &b)
		tls, _ := b["tls"].(map[string]any)
		if tls["certificate_sha256"] != nil || tls["certificate_public_key_sha256"] != nil || tls["server_name"] != "example-2.com" || b["foo"] != "bar" {
			t.Errorf("%s: %s", n.Tag, n.Body)
		}
		applied := 0
		for _, w := range n.Warnings {
			if w.Applied == nil || *w.Applied {
				applied++
			}
		}
		if want := map[string]int{"pins": 2, "soft": 0}[n.Tag]; applied != want {
			t.Errorf("%s: %+v", n.Tag, n.Warnings)
		}
	}
}

package core

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// handshake_detour_warmup (контракт 1.1.277): false не теряется при правке через API,
// в бэкапе и при импорте, null возвращает умолчание, а ядру, которое ключа не знает,
// он не уходит — ни при сборке, ни в готовом конфиге.
func TestHandshakeWarmupIsKept(t *testing.T) {
	const key = "handshake_detour_warmup"
	sources := json.RawMessage(`[{"kind":"server","tag":"warp","enabled":true,"handshake_detour":{"tag":"de"},"body":{"type":"masque","server":"162.159.198.2","server_port":443,"private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","ip":"172.16.0.2/32","profile":"cloudflare","vhttp":"h3"}},
		{"kind":"server","tag":"de","enabled":true,"body":{"type":"trojan","server":"example-1.com","server_port":443,"password":"testpass123"}}]`)
	td := nodeBuildTemplate(t)
	const fresh = "1.15.0-lx.1-rc.14"
	s, _, _ := buildNodesForCore(t, td, fresh, sources, nil)

	warmup := func(s *state.State) interface{} {
		t.Helper()
		for i := range s.Sources {
			if s.Sources[i].Tag == "warp" {
				var body map[string]interface{}
				if err := json.Unmarshal(s.Sources[i].Body, &body); err != nil {
					t.Fatal(err)
				}
				return body[key]
			}
		}
		t.Fatal("no warp")
		return nil
	}
	patch := func(body string, want interface{}) {
		t.Helper()
		if _, err := stateedit.PatchServerBody(s, "warp", "", stateedit.BodyPatch{Body: json.RawMessage(body)}); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if got := warmup(s); got != want {
			t.Fatalf("%s: the body has %v, want %v", body, got, want)
		}
	}
	patch(`{"`+key+`":true}`, true)
	patch(`{"`+key+`":null}`, nil)
	patch(`{"`+key+`":false}`, false)
	patch(`{"mtu":1300}`, false)

	doc, _, err := backup.Export10(s, backup.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(doc)
	file, _, err := backup.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	back := state.New()
	if _, err := backup.ImportFile(back, file, backup.ImportOptions{}); err != nil || warmup(back) != false {
		t.Fatalf("after the backup: %v, %v", warmup(back), err)
	}

	_, nodes, codes := buildStateForCore(t, td, fresh, back)
	if n := nodes["warp"]; n == nil || n[key] != false || n["handshake_detour"] != "de" || len(codes) != 0 {
		t.Fatalf("core rc.14: %v %+v", n, codes)
	}
	alone := map[string]interface{}{}
	for k, v := range nodes["warp"] {
		if k != "handshake_detour" {
			alone[k] = v
		}
	}
	for _, c := range []struct {
		core, typ string
		kept      bool
	}{{fresh, "masque-client", true}, {"1.15.0-lx.1", "masque-client", true}, {"1.15.0-lx.1-rc.13", "masque-client", false}, {"1.14.11-lx.61", "masque", false}, {"", "masque", false}} {
		for name, node := range map[string]map[string]interface{}{"with a jump server": nodes["warp"], "alone": alone} {
			cfg, _ := json.Marshal(map[string]interface{}{"outbounds": []interface{}{nodes["de"]}, "endpoints": []interface{}{node}})
			confirmed, _ := config.ConfirmConfigForCore(cfg, c.core)
			for path, out := range map[string][]byte{"machine": confirmed, "service": config.GateConfigJSONForCore(cfg, c.core)} {
				text := string(out)
				blocked := name != "alone" && c.typ == "masque"
				if strings.Contains(text, key) != c.kept || strings.Contains(text, `"type":"block"`) != blocked || !blocked && !strings.Contains(text, `"type":"`+c.typ+`"`) {
					t.Errorf("%s, %s, core %q: %s", path, name, c.core, text)
				}
			}
		}
	}
}

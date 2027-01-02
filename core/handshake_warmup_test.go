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
	patch(`{"`+key+`":"auto"}`, nil)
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
				written := key
				if c.core == "1.15.0-lx.1" { // rc.19 and newer read the block
					written = `"warmup":false`
				}
				if strings.Contains(text, written) != c.kept || strings.Contains(text, `"type":"block"`) != blocked || !blocked && !strings.Contains(text, `"type":"`+c.typ+`"`) {
					t.Errorf("%s, %s, core %q: %s", path, name, c.core, text)
				}
			}
		}
	}
}

// TestHandshakeWarmupModes — a saved true becomes auto once, false stays; after that
// true is "always" and goes only to a core that reads it so; auto goes to none
// (contract 1.1.304).
func TestHandshakeWarmupModes(t *testing.T) {
	node := func(tag, warmup string) string {
		return `{"kind":"server","tag":"` + tag + `","enabled":true,"body":{"type":"masque-client","server":"162.159.198.2","server_port":443,"profile":"cloudflare","private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","address":["172.16.0.2/32"],"handshake_detour_warmup":` + warmup + `}}`
	}
	load := func(marks string) *state.State {
		s, err := state.Parse([]byte(`{"meta":{"version":10,"migrations":` + marks + `},"sources":[` + node("on", "true") + `,` + node("off", "false") + `,` + node("auto", `"auto"`) + `,{"kind":"folder","id":"01HZZZZZZZZZZZZZZZZZZZZZZZ","name":"f","enabled":true,"nodes":[` + node("in", "true") + `]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	modes := func(s *state.State) string {
		out := ""
		add := func(n *state.Node) {
			if len(n.Body) > 0 {
				out += n.Tag + ":" + string(config.JudgeHandshake(n.Body, false, "1.15.0-lx.1-rc.18").Warmup) + " "
			}
		}
		for i := range s.Sources {
			add(&s.Sources[i].Node)
			for j := range s.Sources[i].Nodes {
				add(&s.Sources[i].Nodes[j])
			}
		}
		return strings.TrimSpace(out)
	}
	if got := modes(load(`["ip_version_not_forced","ip_version_prefer_ipv4_unset"]`)); got != "on:auto off:never auto:auto in:auto" {
		t.Errorf("a file of the previous launcher: %s", got)
	}
	marks, _ := json.Marshal(state.KnownStateMigrations())
	if got := modes(load(string(marks))); got != "on:always off:never auto:auto in:always" {
		t.Errorf("a file of this launcher: %s", got)
	}
	for core, want := range map[string]string{"1.15.0-lx.1-rc.18": "on:true off:false auto:", "1.15.0-lx.1-rc.17": "on: off:false auto:", "1.15.0-lx.1-rc.13": "on: off: auto:"} {
		cfg := `{"endpoints":[` + node("on", "true") + `,` + node("off", "false") + `,` + node("auto", `"auto"`) + `]}`
		cfg = strings.ReplaceAll(strings.ReplaceAll(cfg, `"kind":"server",`, ""), `"enabled":true,"body":{`, "")
		cfg = strings.ReplaceAll(cfg, `}}`, `}`)
		var doc struct{ Endpoints []map[string]any }
		if err := json.Unmarshal(config.GateConfigJSONForCore([]byte(cfg), core), &doc); err != nil {
			t.Fatalf("%v: %s", err, cfg)
		}
		got := ""
		for _, n := range doc.Endpoints {
			value := ""
			if v, ok := n["handshake_detour_warmup"]; ok {
				b, _ := json.Marshal(v)
				value = string(b)
			}
			got += n["tag"].(string) + ":" + value + " "
		}
		if strings.TrimSpace(got) != want {
			t.Errorf("core %s: %s, want %s", core, got, want)
		}
	}
}

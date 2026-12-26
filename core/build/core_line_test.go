package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/config"
	"singbox-launcher/core/template"
)

// Конфиг собран под одно ядро, а исполняет его другое: ядро поставили руками,
// у службы своя копия, машину обновили после сборки. Каждое ядро получает свою
// форму, под какую бы версию конфиг ни собирался, в том числе под неизвестную.
//
// CORE_LINE_DUMP — каталог, куда пишутся те же конфиги для `sing-box check`.
func TestConfigFollowsTheCoreThatRunsIt(t *testing.T) {
	prev := CoreVersionForTarget
	defer func() { CoreVersionForTarget = prev }()
	const key = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	// Одноразовая пара, нигде не зарегистрирована.
	const ec = "MHcCAQEEICR0yfSQ/CqG6pIAIjmQYEBpi020XrBS5b2npw0Oyfl1oAoGCCqGSM49AwEHoUQDQgAECugL5Fbth4F9csoOFWRi1BNOxcT6CNs/bfuxOcyZc7YFBQBJEpH54Co7lZfmRrUo7bd8yLdMbSYR4Uxt4qcSyQ=="
	const ecPub = "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAECugL5Fbth4F9csoOFWRi1BNOxcT6CNs/bfuxOcyZc7YFBQBJEpH54Co7lZfmRrUo7bd8yLdMbSYR4Uxt4qcSyQ=="
	label := ""
	build := func(version string) []byte {
		CoreVersionForTarget = func(template.TargetSpec) string { return version }
		stack := TunStackOwn
		if TunStackIsGo(template.TargetSpec{}) {
			stack = TunStackGo
		}
		res, err := BuildConfig(BuildContext{
			Template: minimalTemplateData(t, `{
				"lx":{"wg":{"buffers":{"read_datagram_count":8},"connected_socket":true}},
				"outbounds":[{"type":"direct","tag":"direct-out"},{"type":"direct","tag":"bound","bind_interface":"en0"}],
				"endpoints":[],
				"inbounds":[{"type":"tun","tag":"tun-in","address":["172.19.0.1/30"],"stack":"`+stack+`"}],
				"route":{"final":"vpn","rule_set":[
					{"tag":"by-vpn","type":"remote","format":"binary","url":"https://example.com/a.srs","download_detour":"vpn"},
					{"tag":"by-direct","type":"remote","format":"binary","url":"https://example.com/b.srs","download_detour":"direct-out"},
					{"tag":"by-bound","type":"remote","format":"binary","url":"https://example.com/c.srs","download_detour":"bound"},
					{"tag":"by-default","type":"remote","format":"binary","url":"https://example.com/d.srs"}],
				"rules":[{"action":"sniff"},{"rule_set":["by-vpn","by-direct","by-bound","by-default"],"outbound":"vpn"}]}}`),
			Cache: &ParsedCache{
				Outbounds: []json.RawMessage{
					json.RawMessage(label + `{"type":"masque","tag":"warp","server":"162.159.198.2","server_port":443,"private_key":"` + ec + `","public_key":"` + ecPub + `","ip":"172.16.0.2/32","vhttp":"h3","tls":{"enabled":true}}`),
					json.RawMessage(`{"type":"selector","tag":"vpn","outbounds":["warp","wg"]}`),
				},
				Endpoints: []json.RawMessage{json.RawMessage(
					label + `{"type":"wireguard","tag":"wg","address":["10.0.0.2/32"],"private_key":"` + key + `","peers":[{"address":"198.51.100.1","port":51820,"public_key":"` + key + `","allowed_ips":["0.0.0.0/0","::/0"]}]}`)},
			},
		})
		if err != nil {
			t.Fatalf("core %q: %v", version, err)
		}
		return res.ConfigJSON
	}
	const old, now = "1.14.11-lx.61", "1.15.0-lx.1-rc.13"
	check := func(name string, cfg []byte, version string) {
		t.Helper()
		if dir := os.Getenv("CORE_LINE_DUMP"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+"@"+version+".json"), cfg, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var c struct {
			LX struct {
				WG map[string]json.RawMessage `json:"wg"`
			} `json:"lx"`
			Route struct {
				RuleSet []map[string]interface{} `json:"rule_set"`
			} `json:"route"`
		}
		if err := json.Unmarshal(cfg, &c); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		is15 := version == now
		text := string(cfg)
		if got := strings.Contains(text, `"masque-client"`); got != is15 || strings.Contains(text, `"masque"`) == is15 {
			t.Errorf("%s: WARP has the form of another core: %s", name, text)
		}
		if strings.Contains(text, `"go"`) && !is15 {
			t.Errorf("%s: core 1.14 gets the TUN stack go", name)
		}
		if got := strings.Contains(text, "allowed_ips"); got == is15 {
			t.Errorf("%s: allowed_ips present = %v", name, got)
		}
		if is15 {
			if _, has := c.LX.WG["buffers"]; has {
				t.Errorf("%s: lx.wg.buffers is written", name)
			}
			want := map[string]string{
				"by-vpn": `{"detour":"vpn"}`, "by-direct": `{"connect_timeout":"5s"}`,
				"by-bound": `{"detour":"bound"}`, "by-default": `{"detour":"vpn"}`,
			}
			for _, rs := range c.Route.RuleSet {
				tag, _ := rs["tag"].(string)
				enc, _ := json.Marshal(rs["http_client"])
				if string(enc) != want[tag] || rs["download_detour"] != nil {
					t.Errorf("%s: rule set %s: %v", name, tag, rs)
				}
			}
		}
	}
	for label, v := range map[string]string{"114": old, "115": now, "unknown": ""} {
		cfg := build(v)
		if v != "" {
			check("built-"+label, cfg, v)
		}
		for _, target := range []string{old, now} {
			sent, _ := config.ConfirmConfigForCore(cfg, target)
			check("machine-built-"+label, sent, target)
			check("service-built-"+label, config.GateConfigJSONForCore(cfg, target), target)
			if again, changed := config.ConfirmConfigForCore(sent, target); changed {
				t.Errorf("built %s, core %s: changed twice: %s", label, target, again)
			}
		}
		// Версию никто не назвал: форма, которую грузит старое ядро.
		sent, _ := config.ConfirmConfigForCore(cfg, "")
		check("silent-built-"+label, sent, old)
	}
	// config.json машины несёт подписи узлов: форма от них не зависит.
	for v := range map[string]bool{old: true, now: true} {
		label = ""
		plain := build(v)
		label = "// WARP // name\n"
		labelled := build(v)
		if strings.Count(string(labelled), "// WARP // name") != 2 {
			t.Errorf("core %s: the names of the nodes are lost:\n%s", v, labelled)
		}
		var a, b any
		if json.Unmarshal(plain, &a) != nil || json.Unmarshal(jsonc.ToJSON(labelled), &b) != nil || !reflect.DeepEqual(a, b) {
			t.Errorf("core %s: the names change the config:\n%s", v, labelled)
		}
	}
	label = ""
	if raw := build(""); !strings.Contains(string(raw), "read_datagram_count") {
		t.Error("unknown core: lx.wg.buffers is lost")
	}
}

// Сервер WARP с jump-сервером собран под 1.15, а исполняет конфиг ядро, которое
// такого ключа не знает, или неизвестно какое: конфиг загружается, сервер
// заблокирован под своим тегом и напрямую не идёт.
func TestHandshakeDetourOnAnotherCoreIsBlocked(t *testing.T) {
	const node = `{"type":"masque-client","tag":"warp","server":"162.159.198.2","server_port":443,"profile":"cloudflare","handshake_detour":"de"}`
	cfg := []byte(`{"outbounds":[{"type":"selector","tag":"vpn","outbounds":["warp","de"]},{"type":"trojan","tag":"de","server":"example-1.com","server_port":443,"password":"x"}],"endpoints":[` + node + `]}`)
	for v, blocked := range map[string]bool{"1.15.0-lx.1-rc.12": false, "1.15.0-lx.1-rc.10": false, "1.15.0-lx.1-rc.9": true, "1.14.11-lx.61": true, "": true, "unknown": true} {
		confirmed, _ := config.ConfirmConfigForCore(cfg, v)
		for path, out := range map[string][]byte{"machine": confirmed, "service": config.GateConfigJSONForCore(cfg, v)} {
			if dir := os.Getenv("CORE_LINE_DUMP"); dir != "" && blocked && v == "1.14.11-lx.61" {
				_ = os.WriteFile(filepath.Join(dir, "blocked-"+path+"@"+v+".json"), out, 0o600)
			}
			text := string(out)
			if strings.Contains(text, `{"tag":"warp","type":"block"}`) != blocked || strings.Contains(text, "handshake_detour") == blocked ||
				strings.Contains(text, "162.159.198.2") == blocked || !strings.Contains(text, `"outbounds":["warp","de"]`) {
				t.Errorf("%s, core %q: %s", path, v, text)
			}
		}
	}
}

package subscription

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/warp"
)

func urlEncode(s string) string { return url.QueryEscape(s) }

// Real P-256 keys (SEC1 DER private / PKIX DER public, base64) — test fixtures,
// not a live account.
const (
	masqueTestPriv = "MHcCAQEEIB5oxGzgOdLvTY2aAbRsyJslxnlvPpOzLR076h3cgsncoAoGCCqGSM49AwEHoUQDQgAEDQBTbtpEikpJDklVHdnMhgIR8YatYDJLUILDQWGdwBbqaLiKKiuawVQz6MIaHr0I/4mNM/TfUUnoENKv9qZEWw=="
	masqueTestPub  = "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEDQBTbtpEikpJDklVHdnMhgIR8YatYDJLUILDQWGdwBbqaLiKKiuawVQz6MIaHr0I/4mNM/TfUUnoENKv9qZEWw=="
)

func TestParseNode_Masque_Canonical(t *testing.T) {
	uri := "masque://" + masqueTestPriv + "@162.159.198.1:443?publickey=" + urlEncode(masqueTestPub) +
		"&address=172.16.0.2%2F32%2C2606%3A4700%3A110%3A8db9%3A%3A%2F128&profile=cloudflare&vhttp=h3" +
		"&sni=consumer-masque.cloudflareclient.com&mtu=1280&idle_timeout=5m#MASQUE-smoke"

	node, err := ParseNode(uri, nil)
	if err != nil || node == nil {
		t.Fatalf("ParseNode error: %v", err)
	}
	ob := node.Outbound
	assertEq(t, ob["type"], "masque")
	assertEq(t, ob["server"], "162.159.198.1")
	assertEq(t, ob["server_port"], 443)
	assertEq(t, ob["profile"], "cloudflare")
	assertEq(t, ob["vhttp"], "h3")
	assertEq(t, ob["private_key"], masqueTestPriv)
	assertEq(t, ob["public_key"], masqueTestPub)
	assertEq(t, ob["ip"], "172.16.0.2/32")
	assertEq(t, ob["ipv6"], "2606:4700:110:8db9::/128")
	if _, flat := ob["sni"]; flat {
		t.Error("flat sni must not survive: the core deprecated it (SPEC 062)")
	}
	tls, ok := ob["tls"].(map[string]interface{})
	if !ok {
		t.Fatalf("tls block missing: %v", ob["tls"])
	}
	assertEq(t, tls["server_name"], "consumer-masque.cloudflareclient.com")
	assertEq(t, ob["idle_timeout"], "5m")
}

func TestMasque_MissingKeysRejected(t *testing.T) {
	// no publickey
	if _, err := ParseNode("masque://"+masqueTestPriv+"@1.2.3.4:443?address=172.16.0.2%2F32#x", nil); err == nil {
		t.Fatal("expected error without publickey")
	}
	// no address
	if _, err := ParseNode("masque://"+masqueTestPriv+"@1.2.3.4:443?publickey="+urlEncode(masqueTestPub)+"#x", nil); err == nil {
		t.Fatal("expected error without address")
	}
}

func TestMasque_VHTTPDefaultAndValidation(t *testing.T) {
	base := "masque://" + masqueTestPriv + "@1.2.3.4:443?publickey=" + urlEncode(masqueTestPub) + "&address=172.16.0.2%2F32"
	// default h3
	n, _ := ParseNode(base+"#x", nil)
	assertEq(t, n.Outbound["vhttp"], "h3")
	// Мусорное значение уезжает КАК ЕСТЬ: приведение к h3 с кодом
	// masque_vhttp_invalid делает санитайзер по реестру (SPEC 131 W2d).
	// Итог проверяет корпус — uri/masque/vhttp_invalid_forced_h3.
	n2, _ := ParseNode(base+"&vhttp=tcp#x", nil)
	assertEq(t, n2.Outbound["vhttp"], "tcp")
	// h2 honored
	n3, _ := ParseNode(base+"&vhttp=h2#x", nil)
	assertEq(t, n3.Outbound["vhttp"], "h2")
	// auto — ядро с lx.27 (h3 с откатом на h2): не деградируется
	n4, _ := ParseNode(base+"&vhttp=auto#x", nil)
	assertEq(t, n4.Outbound["vhttp"], "auto")
	if len(n4.Warnings) != 0 {
		t.Errorf("vhttp=auto must not warn, got %v", n4.Warnings)
	}
}

// Legacy-алиасы ?network= / ?server_name= больше не читаются (0.8.0, D-078):
// игнорируются как любой неизвестный query-параметр. Фикстура корпуса —
// masque/legacy_params_ignored.
func TestMasque_LegacyParamsIgnored(t *testing.T) {
	base := "masque://" + masqueTestPriv + "@1.2.3.4:443?publickey=" + urlEncode(masqueTestPub) + "&address=172.16.0.2%2F32"
	n, _ := ParseNode(base+"&network=h2&server_name=legacy.example#x", nil)
	assertEq(t, n.Outbound["vhttp"], "h3") // network=h2 игнорируется → parse-дефолт
	if _, flat := n.Outbound["network"]; flat {
		t.Error("ignored network must not be carried through")
	}
	if _, has := n.Outbound["tls"]; has {
		t.Errorf("server_name= must be ignored, got tls block: %v", n.Outbound["tls"])
	}
}

func TestMasque_ShareURIRoundTrip(t *testing.T) {
	uri := "masque://" + masqueTestPriv + "@162.159.198.1:443?publickey=" + urlEncode(masqueTestPub) +
		"&address=172.16.0.2%2F32%2C2606%3A4700%3A110%3A8db9%3A%3A%2F128&vhttp=h3&sni=x.example#node"
	node, err := ParseNode(uri, nil)
	if err != nil || node == nil {
		t.Fatalf("parse: %v", err)
	}
	share, err := ShareURIFromOutbound(node.Outbound)
	if err != nil {
		t.Fatalf("share: %v", err)
	}
	if !strings.HasPrefix(share, "masque://") {
		t.Fatalf("bad share scheme: %s", share)
	}
	node2, err := ParseNode(share, nil)
	if err != nil || node2 == nil {
		t.Fatalf("reparse %q: %v", share, err)
	}
	for _, k := range []string{"type", "server", "server_port", "private_key", "public_key", "ip", "ipv6", "vhttp"} {
		if node.Outbound[k] != node2.Outbound[k] {
			t.Errorf("round-trip %s: %v != %v", k, node.Outbound[k], node2.Outbound[k])
		}
	}
	tls1, _ := node.Outbound["tls"].(map[string]interface{})
	tls2, _ := node2.Outbound["tls"].(map[string]interface{})
	if tls1 == nil || tls2 == nil || tls1["server_name"] != tls2["server_name"] {
		t.Errorf("round-trip tls.server_name: %v != %v", tls1, tls2)
	}
}

// СНЯТО (SPEC 142 волна 2, контракт 1.1.57):
// TestSanitizeSingboxOutboundMap_MasqueLegacyStripped / _MasqueCanonicalSurvives.
// Плоские network/sni/skip_cert_verify у masque снимает реестр (body.skipped →
// общий unknown_key) на всех входах, а не рукописная копия на импорте
// sing-box; проверяет кейс корпуса body/singbox/masque_legacy_flat_keys (там
// же канонические vhttp и tls.server_name остаются нетронутыми).

// СНЯТО (контракт 1.1.4): TestSanitizeSingboxOutboundMap_MasqueStripsUTLS.
// masque идёт поверх QUIC, и utls/reality на нём снимает теперь реестр
// (tls.json forbidden_for + forbidden_codes → tls_not_applicable_quic), а не
// частная ветка санитайзера импорта. Правило проверяется на выходе конвейера
// корпусом, а не копией посылки в юните.

// Метка узла НИКОГДА не берётся из userinfo: там лежат учётные данные
// (vless/tuic — UUID, wireguard/masque — приватный ключ, ss/trojan — пароль).
// Прежде URI без `#fragment` получал в Label собственный секрет, а имя узла
// едет в UI, логи и бэкап. Ожидание: Label пуст, Tag — scheme-server-port.
func TestNodeLabel_NeverFromUserinfo(t *testing.T) {
	cases := map[string]string{
		"vless uuid":     "vless://11111111-1111-1111-1111-111111111111@example-1.com:443?security=tls",
		"tuic uuid":      "tuic://u:p@example-1.com:443",
		"trojan pass":    "trojan://secretpass@example-1.com:443",
		"masque privkey": "masque://" + masqueTestPriv + "@192.0.2.44:443?publickey=" + urlEncode(masqueTestPub) + "&address=172.16.0.2%2F32",
	}
	for name, uri := range cases {
		t.Run(name, func(t *testing.T) {
			node, err := ParseNode(uri, nil)
			if err != nil || node == nil {
				t.Fatalf("parse: %v", err)
			}
			if node.Label != "" {
				t.Errorf("Label = %q — учётные данные утекли в имя узла", node.Label)
			}
			if strings.Contains(node.Tag, "11111111") || strings.Contains(node.Tag, "secretpass") ||
				strings.Contains(node.Tag, masqueTestPriv) {
				t.Errorf("Tag = %q — учётные данные утекли в тег", node.Tag)
			}
		})
	}
}

// Contract 1.1.247 (owner's call 22.12.2026): a new WARP MASQUE node gets
// mtu 1300, while a saved node keeps the mtu written in its link and a link
// without mtu still reads as 1280 — the parse default did not move, so no
// stored node is rewritten and a re-parse of the same link gives the same node.
func TestMasque_WarpMTU_NewNode1300_SavedNodeKeeps1280(t *testing.T) {
	acc := &warp.MasqueAccount{
		PrivateKeyDER: masqueTestPriv,
		ServerPubDER:  masqueTestPub,
		ClientV4:      "172.16.0.2/32",
		ClientV6:      "2606:4700:110:8db9::/128",
		Server:        "162.159.198.1",
		Port:          443,
	}
	fresh, err := acc.ToMasqueURI()
	if err != nil {
		t.Fatalf("ToMasqueURI: %v", err)
	}
	if !strings.Contains(fresh, "mtu=1300") {
		t.Fatalf("new WARP MASQUE link must carry mtu=1300: %s", fresh)
	}
	node, err := ParseNode(fresh, nil)
	if err != nil || node == nil {
		t.Fatalf("ParseNode(new): %v", err)
	}
	assertEq(t, node.Outbound["mtu"], 1300)

	// The link a node saved before the change: the generator wrote mtu=1280.
	saved := strings.Replace(fresh, "mtu=1300", "mtu=1280", 1)
	a, err := ParseNode(saved, nil)
	if err != nil || a == nil {
		t.Fatalf("ParseNode(saved): %v", err)
	}
	b, _ := ParseNode(saved, nil)
	assertEq(t, a.Outbound["mtu"], 1280)
	if !reflect.DeepEqual(a.Outbound, b.Outbound) || a.Tag != b.Tag {
		t.Fatalf("re-parse of the same saved link differs:\n%v\n%v", a.Outbound, b.Outbound)
	}

	// A subscription / pasted link without mtu: still 1280.
	bare := strings.Replace(fresh, "&mtu=1300", "", 1)
	if strings.Contains(bare, "mtu=") {
		t.Fatalf("mtu not removed: %s", bare)
	}
	c, err := ParseNode(bare, nil)
	if err != nil || c == nil {
		t.Fatalf("ParseNode(bare): %v", err)
	}
	assertEq(t, c.Outbound["mtu"], 1280)
}

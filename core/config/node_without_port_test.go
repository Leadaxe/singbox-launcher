package config

import (
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/subscription"
)

// Узел без порта показывается без «:0»: у openconnect порт живёт внутри
// server, у tailscale адреса нет вовсе. В теге {$port} у него по-прежнему 0:
// тег — ключ узла, и обе машины тегов обязаны давать его одинаковым.
func TestNodeWithoutPortAddress(t *testing.T) {
	for _, c := range []struct {
		name string
		body map[string]interface{}
		text string
		tag  string
	}{
		{"openconnect", map[string]interface{}{"type": "openconnect", "server": "vpn.example.com"}, "vpn.example.com", "vpn.example.com|0"},
		{"openconnect с портом в адресе", map[string]interface{}{"type": "openconnect", "server": "vpn.example.com:8443"}, "vpn.example.com:8443", "vpn.example.com:8443|0"},
		{"tailscale", map[string]interface{}{"type": "tailscale"}, "", "|0"},
		{"vless", map[string]interface{}{"type": "vless", "server": "a.example.com", "server_port": float64(443)}, "a.example.com:443", "a.example.com|443"},
	} {
		server, port := configtypes.BodyAddress(c.body)
		if got := configtypes.AddressText(server, port); got != c.text {
			t.Errorf("%s: адрес %q, ждали %q", c.name, got, c.text)
		}
		node := &ParsedNode{Server: server, Port: port}
		if got := replaceCanonicalTagVariables("{$server}|{$port}", node, 1); got != c.tag {
			t.Errorf("%s: переменные %q, ждали %q", c.name, got, c.tag)
		}
		if got := subscription.ApplyLegacyTagMachine(node, "", "", "{$server}|{$port}", 1, map[string]int{}); got != c.tag {
			t.Errorf("%s: переменные старой машины %q, ждали %q", c.name, got, c.tag)
		}
	}
}

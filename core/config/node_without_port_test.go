package config

import (
	"testing"

	"singbox-launcher/core/config/configtypes"
)

// Узел без порта не показывает «:0» и не вносит 0 в тег: у openconnect порт
// живёт внутри server, у tailscale адреса нет вовсе.
func TestNodeWithoutPortAddress(t *testing.T) {
	for _, c := range []struct {
		name string
		body map[string]interface{}
		text string
		tag  string
	}{
		{"openconnect", map[string]interface{}{"type": "openconnect", "server": "vpn.example.com"}, "vpn.example.com", "vpn.example.com|"},
		{"openconnect с портом в адресе", map[string]interface{}{"type": "openconnect", "server": "vpn.example.com:8443"}, "vpn.example.com:8443", "vpn.example.com:8443|"},
		{"tailscale", map[string]interface{}{"type": "tailscale"}, "", "|"},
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
	}
}

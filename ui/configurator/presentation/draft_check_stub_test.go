package presentation

import (
	"encoding/json"
	"testing"
)

// Конфиг машины на ядре 1.15 проверяет своё ядро 1.14: узел с ключом, которого оно
// не знает, в проверочной копии заменён заглушкой с тем же тегом, остальные на
// месте. Иначе отказ 1.14 выключил бы рабочий узел машины.
func TestRemoteCheckSkipsNodesOfNewerCore(t *testing.T) {
	const warp = `"server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","address":["172.16.0.2/32"],"profile":"cloudflare","version":3,"disable_version_fallback":true`
	cfg := []byte(`{"outbounds":[{"type":"direct","tag":"direct-out"},{"type":"trojan","tag":"de","server":"example-1.com","server_port":443,"password":"p"},
		{"type":"selector","tag":"vpn","outbounds":["warp","plain","de"]}],
		"endpoints":[{"type":"masque-client","tag":"warp","handshake_detour":"de",` + warp + `},{"type":"masque-client","tag":"plain",` + warp + `}],
		"route":{"final":"vpn"}}`)
	types := func(local string) map[string]string {
		var out struct{ Outbounds, Endpoints []map[string]interface{} }
		if err := json.Unmarshal(remoteConfigForLocalCheck(true, "", "", local)(cfg), &out); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, e := range append(out.Outbounds, out.Endpoints...) {
			got[e["tag"].(string)], _ = e["type"].(string)
			if e["handshake_detour"] != nil && local != "1.15.0-lx.1-rc.10" {
				t.Errorf("core %q gets the key: %v", local, e)
			}
		}
		return got
	}
	for local, want := range map[string][2]string{
		"1.14.10-lx.60": {"socks", "masque"}, "": {"socks", "masque"},
		"1.15.0-lx.1-rc.9": {"socks", "masque-client"}, "1.15.0-lx.1-rc.10": {"masque-client", "masque-client"},
	} {
		if got := types(local); got["warp"] != want[0] || got["plain"] != want[1] || got["de"] != "trojan" || got["vpn"] != "selector" {
			t.Errorf("core %q: %v", local, got)
		}
	}
}

package core

import (
	"encoding/json"
	"testing"
)

// TestTailscaleInnerDialers — серверы внутри derp_dialer и wireguard_dialer: цели нет
// в конфиге — ключ снят, иначе ядро не запустится; ядру 1.14 и неизвестному эти ключи
// не пишутся и с direct_via_detour.
func TestTailscaleInnerDialers(t *testing.T) {
	const sources = `[
		{"kind":"server","tag":"lost","enabled":true,"body":{"type":"tailscale","hostname":"a","derp_region":4,
			"derp_dialer":{"detour":"gone"},"wireguard_dialer":{"detour":"gone","connect_timeout":"5s"}}},
		{"kind":"server","tag":"own","enabled":true,"body":{"type":"tailscale","hostname":"b","wireguard_dialer":{"detour":"de"}}},
		{"kind":"server","tag":"flag","enabled":true,"direct_via_detour":true,"detour":{"tag":"de"},"body":{"type":"tailscale","hostname":"c"}},
		{"kind":"server","tag":"de","enabled":true,"body":{"type":"trojan","server":"example-1.com","server_port":443,"password":"p"}}]`
	td := nodeBuildTemplate(t)
	_, nodes, _ := buildNodesForCore(t, td, "1.15.0-lx.1-rc.18", json.RawMessage(sources), nil)
	inner := func(tag, key string) interface{} {
		if nodes[tag] == nil {
			t.Fatalf("%s is not in the config", tag)
		}
		d, _ := nodes[tag][key].(map[string]interface{})
		return d["detour"]
	}
	if nodes["lost"]["derp_dialer"] != nil || inner("lost", "wireguard_dialer") != nil || nodes["lost"]["wireguard_dialer"] == nil {
		t.Errorf("lost: %v", nodes["lost"])
	}
	if inner("own", "wireguard_dialer") != "de" || inner("flag", "wireguard_dialer") != "de" {
		t.Errorf("own %v, flag %v", nodes["own"], nodes["flag"])
	}
	for _, core := range []string{"1.14.12-lx.65", "1.15.0-lx.1-rc.11", ""} {
		_, nodes, _ = buildNodesForCore(t, td, core, json.RawMessage(sources), nil)
		for _, tag := range []string{"own", "flag"} {
			if nodes[tag] == nil || nodes[tag]["wireguard_dialer"] != nil {
				t.Errorf("core %q, %s: %v", core, tag, nodes[tag])
			}
		}
	}
}

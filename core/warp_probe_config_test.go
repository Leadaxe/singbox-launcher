package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// Проба пишет узел WARP в той форме, которую знает ядро лаунчера.
func TestBuildWARPProbeConfigCoreForm(t *testing.T) {
	const uri = "masque://cHJpdmF0ZS1rZXk%3D@162.159.198.2:443?publickey=cHVibGljLWtleQ%3D%3D&address=172.16.0.2%2F32&vhttp=h3#w"
	for version, want := range map[string]string{
		"1.14.10-lx.59": "outbounds", "": "outbounds", "1.15.0-lx.1-rc.9": "endpoints",
	} {
		raw, err := BuildWARPProbeConfig(uri, "probe", 1, "s", version)
		if err != nil {
			t.Fatalf("core %q: %v", version, err)
		}
		var cfg map[string][]map[string]interface{}
		var all map[string]json.RawMessage
		_ = json.Unmarshal(raw, &all)
		cfg = map[string][]map[string]interface{}{}
		for _, k := range []string{"outbounds", "endpoints"} {
			var list []map[string]interface{}
			_ = json.Unmarshal(all[k], &list)
			cfg[k] = list
		}
		if len(cfg[want]) == 0 || cfg[want][0]["tag"] != "probe" {
			t.Fatalf("core %q: no node in %s: %s", version, want, raw)
		}
		if isNew := strings.Contains(string(raw), "masque-client"); isNew != (want == "endpoints") || (cfg[want][0]["on_demand"] == true) != isNew {
			t.Errorf("core %q: %s", version, raw)
		}
		if led := strings.Contains(string(all["route"]), `"final": "probe"`); led != (want == "endpoints") {
			t.Errorf("core %q: the routing leads to the node: %v", version, led)
		}
	}
}

package nodeflow

import (
	"encoding/json"
	"testing"
)

// Узел вписан сразу в форме ядра 1.15 (контракт 1.1.278).
func masqueClientBody(extra map[string]interface{}) map[string]interface{} {
	body := map[string]interface{}{
		"type": "masque-client", "tag": "w", "server": "162.159.198.2", "server_port": 443.0,
		"profile": "cloudflare", "private_key": "cHJpdmF0ZS1rZXk=", "public_key": "cHVibGljLWtleQ==",
		"address": []interface{}{"172.16.0.2/32"},
	}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func TestMasqueClientCoreGate(t *testing.T) {
	for version, fits := range map[string]bool{
		"1.15.0-lx.1-rc.14": true, "1.15.0-lx.1-rc.6": true, "1.15.0-lx.1-rc.5": false,
		"1.14.11-lx.61": false, "": false,
	} {
		r := NodeCoreRefusal("masque-client", masqueClientBody(nil), CoreInfo{Version: version})
		if fits != (r == nil) {
			t.Errorf("core %q: %+v", version, r)
		}
		if r != nil && r.Code != "masque_core_unsupported" {
			t.Errorf("core %q: code %s", version, r.Code)
		}
	}
}

// Конфиг собран, а ядро сменили на старое: узел с ключом, которого в старой форме
// нет, блокируется — его тип не дал бы загрузить весь конфиг.
func TestMasqueClientReadyConfigOldCore(t *testing.T) {
	for _, version := range []string{"1.14.11-lx.61", ""} {
		raw, _ := json.Marshal([]interface{}{masqueClientBody(map[string]interface{}{"path": "/own", "udp_timeout": "5m"})})
		root := map[string]json.RawMessage{"endpoints": raw, "outbounds": json.RawMessage(`[{"type":"direct","tag":"d"}]`)}
		if got := BlockUnsupported(root, version); len(got) != 1 || got[0].Tag != "w" {
			t.Fatalf("core %q: %+v", version, got)
		}
		if s := string(root["outbounds"]); s != `[{"type":"direct","tag":"d"},{"tag":"w","type":"block"}]` {
			t.Errorf("core %q: %s", version, s)
		}
	}
	raw, _ := json.Marshal([]interface{}{masqueClientBody(map[string]interface{}{"path": "/own"})})
	root := map[string]json.RawMessage{"endpoints": raw}
	if got := BlockUnsupported(root, "1.15.0-lx.1-rc.14"); len(got) != 0 {
		t.Errorf("new core: %+v", got)
	}
}

package nodeflow

import (
	"encoding/json"
	"testing"
)

// SPEC 195: конфиг с режимами ядра lx.40 для машины на ядре старше lx.40
// пишется прежними именами; lx.40 и неизвестная версия — байт-в-байт.
func TestDowngradeGroupModesForCore(t *testing.T) {
	in := []json.RawMessage{
		json.RawMessage(`{"tag":"hold","type":"urltest","mode":"fastest","tolerance":false}`),
		json.RawMessage(`{"tag":"fast","type":"urltest","mode":"fastest","tolerance":50}`),
		json.RawMessage(`{"tag":"pool","type":"urltest","mode":"balancer","balancer":{"pool":3}}`),
		json.RawMessage(`{"tag":"order","type":"urltest","mode":"failover"}`),
		json.RawMessage(`{"tag":"plain","type":"urltest"}`),
		json.RawMessage(`{"tag":"sel","type":"selector","mode":"fastest"}`),
	}
	for _, v := range []string{"", "1.14.4-lx.40", "1.14.4-lx.40-rc.1", "1.14.5-lx.1"} {
		if out, done := DowngradeGroupModesRaw(in, v); out != nil || done != nil {
			t.Fatalf("core %q: want no changes, got %v %v", v, out, done)
		}
	}

	out, done := DowngradeGroupModesRaw(in, "1.14.4-lx.39")
	if out == nil || len(done) != 4 {
		t.Fatalf("lx.39: want 4 groups touched, got %d (%v)", len(done), done)
	}
	want := map[string]string{
		"hold":  `{"mode":"failover","tag":"hold","type":"urltest"}`,
		"fast":  `{"tag":"fast","tolerance":50,"type":"urltest"}`,
		"pool":  `{"balancer":{"pool":3},"mode":"round_robin","tag":"pool","type":"urltest"}`,
		"order": `{"tag":"order","type":"urltest","mode":"failover"}`,
		"plain": `{"tag":"plain","type":"urltest"}`,
		"sel":   `{"tag":"sel","type":"selector","mode":"fastest"}`,
	}
	for _, raw := range out {
		var ob map[string]interface{}
		if err := json.Unmarshal(raw, &ob); err != nil {
			t.Fatal(err)
		}
		tag, _ := ob["tag"].(string)
		if string(raw) != want[tag] {
			t.Errorf("%s: got %s, want %s", tag, raw, want[tag])
		}
	}
	for _, d := range done {
		if d.Lossy != (d.Tag == "order") {
			t.Errorf("%s: lossy=%v", d.Tag, d.Lossy)
		}
	}
}

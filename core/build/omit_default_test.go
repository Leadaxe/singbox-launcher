package build

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/template"
)

// Конфиг без `allowed_ips` у ядра, которое его не примет: ключ возвращается на
// каждом пути отправки, в ссылке узла он тоже есть.
func TestOmittedDefaultComesBack(t *testing.T) {
	prev := CoreVersionForTarget
	defer func() { CoreVersionForTarget = prev }()
	CoreVersionForTarget = func(template.TargetSpec) string { return "1.15.0-lx.1-rc.12" }
	const key = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	res, err := BuildConfig(BuildContext{
		Template: minimalTemplateData(t, `{"outbounds":[{"type":"direct","tag":"direct-out"}],"endpoints":[],"route":{"final":"direct-out"}}`),
		Cache: &ParsedCache{Endpoints: []json.RawMessage{json.RawMessage(
			`{"type":"wireguard","tag":"wg","address":["10.0.0.2/32"],"private_key":"` + key + `","peers":[{"address":"198.51.100.1","port":51820,"public_key":"` + key + `","allowed_ips":["0.0.0.0/0","::/0"]}]}`)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	full := res.ConfigJSON
	if !strings.Contains(string(full), `"wg"`) || strings.Contains(string(full), "allowed_ips") {
		t.Fatalf("rc.12: %s", full)
	}
	if !config.NeedsCoreConfirm(full) {
		t.Error("the machine is not asked for its core version")
	}
	for _, v := range []string{"1.14.11-lx.61", "1.15.0-lx.1-rc.11", ""} {
		back, changed := config.ConfirmConfigForCore(full, v)
		if !changed || !strings.Contains(string(back), `"allowed_ips":["0.0.0.0/0","::/0"]`) {
			t.Errorf("sent to core %q: %v %s", v, changed, back)
		}
		if out := string(config.GateConfigJSONForCore(full, v)); !strings.Contains(out, "allowed_ips") {
			t.Errorf("service on core %q: %s", v, out)
		}
	}
	if _, changed := config.ConfirmConfigForCore(full, "1.15.0-lx.1-rc.12"); changed {
		t.Error("rc.12 gets a changed config")
	}
	var root struct {
		Endpoints []map[string]interface{} `json:"endpoints"`
	}
	if err := json.Unmarshal(full, &root); err != nil {
		t.Fatal(err)
	}
	link, err := subscription.ShareURIFromOutbound(root.Endpoints[0])
	if err != nil || !strings.Contains(strings.ToLower(link), "allowed") {
		t.Errorf("link %q: %v", link, err)
	}
	if _, has := root.Endpoints[0]["peers"].([]interface{})[0].(map[string]interface{})["allowed_ips"]; has {
		t.Error("the link changed the node it was made from")
	}
}

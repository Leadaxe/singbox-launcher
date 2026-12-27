package tabs

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Форма узла VLESS с REALITY: запись меняет тело, прочие поля целы, исходник
// своего узла — записанное тело; негодное тело узла не трогает, причина названа.
func TestNodeFormWrite(t *testing.T) {
	const link = "vless://x@a.example:443"
	raw := func() map[string]interface{} {
		return map[string]interface{}{
			"type": "vless", "server": "a.example", "server_port": float64(443),
			"uuid": "11111111-2222-4333-8444-555555555555", "flow": "xtls-rprx-vision",
			"tls": map[string]interface{}{
				"enabled": true, "server_name": "www.example.com",
				"utls":    map[string]interface{}{"enabled": true, "fingerprint": "chrome"},
				"reality": map[string]interface{}{"enabled": true, "public_key": "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0", "short_id": "ab"},
			},
		}
	}
	text, err := json.Marshal(raw())
	if err != nil {
		t.Fatal(err)
	}
	node := &wizardmodels.Node{Kind: wizardmodels.SourceKindServer, Tag: "v", Body: text,
		Origin: &wizardmodels.Origin{Kind: wizardmodels.OriginKindURI, Raw: link}}
	edited := raw()
	edited["server"] = "b.example"
	if err := writeNodeFormBody(node, "vless", edited); err != nil {
		t.Fatal(err)
	}
	if want, _ := json.Marshal(edited); !sameJSONValue(node.Body, want) {
		t.Errorf("тело %s, ожидали %s", node.Body, want)
	}
	if node.Origin.Raw != link {
		t.Errorf("форма сама сменила ссылку: %+v", node.Origin)
	}
	sourceAfterFormWrite(node, text, true)
	if node.Origin.Kind != wizardmodels.OriginKindSingbox || node.Origin.Raw != string(node.Body) {
		t.Errorf("исходник %+v, ожидали тело", node.Origin)
	}

	model, err := wizardbusiness.NewNodeFormModel("vless", nil, wizardbusiness.NodeFormOptions{})
	if err != nil {
		t.Fatal(err)
	}
	title := func(code string) string {
		got, _, ok := registry.MustGet().WarningText(code, locale.GetLang(), nil)
		if !ok {
			t.Fatalf("реестр не знает %s", code)
		}
		return got
	}
	if err := model.Verdict(edited); err != nil {
		t.Errorf("годное тело: %v", err)
	}
	for name, tc := range map[string]struct {
		spoil func(map[string]interface{})
		want  string
	}{
		"key": {func(b map[string]interface{}) {
			b["tls"].(map[string]interface{})["reality"].(map[string]interface{})["public_key"] = "zz"
		}, title("reality_pbk_invalid")},
		"server": {func(b map[string]interface{}) { delete(b, "server") }, "Required: "},
	} {
		bad := raw()
		tc.spoil(bad)
		if err := model.Verdict(bad); err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("%s: %v, ожидали %q", name, err, tc.want)
		}
	}
	before := string(node.Body)
	noID := raw()
	delete(noID, "uuid")
	if err := writeNodeFormBody(node, "vless", noID); err == nil || string(node.Body) != before {
		t.Errorf("тело без uuid: %v, записано %s", err, node.Body)
	}
}

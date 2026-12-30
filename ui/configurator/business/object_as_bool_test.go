package business

import (
	"testing"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
)

// TestObjectAsBoolInForm — an object written as one `true`: no false code, the form
// shows it on and switches it off (contract 1.1.303).
func TestObjectAsBoolInForm(t *testing.T) {
	if w := nodeflow.Sanitize("tailscale", map[string]interface{}{"type": "tailscale", "ssh_server": true}).Warnings; len(w) > 0 {
		t.Errorf("%+v", w)
	}
	body := map[string]interface{}{"type": "socks", "server": "s.example", "server_port": 1080, "udp_over_tcp": true}
	m, err := NewNodeFormModel("socks", registry.MustGet(), NodeFormOptions{})
	if err != nil {
		t.Fatal(err)
	}
	const path = "udp_over_tcp.enabled"
	key := ""
	for _, f := range m.Fields {
		if f.Path == path {
			key = f.Key
		}
	}
	values := m.FormFromBody(body)
	if key == "" || values.Fields[key] != "true" {
		t.Fatalf("the form shows %q", values.Fields[key])
	}
	values.Fields[key] = ""
	out, err := m.BodyFromForm(body, values)
	if err != nil || out["udp_over_tcp"] != nil {
		t.Errorf("switched off: %v, %v", out["udp_over_tcp"], err)
	}
	if body["udp_over_tcp"] != true {
		t.Error("the body of the server itself was changed")
	}
}

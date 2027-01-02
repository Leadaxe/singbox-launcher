package tabs

import (
	"encoding/json"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// TestSaveWaitsForWrongField — a wrong value typed into the window of a server is not
// lost on Save: the window stays open and the model keeps the old server; with the value
// corrected, Save writes it and closes the window.
func TestSaveWaitsForWrongField(t *testing.T) {
	prev := networkHasIPv6
	networkHasIPv6 = func() bool { return true }
	defer func() { networkHasIPv6 = prev }()
	const masque = `{"type":"masque","ip":"172.16.0.2/32","mtu":1280,"profile":"cloudflare","server":"162.159.198.2","server_port":443,"tls":{"server_name":"2gis.com"},"private_key":"MHcCAQEEIA==","public_key":"MFkwEwYHKo=="}`
	const wg = `{"type":"wireguard","address":["172.16.0.2/32"],"mtu":1280,"jc":4,"jmin":40,"jmax":70,"ip":"quic","id":"www.microsoft.com","ib":"chrome","private_key":"cHJpdmF0ZS1rZXktcHJpdmF0ZS1rZXktcHJpdmF0ZS0=","peers":[{"address":"162.159.192.1","port":2408,"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=","allowed_ips":["0.0.0.0/0","::/0"]}]}`
	const trojan = `{"type":"trojan","server":"example-1.com","server_port":8443,"password":"x"}`
	for _, c := range []struct{ name, body, was, wrong, right string }{
		{"address", masque, "162.159.198.2", "not an address!", "162.159.199.2"},
		{"port", masque, "443", "70000", "8443"},
		{"site name", masque, "2gis.com", "not a name!", "example-2.com"},
		{"masquerade domain", wg, "www.microsoft.com", "not a domain!", "example-3.com"},
		{"port of another server", trojan, "8443", "70000", "9443"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, p, w := openServerWindow(t, c.body)
			var field *widget.Entry
			var save *widget.Button
			walkObjects(w.Canvas().Content(), func(o fyne.CanvasObject) {
				switch v := o.(type) {
				case *widget.Entry:
					if v.Text == c.was && field == nil {
						field = v
					}
				case *widget.Button:
					if v.Text == "Save" {
						save = v
					}
				}
			})
			if field == nil || save == nil {
				t.Fatalf("no field %v or no Save %v", field, save)
			}
			field.SetText(c.wrong)
			save.OnTapped()
			if p.OpenViewWindow() != w || w.Canvas().Overlays().Top() == nil {
				t.Fatal("the window closed without the wrong value, or said nothing")
			}
			if string(m.Sources[0].Body) != c.body {
				t.Errorf("the server changed: %s", m.Sources[0].Body)
			}
			w.Canvas().Overlays().Remove(w.Canvas().Overlays().Top())
			field.SetText(c.right)
			save.OnTapped()
			if p.OpenViewWindow() == w {
				t.Error("the corrected value is not saved")
			}
			if at, ok := config.WarpServerOf(m.Sources[0].Body); c.name == "address" && (!ok || at.Host != c.right) {
				t.Errorf("saved: %s", m.Sources[0].Body)
			}
		})
	}
}

// TestSaveOfUntouchedServer — what the forms would refuse, but nobody typed now, does not
// stop Save: a person changes the name alone, and the rest of the server stays as it was.
func TestSaveOfUntouchedServer(t *testing.T) {
	const key = `"private_key":"cHJpdmF0ZS1rZXktcHJpdmF0ZS1rZXktcHJpdmF0ZS0="`
	const peer = `"peers":[{"address":"162.159.192.1","port":2408,"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=","allowed_ips":["0.0.0.0/0"]}]`
	for name, body := range map[string]string{
		"quic without a domain": `{"type":"wireguard","address":["172.16.0.2/32"],"jc":4,"jmin":40,"jmax":70,"ip":"quic",` + key + `,` + peer + `}`,
		"domain is not a name":  `{"type":"wireguard","address":["172.16.0.2/32"],"jc":4,"jmin":70,"jmax":40,"ip":"quic","id":"not a name!","ib":"none",` + key + `,` + peer + `}`,
		"site is not a name":    `{"type":"masque","ip":"172.16.0.2/32","profile":"cloudflare","server":"162.159.198.2","server_port":443,"tls":{"server_name":"not a name!"},"private_key":"MHcCAQEEIA==","public_key":"MFkwEwYHKo=="}`,
		"no keys":               `{"type":"masque","profile":"cloudflare","server":"162.159.198.2","server_port":443}`,
		"no port and password":  `{"type":"trojan","server":"example-1.com"}`,
		"wrong address":         `{"type":"trojan","server":"not an address!","server_port":70000,"password":"x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			m, p, w := openServerWindow(t, body)
			var tag *widget.Entry
			var save *widget.Button
			walkObjects(w.Canvas().Content(), func(o fyne.CanvasObject) {
				if e, ok := o.(*widget.Entry); ok && e.Text == "S" && tag == nil {
					tag = e
				}
				if b, ok := o.(*widget.Button); ok && b.Text == "Save" {
					save = b
				}
			})
			if tag == nil || save == nil {
				t.Fatalf("no name %v or no Save %v", tag, save)
			}
			tag.SetText("renamed")
			save.OnTapped()
			if p.OpenViewWindow() == w || m.Sources[0].Tag != "renamed" || string(m.Sources[0].Body) != body {
				t.Errorf("open %v, %q: %s", p.OpenViewWindow() == w, m.Sources[0].Tag, m.Sources[0].Body)
			}
		})
	}
}

// openServerWindow opens the window of a server with the given body.
func openServerWindow(t *testing.T, body string) (*wizardmodels.WizardModel, *wizardpresentation.WizardPresenter, fyne.Window) {
	t.Helper()
	test.NewTempApp(t)
	m := wizardmodels.NewWizardModel()
	n := wizardmodels.Source{ID: "S"}
	n.Kind, n.Tag, n.Enabled, n.Body = wizardmodels.SourceKindServer, "S", true, json.RawMessage(body)
	m.Sources = []wizardmodels.Source{n}
	main := test.NewTempWindow(t, widget.NewLabel(""))
	gs := &wizardpresentation.GUIState{Window: main}
	p := wizardpresentation.NewWizardPresenter(m, gs, nil)
	showSourceEditWindow(p, gs, main, 0, "S")
	return m, p, p.OpenViewWindow()
}

// walkObjects calls fn for every visible object, tabs that are not open included.
func walkObjects(o fyne.CanvasObject, fn func(fyne.CanvasObject)) {
	if o == nil || !o.Visible() {
		return
	}
	fn(o)
	switch v := o.(type) {
	case *fyne.Container:
		for _, c := range v.Objects {
			walkObjects(c, fn)
		}
	case *container.Scroll:
		walkObjects(v.Content, fn)
	case *container.AppTabs:
		for _, item := range v.Items {
			walkObjects(item.Content, fn)
		}
	case fyne.Widget:
		for _, c := range test.WidgetRenderer(v).Objects() {
			walkObjects(c, fn)
		}
	}
}

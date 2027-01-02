package tabs

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// The row Mode under the warm-up: seen with a jump server, writes and clears the key,
// grey on a core that does not know it. LAUNCHER_SHOTS — a folder for the pictures.
func TestHandshakeModeRow(t *testing.T) {
	prev := build.CoreVersionForTarget
	defer func() { build.CoreVersionForTarget = prev }()
	core := "1.15.0-lx.1-rc.19"
	build.CoreVersionForTarget = func(template.TargetSpec) string { return core }
	locale.LoadExternalLocales(filepath.Join("..", "..", "..", "bin", "locale"))
	defer locale.SetLang("en")

	const warp = `{"type":"masque","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32"}`
	src := func(id, tag, body string) corestate.Source {
		return corestate.Source{ID: id, Node: corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(body)}}
	}
	model := &wizardmodels.WizardModel{
		Sources:         []corestate.Source{src("W", "WARP", warp), src("D", "Amsterdam", `{"type":"trojan","server":"example-1.com","server_port":443,"password":"x"}`)},
		GlobalOutbounds: []configtypes.Direction{{Tag: "servers"}},
	}
	node := &model.Sources[0]
	for _, lang := range []string{"en", "ru"} {
		locale.SetLang(lang)
		core = "1.15.0-lx.1-rc.19"
		test.NewTempApp(t).Settings().SetTheme(theme.DefaultTheme())
		w := test.NewWindow(nil)
		w.Resize(fyne.NewSize(620, 300))
		var b *handshakeBlock
		rows := container.NewVBox()
		show := func() {
			b.show(wizardbusiness.HandshakeRowOf(model, node, "", "", b.none))
			rows.Refresh() // as the window does
		}
		b = newHandshakeBlock(w, func(string) bool { return false }, func(*wizardmodels.NodeLink) {}, func(set func(map[string]interface{})) {
			var body map[string]interface{}
			_ = json.Unmarshal(node.Body, &body)
			set(body)
			node.Body, _ = json.Marshal(body)
			show()
		})
		rows.Objects = []fyne.CanvasObject{b.content, b.warmup, b.mode}
		w.SetContent(rows)
		w.Resize(fyne.NewSize(620, 300))
		node.Body, node.HandshakeDetour = json.RawMessage(warp), nil
		if show(); b.mode.Visible() {
			t.Error("the mode is seen without a jump server")
		}
		node.HandshakeDetour = &corestate.NodeLink{Tag: "Amsterdam"}
		show()
		shot := func(name string) {
			dir := os.Getenv("LAUNCHER_SHOTS")
			if dir == "" {
				return
			}
			f, err := os.Create(filepath.Join(dir, "launcher-mode-"+name+"-"+lang+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, w.Canvas().Capture()); err != nil {
				t.Fatal(err)
			}
		}
		for i, c := range []struct {
			name string
			key  interface{}
			mode config.HandshakeMode
		}{{"auto", nil, config.HandshakeAuto}, {"udp", "h3", config.HandshakeH3}, {"http2", "h2", config.HandshakeH2}} {
			b.modeSelect.SetSelectedIndex(i)
			var body map[string]interface{}
			_ = json.Unmarshal(node.Body, &body)
			if !b.mode.Visible() || b.modeSelect.Disabled() || b.row.Mode != c.mode || body["handshake_detour_mode"] != c.key {
				t.Errorf("%s %s: %v %v", lang, c.name, b.row.Mode, body)
			}
			shot(c.name)
		}
		core = "1.15.0-lx.1-rc.18"
		if show(); !b.modeSelect.Disabled() || b.mode.Note.Text != locale.Tf(handshakeModeCoreText, "1.15.0-lx.1-rc.19") {
			t.Errorf("an older core: %q", b.mode.Note.Text)
		}
		shot("old-core")
		w.Close()
	}
}

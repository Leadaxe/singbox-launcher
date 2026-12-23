package tabs

import (
	"encoding/base64"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// topDialog — содержимое верхнего окна поверх w; nil — его нет.
func topDialog(w fyne.Window) fyne.CanvasObject { return w.Canvas().Overlays().Top() }

func dialogTexts(o fyne.CanvasObject) string {
	var b strings.Builder
	for _, c := range test.LaidOutObjects(o) {
		if l, ok := c.(*widget.Label); ok {
			b.WriteString(l.Text + "\n")
		}
	}
	return b.String()
}

func tapDialog(t *testing.T, w fyne.Window, text string) {
	t.Helper()
	for _, c := range test.LaidOutObjects(topDialog(w)) {
		if btn, ok := c.(*widget.Button); ok && btn.Text == text {
			test.Tap(btn)
			return
		}
	}
	t.Fatalf("кнопки %q нет", text)
}

// TestLinkAddsOnlyAfterConfirmation — ссылка lxbox:// показывает адрес
// целиком; до Add и после Cancel ничего не добавлено и не скачано, а правки,
// сделанные в Конфигураторе, на месте.
func TestLinkAddsOnlyAfterConfirmation(t *testing.T) {
	app := test.NewTempApp(t)
	app.Settings().SetTheme(theme.DefaultTheme())
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { atomic.AddInt32(&hits, 1) }))
	defer srv.Close()

	w := test.NewWindow(widget.NewLabel(""))
	defer w.Close()
	w.Resize(fyne.NewSize(620, 660))
	m := wizardmodels.NewWizardModel()
	m.Sources = []corestate.Source{{Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: false, Tag: "unsaved"}, ID: "F1"}}
	gs := &wizardpresentation.GUIState{Window: w}
	p := wizardpresentation.NewWizardPresenter(m, gs, nil)

	addr := srv.URL + "/sub?token=0123456789abcdef&format=base64&flag=long-parameter-to-wrap-the-line"
	link := "lxbox://sub/" + base64.RawURLEncoding.EncodeToString([]byte(addr+"#My VPN"))
	open := func() {
		t.Helper()
		OpenLink(p, gs, link)
		if topDialog(w) == nil {
			t.Fatal("окна подтверждения нет")
		}
	}
	unchanged := func(when string) {
		t.Helper()
		if len(m.Sources) != 1 || m.Sources[0].Tag != "unsaved" || m.Sources[0].Enabled {
			t.Fatalf("%s: источники изменились: %+v", when, m.Sources)
		}
	}

	open()
	if txt := dialogTexts(topDialog(w)); !strings.Contains(txt, addr) || !strings.Contains(txt, "My VPN") {
		t.Fatalf("в окне нет полного адреса или имени:\n%s", txt)
	}
	unchanged("до ответа")
	tapDialog(t, w, "Cancel")
	unchanged("после Cancel")

	open()
	tapDialog(t, w, "Add")
	if len(m.Sources) != 2 || !strings.HasPrefix(m.Sources[1].URL, addr) || m.Sources[0].Tag != "unsaved" {
		t.Fatalf("после Add: %+v", m.Sources)
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("скачиваний %d, ждали 0", n)
	}
}

// Правила из ссылки уходят в свой предпросмотр, а не в источники.
func TestRulesLinkGoesToRulesPreview(t *testing.T) {
	got := ""
	gs := &wizardpresentation.GUIState{OpenRulesLink: func(l string) { got = l }}
	OpenLink(nil, gs, "lxbox://rules/abc")
	if got != "lxbox://rules/abc" {
		t.Fatalf("ссылка на правила ушла не туда: %q", got)
	}
}

// TestLinkDialogShots рисует окна подтверждения в PNG: LINK_SHOTS=<папка>.
func TestLinkDialogShots(t *testing.T) {
	dir := os.Getenv("LINK_SHOTS")
	if dir == "" {
		t.Skip("LINK_SHOTS не задан")
	}
	locale.LoadExternalLocales(filepath.Join("..", "..", "..", "bin", "locale"))
	defer locale.SetLang(locale.GetLang())
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	links := map[string]string{
		"subscription": "lxbox://sub/" + enc("https://sub.example.com/api/v1/client/subscribe?token=0123456789abcdef0123456789abcdef&flag=sing-box#My VPN"),
		"servers": "lxbox://node/" + enc("vless://11111111-2222-3333-4444-555555555555@nl.example.com:443?type=tcp&security=tls&sni=nl.example.com#Netherlands\n"+
			"hy2://secret@de.example.com:8443?sni=de.example.com#Germany"),
		"damaged": "lxbox://sub/!!!",
	}
	for _, lang := range []string{"en", "ru"} {
		locale.SetLang(lang)
		for name, link := range links {
			app := test.NewTempApp(t)
			app.Settings().SetTheme(theme.DefaultTheme())
			w := test.NewWindow(widget.NewLabel(""))
			w.Resize(fyne.NewSize(620, 420))
			confirmSourceLink(w, link, func(string) {})
			f, err := os.Create(filepath.Join(dir, "launcher-"+name+"-"+lang+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, w.Canvas().Capture()); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
			w.Close()
		}
	}
}

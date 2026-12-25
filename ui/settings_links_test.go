package ui

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/linkscheme"
	"singbox-launcher/internal/locale"
)

// fakeLinkControl — подставная система: after — что она ответит после
// нажатия.
type fakeLinkControl struct {
	now, after core.LinkHandlerState
	err        error
	set        []bool
}

func (f *fakeLinkControl) LinkHandlerState() core.LinkHandlerState { return f.now }
func (f *fakeLinkControl) SetLinkHandler(on bool) error {
	f.set = append(f.set, on)
	f.now = f.after
	return f.err
}

func linkState(h linkscheme.Holder, exe string) core.LinkHandlerState {
	return core.LinkHandlerState{Status: linkscheme.Status{Holder: h, Handler: linkscheme.Handler{Exe: exe}}}
}

func linkCheckAndHint(o fyne.CanvasObject) (*fynewidget.Switch, *fynewidget.Label) {
	row := o.(*fynewidget.SettingsRow)
	return row.Switch, row.Note
}

// TestLinkHandlerCheckShowsTheSystem — галка и подсказка повторяют ответ
// системы, в том числе после нажатия, которое ничего не изменило.
func TestLinkHandlerCheckShowsTheSystem(t *testing.T) {
	test.NewTempApp(t)
	const other = `D:\Apps\other.exe`
	none, mine, theirs := linkState(linkscheme.HolderNone, ""), linkState(linkscheme.HolderThis, "me"), linkState(linkscheme.HolderOther, other)
	chosen := linkState(linkscheme.HolderOther, other)
	chosen.Handler.SystemChoice = true
	locked, permanent := mine, mine
	locked.Locked, permanent.Permanent = true, true

	build := func(f *fakeLinkControl) (*fynewidget.Switch, *fynewidget.Label, *[]error) {
		var errs []error
		o, _ := linkHandlerBlock(f, func(err error) { errs = append(errs, err) }, func(f func()) { f() })
		c, h := linkCheckAndHint(o)
		return c, h, &errs
	}
	for _, c := range []struct {
		name              string
		st                core.LinkHandlerState
		checked, disabled bool
		hint              string
	}{
		{"никто", none, false, false, ""},
		{"держим мы", mine, true, false, ""},
		{"другая программа", theirs, false, false, "These links are now opened by: " + other},
		{"выбор в Windows", chosen, false, false, "Windows keeps another app for these links. Change it in Windows Settings → Apps → Default apps"},
		{"повышен через UAC", locked, true, true, "Change this in a normal start, not as administrator"},
		{"Mac", permanent, true, true, "macOS sets this up itself while the app is installed"},
	} {
		check, hint, _ := build(&fakeLinkControl{now: c.st})
		if check.Checked != c.checked || check.Disabled() != c.disabled || hint.Text != c.hint || hint.Visible() != (c.hint != "") {
			t.Errorf("%s: checked=%v disabled=%v hint=%q visible=%v", c.name, check.Checked, check.Disabled(), hint.Text, hint.Visible())
		}
	}

	f := &fakeLinkControl{now: theirs, after: mine}
	check, _, errs := build(f)
	test.Tap(check)
	if !check.Checked || len(f.set) != 1 || !f.set[0] || len(*errs) != 0 {
		t.Errorf("перехват: checked=%v set=%v errs=%v", check.Checked, f.set, *errs)
	}
	f = &fakeLinkControl{now: theirs, after: chosen}
	check, hint, _ := build(f)
	test.Tap(check)
	if check.Checked || hint.Text == "" || check.Disabled() {
		t.Errorf("выбор в Windows: checked=%v hint=%q", check.Checked, hint.Text)
	}
	f = &fakeLinkControl{now: mine, after: mine, err: errors.New("declined")}
	check, _, errs = build(f)
	test.Tap(check)
	if !check.Checked || len(*errs) != 1 || len(f.set) != 1 || f.set[0] {
		t.Errorf("отказ в правах: checked=%v set=%v errs=%v", check.Checked, f.set, *errs)
	}
}

// TestLinkHandlerShots рисует галку во всех состояниях: LINK_SHOTS=<папка>.
func TestLinkHandlerShots(t *testing.T) {
	dir := os.Getenv("LINK_SHOTS")
	if dir == "" {
		t.Skip("LINK_SHOTS не задан")
	}
	locale.LoadExternalLocales(filepath.Join("..", "bin", "locale"))
	defer locale.SetLang(locale.GetLang())
	mac := linkState(linkscheme.HolderThis, "me")
	mac.Permanent = true
	chosen := linkState(linkscheme.HolderOther, "")
	chosen.Handler.SystemChoice = true
	for _, lang := range []string{"en", "ru"} {
		app := test.NewTempApp(t)
		app.Settings().SetTheme(theme.DefaultTheme())
		locale.SetLang(lang)
		all := container.NewVBox()
		for _, s := range []struct {
			title string
			st    core.LinkHandlerState
		}{
			{"1. Windows, Linux: this app", linkState(linkscheme.HolderThis, "me")},
			{"2. Another app or another copy", linkState(linkscheme.HolderOther, `D:\Apps\singbox-launcher\singbox-launcher.exe`)},
			{"3. Nobody", linkState(linkscheme.HolderNone, "")},
			{"4. macOS: this app", mac},
			{"5. Chosen in Windows itself", chosen},
		} {
			o, _ := linkHandlerBlock(&fakeLinkControl{now: s.st}, func(error) {}, func(f func()) { f() })
			all.Add(widget.NewLabelWithStyle(s.title, fyne.TextAlignLeading, fyne.TextStyle{Italic: true}))
			all.Add(o)
			all.Add(widget.NewSeparator())
		}
		w := test.NewWindow(all)
		w.Resize(fyne.NewSize(620, 620))
		w.Resize(fyne.NewSize(621, 620))
		out, err := os.Create(filepath.Join(dir, "launcher-settings-"+lang+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, w.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
		_ = out.Close()
		w.Close()
	}
}

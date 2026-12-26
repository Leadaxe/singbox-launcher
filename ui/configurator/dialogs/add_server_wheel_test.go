package dialogs

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// Колесо над полем формы Add server двигает форму: у каждого widget.Entry свой
// Scroll, и без слоя колеса событие оставалось в поле. Многострочное поле
// листается само, только когда текст в него не помещается.
func TestAddServerWheelOverFields(t *testing.T) {
	test.NewTempApp(t)
	f := newAddServerForm("")
	w := test.NewWindow(f.container)
	defer w.Close()
	// Форма заведомо длиннее окна: иначе двигать нечего.
	w.Resize(fyne.NewSize(640, 300))
	c := w.Canvas()

	// scrolls — сдвинулась ли форма от колеса над серединой поля.
	scrolls := func(t *testing.T, e fyne.CanvasObject) bool {
		t.Helper()
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject
		f.formsScroll.ScrollToTop()
		// Поле — в середину видимой области, с запасом хода вниз.
		view := f.formsScroll.Size().Height
		f.formsScroll.ScrollToOffset(fyne.NewPos(0, pos(e).Y-pos(f.formsScroll).Y-view/2+e.Size().Height/2))
		before := f.formsScroll.Offset.Y
		room := f.formsScroll.Content.Size().Height - view
		if e.Size().Height <= 0 || room < 20 {
			t.Fatalf("поле не на экране или форма короче окна: поле %v, запас %v", e.Size(), room)
		}
		delta := float32(-15)
		if before >= room {
			delta = 15 // поле у самого низа — форме есть ход только вверх
		}
		p := pos(e).AddXY(e.Size().Width/2, e.Size().Height/2)
		test.Scroll(c, p, 0, delta)
		return f.formsScroll.Offset.Y != before
	}
	// relayout — раскладка, которую настоящее окно делает на каждом кадре.
	relayout := func() {
		w.Resize(fyne.NewSize(641, 300))
		f.formBox.Refresh()
		f.formsScroll.Refresh()
		w.Resize(fyne.NewSize(640, 300))
	}
	openAll := func(form *NodeForm) {
		for _, sec := range form.sections {
			sec.open = true
			sec.sync()
		}
		relayout()
	}

	for _, typ := range f.proto.Options {
		if typ == locale.T("Tailscale") || typ == locale.T("Source") {
			continue // Tailscale ниже; у Source поле занимает всю вкладку
		}
		t.Run(typ, func(t *testing.T) {
			f.proto.SetSelected(typ)
			form := f.forms[f.scheme]
			if form == nil {
				t.Fatalf("нет формы %s", typ)
			}
			openAll(form)
			var single, password, multi int
			for key, e := range form.entries {
				if !shown(form, e) {
					continue
				}
				if !scrolls(t, e) {
					t.Errorf("%s: колесо над полем не двигает форму", key)
				}
				switch {
				case e.MultiLine:
					multi++
				case e.Password:
					password++
				default:
					single++
				}
			}
			t.Logf("однострочных %d, паролей %d, многострочных %d", single, password, multi)
			if single == 0 {
				t.Error("не проверено ни одного однострочного поля")
			}
			if typ == "OpenVPN" && (password == 0 || multi == 0) {
				t.Error("у OpenVPN не проверены пароль или сертификаты")
			}
		})
	}

	t.Run("многострочное по длине текста", func(t *testing.T) {
		f.proto.SetSelected(locale.T("OpenVPN"))
		form := f.forms[f.scheme]
		openAll(form)
		var cert *widget.Entry
		for _, e := range form.entries {
			if e.MultiLine && shown(form, e) && (cert == nil || pathY(e) < pathY(cert)) {
				cert = e
			}
		}
		for _, tc := range []struct {
			name string
			text string
			form bool // колесо двигает форму
		}{
			{"три строки помещаются", "1\n2\n3", true},
			{"четыре строки", "1\n2\n3\n4", false},
			{"длинный файл", strings.Repeat("MIIB\n", 40), false},
			{"снова короткий", "1", true},
		} {
			cert.SetText(tc.text) // так же текст приходит из файла и из профиля
			if got := scrolls(t, cert); got != tc.form {
				t.Errorf("%s: форма сдвинулась = %v, ждали %v", tc.name, got, tc.form)
			}
		}
	})

	t.Run("Tailscale", func(t *testing.T) {
		f.proto.SetSelected(locale.T("Tailscale"))
		relayout()
		for name, e := range map[string]*widget.Entry{"auth key": f.ts.authKey, "hostname": f.ts.hostname} {
			if !scrolls(t, e) {
				t.Errorf("%s: колесо над полем не двигает форму", name)
			}
		}
	})

	t.Run("клик проходит сквозь слой", func(t *testing.T) {
		f.formsScroll.ScrollToTop()
		e := f.ts.authKey
		eye := e.ActionItem
		p := fyne.CurrentApp().Driver().AbsolutePositionForObject(eye).AddXY(eye.Size().Width/2, eye.Size().Height/2)
		test.TapCanvas(c, p)
		if e.Password {
			t.Error("кнопка показа пароля не сработала")
		}
	})
}

func pathY(o fyne.CanvasObject) float32 {
	return fyne.CurrentApp().Driver().AbsolutePositionForObject(o).Y
}

// shown — поле не спрятано вместе со своей строкой.
func shown(form *NodeForm, e *widget.Entry) bool {
	var inside func(o fyne.CanvasObject) bool
	inside = func(o fyne.CanvasObject) bool {
		if !o.Visible() {
			return false
		}
		if o == fyne.CanvasObject(e) {
			return true
		}
		switch v := o.(type) {
		case *fyne.Container:
			for _, child := range v.Objects {
				if inside(child) {
					return true
				}
			}
		case *container.Scroll:
			return inside(v.Content)
		case *fynewidget.SettingsBlock, *fynewidget.SettingsRow:
			for _, child := range test.WidgetRenderer(v.(fyne.Widget)).Objects() {
				if inside(child) {
					return true
				}
			}
		}
		return false
	}
	return inside(form.Object())
}

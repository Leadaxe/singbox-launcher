package fynewidget

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// Блок раскладывает свои строки раньше, чем у них вызван Refresh: новая часть
// подробностей (у машины — «старее требуемого» или версия ядра) роняла лаунчер
// при подключении машины.
func TestListRowGetsPartsBeforeItsRefresh(t *testing.T) {
	test.NewTempApp(t)
	row := NewListRow()
	row.SetName(nil, "Core", "")
	block := NewSettingsBlock("", row)
	w := test.NewTempWindow(t, block)
	w.Resize(fyne.NewSize(400, 200))

	row.SetDetails(RowPart{Text: "older"}, RowPart{Text: "1.14.11"})
	block.Refresh()

	row.SetDetails(RowPart{Text: "1.14.11"})
	block.Refresh()
}

// Скрытую строку заполняют, показывают, и блок раскладывает её первым делом.
func TestHiddenListRowIsFilledAndShown(t *testing.T) {
	test.NewTempApp(t)
	row := NewListRow()
	row.SetName(nil, "Core", "")
	row.Hide()
	block := NewSettingsBlock("", NewSettingsRow("Name", "", nil), row)
	w := test.NewTempWindow(t, block)
	w.Resize(fyne.NewSize(400, 200))
	block.Refresh()

	row.SetName(theme.InfoIcon(), "Core is running", "In use")
	row.SetDetails(RowPart{Text: "warning", Icon: theme.WarningIcon()}, RowPart{Text: "1.14.11"})
	row.SetValue(RowPart{Text: "80 ms"}, 50)
	row.Hidden = false
	block.Refresh()

	texts := map[string]bool{}
	for _, o := range test.TempWidgetRenderer(t, row).Objects() {
		if s, ok := o.(*canvas.Text); ok && s.Visible() {
			texts[s.Text] = true
		}
	}
	for _, want := range []string{"Core is running", "In use", "warning", " · 1.14.11", "80 ms"} {
		if !texts[want] {
			t.Errorf("на экране нет %q: %v", want, texts)
		}
	}
}

// Настройка, изменённая до постройки строки: SetChanged перерисовывал строку
// раньше, чем у неё появлялось управление, и переключателя на экране не было.
func TestSettingsRowDrawsControlSetAfterRefresh(t *testing.T) {
	test.NewTempApp(t)
	row := NewSettingsRow("Enable IPv6", "", nil)
	row.SetReset(nil, "", nil)
	row.SetChanged(true)
	sw := NewSwitch(nil)
	row.SetControl(sw)
	wide := NewNote("field")
	row.SetWide(wide)

	drawn := map[fyne.CanvasObject]bool{}
	for _, o := range test.TempWidgetRenderer(t, row).Objects() {
		drawn[o] = true
	}
	if !drawn[sw] || !drawn[wide] {
		t.Errorf("управление не рисуется: %v", drawn)
	}
}

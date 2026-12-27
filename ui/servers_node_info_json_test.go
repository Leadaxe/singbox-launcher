package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Вкладка JSON окна Info помещается на экран высотой 768 точек при масштабе 150 %
// (под окно остаётся 416) при любом числе правок ядра: кнопка внизу видна.
func TestNodeInfoJSONFitsLowScreen(t *testing.T) {
	test.NewTempApp(t)
	test.ApplyTheme(t, theme.DefaultTheme())
	const height = 416
	changes := container.NewVBox()
	view := container.NewScroll(widget.NewLabel(strings.Repeat("line\n", 80)))
	copyBtn := widget.NewButton("Copy JSON", nil)
	tabs := container.NewAppTabs(
		container.NewTabItem("Details", widget.NewLabel("")),
		container.NewTabItem("Outbound JSON", nodeInfoJSONLayout(widget.NewLabel("Effective"), view, changes, widget.NewLabel("From the running core"), copyBtn)))
	tabs.SelectIndex(1)
	win := test.NewTempWindow(t, tabs)
	for i := 0; i < 30; i++ {
		row := widget.NewLabel("  private_key   " + strings.Repeat("x", 200) + " → —")
		row.Wrapping = fyne.TextWrapWord
		changes.Add(row)
	}
	win.Resize(fyne.NewSize(620, height))
	if min := win.Content().MinSize(); min.Height > height-2*theme.Padding() {
		t.Errorf("the window needs %v of height, the screen has %v", min.Height, height)
	}
	if y := fyne.CurrentApp().Driver().AbsolutePositionForObject(copyBtn).Y + copyBtn.Size().Height; y > height {
		t.Errorf("the button ends at %v, below the screen of %v", y, height)
	}
	if view.Size().Height < 200 {
		t.Errorf("the text is squeezed to %v", view.Size().Height)
	}
}

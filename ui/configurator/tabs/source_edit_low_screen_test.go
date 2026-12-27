package tabs

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// lowScreen — место под содержимое окна на экране высотой 768 точек при масштабе
// 150 %: без панели задач и заголовка (fynewidget.screenRoom) остаётся 416.
var lowScreen = fyne.NewSize(880, 416)

// Окно сервера помещается на низкий экран: Save и кнопки вкладки JSON видны и при
// длинных предупреждениях, и при поле «добавит сборка»; на высоком редактор растёт.
func TestSourceEditFitsLowScreen(t *testing.T) {
	test.NewTempApp(t)
	test.ApplyTheme(t, theme.DefaultTheme())
	hint, status := widget.NewLabel(strings.Repeat("A long hint about the tab. ", 12)), widget.NewLabel(strings.Repeat("A warning of the server. ", 40))
	hint.Wrapping, status.Wrapping = fyne.TextWrapWord, fyne.TextWrapWord
	adds := container.NewScroll(widget.NewLabel("{}"))
	adds.SetMinSize(fyne.NewSize(0, sourceEditJSONAddsMinH))
	editor := container.NewVScroll(widget.NewLabel(strings.Repeat("line\n", 80)))
	apply, save := widget.NewButton("Apply", nil), widget.NewButton("Save", nil)
	settings := container.NewVScroll(widget.NewLabel(strings.Repeat("row\n", 80)))
	settings.SetMinSize(fyne.NewSize(0, sourceEditSettingsScrollMinH))
	announce := widget.NewLabel(strings.Repeat("The provider says something long. ", 200))
	announce.Wrapping = fyne.TextWrapWord
	nodes := widget.NewList(func() int { return 50 }, func() fyne.CanvasObject { return widget.NewLabel("node") }, func(int, fyne.CanvasObject) {})
	preview := sourcePreviewTabContent(container.NewVBox(announce), container.NewStack(nodes))
	tabs := container.NewAppTabs(
		container.NewTabItem("Preview", preview),
		container.NewTabItem("Settings", settings),
		container.NewTabItem("JSON", sourceJSONTabContent([]fyne.CanvasObject{hint, status}, editor,
			container.NewVBox(widget.NewLabel("Added"), adds), container.NewHBox(apply, layout.NewSpacer()))))
	tabs.SelectIndex(2)
	win := test.NewTempWindow(t, container.NewBorder(nil, container.NewHBox(layout.NewSpacer(), save), nil, nil, tabs))
	win.SetPadded(true)
	win.Resize(lowScreen)

	if min := win.Content().MinSize(); min.Height > lowScreen.Height-2*theme.Padding() {
		t.Errorf("the window needs %v of height, the screen has %v", min.Height, lowScreen.Height)
	}
	bottom := func(o fyne.CanvasObject) float32 {
		return fyne.CurrentApp().Driver().AbsolutePositionForObject(o).Y + o.Size().Height
	}
	for name, b := range map[string]*widget.Button{"Save": save, "Apply": apply} {
		if y := bottom(b); y > lowScreen.Height {
			t.Errorf("%s ends at %v, below the screen of %v", name, y, lowScreen.Height)
		}
	}
	if editor.Size().Height < sourceEditJSONMinH {
		t.Errorf("the editor is squeezed to %v", editor.Size().Height)
	}
	tabs.SelectIndex(0)
	if y := bottom(save); y > lowScreen.Height || nodes.Size().Height < sourceEditPreviewMinH || preview.Size().Height > lowScreen.Height {
		t.Errorf("Preview: Save ends at %v, the list has %v, the tab %v", y, nodes.Size().Height, preview.Size().Height)
	}
	tabs.SelectIndex(2)
	win.Resize(fyne.NewSize(880, 1200))
	if editor.Size().Height < 500 {
		t.Errorf("the editor does not take the height of a tall window: %v", editor.Size().Height)
	}
}

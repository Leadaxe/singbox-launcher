package fynewidget

import (
	"fyne.io/fyne/v2"
	fynetooltip "github.com/dweymouth/fyne-tooltip"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

// NewIconButton — кнопка из одного значка. Подсказка обязательна: без подписи
// понять кнопку больше неоткуда. tooltip — уже переведённый текст.
//
// В окне подсказка появится, только если его содержимое поставлено через
// SetWindowContent (или само добавило слой подсказок).
func NewIconButton(icon fyne.Resource, tooltip string, tapped func()) *ttwidget.Button {
	b := ttwidget.NewButtonWithIcon("", icon, tapped)
	b.SetToolTip(tooltip)
	return b
}

// SetWindowContent ставит содержимое окна вместе со слоем подсказок. При
// закрытии окна слой убирает DestroyWindowToolTipLayer.
func SetWindowContent(win fyne.Window, content fyne.CanvasObject) {
	win.SetContent(fynetooltip.AddWindowToolTipLayer(content, win.Canvas()))
}

// DestroyWindowToolTipLayer — слой подсказок закрытого окна больше не нужен;
// без этого он держал бы окно в памяти.
func DestroyWindowToolTipLayer(win fyne.Window) {
	fynetooltip.DestroyWindowToolTipLayer(win.Canvas())
}

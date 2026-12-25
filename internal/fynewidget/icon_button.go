package fynewidget

import (
	"fyne.io/fyne/v2"
	fynetooltip "github.com/dweymouth/fyne-tooltip"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"fyne.io/fyne/v2/widget"
	"singbox-launcher/internal/debuglog"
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

// AddPopUpToolTipLayer добавляет слой подсказок всплывающему окну. Если его нет
// у самого окна (содержимое поставлено не через SetWindowContent), библиотека
// подсказок падает с nil — тогда всплывающее окно остаётся без подсказок.
func AddPopUpToolTipLayer(pop *widget.PopUp) {
	defer func() {
		if r := recover(); r != nil {
			debuglog.WarnLog("tooltip: no layer in the parent window: %v", r)
		}
	}()
	fynetooltip.AddPopUpToolTipLayer(pop)
}

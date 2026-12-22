package components

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"
)

// ClickRedirect — невидимая накладка поверх содержимого окна: перехватывает
// клики и отдаёт их onTap (UI-поток), который поднимает нужное окно.
//
// Где стоит:
//   - в Конфигураторе — пока открыто его дочернее окно
//     (`presenter.UpdateChildOverlay`), клик поднимает это окно;
//   - в главном окне — под флагом `ui.wizardOverlayEnabled` (выключен с
//     v0.9.8), клик поднимает Конфигуратор.
type ClickRedirect struct {
	widget.BaseWidget
	onTap func()
}

// NewClickRedirect creates a new ClickRedirect overlay instance.
func NewClickRedirect(onTap func()) *ClickRedirect {
	w := &ClickRedirect{onTap: onTap}
	w.ExtendBaseWidget(w)
	return w
}

func (w *ClickRedirect) Tapped(*fyne.PointEvent) {
	if w != nil && w.onTap != nil {
		w.onTap()
	}
}

func (w *ClickRedirect) TappedSecondary(e *fyne.PointEvent) { w.Tapped(e) }

func (w *ClickRedirect) CreateRenderer() fyne.WidgetRenderer {
	rect := canvas.NewRectangle(color.Transparent)
	return widget.NewSimpleRenderer(rect)
}

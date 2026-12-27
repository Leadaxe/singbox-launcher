package fynewidget

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
)

// NewFillScroll — содержимое вкладки с большим полем: пока места хватает, поле
// field занимает всю высоту между above и below, на низком экране вкладка
// прокручивается, а поле не ниже fieldMinHeight. Высоту окна содержимое не держит:
// кнопки под вкладкой видны всегда. above и below могут быть nil.
func NewFillScroll(above, field, below fyne.CanvasObject, fieldMinHeight float32) *container.Scroll {
	least := canvas.NewRectangle(color.Transparent)
	least.SetMinSize(fyne.NewSize(0, fieldMinHeight))
	return container.NewVScroll(container.NewBorder(above, below, nil, nil, container.NewStack(least, field)))
}

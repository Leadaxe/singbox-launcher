package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// fitSelectMaxWidth — предел ширины: имена серверов и направлений приходят от
// пользователя, и длинное имя не должно распирать окно.
const fitSelectMaxWidth = 320

// FitSelect даёт списку ширину по самому длинному пункту, не больше 320.
//
// Своя минимальная ширина widget.Select считается по PlaceHolder, а не по
// пунктам, и там, где контейнер отдаёт минимум (HBox, край Border, диалог),
// выбранное значение ужимается до многоточия при свободном месте рядом.
// Там, где список растянут (центр Border, Grid, VBox, Form), обёртка не нужна.
//
// Ширина считается при каждой раскладке, поэтому пункты можно менять и после
// сборки окна.
func FitSelect(s *widget.Select) *fyne.Container {
	return container.New(fitSelectLayout{s}, s)
}

type fitSelectLayout struct{ sel *widget.Select }

func (l fitSelectLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	l.sel.Move(fyne.NewPos(0, 0))
	l.sel.Resize(size)
}

func (l fitSelectLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	min := l.sel.MinSize()
	th := l.sel.Theme()
	text := float32(0)
	for _, s := range append([]string{l.sel.Selected}, l.sel.Options...) {
		if w := fyne.MeasureText(s, th.Size(theme.SizeNameText), fyne.TextStyle{}).Width; w > text {
			text = w
		}
	}
	// Те же поля, что у Select: четыре внутренних отступа и значок раскрытия.
	w := text + th.Size(theme.SizeNameInnerPadding)*4 + th.Size(theme.SizeNameInlineIcon)
	if w > fitSelectMaxWidth {
		w = fitSelectMaxWidth
	}
	if w > min.Width {
		min.Width = w
	}
	return min
}

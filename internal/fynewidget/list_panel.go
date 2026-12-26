package fynewidget

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/internal/uitheme"
)

// listPanelStroke — толщина контура панели. Отступа слева у панели нет:
// скруглённый контур и свой фон и так отделяют её от формы.
const listPanelStroke = 1

// NewFramedPanel — подложка с контуром и скруглёнными углами, содержимое с
// внутренним отступом.
func NewFramedPanel(content fyne.CanvasObject) *fyne.Container {
	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = theme.InputRadiusSize()
	return container.New(&framedPanelLayout{bg: bg}, bg, container.NewPadded(content))
}

type framedPanelLayout struct{ bg *canvas.Rectangle }

func (l *framedPanelLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	m := objects[1].MinSize()
	return fyne.NewSize(m.Width+2*listPanelStroke, m.Height+2*listPanelStroke)
}

func (l *framedPanelLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	// Цвета берутся при раскладке, а не при создании: смена темы меняет их.
	l.bg.FillColor = theme.Color(uitheme.ColorCard)
	l.bg.StrokeColor = theme.Color(theme.ColorNameInputBorder)
	l.bg.StrokeWidth = listPanelStroke
	l.bg.Move(fyne.NewPos(0, 0))
	l.bg.Resize(size)
	l.bg.Refresh()
	objects[1].Move(fyne.NewPos(listPanelStroke, listPanelStroke))
	objects[1].Resize(fyne.NewSize(size.Width-2*listPanelStroke, size.Height-2*listPanelStroke))
}

// NewTitledPanel — блок со строкой заголовка внутри: слева название, за ним
// необязательная пометка (не помещается — усекается), справа кнопка. Блок может
// стоять внутри другого такого же: их различает тонкий контур.
func NewTitledPanel(left fyne.CanvasObject, note *IconLabel, right, content fyne.CanvasObject) *fyne.Container {
	bg := canvas.NewRectangle(color.Transparent)
	var noteObj fyne.CanvasObject = layout.NewSpacer()
	if note != nil {
		note.Label.Truncation = fyne.TextTruncateEllipsis
		noteObj = note
	}
	return container.New(&titledPanelLayout{bg: bg, note: note}, bg, left, noteObj, right, content)
}

type titledPanelLayout struct {
	bg   *canvas.Rectangle
	note *IconLabel
}

// titledPanelInset — поле блока; у надписей есть ещё своё.
const titledPanelInset = 6

func (l *titledPanelLayout) headHeight(o []fyne.CanvasObject) float32 {
	return fyne.Max(o[1].MinSize().Height, fyne.Max(o[2].MinSize().Height, o[3].MinSize().Height))
}

func (l *titledPanelLayout) MinSize(o []fyne.CanvasObject) fyne.Size {
	c := o[4].MinSize()
	head := o[1].MinSize().Width + o[3].MinSize().Width
	return fyne.NewSize(fyne.Max(head, c.Width)+2*titledPanelInset, l.headHeight(o)+c.Height+2*titledPanelInset)
}

func (l *titledPanelLayout) Layout(o []fyne.CanvasObject, size fyne.Size) {
	// Цвета берутся при раскладке, а не при создании: смена темы меняет их.
	l.bg.FillColor = theme.Color(uitheme.ColorCard)
	l.bg.StrokeColor = theme.Color(theme.ColorNameSeparator)
	l.bg.StrokeWidth = listPanelStroke
	l.bg.CornerRadius = theme.Size("cardRadius")
	l.bg.Resize(size)
	l.bg.Refresh()

	hh, x := l.headHeight(o), float32(titledPanelInset)
	left, right := o[1].MinSize().Width, o[3].MinSize().Width
	rx := size.Width - x - right
	o[1].Move(fyne.NewPos(x, titledPanelInset))
	o[1].Resize(fyne.NewSize(left, hh))
	o[3].Move(fyne.NewPos(rx, titledPanelInset))
	o[3].Resize(fyne.NewSize(right, hh))
	var note float32
	if l.note != nil && l.note.Visible() {
		note = fyne.Max(fyne.Min(l.note.textWidth(), rx-x-left), 0)
	}
	o[2].Move(fyne.NewPos(x+left, titledPanelInset))
	o[2].Resize(fyne.NewSize(note, hh))
	o[4].Move(fyne.NewPos(x, titledPanelInset+hh))
	o[4].Resize(fyne.NewSize(size.Width-2*x, size.Height-hh-2*titledPanelInset))
}

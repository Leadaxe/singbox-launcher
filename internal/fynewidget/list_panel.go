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

// legendGap — поле подложки шапки по бокам: линия контура «рвётся» с отступом
// от текста и кнопок, а не впритык.
const legendGap = 2

// NewLegendPanel — рамка со скруглённым контуром, шапка которой лежит на
// верхней линии контура и разрывает её, как legend у fieldset:
//
//	╭─ left · note ───────────── right ─╮
//	│ content                           │
//	╰───────────────────────────────────╯
//
// left — кластер слева (название и т.п.), note — необязательная пометка за
// ним: занимает ширину по тексту, а когда её нет, усекается; right — кластер
// справа (крестик). Линия проходит по вертикальной середине строки шапки.
//
// Заливки у рамки нет: под ней фон родителя, и подложки шапки (непрозрачные,
// цвета фона темы) совпадают с ним по обе стороны линии — шва нет. Вложенные
// рамки так же прозрачны, поэтому подложка на любой глубине того же цвета;
// вложенность читается по контурам.
func NewLegendPanel(left fyne.CanvasObject, note *IconLabel, right, content fyne.CanvasObject) *fyne.Container {
	outline := canvas.NewRectangle(color.Transparent)
	outline.CornerRadius = theme.InputRadiusSize()
	leftBg := canvas.NewRectangle(color.Transparent)
	rightBg := canvas.NewRectangle(color.Transparent)
	var noteObj fyne.CanvasObject = layout.NewSpacer()
	if note != nil {
		note.Label.Truncation = fyne.TextTruncateEllipsis
		noteObj = note
	}
	l := &legendPanelLayout{outline: outline, leftBg: leftBg, rightBg: rightBg, left: left, note: note, noteObj: noteObj, right: right}
	l.content = container.NewPadded(content)
	return container.New(l, outline, leftBg, rightBg, left, noteObj, right, l.content)
}

type legendPanelLayout struct {
	outline, leftBg, rightBg *canvas.Rectangle
	left, noteObj, right     fyne.CanvasObject
	note                     *IconLabel
	content                  fyne.CanvasObject
}

func (l *legendPanelLayout) headHeight() float32 {
	h := l.left.MinSize().Height
	if r := l.right.MinSize().Height; r > h {
		h = r
	}
	if l.note != nil {
		if n := l.note.MinSize().Height; n > h {
			h = n
		}
	}
	return h
}

// inset — отступ шапки от боковых краёв: за скруглением угла.
func (l *legendPanelLayout) inset() float32 {
	return theme.InputRadiusSize() + theme.Padding()
}

func (l *legendPanelLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	hh := l.headHeight()
	head := l.left.MinSize().Width + l.right.MinSize().Width + 2*l.inset() + 4*legendGap
	c := l.content.MinSize()
	w := c.Width + 2*listPanelStroke
	if head > w {
		w = head
	}
	return fyne.NewSize(w, hh+c.Height+listPanelStroke)
}

func (l *legendPanelLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	hh := l.headHeight()
	top := hh / 2

	// Цвета берутся при раскладке, а не при создании: смена темы меняет их.
	l.outline.StrokeColor = theme.Color(theme.ColorNameInputBorder)
	l.outline.StrokeWidth = listPanelStroke
	l.outline.Move(fyne.NewPos(0, top))
	l.outline.Resize(fyne.NewSize(size.Width, size.Height-top))
	l.outline.Refresh()

	bg := theme.Color(theme.ColorNameBackground)
	inset := l.inset()

	rw := l.right.MinSize().Width
	rx := size.Width - inset - rw
	l.right.Move(fyne.NewPos(rx, 0))
	l.right.Resize(fyne.NewSize(rw, hh))
	l.rightBg.FillColor = bg
	l.rightBg.Move(fyne.NewPos(rx-legendGap, 0))
	l.rightBg.Resize(fyne.NewSize(rw+2*legendGap, hh))
	l.rightBg.Refresh()

	lx := inset + legendGap
	lw := l.left.MinSize().Width
	l.left.Move(fyne.NewPos(lx, 0))
	l.left.Resize(fyne.NewSize(lw, hh))

	nw := float32(0)
	if l.note != nil && l.note.Visible() {
		want := l.note.textWidth()
		avail := rx - 2*legendGap - (lx + lw)
		nw = want
		if avail < nw {
			nw = avail
		}
		if nw < 0 {
			nw = 0
		}
	}
	l.noteObj.Move(fyne.NewPos(lx+lw, 0))
	l.noteObj.Resize(fyne.NewSize(nw, hh))
	l.leftBg.FillColor = bg
	l.leftBg.Move(fyne.NewPos(lx-legendGap, 0))
	l.leftBg.Resize(fyne.NewSize(lw+nw+2*legendGap, hh))
	l.leftBg.Refresh()

	l.content.Move(fyne.NewPos(listPanelStroke, hh))
	l.content.Resize(fyne.NewSize(size.Width-2*listPanelStroke, size.Height-hh-listPanelStroke))
}

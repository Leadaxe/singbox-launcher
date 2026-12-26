package aichat

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/uitheme"
)

// settle gives o the width and the height its texts take at this width. The
// height of a wrapped text is known only after it got its width, and inside a
// card this takes a pass per level.
func settle(o fyne.CanvasObject, width float32) float32 {
	h := o.MinSize().Height
	for i := 0; i < 5; i++ {
		size := fyne.NewSize(width, h)
		if o.Size() != size {
			o.Resize(size)
		}
		next := o.MinSize().Height
		if next == h {
			break
		}
		h = next
	}
	return h
}

// columnLayout — a column of objects as wide as the column. Unlike VBox it
// measures wrapped texts at once, and its minimal width does not depend on the
// texts: a long word cannot widen the window.
type columnLayout struct {
	gap      float32
	minWidth float32
}

func newColumn(gap float32, objects ...fyne.CanvasObject) *fyne.Container {
	return container.New(columnLayout{gap: gap}, objects...)
}

func (l columnLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	h := float32(0)
	shown := 0
	for _, o := range objects {
		if o.Visible() {
			h += o.MinSize().Height
			shown++
		}
	}
	if shown > 1 {
		h += l.gap * float32(shown-1)
	}
	return fyne.NewSize(l.minWidth, h)
}

func (l columnLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	y := float32(0)
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		o.Move(fyne.NewPos(0, y))
		y += settle(o, size.Width) + l.gap
	}
}

// panelStyle — the fill and the outline of a panel by the names of the theme;
// fillAlpha 0 — the color as it is.
type panelStyle struct {
	fill, stroke fyne.ThemeColorName
	fillAlpha    uint8
	strokeWidth  float32
}

var (
	cardStyle   = panelStyle{fill: uitheme.ColorCard}
	fieldStyle  = panelStyle{fill: theme.ColorNameInputBackground, stroke: theme.ColorNameInputBorder, strokeWidth: 1} // a text to read or to copy
	dangerStyle = panelStyle{fill: theme.ColorNameError, fillAlpha: 28, stroke: theme.ColorNameError, strokeWidth: 1.5}
	bubbleStyle = panelStyle{fill: theme.ColorNamePrimary, fillAlpha: 56}
	toastStyle  = panelStyle{fill: theme.ColorNameOverlayBackground, stroke: theme.ColorNameInputBorder, strokeWidth: 1}
)

// panelLayout — rounded background under the only content. The colors are taken
// at the layout: a change of the theme changes them.
type panelLayout struct {
	bg    *canvas.Rectangle
	style panelStyle
	pad   float32
}

func newPanel(style panelStyle, pad float32, content fyne.CanvasObject) *fyne.Container {
	bg := canvas.NewRectangle(color.Transparent)
	return container.New(&panelLayout{bg: bg, style: style, pad: pad}, bg, content)
}

func (l *panelLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[1].MinSize().Add(fyne.NewSquareSize(2 * l.pad))
}

func (l *panelLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	fill := theme.Color(l.style.fill)
	if l.style.fillAlpha > 0 {
		c := color.NRGBAModel.Convert(fill).(color.NRGBA)
		c.A = l.style.fillAlpha
		fill = c
	}
	l.bg.FillColor = fill
	if l.style.strokeWidth > 0 {
		l.bg.StrokeColor = theme.Color(l.style.stroke)
		l.bg.StrokeWidth = l.style.strokeWidth
	}
	l.bg.CornerRadius = theme.Size("cardRadius")
	l.bg.Resize(size)
	l.bg.Refresh()
	objects[1].Move(fyne.NewPos(l.pad, l.pad))
	objects[1].Resize(size.Subtract(fyne.NewSquareSize(2 * l.pad)))
}

// hugLayout — a panel as wide as its text needs, but not wider than its part of
// the row: at the right edge (a message of the person) or in the middle.
type hugLayout struct {
	text   func() string
	extra  float32 // the paddings of the panel
	part   float32
	center bool
}

func newHug(style panelStyle, content fyne.CanvasObject, text func() string, part float32, center bool) *fyne.Container {
	const pad = 2
	return container.New(&hugLayout{text: text, extra: 2 * pad, part: part, center: center},
		newPanel(style, pad, content))
}

func (l *hugLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, objects[0].MinSize().Height)
}

func (l *hugLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	most := size.Width * l.part
	width := l.extra
	for _, line := range strings.Split(l.text(), "\n") {
		// A point over the measure: rounding must not wrap a line that fits.
		w := fyne.MeasureText(line, theme.TextSize(), fyne.TextStyle{}).Width + 2*theme.InnerPadding() + l.extra + 1
		if w > width {
			width = w
		}
		if width >= most {
			width = most
			break
		}
	}
	x := size.Width - width
	if l.center {
		x /= 2
	}
	objects[0].Move(fyne.NewPos(x, 0))
	settle(objects[0], width)
}

// overlayLayout holds a message over the page: it takes no place, so showing it
// does not change the size of the window.
type overlayLayout struct{ top float32 }

func (overlayLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

func (l overlayLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Move(fyne.NewPos(0, l.top))
		settle(o, size.Width)
	}
}

// iconBeside — an icon at the first line of the text to its right.
func iconBeside(icon fyne.Resource, top, side float32) fyne.CanvasObject {
	return beside(fynewidget.NewIcon(icon), top, side)
}

func beside(o fyne.CanvasObject, top, side float32) fyne.CanvasObject {
	return container.NewVBox(container.New(layout.NewCustomPaddedLayout(top, 0, side, side), o))
}

// tight — a text with a smaller inner padding, see tightPadding.
func tight(text fyne.CanvasObject) *fyne.Container { return container.New(tightLayout{}, text) }

type tightLayout struct{}

func (tightLayout) cut() float32 { return theme.InnerPadding() - tightPadding }

func (l tightLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize().Subtract(fyne.NewSquareSize(2 * l.cut()))
}

func (l tightLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Move(fyne.NewPos(-l.cut(), -l.cut()))
	objects[0].Resize(size.Add(fyne.NewSquareSize(2 * l.cut())))
}

// whereLayout — where the messages go, a dot and the limit: in one line in the
// middle; when they do not fit, the limit goes under the first text.
type whereLayout struct{ width float32 }

func (l *whereLayout) stacked(objects []fyne.CanvasObject) bool {
	if !objects[2].Visible() || l.width == 0 {
		return false
	}
	return l.width < objects[0].MinSize().Width+objects[1].MinSize().Width+objects[2].MinSize().Width
}

func (l *whereLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	h := objects[0].MinSize().Height
	if l.stacked(objects) {
		h += objects[2].MinSize().Height - 2*tightPadding
	}
	return fyne.NewSize(0, h)
}

func (l *whereLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	l.width = size.Width
	stacked := l.stacked(objects)
	setVisible(objects[1], !stacked && objects[2].Visible())
	place := func(o fyne.CanvasObject, x, y float32) float32 {
		min := o.MinSize()
		o.Move(fyne.NewPos(x, y))
		o.Resize(min)
		return x + min.Width
	}
	middle := func(o fyne.CanvasObject) float32 { return (size.Width - o.MinSize().Width) / 2 }
	if stacked {
		place(objects[0], middle(objects[0]), 0)
		place(objects[2], middle(objects[2]), objects[0].MinSize().Height-2*tightPadding)
		return
	}
	all := float32(0)
	for _, o := range objects {
		if o.Visible() {
			all += o.MinSize().Width
		}
	}
	x := (size.Width - all) / 2
	for _, o := range objects {
		if o.Visible() {
			x = place(o, x, 0)
		}
	}
}

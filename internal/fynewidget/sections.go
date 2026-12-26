package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/uitheme"
)

// NewSections — столбец, который сам раскладывает содержимое в блоки: разделитель
// кончает блок, надпись-заголовок (uitheme.Heading) сразу за ним стоит над
// блоком. В body добавляют и убирают в любой момент, root ставят в окно.
func NewSections() (body *fyne.Container, root fyne.CanvasObject) {
	l := &sectionsLayout{back: container.NewWithoutLayout()}
	body = container.New(l)
	return body, container.NewStack(l.back, body)
}

type sectionsLayout struct{ back *fyne.Container }

const (
	sectionInsetX float32 = 6 // у надписей есть ещё своё поле
	sectionInsetY float32 = 4
	// sectionTight — на сколько соседние строки сведений ближе обычного.
	sectionTight float32 = 6
)

// SectionHeader — заголовок раздела: тем же видом, что у блока настроек.
func SectionHeader(text string) *Label {
	l := NewLabel(text)
	l.TextStyle = uitheme.Heading
	l.Importance = widget.LowImportance
	return l
}

func isSectionHeader(o fyne.CanvasObject) bool {
	l, ok := o.(*Label)
	return ok && l.TextStyle == uitheme.Heading && l.Importance == widget.LowImportance
}

// walk обходит видимое: header — заголовок над блоком, row — строка блока, end —
// конец блока.
func (l *sectionsLayout) walk(objects []fyne.CanvasObject, header, row func(fyne.CanvasObject), end func()) {
	open := false
	finish := func() {
		if open {
			end()
		}
		open = false
	}
	for _, o := range objects {
		if _, ok := o.(*widget.Separator); ok {
			finish()
			continue
		}
		if !o.Visible() || o.MinSize().Height == 0 { // ещё пустой раздел: ядро не ответило
			continue
		}
		if isSectionHeader(o) {
			finish()
			header(o)
			continue
		}
		open = true
		row(o)
	}
	finish()
}

// gap — просвет до следующей строки: две надписи подряд стоят плотнее.
func (l *sectionsLayout) gap(o fyne.CanvasObject) float32 {
	switch o := o.(type) {
	case *widget.Label, *Label:
		return -sectionTight
	case *fyne.Container:
		for _, inner := range o.Objects {
			if _, ok := inner.(*widget.Label); ok {
				return -sectionTight
			}
		}
	}
	return theme.Padding()
}

func (l *sectionsLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var out fyne.Size
	l.walk(objects, func(o fyne.CanvasObject) {
		m := o.MinSize()
		out.Width, out.Height = fyne.Max(out.Width, m.Width), out.Height+m.Height
	}, func(o fyne.CanvasObject) {
		m := o.MinSize()
		out.Width, out.Height = fyne.Max(out.Width, m.Width+2*sectionInsetX), out.Height+m.Height+l.gap(o)
	}, func() {
		out.Height += 2*sectionInsetY + sectionTight + theme.InnerPadding()
	})
	return out
}

func (l *sectionsLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		if s, ok := o.(*widget.Separator); ok {
			s.Hidden = true // место раздела показывает сам блок
		}
	}
	var y, top, last float32
	started, n := false, 0
	place := func(o fyne.CanvasObject, x, width float32) float32 {
		o.Move(fyne.NewPos(x, y))
		o.Resize(fyne.NewSize(width, o.Size().Height))
		h := o.MinSize().Height // уже при новой ширине
		o.Resize(fyne.NewSize(width, h))
		return h
	}
	l.walk(objects, func(o fyne.CanvasObject) {
		y += place(o, sectionInsetX, size.Width-2*sectionInsetX)
	}, func(o fyne.CanvasObject) {
		if !started {
			started, top = true, y
			y += sectionInsetY
		}
		y += place(o, sectionInsetX, size.Width-2*sectionInsetX)
		last = y
		y += l.gap(o)
	}, func() {
		bottom := last + sectionInsetY
		l.card(n, top, size.Width, bottom-top)
		n++
		y, started = bottom+theme.InnerPadding(), false
	})
	for ; n < len(l.back.Objects); n++ {
		l.back.Objects[n].Hide()
	}
}

// card — подложка блока i.
func (l *sectionsLayout) card(i int, y, width, height float32) {
	if i == len(l.back.Objects) {
		l.back.Objects = append(l.back.Objects, canvas.NewRectangle(nil))
	}
	r := l.back.Objects[i].(*canvas.Rectangle)
	fill := theme.Color(uitheme.ColorCard)
	if r.Visible() && r.FillColor == fill && r.Position().Y == y && r.Size() == fyne.NewSize(width, height) {
		return
	}
	r.FillColor, r.CornerRadius = fill, theme.Size("cardRadius")
	r.Show()
	r.Move(fyne.NewPos(0, y))
	r.Resize(fyne.NewSize(width, height))
	r.Refresh()
}

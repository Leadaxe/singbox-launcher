// File label.go — надпись, у которой приглушённый текст читается.
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/internal/uitheme"
)

// Label — widget.Label, у которой LowImportance означает пояснение
// (uitheme.ColorMuted). Fyne красит такую надпись цветом выключенного, и
// пояснение не прочесть; теме этого не исправить — имя цвета у них одно.
//
// Пояснение пишут так: l := fynewidget.NewNote(text), или NewLabel и
// l.Importance = widget.LowImportance, если важность меняется на ходу.
type Label struct {
	widget.Label
	// Dimmed — подпись выключенного поля: цвет выключенного.
	Dimmed bool
}

// NewLabel — как widget.NewLabel.
func NewLabel(text string) *Label {
	l := &Label{Label: widget.Label{Text: text}}
	l.ExtendBaseWidget(l)
	return l
}

// NewNote — пояснение с переносом по словам.
func NewNote(text string) *Label {
	l := NewLabel(text)
	l.Importance = widget.LowImportance
	l.Wrapping = fyne.TextWrapWord
	return l
}

// CreateRenderer implements fyne.Widget.
func (l *Label) CreateRenderer() fyne.WidgetRenderer {
	r := newLabelRenderer(&l.Label, l.Label.CreateRenderer())
	r.dimmed = &l.Dimmed
	r.mute()
	return r
}

// TipLabel — то же для надписи с подсказкой при наведении.
type TipLabel struct{ ttwidget.Label }

// NewTipLabel — как ttwidget.NewLabel.
func NewTipLabel(text string) *TipLabel {
	l := &TipLabel{Label: ttwidget.Label{Label: widget.Label{Text: text}}}
	l.ExtendBaseWidget(l)
	return l
}

// CreateRenderer implements fyne.Widget.
func (l *TipLabel) CreateRenderer() fyne.WidgetRenderer {
	return newLabelRenderer(&l.Label.Label, l.Label.CreateRenderer())
}

// labelRenderer меняет цвет перед каждой отрисовкой: Label.Refresh сначала
// записывает в текст свой цвет, а потом зовёт Refresh отрисовщика.
type labelRenderer struct {
	fyne.WidgetRenderer
	label  *widget.Label
	text   *widget.RichText
	dimmed *bool
}

func newLabelRenderer(label *widget.Label, r fyne.WidgetRenderer) *labelRenderer {
	out := &labelRenderer{WidgetRenderer: r, label: label}
	for _, o := range r.Objects() {
		if text, ok := o.(*widget.RichText); ok {
			out.text = text
		}
	}
	out.mute()
	return out
}

func (r *labelRenderer) mute() {
	color := uitheme.ColorMuted
	switch {
	case r.text == nil:
		return
	case r.dimmed != nil && *r.dimmed:
		color = theme.ColorNameDisabled
	case r.label.Importance != widget.LowImportance:
		return
	}
	for _, s := range r.text.Segments {
		if s, ok := s.(*widget.TextSegment); ok {
			s.Style.ColorName = color
		}
	}
}

func (r *labelRenderer) Refresh() {
	r.mute()
	r.WidgetRenderer.Refresh()
}

// File icon_label.go — надпись со значком набора (internal/icons) перед
// текстом: «⚠ предупреждение», «● состояние». Значок, а не символ в строке:
// символы берутся из разных шрифтов и на разных системах выглядят по-разному.
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/internal/icons"
)

// IconLabel — widget.Label со значком слева. Вид текста (Importance, Wrapping,
// TextStyle) задают у Label; значок стоит вровень с первой строкой.
type IconLabel struct {
	widget.BaseWidget

	Label *widget.Label

	obj   fyne.CanvasObject // сам Label или обёртка с подсказкой
	image *canvas.Image
	tip   func(string)
}

// NewIconLabel — надпись со значком; icon nil — значка нет, и места под него
// тоже.
func NewIconLabel(icon fyne.Resource, text string) *IconLabel {
	l := widget.NewLabel(text)
	return newIconLabel(icon, l, l, nil)
}

// NewIconTipLabel — то же с подсказкой при наведении (SetToolTip).
//
// Отдельно: надпись с подсказкой ловит мышь сама, и строка под ней не узнала
// бы о наведении.
func NewIconTipLabel(icon fyne.Resource, text string) *IconLabel {
	l := ttwidget.NewLabel(text)
	return newIconLabel(icon, &l.Label, l, l.SetToolTip)
}

func newIconLabel(icon fyne.Resource, label *widget.Label, obj fyne.CanvasObject, tip func(string)) *IconLabel {
	l := &IconLabel{Label: label, obj: obj, tip: tip, image: canvas.NewImageFromResource(nil)}
	l.image.FillMode = canvas.ImageFillContain
	l.setImage(icon)
	l.ExtendBaseWidget(l)
	return l
}

func (l *IconLabel) setImage(icon fyne.Resource) {
	l.image.Resource = icon
	l.image.Hidden = icon == nil
}

// SetIcon меняет значок; nil убирает его.
func (l *IconLabel) SetIcon(icon fyne.Resource) { l.Set(icon, l.Label.Text) }

// SetText меняет текст, значок остаётся.
func (l *IconLabel) SetText(text string) { l.Set(l.image.Resource, text) }

// Set меняет значок и текст разом.
func (l *IconLabel) Set(icon fyne.Resource, text string) {
	l.setImage(icon)
	l.Label.Text = text
	l.Refresh()
}

// SetMarked — текст, у которого уровень стоит знаком в начале («⚠ …»): знак
// показывается значком (icons.SplitMark), без знака значка нет.
func (l *IconLabel) SetMarked(text string) { l.Set(icons.SplitMark(text)) }

// LevelIcon — значок состояния по важности текста; у нейтрального — nil.
func LevelIcon(importance widget.Importance) fyne.Resource {
	switch importance {
	case widget.SuccessImportance:
		return icons.OK
	case widget.WarningImportance:
		return icons.Warning
	case widget.DangerImportance:
		return icons.Error
	}
	return nil
}

// NewLevelLabel — надпись о состоянии с переносом строк: цвет текста и значок
// берутся из одной важности.
func NewLevelLabel(text string, importance widget.Importance) *IconLabel {
	l := NewIconLabel(nil, "")
	l.Label.Wrapping = fyne.TextWrapWord
	l.SetLevel(text, importance)
	return l
}

// SetLevel меняет текст и важность вместе со значком.
func (l *IconLabel) SetLevel(text string, importance widget.Importance) {
	l.Label.Importance = importance
	l.Set(LevelIcon(importance), text)
}

// SetToolTip — подсказка; только у NewIconTipLabel.
func (l *IconLabel) SetToolTip(text string) {
	if l.tip != nil {
		l.tip(text)
	}
}

// Refresh перечитывает и вид текста: его меняют прямо у Label.
func (l *IconLabel) Refresh() {
	l.Label.Refresh()
	l.image.Refresh()
	l.BaseWidget.Refresh()
}

// textWidth — ширина, при которой надпись в одну строку видна целиком.
func (l *IconLabel) textWidth() float32 {
	return (&iconLabelLayout{l}).indent() + 2*theme.InnerPadding() +
		fyne.MeasureText(l.Label.Text, theme.TextSize(), l.Label.TextStyle).Width
}

// CreateRenderer implements fyne.Widget.
func (l *IconLabel) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.New(&iconLabelLayout{l}, l.image, l.obj))
}

type iconLabelLayout struct{ l *IconLabel }

// indent — насколько значок сдвигает текст вправо.
func (r *iconLabelLayout) indent() float32 {
	if r.l.image.Hidden {
		return 0
	}
	return theme.IconInlineSize() + theme.Padding()
}

func (r *iconLabelLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return r.l.obj.MinSize().Add(fyne.NewSize(r.indent(), 0))
}

func (r *iconLabelLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	indent := r.indent()
	r.l.obj.Move(fyne.NewPos(indent, 0))
	r.l.obj.Resize(fyne.NewSize(size.Width-indent, size.Height))
	if indent == 0 {
		return
	}
	inset, side := theme.InnerPadding(), theme.IconInlineSize()
	line := fyne.MeasureText("M", theme.TextSize(), r.l.Label.TextStyle).Height
	r.l.image.Resize(fyne.NewSquareSize(side))
	r.l.image.Move(fyne.NewPos(inset, inset+(line-side)/2))
}

// InlineRow ставит надписи и кнопки без рамки в одну строку, как слова одного
// предложения: их внутренние поля накладываются друг на друга.
func InlineRow(objects ...fyne.CanvasObject) *fyne.Container {
	return container.New(inlineRowLayout{}, objects...)
}

type inlineRowLayout struct{}

func (inlineRowLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var out fyne.Size
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		m := o.MinSize()
		if out.Width > 0 {
			out.Width -= theme.InnerPadding()
		}
		out.Width += m.Width
		out.Height = fyne.Max(out.Height, m.Height)
	}
	return out
}

func (inlineRowLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	var x float32
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		m := o.MinSize()
		if x > 0 {
			x -= theme.InnerPadding()
		}
		o.Move(fyne.NewPos(x, 0))
		o.Resize(fyne.NewSize(m.Width, size.Height))
		x += m.Width
	}
}

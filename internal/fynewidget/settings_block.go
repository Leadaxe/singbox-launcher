// File settings_block.go — блок настроек и его строка: одни на все экраны.
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/internal/uitheme"
)

const (
	// settingsRowHeight — высота строки с одним именем.
	settingsRowHeight float32 = 46
	// settingsRowInset — поле строки до текста; отступ самой надписи внутри
	// него.
	settingsRowInset float32 = 14
	// settingsNameWidth — уже этого имя с пояснением не сжимаются: широкое
	// поле уходит под них.
	settingsNameWidth float32 = 200
	// settingsNameMin — предел сжатия рядом с переключателем.
	settingsNameMin float32 = 130
	// settingsNarrowControl — управление не шире этого под имя не уходит.
	settingsNarrowControl float32 = 100
)

// SettingsBlock — заголовок и под ним строки настроек на общем фоне,
// разделённые тонкой линией. Спрятанная строка места и линии не занимает.
type SettingsBlock struct {
	widget.BaseWidget

	title *Label
	rows  []fyne.CanvasObject
}

// NewSettingsBlock собирает блок; title "" — без заголовка. Строка — SettingsRow
// или SettingsContent.
func NewSettingsBlock(title string, rows ...fyne.CanvasObject) *SettingsBlock {
	b := &SettingsBlock{title: NewLabel(title), rows: rows}
	b.title.TextStyle.Bold = true
	b.title.Importance = widget.LowImportance
	b.title.Hidden = title == ""
	b.ExtendBaseWidget(b)
	return b
}

// CreateRenderer implements fyne.Widget.
func (b *SettingsBlock) CreateRenderer() fyne.WidgetRenderer {
	r := &settingsBlockRenderer{b: b, card: canvas.NewRectangle(nil)}
	r.objects = append(r.objects, b.title, r.card)
	for range b.rows {
		line := canvas.NewRectangle(nil)
		r.lines = append(r.lines, line)
		r.objects = append(r.objects, line)
	}
	r.objects = append(r.objects, b.rows...)
	r.paint()
	return r
}

type settingsBlockRenderer struct {
	b       *SettingsBlock
	card    *canvas.Rectangle
	lines   []*canvas.Rectangle // lines[i] — линия над строкой i
	objects []fyne.CanvasObject
}

func (r *settingsBlockRenderer) titleHeight() float32 {
	if !r.b.title.Visible() {
		return 0
	}
	return r.b.title.MinSize().Height
}

func (r *settingsBlockRenderer) MinSize() fyne.Size {
	var out fyne.Size
	for _, row := range r.b.rows {
		if !row.Visible() {
			continue
		}
		m := row.MinSize()
		out.Width = fyne.Max(out.Width, m.Width)
		if out.Height > 0 {
			out.Height++
		}
		out.Height += m.Height
	}
	out.Height += r.titleHeight() + theme.Padding()
	return out
}

func (r *settingsBlockRenderer) Layout(size fyne.Size) {
	y := r.titleHeight()
	r.b.title.Move(fyne.NewPos(settingsRowInset-theme.InnerPadding(), 0))
	r.b.title.Resize(fyne.NewSize(size.Width, y))
	top, first := y, true
	for i, row := range r.b.rows {
		line := r.lines[i]
		line.Hidden = first || !row.Visible()
		if !row.Visible() {
			continue
		}
		if !first {
			line.Move(fyne.NewPos(settingsRowInset, y))
			line.Resize(fyne.NewSize(size.Width-2*settingsRowInset, 1))
			y++
		}
		first = false
		row.Move(fyne.NewPos(0, y))
		row.Resize(fyne.NewSize(size.Width, row.Size().Height))
		h := row.MinSize().Height // высота считается уже при новой ширине
		row.Resize(fyne.NewSize(size.Width, h))
		y += h
	}
	r.card.Move(fyne.NewPos(0, top))
	r.card.Resize(fyne.NewSize(size.Width, y-top))
}

func (r *settingsBlockRenderer) paint() {
	th, v := r.b.Theme(), fyne.CurrentApp().Settings().ThemeVariant()
	r.card.FillColor = th.Color(uitheme.ColorCard, v)
	r.card.CornerRadius = th.Size("cardRadius")
	for _, line := range r.lines {
		line.FillColor = th.Color(theme.ColorNameSeparator, v)
	}
}

func (r *settingsBlockRenderer) Refresh() {
	r.paint()
	r.Layout(r.b.Size())
	for _, o := range r.objects {
		o.Refresh()
	}
}

func (r *settingsBlockRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *settingsBlockRenderer) Destroy() {}

// SettingsRow — строка блока: слева имя и пояснение под ним, справа
// управление. Нажатие по имени переключает Switch, как у галочки.
type SettingsRow struct {
	ttwidget.ToolTipWidget

	Name *Label
	// Note — пояснение. Текст меняют через SetNote: пустое места не занимает.
	Note *Label

	// Switch — что переключает нажатие по имени. Ставится сам, если всё
	// управление строки — переключатель.
	Switch *Switch
	// OnTapped — нажатие по строке мимо управления, когда переключателя в ней
	// нет.
	OnTapped func()
	// Compact — узкая колонка: управление уходит под имя, только когда имени не
	// остаётся и наименьшей ширины.
	Compact bool

	control fyne.CanvasObject
	width   float32 // ширина последней раскладки
}

// NewSettingsRow собирает строку; control может быть nil. Двоеточие в конце
// имени снимается: оно нужно подписи, стоящей вплотную к полю. Без имени —
// строка-пояснение.
func NewSettingsRow(name, note string, control fyne.CanvasObject) *SettingsRow {
	r := &SettingsRow{Name: NewLabel(strings.TrimRight(name, " :：")), Note: NewNote(note), control: control}
	r.Name.Wrapping = fyne.TextWrapWord
	r.Note.SizeName = theme.SizeNameCaptionText
	r.Name.Hidden = name == ""
	r.Note.Hidden = note == ""
	r.Switch, _ = control.(*Switch)
	r.ExtendBaseWidget(r)
	return r
}

// SetNote меняет пояснение; "" убирает его.
func (r *SettingsRow) SetNote(text string) {
	if r.Note.Text == text && r.Note.Hidden == (text == "") {
		return
	}
	r.Note.Hidden = text == ""
	r.Note.SetText(text)
	r.Refresh()
}

// Tapped implements fyne.Tappable.
func (r *SettingsRow) Tapped(*fyne.PointEvent) {
	if r.Switch != nil && !r.Switch.Disabled() {
		r.Switch.SetChecked(!r.Switch.Checked)
	} else if r.Switch == nil && r.OnTapped != nil {
		r.OnTapped()
	}
}

// CreateRenderer implements fyne.Widget.
func (r *SettingsRow) CreateRenderer() fyne.WidgetRenderer {
	objects := []fyne.CanvasObject{r.Name, r.Note}
	if r.control != nil {
		objects = append(objects, r.control)
	}
	return &settingsRowRenderer{r, objects}
}

type settingsRowRenderer struct {
	r       *SettingsRow
	objects []fyne.CanvasObject
}

func (l *settingsRowRenderer) controlSize() fyne.Size {
	if l.r.control == nil || !l.r.control.Visible() {
		return fyne.Size{}
	}
	return l.r.control.MinSize()
}

// stacked — управлению не хватает места справа, и оно стоит под именем.
func (l *settingsRowRenderer) stacked(control fyne.Size) bool {
	name := settingsNameWidth
	if l.r.Compact {
		name = settingsNameMin
	}
	return control.Width > settingsNarrowControl && l.r.width > 0 &&
		l.r.width-2*settingsRowInset-control.Width < name
}

// textHeight — имя с пояснением вместе с полями надписей; пояснение
// прижато к имени.
func (l *settingsRowRenderer) textHeight() float32 {
	if !l.r.Name.Visible() {
		return l.r.Note.MinSize().Height
	}
	h := l.r.Name.MinSize().Height
	if l.r.Note.Visible() {
		h += l.r.Note.MinSize().Height - l.overlap()
	}
	return h
}

func (l *settingsRowRenderer) overlap() float32 { return 2*theme.InnerPadding() - 2 }

func (l *settingsRowRenderer) MinSize() fyne.Size {
	control := l.controlSize()
	w := fyne.Max(settingsNameMin, control.Width)
	if control.Width <= settingsNarrowControl {
		w = settingsNameMin + control.Width
	}
	h := l.textHeight()
	if l.stacked(control) {
		h += control.Height + theme.Padding()
	} else {
		h = fyne.Max(h, control.Height+2*theme.Padding())
	}
	return fyne.NewSize(w+2*settingsRowInset, fyne.Max(h, settingsRowHeight))
}

func (l *settingsRowRenderer) Layout(size fyne.Size) {
	l.r.width = size.Width
	control := l.controlSize()
	stacked := l.stacked(control)
	x := settingsRowInset - theme.InnerPadding()
	w := size.Width - 2*x
	if !stacked && control.Width > 0 {
		w -= control.Width + theme.Padding()
	}
	for _, text := range []*Label{l.r.Name, l.r.Note} {
		text.Resize(fyne.NewSize(w, text.Size().Height))
		text.Resize(fyne.NewSize(w, text.MinSize().Height))
	}
	h := l.textHeight()
	y := (size.Height - h) / 2
	if stacked {
		y = 0
	}
	l.r.Name.Move(fyne.NewPos(x, y))
	if l.r.Name.Visible() {
		y += l.r.Name.Size().Height - l.overlap()
	}
	l.r.Note.Move(fyne.NewPos(x, y))
	if control.Width == 0 {
		return
	}
	l.r.control.Resize(control)
	if stacked {
		l.r.control.Move(fyne.NewPos(settingsRowInset, h-theme.Padding()))
		return
	}
	l.r.control.Move(fyne.NewPos(size.Width-settingsRowInset-control.Width, (size.Height-control.Height)/2))
}

func (l *settingsRowRenderer) Refresh() {
	l.Layout(l.r.Size())
	for _, o := range l.objects {
		o.Refresh()
	}
}

func (l *settingsRowRenderer) Objects() []fyne.CanvasObject { return l.objects }

func (l *settingsRowRenderer) Destroy() {}

// SettingsContent — строка блока с произвольным содержимым во всю ширину:
// ряд кнопок, сообщение об ошибке.
func SettingsContent(content fyne.CanvasObject) *fyne.Container {
	return container.New(settingsContentLayout{}, content)
}

type settingsContentLayout struct{}

func (settingsContentLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize().Add(fyne.NewSize(2*settingsRowInset, 2*theme.InnerPadding()))
}

func (settingsContentLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Move(fyne.NewPos(settingsRowInset, theme.InnerPadding()))
	objects[0].Resize(size.Subtract(fyne.NewSize(2*settingsRowInset, 2*theme.InnerPadding())))
}

// FixedWidth даёт полю ввода ширину по содержимому.
func FixedWidth(width float32, o fyne.CanvasObject) *fyne.Container {
	return container.New(fixedWidthLayout(width), o)
}

type fixedWidthLayout float32

func (w fixedWidthLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(float32(w), objects[0].MinSize().Height)
}

func (w fixedWidthLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Resize(size)
}

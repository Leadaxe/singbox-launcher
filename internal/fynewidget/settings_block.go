// File settings_block.go — блок настроек и его строка: одни на все экраны.
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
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
// Блоку из одной строки заголовок не нужен: он повторил бы её имя.
type SettingsBlock struct {
	widget.BaseWidget

	title *Label
	note  *Label
	rows  []fyne.CanvasObject
}

// NewSettingsBlock собирает блок; title "" — без заголовка. Строка — SettingsRow
// или SettingsContent.
func NewSettingsBlock(title string, rows ...fyne.CanvasObject) *SettingsBlock {
	b := &SettingsBlock{title: NewLabel(title), note: NewNote(""), rows: rows}
	b.note.SizeName = theme.SizeNameCaptionText
	b.note.Hidden = true
	b.title.TextStyle.Bold = true
	b.title.Importance = widget.LowImportance
	b.title.Hidden = title == ""
	b.ExtendBaseWidget(b)
	return b
}

// NewSwitchRow — строка с переключателем.
func NewSwitchRow(name, note string, changed func(bool)) (*SettingsRow, *Switch) {
	sw := NewSwitch(changed)
	return NewSettingsRow(name, note, sw), sw
}

// WithNote — пояснение ко всему блоку, под заголовком.
func (b *SettingsBlock) WithNote(text string) *SettingsBlock {
	b.note.Text = text
	b.note.Hidden = text == ""
	return b
}

// CreateRenderer implements fyne.Widget.
func (b *SettingsBlock) CreateRenderer() fyne.WidgetRenderer {
	r := &settingsBlockRenderer{b: b, card: canvas.NewRectangle(nil)}
	r.objects = append(r.objects, b.title, b.note, r.card)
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
	var h float32
	if r.b.title.Visible() {
		h = r.b.title.MinSize().Height
	}
	if r.b.note.Visible() {
		h += r.b.note.MinSize().Height
		if r.b.title.Visible() {
			h -= settingsTextOverlap()
		}
	}
	return h
}

// rowVisible — видна ли строка; SettingsContent прячется вместе с содержимым.
func rowVisible(row fyne.CanvasObject) bool {
	if c, ok := row.(*fyne.Container); ok {
		if _, content := c.Layout.(settingsContentLayout); content && !c.Objects[0].Visible() {
			return false
		}
	}
	return row.Visible()
}

// settingsTextOverlap прижимает пояснение к имени: поля двух надписей между
// ними накладываются.
func settingsTextOverlap() float32 { return 2*theme.InnerPadding() - 2 }

func (r *settingsBlockRenderer) MinSize() fyne.Size {
	var out fyne.Size
	for _, row := range r.b.rows {
		if !rowVisible(row) {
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
	x := settingsRowInset - theme.InnerPadding()
	width, noteY := size.Width-2*x, float32(0)
	if r.b.title.Visible() {
		r.b.title.Move(fyne.NewPos(x, 0))
		r.b.title.Resize(fyne.NewSize(width, r.b.title.MinSize().Height))
		noteY = r.b.title.Size().Height - settingsTextOverlap()
	}
	if r.b.note.Visible() {
		r.b.note.Move(fyne.NewPos(x, noteY))
		r.b.note.Resize(fyne.NewSize(width, r.b.note.Size().Height))
		r.b.note.Resize(fyne.NewSize(width, r.b.note.MinSize().Height))
	}
	y := r.titleHeight()
	top, first := y, true
	for i, row := range r.b.rows {
		line := r.lines[i]
		line.Hidden = first || !rowVisible(row)
		if !rowVisible(row) {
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
	wide    fyne.CanvasObject // поле под именем во всю ширину
	reset   *RowButton
	changed bool
	hovered bool
	width   float32 // ширина последней раскладки
}

var (
	_ fyne.Tappable     = (*SettingsRow)(nil)
	_ desktop.Hoverable = (*SettingsRow)(nil)
)

// NewSettingsRow собирает строку; control может быть nil. Двоеточие в конце
// имени снимается: оно нужно подписи, стоящей вплотную к полю.
func NewSettingsRow(name, note string, control fyne.CanvasObject) *SettingsRow {
	r := &SettingsRow{Name: NewLabel(strings.TrimRight(name, " :：")), Note: NewNote(note)}
	r.Name.Wrapping = fyne.TextWrapWord
	r.Note.SizeName = theme.SizeNameCaptionText
	r.Note.Hidden = note == ""
	r.SetControl(control)
	r.ExtendBaseWidget(r)
	return r
}

// SetControl — управление справа. Ставят до показа строки.
func (r *SettingsRow) SetControl(control fyne.CanvasObject) {
	r.control = control
	if sw, ok := control.(*Switch); ok {
		r.Switch = sw
	}
}

// SetWide — поле под именем во всю ширину: многострочное, набор значений.
// Ставят до показа строки.
func (r *SettingsRow) SetWide(field fyne.CanvasObject) { r.wide = field }

// Wide — поле, заданное SetWide.
func (r *SettingsRow) Wide() fyne.CanvasObject { return r.wide }

// SetReset — кнопка сброса слева от управления. Видна у изменённой настройки
// (SetChanged) и под мышью. Ставят до показа строки.
func (r *SettingsRow) SetReset(icon fyne.Resource, tip string, tapped func()) *RowButton {
	b := &RowButton{row: r}
	b.Icon, b.OnTapped = icon, tapped
	b.Importance = widget.LowImportance
	b.Hidden = true
	b.ExtendBaseWidget(b)
	b.SetToolTip(tip)
	r.reset = b
	return b
}

// SetChanged — отличается ли настройка от умолчания.
func (r *SettingsRow) SetChanged(changed bool) {
	if r.changed != changed {
		r.changed = changed
		r.Refresh()
	}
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

// SetEnabled гасит имя вместе с управлением: у пустого поля выключенное почти
// не видно.
func (r *SettingsRow) SetEnabled(enabled bool) {
	if r.Name.Dimmed != !enabled {
		r.Name.Dimmed = !enabled
		r.Name.Refresh()
	}
}

func (r *SettingsRow) setHovered(on bool) {
	if r.hovered == on {
		return
	}
	r.hovered = on
	if r.reset != nil {
		r.Refresh()
	}
}

// MouseIn implements desktop.Hoverable.
func (r *SettingsRow) MouseIn(e *desktop.MouseEvent) {
	r.ToolTipWidget.MouseIn(e)
	r.setHovered(true)
}

// MouseOut implements desktop.Hoverable.
func (r *SettingsRow) MouseOut() {
	r.ToolTipWidget.MouseOut()
	r.setHovered(false)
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
	l := &settingsRowRenderer{r: r}
	l.showReset()
	return l
}

type settingsRowRenderer struct {
	r       *SettingsRow
	objects []fyne.CanvasObject
	parts   [3]fyne.CanvasObject // управление, поле и сброс, из которых собран objects
}

func (l *settingsRowRenderer) showReset() {
	if b := l.r.reset; b != nil {
		b.Hidden = b.Disabled() || !(l.r.changed || l.r.hovered || b.focused)
	}
}

func (l *settingsRowRenderer) controlSize() fyne.Size {
	if l.r.control == nil || !l.r.control.Visible() {
		return fyne.Size{}
	}
	return l.r.control.MinSize()
}

func (l *settingsRowRenderer) resetSize() fyne.Size {
	if l.r.reset == nil {
		return fyne.Size{}
	}
	return l.r.reset.MinSize()
}

// stacked — управлению не хватает места справа, и оно стоит под именем.
func (l *settingsRowRenderer) stacked(control fyne.Size) bool {
	name := settingsNameWidth
	if l.r.Compact {
		name = settingsNameMin
	}
	return control.Width > settingsNarrowControl && l.r.width > 0 &&
		l.r.width-2*settingsRowInset-control.Width-l.resetSize().Width < name
}

// textHeight — имя с пояснением вместе с полями надписей; пояснение
// прижато к имени.
func (l *settingsRowRenderer) textHeight() float32 {
	if !l.r.Name.Visible() {
		return l.r.Note.MinSize().Height
	}
	h := l.r.Name.MinSize().Height
	if l.r.Note.Visible() {
		h += l.r.Note.MinSize().Height - settingsTextOverlap()
	}
	return h
}

func (l *settingsRowRenderer) wideHeight() float32 {
	if l.r.wide == nil {
		return 0
	}
	return l.r.wide.MinSize().Height + 2*theme.Padding()
}

func (l *settingsRowRenderer) MinSize() fyne.Size {
	control := l.controlSize()
	w := fyne.Max(settingsNameMin, control.Width)
	if control.Width <= settingsNarrowControl {
		w = settingsNameMin + control.Width + l.resetSize().Width
	}
	if l.r.wide != nil {
		w = fyne.Max(w, l.r.wide.MinSize().Width)
	}
	return fyne.NewSize(w+2*settingsRowInset, l.lineHeight(control)+l.wideHeight())
}

// lineHeight — высота без поля во всю ширину.
func (l *settingsRowRenderer) lineHeight(control fyne.Size) float32 {
	h := l.textHeight()
	if l.stacked(control) {
		h += control.Height + theme.Padding()
	} else {
		h = fyne.Max(h, control.Height+2*theme.Padding())
	}
	if l.r.wide != nil {
		return h
	}
	return fyne.Max(h, settingsRowHeight)
}

func (l *settingsRowRenderer) Layout(size fyne.Size) {
	l.r.width = size.Width
	control, reset := l.controlSize(), l.resetSize()
	stacked := l.stacked(control)
	x := settingsRowInset - theme.InnerPadding()
	w := size.Width - 2*x - reset.Width
	if !stacked && control.Width > 0 {
		w -= control.Width + theme.Padding()
	}
	for _, text := range []*Label{l.r.Name, l.r.Note} {
		text.Resize(fyne.NewSize(w, text.Size().Height))
		text.Resize(fyne.NewSize(w, text.MinSize().Height))
	}
	line := size.Height - l.wideHeight()
	if l.r.wide != nil {
		l.r.wide.Move(fyne.NewPos(settingsRowInset, line))
		l.r.wide.Resize(fyne.NewSize(size.Width-2*settingsRowInset, l.r.wide.MinSize().Height))
	}
	h := l.textHeight()
	y := (line - h) / 2
	if stacked {
		y = 0
	}
	l.r.Name.Move(fyne.NewPos(x, y))
	noteY := y
	if l.r.Name.Visible() {
		noteY += l.r.Name.Size().Height - settingsTextOverlap()
	}
	l.r.Note.Move(fyne.NewPos(x, noteY))

	right := size.Width - settingsRowInset
	middle := line
	if stacked {
		middle = h
		l.r.control.Resize(control)
		l.r.control.Move(fyne.NewPos(settingsRowInset, h-theme.Padding()))
	} else if control.Width > 0 {
		right -= control.Width
		l.r.control.Resize(control)
		l.r.control.Move(fyne.NewPos(right, (line-control.Height)/2))
	}
	if l.r.reset != nil {
		l.r.reset.Resize(reset)
		l.r.reset.Move(fyne.NewPos(right-reset.Width-theme.Padding()/2, (middle-reset.Height)/2))
	}
}

func (l *settingsRowRenderer) Refresh() {
	l.showReset()
	l.Layout(l.r.Size())
	for _, o := range l.Objects() {
		o.Refresh()
	}
}

// Objects — состав строки на сейчас: управление могли поставить уже после
// первого Refresh (SetChanged, SetNote), и запомненный раньше состав его не
// нарисовал бы.
func (l *settingsRowRenderer) Objects() []fyne.CanvasObject {
	parts := [3]fyne.CanvasObject{l.r.control, l.r.wide}
	if l.r.reset != nil {
		parts[2] = l.r.reset
	}
	if l.objects != nil && parts == l.parts {
		return l.objects
	}
	l.parts = parts
	l.objects = []fyne.CanvasObject{l.r.Name, l.r.Note}
	for _, o := range parts {
		if o != nil {
			l.objects = append(l.objects, o)
		}
	}
	return l.objects
}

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

// FieldWithAction — поле ввода шириной width со значком действия внутри, у
// правого края: так края всех полей и переключателей стоят на одной линии. У
// пароля значок встаёт рядом с глазом. Поле с кнопкой со словами — NewHBox.
//
// Вызывать сразу после создания поля, до SetText: с первой отрисовкой Entry
// запоминает, из чего состоит, и поздний значок на экран не попадёт.
func FieldWithAction(width float32, e *widget.Entry, action *ttwidget.Button) *fyne.Container {
	action.Importance = widget.LowImportance
	if e.ActionItem == nil {
		e.ActionItem = action
	} else {
		e.ActionItem = container.New(layout.NewCustomPaddedHBoxLayout(-theme.InnerPadding()), e.ActionItem, action)
	}
	return FixedWidth(width, e)
}

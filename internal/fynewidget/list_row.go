// File list_row.go — строка списка: одна на все списки лаунчера.
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/uitheme"
)

const (
	listRowHeight  float32 = 46
	listRowInset   float32 = 12 // поле до первого и после последнего объекта
	listRowGap     float32 = 8
	listRowSwitch  float32 = 10 // просвет слева от переключателя сверх обычного
	listRowLead    float32 = 26 // колонка значка: одна у всех, имена стоят ровно
	listRowIcon    float32 = 18
	listRowGrip    float32 = 14
	listRowMinText float32 = 90
	listRowBar     float32 = 3
	listRowMark    float32 = 13 // значок внутри подробностей
)

// RowPart — кусок текста строки.
type RowPart struct {
	Text string
	// Icon — значок перед текстом (только в подробностях); с ним текст может
	// быть пустым, и точка-разделитель перед куском не ставится.
	Icon fyne.Resource
	// Color — имя цвета темы; "" — обычный для этого места.
	Color fyne.ThemeColorName
	// Tapped — что делает нажатие; nil — нажимается вся строка.
	Tapped func()
	// ToolTip — подсказка; "" — подсказка строки.
	ToolTip string
}

// ListRow — строка списка: значок или флаг, имя, одна строка подробностей,
// справа то, что видно всегда. Кнопки действий видны под мышью, у выделенной
// строки и когда до строки дошли с клавиатуры.
//
// Строку можно переиспользовать (widget.List): все Set… вызывают при каждой
// привязке, затем один раз Refresh.
type ListRow struct {
	ttwidget.ToolTipWidget

	// OnTapped — нажатие по строке; mods — клавиши в момент нажатия.
	OnTapped func(mods fyne.KeyModifier)
	// OnTappedAside — нажатие рядом с тем, что видно всегда (промах мимо
	// переключателя); nil — то же, что OnTapped.
	OnTappedAside func()
	// OnSecondary — правая кнопка мыши.
	OnSecondary func(*fyne.PointEvent)
	// ToolTip — подсказка строки там, где у куска текста нет своей.
	ToolTip string

	// Selected — выделена: рамка. Used — используется: синяя тень слева.
	// Off — выключена: текст приглушён.
	Selected, Used, Off bool
	// HoverOnly — выделение кнопок действий не открывает: выделено несколько
	// строк, и действие у каждой читалось бы как общее.
	HoverOnly bool

	icon     fyne.Resource
	lead     RowPart // подсказка и нажатие значка
	name     string
	mark     string
	details  []RowPart
	value    RowPart
	valueMin float32

	actions []*RowButton
	always  []fyne.CanvasObject
	// leadAction — одна из actions, стоит на месте значка.
	leadAction *RowButton
	stale      bool // данные новее рисунка, см. listRowRenderer.update
	// busy — колесо на месте значка; nil — у строки его ещё не было.
	busy   *widget.Activity
	busyOn bool
	grip   *DragHandle

	hovered, focused bool
	region           int // над чем мышь: см. regionAt
	mods             fyne.KeyModifier
	draw             *listRowRenderer
}

var (
	_ fyne.Tappable          = (*ListRow)(nil)
	_ fyne.SecondaryTappable = (*ListRow)(nil)
	_ fyne.Focusable         = (*ListRow)(nil)
	_ desktop.Mouseable      = (*ListRow)(nil)
	_ desktop.Hoverable      = (*ListRow)(nil)
	_ desktop.Cursorable     = (*ListRow)(nil)
)

// NewListRow — пустая строка.
func NewListRow() *ListRow {
	r := &ListRow{region: rowRegionNone}
	r.ExtendBaseWidget(r)
	return r
}

// SetName — значок (nil — строка без колонки значка) и имя целиком; mark —
// слово синим за именем («In use»).
func (r *ListRow) SetName(icon fyne.Resource, name, mark string) {
	r.icon, r.name, r.mark = icon, name, mark
	r.stale = true
}

// SetLead — подсказка и нажатие значка (или эмодзи на его месте).
func (r *ListRow) SetLead(tip string, tapped func()) {
	r.lead = RowPart{ToolTip: tip, Tapped: tapped}
}

// SetBusy — вместо значка крутится колесо: со строкой что-то делается.
func (r *ListRow) SetBusy(on bool) {
	if r.busyOn == on {
		return
	}
	r.busyOn, r.stale = on, true
	if r.busy == nil {
		r.busy = widget.NewActivity()
		r.partsChanged()
	}
	if on {
		r.busy.Show()
		r.busy.Start()
	} else {
		r.busy.Stop()
		r.busy.Hide()
	}
}

// SetServer — имя сервера целиком, вместе с его флагами и эмодзи: слева у всех
// серверов один значок. У группы своя SetName со значком режима.
func (r *ListRow) SetServer(name, mark string) {
	r.SetName(icons.Remote, name, mark)
	r.ToolTip = name
}

// SetDetails — строка подробностей; куски разделяет точка. Пустые куски
// пропускаются.
func (r *ListRow) SetDetails(parts ...RowPart) {
	r.details, r.stale = r.details[:0], true
	for _, p := range parts {
		if p.Text != "" || p.Icon != nil {
			r.details = append(r.details, p)
		}
	}
}

// SetValue — число справа (задержка); minWidth держит колонку ровной.
func (r *ListRow) SetValue(value RowPart, minWidth float32) {
	r.value, r.valueMin, r.stale = value, minWidth, true
}

// AddAction — кнопка действия. Вызывается при создании строки; что она делает
// и видна ли, меняют у возвращённой кнопки (OnTapped, Unavailable).
func (r *ListRow) AddAction(text string, icon fyne.Resource, tip string, tapped func()) *RowButton {
	b := &RowButton{row: r}
	b.Text, b.Icon, b.OnTapped = text, icon, tapped
	if text == "" {
		b.Importance = widget.LowImportance
	}
	b.Hidden = true
	b.ExtendBaseWidget(b)
	b.SetToolTip(tip)
	r.actions = append(r.actions, b)
	r.partsChanged()
	return b
}

// AddLeadAction — главное действие строки на месте её значка: значок уступает
// ему, когда видны кнопки. text — подсказка и имя в меню.
func (r *ListRow) AddLeadAction(icon fyne.Resource, text string, tapped func()) *RowButton {
	b := r.AddAction("", icon, text, tapped)
	r.leadAction = b
	return b
}

// AddAlways — управление справа, видимое всегда: переключатель, выбор.
func (r *ListRow) AddAlways(objects ...fyne.CanvasObject) {
	for _, o := range objects {
		if s, ok := o.(*Switch); ok {
			s.onHover = r.setHovered
		}
		r.always = append(r.always, o)
	}
	r.partsChanged()
}

// partsChanged — состав строки другой, а нарисовать её уже могли: Refresh до
// первого показа тоже создаёт рисунок.
func (r *ListRow) partsChanged() {
	if r.draw != nil {
		r.draw.objects = nil
	}
}

// SetGrip — ручка порядка; видна вместе с действиями.
func (r *ListRow) SetGrip(h *DragHandle) {
	h.onHover = r.setHovered
	h.Hidden = true
	r.grip = h
	r.partsChanged()
}

// actionsVisible — видны ли сейчас кнопки действий.
func (r *ListRow) actionsVisible() bool {
	if r.hovered || r.focused || r.Selected && !r.HoverOnly {
		return true
	}
	for _, b := range r.actions {
		if b.focused {
			return true
		}
	}
	return false
}

// Hover — мышь вошла в строку или вышла из неё. Зовёт и то, что стоит в строке
// и забирает мышь себе (выбор направления).
func (r *ListRow) Hover(on bool) { r.setHovered(on) }

func (r *ListRow) setHovered(on bool) {
	if r.hovered == on {
		return
	}
	r.hovered = on
	r.Refresh()
}

// ResetHover забывает о мыши: строку списка отдали другому элементу.
func (r *ListRow) ResetHover() { r.hovered = false }

// Куски строки, которые нажимаются и подсказывают сами. Деталь i — это i.
const (
	rowRegionNone  = -1
	rowRegionValue = -2
	rowRegionLead  = -3
)

func (r *ListRow) part(region int) *RowPart {
	switch {
	case region == rowRegionValue:
		return &r.value
	case region == rowRegionLead:
		return &r.lead
	case region >= 0 && region < len(r.details):
		return &r.details[region]
	}
	return nil
}

// regionAt — кусок текста под точкой.
func (r *ListRow) regionAt(p fyne.Position) int {
	if r.draw == nil {
		return rowRegionNone
	}
	in := func(o fyne.CanvasObject, grow float32) bool {
		a, s := o.Position(), o.Size()
		return o.Visible() && p.X >= a.X-grow && p.X < a.X+s.Width+grow && p.Y >= a.Y-grow && p.Y < a.Y+s.Height+grow
	}
	if r.value.Text != "" && in(r.draw.value, listRowGap) {
		return rowRegionValue
	}
	if in(r.draw.icon, 4) {
		return rowRegionLead
	}
	for i := range r.details {
		if i < len(r.draw.details) && (in(r.draw.details[i], 0) || in(r.draw.marks[i], 2)) {
			return i
		}
	}
	return rowRegionNone
}

// MouseIn implements desktop.Hoverable.
func (r *ListRow) MouseIn(e *desktop.MouseEvent) {
	r.setHovered(true)
	r.point(e, true)
}

// MouseMoved implements desktop.Hoverable.
func (r *ListRow) MouseMoved(e *desktop.MouseEvent) { r.point(e, false) }

// MouseOut implements desktop.Hoverable.
func (r *ListRow) MouseOut() {
	r.region = rowRegionNone
	r.ToolTipWidget.MouseOut()
	r.setHovered(false)
}

// point ведёт подсказку за мышью: у кусков текста она своя.
func (r *ListRow) point(e *desktop.MouseEvent, entered bool) {
	region := r.regionAt(e.Position)
	if region == r.region && !entered {
		r.ToolTipWidget.MouseMoved(e)
		return
	}
	r.region = region
	tip := r.ToolTip
	if p := r.part(region); p != nil && p.ToolTip != "" {
		tip = p.ToolTip
	}
	r.ToolTipWidget.MouseOut()
	r.SetToolTip(tip)
	r.ToolTipWidget.MouseIn(e)
}

// Cursor implements desktop.Cursorable.
func (r *ListRow) Cursor() desktop.Cursor {
	if p := r.part(r.region); p != nil && p.Tapped != nil {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}

// MouseDown запоминает клавиши: к отпусканию кнопки их могут уже отпустить.
func (r *ListRow) MouseDown(e *desktop.MouseEvent) { r.mods = e.Modifier }

// MouseUp implements desktop.Mouseable.
func (r *ListRow) MouseUp(*desktop.MouseEvent) {}

// Tapped implements fyne.Tappable.
//
// Подсказка снимается сразу: нажатие часто меняет список, и строка исчезает,
// не дождавшись MouseOut.
func (r *ListRow) Tapped(e *fyne.PointEvent) {
	r.ToolTipWidget.MouseOut()
	mods := r.mods
	r.mods = 0
	if p := r.part(r.regionAt(e.Position)); p != nil && p.Tapped != nil {
		p.Tapped()
		return
	}
	if r.OnTappedAside != nil && r.draw != nil && e.Position.X >= r.draw.alwaysX {
		r.OnTappedAside()
		return
	}
	if r.OnTapped != nil {
		r.OnTapped(mods)
	}
}

// TappedSecondary implements fyne.SecondaryTappable.
func (r *ListRow) TappedSecondary(e *fyne.PointEvent) {
	r.ToolTipWidget.MouseOut()
	if r.OnSecondary != nil {
		r.OnSecondary(e)
	}
}

// FocusGained implements fyne.Focusable.
func (r *ListRow) FocusGained() { r.focused = true; r.Refresh() }

// FocusLost implements fyne.Focusable.
func (r *ListRow) FocusLost() { r.focused = false; r.Refresh() }

// TypedRune implements fyne.Focusable.
func (r *ListRow) TypedRune(rune) {}

// TypedKey — Enter и пробел работают как нажатие.
func (r *ListRow) TypedKey(e *fyne.KeyEvent) {
	switch e.Name {
	case fyne.KeyReturn, fyne.KeyEnter, fyne.KeySpace:
		if r.OnTapped != nil {
			r.OnTapped(0)
		}
	}
}

// RowButton — кнопка действия строки: наведение на неё не гасит строку.
type RowButton struct {
	ttwidget.Button
	// Unavailable — у этого элемента действия нет: кнопка не появляется.
	Unavailable bool
	// Pinned — видна всегда, а не только под мышью: без неё элемент не работает.
	Pinned bool
	// MenuText — имя в меню правой кнопки; "" — надпись, без неё подсказка.
	MenuText string

	row     actionRow
	focused bool
}

// actionRow — строка, под мышью у которой видны её кнопки.
type actionRow interface {
	setHovered(bool)
	Refresh()
}

// MouseIn implements desktop.Hoverable.
func (b *RowButton) MouseIn(e *desktop.MouseEvent) {
	b.Button.MouseIn(e)
	b.row.setHovered(true)
}

// MouseOut implements desktop.Hoverable.
func (b *RowButton) MouseOut() {
	b.Button.MouseOut()
	b.row.setHovered(false)
}

// FocusGained implements fyne.Focusable.
func (b *RowButton) FocusGained() {
	b.focused = true
	b.Button.FocusGained()
	b.row.Refresh()
}

// FocusLost implements fyne.Focusable.
func (b *RowButton) FocusLost() {
	b.focused = false
	b.Button.FocusLost()
	b.row.Refresh()
}

// CreateRenderer implements fyne.Widget.
func (r *ListRow) CreateRenderer() fyne.WidgetRenderer {
	d := &listRowRenderer{
		r:     r,
		back:  canvas.NewRectangle(nil),
		shade: canvas.NewHorizontalGradient(nil, nil),
		bar:   canvas.NewRectangle(nil),
		icon:  canvas.NewImageFromResource(nil),
		name:  canvas.NewText("", nil),
		mark:  canvas.NewText("", nil),
		value: canvas.NewText("", nil),
	}
	d.icon.FillMode = canvas.ImageFillContain
	d.value.Alignment = fyne.TextAlignTrailing
	r.draw = d
	d.update()
	return d
}

type listRowRenderer struct {
	r                 *ListRow
	back, bar         *canvas.Rectangle
	shade             *canvas.LinearGradient
	icon              *canvas.Image
	name, mark, value *canvas.Text
	details           []*canvas.Text  // текст с разделителем впереди, ужатый по ширине
	marks             []*canvas.Image // marks[i] — значок куска i
	objects           []fyne.CanvasObject
	alwaysX           float32 // левый край того, что видно всегда
}

func (d *listRowRenderer) color(name fyne.ThemeColorName) color.Color {
	return d.r.Theme().Color(name, fyne.CurrentApp().Settings().ThemeVariant())
}

// tint — цвет темы с прозрачностью.
func (d *listRowRenderer) tint(name fyne.ThemeColorName, alpha uint8) color.Color {
	c := color.NRGBAModel.Convert(d.color(name)).(color.NRGBA)
	c.A = alpha
	return c
}

// update переносит состояние строки в её рисунок; размеры считает Layout.
func (d *listRowRenderer) update() {
	r, th := d.r, d.r.Theme()
	r.stale = false
	radius := th.Size(theme.SizeNameSelectionRadius)

	d.back.CornerRadius = radius
	d.back.StrokeWidth = 0
	d.back.FillColor = color.Transparent
	switch {
	case r.Used:
		d.back.FillColor = d.tint(theme.ColorNamePrimary, 0x1c)
	case r.Selected || r.hovered:
		// Слабее ColorNameHover: на ней края кнопок строки терялись бы.
		d.back.FillColor = d.tint(theme.ColorNameForeground, 0x0a)
	}
	if r.Selected || r.focused {
		d.back.StrokeWidth = 1
		d.back.StrokeColor = d.color(theme.ColorNameInputBorder)
		if r.Used {
			d.back.StrokeColor = d.tint(theme.ColorNamePrimary, 0xb0)
		}
	}
	d.back.Hidden = d.back.FillColor == color.Transparent && d.back.StrokeWidth == 0
	d.shade.StartColor = d.tint(theme.ColorNamePrimary, 0x58)
	d.shade.EndColor = d.tint(theme.ColorNamePrimary, 0)
	d.bar.FillColor = d.color(theme.ColorNamePrimary)
	d.shade.Hidden, d.bar.Hidden = !r.Used, !r.Used

	d.icon.Resource = r.icon
	if themed, ok := r.icon.(fyne.ThemedResource); ok && themed.ThemeColorName() == theme.ColorNameForeground {
		d.icon.Resource = theme.NewColoredResource(r.icon, uitheme.ColorMuted)
	}
	d.icon.Hidden = r.icon == nil || r.busyOn

	text, muted := theme.ColorNameForeground, uitheme.ColorMuted
	if r.Off {
		text, muted = uitheme.ColorMuted, theme.ColorNameDisabled
	}
	pick := func(p RowPart, def fyne.ThemeColorName) color.Color {
		if p.Color != "" {
			return d.color(p.Color)
		}
		return d.color(def)
	}
	size, small := th.Size(theme.SizeNameText), th.Size(theme.SizeNameCaptionText)
	d.name.TextSize, d.name.TextStyle.Bold, d.name.Color = size, true, d.color(text)
	d.mark.Text, d.mark.TextSize, d.mark.TextStyle.Bold = r.mark, small, true
	d.mark.Color, d.mark.Hidden = d.color(theme.ColorNameHyperlink), r.mark == ""
	d.value.Text, d.value.TextSize, d.value.TextStyle.Bold = r.value.Text, size, true
	d.value.Color, d.value.Hidden = pick(r.value, muted), r.value.Text == ""

	for len(d.details) < len(r.details) {
		d.details = append(d.details, canvas.NewText("", nil))
		mark := canvas.NewImageFromResource(nil)
		mark.FillMode = canvas.ImageFillContain
		d.marks = append(d.marks, mark)
		d.objects = nil
	}
	for i, t := range d.details {
		t.Hidden = i >= len(r.details)
		d.marks[i].Hidden = t.Hidden || r.details[i].Icon == nil
		if !t.Hidden {
			t.TextSize, t.Color = small, pick(r.details[i], muted)
			d.marks[i].Resource = r.details[i].Icon
		}
	}

	visible := r.actionsVisible()
	for _, b := range r.actions {
		b.Hidden = b.Unavailable || !visible && !b.Pinned
	}
	if r.leadAction != nil && !r.leadAction.Hidden {
		d.icon.Hidden = true
	}
	if r.grip != nil {
		r.grip.Hidden = !visible
	}
}

func (d *listRowRenderer) valueWidth() float32 {
	if d.value.Hidden {
		return 0
	}
	return fyne.Max(d.r.valueMin, d.value.MinSize().Width)
}

// leadWidth — колонка значка вместе с отступом; без значка её нет.
func (d *listRowRenderer) leadWidth() float32 {
	if d.r.icon == nil && !d.r.busyOn {
		return 0
	}
	return listRowLead + listRowGap
}

func (d *listRowRenderer) MinSize() fyne.Size {
	h := listRowHeight
	lines := fyne.MeasureText("M", theme.TextSize(), fyne.TextStyle{Bold: true}).Height +
		fyne.MeasureText("M", theme.CaptionTextSize(), fyne.TextStyle{}).Height
	h = fyne.Max(h, lines+theme.InnerPadding())
	var always float32
	for _, o := range d.r.always {
		if o.Visible() {
			always += o.MinSize().Width + theme.Padding() + switchGap(o)
		}
	}
	for _, b := range d.r.actions {
		if b.Pinned && !b.Unavailable {
			always += b.MinSize().Width + theme.Padding()
		}
	}
	// Остальные действия в минимум не входят: они ложатся на место текста.
	lead := d.leadWidth()
	if d.r.icon == nil {
		lead = 0 // колесо приходит и уходит: окно из-за него не раздвигается
	}
	return fyne.NewSize(2*listRowInset+lead+listRowMinText+always+d.valueWidth(), h)
}

func (d *listRowRenderer) Layout(size fyne.Size) {
	// Строку могут разложить раньше её Refresh: блок раскладывает строки сразу,
	// как только сменились их данные, а рисунки новых частей заводит update.
	if d.r.stale {
		d.update()
	}
	d.back.Resize(size)
	d.bar.Move(fyne.NewPos(0, 6))
	d.bar.Resize(fyne.NewSize(listRowBar, size.Height-12))
	d.bar.CornerRadius = listRowBar / 2
	d.shade.Move(fyne.NewPos(listRowBar, 1))
	d.shade.Resize(fyne.NewSize(size.Width*0.6, size.Height-2))

	if g := d.r.grip; g != nil {
		g.Move(fyne.NewPos(0, 0))
		g.Resize(fyne.NewSize(listRowGrip, size.Height))
	}
	x := listRowInset
	d.icon.Move(fyne.NewPos(x+(listRowLead-listRowIcon)/2, (size.Height-listRowIcon)/2))
	d.icon.Resize(fyne.NewSquareSize(listRowIcon))
	if d.r.busy != nil {
		d.r.busy.Move(d.icon.Position())
		d.r.busy.Resize(d.icon.Size())
	}
	if b := d.r.leadAction; b != nil {
		m := b.MinSize()
		b.Move(fyne.NewPos(x+(listRowLead-m.Width)/2, (size.Height-m.Height)/2))
		b.Resize(m)
	}
	x += d.leadWidth()

	right := size.Width - listRowInset
	place := func(o fyne.CanvasObject) {
		if !o.Visible() {
			return
		}
		m := o.MinSize()
		right -= m.Width
		o.Move(fyne.NewPos(right, (size.Height-m.Height)/2))
		o.Resize(m)
		right -= theme.Padding() + switchGap(o)
	}
	for i := len(d.r.always) - 1; i >= 0; i-- {
		place(d.r.always[i])
	}
	d.alwaysX = right
	if !d.value.Hidden {
		w, h := d.valueWidth(), d.value.MinSize().Height
		right -= w
		d.value.Move(fyne.NewPos(right, (size.Height-h)/2))
		d.value.Resize(fyne.NewSize(w, h))
		right -= listRowGap
	}
	for i := len(d.r.actions) - 1; i >= 0; i-- {
		if d.r.actions[i] != d.r.leadAction {
			place(d.r.actions[i])
		}
	}

	width := fyne.Max(right-x, 0)
	nameH := fyne.MeasureText("M", d.name.TextSize, d.name.TextStyle).Height
	detailH := fyne.MeasureText("M", theme.CaptionTextSize(), fyne.TextStyle{}).Height
	top := (size.Height - nameH - detailH) / 2
	if len(d.r.details) == 0 {
		top = (size.Height - nameH) / 2
	}
	markW := float32(0)
	if !d.mark.Hidden {
		markW = d.mark.MinSize().Width + listRowGap
	}
	setFitted(d.name, d.r.name, width-markW)
	nameW := d.name.MinSize().Width
	d.name.Move(fyne.NewPos(x, top))
	d.name.Resize(fyne.NewSize(nameW, nameH))
	d.mark.Move(fyne.NewPos(x+nameW+listRowGap, top+(nameH-d.mark.MinSize().Height)/2+1))
	d.mark.Resize(d.mark.MinSize())

	at, left := x, width
	for i, p := range d.r.details {
		t := d.details[i]
		text := p.Text
		switch m := d.marks[i]; {
		case p.Icon != nil:
			if i > 0 {
				at, left = at+listRowGap, left-listRowGap
			}
			m.Hidden = left < listRowMark
			m.Move(fyne.NewPos(at, top+nameH+(detailH-listRowMark)/2))
			m.Resize(fyne.NewSquareSize(listRowMark))
			at, left = at+listRowMark+4, left-listRowMark-4
		case i > 0 && d.r.details[i-1].Text != "":
			text = " · " + text
		}
		setFitted(t, text, left)
		w := float32(0)
		if t.Text != "" {
			w = t.MinSize().Width
		}
		t.Move(fyne.NewPos(at, top+nameH))
		t.Resize(fyne.NewSize(w, detailH))
		at, left = at+w, left-w
	}
}

// switchGap — переключатель стоит отдельно от того, что слева: вплотную к
// выбору или кнопке его легко принять за их часть и нажать мимо.
func switchGap(o fyne.CanvasObject) float32 {
	if _, ok := o.(*Switch); ok {
		return listRowSwitch
	}
	return 0
}

// setFitted — новый текст перерисовывается, только если он другой: иначе при
// растягивании окна на экране остался бы прежний.
func setFitted(t *canvas.Text, s string, width float32) {
	if fitted := fitText(s, width, t.TextSize, t.TextStyle); fitted != t.Text {
		t.Text = fitted
		t.Refresh()
	}
}

// fitText обрезает текст по ширине, с многоточием.
func fitText(s string, width, size float32, style fyne.TextStyle) string {
	if s == "" || fyne.MeasureText(s, size, style).Width <= width {
		return s
	}
	runes := []rune(s)
	lo, hi := 0, len(runes)-1 // сколько знаков помещается вместе с «…»
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fyne.MeasureText(string(runes[:mid])+"…", size, style).Width <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ""
	}
	return string(runes[:lo]) + "…"
}

func (d *listRowRenderer) Refresh() {
	d.update()
	d.Layout(d.r.Size())
	for _, o := range d.Objects() {
		o.Refresh()
	}
	canvas.Refresh(d.r)
}

func (d *listRowRenderer) Objects() []fyne.CanvasObject {
	if d.objects != nil {
		return d.objects
	}
	d.objects = []fyne.CanvasObject{d.back, d.shade, d.bar, d.icon, d.name, d.mark, d.value}
	for i, t := range d.details {
		d.objects = append(d.objects, t, d.marks[i])
	}
	if d.r.busy != nil {
		d.objects = append(d.objects, d.r.busy)
	}
	if d.r.grip != nil {
		d.objects = append(d.objects, d.r.grip)
	}
	d.objects = append(d.objects, d.r.always...)
	for _, b := range d.r.actions {
		d.objects = append(d.objects, b)
	}
	return d.objects
}

func (d *listRowRenderer) Destroy() {}

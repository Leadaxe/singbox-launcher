// Package treepick — выбор цели двухуровневым деревом (кнопка + окно выбора
// с поиском, modal.go):
// detour источника (SPEC 118/182) и цель правила / detour DNS-сервера
// (SPEC 205). Вынесен из tabs, чтобы им пользовалось и окно правила
// (пакет dialogs, который tabs импортирует).
package treepick

import (
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"fyne.io/fyne/v2/layout"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// detourTreePicker — выбор цели detour двухуровневым деревом: кнопка с
// подписью текущего выбора открывает окно выбора с поиском, где «без detour»
// стоит первым, а цели разложены по веткам «Направления», «Группы свёртки»
// и «Узлы».
//
// Плоский Select смешивал группы и узлы в одну простыню, и отличал их только
// маркер «» » перед узлом. Принадлежность теперь показывает ветка.
//
// Список — плоский, строки с отступом, а не widget.Tree: стрелки дерева
// Fyne рисуются треугольниками в полный размер иконки и не настраиваются.
// Здесь у веток тонкий уголок, у выбора — галка, обе по IconSize.
//
// Ключи опций те же, что отдаёт DetourOptionsWithNodes (у узлов — с
// маркером), поэтому обработчик выбора у окна не меняется.
type Picker struct {
	win      fyne.Window
	none     string
	options  []string
	choices  map[string]wizardbusiness.DetourChoice
	selected string
	// OnChanged — выбор пользователя (не зовётся из SetOptions/SetSelected).
	OnChanged func(string)

	// OnOpen — вместо дерева открыть своё окно выбора (ShowRows) на холсте поля.
	OnOpen func(cnv fyne.Canvas)

	// Title — заголовок окна выбора (пусто — без заголовка).
	Title string
	// OnHover — мышь вошла в поле или вышла: строка списка под ним остаётся
	// подсвеченной.
	OnHover func(bool)

	btn    *pickerButton
	label  *fynewidget.IconLabel
	veil   *canvas.Rectangle // погашенный вид, см. Disable
	widget fyne.CanvasObject
	modal  *Modal
	// sizer — ширина по самой длинной подписи (NewFit): как у Select в
	// строке, где пикеру никто не задаёт ширину.
	sizer *canvas.Rectangle
}

// fitMaxWidth — потолок ширины NewFit: длинное имя обрезается, а не
// раздувает строку.
const fitMaxWidth = 170

// NewFit — пикер, который сам держит ширину по самой длинной подписи опций
// (для строк в HBox, где Select раньше давал её сам).
func NewFit(win fyne.Window, none string) *Picker {
	p := New(win, none)
	p.sizer = canvas.NewRectangle(color.Transparent)
	p.widget = container.NewStack(p.sizer, p.widget)
	return p
}

func (p *Picker) fit() {
	if p.sizer == nil {
		return
	}
	var w float32
	// Выбранного может не быть среди опций (пропавшая цель с пометкой).
	texts := append([]string{p.none, p.selected}, p.options...)
	for _, o := range texts {
		if o == "" {
			continue
		}
		tw := fyne.MeasureText(p.display(o), theme.TextSize(), fyne.TextStyle{}).Width
		if p.mark(o) != nil {
			tw += theme.IconInlineSize() + theme.Padding()
		}
		if tw > w {
			w = tw
		}
	}
	w += 2*IconSize + 6*theme.Padding()
	if w > fitMaxWidth {
		w = fitMaxWidth
	}
	p.sizer.SetMinSize(fyne.NewSize(w, 0))
}

// SetWindow — окно выбора, если пикер создан раньше окна.
func (p *Picker) SetWindow(w fyne.Window) { p.win = w }

// Widget — объект для раскладки.
func (p *Picker) Widget() fyne.CanvasObject { return p.widget }

// Selected — текущий выбор (ключ опции).
func (p *Picker) Selected() string { return p.selected }

// SetSelected — выбор без OnChanged.
func (p *Picker) SetSelected(opt string) {
	p.selected = opt
	p.showSelected()
}

// showSelected — подпись закрытого поля.
func (p *Picker) showSelected() { p.label.Set(p.mark(p.selected), p.display(p.selected)) }

// Enable / Disable — как у Select: погашенная кнопка окно выбора не открывает.
// Подпись и уголок лежат поверх кнопки, и тема их вместе с ней не гасит, поэтому
// погашенный пикер прикрыт полупрозрачным фоном: текст виден, но приглушён.
func (p *Picker) Enable() {
	p.btn.Enable()
	p.veil.Hide()
}

func (p *Picker) Disable() {
	p.btn.Disable()
	r, g, b, _ := theme.Color(theme.ColorNameBackground).RGBA()
	p.veil.FillColor = color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0x99}
	p.veil.Show()
	p.veil.Refresh()
	p.hide()
}

// Disabled — погашен ли пикер.
func (p *Picker) Disabled() bool { return p.btn.Disabled() }

// detourTreeRow — строка окна выбора: ветка или опция (лист).
type treeRow struct {
	branch string // ≠ "" — строка-ветка (её ключ, branchKey)
	opt    string // ключ опции: лист или ветка, которая выбирается сама (Head)
	// header — при поиске: ветка стоит заголовком совпавших листьев, сама не
	// совпала.
	header bool
	// nested — лист внутри ветки, которая выбирается сама: на ступень правее неё.
	nested bool
	// chips — блокирующие цели (block-out, reject, drop) одной строкой тегов:
	// каждая выбирается сама.
	chips []string
}

// branchKey — ключ ветки: вид цели, а у узла папки — своя ветка на папку.
func branchKey(c wizardbusiness.DetourChoice) string {
	if c.Kind == wizardbusiness.DetourKindFolder {
		return "folder:" + c.Branch
	}
	return kindKey(c.Kind)
}

func kindKey(k wizardbusiness.DetourKind) string { return "kind:" + strconv.Itoa(int(k)) }

// folderMark — значок папки в начале строки.
const folderMark = "\U0001F4C1 "

const (
	// IconSize — уголки и галка: мельче штатной иконки строки.
	IconSize = 14
)

// Уголки — Material chevron_right / expand_more: заливка, а не обводка,
// чтобы тема перекрашивала их так же, как штатные иконки.
var (
	ChevronRight = icons.Colored(icons.ChevronRight, theme.ColorNamePlaceHolder)
	ChevronDown  = icons.Colored(icons.ChevronDown, theme.ColorNamePlaceHolder)
	Check        = theme.NewPrimaryThemedResource(icons.Check)
)

// arrowTap — нажатие на уголок строки, которая сама выбирается: раскрыть папку,
// не выбирая её.
type arrowTap struct {
	widget.BaseWidget
	tapped func()
}

func newArrowTap() *arrowTap {
	a := &arrowTap{}
	a.ExtendBaseWidget(a)
	a.Hide()
	return a
}

// Tapped implements fyne.Tappable.
func (a *arrowTap) Tapped(*fyne.PointEvent) {
	if a.tapped != nil {
		a.tapped()
	}
}

// CreateRenderer implements fyne.Widget.
func (a *arrowTap) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

// arrowArea — область нажатия шире самого уголка: промах выбрал бы папку и закрыл
// окно.
type arrowArea struct{}

func (arrowArea) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	pad := theme.Padding()
	for _, o := range objs {
		o.Move(fyne.NewPos(-2*pad, 0))
		o.Resize(fyne.NewSize(size.Width+3*pad, size.Height))
	}
}

func (arrowArea) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

// SmallIcon — иконка фиксированного размера, по центру по вертикали.
func SmallIcon(res fyne.Resource) (*fynewidget.Icon, fyne.CanvasObject) {
	icon := fynewidget.NewIcon(res)
	return icon, container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(IconSize), icon))
}

// New — пикер; none — строка «без выбора» (пусто — её нет).
func New(win fyne.Window, none string) *Picker {
	p := &Picker{win: win, none: none, selected: none}
	// Подпись — отдельной меткой с обрезкой поверх кнопки без текста: текст
	// самой кнопки не обрезается, и длинное имя узла раздувало бы окно.
	p.label = fynewidget.NewIconLabel(nil, none)
	p.label.Label.Truncation = fyne.TextTruncateEllipsis
	p.btn = &pickerButton{p: p}
	p.btn.OnTapped = p.show
	p.btn.ExtendBaseWidget(p.btn)
	_, arrow := SmallIcon(ChevronDown)
	arrowBox := container.NewHBox(arrow, Spacer(theme.Padding()))
	p.veil = canvas.NewRectangle(color.Transparent)
	p.veil.Hide()
	p.widget = container.NewStack(p.btn, container.NewBorder(nil, nil, nil, arrowBox, p.label), p.veil)
	return p
}

// pickerButton — кнопка поля; сообщает пикеру о мыши.
type pickerButton struct {
	widget.Button
	p *Picker
}

// MouseIn implements desktop.Hoverable.
func (b *pickerButton) MouseIn(e *desktop.MouseEvent) {
	b.Button.MouseIn(e)
	if b.p.OnHover != nil {
		b.p.OnHover(true)
	}
}

// MouseOut implements desktop.Hoverable.
func (b *pickerButton) MouseOut() {
	b.Button.MouseOut()
	if b.p.OnHover != nil {
		b.p.OnHover(false)
	}
}

// Spacer — пустое место заданной ширины.
func Spacer(w float32) *canvas.Rectangle {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(w, 0))
	return r
}

// SetOptions — новый набор опций и выбор; onChanged не зовётся.
func (p *Picker) SetOptions(options []string, selected string, choices map[string]wizardbusiness.DetourChoice) {
	p.options = options
	p.choices = choices
	p.selected = selected
	p.showSelected()
	p.fit()
}

// display — подпись опции: в дереве и на кнопке узел идёт без маркера.
func (p *Picker) display(opt string) string {
	c, ok := p.choices[opt]
	if !ok || c.Display == "" {
		return opt
	}
	// Узел папки в закрытом поле — «папка / тег» (Label): сырой тег один не
	// говорит, из какой он папки.
	base := c.Display
	if c.Kind == wizardbusiness.DetourKindFolder && c.Label != "" {
		base = c.Label
	}
	return p.decorate(c, base)
}

// mark — значок опции, которую выбрать нельзя или которой нет: пропавшая цель,
// кольцо; у остальных — nil.
func (p *Picker) mark(opt string) fyne.Resource {
	if c, ok := p.choices[opt]; ok && c.Display != "" && (c.Missing || c.Loop) {
		return icons.Warning
	}
	return nil
}

// decorate — пояснение к подписи: пропавшая цель, кольцо, вид цели. Значок к
// первым двум даёт mark.
func (p *Picker) decorate(c wizardbusiness.DetourChoice, base string) string {
	if c.Missing && c.MissingNote != "" {
		return base + " · " + c.MissingNote
	}
	if c.Missing {
		return base + " " + locale.T("(missing)")
	}
	if c.Loop {
		return base + " · " + locale.T("leads back here")
	}
	if c.Detail != "" {
		_, detail := icons.SplitMark(c.Detail) // в середине строки значка нет, режим — словом
		return base + " · " + detail
	}
	return base
}

// rowText — подпись строки в окне выбора: вид цели стоит отдельной колонкой, узел
// папки — без имени папки (оно в заголовке ветки).
func (p *Picker) rowText(opt string) string {
	c, ok := p.choices[opt]
	if !ok || c.Display == "" {
		return p.display(opt)
	}
	if c.Detail == "" || c.Missing || c.Loop {
		return p.decorate(c, c.Display)
	}
	return c.Display
}

// show — окно выбора с поиском; раскрыта ветка текущего выбора.
func (p *Picker) show() {
	// Холст — тот, на котором стоит кнопка: пикер живёт и в дочерних окнах
	// (правка DNS-сервера, правила), окно задавать не обязательно.
	var cnv fyne.Canvas
	if app := fyne.CurrentApp(); app != nil {
		cnv = app.Driver().CanvasForObject(p.btn)
	}
	if cnv == nil && p.win != nil {
		cnv = p.win.Canvas()
	}
	if cnv == nil {
		return
	}
	if p.OnOpen != nil {
		p.OnOpen(cnv)
		return
	}
	// Ветки по порядку: виды целей, а после корневых узлов — по ветке на
	// папку в порядке опций (решение владельца 11.12.2026). Корневые узлы у
	// detour — Nodes, у цели правила — Servers.
	var branches []string
	for _, k := range []wizardbusiness.DetourKind{wizardbusiness.DetourKindSystem,
		wizardbusiness.DetourKindDirection, wizardbusiness.DetourKindReplaceGroup,
		wizardbusiness.DetourKindNode, wizardbusiness.DetourKindServer} {
		branches = append(branches, kindKey(k))
	}
	folderTitle := map[string]string{}
	for _, opt := range p.options {
		c := p.choices[opt]
		if c.Kind != wizardbusiness.DetourKindFolder {
			continue
		}
		key := branchKey(c)
		if _, seen := folderTitle[key]; !seen {
			folderTitle[key] = folderMark + c.BranchTitle
			branches = append(branches, key)
		}
	}
	children := map[string][]string{}
	heads := map[string]string{} // ветка → опция, которая и есть её строка
	sysKey := kindKey(wizardbusiness.DetourKindSystem)
	dirKey := kindKey(wizardbusiness.DetourKindDirection)
	// Опции без ветки — листья верхнего уровня в порядке опций: «без
	// detour», а у цели правила — direct/reject/drop, Направления, пресеты.
	//
	// Цель правила (есть системные опции): двухуровневый список — ветви
	// System и Directions (остальные теги без ветки) раскрыты всегда и не
	// сворачиваются, сворачиваются Servers и ветки папок.
	grouped := false
	for _, c := range p.choices {
		if c.System {
			grouped = true
			break
		}
	}
	var top []string
	for _, opt := range p.options {
		if opt == p.none {
			continue
		}
		c := p.choices[opt]
		switch {
		case c.Head:
			heads[branchKey(c)] = opt
		case c.Kind != wizardbusiness.DetourKindNone:
			children[branchKey(c)] = append(children[branchKey(c)], opt)
		case grouped && c.System:
			children[sysKey] = append(children[sysKey], opt)
		case grouped:
			children[dirKey] = append(children[dirKey], opt)
		default:
			top = append(top, opt)
		}
	}
	// В двухуровневом списке системные — по фиксированному порядку.
	if sys := children[sysKey]; len(sys) > 1 {
		ordered := make([]string, 0, len(sys))
		for _, t := range wizardbusiness.RuleTargetSystemTags {
			for _, o := range sys {
				if o == t {
					ordered = append(ordered, o)
				}
			}
		}
		for _, o := range sys {
			if !containsString(ordered, o) {
				ordered = append(ordered, o)
			}
		}
		children[sysKey] = ordered
	}
	fixed := map[string]bool{}
	if grouped {
		fixed[sysKey] = true
		fixed[dirKey] = true
	}
	open := map[string]bool{}
	if c, ok := p.choices[p.selected]; ok && !c.Head {
		open[branchKey(c)] = true
	}
	for k := range fixed {
		open[k] = true
	}

	branchName := func(b string) string {
		title := locale.T("Directions")
		switch b {
		case kindKey(wizardbusiness.DetourKindNode):
			title = locale.T("Nodes")
		case kindKey(wizardbusiness.DetourKindReplaceGroup):
			title = locale.T("Replace groups")
		case kindKey(wizardbusiness.DetourKindServer):
			title = locale.T("Servers")
		case sysKey:
			title = locale.T("System")
		}
		if t, ok := folderTitle[b]; ok {
			title = t
		}
		return title
	}
	branchTitle := func(b string) string {
		if fixed[b] {
			return branchName(b)
		}
		return branchName(b) + " (" + strconv.Itoa(len(children[b])) + ")"
	}
	optMatches := func(q, opt string) bool {
		return matches(q, p.rowText(opt), p.display(opt), p.choices[opt].Detail)
	}

	// query — строка поиска (нижний регистр). При поиске видны только
	// совпавшие строки, их ветки раскрыты; совпало имя ветки — видна вся.
	query := ""
	var rows []treeRow
	rebuild := func() {
		rows = rows[:0]
		if p.none != "" && optMatches(query, p.none) {
			rows = append(rows, treeRow{opt: p.none})
		}
		for _, opt := range top {
			if optMatches(query, opt) {
				rows = append(rows, treeRow{opt: opt})
			}
		}
		// Пустая ветка не показывается вовсе.
		for _, b := range branches {
			head := heads[b]
			if len(children[b]) == 0 && head == "" {
				continue
			}
			if query == "" {
				rows = append(rows, treeRow{branch: b, opt: head})
				if open[b] {
					if b == sysKey {
						rows = append(rows, systemRows(children[b])...)
						continue
					}
					for _, opt := range children[b] {
						rows = append(rows, treeRow{opt: opt, nested: head != ""})
					}
				}
				continue
			}
			// Имя группы раскрывает папку целиком, как имя папки.
			own := head != "" && optMatches(query, head)
			whole := own || matches(query, branchName(b))
			var hit []treeRow
			for _, opt := range children[b] {
				if whole || optMatches(query, opt) {
					hit = append(hit, treeRow{opt: opt, nested: head != ""})
				}
			}
			if len(hit) > 0 || own {
				rows = append(rows, treeRow{branch: b, opt: head, header: !whole})
				if b == sysKey {
					opts := make([]string, len(hit))
					for i, r := range hit {
						opts[i] = r.opt
					}
					hit = systemRows(opts)
				}
				rows = append(rows, hit...)
			}
		}
	}
	rebuild()

	// Строка: [уголок][галка] подпись. Заголовок, который не выбирается, стоит
	// левее листьев (решение владельца 28.12.2026): у него нет колонки галки, у
	// System и Directions — и колонки уголка. Свёрнутая папка выбирается, поэтому
	// стоит в колонке листьев, а её серверы — на ступень правее.
	// showDetail — вид цели отдельной колонкой справа.
	showDetail := func(right *fyne.Container, opt string) {
		d := p.choices[opt].Detail
		if d == "" || p.rowText(opt) == p.display(opt) {
			return
		}
		modeBox := right.Objects[0].(*fyne.Container)
		mode := modeBox.Objects[0].(*fyne.Container).Objects[0].(*fynewidget.TipIcon)
		icon, text := icons.SplitMark(d)
		mode.SetResource(icon)
		mode.SetToolTip(icons.MarkTip(d))
		modeBox.Hidden = icon == nil
		right.Objects[1].(*fynewidget.Label).SetText(text)
		right.Show()
	}
	var list *widget.List
	var pick func(opt string)
	toggle := func(branch string) {
		open[branch] = !open[branch]
		rebuild()
		list.Refresh()
	}
	list = widget.NewList(
		func() int { return len(rows) },
		func() fyne.CanvasObject {
			label := fynewidget.NewIconLabel(nil, "")
			label.Label.Truncation = fyne.TextTruncateEllipsis
			_, iconBox := SmallIcon(nil)
			_, checkBox := SmallIcon(nil)
			arrow := newArrowTap()
			left := container.NewHBox(container.NewStack(iconBox, container.New(arrowArea{}, arrow)), checkBox, Spacer(IconSize))
			detail := fynewidget.NewLabel("")
			detail.Importance = widget.LowImportance
			mode := fynewidget.NewTipIcon(nil)
			modeBox := container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(IconSize), mode))
			chips := container.NewHBox()
			for range blockingTargets() {
				chips.Add(fynewidget.NewChip("", false, nil))
			}
			chipsLine := container.NewHBox(Spacer(0), container.NewVBox(layout.NewSpacer(), chips, layout.NewSpacer()))
			return container.NewBorder(nil, nil, left, container.New(layout.NewCustomPaddedHBoxLayout(-theme.Padding()), modeBox, detail), container.NewStack(label, chipsLine))
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(rows) {
				return
			}
			row := rows[id]
			c := obj.(*fyne.Container)
			center := c.Objects[0].(*fyne.Container)
			label := center.Objects[0].(*fynewidget.IconLabel)
			chipsLine := center.Objects[1].(*fyne.Container)
			label.Hidden, chipsLine.Hidden = len(row.chips) > 0, len(row.chips) == 0
			left := c.Objects[1].(*fyne.Container)
			right := c.Objects[2].(*fyne.Container)
			right.Hide()
			slot, checkBox, step := left.Objects[0].(*fyne.Container), left.Objects[1].(*fyne.Container), left.Objects[2]
			icon := slot.Objects[0].(*fyne.Container).Objects[0].(*fyne.Container).Objects[0].(*fynewidget.Icon)
			arrow := slot.Objects[1].(*fyne.Container).Objects[0].(*arrowTap)
			arrow.Hide()
			check := checkBox.Objects[0].(*fyne.Container).Objects[0].(*fynewidget.Icon)
			check.SetResource(nil)
			if row.opt != "" && row.opt == p.selected {
				check.SetResource(Check)
			}
			// Только заголовок — левее того, что выбирается: без колонки галки, а
			// несворачиваемый и без колонки уголка.
			slot.Hidden = row.branch != "" && row.opt == "" && fixed[row.branch]
			checkBox.Hidden = row.branch != "" && row.opt == ""
			step.(*canvas.Rectangle).Hidden = !row.nested
			// Колонки сменились — их место пересчитывает сама строка.
			defer func() {
				left.Refresh()
				c.Refresh()
			}()
			if len(row.chips) > 0 {
				icon.SetResource(nil)
				chips := chipsLine.Objects[1].(*fyne.Container).Objects[1].(*fyne.Container)
				for i, o := range chips.Objects {
					chip := o.(*fynewidget.Chip)
					if chip.Hidden = i >= len(row.chips); chip.Hidden {
						continue
					}
					opt := row.chips[i]
					chip.SetText(opt)
					chip.SetSelected(opt == p.selected)
					chip.OnChanged = func(bool) { pick(opt) }
				}
				chips.Refresh()
				return
			}
			if row.branch != "" {
				switch {
				case fixed[row.branch], len(children[row.branch]) == 0:
					icon.SetResource(nil) // не сворачивается — без уголка
				case open[row.branch] || query != "":
					icon.SetResource(ChevronDown)
				default:
					icon.SetResource(ChevronRight)
				}
				label.Label.TextStyle = uitheme.Heading
				label.Label.Importance = widget.MediumImportance
				if row.opt == "" {
					label.SetMarked(branchTitle(row.branch))
					return
				}
				// Свёрнутая папка: строка выбирается, уголок раскрывает серверы.
				if icon.Resource != nil && query == "" {
					arrow.tapped = func() { toggle(row.branch) }
					arrow.Show()
				}
				mark := folderMark
				if p.choices[row.opt].Subscription {
					mark = icons.MarkSubscription + " "
				}
				label.SetMarked(mark + p.rowText(row.opt))
				showDetail(right, row.opt)
				return
			}
			icon.SetResource(nil)
			label.Label.TextStyle = fyne.TextStyle{}
			// Группа, замыкающая кольцо, видна, но приглушена: выбрать её
			// нельзя (SPEC 182).
			label.Label.Importance = widget.MediumImportance
			if p.choices[row.opt].Loop {
				label.Label.Importance = widget.LowImportance
			}
			label.Set(p.mark(row.opt), p.rowText(row.opt))
			showDetail(right, row.opt)
		},
	)

	pick = func(opt string) {
		if p.choices[opt].Loop && opt != p.selected {
			return // кольцо: строка видна, но не выбирается
		}
		p.hide()
		if opt == p.selected {
			return
		}
		p.selected = opt
		p.showSelected()
		if p.OnChanged != nil {
			p.OnChanged(opt)
		}
	}

	list.OnSelected = func(id widget.ListItemID) {
		// Выделение списка не держим: выбор показывает галка, а повторный
		// клик по той же строке должен срабатывать снова.
		list.Unselect(id)
		if id < 0 || id >= len(rows) {
			return
		}
		row := rows[id]
		if row.branch != "" && row.opt == "" {
			// При поиске ветки раскрыты все: сворачивать там нечего.
			if fixed[row.branch] || query != "" {
				return
			}
			toggle(row.branch)
			return
		}
		if row.opt != "" { // мимо тега в их строке
			pick(row.opt)
		}
	}

	p.hide()
	p.modal = ShowModal(cnv, p.Title, list, func(q string) {
		query = q
		rebuild()
		list.Refresh()
		list.ScrollToTop()
	}, func() {
		// Enter — единственная выбираемая строка среди совпадений.
		only := ""
		for _, row := range rows {
			if row.opt == "" || row.header || (p.choices[row.opt].Loop && row.opt != p.selected) {
				continue
			}
			if only != "" {
				return
			}
			only = row.opt
		}
		if only != "" {
			pick(only)
		}
	})
	for i, row := range rows {
		if p.selected != "" && (row.opt == p.selected || containsString(row.chips, p.selected)) {
			list.ScrollTo(i)
			break
		}
	}
}

func (p *Picker) hide() {
	if p.modal != nil {
		p.modal.Hide()
		p.modal = nil
	}
}

// blockingTargets — системные цели, которые не пускают трафик: всё, кроме прямого
// выхода.
func blockingTargets() []string { return wizardbusiness.RuleTargetSystemTags[1:] }

// systemRows — строки системных целей: блокирующие — одной строкой тегов (решение
// владельца 28.12.2026), если их больше одной.
func systemRows(opts []string) []treeRow {
	var rows []treeRow
	var chips []string
	for _, opt := range opts {
		if containsString(blockingTargets(), opt) {
			chips = append(chips, opt)
			continue
		}
		rows = append(rows, treeRow{opt: opt})
	}
	if len(chips) == 1 {
		return append(rows, treeRow{opt: chips[0]})
	}
	if len(chips) > 0 {
		rows = append(rows, treeRow{chips: chips})
	}
	return rows
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

package aichat

import (
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

var ownLevelsUp = []chatcore.Level{chatcore.LevelLow, chatcore.LevelMedium, chatcore.LevelHigh}

// modelsShown — how many models of the list are drawn at once: a service may
// give five hundred, and a menu of Fyne makes a widget for each of them.
const modelsShown = 8

// modelsView — "Models": the queues of the levels with the outcome of every
// model and a field to choose or to type the next one.
type modelsView struct {
	content *fyne.Container
	// edited — the queues were changed; relayout — the height is another one.
	edited, relayout func()

	service  chatcore.OwnService
	models   map[chatcore.Level][]string
	list     []chatcore.ListedModel
	checks   map[string]chatcore.ModelCheck
	checking bool
	enabled  bool

	unfolded bool
	fields   map[chatcore.Level]*modelField
	queues   map[chatcore.Level]*fyne.Container
	header   *fyne.Container
	box      *fyne.Container
	restore  *widget.Button
}

func newModelsView(edited, relayout func()) *modelsView {
	v := &modelsView{
		edited: edited, relayout: relayout, models: map[chatcore.Level][]string{},
		fields: map[chatcore.Level]*modelField{}, queues: map[chatcore.Level]*fyne.Container{},
		header: newColumn(0), box: newColumn(theme.Padding()), enabled: true,
	}
	v.box.Add(hint(locale.T("The model needs a context window of at least 128K tokens")))
	for _, l := range ownLevelsUp {
		level, name := l, levelName(l)
		if l == chatcore.LevelLow {
			name = locale.T("Low (at least one is needed)")
		}
		v.queues[l] = newColumn(-theme.InnerPadding())
		v.fields[l] = newModelField(v, func(model string) { v.add(level, model) })
		figure := container.New(iconSize{}, fynewidget.NewIcon(levelIcons[l]))
		v.box.Add(newColumn(0, container.NewBorder(nil, nil, figure, nil, bold(name)), v.queues[l], v.fields[l].content))
	}
	v.restore = widget.NewButton(locale.T("Restore defaults"), func() {
		v.fill(v.service, nil)
		v.edited()
	})
	v.box.Add(container.NewHBox(v.restore))
	v.content = newColumn(0, v.header, v.box)
	return v
}

// iconSize — a level figure beside its name.
type iconSize struct{}

func (iconSize) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(28, 0) }

func (iconSize) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	const side = 24
	for _, o := range objects {
		o.Move(fyne.NewPos(size.Width-side, (size.Height-side)/2))
		o.Resize(fyne.NewSquareSize(side))
	}
}

// fill puts the queues; nil — those of the service.
func (v *modelsView) fill(service chatcore.OwnService, models map[chatcore.Level][]string) {
	v.service = service
	if models == nil {
		models = service.Models
	}
	v.models = map[chatcore.Level][]string{}
	for l, m := range models {
		v.models[l] = append([]string(nil), m...)
	}
	for _, f := range v.fields {
		f.clear()
	}
	v.draw()
}

func (v *modelsView) unfold(on bool) {
	v.unfolded = on
	v.draw()
}

// typed takes a name left in a field without Enter: a click on the button means
// it too.
func (v *modelsView) typed() {
	for _, l := range ownLevelsUp {
		if name := v.fields[l].name(); v.unfolded && chatcore.GoodModelName(name) {
			v.add(l, name)
		}
	}
}

// waits — a good name for Low is typed and not entered.
func (v *modelsView) waits() bool {
	return v.unfolded && chatcore.GoodModelName(v.fields[chatcore.LevelLow].name())
}

func (v *modelsView) add(level chatcore.Level, model string) {
	v.fields[level].clear()
	for _, m := range v.models[level] {
		if m == model {
			return
		}
	}
	v.models[level] = append(v.models[level], model)
	v.edited()
	v.draw()
}

func (v *modelsView) remove(level chatcore.Level, model string) {
	left := []string{}
	for _, m := range v.models[level] {
		if m != model {
			left = append(left, m)
		}
	}
	v.models[level] = left
	v.edited()
	v.draw()
}

func (v *modelsView) draw() {
	icon, title := theme.MenuDropDownIcon(), locale.T("Models, tried from top to bottom")
	if !v.unfolded {
		icon, title = theme.MenuExpandIcon(), locale.T("Models")
		var parts []string
		for _, l := range ownLevelsUp {
			if n := len(v.models[l]); n > 0 {
				parts = append(parts, levelName(l)+"\u00a0"+strconv.Itoa(n))
			}
		}
		if len(parts) > 0 {
			title += "   " + strings.Join(parts, " · ")
		}
	}
	v.header.Objects = []fyne.CanvasObject{fynewidget.NewTapWrap(
		container.NewBorder(nil, nil, iconBeside(icon, 7, 4), nil, bold(title)), func() { v.unfold(!v.unfolded) })}
	v.header.Refresh()
	setVisible(v.box, v.unfolded)
	for _, l := range ownLevelsUp {
		level, rows := l, v.queues[l]
		rows.Objects = nil
		for i, name := range v.models[l] {
			model := name
			rows.Add(v.row(i+1, model, func() { v.remove(level, model) }))
		}
		rows.Refresh()
		v.fields[l].draw()
	}
	in := chatcore.OwnInput{Service: v.service.ID, Models: v.models}
	setVisible(v.restore, !v.service.Custom && in.Changed())
	setEnabled(v.restore, v.enabled)
	v.relayout()
}

func (v *modelsView) row(n int, name string, remove func()) fyne.CanvasObject {
	button := fynewidget.NewIconButton(theme.CancelIcon(), locale.T("Delete"), remove)
	button.Importance = widget.LowImportance
	setEnabled(button, v.enabled)
	right := container.NewHBox()
	texts := newColumn(-theme.InnerPadding()*1.5, wrapped(name))
	// A refusal is red words: a red cross beside the cross that removes the row
	// is easy to take for it.
	red := func(text string) *grayText {
		t := hint(text)
		t.segment.Style.ColorName = theme.ColorNameError
		return t
	}
	short := func(label *grayText) {
		label.Wrapping = fyne.TextWrapOff
		right.Add(container.NewCenter(label))
	}
	m, known := v.checks[name]
	switch {
	case !known && v.checking:
		right.Add(container.NewCenter(fynewidget.NewIcon(waitIcon())))
	case !known:
	case m.State == chatcore.ModelAnswers && m.Tools:
		right.Add(container.NewCenter(fynewidget.NewIcon(resultIcon(true))))
		short(hint(locale.T("Fits")))
	case m.State == chatcore.ModelAnswers:
		short(red(locale.T("Cannot call functions")))
	case m.Stops: // the reason is under the buttons, once
	default:
		texts.Add(red(checkReason(m)))
	}
	right.Add(button)
	number := widget.NewLabel(strconv.Itoa(n))
	return container.NewBorder(nil, nil, container.NewVBox(number), container.NewVBox(right), texts)
}

// ─── the field ───

// modelField — a name is typed or chosen from the list of the service, which
// gets narrower by what is typed. The list stands under the field and not in a
// menu: a menu takes the focus, and the typing stops.
type modelField struct {
	v       *modelsView
	content *fyne.Container
	entry   *modelEntry
	rows    *fyne.Container
	pick    func(string)
	open    bool
}

type modelEntry struct {
	widget.Entry
	field *modelField
}

func (e *modelEntry) FocusGained() {
	e.Entry.FocusGained()
	e.field.show(true)
}

func (e *modelEntry) TypedKey(key *fyne.KeyEvent) {
	if key.Name == fyne.KeyEscape {
		e.field.show(false)
		return
	}
	e.Entry.TypedKey(key)
}

func newModelField(v *modelsView, pick func(string)) *modelField {
	f := &modelField{v: v, pick: pick, rows: newColumn(-theme.InnerPadding())}
	f.entry = &modelEntry{field: f}
	f.entry.ExtendBaseWidget(f.entry)
	f.entry.SetPlaceHolder(locale.T("Choose or type"))
	f.entry.OnChanged = func(string) {
		f.open = true
		f.draw()
		v.relayout()
	}
	f.entry.OnSubmitted = func(string) {
		if name := f.name(); chatcore.GoodModelName(name) {
			pick(name)
		}
	}
	arrow := fynewidget.NewIconButton(theme.MenuDropDownIcon(), locale.T("Models"), func() { f.show(!f.open) })
	arrow.Importance = widget.LowImportance
	f.entry.ActionItem = arrow
	f.content = newColumn(0, f.entry, f.rows)
	return f
}

func (f *modelField) name() string { return strings.TrimSpace(f.entry.Text) }

func (f *modelField) clear() {
	f.entry.SetText("")
	f.open = false
}

func (f *modelField) show(on bool) {
	if f.open == on {
		return
	}
	for _, other := range f.v.fields {
		if other != f && other.open {
			other.open = false
			other.draw()
		}
	}
	f.open = on
	f.draw()
	f.v.relayout()
}

func (f *modelField) draw() {
	setEnabled(f.entry, f.v.enabled)
	f.rows.Objects = nil
	defer f.rows.Refresh()
	name := f.name()
	found, exact := f.found()
	// Several words look for a name with all of them.
	words := strings.Contains(name, " ") && len(found) > 0
	if name != "" && !chatcore.GoodModelName(name) && !words {
		f.rows.Add(hint(locale.T("Only letters, digits and _ . : / @ ~ + -, up to 120 characters.")))
		return
	}
	if !f.open || !f.v.enabled {
		return
	}
	if name != "" && !exact && !words {
		f.rows.Add(f.option(theme.ContentAddIcon(), locale.Tf("Add “%s”", name), name, ""))
	}
	for i, m := range found {
		if i == modelsShown {
			f.rows.Add(hint(locale.Tf("Shown %d of %d. Type to narrow the list.", modelsShown, len(found))))
			break
		}
		flaw := ""
		switch {
		case m.Tools != nil && !*m.Tools:
			flaw = locale.T("Cannot call functions")
		case m.SmallContext():
			flaw = locale.T("Small context window")
		}
		f.rows.Add(f.option(nil, m.Name, m.Name, flaw))
	}
}

func (f *modelField) option(icon fyne.Resource, text, name, flaw string) fyne.CanvasObject {
	var left, right fyne.CanvasObject
	if icon != nil {
		left = iconBeside(icon, 7, 4)
	}
	if flaw != "" {
		label := hint(flaw)
		label.Wrapping = fyne.TextWrapOff
		right = container.NewCenter(label)
	}
	return fynewidget.NewTapWrap(container.NewBorder(nil, nil, left, right, wrapped(text)), func() {
		if f.v.enabled {
			f.pick(name)
		}
	})
}

// found — the models of the list with every typed part in the name. exact — the
// typed name is one of them.
func (f *modelField) found() (out []chatcore.ListedModel, exact bool) {
	parts, name := strings.Fields(strings.ToLower(f.entry.Text)), f.name()
	for _, m := range f.v.list {
		exact = exact || m.Name == name
		lower, fits := strings.ToLower(m.Name), true
		for _, p := range parts {
			fits = fits && strings.Contains(lower, p)
		}
		if fits {
			out = append(out, m)
		}
	}
	return out, exact
}

// File mixin_form.go — окно миксина: путь с подсказками, действие, значение и
// предпросмотр того, что получится в конфиге.
package tabs

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/mixin"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

const (
	// mixinHintsMax — сколько подсказок показывать: дальше человек печатает.
	mixinHintsMax = 24
	// mixinPreviewDelay — пауза в наборе, после которой считается предпросмотр.
	mixinPreviewDelay = 200 * time.Millisecond
	// mixinRowTextMax — длиннее строка предпросмотра не нужна: полный JSON —
	// по нажатию.
	mixinRowTextMax = 400

	// Примеры в пустых полях — синтаксис, не текст интерфейса.
	mixinTargetExample = "route.rules[action=hijack-dns]"
	mixinKeysExample   = "tcp_fast_open, tls.utls"
)

// mixinOpHint — что делает действие.
func mixinOpHint(op string) string {
	switch op {
	case mixin.OpAppend:
		return locale.T("adds to the end of the list")
	case mixin.OpPrepend:
		return locale.T("adds to the start of the list")
	case mixin.OpBefore:
		return locale.T("inserts before the first match")
	case mixin.OpAfter:
		return locale.T("inserts after the last match")
	case mixin.OpSet:
		return locale.T("replaces every match")
	case mixin.OpMerge:
		return locale.T("adds or replaces fields, the others stay")
	case mixin.OpRemove:
		return locale.T("removes every match or its fields")
	}
	return ""
}

// mixinForm — содержимое окна миксина. Поля — только из UI-потока.
type mixinForm struct {
	m       mixin.Mixin
	config  *mixin.Config // nil — конфига нет: проверяется только синтаксис
	baseErr error
	hintsOn bool
	turn    int
	rows    []mixin.PreviewRow

	name, target, keys *widget.Entry
	op                 *widget.Select
	opHint             *widget.Label
	whole              *widget.RadioGroup
	removeBox          *fyne.Container
	value              fynewidget.JSONEditor
	valueBox           *fyne.Container
	valueErr           *widget.Label
	status             *widget.Label
	hints              *fynewidget.FlowBox
	hintsBox           *container.Scroll
	hintsBtn           *ttwidget.Button
	preview            *widget.List
	previewPath        *widget.Label
	save               *widget.Button
	head               *fyne.Container
	content            fyne.CanvasObject

	focus     func(fyne.Focusable)
	showValue func(title, text string)
	ui        func(func())
	onHints   func(on bool)
}

func newMixinForm(m mixin.Mixin, hintsOn bool) *mixinForm {
	f := &mixinForm{m: m, hintsOn: hintsOn, ui: func(fn func()) { fn() }}

	f.name = widget.NewEntry()
	f.name.SetText(m.Name)
	f.name.SetPlaceHolder(locale.T("any text, may be empty"))

	f.target = widget.NewEntry()
	f.target.SetText(m.Target)
	f.target.SetPlaceHolder(mixinTargetExample)
	f.target.OnChanged = func(string) { f.showHints(); f.changed() }
	f.target.OnCursorChanged = f.showHints

	f.status = widget.NewLabel("")
	f.status.Wrapping = fyne.TextWrapWord
	f.hints = fynewidget.NewFlowBox()
	f.hintsBox = container.NewVScroll(f.hints)
	f.hintsBox.SetMinSize(fyne.NewSize(0, 52))
	f.hintsBtn = ttwidget.NewButtonWithIcon("", nil, func() {
		f.hintsOn = !f.hintsOn
		f.showHints()
		if f.onHints != nil {
			f.onHints(f.hintsOn)
		}
	})
	f.hintsBtn.SetToolTip(locale.T("Suggestions"))

	f.opHint = widget.NewLabel("")
	f.opHint.Truncation = fyne.TextTruncateEllipsis
	f.op = widget.NewSelect(mixin.Ops, nil)
	f.op.Selected = m.Op

	wholeText, keysText := locale.T("Whole node"), locale.T("Keys")
	f.keys = widget.NewEntry()
	f.keys.SetPlaceHolder(mixinKeysExample)
	f.whole = widget.NewRadioGroup([]string{wholeText, keysText}, nil)
	f.whole.Horizontal, f.whole.Required = true, true
	f.whole.Selected = wholeText
	var keys []string
	if m.Op == mixin.OpRemove && json.Unmarshal(m.Value, &keys) == nil && keys != nil {
		f.whole.Selected = keysText
		f.keys.SetText(strings.Join(keys, ", "))
	}
	f.removeBox = container.NewVBox(f.whole, f.keys)

	text := ""
	if m.Op != mixin.OpRemove && len(m.Value) > 0 {
		text = indentJSON(m.Value)
	}
	f.value = fynewidget.NewJSONEditor(text)
	f.valueErr = widget.NewLabel("")
	f.valueErr.Importance = widget.DangerImportance
	f.valueErr.Truncation = fyne.TextTruncateEllipsis
	format := widget.NewButton(locale.T("Format"), func() {
		if v, err := mixin.ParseValue(f.value.Text()); err == nil {
			f.value.SetText(indentJSON(v))
			f.changed()
		}
	})
	format.Importance = widget.LowImportance
	f.valueBox = container.NewBorder(
		container.NewBorder(nil, nil, widget.NewLabel(locale.T("Value")), format, f.valueErr),
		nil, nil, nil, f.value.Object())

	f.previewPath = widget.NewLabel("")
	f.previewPath.Truncation = fyne.TextTruncateEllipsis
	f.preview = widget.NewList(
		func() int { return len(f.rows) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.TextStyle.Monospace = true
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) { f.drawRow(i, o.(*widget.Label)) },
	)
	f.preview.OnSelected = func(i widget.ListItemID) {
		f.preview.Unselect(i)
		if i < len(f.rows) && f.showValue != nil {
			f.showValue(f.previewPath.Text, indentJSON(f.rows[i].Value))
		}
	}
	f.save = widget.NewButton(locale.T("Save"), nil)
	f.save.Importance = widget.HighImportance

	previewBox := container.NewBorder(
		container.NewBorder(nil, nil, widget.NewLabel(locale.TN(1, "Preview")), nil, f.previewPath),
		nil, nil, nil, f.preview)
	split := container.NewVSplit(container.NewStack(f.valueBox, f.removeBox), previewBox)
	split.SetOffset(0.5)
	f.head = container.New(layout.NewFormLayout(),
		widget.NewLabel(locale.T("Name")), f.name,
		widget.NewLabel(locale.TN(1, "Target")), container.NewVBox(
			container.NewBorder(nil, nil, nil, f.hintsBtn, f.target), f.hintsBox, f.status),
		widget.NewLabel(locale.T("Action")), container.NewBorder(nil, nil, f.op, nil, f.opHint),
	)
	f.content = container.NewBorder(f.head, nil, nil, nil, split)

	f.op.OnChanged = func(string) { f.showOp(); f.changed() }
	f.whole.OnChanged = func(string) { f.showOp(); f.changed() }
	f.keys.OnChanged = func(string) { f.changed() }
	f.value.SetOnChanged(func(string) { f.changed() })
	f.showOp()
	f.showHints()
	return f
}

func indentJSON(raw []byte) string {
	var b bytes.Buffer
	if json.Indent(&b, raw, "", "  ") != nil {
		return string(raw)
	}
	return b.String()
}

func (f *mixinForm) byKeys() bool { return f.whole.Selected == f.whole.Options[1] }

func (f *mixinForm) showOp() {
	f.opHint.SetText(mixinOpHint(f.op.Selected))
	if f.op.Selected != mixin.OpRemove {
		f.removeBox.Hide()
		f.valueBox.Show()
		return
	}
	f.valueBox.Hide()
	f.removeBox.Show()
	if f.byKeys() {
		f.keys.Show()
	} else {
		f.keys.Hide()
	}
	f.whole.Refresh()
	f.removeBox.Refresh()
}

// read — миксин по полям формы; ошибка — значение не разбирается.
func (f *mixinForm) read() (mixin.Mixin, error) {
	m := f.m
	m.Name = strings.TrimSpace(f.name.Text)
	m.Target = strings.TrimSpace(f.target.Text)
	m.Op = f.op.Selected
	if m.Op != mixin.OpRemove {
		v, err := mixin.ParseValue(f.value.Text())
		m.Value = v
		return m, err
	}
	m.Value = json.RawMessage("true")
	if f.byKeys() {
		keys := []string{}
		for _, k := range strings.Split(f.keys.Text, ",") {
			if k = strings.TrimSpace(k); k != "" {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			return m, errors.New(locale.T("Name the keys to remove, separated by commas."))
		}
		m.Value, _ = json.Marshal(keys)
	}
	return m, nil
}

func (f *mixinForm) setStatus(text string, bad bool) {
	f.status.Importance = widget.SuccessImportance
	if bad {
		f.status.Importance = widget.DangerImportance
	}
	f.status.SetText(text)
}

// changed — поле поправили: Save гаснет до проверки, проверка идёт в фоне
// после паузы. Пустое значение — ещё не ошибка: человек только начал.
func (f *mixinForm) changed() {
	f.turn++
	turn := f.turn
	f.save.Disable()
	time.AfterFunc(mixinPreviewDelay, func() { f.ui(func() { f.check(turn) }) })
}

// check считает совпадения и предпросмотр для правки turn.
func (f *mixinForm) check(turn int) {
	if turn != f.turn {
		return
	}
	m, valueErr := f.read()
	config := f.config
	go func() {
		var p mixin.Preview
		if config != nil {
			probe := m
			if valueErr != nil {
				// Значения ещё нет: число совпадений показывается и без него.
				probe.Value = json.RawMessage("{}")
			}
			p = config.PreviewMixin(probe)
		}
		f.ui(func() {
			if turn == f.turn {
				f.show(m, valueErr, config != nil, p)
			}
		})
	}()
}

func (f *mixinForm) show(m mixin.Mixin, valueErr error, built bool, p mixin.Preview) {
	f.valueErr.SetText("")
	if valueErr != nil && (m.Op == mixin.OpRemove || strings.TrimSpace(f.value.Text()) != "") {
		f.valueErr.SetText(valueErr.Error())
	}
	f.rows = nil
	f.previewPath.SetText("")
	ok := valueErr == nil
	switch _, perr := mixin.ParsePath(m.Target); {
	case perr != nil:
		f.setStatus("❌ syntax: "+perr.Message, true)
		ok = false
	case !built:
		text := locale.T("The config is not built yet: only the syntax is checked.")
		if f.baseErr != nil {
			text = locale.Tf("The config was not built, only the syntax is checked: %v", f.baseErr)
		}
		f.setStatus(text, false)
		f.status.Importance = widget.LowImportance
		f.status.Refresh()
	case p.Issue != nil:
		f.setStatus("❌ "+p.Issue.Reason, true)
		ok = false
	default:
		f.setStatus("✔️ "+matchesText(m.Op, p.Matches), false)
	}
	if valueErr == nil && p.Fragment != nil {
		f.rows = p.Fragment.Rows
		f.previewPath.SetText(p.Fragment.ParentPath)
	}
	f.preview.Refresh()
	for i, r := range f.rows {
		if r.Marker != mixin.RowSame {
			f.preview.ScrollTo(i)
			break
		}
	}
	if ok {
		f.save.Enable()
	}
}

func matchesText(op string, n int) string {
	text := locale.Tf("matches: %d", n)
	if n > 1 && op == mixin.OpBefore {
		text += " → " + locale.T("before the first")
	}
	if n > 1 && op == mixin.OpAfter {
		text += " → " + locale.T("after the last")
	}
	return text
}

func (f *mixinForm) drawRow(i int, l *widget.Label) {
	if i >= len(f.rows) {
		return
	}
	r := f.rows[i]
	text := []rune(r.Text)
	if len(text) > mixinRowTextMax {
		text = text[:mixinRowTextMax]
	}
	switch r.Marker {
	case mixin.RowAdded:
		l.Importance = widget.SuccessImportance
	case mixin.RowChanged:
		l.Importance = widget.WarningImportance
	case mixin.RowRemoved:
		l.Importance = widget.DangerImportance
	default:
		l.Importance = widget.MediumImportance
	}
	l.SetText(r.Marker + " " + string(text))
}

// showHints — подсказки по месту курсора.
func (f *mixinForm) showHints() {
	icon := theme.VisibilityOffIcon()
	if f.hintsOn {
		icon = theme.VisibilityIcon()
	}
	f.hintsBtn.SetIcon(icon)
	show := f.hintsOn && f.config != nil
	if show != f.hintsBox.Visible() {
		if show {
			f.hintsBox.Show()
		} else {
			f.hintsBox.Hide()
		}
		f.relayout()
	}
	if !show {
		return
	}
	text := f.target.Text
	runes := []rune(text)
	column := f.target.CursorColumn
	if column > len(runes) {
		column = len(runes)
	}
	cursor := len(string(runes[:column]))
	s := f.config.Suggest(text, cursor)
	var chips []fyne.CanvasObject
	for _, item := range s.Items {
		if len(chips) == mixinHintsMax {
			break
		}
		item := item
		var chip *fynewidget.Chip
		chip = fynewidget.NewChip(item, false, func(bool) {
			chip.SetSelected(false)
			next, at := s.Apply(text, cursor, item)
			f.target.SetText(next)
			f.target.CursorColumn = len([]rune(next[:at]))
			f.target.Refresh()
			if f.focus != nil {
				f.focus(f.target)
			}
			f.showHints()
		})
		chips = append(chips, chip)
	}
	f.hints.SetObjects(chips)
	f.hintsBox.ScrollToTop()
}

// relayout — высота шапки сменилась: контейнер сам этого не замечает.
func (f *mixinForm) relayout() {
	if f.content != nil {
		f.head.Refresh()
		f.content.Refresh()
	}
}

// setConfig — конфиг, который увидит этот миксин, готов.
func (f *mixinForm) setConfig(c *mixin.Config) {
	f.config = c
	f.showHints()
	f.changed()
}

// showMixinWindow открывает форму. config отдаёт, когда сборка готова, счёт
// конфига с миксинами выше этого; nil — конфиг не собрался.
func showMixinWindow(presenter *wizardpresentation.WizardPresenter, m mixin.Mixin, config func(func(before func() *mixin.Config, err error)), onSave func(mixin.Mixin)) {
	controller := presenter.Controller()
	if controller == nil || controller.UIService == nil {
		return
	}
	title := locale.T("Edit mixin")
	if m.ID == "" {
		title = locale.T("Add mixin")
	}
	app := controller.UIService.Application
	win := app.NewWindow(title)
	binDir := controller.FileService.Layout.Data.Bin()
	f := newMixinForm(m, !locale.LoadSettings(binDir).MixinHintsOff)
	f.ui = presenter.UpdateUI
	f.focus = win.Canvas().Focus
	f.onHints = func(on bool) {
		if err := locale.UpdateSettings(binDir, func(s *locale.Settings) { s.MixinHintsOff = !on }); err != nil {
			debuglog.WarnLog("mixins: suggestions setting not saved: %v", err)
		}
	}
	f.showValue = func(title, text string) {
		w := app.NewWindow(title)
		w.SetContent(fynewidget.NewJSONView(text).Object())
		w.Resize(fyne.NewSize(560, 420))
		fynewidget.CenterOnScreen(w)
		w.Show()
	}
	f.save.OnTapped = func() {
		saved, err := f.read()
		if err != nil {
			return
		}
		win.Close()
		onSave(saved)
	}
	cancel := widget.NewButton(locale.T("Cancel"), func() { win.Close() })
	win.SetContent(container.NewPadded(container.NewBorder(nil,
		container.NewHBox(layout.NewSpacer(), cancel, f.save), nil, nil, f.content)))
	win.Resize(fyne.NewSize(720, 680))
	fynewidget.CenterOnScreen(win)
	presenter.HoldCloseWhileOpen(win)
	win.Show()
	f.changed()
	config(func(before func() *mixin.Config, err error) {
		if before == nil {
			f.baseErr = err
			f.changed()
			return
		}
		go func() {
			c := before()
			presenter.UpdateUI(func() { f.setConfig(c) })
		}()
	})
}

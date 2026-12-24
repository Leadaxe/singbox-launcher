// File mixins_tab.go — вкладка Mixins: правки собранного конфига, которые
// переживают пересборку. Порядок строк — порядок применения.
package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/mixin"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

const (
	// mixinRowPull — на сколько вторая строка подтянута к имени.
	mixinRowPull = 10

	mixinsHintText  = "A mixin is your own edit of the finished config: a path, an action and a JSON value. Mixins are applied last on every build, from top to bottom."
	mixinsEmptyText = "No mixins yet. Add one to put into the config what the other tabs do not offer: an extra inbound, a field of a server, a core setting."
)

// mixinsTab — состояние вкладки. Все поля — только из UI-потока.
type mixinsTab struct {
	presenter *wizardpresentation.WizardPresenter
	win       fyne.Window
	rows      *fyne.Container
	status    *widget.Label
	// top, content — шапка и вся вкладка: их раскладку сдвигает строка status.
	top, content *fyne.Container
	group        *fynewidget.DragReorderGroup

	// base — конфиг до миксинов последней сборки в памяти; nil — её ещё не
	// было либо она не удалась (baseErr).
	base    *mixin.Config
	baseErr error
	// buildTurn — номер последнего запуска сборки, applyTurn — счёта отказов:
	// результат обогнанного выбрасывается.
	buildTurn, applyTurn int
	// building — сборка идёт; waiting — окна миксинов, которым нужен её итог.
	building bool
	waiting  []func()
	// issues — отказы по id миксина.
	issues map[string]string
}

// CreateMixinsTab — содержимое вкладки.
func CreateMixinsTab(presenter *wizardpresentation.WizardPresenter) fyne.CanvasObject {
	_, content := newMixinsTab(presenter)
	return content
}

func newMixinsTab(presenter *wizardpresentation.WizardPresenter) (*mixinsTab, fyne.CanvasObject) {
	guiState := presenter.GUIState()
	t := &mixinsTab{presenter: presenter, win: guiState.Window, rows: container.NewVBox()}
	t.group = fynewidget.NewDragReorderGroup(t.move)

	hint := widget.NewLabel(locale.T(mixinsHintText))
	hint.Wrapping = fyne.TextWrapWord
	t.status = widget.NewLabel("")
	t.status.Wrapping = fyne.TextWrapWord
	t.status.Importance = widget.WarningImportance
	t.status.Hide()
	add := widget.NewButtonWithIcon(locale.T("Add mixin"), theme.ContentAddIcon(), func() { t.edit(-1) })

	scroll := container.NewVScroll(t.rows)
	scroll.SetMinSize(fyne.NewSize(0, wizardTabScrollMinHeight))
	t.group.Scroll = scroll
	guiState.RefreshMixins = t.reload
	t.render()
	t.top = container.NewVBox(hint, container.NewHBox(add, layout.NewSpacer()), t.status)
	t.content = container.NewBorder(t.top, nil, nil, nil, scroll)
	return t, t.content
}

func (t *mixinsTab) list() []mixin.Mixin { return t.presenter.Model().Mixins }

// reload — вход на вкладку: строки из модели и свежая сборка в памяти.
func (t *mixinsTab) reload() {
	t.render()
	t.buildTurn++
	turn := t.buildTurn
	t.building = true
	if len(t.list()) > 0 {
		t.showStatus(locale.T("Checking the mixins against the config…"))
	}
	go func() {
		base, err := t.presenter.BuildBeforeMixins()
		t.presenter.UpdateUI(func() {
			if turn != t.buildTurn {
				return
			}
			t.base, t.baseErr, t.building = base, err, false
			waiting := t.waiting
			t.waiting = nil
			for _, ready := range waiting {
				ready()
			}
			t.check()
		})
	}()
}

func (t *mixinsTab) showStatus(text string) {
	t.status.SetText(text)
	t.status.Hidden = text == ""
	t.top.Refresh()
	t.content.Refresh()
}

// check считает отказы по текущему списку и перерисовывает строки.
func (t *mixinsTab) check() {
	t.applyTurn++
	turn := t.applyTurn
	if t.base == nil {
		t.issues = nil
		if t.baseErr != nil && len(t.list()) > 0 {
			t.showStatus(locale.Tf("The config was not built, mixins are not checked: %v", t.baseErr))
		} else if t.baseErr != nil {
			t.showStatus("")
		}
		t.render()
		return
	}
	base, list := t.base, mixin.Clone(t.list())
	go func() {
		issues := map[string]string{}
		for _, is := range base.Before(list, 0).Apply(list) {
			if issues[is.MixinID] == "" {
				issues[is.MixinID] = is.Reason
			}
		}
		t.presenter.UpdateUI(func() {
			if turn != t.applyTurn {
				return
			}
			t.issues = issues
			text := ""
			if len(issues) > 0 {
				text = locale.T("A mixin that cannot be applied stops the build: the previous config stays in use. Fix it or switch it off.")
			}
			t.showStatus(text)
			t.render()
		})
	}()
}

// changed — список поправили.
func (t *mixinsTab) changed() {
	t.presenter.MarkAsChanged()
	t.render()
	t.check()
}

func (t *mixinsTab) move(from, to int) {
	list := t.list()
	if from == to || from < 0 || to < 0 || from >= len(list) || to >= len(list) {
		return
	}
	m := list[from]
	next := append(append([]mixin.Mixin{}, list[:from]...), list[from+1:]...)
	next = append(next[:to:to], append([]mixin.Mixin{m}, next[to:]...)...)
	t.presenter.Model().Mixins = next
	t.changed()
}

func (t *mixinsTab) render() {
	t.rows.Objects = nil
	t.group.Reset()
	if len(t.list()) == 0 {
		empty := widget.NewLabel(locale.T(mixinsEmptyText))
		empty.Wrapping = fyne.TextWrapWord
		empty.Importance = widget.LowImportance
		t.rows.Add(empty)
	}
	for i := range t.list() {
		t.addRow(i)
	}
	t.rows.Refresh()
}

func (t *mixinsTab) addRow(i int) {
	m := t.list()[i]
	var row *fynewidget.HoverRow
	getRow := func() *fynewidget.HoverRow { return row }

	check := widget.NewCheck("", nil)
	check.Checked = m.Enabled
	check.OnChanged = func(on bool) {
		t.list()[i].Enabled = on
		t.changed()
	}

	title := ttwidget.NewLabel(m.DisplayName())
	title.Truncation = fyne.TextTruncateEllipsis
	title.SetToolTip(m.Summary())
	lines := container.New(tightVBox{pullFirst: mixinRowPull}, title)
	if m.Name != "" {
		sub := widget.NewLabel(m.Summary())
		sub.Truncation = fyne.TextTruncateEllipsis
		sub.SizeName = theme.SizeNameCaptionText
		lines.Add(sub)
	}
	if reason := t.issues[m.ID]; reason != "" && m.Enabled {
		warn := widget.NewLabel("⚠️ " + reason)
		warn.Wrapping = fyne.TextWrapWord
		warn.Importance = widget.DangerImportance
		warn.SizeName = theme.SizeNameCaptionText
		lines.Add(warn)
	}

	button := func(icon fyne.Resource, tip string, tapped func()) fyne.CanvasObject {
		b := fynewidget.NewHoverForwardButtonWithIcon("", icon, tapped, getRow)
		b.Importance = widget.LowImportance
		setTooltip(b, tip)
		return b
	}
	right := container.New(tightHBox{spacing: rowIconGap},
		button(theme.ContentCopyIcon(), locale.T("Duplicate"), func() { t.duplicate(i) }),
		button(theme.DocumentCreateIcon(), locale.T("Edit"), func() { t.edit(i) }),
		button(theme.DeleteIcon(), locale.T("Delete"), func() { t.remove(i) }),
	)
	handle := fynewidget.NewDragHandle(t.group, i, getRow)
	setTooltip(handle, locale.T("Drag to reorder"))
	center := fynewidget.NewTapWrap(lines, func() { t.edit(i) })
	row = finalizeDragRow(t.rows, t.group, i, buildRowDragLead(handle, check), right, center, title)
}

func (t *mixinsTab) duplicate(i int) {
	list := t.list()
	m := mixin.Clone(list[i : i+1])[0]
	m.ID = corestate.MakeULID()
	// Второй такой же append внёс бы дубль тега: копия ждёт правки выключенной.
	m.Enabled = false
	next := append(append([]mixin.Mixin{}, list[:i+1]...), m)
	t.presenter.Model().Mixins = append(next, list[i+1:]...)
	t.changed()
}

func (t *mixinsTab) remove(i int) {
	id := t.list()[i].ID
	dialog.ShowConfirm(locale.T("Confirmation"), locale.Tf("Delete the mixin \"%s\"?", t.list()[i].DisplayName()), func(ok bool) {
		at := t.indexOf(id)
		if !ok || at < 0 {
			return
		}
		list := t.list()
		t.presenter.Model().Mixins = append(append([]mixin.Mixin{}, list[:at]...), list[at+1:]...)
		t.changed()
	}, t.win)
}

func (t *mixinsTab) indexOf(id string) int {
	for i, m := range t.list() {
		if m.ID == id {
			return i
		}
	}
	return -1
}

// edit открывает форму; i < 0 — новый миксин. Место ищется по id при
// сохранении: пока окно открыто, список можно переставить.
func (t *mixinsTab) edit(i int) {
	m := mixin.Mixin{Enabled: true, Op: mixin.OpAppend}
	if i >= 0 {
		m = t.list()[i]
	}
	list := mixin.Clone(t.list())
	// Сборка могла ещё идти: окно открывается сразу, конфиг приходит позже.
	config := func(use func(before func() *mixin.Config, err error)) {
		ready := func() {
			if t.base == nil {
				use(nil, t.baseErr)
				return
			}
			src := t.base
			use(func() *mixin.Config { return src.Before(list, i) }, nil)
		}
		if t.building {
			t.waiting = append(t.waiting, ready)
			return
		}
		ready()
	}
	showMixinWindow(t.presenter, m, config, func(saved mixin.Mixin) {
		if at := t.indexOf(saved.ID); at >= 0 {
			saved.Enabled = t.list()[at].Enabled
			t.list()[at] = saved
		} else {
			saved.ID = corestate.MakeULID()
			t.presenter.Model().Mixins = append(t.list(), saved)
		}
		t.changed()
	})
}

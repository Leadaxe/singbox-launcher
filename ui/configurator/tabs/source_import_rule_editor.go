// File source_import_rule_editor.go — окно одного правила импорта (SPEC 213):
// вкладка Rule — условия и действие, вкладка Matches — что правило сделает с
// нынешними узлами подписки. Matches считает тем же движком, что обновление.
package tabs

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/importrules"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

const (
	// importRulePathLimit — сколько путей предлагать в подсказке.
	importRulePathLimit = 60
	// importRulePreviewDelay — пауза после последней правки до пересчёта
	// совпадений: подписка бывает в тысячи узлов, считать на каждую букву незачем.
	importRulePreviewDelay = 300 * time.Millisecond

	importRulePathsHintText = "The path is a field of the node's JSON, for example server_port or tls.server_name. Leave it empty to search the whole node."
	importRuleReplaceHint   = "$1…$9 insert the groups of the regular expression. An empty value clears what was found."
)

type importRuleEditor struct {
	win     fyne.Window
	rule    importrules.Rule
	initial string
	samples []importrules.NodeInput
	paths   []string
	onSave  func(importrules.Rule)

	conds       *fyne.Container
	thenBlock   *fynewidget.SettingsBlock
	replaceRows []*fynewidget.SettingsRow // только у замены поля
	findRow     *fynewidget.SettingsRow
	createRow   *fynewidget.SettingsRow
	saveBtn     *widget.Button
	problem     *widget.Label

	tabs        *container.AppTabs
	matchesTab  *container.TabItem
	matchesHead *widget.Label
	hitsList    *widget.List
	hits        []string
	seq         int
	closed      bool
}

func openImportRuleEditor(
	rule importrules.Rule,
	isNew bool,
	samples []importrules.NodeInput,
	onSave func(importrules.Rule),
	onClosed func(),
) *importRuleEditor {
	e := &importRuleEditor{
		rule:    rule,
		samples: samples,
		paths:   importrules.FieldPaths(samples, importRulePathLimit),
		onSave:  onSave,
	}
	e.rule.Conditions = append([]importrules.Condition(nil), rule.Conditions...)
	if len(e.rule.Conditions) == 0 {
		e.rule.Conditions = importrules.NewRule().Conditions
	}
	e.initial = e.snapshot()

	title := locale.T("Edit import rule")
	if isNew {
		title = locale.T("New import rule")
	}
	e.win = fyne.CurrentApp().NewWindow(title)

	e.problem = widget.NewLabel("")
	e.problem.Wrapping = fyne.TextWrapWord
	e.problem.Importance = widget.WarningImportance
	e.saveBtn = widget.NewButton(locale.T("Save"), func() { e.save() })
	e.saveBtn.Importance = widget.HighImportance
	cancelBtn := widget.NewButton(locale.T("Cancel"), e.requestClose)

	e.matchesHead = widget.NewLabel("")
	e.matchesHead.Wrapping = fyne.TextWrapWord
	e.hitsList = widget.NewList(
		func() int { return len(e.hits) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.ListItemID, o fyne.CanvasObject) {
			if id >= 0 && id < len(e.hits) {
				o.(*widget.Label).SetText(e.hits[id])
			}
		})
	e.matchesTab = container.NewTabItem(locale.T("Matches"),
		container.NewBorder(e.matchesHead, nil, nil, nil, e.hitsList))
	e.tabs = container.NewAppTabs(
		container.NewTabItem(locale.T("Rule"), components.WheelScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(), e.buildForm()), container.NewVScroll)),
		e.matchesTab)

	bottom := container.NewVBox(e.problem,
		container.NewHBox(layout.NewSpacer(), cancelBtn, e.saveBtn))
	fynewidget.SetWindowContent(e.win, container.NewPadded(container.NewBorder(nil, bottom, nil, nil, e.tabs)))
	e.win.SetCloseIntercept(e.requestClose)
	e.win.SetOnClosed(func() {
		e.closed = true
		fynewidget.DestroyWindowToolTipLayer(e.win)
		onClosed()
	})
	e.changed()
	e.win.Resize(fyne.NewSize(760, 620))
	fynewidget.CenterOnScreen(e.win)
	e.win.Show()
	return e
}

func (e *importRuleEditor) snapshot() string {
	raw, _ := json.Marshal(e.rule)
	return string(raw)
}

func (e *importRuleEditor) dirty() bool { return !e.closed && e.snapshot() != e.initial }

// save отдаёт правило вкладке и закрывает окно; false — правило непригодно.
func (e *importRuleEditor) save() bool {
	if e.rule.Problem() != importrules.ProblemNone {
		return false
	}
	e.onSave(e.rule)
	e.win.Close()
	return true
}

func (e *importRuleEditor) requestClose() {
	if !e.dirty() {
		e.win.Close()
		return
	}
	showPendingEditDialog(e.win, locale.T("The rule has changes that were not saved."), locale.T("Save"), func(c pendingEditChoice) {
		switch c {
		case pendingEditApply:
			e.save() // непригодное правило остаётся в окне, причина — над кнопками
		case pendingEditDiscard:
			e.win.Close()
		}
	})
}

// changed — после любой правки: пригодность сразу, совпадения с паузой.
func (e *importRuleEditor) changed() {
	p := e.rule.Problem()
	e.problem.SetText(importRuleProblemText(p))
	if p == importrules.ProblemNone {
		e.problem.Hide()
		e.saveBtn.Enable()
	} else {
		e.problem.Show()
		e.saveBtn.Disable()
	}

	e.seq++
	seq := e.seq
	rule := e.rule
	rule.Conditions = append([]importrules.Condition(nil), e.rule.Conditions...)
	rule.Enabled = true
	samples := e.samples
	time.AfterFunc(importRulePreviewDelay, func() {
		var hits []string
		if p == importrules.ProblemNone {
			hits = importRuleHits(rule, samples)
		}
		fyne.Do(func() {
			if e.closed || seq != e.seq {
				return
			}
			e.showHits(hits, p == importrules.ProblemNone)
		})
	})
}

func (e *importRuleEditor) showHits(hits []string, valid bool) {
	e.hits = hits
	title := locale.T("Matches")
	switch {
	case !valid:
		e.matchesHead.SetText(locale.T("Finish the rule to see what it matches."))
	case len(e.samples) == 0:
		e.matchesHead.SetText(locale.T("The subscription has no nodes yet. Update it to see what the rule matches."))
	default:
		title = fmt.Sprintf("%s (%d)", title, len(hits))
		e.matchesHead.SetText(locale.Tf("The rule matches %d of %d nodes as they are now.", len(hits), len(e.samples)))
	}
	if e.matchesTab.Text != title {
		e.matchesTab.Text = title
		e.tabs.Refresh()
	}
	e.hitsList.Refresh()
}

// importRuleHits — строки вкладки Matches: имя узла и что с ним станет.
func importRuleHits(rule importrules.Rule, samples []importrules.NodeInput) []string {
	set := importrules.Compile([]importrules.Rule{rule})
	var hits []string
	for _, n := range samples {
		out, err := set.Apply(n)
		if err != nil || !out.Matched {
			continue
		}
		what := locale.T("no change, the value is already set")
		switch {
		case out.Disabled != nil && *out.Disabled:
			what = locale.T("will be turned off")
		case out.Disabled != nil:
			what = locale.T("will be turned on")
		case len(out.Trail) > 0:
			what = strings.Join(out.Trail, "; ")
		}
		hits = append(hits, n.Tag+" — "+what)
	}
	return hits
}

// ── Форма ────────────────────────────────────────────────────────

func (e *importRuleEditor) buildForm() fyne.CanvasObject {
	choice := func(labels []string, selected int, set func(i int)) *widget.Select {
		s := widget.NewSelect(labels, nil)
		s.SetSelectedIndex(selected)
		s.OnChanged = func(string) {
			set(s.SelectedIndex())
			e.changed()
		}
		return s
	}

	match := 0
	if e.rule.Match == importrules.MatchAny {
		match = 1
	}
	matchSel := choice([]string{locale.T("all conditions match"), locale.T("any condition matches")}, match, func(i int) {
		e.rule.Match = importrules.MatchAll
		if i == 1 {
			e.rule.Match = importrules.MatchAny
		}
	})

	e.conds = container.NewVBox()
	e.rebuildConditions()
	addCond := widget.NewButtonWithIcon(locale.T("Add condition"), theme.ContentAddIcon(), func() {
		e.rule.Conditions = append(e.rule.Conditions, importrules.Condition{Op: importrules.OpContains})
		e.rebuildConditions()
		e.changed()
	})
	pathsHint := fynewidget.NewNote(locale.T(importRulePathsHintText))

	actions := []importrules.Action{importrules.ActionReplace, importrules.ActionDisable, importrules.ActionEnable}
	action := 0
	for i, a := range actions {
		if a == e.rule.Action {
			action = i
		}
	}
	actionSel := choice([]string{locale.T("Replace a field"), locale.T("Turn the node off"), locale.T("Turn the node on")}, action, func(i int) {
		e.rule.Action = actions[i]
		e.syncVisible()
	})

	target := e.pathEntry(e.rule.TargetPath, func(s string) { e.rule.TargetPath = s })
	mode := 0
	if e.rule.ReplaceMode == importrules.ModeSubstitute {
		mode = 1
	}
	modeSel := choice([]string{locale.T("Set the whole value"), locale.T("Replace a part of the value")}, mode, func(i int) {
		e.rule.ReplaceMode = importrules.ModeSet
		if i == 1 {
			e.rule.ReplaceMode = importrules.ModeSubstitute
		}
		e.syncVisible()
	})
	find := e.textEntry(e.rule.Substitute, func(s string) { e.rule.Substitute = s })
	find.SetPlaceHolder(locale.T("empty — the value of the condition on the same path"))
	value := e.textEntry(e.rule.Replacement, func(s string) { e.rule.Replacement = s })

	var create *fynewidget.Switch
	e.createRow, create = fynewidget.NewSwitchRow(locale.T("Create the field if the node has none"), "", nil)
	create.SetChecked(!e.rule.OnlyExisting)
	create.OnChanged = func(on bool) {
		e.rule.OnlyExisting = !on
		e.changed()
	}

	field := func(label, note string, o fyne.CanvasObject) *fynewidget.SettingsRow {
		return fynewidget.NewSettingsRow(label, note, fynewidget.FixedWidth(importRuleFieldWidth, o))
	}
	e.findRow = field(locale.T("Find"), "", find)
	e.replaceRows = []*fynewidget.SettingsRow{
		field(locale.T("Target path"), "", target),
		field(locale.T("Mode"), "", modeSel),
		field(locale.T("New value"), locale.T(importRuleReplaceHint), value),
	}
	e.thenBlock = fynewidget.NewSettingsBlock("",
		fynewidget.NewSettingsRow(locale.T("Then"), "", fynewidget.FitSelect(actionSel)),
		e.replaceRows[0], e.replaceRows[1], e.findRow, e.replaceRows[2], e.createRow)
	e.syncVisible()

	return fynewidget.NewCards(
		fynewidget.NewSettingsBlock("",
			fynewidget.NewSettingsRow(locale.T("If"), "", fynewidget.FitSelect(matchSel)),
			fynewidget.SettingsContent(container.NewVBox(e.conds, container.NewHBox(addCond), pathsHint))),
		e.thenBlock,
	)
}

// importRuleFieldWidth — ширина полей формы: в них пути и шаблоны поиска.
const importRuleFieldWidth = 420

func (e *importRuleEditor) syncVisible() {
	if e.thenBlock == nil {
		return
	}
	replace := e.rule.Action == importrules.ActionReplace
	part := e.rule.ReplaceMode == importrules.ModeSubstitute
	for _, row := range e.replaceRows {
		row.Hidden = !replace
	}
	e.findRow.Hidden = !replace || !part
	e.createRow.Hidden = !replace || part
	e.thenBlock.Refresh()
}

func (e *importRuleEditor) textEntry(text string, set func(string)) *widget.Entry {
	w := widget.NewEntry()
	w.SetText(text)
	w.OnChanged = func(s string) {
		set(s)
		e.changed()
	}
	return w
}

func (e *importRuleEditor) pathEntry(text string, set func(string)) *widget.SelectEntry {
	w := widget.NewSelectEntry(e.paths)
	w.SetPlaceHolder(locale.T("whole node"))
	w.SetText(text)
	w.OnChanged = func(s string) {
		set(strings.TrimSpace(s))
		e.changed()
	}
	return w
}

func (e *importRuleEditor) rebuildConditions() {
	ops := []importrules.Op{importrules.OpContains, importrules.OpEquals, importrules.OpMatches}
	labels := []string{locale.T("contains"), locale.T("equals"), locale.T("matches regex")}
	e.conds.Objects = nil
	for i := range e.rule.Conditions {
		i := i
		c := e.rule.Conditions[i]
		path := e.pathEntry(c.Path, func(s string) { e.rule.Conditions[i].Path = s })
		op := widget.NewSelect(labels, nil)
		for j := range ops {
			if ops[j] == c.Op {
				op.SetSelectedIndex(j)
			}
		}
		op.OnChanged = func(string) {
			e.rule.Conditions[i].Op = ops[op.SelectedIndex()]
			e.changed()
		}
		value := e.textEntry(c.Pattern, func(s string) { e.rule.Conditions[i].Pattern = s })
		value.SetPlaceHolder(locale.T("Value"))

		flag := func(label string, on bool, set func(bool)) *widget.Check {
			ch := widget.NewCheck(label, nil)
			ch.SetChecked(on)
			ch.OnChanged = func(v bool) {
				set(v)
				e.changed()
			}
			return ch
		}
		not := flag(locale.T("not"), c.Negate, func(v bool) { e.rule.Conditions[i].Negate = v })
		exact := flag(locale.T("match case"), c.CaseSensitive, func(v bool) { e.rule.Conditions[i].CaseSensitive = v })
		del := fynewidget.NewIconButton(theme.DeleteIcon(), locale.T("Delete"), func() {
			rest := append([]importrules.Condition(nil), e.rule.Conditions[:i]...)
			e.rule.Conditions = append(rest, e.rule.Conditions[i+1:]...)
			e.rebuildConditions()
			e.changed()
		})
		del.Importance = widget.LowImportance
		if len(e.rule.Conditions) == 1 {
			del.Disable()
		}
		e.conds.Add(container.NewBorder(nil, nil, nil, container.NewHBox(not, exact, del),
			container.NewGridWithColumns(3, path, op, value)))
	}
	e.conds.Refresh()
}

// File source_import_rules_tab.go — вкладка «Import rules» окна подписки
// (SPEC 213): список правил, общий тумблер и плашка «правила изменились».
//
// Вкладка правит рабочую копию окна, как остальные: в модель правила уходят
// по Save. Исключение — «Update now»: обновление читает модель, поэтому
// правила пишутся в неё сразу, иначе обновление прошло бы по прежним.
package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/config/importrules"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Длинные тексты локализации: ключ = английский текст.
const (
	importRulesHintText    = "Rules change or turn off the nodes of this subscription on every update."
	importRulesChangedText = "Rules changed. Update the subscription to apply them."
	importRulesEmptyText   = "No rules yet. Add one to fix wrong parameters or turn off nodes."
	importRulesFailedText  = "The update did not bring nodes, the rules are not applied. The reason is on the Overview tab."
)

// importRulesTab — состояние вкладки.
type importRulesTab struct {
	content fyne.CanvasObject

	win fyne.Window
	// edited — рабочая копия окна; live — запись модели. nil — источник исчез.
	edited func() *wizardmodels.Source
	live   func() *wizardmodels.Source
	// fetch запускает обновление подписки; итог приходит в Fetched.
	fetch func()

	rows      *fyne.Container
	banner    *fyne.Container
	updateBtn *widget.Button
	errLabel  *widget.Label
	editor    *importRuleEditor
}

func newImportRulesTab(
	win fyne.Window,
	edited, live func() *wizardmodels.Source,
	fetch func(),
) *importRulesTab {
	t := &importRulesTab{win: win, edited: edited, live: live, fetch: fetch}

	enabled := widget.NewCheck(locale.T("Enable import rules"), nil)
	if s := edited(); s != nil {
		enabled.SetChecked(s.ImportRulesOn())
	}
	enabled.OnChanged = func(on bool) {
		if s := t.edited(); s != nil {
			s.SetImportRulesOn(on)
			t.syncBanner()
		}
	}
	hint := fynewidget.NewLabel(locale.T(importRulesHintText))
	hint.Wrapping = fyne.TextWrapWord
	hint.Importance = widget.LowImportance

	changed := widget.NewLabel(locale.T(importRulesChangedText))
	changed.Wrapping = fyne.TextWrapWord
	changed.Importance = widget.WarningImportance
	t.updateBtn = widget.NewButton(locale.T("Update now"), t.updateNow)
	t.banner = container.NewBorder(nil, nil, nil, container.NewCenter(t.updateBtn), changed)
	t.errLabel = widget.NewLabel("")
	t.errLabel.Wrapping = fyne.TextWrapWord
	t.errLabel.Importance = widget.DangerImportance
	t.errLabel.Hide()

	t.rows = container.NewVBox()
	addBtn := widget.NewButtonWithIcon(locale.T("Add rule"), theme.ContentAddIcon(), func() {
		t.openEditor(-1)
	})
	top := container.NewVBox(enabled, hint, t.banner, t.errLabel, widget.NewSeparator())
	t.content = container.NewBorder(top,
		container.NewHBox(addBtn, layout.NewSpacer()), nil, nil,
		container.NewVScroll(t.rows))
	t.rebuild()
	return t
}

// setRules кладёт новый список: срез в состоянии на месте не правится.
func (t *importRulesTab) setRules(rules []importrules.Rule) {
	s := t.edited()
	if s == nil {
		return
	}
	if len(rules) == 0 {
		rules = nil
	}
	s.ImportRules = rules
	t.rebuild()
}

func (t *importRulesTab) rules() []importrules.Rule {
	if s := t.edited(); s != nil {
		return append([]importrules.Rule(nil), s.ImportRules...)
	}
	return nil
}

// busy — открыт редактор правила: список под ним не двигаем, иначе «Save»
// редактора записал бы правило на чужое место.
func (t *importRulesTab) busy() bool {
	if t.editor == nil {
		return false
	}
	t.editor.win.RequestFocus()
	return true
}

func (t *importRulesTab) rebuild() {
	rules := t.rules()
	t.rows.Objects = nil
	if len(rules) == 0 {
		empty := fynewidget.NewLabel(locale.T(importRulesEmptyText))
		empty.Wrapping = fyne.TextWrapWord
		empty.Importance = widget.LowImportance
		t.rows.Add(empty)
	}
	for i := range rules {
		t.rows.Add(t.row(i, rules[i], len(rules)))
	}
	t.rows.Refresh()
	t.syncBanner()
}

func (t *importRulesTab) row(i int, r importrules.Rule, total int) fyne.CanvasObject {
	check := widget.NewCheck("", nil)
	check.SetChecked(r.Enabled)
	check.OnChanged = func(on bool) {
		if t.busy() {
			t.rebuild()
			return
		}
		rules := t.rules()
		rules[i].Enabled = on
		t.setRules(rules)
	}

	summary := fynewidget.NewTipLabel(r.Summary())
	summary.Truncation = fyne.TextTruncateEllipsis
	summary.SetToolTip(r.Summary())
	if !r.Enabled {
		summary.Importance = widget.LowImportance
	}

	button := func(icon fyne.Resource, tip string, enabled bool, tapped func()) fyne.CanvasObject {
		b := ttwidget.NewButtonWithIcon("", icon, func() {
			if !t.busy() {
				tapped()
			}
		})
		b.Importance = widget.LowImportance
		fynewidget.SetToolTipSafe(b, tip)
		if !enabled {
			b.Disable()
		}
		return b
	}
	move := func(to int) func() {
		return func() {
			rules := t.rules()
			rules[i], rules[to] = rules[to], rules[i]
			t.setRules(rules)
		}
	}
	right := container.NewHBox()
	if p := r.Problem(); p != importrules.ProblemNone {
		bad := ttwidget.NewLabel(locale.T("invalid — skipped"))
		bad.Importance = widget.DangerImportance
		bad.SetToolTip(importRuleProblemText(p))
		right.Add(bad)
	}
	right.Add(button(theme.DocumentCreateIcon(), locale.T("Edit"), true, func() { t.openEditor(i) }))
	right.Add(button(theme.MoveUpIcon(), locale.T("Move up"), i > 0, move(i-1)))
	right.Add(button(theme.MoveDownIcon(), locale.T("Move down"), i < total-1, move(i+1)))
	right.Add(button(theme.DeleteIcon(), locale.T("Delete"), true, func() {
		dialog.ShowConfirm(locale.T("Confirmation"), locale.Tf("Delete the rule \"%s\"?", r.Summary()), func(ok bool) {
			if !ok {
				return
			}
			rules := t.rules()
			if i < len(rules) {
				t.setRules(append(rules[:i], rules[i+1:]...))
			}
		}, t.win)
	}))
	return container.NewBorder(nil, nil, check, right, summary)
}

// syncBanner — плашка видна, пока узлы получены не с теми правилами, что на
// вкладке.
func (t *importRulesTab) syncBanner() {
	edited, live := t.edited(), t.live()
	stale := false
	if edited != nil && live != nil {
		probe := corestate.Source{
			ImportRules:        edited.ImportRules,
			ImportRulesEnabled: edited.ImportRulesEnabled,
			Nodes:              live.Nodes,
			UpdateStatus:       live.UpdateStatus,
		}
		probe.Kind = live.Kind
		stale = probe.ImportRulesStale()
	}
	if stale {
		t.banner.Show()
	} else {
		t.banner.Hide()
		t.errLabel.Hide()
	}
}

func (t *importRulesTab) updateNow() {
	edited, live := t.edited(), t.live()
	if edited == nil || live == nil || t.busy() {
		return
	}
	live.ImportRules = edited.ImportRules
	live.ImportRulesEnabled = edited.ImportRulesEnabled
	t.errLabel.Hide()
	t.updateBtn.Disable()
	t.fetch()
}

// Fetched — обновление подписки закончилось (из любой вкладки окна).
func (t *importRulesTab) Fetched(err error) {
	asked := t.updateBtn.Disabled()
	t.updateBtn.Enable()
	t.syncBanner()
	if !asked || !t.banner.Visible() {
		return
	}
	text := locale.T(importRulesFailedText)
	if err != nil {
		text = err.Error()
	}
	t.errLabel.SetText(text)
	t.errLabel.Show()
}

// openEditor открывает редактор правила; index < 0 — новое правило.
func (t *importRulesTab) openEditor(index int) {
	if t.busy() {
		return
	}
	live := t.live()
	if live == nil {
		return
	}
	rule := importrules.NewRule()
	if rules := t.rules(); index >= 0 && index < len(rules) {
		rule = rules[index]
	}
	// Образцы — те узлы, которых правила и касаются (config.ApplyImportRules).
	var samples []importrules.NodeInput
	for i := range live.Nodes {
		n := &live.Nodes[i]
		if n.Kind == corestate.SourceKindServer && !n.Service && len(n.Body) > 0 {
			samples = append(samples, importrules.NodeInput{Tag: n.Tag, Body: n.Body})
		}
	}
	t.editor = openImportRuleEditor(rule, index < 0, samples,
		func(r importrules.Rule) {
			rules := t.rules()
			if index >= 0 && index < len(rules) {
				rules[index] = r
			} else {
				rules = append(rules, r)
			}
			t.setRules(rules)
		},
		func() { t.editor = nil })
}

// Close закрывает редактор вместе с окном подписки.
func (t *importRulesTab) Close() {
	if t.editor != nil {
		t.editor.win.Close()
	}
}

// Guard — незаписанная правка в открытом редакторе правила: Save и закрытие
// окна подписки спрашивают о ней так же, как о правке JSON.
func (t *importRulesTab) Guard(applyLabel string) pendingEditGuard {
	return pendingEditGuard{
		pending: func() bool { return t.editor != nil && t.editor.dirty() },
		ask: func(answer func(pendingEditChoice)) {
			showPendingEditDialog(t.win, locale.T("The open import rule has unsaved changes."), applyLabel, answer)
		},
		apply: func(onApplied func()) {
			e := t.editor
			if e == nil {
				onApplied()
				return
			}
			if !e.save() {
				e.win.RequestFocus()
				return
			}
			onApplied()
		},
		discard: t.Close,
	}
}

// importRuleProblemText — причина непригодности правила словами.
func importRuleProblemText(p importrules.Problem) string {
	switch p {
	case importrules.ProblemNone:
		return ""
	case importrules.ProblemNoCondition:
		return locale.T("Fill in the value of at least one condition.")
	case importrules.ProblemBadRegex:
		return locale.T("The regular expression is not valid. Look-around and back-references are not supported.")
	case importrules.ProblemNoTarget:
		return locale.T("Set the target path: the field to write the new value to.")
	case importrules.ProblemNoNeedle:
		return locale.T("Set what to find inside the value.")
	case importrules.ProblemBadTarget:
		return locale.T("The target path has an empty part or a part that starts with //.")
	}
	return string(p)
}

// importRulesTrail — след правил в окне узла подписки; nil — следа нет.
func importRulesTrail(n *wizardmodels.Node) fyne.CanvasObject {
	if len(n.RuleChanges) == 0 {
		return nil
	}
	text := locale.T("Changed by import rules:")
	for _, c := range n.RuleChanges {
		text += "\n" + c
	}
	l := fynewidget.NewLabel(text)
	l.Wrapping = fyne.TextWrapBreak
	l.Importance = widget.LowImportance
	return l
}

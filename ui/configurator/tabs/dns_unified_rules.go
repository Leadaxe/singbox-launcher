// File dns_unified_rules.go — единый renderer строк DNS-правил для DNS tab
// (SPEC 062-F-N WIZARD_DNS_RULES_UNIFIED_ORDER).
//
// Обходит model.DNSRuleOrder в порядке слотов; для каждого slot dispatch'ит:
//   - DNSSlotKindPresetRef → preset DNS rule row (🔗 prefix, read-only body,
//     View JSON, 🔒 на required preset)
//   - DNSSlotKindUser → user DNS rule row (→ prefix, edit/delete, summary)
//
// DNS-части правил вкладки Rules стоят одним блоком в порядке самих правил;
// перетаскивают правила, добавленные здесь, и этот блок целиком
// (wizardmodels.DNSRuleUnits). Delete для user-rule делает append +
// CompactDNSRuleOrderIndices; preset-rule удалить нельзя (он живёт, пока активен
// preset-ref на вкладке Rules).
package tabs

import (
	"fmt"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/build"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	"singbox-launcher/ui/configurator/dialogs"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// buildUnifiedDNSRuleRows — обходит model.DNSRuleOrder и рендерит per-row
// строку. Порядок, enable, edit и delete (для user), View (для preset).
func buildUnifiedDNSRuleRows(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	parentWindow fyne.Window,
	selection *fynewidget.RowSelection,
	refreshAll func(),
) *rowList {
	// Drag group for this rebuild; discarded together with the rows it tracks
	// (same lifecycle as the Rules tab group — see CreateRulesTab).
	dragGroup := fynewidget.NewDragReorderGroup(func(from, to int) {
		moveDNSUnit(presenter, model, from, to, refreshAll)
	})
	rows := &rowList{selection: selection, group: dragGroup}
	// DNS-зеркала правил (SPEC 172) — строки только для чтения на том месте,
	// где их поставит сборка. В перетаскивании не участвуют: группа считает
	// место по зарегистрированным строкам.
	mirrors := ruleDNSMirrorRowsByPos(model)
	units := wizardmodels.DNSRuleUnits(model)
	slot := 0
	hasBlock := false
	for place, unit := range units {
		if unit[0].Kind == wizardmodels.DNSSlotKindUser {
			if i := unit[0].Index; i >= 0 && i < len(model.DNSUserRules) {
				buildSingleDNSUserRuleRow(presenter, model, parentWindow, rows, i, place, len(units) > 1, refreshAll)
			}
			slot++
			continue
		}
		// Блок правил вкладки Rules: строки внутри стоят в их порядке, ручка
		// одна на всех.
		hasBlock = true
		inner := &rowList{selection: selection}
		for _, s := range unit {
			for _, cr := range mirrors[slot] {
				buildRuleDNSMirrorRow(presenter, model, inner, cr)
			}
			if s.Index >= 0 && s.Index < len(model.PresetRefs) {
				buildSingleDNSPresetRuleRow(presenter, model, parentWindow, inner, s.Index)
			}
			slot++
		}
		for _, cr := range mirrors[slot] {
			buildRuleDNSMirrorRow(presenter, model, inner, cr)
		}
		rows.addBlock(ruleDNSBlockHead(), inner.rows, place, len(units) > 1)
	}
	if !hasBlock { // DNS-частей из библиотеки нет: сборка ставит остальные в конец
		inner := &rowList{selection: selection}
		for _, cr := range mirrors[len(model.DNSRuleOrder)] {
			buildRuleDNSMirrorRow(presenter, model, inner, cr)
		}
		if len(inner.rows) > 0 {
			rows.addBlock(ruleDNSBlockHead(), inner.rows, -1, false)
		}
	}
	return rows
}

// ruleDNSBlockHead — первая строка блока правил вкладки Rules.
func ruleDNSBlockHead() *fynewidget.ListRow {
	head := fynewidget.NewListRow()
	head.SetName(theme.ListIcon(), locale.T("From routing rules"), "")
	head.SetDetails(fynewidget.RowPart{Text: locale.T("Order and switches are on the Rules tab")})
	return head
}

// addShowInRules — стрелка справа: к этому же правилу на вкладке Rules.
func addShowInRules(presenter *wizardpresentation.WizardPresenter, row *fynewidget.ListRow, rule interface{}) {
	show := fynewidget.NewIconButton(theme.NavigateNextIcon(), locale.T("Show on the Rules tab"), func() { showInRules(presenter, rule) })
	show.Importance = widget.LowImportance
	row.AddAlways(show)
}

// ruleDNSMirrorRowsByPos — включённые правила с действующим DNS-зеркалом,
// разложенные по месту в model.DNSRuleOrder (TEMPLATE_LANG §6.11): ключ —
// индекс слота, перед которым встаёт зеркало; len(DNSRuleOrder) — в конце.
func ruleDNSMirrorRowsByPos(model *wizardmodels.WizardModel) map[int][]*wizardmodels.RuleState {
	order := model.DNSRuleOrder
	presetNum := func(i int) (int, bool) {
		s := order[i]
		if s.Kind != wizardmodels.DNSSlotKindPresetRef || s.Index < 0 || s.Index >= len(model.PresetRefs) {
			return 0, false
		}
		if n := model.PresetRefs[s.Index].Num; n != nil {
			return *n, true
		}
		return corestate.DefaultRuleNum, true
	}
	inSlot := func(i int) bool { return order[i].Kind == wizardmodels.DNSSlotKindPresetRef }

	var rules []*wizardmodels.RuleState
	for _, cr := range model.CustomRules {
		if cr == nil || !cr.Enabled {
			continue
		}
		if text, _ := ruleDNSMirrorRowText(model, cr); text != "" {
			rules = append(rules, cr)
		}
	}
	ruleNum := func(cr *wizardmodels.RuleState) int {
		if cr.Num != nil {
			return *cr.Num
		}
		return corestate.DefaultRuleNum
	}
	sort.SliceStable(rules, func(i, j int) bool { return ruleNum(rules[i]) < ruleNum(rules[j]) })

	out := make(map[int][]*wizardmodels.RuleState)
	for _, cr := range rules {
		pos := build.RuleDNSMirrorIndex(len(order), ruleNum(cr), presetNum, inSlot)
		out[pos] = append(out[pos], cr)
	}
	return out
}

// ruleDNSMirrorText — что делает DNS-опция правила («DNS: tag · IPv4 only»,
// «Fixed IP: 192.168.1.10»);
// пусто — опций нет или сборка зеркала не выпустит (гейт, пустой матчер).
func ruleDNSMirrorText(cr *wizardmodels.RuleState) string {
	if cr == nil || cr.DNS.IsZero() {
		return ""
	}
	if _, ok := build.RuleDNSMirrorMatch(cr.Rule.Rule); !ok {
		return ""
	}
	var parts []string
	if cr.DNS.BlockHTTPS && build.RuleDNSBlockHTTPSAvailable(cr.Rule.Rule, ruleStateIsSRS(cr)) {
		parts = append(parts, locale.T("no HTTPS records"))
	}
	if cr.DNS.FixedActive() {
		v4, v6 := cr.DNS.FixedAddrs()
		parts = append(parts, fmt.Sprintf(locale.T("Fixed IP: %s"), strings.Join(append(v4, v6...), ", ")))
		return strings.Join(parts, " · ")
	}
	if cr.DNS.Enabled && cr.DNS.ServerTag != "" {
		parts = append(parts, fmt.Sprintf(locale.T("DNS: %s"), cr.DNS.ServerTag))
	}
	switch corestate.RuleIPStrategy(cr.DNS) {
	case "ipv4_only":
		parts = append(parts, locale.T("IPv4 only"))
	case "ipv6_only":
		parts = append(parts, locale.T("IPv6 only"))
	}
	return strings.Join(parts, " · ")
}

// ruleStateIsSRS — правило Конфигуратора уходит в запись вида srs: ссылки
// `refs` в дереве тела (SPEC 188) или legacy-вид с RuleSets.
func ruleStateIsSRS(cr *wizardmodels.RuleState) bool {
	return len(wizardmodels.RuleStateRuleSets(cr)) > 0
}

// ruleDNSMirrorIsEmpty — DNS-опция правила включена, а зеркало пустое (SPEC
// 188 §5): ни в одном узле дерева нет условия, видимого DNS-слою.
func ruleDNSMirrorIsEmpty(cr *wizardmodels.RuleState) bool {
	return cr != nil && build.RuleDNSMirrorEmpty(cr.Rule.Rule, cr.DNS)
}

// ruleDNSMirrorRowText — подпись DNS-опций в строке правила: что делает
// зеркало, а при пустом зеркале — «DNS options have no effect…»; пусто —
// опций нет. warn — строка идёт со значком предупреждения.
func ruleDNSMirrorRowText(model *wizardmodels.WizardModel, cr *wizardmodels.RuleState) (text string, warn bool) {
	// У правила из нескольких частей DNS-зеркала нет (контракт 1.1.215).
	if wizardmodels.IsMultiPartRule(cr) {
		return "", false
	}
	if t := ruleDNSMirrorText(cr); t != "" {
		if note := dialogs.DNSRuleFateText(build.DNSOptionFate(cr.Rule.Rule, model.Target), true); note != "" {
			return t + "  ·  " + note, true
		}
		return t, false
	}
	if ruleDNSMirrorIsEmpty(cr) {
		return dialogs.RuleDNSNoEffect(), true
	}
	return "", false
}

// ruleDNSServerUsers — имена включённых правил, чьё DNS-зеркало ведёт на
// сервер tag.
func ruleDNSServerUsers(model *wizardmodels.WizardModel, tag string) []string {
	if tag == "" {
		return nil
	}
	var out []string
	for _, cr := range model.CustomRules {
		if cr == nil || !cr.Enabled || cr.DNS == nil || !cr.DNS.Enabled || cr.DNS.ServerTag != tag || cr.DNS.FixedActive() {
			continue
		}
		if ruleDNSMirrorText(cr) != "" {
			out = append(out, cr.Rule.Label)
		}
	}
	return out
}

// ruleDNSRowTipText — откуда строка DNS-части правила.
const ruleDNSRowTipText = "This is the DNS part of a rule. Change it or turn it off in the window of the rule, on the Rules tab."

// buildRuleDNSMirrorRow — строка DNS-зеркала правила: только для чтения,
// правится в окне правила на вкладке Rules.
func buildRuleDNSMirrorRow(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, rows *rowList, cr *wizardmodels.RuleState) {
	text, warn := ruleDNSMirrorRowText(model, cr)
	row := fynewidget.NewListRow()
	row.SetName(icons.Clip, cr.Rule.Label, "")
	tip := locale.T(ruleDNSRowTipText)
	row.ToolTip = cr.Rule.Label + "\n" + text + "\n" + tip
	part := fynewidget.RowPart{Text: text, ToolTip: text + "\n" + tip}
	if warn {
		part.Color = theme.ColorNameWarning
	}
	var details fynewidget.RowDetails
	details.Part(part)
	row.SetDetails(details...)

	addShowInRules(presenter, row, cr)
	rows.add(row, cr, -1, false)
}

// dnsUserRuleNote — что ядро 1.15 не возьмёт из DNS-правила человека; пусто — всё.
func dnsUserRuleNote(model *wizardmodels.WizardModel, body map[string]interface{}) string {
	return dialogs.DNSRuleFateText(build.DNSRuleFate(body, presetRuleSets(model), model.Target), false)
}

// buildSingleDNSUserRuleRow — один tile для DNSUserRules[userIdx].
// Edit открывает диалог, Delete убирает запись и slot.
func buildSingleDNSUserRuleRow(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	parentWindow fyne.Window,
	rows *rowList,
	userIdx, slotIdx int,
	movable bool,
	refreshAll func(),
) {
	ur := &model.DNSUserRules[userIdx]

	open := func() { showEditUserDNSRuleDialog(presenter, parentWindow, userIdx, refreshAll) }

	name, kind := dnsRuleTitle(ur.Body)
	row := fynewidget.NewListRow()
	row.SetName(theme.ListIcon(), name, "")
	row.ToolTip = dnsRuleJSON(ur.Body)
	row.Off = !ur.Enabled
	var details fynewidget.RowDetails
	if note := dnsUserRuleNote(model, ur.Body); note != "" {
		details.Part(fynewidget.RowPart{Text: note, Color: theme.ColorNameWarning, ToolTip: note, Tapped: open})
	}
	if server := dnsJSONStringField(ur.Body, "server"); server != "" {
		details.Words(locale.Tf("server %s", server))
	}
	details.Data(kind)
	row.SetDetails(details...)

	// Per-row enable toggle. DNSUserRule.Enabled — disabled → skip emit на Save.
	enable := fynewidget.NewSwitch(nil)
	enable.Checked = ur.Enabled
	enable.OnChanged = func(on bool) {
		ur.Enabled = on
		row.Off = !on
		row.Refresh()
		// Sync DNSRulesText (deprecated derived view) для совместимости с
		// raw-JSON editor toggle.
		model.DNSRulesText = wizardmodels.DNSUserRulesToText(model.DNSUserRules)
		syncDNSRulesTextToHiddenEntry(presenter)
		presenter.MarkAsChanged()
	}

	row.AddAction("", theme.DocumentCreateIcon(), locale.T("Edit"), open)
	row.AddAction("", theme.DeleteIcon(), locale.T("Delete"), func() {
		dialog.ShowConfirm(
			locale.T("Confirmation"),
			locale.T("Delete this DNS rule?"),
			func(ok bool) {
				if !ok {
					return
				}
				deletedIdx := userIdx
				if deletedIdx < 0 || deletedIdx >= len(model.DNSUserRules) {
					return
				}
				rows.selection.Key = nil // ключ — номер правила, за удалённым они сдвинутся
				model.DNSUserRules = append(model.DNSUserRules[:deletedIdx], model.DNSUserRules[deletedIdx+1:]...)
				wizardmodels.CompactDNSRuleOrderIndices(model, wizardmodels.DNSSlotKindUser, deletedIdx)
				model.DNSRulesText = wizardmodels.DNSUserRulesToText(model.DNSUserRules)
				presenter.MarkAsChanged()
				if refreshAll != nil {
					refreshAll()
				}
			},
			parentWindow,
		)
	})
	row.AddAlways(enable)
	rows.add(row, fmt.Sprintf("dns rule:%d", userIdx), slotIdx, movable)
}

// buildSingleDNSPresetRuleRow — один tile для preset-ref DNS rule.
// Тело только для чтения (окно View).
func buildSingleDNSPresetRuleRow(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	parentWindow fyne.Window,
	rows *rowList,
	refIdx int,
) {
	pr := model.PresetRefs[refIdx]

	var tplPreset *wizardtemplate.Preset
	if model.TemplateData != nil {
		for i := range model.TemplateData.Presets {
			if model.TemplateData.Presets[i].ID == pr.Ref {
				tplPreset = &model.TemplateData.Presets[i]
				break
			}
		}
	}

	// Skip slot entirely if preset has no dns_rule (template doesn't define one).
	// Это не должно случаться при правильно построенном DNSRuleOrder, но defensive.
	if tplPreset == nil || !tplPreset.PresetHasDNSRule() {
		return
	}

	presetLabel := tplPreset.Label
	if presetLabel == "" {
		presetLabel = tplPreset.ID
	}
	row := fynewidget.NewListRow()
	row.SetName(icons.Link, presetLabel, "")
	row.ToolTip = presetLabel + "\n" + locale.T(ruleDNSRowTipText)
	row.Off = !pr.Enabled || !pr.IsDNSRuleEnabled()
	var details fynewidget.RowDetails
	// LxBox §578, SPEC 166: у пресета с обходом узлов (for_each_node /
	// for_each_node_do) строка называет узлы, прошедшие его #filter.
	if served := wizardbusiness.PresetServedTags(model, tplPreset, pr.Vars); served != nil {
		nodes := wizardbusiness.PresetServedNodesLabel(served)
		details.Data(nodes)
		row.ToolTip += "\n" + nodes
	}
	row.SetDetails(details...)

	// Resolve dns_rule body для tooltip + View JSON. SPEC 085.1: пресет может
	// нести несколько DNS-правил под одним slot'ом — для summary берём первое
	// доступное (singular DNSRule, иначе первый элемент DNSRules).
	frags, _, ok := wizardbusiness.ExpandPresetForView(model, tplPreset, pr.Vars)
	var ruleBody map[string]interface{}
	if ok {
		if frags.DNSRule != nil {
			ruleBody = frags.DNSRule
		} else if len(frags.DNSRules) > 0 {
			ruleBody = frags.DNSRules[0]
		}
	}

	if ruleBody != nil {
		row.ToolTip += "\n" + dnsRuleJSON(ruleBody)
	}

	row.AddAction("", theme.SearchIcon(), locale.T("View"), func() {
		body := ruleBody
		if body == nil {
			body = map[string]interface{}{}
		}
		showBundledDNSRuleDetailsDialog(parentWindow, tplPreset, body)
	})
	addShowInRules(presenter, row, pr)
	rows.add(row, "dns preset:"+pr.Ref, -1, false)
}

// moveDNSUnit — переносит правило или блок с места from на to
// (drag-and-drop). Refresh rebuild'ит весь список — тот же паттерн, что
// moveSlot в rules_unified_rows.go.
func moveDNSUnit(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, from, to int, refreshAll func()) {
	if !wizardmodels.MoveDNSRuleUnit(model, from, to) {
		return
	}
	wizardbusiness.InvalidateNodePool(model) // drop cached preview so Preview tab reflects new order
	wizardbusiness.InvalidateSourceNodeCounts(model)
	presenter.MarkAsChanged()
	if refreshAll != nil {
		refreshAll()
	}
}

// addDNSUserRule — append new DNSUserRule + add slot to DNSRuleOrder.
// Используется кнопкой "+ Add Rule" в DNS tab. After save dialog, the dialog
// caller invokes this to persist.
func addDNSUserRule(model *wizardmodels.WizardModel, body map[string]interface{}) {
	if model == nil {
		return
	}
	newIdx := len(model.DNSUserRules)
	model.DNSUserRules = append(model.DNSUserRules, wizardmodels.DNSUserRule{
		Enabled: true,
		Body:    body,
	})
	model.DNSRuleOrder = append(model.DNSRuleOrder, wizardmodels.DNSRuleSlot{
		Kind:  wizardmodels.DNSSlotKindUser,
		Index: newIdx,
	})
	model.DNSRulesText = wizardmodels.DNSUserRulesToText(model.DNSUserRules)
}

// syncDNSRulesTextToHiddenEntry — пишет model.DNSRulesText в hidden
// DNSRulesEntry widget. Hidden widget остался от legacy editor mode и
// читается syncGUIToModelDNS на Save — без этого SyncGUIToModel перетёр
// бы model.DNSRulesText пустой строкой widget.Text.
func syncDNSRulesTextToHiddenEntry(presenter *wizardpresentation.WizardPresenter) {
	if presenter == nil {
		return
	}
	if gs := presenter.GUIState(); gs != nil && gs.DNSRulesEntry != nil {
		m := presenter.Model()
		if m != nil && gs.DNSRulesEntry.Text != m.DNSRulesText {
			gs.DNSRulesEntry.SetText(m.DNSRulesText)
		}
	}
}

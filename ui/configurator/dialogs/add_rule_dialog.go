// Package dialogs содержит диалоговые окна визарда конфигурации.
//
// Файл add_rule_dialog.go — окно добавления и правки пользовательского
// правила маршрутизации (SPEC 188 §6): имя, стопка условий (форма) или тело
// JSON, выход (Direction), настройки наборов, вкладки DNS и Preview.
//
// Раскладка окна по файлам:
//   - rule_cond_stack.go, rule_cond_frame.go, rule_cond_group.go,
//     rule_cond_refs.go — форма: стопка условий-рамок по таблице реестра,
//     группы правил, поле наборов;
//   - rule_dialog_dns.go — вкладка DNS; rule_dialog_preview.go — Preview;
//   - rule_process_picker.go — выбор процессов;
//   - ui/configurator/models/rule_conditions.go — тело ⇄ стопка (без Fyne).
//
// Окно правит запись модели (RuleState): тело правила с целью и `refs`
// внутри, объект dns, настройки наборов. Используется в tabs/rules_tab.go.
package dialogs

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/outboundutil"

	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	"singbox-launcher/ui/configurator/treepick"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	addRulePartsNoteText    = "This rule holds %d core rules: Direction does not apply."
	addRulePartsOutNeedText = "Choose a Direction for the parts with \"outbound\": \"@outbound\"."
	addRulePartsOutNoteText = "This rule holds %d core rules: those with \"outbound\": \"@outbound\" go to the Direction."
	addRulePartsEmptyText   = "Enter at least one rule object."
	addRulePartNotObjText   = "Element %d is not a JSON object."
	addRulePartRefsText     = "Element %d: \"refs\" works only in a single-rule body."
	addRuleNestedTargetText = "Only the rule itself has a target (outbound or action): remove it from the rules inside groups."
	addRuleNoConditionText  = "Add at least one condition."
)

// CreateRulesTabFunc is a function type for creating the rules tab.
// This is used to avoid circular import between dialogs and tabs packages.
type CreateRulesTabFunc func(p *wizardpresentation.WizardPresenter) fyne.CanvasObject

// ShowAddRuleDialog opens a dialog for adding or editing a custom rule.
// createRulesTab is a function that creates the rules tab content (used for RefreshRulesTab).
// This parameter is required to avoid circular import between dialogs and tabs packages.
func ShowAddRuleDialog(presenter *wizardpresentation.WizardPresenter, editRule *wizardmodels.RuleState, ruleIndex int, createRulesTab CreateRulesTabFunc) {
	guiState := presenter.GUIState()
	model := presenter.Model()
	if guiState.Window == nil {
		return
	}
	controller := presenter.Controller()
	if controller == nil || controller.UIService == nil {
		return
	}
	app := controller.UIService.Application

	isEdit := editRule != nil
	dialogTitle := locale.T("Add Rule")
	if isEdit {
		dialogTitle = locale.T("Edit Rule")
	}

	// Ensure only one rule dialog is open at a time
	openDialogs := presenter.OpenRuleDialogs()
	for key, existingDialog := range openDialogs {
		existingDialog.Close()
		delete(openDialogs, key)
	}
	presenter.UpdateChildOverlay()
	updateChildOverlay := func() { presenter.UpdateChildOverlay() }
	dialogKey := ruleIndex
	if !isEdit {
		dialogKey = -1
	}
	updateChildOverlay()

	table, err := wizardmodels.LauncherRuleCondTable()
	if err != nil {
		debuglog.WarnLog("rule dialog: rule conditions table: %v", err)
	}

	labelEntry := widget.NewEntry()
	labelEntry.SetPlaceHolder(locale.T("Rule name"))

	// Выход (Direction) — цель корня тела.
	availableOutbounds := wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetAvailableOutbounds(model))
	if len(availableOutbounds) == 0 {
		availableOutbounds = []string{wizardmodels.DefaultOutboundTag, wizardmodels.RejectActionName}
	}
	// Цель правила — с корневыми узлами в ветке Servers (SPEC 205); выход
	// загрузки наборов (srsOptionsForm) — прежний список.
	targetOptions := wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetRuleTargetOptions(model))
	outboundMap := make(map[string]bool, len(targetOptions))
	for _, opt := range targetOptions {
		outboundMap[opt] = true
	}
	outboundSelect := treepick.New(nil, "")
	outboundSelect.Title = locale.T("Outbound")
	// Цель открытого правила, которой нет в списке (узел подписки, удалённая),
	// остаётся выбранной, и вкладка JSON её принимает: сохранение окна цель не
	// подменяет.
	targetChoices := wizardbusiness.RuleTargetChoices(model)
	if isEdit {
		outboundMap[editRule.SelectedOutbound] = true
		targetChoices = wizardbusiness.MarkLostRuleTarget(model, targetOptions, editRule.SelectedOutbound,
			wizardmodels.IsMultiPartRule(editRule), targetChoices)
	}
	outboundSelect.SetOptions(targetOptions, targetOptions[0], targetChoices)
	// outboundPicked — Direction выбран явно: открытым правилом с выбором или
	// рукой в этом окне. Частям с `@outbound` подставляется только явный
	// выбор, не первый вариант списка.
	outboundPicked := isEdit && editRule.SelectedOutbound != ""
	selectedOutbound := func() string {
		if outboundSelect.Selected() != "" {
			return outboundSelect.Selected()
		}
		return targetOptions[0]
	}

	// SPEC 185: настройки наборов правила (режим, период, выход загрузки) —
	// видны, пока в дереве есть ссылки `refs`.
	var srsOptionsInitial corestate.RuleSetOptions
	var initialDNS *corestate.RuleDNS
	var initialBody map[string]interface{}
	// initialParts — части правила из нескольких частей (контракт 1.1.215):
	// такое правило открывается вкладкой JSON, формы у него нет.
	var initialParts []map[string]interface{}
	if isEdit && wizardmodels.IsMultiPartRule(editRule) {
		initialParts = editRule.Rule.Rules
	}
	if isEdit {
		srsOptionsInitial = editRule.SrsOptions
		initialDNS = editRule.DNS
		initialBody = editRule.Rule.Rule
		labelEntry.SetText(editRule.Rule.Label)
		if editRule.SelectedOutbound != "" {
			outboundSelect.SetSelected(editRule.SelectedOutbound)
		}
	}
	srsOptionsForm := NewRuleSetOptionsForm(srsOptionsInitial, availableOutbounds, nil)

	// Открытие: тело из ключей таблицы — формой; иначе — вкладкой JSON.
	startStack := wizardmodels.RuleCondStack{}
	formOK := true
	if isEdit {
		if st, ok := table.StackFromBody(initialBody); ok && len(initialParts) == 0 {
			startStack = st.ForForm()
		} else {
			formOK = false
		}
	}
	activeTabIsRaw := !formOK
	// formOwnAction — своё действие правила (route-options, sniff…), пока
	// источник тела — форма: форма его не показывает, а держать обязана —
	// иначе сохранение заменило бы действие выходом Direction. С вкладки
	// JSON действие читается из её текста (ownActionNow).
	formOwnAction := corestate.RuleOwnAction(initialBody)

	var dialogWindow fyne.Window
	var refreshState func()
	ctx := &ruleFormCtx{
		table: table,
		app:   app,
		goos:  model.Target.Normalized().GOOS,
		wheel: components.NewWheelThrough(),
		onChange: func() {
			if refreshState != nil {
				refreshState()
			}
		},
	}

	// Снимок формы: правило, которое открыли и не меняли, сохраняется
	// исходным телом (порядок ключей и вид значений не переписываются).
	// snapshotJSON — тело формы на момент загрузки, snapshotMatch — тело,
	// из которого форма загружена.
	var editor *condStackEditor
	var snapshotJSON string
	var snapshotMatch map[string]interface{}
	formHolder := container.NewVBox()
	loadForm := func(s wizardmodels.RuleCondStack, match map[string]interface{}) {
		editor = newCondStackEditor(ctx, s)
		formHolder.Objects = []fyne.CanvasObject{editor.object()}
		formHolder.Refresh()
		snapshotMatch = cloneRuleMap(match)
		if read, rerr := editor.read(false); rerr == nil {
			snapshotJSON = table.RuleCondBodyJSON(read)
		}
	}
	if formOK {
		loadForm(startStack, ruleMatchOf(initialBody))
	} else {
		loadForm(wizardmodels.RuleCondStack{}, nil)
	}

	// formMatch — тело формы без цели; nil — условий нет.
	formMatch := func(strict bool) (map[string]interface{}, error) {
		lenient, rerr := editor.read(false)
		if rerr == nil && snapshotMatch != nil && table.RuleCondBodyJSON(lenient) == snapshotJSON {
			return cloneRuleMap(snapshotMatch), nil
		}
		s, rerr := editor.read(strict)
		if rerr != nil {
			return nil, rerr
		}
		return table.StackBody(s), nil
	}

	rawTabEntry := fynewidget.NewJSONEditor("")
	// rawParts — текст вкладки JSON как правило из нескольких частей
	// (контракт 1.1.215): isParts — текст массив из двух и более объектов или
	// массив с ошибкой (err); массив из одного объекта идёт путём объекта.
	rawParts := func() (parts []map[string]interface{}, isParts bool, err error) {
		if !activeTabIsRaw {
			return nil, false, nil
		}
		return rulePartsOfText(strings.TrimSpace(rawTabEntry.Text()))
	}
	// rawObject — объект с вкладки JSON (массив из одного объекта — этот
	// объект); ok=false — текст не объект.
	rawObject := func() (map[string]interface{}, bool) {
		return ruleObjectOfText(strings.TrimSpace(rawTabEntry.Text()))
	}
	// rawMatch — тело с вкладки JSON без цели корня.
	rawMatch := func() (map[string]interface{}, error) {
		trimmed := strings.TrimSpace(rawTabEntry.Text())
		if trimmed == "" {
			return nil, errors.New(locale.T("Raw JSON is empty"))
		}
		if parts, isParts, err := rulePartsOfText(trimmed); err != nil {
			return nil, err
		} else if isParts {
			return nil, errors.New(locale.Tf(addRulePartsNoteText, len(parts)))
		}
		obj, ok := rawObject()
		if !ok {
			var probe map[string]interface{}
			if err := json.Unmarshal([]byte(trimmed), &probe); err != nil {
				return nil, fmt.Errorf("invalid JSON: %w", err)
			}
		}
		if obj == nil {
			return nil, errors.New(locale.T("rule must be a JSON object"))
		}
		if ruleHasNestedTarget(obj) {
			return nil, errors.New(locale.T(addRuleNestedTargetText))
		}
		if a := corestate.RuleOwnAction(obj); a != "" {
			if _, has := obj["outbound"]; has {
				return nil, errors.New(locale.Tf("A rule with the action %q has no Direction: remove \"outbound\".", a))
			}
		}
		// `@outbound` — Направление правила (контракт 1.1.216): берётся выбор
		// Direction.
		if ob, _ := obj["outbound"].(string); ob != "" && ob != corestate.RulePartOutRef && !outboundMap[ob] {
			return nil, errors.New(locale.Tf("Unknown direction %q.", ob))
		}
		return ruleMatchOf(obj), nil
	}
	// ownActionNow — своё действие правила в текущем источнике тела: с
	// вкладки JSON — из её текста, с формы — formOwnAction.
	ownActionNow := func() string {
		if activeTabIsRaw {
			if obj, ok := rawObject(); ok {
				return corestate.RuleOwnAction(obj)
			}
			return ""
		}
		return formOwnAction
	}
	// targetOutbound — цель корня: у правила со своим действием выхода нет;
	// с вкладки JSON — из её тела (если выход известен), иначе — выбор
	// Direction.
	targetOutbound := func() string {
		if ownActionNow() != "" {
			return ""
		}
		if activeTabIsRaw {
			if obj, ok := rawObject(); ok {
				if ob := ruleTargetName(obj); ob != "" && outboundMap[ob] {
					return ob
				}
			}
		}
		return selectedOutbound()
	}
	currentMatch := func(strict bool) (map[string]interface{}, error) {
		if activeTabIsRaw {
			return rawMatch()
		}
		return formMatch(strict)
	}
	// currentBody — тело с целью, каким его увидит сборка; nil — не заполнено.
	currentBody := func() map[string]interface{} {
		m, err := currentMatch(false)
		if err != nil || len(m) == 0 {
			return nil
		}
		return ruleBodyWithTarget(m, ownActionNow(), targetOutbound())
	}

	dnsWheel := components.NewWheelThrough()
	dnsTab := newRuleDNSTab(model, initialDNS, initialBody, dnsWheel, ctx.changed)
	// Блок наборов — выбор режима, период, detour: своей прокрутки в нём нет,
	// колесо над ним целиком отдаётся форме; прячется обёртка вместе со слоем.
	srsOptionsRow := ctx.wheel.Wrap(srsOptionsForm.Box)

	var confirmButton *widget.Button
	confirmHint := widget.NewLabel("")
	confirmHint.Importance = widget.WarningImportance
	confirmHint.Truncation = fyne.TextTruncateEllipsis
	refreshState = func() {
		if editor == nil {
			return
		}
		body := currentBody()
		parts, isParts, partsErr := rawParts()
		dnsTab.update(body)
		refs := corestate.BodyRefs(body)
		if isParts {
			// Правило из частей: наборов по ссылке и DNS-зеркала у него нет.
			srsOptionsRow.Hide()
		} else if len(refs) > 0 {
			srsOptionsRow.Show()
			srsOptionsForm.SetModeLocked(ruleRefsHaveFile(refs))
		} else {
			srsOptionsRow.Hide()
		}
		if confirmButton == nil {
			return
		}
		// Почему кнопка неактивна — строкой слева от кнопок: имя, условия и
		// ответ DNS лежат на разных вкладках, по серой кнопке причину не угадать.
		reason := ""
		switch {
		case strings.TrimSpace(labelEntry.Text) == "":
			reason = locale.T("Rule name is required")
		case isParts && partsErr != nil:
			reason = partsErr.Error()
		case isParts && len(parts) > 1:
			// Части не разбираются: сохраняются как есть.
		case body == nil:
			reason = locale.T(addRuleNoConditionText)
			if _, err := currentMatch(false); err != nil {
				reason = err.Error()
			}
		default:
			if e := dnsTab.answerError(); e != "" {
				reason = locale.T("DNS") + ": " + e
			}
		}
		confirmHint.SetText(reason)
		if reason == "" {
			confirmButton.Enable()
		} else {
			confirmButton.Disable()
		}
	}
	labelEntry.OnChanged = func(string) { refreshState() }
	outboundSelect.OnChanged = func(string) {
		outboundPicked = true
		refreshState()
	}
	rawTabEntry.SetOnChanged(func(string) { refreshState() })

	saveRule := func() {
		label := strings.TrimSpace(labelEntry.Text)
		if label == "" {
			dialog.ShowError(errors.New(locale.T("Rule name is required")), dialogWindow)
			return
		}
		// Имя — источник идентификатора правила (state.StableRuleID): на нём
		// держатся порядок и сопоставление слотов. Два правила с одним
		// идентификатором — отказ. Имя, которое не меняли, не проверяется:
		// старое состояние с дублем остаётся редактируемым.
		if editRule == nil || label != strings.TrimSpace(editRule.Rule.Label) {
			if other := conflictingRuleName(model.CustomRules, editRule, label); other != "" {
				dialog.ShowError(errors.New(locale.Tf("The name conflicts with the rule %q — choose another one.", other)), dialogWindow)
				return
			}
		}
		// Правило из нескольких частей (контракт 1.1.215): части как есть,
		// без Direction, DNS и настроек наборов.
		if parts, isParts, perr := rawParts(); isParts {
			if perr != nil {
				dialog.ShowError(perr, dialogWindow)
				return
			}
			out := ""
			if corestate.PartsUseOut(parts) {
				// Без годного выбора не сохраняется (как у L×Box): первый
				// вариант молча не подставляется, reject/drop целью частей
				// не бывают.
				out = outboundSelect.Selected()
				if !corestate.PartsOutUsable(out) {
					dialog.ShowError(errors.New(locale.T(addRulePartsOutNeedText)), dialogWindow)
					return
				}
			}
			applyRuleParts(model, editRule, label, parts, out)
			presenter.MarkAsChanged()
			if createRulesTab != nil {
				presenter.RefreshRulesTab(createRulesTab)
			}
			delete(openDialogs, dialogKey)
			updateChildOverlay()
			dialogWindow.Close()
			return
		}
		match, err := currentMatch(true)
		if err != nil {
			dialog.ShowError(err, dialogWindow)
			return
		}
		if len(match) == 0 {
			dialog.ShowError(errors.New(locale.T(addRuleNoConditionText)), dialogWindow)
			return
		}
		ownAction := ownActionNow()
		outbound := targetOutbound()
		ruleRaw := ruleBodyWithTarget(match, ownAction, outbound)
		ruleSets := wizardmodels.RuleSetsFromBody(ruleRaw)
		var srsOptions corestate.RuleSetOptions
		if len(ruleSets) > 0 {
			srsOptions = srsOptionsForm.Value()
		}
		ruleDNS := dnsTab.value()

		if isEdit {
			editRule.DNS = ruleDNS
			editRule.SrsOptions = srsOptions
			editRule.Rule.Label = label
			editRule.Rule.Rule = ruleRaw
			editRule.Rule.Rules = nil
			editRule.Rule.HasOutbound = ownAction == ""
			editRule.Rule.DefaultOutbound = outbound
			editRule.Rule.Params = nil
			editRule.Rule.RuleSets = ruleSets
			editRule.SelectedOutbound = outbound
		} else {
			newRule := &wizardmodels.RuleState{
				Rule: wizardtemplate.TemplateSelectableRule{
					Label:           label,
					Rule:            ruleRaw,
					RuleSets:        ruleSets,
					HasOutbound:     ownAction == "",
					DefaultOutbound: outbound,
					IsDefault:       true,
				},
				Enabled:          true,
				SelectedOutbound: outbound,
				// SPEC 106: номер оси — конец занятой пользовательской зоны.
				Num:        wizardmodels.NextRuleNum(model),
				DNS:        ruleDNS,
				SrsOptions: srsOptions,
			}
			model.CustomRules = append(model.CustomRules, newRule)
		}

		presenter.MarkAsChanged()
		if createRulesTab != nil {
			presenter.RefreshRulesTab(createRulesTab)
		}
		delete(openDialogs, dialogKey)
		updateChildOverlay()
		dialogWindow.Close()
	}

	confirmBtnText := locale.T("Add")
	if isEdit {
		confirmBtnText = locale.T("Save")
	}
	confirmButton = widget.NewButton(confirmBtnText, saveRule)
	confirmButton.Importance = widget.HighImportance
	cancelButton := widget.NewButton(locale.T("Cancel"), func() {
		delete(openDialogs, dialogKey)
		updateChildOverlay()
		dialogWindow.Close()
	})

	ruleNameBlock := fynewidget.NewSettingsBlock("",
		fynewidget.NewSettingsRow(locale.T("Rule Name:"), "", fynewidget.FixedWidth(nodeFormFieldWidth, wheelEntry(ctx.wheel, labelEntry))))
	// У правила со своим действием Direction нет: вместо выбора — строка о
	// действии (решение 12.12: действие из JSON сохраняется как написано).
	directionPick := fynewidget.FixedWidth(nodeFormFieldWidth, outboundSelect.Widget())
	directionRow := fynewidget.NewSettingsRow(locale.T("Direction:"), "", directionPick)
	directionBlock := fynewidget.NewSettingsBlock("", directionRow)
	showDirection := func(pick bool, note string) {
		directionPick.Hidden = !pick
		directionRow.SetNote(note)
		directionBlock.Refresh()
	}
	// partsOutMode — выбор Direction показан для частей с `@outbound`: в нём
	// нет reject/drop (на месте `@outbound` они дали бы висячую цель).
	partsOutMode := false
	partsOutOptions := make([]string, 0, len(targetOptions))
	for _, o := range targetOptions {
		if corestate.PartsOutUsable(o) {
			partsOutOptions = append(partsOutOptions, o)
		}
	}
	setPartsOutMode := func(on bool) {
		if on == partsOutMode {
			return
		}
		partsOutMode = on
		cur := outboundSelect.Selected()
		if on {
			if !outboundPicked || !corestate.PartsOutUsable(cur) {
				cur = ""
			}
			outboundSelect.SetOptions(partsOutOptions, cur, targetChoices)
			return
		}
		if cur == "" {
			cur = targetOptions[0]
		}
		outboundSelect.SetOptions(targetOptions, cur, targetChoices)
	}
	syncDirection := func() {
		parts, isParts, perr := rawParts()
		setPartsOutMode(isParts && perr == nil && corestate.PartsUseOut(parts))
		if isParts && perr == nil {
			// Части с `@outbound` ведут в Направление правила (1.1.216).
			if corestate.PartsUseOut(parts) {
				showDirection(true, locale.Tf(addRulePartsOutNoteText, len(parts)))
				return
			}
			showDirection(false, locale.Tf(addRulePartsNoteText, len(parts)))
			return
		}
		if a := ownActionNow(); a != "" {
			showDirection(false, locale.Tf("This rule has its own action %q: Direction does not apply.", a))
			return
		}
		showDirection(true, "")
	}
	syncDirection()
	rawTabEntry.SetOnChanged(func(string) {
		syncDirection()
		refreshState()
	})
	formContent := container.New(layout.NewCustomPaddedVBoxLayout(theme.InnerPadding()),
		formHolder,
		directionBlock,
		srsOptionsRow,
	)
	formScroll := components.WrapInScrollWithGutter(formContent)
	ctx.wheel.SetScroll(formScroll)
	dnsScroll := components.WrapInScrollWithGutter(dnsTab.box)
	dnsWheel.SetScroll(dnsScroll)
	formTabItem := container.NewTabItem(locale.T("Form"), formScroll)
	rawTabItem := container.NewTabItem(locale.T("JSON"), components.WrapInScrollWithGutter(rawTabEntry.Object()))
	dnsTabItem := container.NewTabItem(locale.T("DNS"), dnsScroll)

	// Preview — что правило даёт в конфиге, тем же кодом, что сборка.
	previewView := fynewidget.NewJSONView("")
	previewContent := container.NewBorder(
		container.NewHBox(layout.NewSpacer(), fynewidget.NewIcon(icons.Lock)),
		nil, nil, nil,
		container.NewScroll(previewView.Object()),
	)
	previewTabItem := container.NewTabItem(locale.T("Preview"), previewContent)
	// previewOutbound — цель для Preview; у частей с `@outbound` — только
	// явный годный выбор: пока Direction не выбран, Preview не подставляет
	// первый вариант списка (паритет с L×Box).
	previewOutbound := func() string {
		if partsOutMode {
			if out := outboundSelect.Selected(); corestate.PartsOutUsable(out) {
				return out
			}
			return ""
		}
		return targetOutbound()
	}
	refreshPreview := func() {
		previewView.SetText(rulePreviewText(model, rulePreviewInput{
			label:    strings.TrimSpace(labelEntry.Text),
			outbound: previewOutbound(),
			body:     currentBody(),
			parts:    previewParts(rawParts),
			dns:      dnsTab.value(),
			srs:      srsOptionsForm.Value(),
			editing:  editRule,
		}))
	}

	tabs := container.NewAppTabs(formTabItem, dnsTabItem, rawTabItem, previewTabItem)
	// syncPartsTabs — у правила из нескольких частей DNS-зеркала нет: вкладка
	// DNS скрыта, пока текст JSON — массив частей. Выбранная вкладка
	// остаётся выбранной (SetItems держит номер, а не вкладку).
	dnsTabShown := true
	syncPartsTabs := func() {
		_, isParts, _ := rawParts()
		if isParts != dnsTabShown {
			return
		}
		cur := tabs.Selected()
		if isParts {
			tabs.SetItems([]*container.TabItem{formTabItem, rawTabItem, previewTabItem})
		} else {
			tabs.SetItems([]*container.TabItem{formTabItem, dnsTabItem, rawTabItem, previewTabItem})
		}
		dnsTabShown = !isParts
		if cur != nil {
			tabs.Select(cur)
		}
	}
	rawTabEntry.SetOnChanged(func(string) {
		syncDirection()
		syncPartsTabs()
		refreshState()
	})
	// JSON-вкладка показывает тело записи (с `refs`); теги наборов — в Preview.
	setRawText := func(match map[string]interface{}) {
		if b, e := json.MarshalIndent(ruleBodyWithTarget(match, formOwnAction, selectedOutbound()), "", "  "); e == nil {
			rawTabEntry.SetText(string(b))
		}
	}
	syncFormToRaw := func() {
		if m, e := formMatch(false); e == nil {
			setRawText(m)
		}
	}
	// askDiscardRaw — с вкладки JSON не уйти (ошибка или форма не выражает):
	// выбор «отбросить правки JSON» (тело — снова из формы, переход на
	// вкладку target) или «остаться в редакторе JSON».
	askDiscardRaw := func(title, msg string, target *container.TabItem) {
		text := widget.NewLabel(msg + "\n\n" + locale.T("Discard the JSON changes and go back to the form?"))
		text.Wrapping = fyne.TextWrapWord
		d := dialog.NewCustomConfirm(title, locale.T("Discard"), locale.T("Keep editing"), text, func(discard bool) {
			if !discard {
				return
			}
			activeTabIsRaw = false
			syncFormToRaw()
			tabs.Select(target)
		}, dialogWindow)
		d.Resize(fyne.NewSize(440, 220))
		d.Show()
	}
	// leaveRaw — уход с вкладки JSON на target: тело JSON раскладывается в
	// форму, цель корня — в Direction. false — уйти нельзя (ошибка JSON,
	// неизвестный выход или форма не выражает тело при переходе на Form),
	// задан вопрос, окно остаётся на JSON. Тело, которое форма не выражает,
	// на DNS и Preview остаётся источником (activeTabIsRaw не сбрасывается).
	leaveRaw := func(target *container.TabItem) bool {
		// Правило из частей: форма его не выражает (как тело, которое форма
		// не показывает); на Preview JSON остаётся источником.
		if _, isParts, perr := rawParts(); isParts {
			if perr != nil {
				askDiscardRaw(locale.T("JSON error"), perr.Error(), target)
				return false
			}
			if target == formTabItem {
				askDiscardRaw(locale.T("Rule not recognized"), locale.T("The form cannot show this rule."), target)
				return false
			}
			return true
		}
		match, e := rawMatch()
		if e != nil {
			askDiscardRaw(locale.T("JSON error"), e.Error(), target)
			return false
		}
		st, ok := table.StackFromBody(match)
		if !ok && target == formTabItem {
			askDiscardRaw(locale.T("Rule not recognized"), locale.T("The form cannot show this rule."), target)
			return false
		}
		formOwnAction = ownActionNow()
		if formOwnAction == "" {
			outboundSelect.SetSelected(targetOutbound())
		}
		if ok {
			loadForm(st.ForForm(), match)
			activeTabIsRaw = false
		}
		return true
	}
	// activeTabIsRaw — тело правила берётся с вкладки JSON. Уход с JSON на
	// любую вкладку раскладывает JSON в форму (leaveRaw); JSON остаётся
	// источником, только если форма тело не выражает.
	tabs.OnSelected = func(t *container.TabItem) {
		switch t {
		case rawTabItem:
			if !activeTabIsRaw {
				activeTabIsRaw = true
				syncFormToRaw()
			}
		default:
			if activeTabIsRaw && !leaveRaw(t) {
				tabs.Select(rawTabItem)
				return
			}
			if t == previewTabItem {
				refreshPreview()
			}
		}
		syncDirection()
		syncPartsTabs()
		refreshState()
	}

	if formOK {
		syncFormToRaw()
	} else if len(initialParts) > 0 {
		if b, e := json.MarshalIndent(initialParts, "", "  "); e == nil {
			rawTabEntry.SetText(string(b))
		}
	} else if b, e := json.MarshalIndent(initialBody, "", "  "); e == nil {
		rawTabEntry.SetText(string(b))
	}
	syncDirection()

	mainContent := container.NewPadded(container.NewBorder(
		ruleNameBlock,
		container.NewBorder(nil, nil, nil, container.NewHBox(cancelButton, confirmButton), confirmHint),
		nil, nil,
		tabs,
	))

	dialogWindow = app.NewWindow(dialogTitle)
	ctx.win = dialogWindow
	outboundSelect.SetWindow(dialogWindow)
	dialogWindow.Resize(fyne.NewSize(560, 700))
	fynewidget.CenterOnScreen(dialogWindow)
	fynewidget.SetWindowContent(dialogWindow, mainContent)
	if activeTabIsRaw {
		tabs.Select(rawTabItem)
	}
	syncPartsTabs()

	openDialogs[dialogKey] = dialogWindow
	updateChildOverlay()
	dialogWindow.SetCloseIntercept(func() {
		delete(openDialogs, dialogKey)
		updateChildOverlay()
		dialogWindow.Close()
	})
	dialogWindow.SetOnClosed(func() { fynewidget.DestroyWindowToolTipLayer(dialogWindow) })

	refreshState()
	dialogWindow.Show()
}

// ruleMatchOf — тело без цели корня (`outbound`, `action`, `method`), копией
// верхнего уровня.
func ruleMatchOf(body map[string]interface{}) map[string]interface{} {
	if body == nil {
		return nil
	}
	out := make(map[string]interface{}, len(body))
	for k, v := range body {
		if !corestate.IsRuleTargetKey(k) {
			out[k] = v
		}
	}
	return out
}

// ruleWithTarget — копия тела с целью корня по выбору Direction.
func ruleWithTarget(match map[string]interface{}, outbound string) map[string]interface{} {
	out := make(map[string]interface{}, len(match)+1)
	for k, v := range match {
		out[k] = v
	}
	return outboundutil.ApplyOutboundToRule(out, outbound)
}

// ruleBodyWithTarget — тело правила к сохранению: у правила со своим
// действием (ownAction) — условия и это действие, без выхода; иначе —
// цель по выбору Direction (ruleWithTarget).
func ruleBodyWithTarget(match map[string]interface{}, ownAction, outbound string) map[string]interface{} {
	if ownAction == "" {
		return ruleWithTarget(match, outbound)
	}
	out := make(map[string]interface{}, len(match)+1)
	for k, v := range match {
		out[k] = v
	}
	out["action"] = ownAction
	return out
}

// ruleTargetName — выбор Direction по цели тела: outbound, иначе действие
// (reject; reject + method drop — drop).
func ruleTargetName(body map[string]interface{}) string {
	if ob, _ := body["outbound"].(string); ob != "" {
		return ob
	}
	if m, _ := body["method"].(string); m != "" {
		return m
	}
	a, _ := body["action"].(string)
	return a
}

// ruleHasNestedTarget — цель (outbound / action / method) стоит в
// под-правиле группы: цель — только у корня (SPEC 188 §2).
func ruleHasNestedTarget(body map[string]interface{}) bool {
	found := false
	corestate.WalkRuleTree(body, func(path []int, node map[string]interface{}, _ bool) bool {
		if len(path) == 0 {
			return true
		}
		for k := range node {
			if corestate.IsRuleTargetKey(k) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// cloneRuleMap — глубокая копия тела (значения JSON).
func cloneRuleMap(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	var out map[string]interface{}
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

// rulePartsOfText — текст вкладки JSON как правило из нескольких частей
// (контракт 1.1.215, BACKUP.md §2). isParts=false — текст не массив или
// массив из одного объекта (он идёт путём объекта). Ошибки — те, что
// показывает окно: пустой массив, элемент не объект, `refs` в части (ключ
// приложения, в частях не поддерживается). Части не разбираются.
func rulePartsOfText(trimmed string) (parts []map[string]interface{}, isParts bool, err error) {
	if !strings.HasPrefix(trimmed, "[") {
		return nil, false, nil
	}
	var elems []json.RawMessage
	if e := json.Unmarshal([]byte(trimmed), &elems); e != nil {
		return nil, true, fmt.Errorf("invalid JSON: %w", e)
	}
	if len(elems) == 0 {
		return nil, true, errors.New(locale.T(addRulePartsEmptyText))
	}
	for i, el := range elems {
		var m map[string]interface{}
		t := strings.TrimSpace(string(el))
		if !strings.HasPrefix(t, "{") || json.Unmarshal(el, &m) != nil || m == nil {
			return nil, true, errors.New(locale.Tf(addRulePartNotObjText, i+1))
		}
		if len(elems) > 1 && corestate.RulePartHasRefs(m) {
			return nil, true, errors.New(locale.Tf(addRulePartRefsText, i+1))
		}
		parts = append(parts, m)
	}
	if len(parts) == 1 {
		return nil, false, nil
	}
	return parts, true, nil
}

// ruleObjectOfText — текст вкладки JSON объектом; массив из одного объекта —
// этот объект. ok=false — не объект.
func ruleObjectOfText(trimmed string) (map[string]interface{}, bool) {
	if strings.HasPrefix(trimmed, "[") {
		var elems []map[string]interface{}
		if json.Unmarshal([]byte(trimmed), &elems) != nil || len(elems) != 1 || elems[0] == nil {
			return nil, false
		}
		return elems[0], true
	}
	var obj map[string]interface{}
	if json.Unmarshal([]byte(trimmed), &obj) != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

// applyRuleParts — сохранение правила из нескольких частей из окна: части в
// Rule.Rules, тела-объекта, DNS и настроек наборов нет. out — выбранное
// Направление для частей с `@outbound` (контракт 1.1.216); без `@outbound` — пусто, и
// Direction у правила нет. editRule == nil — новое правило в конец
// пользовательской зоны.
func applyRuleParts(model *wizardmodels.WizardModel, editRule *wizardmodels.RuleState, label string, parts []map[string]interface{}, out string) {
	if editRule != nil {
		editRule.Rule.Label = label
		editRule.Rule.Rule = map[string]interface{}{}
		editRule.Rule.Rules = parts
		editRule.Rule.HasOutbound = out != ""
		editRule.Rule.DefaultOutbound = ""
		editRule.Rule.Params = nil
		editRule.Rule.RuleSets = nil
		editRule.SelectedOutbound = out
		editRule.DNS = nil
		editRule.SrsOptions = corestate.RuleSetOptions{}
		return
	}
	model.CustomRules = append(model.CustomRules, &wizardmodels.RuleState{
		Rule: wizardtemplate.TemplateSelectableRule{
			Label:       label,
			Rule:        map[string]interface{}{},
			Rules:       parts,
			IsDefault:   true,
			HasOutbound: out != "",
		},
		Enabled:          true,
		SelectedOutbound: out,
		Num:              wizardmodels.NextRuleNum(model),
	})
}

// previewParts — части для Preview: только у правила из частей без ошибки.
func previewParts(rawParts func() ([]map[string]interface{}, bool, error)) []map[string]interface{} {
	parts, isParts, err := rawParts()
	if !isParts || err != nil {
		return nil
	}
	return parts
}

// conflictingRuleName — имя другого пользовательского правила с тем же
// идентификатором (state.StableRuleID), что дало бы имя label; пусто — конфликта
// нет. self — редактируемое правило, оно не сравнивается с собой.
func conflictingRuleName(rules []*wizardmodels.RuleState, self *wizardmodels.RuleState, label string) string {
	id := corestate.StableRuleID(corestate.Rule{Kind: corestate.RuleKindInline, Name: label})
	for _, rs := range rules {
		if rs == nil || rs == self {
			continue
		}
		other := strings.TrimSpace(rs.Rule.Label)
		if other != "" && corestate.StableRuleID(corestate.Rule{Kind: corestate.RuleKindInline, Name: other}) == id {
			return other
		}
	}
	return ""
}

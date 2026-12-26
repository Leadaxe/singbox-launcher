// File rules_unified_rows.go — единый renderer строк правил для Rules tab.
//
// Обходит model.RuleOrder в порядке слотов; для каждого slot dispatch'ит:
//   - SlotKindCustom → построитель строки из rules_tab.go
//     для одного CustomRule (legacy inline/srs)
//   - SlotKindPresetRef → preset-ref tile (см. ниже)
//
// Drag ↑↓ и delete действуют на индексы RuleOrder, не на CustomRules/PresetRefs.
// При delete юзер видит как пропадает конкретный tile; CompactRuleOrderIndices
// поддерживает целостность ссылок на сдвинувшиеся индексы.
package tabs

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/services"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	"singbox-launcher/ui/configurator/treepick"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	rulesTooltipSrsMissingEnabledText = "Rule-set file not downloaded — this rule won't work until the SRS is fetched. The launcher is downloading it in the background; you can also click Download to retry."
)

// buildUnifiedRuleRows — один обход через RuleOrder, рендерит tile per slot.
func buildUnifiedRuleRows(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	availableOutbounds []string,
	showAddRuleDialog ShowAddRuleDialogFunc,
	rows *rowList,
) {
	for slotIdx, slot := range model.RuleOrder {
		switch slot.Kind {
		case wizardmodels.SlotKindCustom:
			if slot.Index < 0 || slot.Index >= len(model.CustomRules) {
				continue
			}
			buildSingleCustomRuleRow(presenter, model, guiState, availableOutbounds, showAddRuleDialog, rows, slot.Index, slotIdx)
		case wizardmodels.SlotKindPresetRef:
			if slot.Index < 0 || slot.Index >= len(model.PresetRefs) {
				continue
			}
			buildSinglePresetRefRow(presenter, model, guiState, availableOutbounds, showAddRuleDialog, rows, slot.Index, slotIdx)
		}
	}
}

// buildSinglePresetRefRow рисует tile для одного preset-ref'а (kind=preset).
// Drag оперирует индексами model.RuleOrder.
//
// availableOutbounds — список outbound tag'ов; если preset имеет **ровно одну**
// var типа "outbound", показываем inline-selector справа (по образу custom rule
// tile). Multi-outbound presets (split-all-traffic) inline-selector не получают —
// только через edit-dialog.
func buildSinglePresetRefRow(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	availableOutbounds []string,
	showAddRuleDialog ShowAddRuleDialogFunc,
	rows *rowList,
	refIdx int,
	slotIdx int,
) {
	pr := model.PresetRefs[refIdx]

	// Lookup template preset for label / vars schema (broken-preset → marker).
	var tplPreset *wizardtemplate.Preset
	if model.TemplateData != nil {
		for i := range model.TemplateData.Presets {
			if model.TemplateData.Presets[i].ID == pr.Ref {
				tplPreset = &model.TemplateData.Presets[i]
				break
			}
		}
	}

	brokenRef := tplPreset == nil
	name := pr.Ref
	if !brokenRef {
		name = tplPreset.DisplayLabel()
	}
	srsEntries := presetRefSRSEntries(pr, tplPreset)
	// SPEC 185: в режиме remote наборы качает ядро — кнопки и гейта нет.
	if ruleSetsRemote(model, pr.SrsOptions) {
		srsEntries = nil
	}

	// SPEC 106: системное правило (sortable:false в шаблоне) — часть конфига,
	// а не выбор пользователя: его нельзя двигать (позиция часть инварианта:
	// sniff обязан отработать до матчинга), выключать и удалять — удаление
	// всё равно откатывается re-seed'ом при следующей сборке. Убираем те
	// элементы управления, которые всё равно не сработают: невидимая защита
	// читается как баг («тяну — не двигается»). Кнопка редактирования
	// ОСТАЁТСЯ: внутри переключатели sniff/hijack-dns/resolve, ради которых
	// правило и сделано видимым.
	// Двигать его можно с включённой «Allow moving this rule».
	systemRule := tplPreset != nil && !tplPreset.IsSortable()
	movable := tplPreset == nil || tplPreset.IsSortableWith(pr.Vars)

	row := fynewidget.NewListRow()
	row.SetName(icons.Link, name, "")
	row.ToolTip = name
	row.Off = !pr.Enabled

	// Inline outbound selector: показываем если у preset'а **ровно одна** var
	// типа "outbound" (типичный кейс — `out`). Multi-outbound presets
	// (split-all-traffic с out_a + out_b) — только через edit dialog.
	var soloOutVar *wizardtemplate.PresetVar
	if tplPreset != nil {
		outCount := 0
		for i := range tplPreset.Vars {
			if tplPreset.Vars[i].Type == "outbound" {
				outCount++
				if soloOutVar == nil {
					soloOutVar = &tplPreset.Vars[i]
				}
			}
		}
		if outCount != 1 {
			soloOutVar = nil
		}
	}
	var outSel *treepick.Picker
	if soloOutVar != nil {
		options := append([]string(nil), availableOutbounds...)
		currentVal := pr.Vars[soloOutVar.Name]
		if currentVal == "" {
			currentVal = soloOutVar.Default
		}
		// Если текущий outbound отсутствует в options (например sentinel "drop"
		// для stop-http3 не входит в обычный proxy-list) — добавляем впереди,
		// чтобы Select мог его отобразить.
		seen := false
		for _, o := range options {
			if o == currentVal {
				seen = true
				break
			}
		}
		if !seen && currentVal != "" {
			options = append([]string{currentVal}, options...)
		}
		// Тот же anti-loop приём что у checkbox'а: создаём с nil callback,
		// ставим Selected напрямую (не SetSelected — он триггерит OnChanged
		// когда value меняется), потом назначаем OnChanged. Без этого initial
		// render каждого preset-ряда триггерил бы MarkAsChanged + (для presetов
		// с outbounds) refreshRulesTabFromPresenter → rebuild → infinite cascade.
		// Пикер целей правила (SPEC 205): корневые узлы — в ветке Servers.
		outSel = treepick.NewFit(nil, "")
		outSel.Title = locale.T("Outbound")
		outSel.OnHover = row.Hover
		outSel.SetOptions(options, currentVal,
			wizardbusiness.MarkLostRuleTarget(model, availableOutbounds, currentVal, false, wizardbusiness.RuleTargetChoices(model)))
		outSel.OnChanged = func(value string) {
			// SPEC 129 Н4: выбор умолчания — сброс к нему, ключ снимается;
			// пустое значение — тоже «нет ключа» (Н3).
			value = strings.TrimSpace(value)
			if value == "" || value == strings.TrimSpace(soloOutVar.Default) {
				delete(pr.Vars, soloOutVar.Name)
			} else {
				if pr.Vars == nil {
					pr.Vars = make(map[string]string)
				}
				pr.Vars[soloOutVar.Name] = value
			}
			presenter.MarkAsChanged()
		}
	}

	// Подробности строки. Узлы — у пресета с обходом узлов (for_each_node /
	// for_each_node_do, LxBox §578, SPEC 166): те, что прошли его #filter.
	hasSRS := len(srsEntries) > 0 && model.DataDir != ""
	showDetails := func() {
		var details fynewidget.RowDetails
		if brokenRef {
			tip := locale.T("The template no longer has this preset: the rule does nothing. Delete it.")
			details.Part(fynewidget.RowPart{Text: locale.T("broken preset"), Color: theme.ColorNameWarning, ToolTip: tip})
			row.SetDetails(details...)
			return
		}
		if hasSRS && srsStateOf(model, srsEntries) == srsMissing {
			tip := locale.T("Rule set not downloaded yet: the rule stays out of the config until it is.")
			if pr.Enabled {
				tip = locale.T(rulesTooltipSrsMissingEnabledText)
			}
			details.Part(srsMissingPart(tip))
		}
		details.Words(locale.T("from the library"))
		if served := wizardbusiness.PresetServedTags(model, tplPreset, pr.Vars); served != nil {
			nodes := wizardbusiness.PresetServedNodesLabel(served)
			details.Part(fynewidget.RowPart{Text: nodes, ToolTip: nodes})
		}
		if summary := summarizePresetVarsCompact(pr, tplPreset, soloOutVar); summary != "" {
			details = append(details, fynewidget.RowPart{Text: summary, ToolTip: summary})
		}
		row.SetDetails(details...)
	}
	showDetails()
	if tplPreset != nil {
		if d := wizardtemplate.DisplayText(tplPreset.Description); d != "" {
			row.ToolTip += "\n" + d
		}
	}

	// Включение при нескачанных наборах: переключатель взводит флаг, жмёт
	// кнопку наборов и возвращается в «выключено»; когда наборы скачаны,
	// пресет включается (addPresetSRSButton).
	var srsBtn *fynewidget.RowButton
	enableOnSRSSuccess := false

	// Состояние — полем и до обработчика: SetChecked позвал бы OnChanged, тот
	// пересобрал бы вкладку, и так без конца.
	enableCh := fynewidget.NewSwitch(nil)
	enableCh.Checked = pr.Enabled
	if systemRule {
		// Состояние показываем (включено), но менять не даём.
		enableCh.Disable()
	}
	enableCh.OnChanged = func(on bool) {
		if on {
			// Пресет приносит свои группы и правки Направлений.
			refusal := wizardbusiness.RelinkRefusal(model, func(after *wizardmodels.WizardModel) {
				for _, p := range after.PresetRefs {
					if p != nil && p.Ref == pr.Ref {
						p.Enabled = true
					}
				}
			})
			if refusal != "" {
				enableCh.Checked = false // SetChecked позвал бы этот же обработчик
				enableCh.Refresh()
				dialog.ShowError(errors.New(refusal), guiState.Window)
				return
			}
		}
		if on && len(srsEntries) > 0 && model.DataDir != "" &&
			!services.AllSRSDownloadedIn(model.DataDir, model.SrsDir(), srsEntries) {
			if srsBtn != nil {
				enableOnSRSSuccess = true
				srsBtn.OnTapped()
			}
			enableCh.SetChecked(false)
			return
		}
		pr.Enabled = on
		row.Off = !on
		showDetails()
		row.Refresh()
		presenter.MarkAsChanged()
		// Единая точка для всех аftermath'ов preset toggle:
		// DNS UI refresh + outbounds eager sync + outbounds UI + available
		// outbounds для Rules/Final selects (см. RefreshAfterPresetToggle docstring).
		presenter.RefreshAfterPresetToggle()
		// Если preset имеет outbounds[] с mode=add — rebuild Rules tab чтобы
		// inline preset-ref selects других rows видели новые/удалённые tag'и.
		// (RefreshAfterPresetToggle уже обновил RefreshOutboundOptions, но
		// rebuild всего таба нужен только когда tag set реально меняется.)
		if presetHasAddOutbounds(tplPreset) {
			refreshRulesTabFromPresenter(presenter, showAddRuleDialog)
		}
	}
	setTooltip(enableCh, locale.T("Include this rule in the generated route when enabled"))
	if brokenRef {
		enableCh.Disable()
	}
	// Цель выключенного пресета выбирается (решение владельца 03.12.2026);
	// гаснет только у пресета, которого нет в шаблоне.
	if outSel != nil && brokenRef {
		outSel.Disable()
	}

	row.AddAction("", theme.DocumentCreateIcon(), locale.T("Edit"), func() {
		showEditPresetRefDialog(presenter, model, guiState, refIdx, showAddRuleDialog)
	}).Unavailable = brokenRef
	// Системное правило: удаление откатывается re-seed'ом — кнопки нет.
	row.AddAction("", theme.DeleteIcon(), locale.T("Delete rule"), func() {
		dialog.ShowConfirm(
			locale.T("Confirmation"),
			locale.Tf("Delete preset '%s'?", name),
			func(ok bool) {
				if !ok {
					return
				}
				deletedIdx := refIdx
				model.PresetRefs = append(model.PresetRefs[:deletedIdx], model.PresetRefs[deletedIdx+1:]...)
				wizardmodels.CompactRuleOrderIndices(model, wizardmodels.SlotKindPresetRef, deletedIdx)
				presenter.MarkAsChanged()
				presenter.RefreshAfterPresetToggle()
				refreshRulesTabFromPresenter(presenter, showAddRuleDialog)
			},
			guiState.Window,
		)
	}).Unavailable = systemRule

	// Кнопка наборов — если preset (с учётом текущих vars) содержит remote
	// rule_set'ы. Когда юзер выключит var, управляющий таким набором (например
	// geoip_enabled), presetRefSRSEntries вернёт пустой list — кнопки нет.
	if hasSRS {
		var showState func(srsState)
		srsBtn, showState = addPresetSRSButton(presenter, model, guiState, row, srsEntries, showDetails, showAddRuleDialog, pr, &enableOnSRSSuccess)
		// Файлы включённого пресета пропали (стёрли руками, шаблон добавил
		// набор, пустой кэш): качаем тихо. Неудача окна не показывает —
		// остаются предупреждение и Download. После удачи строка строится
		// заново уже со скачанными, повторного запуска нет.
		if pr.Enabled && srsStateOf(model, srsEntries) == srsMissing {
			runSRSDownloadAsync(presenter, model, guiState, srsEntries, showState,
				func() {
					// НЕ вызываем MarkAsChanged — это auto-fix, не user action.
					refreshRulesTabFromPresenter(presenter, showAddRuleDialog)
				},
				true, /* silent */
			)
		}
	}

	if outSel != nil {
		row.AddAlways(outSel.Widget())
	}
	row.AddAlways(enableCh)
	rows.add(row, pr, slotIdx, movable)
}

// addPresetSRSButton — кнопка наборов preset'а: Download, пока скачаны не все,
// потом Update. Скачивание — общий runSRSDownloadAsync (rules_tab.go). Вторым
// возвращает, чем показать состояние наборов в строке.
//
// enableOnSuccess — флаг «если успех, включить preset»: его взводит
// переключатель, сбрасывает удача; после неудачи он остаётся взведённым.
func addPresetSRSButton(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	row *fynewidget.ListRow,
	entries []services.SRSEntry,
	showDetails func(),
	showAddRuleDialog ShowAddRuleDialogFunc,
	pr *wizardmodels.PresetRefState,
	enableOnSuccess *bool,
) (*fynewidget.RowButton, func(srsState)) {
	btn := row.AddAction(locale.T("Download"), icons.Download, "", nil)
	btn.Importance = widget.LowImportance
	if tip := srsEntriesTooltip(entries); tip != "" {
		// К списку URL добавляем КАТАЛОГ, куда файлы лягут: профилей теперь
		// несколько (свой и по одному на машину), и по одному «скачано» не
		// понять, чей это набор.
		// Подсказка — у строки, а не у кнопки: там она закрывала бы список.
		row.ToolTip += "\n\n" + tip + "\n\n" + srsTargetDirHint(model) + srsLastUpdatedHint(model, entries)
	}
	showSRSState(btn, srsStateOf(model, entries))
	show := func(state srsState) {
		showSRSState(btn, state)
		if state != srsLoading {
			showDetails()
		}
		row.Refresh()
	}
	btn.OnTapped = func() {
		runSRSDownloadAsync(presenter, model, guiState, entries, show, func() {
			if *enableOnSuccess {
				*enableOnSuccess = false
				pr.Enabled = true
				presenter.RefreshAfterPresetToggle()
			}
			presenter.MarkAsChanged()
			refreshRulesTabFromPresenter(presenter, showAddRuleDialog)
		}, false /* manual click — показываем фейл-диалог */)
	}
	return btn, show
}

// presetHasAddOutbounds — true если preset имеет хотя бы один outbounds[]
// entry с mode="add" (или mode="" → дефолт add). mode="update" игнорируется
// (он не вводит новых tag'ов в available-outbounds set).
//
// SPEC 056: используется при toggle preset-ref enable/disable, чтобы решить
// — нужен ли full Rules tab rebuild + RefreshOutboundOptions. При false →
// preset влияет только на route rule (через ExpandPresetForNodes) → достаточно
// уже выполненного MarkAsChanged.
func presetHasAddOutbounds(tpl *wizardtemplate.Preset) bool {
	if tpl == nil {
		return false
	}
	for _, ob := range tpl.Outbounds {
		mode := ob.Mode
		if mode == "" {
			mode = "add"
		}
		if mode == "add" {
			return true
		}
	}
	return false
}

// summarizePresetVarsCompact — значения переменных, которые отличаются от
// умолчаний пресета. shown — переменная, чьё значение и так видно в строке.
func summarizePresetVarsCompact(pr *wizardmodels.PresetRefState, tpl *wizardtemplate.Preset, shown *wizardtemplate.PresetVar) string {
	if pr == nil || tpl == nil || len(pr.Vars) == 0 {
		return ""
	}
	defaults := make(map[string]string, len(tpl.Vars))
	for _, v := range tpl.Vars {
		defaults[v.Name] = v.Default
	}
	keys := make([]string, 0, len(pr.Vars))
	for k := range pr.Vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := pr.Vars[k]
		if v == "" || v == defaults[k] || shown != nil && shown.Name == k {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s", k, v))
	}
	return strings.Join(parts, ", ")
}

// moveSlot — переносит slot в RuleOrder с позиции from на to (drag-and-drop).
// Commit-точка драга: модель уже обновлена, остаётся пометить preview грязным
// и пересобрать таб, чтобы строки получили новые slotIdx.
func moveSlot(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, from, to int, showAddRuleDialog ShowAddRuleDialogFunc) {
	if !wizardmodels.MoveRuleSlot(model, from, to) {
		return
	}
	presenter.MarkAsChanged()
	refreshRulesTabFromPresenter(presenter, showAddRuleDialog)
}

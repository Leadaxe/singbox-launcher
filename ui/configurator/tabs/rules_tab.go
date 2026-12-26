// Package tabs содержит UI компоненты для табов визарда конфигурации.
//
// Файл rules_tab.go — вкладка Rules: единый список CustomRules (027), библиотека пресетов шаблона в library_rules_dialog.
//   - Над скроллом: Add Rule, Add from library, Paste rules, Copy as link; в скролле — строки правил
//   - Final outbound; TUN для macOS — вкладка Settings (vars.tun)
//
// RuleWidget в GUIState связывает виджеты с *RuleState при пересоздании вкладки.
//
// Используется в:
//   - wizard.go - при создании окна визарда, вызывается CreateRulesTab(presenter, showAddRuleDialog)
//   - presenter_rules.go - RefreshRulesTab вызывает CreateRulesTab для обновления содержимого таба
//
// Взаимодействует с:
//   - presenter - все действия пользователя обрабатываются через методы presenter
//   - dialogs/add_rule_dialog.go - вызывает ShowAddRuleDialog для добавления/редактирования правил
package tabs

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/build"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	"singbox-launcher/ui/configurator/treepick"
)

// ShowAddRuleDialogFunc is a function type for showing the add rule dialog.
type ShowAddRuleDialogFunc func(p *wizardpresentation.WizardPresenter, editRule *wizardmodels.RuleState, ruleIndex int)

const (
	// srsGroupDownloadTimeout — нижняя граница дедлайна группы. Файлы группы
	// качаются по очереди под одним контекстом, поэтому дедлайн растёт с
	// числом файлов (см. srsGroupDeadline): фиксированные 90 с на всю группу
	// обрывали правило с 8+ наборами на медленном канале — каждая повторная
	// попытка качала всё заново и падала на том же файле.
	srsGroupDownloadTimeout = 90 * time.Second
)

// srsGroupDeadline — дедлайн на группу из n файлов: по таймауту одного файла
// на каждый, но не меньше srsGroupDownloadTimeout.
func srsGroupDeadline(n int) time.Duration {
	d := time.Duration(n) * services.SRSDownloadTimeout
	if d < srsGroupDownloadTimeout {
		return srsGroupDownloadTimeout
	}
	return d
}

// srsState — наборы правила: не скачаны, качаются, скачаны.
type srsState int

const (
	srsMissing srsState = iota
	srsLoading
	srsReady
)

// showSRSState показывает состояние наборов на кнопке строки. Пока наборы не
// скачаны или качаются, кнопка видна всегда: без них правило не работает.
func showSRSState(btn *fynewidget.RowButton, state srsState) {
	btn.Pinned = state != srsReady
	switch state {
	case srsMissing:
		btn.Text, btn.Icon = locale.T("Download"), icons.Download
	case srsLoading:
		btn.Icon = icons.Waiting
	case srsReady:
		btn.Text, btn.Icon = locale.T("Update"), icons.Refresh
	}
	if state == srsLoading {
		btn.Disable()
	} else {
		btn.Enable()
	}
}

// srsStateOf — скачаны ли наборы entries.
func srsStateOf(model *wizardmodels.WizardModel, entries []services.SRSEntry) srsState {
	if services.AllSRSDownloadedIn(model.DataDir, model.SrsDir(), entries) {
		return srsReady
	}
	return srsMissing
}

// srsEntriesTooltip возвращает строку URL для tooltip кнопки SRS.
// customRuleSRSEntries возвращает записи SRS для строки правила, если это пресет с rule_sets; иначе ok=false.
//
// Tag override (issue #77): GetSRSEntries возвращает entries с tag'ом из
// rule_set JSON-поля (wizard заполняет его, обычно из URL filename). Мы
// перезаписываем его на build.SRSTagFromURL — это единственный источник
// правды о filename'е user-SRS файла во всех 3 местах: downloader →
// CollectSrsCachedPaths → orphan GC (collectAllStageRuleSetTags). Без
// override был bug: файл сохранялся под одним именем, sing-box искал под
// другим (r.ID-based), orphan GC удалял реально-скачанный файл.
//
// SPEC 185: у правила в режиме remote наборы качает ядро — файлов у лаунчера
// нет, кнопка и гейт скачивания не нужны (ok=false).
func customRuleSRSEntries(model *wizardmodels.WizardModel, customRule *wizardmodels.RuleState) (entries []services.SRSEntry, ok bool) {
	if customRule == nil {
		return nil, false
	}
	// SPEC 188: наборы правила — ссылки `refs` в дереве тела (любой узел).
	sets := wizardmodels.RuleStateRuleSets(customRule)
	if len(sets) == 0 {
		return nil, false
	}
	entries = services.GetSRSEntries(sets)
	hasFile := false
	for i := range entries {
		entries[i].Tag = build.SRSTagFromURL(entries[i].URL)
		hasFile = hasFile || srstag.IsFileRef(entries[i].URL)
	}
	// SPEC 187: правило с набором-файлом (file://) целиком идёт в режиме
	// local (build.RulePolicy) — копии держит лаунчер, кнопка нужна.
	if !hasFile && ruleSetsRemote(model, customRule.SrsOptions) {
		return nil, false
	}
	return entries, true
}

// ruleSetsRemote — наборы правила качает ядро (режим remote, SPEC 185): своё
// значение правила, иначе общее из Settings.
func ruleSetsRemote(model *wizardmodels.WizardModel, opts corestate.RuleSetOptions) bool {
	if model == nil {
		return false
	}
	return build.ResolveRuleSetPolicy(opts, model.SettingsVars).Remote
}

// srsMissingSourceHint — строка подсказки для набора-файла (file://, SPEC 187),
// чей исходник пропал: правило работает на последней копии.
func srsMissingSourceHint(entries []services.SRSEntry) string {
	for _, e := range entries {
		if !srstag.IsFileRef(e.URL) {
			continue
		}
		p, err := srstag.PathFromFileRef(e.URL)
		if err != nil {
			continue
		}
		if _, statErr := os.Stat(filepath.FromSlash(p)); statErr != nil {
			return "\n" + locale.T("Source file not found — the last copy is used")
		}
	}
	return ""
}

// srsLastUpdatedHint — строка подсказки с датой загрузки наборов (самый
// старый файл группы); пусто, если не скачан ни один.
func srsLastUpdatedHint(model *wizardmodels.WizardModel, entries []services.SRSEntry) string {
	var oldest time.Time
	for _, e := range entries {
		path := services.RuleSRSPath(model.DataDir, e.Tag)
		if dir := model.SrsDir(); dir != "" {
			path = filepath.Join(dir, srstag.FileName(e.Tag))
		}
		mod, ok := services.SRSFileModTime(path)
		if !ok {
			continue
		}
		if oldest.IsZero() || mod.Before(oldest) {
			oldest = mod
		}
	}
	if oldest.IsZero() {
		return ""
	}
	return "\n\n" + locale.Tf("Last updated: %s", oldest.Format("2006-01-02 15:04"))
}

func srsEntriesTooltip(entries []services.SRSEntry) string {
	if len(entries) == 0 {
		return ""
	}
	urls := make([]string, len(entries))
	for i, e := range entries {
		urls[i] = e.URL
	}
	return strings.Join(urls, "\n")
}

// runSRSDownloadAsync запускает скачивание SRS в горутине и по завершении обновляет UI: show — кнопка и подробности строки, onSuccess.
//
// silent=true подавляет фейл-диалог `ShowDownloadFailedManual` — нужно для
// auto-download-on-open сценария (open configurator → preset enabled но SRS
// потёрты): мы тихо пробуем скачать, на failure только лог. Иначе при
// каждом открытии configurator'а без сети юзера бы засыпало popup'ами.
// Значок кнопки вернётся к «скачать» — юзер увидит что не скачано и
// может попробовать вручную.
func runSRSDownloadAsync(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	srsEntries []services.SRSEntry,
	show func(srsState),
	onSuccess func(),
	silent bool,
) {
	if model.DataDir == "" {
		return
	}
	show(srsLoading)
	dataDir, srsDir := model.DataDir, model.SrsDir()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), srsGroupDeadline(len(srsEntries)))
		defer cancel()
		// Качаем в каталог ТОЙ машины, для которой настраиваем: у remote это
		// её srs/, у local — bin/rule-sets/. Общий каталог означал бы, что
		// окно ресурсов машины своих файлов не видит, а GC одной машины
		// трогает файлы другой.
		err := services.DownloadSRSGroupTo(ctx, dataDir, srsDir, srsEntries)
		presenter.UpdateUI(func() {
			show(srsStateOf(model, srsEntries))
			if err != nil {
				debuglog.WarnLog("rules_tab: SRS download failed: %v", err)
				if !silent {
					showSRSDownloadFailed(guiState, model, srsEntries, err)
				}
				return
			}
			onSuccess()
		})
	}()
}

// showSRSDownloadFailed объясняет сбой группы. Если все сбои — 404, ручная
// загрузка бессмысленна: окно перечисляет мёртвые ссылки, чтобы их убрали из
// правила. Иначе — общее окно ручной загрузки с первым нескачанным файлом.
func showSRSDownloadFailed(guiState *wizardpresentation.GUIState, model *wizardmodels.WizardModel, srsEntries []services.SRSEntry, err error) {
	title := locale.T("Rule-set (SRS) download failed")
	ruleSetsDir := platform.GetRuleSetsDir(model.DataDir)
	var groupErr *services.SRSGroupError
	if !errors.As(err, &groupErr) || len(groupErr.Failed) == 0 {
		downloadURL := ""
		if len(srsEntries) > 0 {
			downloadURL = srsEntries[0].URL
		}
		dialogs.ShowDownloadFailedManual(guiState.Window, title, downloadURL, ruleSetsDir)
		return
	}
	var notFound []string
	downloadURL := ""
	for _, f := range groupErr.Failed {
		if errors.Is(f.Err, services.ErrSRSNotFound) {
			notFound = append(notFound, path.Base(f.Entry.URL))
		} else if downloadURL == "" {
			downloadURL = f.Entry.URL
		}
	}
	if downloadURL == "" {
		dialogs.ShowInfo(guiState.Window, title, locale.Tf(
			"%d of %d rule-set links do not exist (HTTP 404). Remove them from the rule:\n\n%s",
			len(notFound), groupErr.Total, strings.Join(notFound, "\n")))
		return
	}
	reason := locale.Tf("%d of %d rule-sets did not download.", len(groupErr.Failed), groupErr.Total)
	if len(notFound) > 0 {
		reason += " " + locale.Tf("%d of them do not exist (HTTP 404), see the log.", len(notFound))
	}
	dialogs.ShowDownloadFailedManualWithReason(guiState.Window, title, reason, downloadURL, ruleSetsDir)
}

// CreateRulesTab creates the Rules tab UI.
// showAddRuleDialog is a function that will be called to show the add rule dialog.
func CreateRulesTab(presenter *wizardpresentation.WizardPresenter, showAddRuleDialog ShowAddRuleDialogFunc) fyne.CanvasObject {
	model := presenter.Model()
	guiState := presenter.GUIState()

	// Validate template data
	if model.TemplateData == nil {
		return createTemplateNotFoundMessage()
	}

	initializeRulesTabState(presenter, model, guiState)
	// Цели правил — с корневыми узлами (SPEC 205); route.final — без них.
	availableOutbounds := wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetRuleTargetOptions(model))

	// Ensure RuleOrder synced with current CustomRules/PresetRefs.
	wizardmodels.ReconcileRuleOrder(model)

	// Drag-and-drop reorder group for this rebuild of the list. Rows register
	// themselves as they are built; the group is discarded together with them on
	// the next rebuild, so no stale geometry can survive a reorder.
	dragGroup := fynewidget.NewDragReorderGroup(func(from, to int) {
		moveSlot(presenter, model, from, to, showAddRuleDialog)
	})
	rows := &rowList{selection: &guiState.RulesSelection, group: dragGroup}
	revealNewRule(model, guiState)
	buildUnifiedRuleRows(presenter, model, guiState, availableOutbounds, showAddRuleDialog, rows)
	rulesBox := container.NewVBox(rows.block(locale.T("No route rules yet. Open the library or add a custom rule.")))

	finalSelect := createFinalOutboundSelect(presenter, model, guiState)
	headerRow := rulesToolbarButtons(presenter, showAddRuleDialog)
	rulesScroll := CreateRulesScroll(guiState, rulesBox)
	// Auto-scroll during drag needs the viewport; CreateRulesScroll stores it on
	// guiState, which is where the concrete *container.Scroll lives.
	dragGroup.Scroll = guiState.RulesScroll

	// RefreshOutboundOptions will reset UpdatingOutboundOptions flag and hasChanges after all SetSelected() calls
	presenter.RefreshOutboundOptions()

	// Build final container
	return buildRulesTabContainer(headerRow, rulesScroll, finalSelect)
}

// revealNewRule выделяет правило, которого не было в прошлой пересборке
// вкладки, и прокручивает к нему; из нескольких — первое. Новое считается,
// только если прежние правила на месте: иначе загрузили другие настройки.
func revealNewRule(model *wizardmodels.WizardModel, guiState *wizardpresentation.GUIState) {
	before := guiState.RulesShown
	now := make(map[interface{}]bool, len(model.RuleOrder))
	kept, added, addedAt := 0, interface{}(nil), 0
	for i, slot := range model.RuleOrder {
		key := ruleSlotKey(model, slot)
		if key == nil {
			continue
		}
		now[key] = true
		if before[key] {
			kept++
		} else if added == nil {
			added, addedAt = key, i
		}
	}
	guiState.RulesShown = now
	if len(before) == 0 || kept < len(before) || added == nil {
		return
	}
	guiState.RulesSelection.Key = added
	if guiState.RulesScroll == nil {
		return
	}
	height := ruleRowHeight()
	top, view := float32(addedAt)*height, guiState.RulesScroll.Size().Height
	offset := &guiState.RulesScrollOffset.Y
	if *offset > top {
		*offset = top
	} else if top+height > *offset+view {
		*offset = top + height - view
	}
}

// showInRules открывает вкладку Rules на правиле key: выделяет его и
// прокручивает так, чтобы оно стояло посередине.
func showInRules(presenter *wizardpresentation.WizardPresenter, key interface{}) {
	model, guiState := presenter.Model(), presenter.GUIState()
	if guiState.Tabs == nil {
		return
	}
	for _, item := range guiState.Tabs.Items {
		if item.Text == locale.T("Rules") {
			guiState.Tabs.Select(item)
		}
	}
	guiState.RulesSelection.Select(key)
	scroll := guiState.RulesScroll
	if scroll == nil {
		return
	}
	for i, slot := range model.RuleOrder {
		if ruleSlotKey(model, slot) == key {
			height := ruleRowHeight()
			y := float32(i)*height - (scroll.Size().Height-height)/2
			scroll.ScrollToOffset(fyne.NewPos(0, fyne.Max(y, 0)))
			return
		}
	}
}

// ruleRowHeight — высота строки правила с линией под ней.
func ruleRowHeight() float32 { return fynewidget.NewListRow().MinSize().Height + 1 }

// ruleSlotKey — правило, на которое указывает место в порядке; nil — ни на
// какое.
func ruleSlotKey(model *wizardmodels.WizardModel, slot wizardmodels.RuleSlot) interface{} {
	switch {
	case slot.Index < 0:
	case slot.Kind == wizardmodels.SlotKindCustom && slot.Index < len(model.CustomRules):
		return model.CustomRules[slot.Index]
	case slot.Kind == wizardmodels.SlotKindPresetRef && slot.Index < len(model.PresetRefs):
		return model.PresetRefs[slot.Index]
	}
	return nil
}

// createTemplateNotFoundMessage создает сообщение об отсутствии шаблона.
func createTemplateNotFoundMessage() fyne.CanvasObject {
	templateFileName := wizardtemplate.GetTemplateFileName()
	return container.NewVBox(
		widget.NewLabel(locale.Tf("Template file bin/%s not found.", templateFileName)),
		widget.NewLabel(locale.T("Create the template file to enable this tab.")),
	)
}

// initializeRulesTabState инициализирует состояние таба правил.
func initializeRulesTabState(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, guiState *wizardpresentation.GUIState) {
	presenter.InitializeTemplateState()

	// Очищаем старые виджеты перед созданием новых (важно при пересоздании вкладки)
	guiState.RuleOutboundSelects = make([]*wizardpresentation.RuleWidget, 0)

	guiState.UpdatingOutboundOptions = true

	if model.CustomRules == nil {
		model.CustomRules = make([]*wizardmodels.RuleState, 0)
	}
}

// refreshRulesTabFromPresenter пересоздаёт вкладку Rules (общий путь после правок списка).
func refreshRulesTabFromPresenter(presenter *wizardpresentation.WizardPresenter, showAddRuleDialog ShowAddRuleDialogFunc) {
	presenter.RefreshRulesTab(func(p *wizardpresentation.WizardPresenter) fyne.CanvasObject {
		return CreateRulesTab(p, showAddRuleDialog)
	})
	// SPEC 053: любое изменение rules (add/edit/delete/enable preset-ref) может
	// поменять bundled DNS от active preset'ов → пересобираем DNS tab read-only
	// секцию. Без этого юзер видит DNS изменения только после Save+reload.
	presenter.RefreshDNSListAndSelects()
}

func rulesToolbarButtons(
	p *wizardpresentation.WizardPresenter,
	showAddRuleDialog ShowAddRuleDialogFunc,
) fyne.CanvasObject {
	addRule := widget.NewButtonWithIcon(locale.T("Add Rule"), icons.Add, func() {
		showAddRuleDialog(p, nil, -1)
	})
	addRule.Importance = widget.LowImportance
	addLib := widget.NewButtonWithIcon(locale.T("Add from library"), icons.Library, func() {
		ShowRulesLibraryDialog(p, showAddRuleDialog)
	})
	addLib.Importance = widget.LowImportance
	setTooltip(addLib, locale.T("Append copies of template presets to your rules list."))
	// SPEC 220: правила ссылкой — общий с L×Box формат lxbox://rules/.
	pasteRules := widget.NewButtonWithIcon(locale.T("Paste rules"), icons.Paste, func() {
		ShowPasteRulesDialog(p, showAddRuleDialog)
	})
	pasteRules.Importance = widget.LowImportance
	setTooltip(pasteRules, locale.T("Import rules from a link or the https address of a rules file."))
	copyLink := widget.NewButtonWithIcon(locale.T("Copy as link"), icons.Link, func() {
		ShowCopyRulesLinkDialog(p)
	})
	copyLink.Importance = widget.LowImportance
	setTooltip(copyLink, locale.T("Put your rules in a link that L×Box and the launcher can import."))
	return container.NewHBox(addRule, addLib, pasteRules, copyLink)
}

// buildSingleCustomRuleRow строит ОДНУ строку для CustomRule из model.CustomRules[customIdx].
// Move ↑↓ работают на индексах model.RuleOrder (через slotIdx). Drag перемещает
// строку между slot'ами; CustomRule остаётся на месте в model.CustomRules.
//
// Delete удаляет правило из model.CustomRules и сжимает RuleOrder через CompactRuleOrderIndices.
func buildSingleCustomRuleRow(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	availableOutbounds []string,
	showAddRuleDialog ShowAddRuleDialogFunc,
	rows *rowList,
	customIdx int,
	slotIdx int,
) {
	customRule := model.CustomRules[customIdx]
	srsEntries, isSRSRule := customRuleSRSEntries(model, customRule)
	hasSRS := isSRSRule && len(srsEntries) > 0

	row := fynewidget.NewListRow()
	open := func() { showAddRuleDialog(presenter, customRule, customIdx) }
	outboundSelect := createOutboundSelectorForCustomRule(
		presenter, model, guiState, customRule, customIdx, availableOutbounds,
	)
	outboundSelect.OnHover = row.Hover

	name := strings.TrimSpace(customRule.Rule.Label)
	if name == "" {
		name = locale.T("(unnamed rule)")
	}
	row.SetName(theme.ListIcon(), name, "")

	// Правило со своим действием (route-options, sniff…) выхода не имеет:
	// вместо выбора цели — имя действия, иначе выбор заменил бы действие
	// маршрутом.
	ownAction := corestate.RuleOwnAction(customRule.Rule.Rule)
	// Правило из нескольких частей (контракт 1.1.215): Direction нет — число
	// частей, в подсказке их действия по порядку. Части с `@outbound` ведут в
	// Направление правила (контракт 1.1.216): выбор остаётся.
	partsUseOut := wizardmodels.RulePartsUseOut(customRule)
	multiPart := wizardmodels.IsMultiPartRule(customRule)
	partsTip := func() string {
		if partsUseOut {
			return wizardmodels.RulePartsSummaryOut(customRule.Rule.Rules, wizardmodels.GetEffectiveOutbound(customRule))
		}
		return wizardmodels.RulePartsSummary(customRule.Rule.Rules)
	}
	// DNS-зеркало правила (SPEC 172); предупреждение — DNS-опция включена, а
	// зеркало пустое (SPEC 188 §5).
	mark, markWarn := ruleDNSMirrorRowText(model, customRule)

	showDetails := func() {
		var details fynewidget.RowDetails
		// Без выбора Направления правило не выпускается (паритет с L×Box).
		if partsUseOut && wizardmodels.RulePartsOutChoice(customRule) == "" {
			details.Part(fynewidget.RowPart{
				Text: locale.T("choose a Direction"), Color: theme.ColorNameWarning,
				ToolTip: locale.T("Choose a Direction for the parts with \"outbound\": \"@outbound\"."),
			})
		}
		if hasSRS && srsStateOf(model, srsEntries) == srsMissing {
			details.Part(srsMissingPart(locale.T("Rule set not downloaded yet: the rule stays out of the config until it is.")))
		}
		if markWarn {
			details.Part(fynewidget.RowPart{Text: mark, Color: theme.ColorNameWarning, ToolTip: mark, Tapped: open})
		}
		if ownAction != "" {
			details.Data(ownAction)
		}
		if multiPart || partsUseOut {
			details.Part(fynewidget.RowPart{Text: locale.Tf("%d rules", len(customRule.Rule.Rules)), ToolTip: partsTip()})
		}
		if !markWarn {
			details.Data(mark)
		}
		row.SetDetails(details...)
	}
	showDetails()
	row.ToolTip = name
	if d := strings.TrimSpace(customRule.Rule.Description); d != "" {
		row.ToolTip += "\n" + d
	}
	changeOutbound := outboundSelect.OnChanged
	outboundSelect.OnChanged = func(value string) {
		changeOutbound(value)
		showDetails()
		row.Refresh()
	}

	var srsButton *fynewidget.RowButton
	enableRuleOnSRSSuccess := new(bool)
	enable := createRuleEnableSwitch(presenter, model, guiState, customRule, customIdx, row, &srsButton, enableRuleOnSRSSuccess)

	// Slot-based edit + delete: порядок меняет ручка (RuleOrder), удаление
	// идёт через CompactRuleOrderIndices.
	row.AddAction("", theme.DocumentCreateIcon(), locale.T("Edit"), open)
	row.AddAction("", theme.DeleteIcon(), locale.T("Delete rule"), func() {
		dialog.ShowConfirm(
			locale.T("Confirmation"),
			locale.Tf("Delete custom rule \"%s\"?", name),
			func(ok bool) {
				if !ok {
					return
				}
				deleteCustomRuleSlot(presenter, model, guiState, customIdx, showAddRuleDialog)
			},
			guiState.Window,
		)
	})
	if hasSRS {
		srsButton = addCustomRuleSRSButton(presenter, model, guiState, row, customIdx, srsEntries, enable, showDetails, enableRuleOnSRSSuccess)
	}

	ruleWidget := &wizardpresentation.RuleWidget{
		Picker:    outboundSelect,
		Checkbox:  &enable.Check,
		RuleState: customRule,
	}
	if srsButton != nil {
		ruleWidget.SRSButton = &srsButton.Button
	}
	guiState.RuleOutboundSelects = append(guiState.RuleOutboundSelects, ruleWidget)

	// Цель выбирается и у выключенного правила, и до загрузки наборов
	// (решение владельца 03.12.2026): выбор не включает правило.
	if ownAction == "" && (!multiPart || partsUseOut) {
		row.AddAlways(outboundSelect.Widget())
	}
	row.AddAlways(enable)
	rows.add(row, customRule, slotIdx, true)
}

// srsMissingPart — «наборы не скачаны» в строке подробностей.
func srsMissingPart(tip string) fynewidget.RowPart {
	return fynewidget.RowPart{Text: locale.T("rule sets are not downloaded"), Color: theme.ColorNameWarning, ToolTip: tip}
}

// createRuleEnableSwitch — переключатель правила.
func createRuleEnableSwitch(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	customRule *wizardmodels.RuleState,
	idx int,
	row *fynewidget.ListRow,
	srsButtonRef **fynewidget.RowButton,
	enableRuleOnSRSSuccess *bool,
) *fynewidget.Switch {
	var ch *fynewidget.Switch
	ch = fynewidget.NewSwitch(func(val bool) {
		if val {
			entries, isSRS := customRuleSRSEntries(model, customRule)
			if isSRS && len(entries) > 0 && !services.AllSRSDownloadedIn(model.DataDir, model.SrsDir(), entries) {
				if !guiState.UpdatingOutboundOptions && *srsButtonRef != nil {
					*enableRuleOnSRSSuccess = true
					(*srsButtonRef).OnTapped()
				}
				ch.SetChecked(false)
				return
			}
		}

		model.CustomRules[idx].Enabled = val
		row.Off = !val
		row.Refresh()

		if !guiState.UpdatingOutboundOptions {
			presenter.MarkAsChanged()
		}
	})
	row.Off = !customRule.Enabled
	ch.SetChecked(customRule.Enabled)
	setTooltip(ch, locale.T("Include this rule in the generated route when enabled"))
	return ch
}

// createOutboundSelectorForCustomRule создает выбор цели custom rule: пикер
// с ветками — Направления сверху, корневые узлы в свёрнутой ветке Servers
// (SPEC 205).
func createOutboundSelectorForCustomRule(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	customRule *wizardmodels.RuleState,
	idx int,
	availableOutbounds []string,
) *treepick.Picker {
	wizardmodels.EnsureDefaultOutbound(customRule, availableOutbounds)

	sel := treepick.NewFit(guiState.Window, "")
	sel.Title = locale.T("Outbound")
	options, selected := availableOutbounds, customRule.SelectedOutbound
	// Части с `@outbound` (контракт 1.1.216): только теги outbound'ов, без
	// reject/drop; негодный выбор показан пустым, а строка помечена ⚠.
	if wizardmodels.RulePartsUseOut(customRule) {
		options = make([]string, 0, len(availableOutbounds))
		for _, o := range availableOutbounds {
			if corestate.PartsOutUsable(o) {
				options = append(options, o)
			}
		}
		selected = wizardmodels.RulePartsOutChoice(customRule)
	}
	sel.SetOptions(options, selected,
		wizardbusiness.MarkLostRuleTarget(model, availableOutbounds, selected, wizardmodels.IsMultiPartRule(customRule), wizardbusiness.RuleTargetChoices(model)))
	sel.OnChanged = func(value string) {
		if guiState.UpdatingOutboundOptions {
			return
		}
		model.CustomRules[idx].SelectedOutbound = value
		presenter.MarkAsChanged()
	}

	return sel
}

// deleteCustomRuleSlot — slot-aware delete: убирает запись из model.CustomRules
// + сжимает индексы RuleOrder для kind=Custom.
func deleteCustomRuleSlot(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	customIdx int,
	showAddRuleDialog ShowAddRuleDialogFunc,
) {
	if customIdx < 0 || customIdx >= len(model.CustomRules) {
		return
	}
	deleted := model.CustomRules[customIdx]
	model.CustomRules = append(model.CustomRules[:customIdx], model.CustomRules[customIdx+1:]...)
	wizardmodels.CompactRuleOrderIndices(model, wizardmodels.SlotKindCustom, customIdx)

	// Remove widget reference (legacy housekeeping).
	newRuleWidgets := make([]*wizardpresentation.RuleWidget, 0, len(guiState.RuleOutboundSelects))
	for _, rw := range guiState.RuleOutboundSelects {
		if rw.RuleState != deleted {
			newRuleWidgets = append(newRuleWidgets, rw)
		}
	}
	guiState.RuleOutboundSelects = newRuleWidgets
	presenter.MarkAsChanged()
	refreshRulesTabFromPresenter(presenter, showAddRuleDialog)
}

// addCustomRuleSRSButton — кнопка наборов пользовательского SRS-правила:
// Download, пока они не скачаны, потом Update.
func addCustomRuleSRSButton(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
	row *fynewidget.ListRow,
	idx int,
	srsEntries []services.SRSEntry,
	enable *fynewidget.Switch,
	showDetails func(),
	enableRuleOnSRSSuccess *bool,
) *fynewidget.RowButton {
	btn := row.AddAction(locale.T("Download"), icons.Download, "", nil)
	btn.Importance = widget.LowImportance
	// Ссылки и дата — в подсказке строки: у кнопки она закрывала бы список.
	name := row.ToolTip
	setTip := func() {
		if t := srsEntriesTooltip(srsEntries); t != "" {
			row.ToolTip = name + "\n\n" + t + srsLastUpdatedHint(model, srsEntries) + srsMissingSourceHint(srsEntries)
		}
	}
	setTip()
	showSRSState(btn, srsStateOf(model, srsEntries))
	show := func(state srsState) {
		showSRSState(btn, state)
		setTip()
		if state != srsLoading {
			showDetails()
		}
		row.Refresh()
	}
	btn.OnTapped = func() {
		runSRSDownloadAsync(presenter, model, guiState, srsEntries, show, func() {
			// State не мутируется на download — kept declarative (type:remote,
			// url). Build pipeline (core/build/route_merge.go) при эмите в
			// config.json сам переписывает remote→local при наличии файла.
			// Download — это операция кеша на диске, не должна неявно
			// дёргать dirty marker.
			if *enableRuleOnSRSSuccess {
				*enableRuleOnSRSSuccess = false
				guiState.UpdatingOutboundOptions = true
				model.CustomRules[idx].Enabled = true
				enable.SetChecked(true)
				guiState.UpdatingOutboundOptions = false
				// Enable rule — это уже user action на dirty.
				presenter.MarkAsChanged()
			}
		}, false /* manual click — показываем фейл-диалог */)
	}
	return btn
}

// createFinalOutboundSelect создает список Default direction — тот же пикер,
// что у целей правил.
func createFinalOutboundSelect(
	presenter *wizardpresentation.WizardPresenter,
	model *wizardmodels.WizardModel,
	guiState *wizardpresentation.GUIState,
) *treepick.Picker {
	wizardbusiness.EnsureFinalSelected(model)
	finalSelect := treepick.NewFit(guiState.Window, "")
	finalSelect.Title = locale.T("Default direction")
	presenter.FillFinalPicker(finalSelect)
	finalSelect.OnChanged = func(value string) {
		if value == "" {
			return
		}
		model.SelectedFinalOutbound = value
		presenter.MarkAsChanged()
	}
	guiState.FinalOutboundSelect = finalSelect
	return finalSelect
}

// buildRulesTabContainer создает финальный контейнер таба правил.
func buildRulesTabContainer(headerRow, rulesScroll fyne.CanvasObject, finalSelect *treepick.Picker) fyne.CanvasObject {
	row := container.NewHBox(
		fynewidget.NewLabel(locale.T("Default direction:")),
		finalSelect.Widget(),
		layout.NewSpacer(),
	)
	// Border, а не VBox: список правил — центр, он получает всю высоту между
	// шапкой и строкой «Default direction», а на низком окне ужимается до
	// минимума скролла. В VBox скролл стоял своей фиксированной высотой и
	// не рос с окном.
	return container.NewBorder(
		headerRow,
		container.NewVBox(widget.NewSeparator(), row),
		nil, nil,
		rulesScroll,
	)
}

// CreateRulesScroll creates a scrollable container for rules content.
func CreateRulesScroll(guiState *wizardpresentation.GUIState, content fyne.CanvasObject) fyne.CanvasObject {
	scrollGutter := components.NewScrollGutter()
	contentWithGutter := container.NewBorder(nil, nil, nil, scrollGutter, content)
	scroll := container.NewVScroll(contentWithGutter)
	// Нижняя граница, а не высота: высоту скролл берёт растяжением в Border
	// (buildRulesTabContainer). Прежний минимум «65 % высоты окна на момент
	// создания» становился минимумом ВСЕГО Мастера — AppTabs считает его по
	// всем вкладкам, — и окно нельзя было сжать ниже размера, с которым оно
	// открылось.
	scroll.SetMinSize(fyne.NewSize(0, wizardTabScrollMinHeight))
	scroll.Offset = guiState.RulesScrollOffset
	guiState.RulesScroll = scroll
	return scroll
}

// srsTargetDirHint — куда скачиваются .srs для текущего таргета.
//
// Показывается в подсказке кнопки: каталог у каждого профиля свой, и без
// этой строки «скачано» не отвечает на вопрос «скачано КУДА».
func srsTargetDirHint(model *wizardmodels.WizardModel) string {
	if model == nil {
		return ""
	}
	dir := model.SrsDir()
	if dir == "" {
		dir = platform.GetRuleSetsDir(model.DataDir)
	}
	return locale.Tf("Downloads to: %s", dir)
}

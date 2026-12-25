package tabs

import (
	"encoding/json"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	dnsPlaceholderRulesText = "{\n  \"rules\": [\n    {\"rule_set\":\"example\",\"server\":\"tag\"}\n  ]\n}"
)

// setTooltip is the package-shared, nil/empty-guarded tooltip helper for the
// configurator tabs — prefer it over bare o.SetToolTip(...) so empty strings
// and nil objects can't panic or render blank tooltips. (SPEC 069 §5.4 noted
// "three setTooltip helpers" but only this one exists; it's already shared
// package-wide. Direct .SetToolTip and fynewidget.SetToolTipSafe calls also
// remain in places that need the unguarded form.)
func setTooltip(o fyne.CanvasObject, text string) {
	if text == "" || o == nil {
		return
	}
	fynewidget.SetToolTipSafe(o, text)
}

func newTooltipLabel(text, tip string) *ttwidget.Label {
	l := ttwidget.NewLabel(text)
	if strings.TrimSpace(tip) != "" {
		l.SetToolTip(tip)
	}
	return l
}

// addDNSServerRow — строка сервера списка model.DNSServers[idx].
func addDNSServerRow(
	presenter *wizardpresentation.WizardPresenter,
	win fyne.Window,
	rows *rowList,
	idx int,
	holders map[string]string,
	liveTags, emptiedGroups map[string]bool,
) {
	m := presenter.Model()
	raw := m.DNSServers[idx]
	var obj map[string]interface{}
	if err := json.Unmarshal(raw, &obj); err != nil {
		obj = nil
	}
	tag := dnsJSONStringField(obj, "tag")
	name := dnsServerName(obj, raw)
	enabled := wizardbusiness.DNSServerWizardEnabledRaw(raw)
	// locked — обязателен шаблону: не выключить. templateOwned — объявлен
	// шаблоном: тело не правится, только смотрится.
	locked := wizardbusiness.DNSTagLocked(m, tag)
	templateOwned := wizardbusiness.DNSTagFromTemplate(m, tag)
	open := func() { showDNSServerEditor(presenter, win, idx) }

	row := fynewidget.NewListRow()
	tips := []string{name}
	if desc := strings.TrimSpace(dnsJSONStringField(obj, "description")); desc != "" {
		tips = append(tips, desc)
	}
	var details fynewidget.RowDetails
	// Группа, которую сборка не выпустит: в её составе не осталось ни одного
	// сервера, попадающего в конфиг (SPEC 212).
	if emptiedGroups[tag] {
		tip := locale.T("No enabled servers in this group: it is not written to the config.")
		tips = append(tips, tip)
		details.Part(fynewidget.RowPart{Text: locale.T("no enabled servers"), Color: theme.ColorNameWarning, ToolTip: tip, Tapped: open})
	}
	dnsServerBodyDetails(&details, obj, dnsVarValuesFor(m, tag))
	// Выключенный сервер нужен DNS-опции правила: сборка включит его
	// принудительно (SPEC 172, TEMPLATE_LANG §6.11).
	users := ruleDNSServerUsers(m, tag)
	if len(users) > 0 && !enabled {
		tip := locale.Tf("Used by rule %s: kept in the config while the rule needs it.", strings.Join(users, ", "))
		tips = append(tips, tip)
		details.Part(fynewidget.RowPart{Text: locale.T("a rule needs it"), ToolTip: tip})
	}
	if templateOwned {
		details.Words(locale.T("from the template"))
	}
	// Канал, адрес провайдера, профиль — у записи есть что настроить.
	if len(dnsServerVarsFor(presenter, tag)) > 0 {
		details.Words(locale.T("has settings"))
	}
	// Состав группы — последним: он длинный и обрезается первым. Участники,
	// которые в конфиг не попадут, зачёркнуты; целиком состав — в подсказке.
	if members := dnsGroupMembersSummary(obj, liveTags); members != "" {
		tips = append(tips, members)
		details.Data(members)
	}
	// Удерживаемый ссылкой сервер удалить нельзя (SPEC 173): кнопки нет,
	// причина — в подсказке строки.
	usedBy := holders[tag]
	if usedBy != "" {
		tips = append(tips, dnsUsedByText(usedBy))
	}
	row.SetName(icons.Storage, name, "")
	row.SetDetails(details...)
	row.ToolTip = strings.Join(tips, "\n")
	row.Off = !enabled && !locked

	if templateOwned {
		// Тем же окном, что и своя запись: форма заблокирована, параметры
		// правятся внутри.
		row.AddAction("", theme.SearchIcon(), locale.T("View"), open)
	} else {
		row.AddAction("", theme.DocumentCreateIcon(), locale.T("Edit"), open)
	}
	// Шаблонный сервер удаляется, как свой, — вернуть его можно «Add from
	// template» (SPEC 173, D-139).
	row.AddAction("", theme.DeleteIcon(), locale.T("Delete"), func() {
		deleteDNSServerAt(presenter, idx)
		presenter.RefreshDNSListAndSelects()
	}).Unavailable = usedBy != "" || locked

	enable := fynewidget.NewSwitch(nil)
	// Состояние — до обработчика: иначе каждая пересборка списка звала бы
	// setDNSServerEnabledAt и возвращала участников группы, которых человек
	// выключил.
	enable.Checked = enabled
	reverting := false
	enable.OnChanged = func(checked bool) {
		if reverting {
			return
		}
		// Используемый включённый сервер не выключается (SPEC 173):
		// переключатель активен, щелчок возвращает его и говорит, кто держит.
		// Членство в группе выключению не мешает (SPEC 212). Ссылки — на
		// момент щелчка: сервер мог стать используемым после пересборки
		// строки. Выключенный используемый включается как обычно.
		if !checked {
			if by := presenter.DNSServerDisableHolders()[tag]; by != "" && !locked {
				reverting = true
				enable.SetChecked(true)
				reverting = false
				showDNSLockedHint(win, enable, locale.Tf("Locked: used by %s. Remove the reference first.", by))
				return
			}
		}
		// Полная пересборка — только когда меняются и другие строки (группа и
		// её участники) или подробности этой.
		if setDNSServerEnabledAt(presenter, idx, checked) || dnsServerInAnyGroup(presenter.Model(), tag) || len(users) > 0 {
			presenter.RefreshDNSListAndSelects()
			return
		}
		row.Off = !checked
		row.Refresh()
		presenter.RefreshDNSDependentSelectsOnly()
	}
	if locked {
		enable.Disable()
	}
	setTooltip(enable, locale.T(tooltipForDNSServerCheck(locked)))
	row.AddAlways(enable)

	var key interface{} = "server:" + tag
	if tag == "" {
		key = idx
	}
	rows.add(row, key, -1, false)
}

// CreateDNSTab builds the DNS tab: servers list, strategy + cache, rules, then final + default resolver on one row.
func CreateDNSTab(presenter *wizardpresentation.WizardPresenter) fyne.CanvasObject {
	guiState := presenter.GUIState()
	mod := presenter.Model()
	td := mod.TemplateData
	dialogParent := func() fyne.Window {
		if w := presenter.DialogParent(); w != nil {
			return w
		}
		return guiState.Window
	}
	serversPanel := container.NewVBox()
	// Выделенная строка одна на оба списка вкладки.
	var selection fynewidget.RowSelection

	// SPEC 173: «Add from template» — попап со всем каталогом шаблона
	// (отсутствующий сервер возвращается, имеющийся копируется своим),
	// «Add all defaults» — все отсутствующие сразу. Доступность кнопок
	// пересчитывает каждая пересборка списка.
	var addFromTemplateBtn, addAllDefaultsBtn *widget.Button
	syncTemplateButtons := func() {
		if addFromTemplateBtn == nil || addAllDefaultsBtn == nil {
			return
		}
		m := presenter.Model()
		for _, b := range []struct {
			btn *widget.Button
			on  bool
		}{
			{addFromTemplateBtn, len(wizardbusiness.DNSTemplateCatalog(m)) > 0},
			{addAllDefaultsBtn, len(wizardbusiness.DNSTemplateServersMissing(m)) > 0},
		} {
			if b.on {
				b.btn.Enable()
			} else {
				b.btn.Disable()
			}
		}
	}

	refreshList := func() {
		m := presenter.Model()
		syncTemplateButtons()
		servers := &rowList{selection: &selection}
		if len(m.DNSServers) == 0 {
			showRows(serversPanel, servers.block(locale.T("No DNS servers.")))
			return
		}
		// Расчёты, инвариантные в пределах одной пересборки, — ДО цикла: внутри
		// него они шли бы заново на КАЖДУЮ строку (O(n²) на десятках строк).
		// Удерживающие ссылки (SPEC 173):
		// шаблонный сервер, который что-то держит, удалить нельзя.
		holders := presenter.DNSServerHolders()
		// Что из списка попадёт в конфиг и какие группы сборка снимет пустыми
		// (SPEC 212) — тоже одним расчётом: зачёркивание участников и ⚠.
		liveTags, emptiedGroups := dnsConfigServerTags(m)

		for i := range m.DNSServers {
			addDNSServerRow(presenter, dialogParent(), servers, i, holders, liveTags, emptiedGroups)
		}
		// Серверы включённых пресетов — в конце того же списка (SPEC 056-R-N).
		// Такой сервер может стоять участником группы списка: её строка
		// показывает состав, поэтому список рисуется заново.
		renderPresetBundledDNSRows(m, dialogParent(), servers, func() {
			presenter.MarkAsChanged()
			presenter.RefreshDNSListAndSelects()
		})
		showRows(serversPanel, servers.block(""))
	}
	guiState.RefreshDNSList = refreshList

	addBtn := widget.NewButton(locale.T("Add"), func() {
		showDNSServerAddDialog(presenter, dialogParent())
	})
	addFromTemplateBtn = widget.NewButton(locale.T("Add from template"), nil)
	addFromTemplateBtn.OnTapped = func() {
		showDNSTemplateCatalogPopup(presenter, dialogParent(), addFromTemplateBtn)
	}
	addFromTemplateBtn.Importance = widget.LowImportance
	addAllDefaultsBtn = widget.NewButton(locale.T("Add all defaults"), func() {
		added := false
		for _, c := range wizardbusiness.DNSTemplateServersMissing(presenter.Model()) {
			if wizardbusiness.AddDNSTemplateServer(presenter.Model(), c.Tag) {
				added = true
			}
		}
		if added {
			presenter.MarkAsChanged()
			presenter.RefreshDNSListAndSelects()
		}
	})
	addAllDefaultsBtn.Importance = widget.LowImportance
	setTooltip(addFromTemplateBtn, locale.T("Pick a template DNS server: a deleted one comes back with the template's defaults, one already in the list is added as your own copy."))
	setTooltip(addAllDefaultsBtn, locale.T("Return every deleted template DNS server, with the template's defaults."))
	syncTemplateButtons()

	serversLabel := fynewidget.NewLabel(locale.T("DNS servers"))
	serversLabel.Importance = widget.LowImportance
	serversHeader := container.NewHBox(serversLabel, layout.NewSpacer(), addFromTemplateBtn, addAllDefaultsBtn, addBtn)

	guiState.DNSFinalSelect = widget.NewSelect([]string{}, func(sel string) {
		if guiState.DNSSelectsProgrammatic {
			return
		}
		mod := presenter.Model()
		if mod.DNSFinal != sel {
			mod.DNSFinal = sel
			presenter.MarkAsChanged()
		}
	})
	var templateVars []wizardtemplate.TemplateVar
	if td != nil {
		templateVars = td.Vars
	}
	varTitle := func(name, fallback string) string {
		vd, ok := wizardtemplate.VarByName(templateVars, name)
		if !ok {
			return fallback
		}
		s := strings.TrimSpace(wizardtemplate.VarDisplayTitle(vd))
		if s == "" {
			return fallback
		}
		return s
	}
	varTooltip := func(name string) string {
		vd, ok := wizardtemplate.VarByName(templateVars, name)
		if !ok {
			return ""
		}
		return strings.TrimSpace(wizardtemplate.VarDisplayTooltip(vd))
	}
	finalTip := varTooltip(wizardmodels.VarDNSFinal)
	finalLabel := newTooltipLabel(varTitle(wizardmodels.VarDNSFinal, locale.T("Final DNS:")), finalTip)
	setTooltip(guiState.DNSFinalSelect, varTooltip(wizardmodels.VarDNSFinal))

	markResolverChanged := func(value string) {
		v := strings.TrimSpace(value)
		if v == "" {
			return
		}
		if mod.DefaultDomainResolver != v {
			mod.DefaultDomainResolver = v
			presenter.MarkAsChanged()
		}
	}
	markStrategyChanged := func(title string) {
		v := wizardpresentation.DNSStrategyValueForTitle(mod.TemplateData, title)
		if mod.DNSStrategy != v {
			mod.DNSStrategy = v
			presenter.MarkAsChanged()
		}
	}

	guiState.DNSDefaultResolverSelect = widget.NewSelect([]string{}, func(sel string) {
		if guiState.DNSSelectsProgrammatic {
			return
		}
		markResolverChanged(sel)
	})
	resTip := varTooltip(wizardmodels.VarDNSDefaultDomainResolver)
	resLabel := newTooltipLabel(varTitle(wizardmodels.VarDNSDefaultDomainResolver, locale.T("Default domain resolver:")), resTip)
	setTooltip(guiState.DNSDefaultResolverSelect, varTooltip(wizardmodels.VarDNSDefaultDomainResolver))

	guiState.DNSRulesEntry = widget.NewMultiLineEntry()
	guiState.DNSRulesEntry.SetPlaceHolder(locale.T(dnsPlaceholderRulesText))
	guiState.DNSRulesEntry.Wrapping = fyne.TextWrapOff
	guiState.DNSRulesEntry.OnChanged = func(string) {
		if guiState.DNSRulesProgrammatic {
			return
		}
		presenter.MarkAsChanged()
	}
	rulesScroll := container.NewScroll(guiState.DNSRulesEntry)
	rulesScroll.Direction = container.ScrollBoth
	rulesHeight := canvas.NewRectangle(color.Transparent)
	// Константа, а не доля окна: доля считалась от высоты окна на момент
	// создания и держала минимум всего Мастера (см. wizardTabScrollMinHeight).
	rulesHeight.SetMinSize(fyne.NewSize(0, wizardTabScrollMinHeight))
	rulesBlock := container.NewStack(rulesHeight, rulesScroll)

	rulesLabel := fynewidget.NewLabel(locale.T("DNS rules"))
	rulesLabel.Importance = widget.LowImportance

	strategyTip := varTooltip(wizardmodels.VarDNSStrategy)
	strategyLabel := newTooltipLabel(varTitle(wizardmodels.VarDNSStrategy, locale.T("Strategy:")), strategyTip)

	guiState.DNSStrategySelect = widget.NewSelect([]string{}, func(sel string) {
		if guiState.DNSSelectsProgrammatic {
			return
		}
		markStrategyChanged(sel)
	})
	setTooltip(guiState.DNSStrategySelect, varTooltip(wizardmodels.VarDNSStrategy))

	// SPEC: independent_cache deprecated в sing-box 1.14.0 (cache always keys
	// by transport name). UI checkbox удалён, поле не персистится, не эмитится.
	strategyAndCacheRow := container.NewHBox(
		strategyLabel,
		fynewidget.FitSelect(guiState.DNSStrategySelect),
	)

	cacheBlock := buildDNSCacheSettings(presenter)

	// Final и default_domain_resolver — одна строка: две группы (лейбл+селект), spacer между ними.
	// Плоский HBox с одним Spacer между четырьмя виджетами даёт селектам нулевую ширину в Fyne.
	finalGroup := container.NewHBox(finalLabel, fynewidget.FitSelect(guiState.DNSFinalSelect))
	resolverGroup := container.NewHBox(resLabel, fynewidget.FitSelect(guiState.DNSDefaultResolverSelect))
	finalAndResolverRow := container.NewHBox(finalGroup, layout.NewSpacer(), resolverGroup)

	// SPEC 166 волна 3: галка под резолвером — объектная форма
	// route.default_domain_resolver, поле disable_optimistic_cache. Глобальная
	// переменная с wizard_ui fix: Settings её не рисует, только эта вкладка.
	// Подпись и подсказка — литералы каталога переводов, совпадающие с
	// title/tooltip переменной в шаблоне (как у настроек кэша DNS).
	noStaleProgrammatic := false
	noStaleCheck := ttwidget.NewCheck(locale.T("Never serve stale answers for node hostnames"), func(b bool) {
		if noStaleProgrammatic {
			return
		}
		m := presenter.Model()
		if m == nil {
			return
		}
		v := "false"
		if b {
			v = "true"
		}
		if m.SettingsVars == nil {
			m.SettingsVars = make(map[string]string)
		}
		if cur, ok := m.SettingsVars[wizardmodels.VarDNSResolverNoStale]; ok && cur == v {
			return
		}
		m.SettingsVars[wizardmodels.VarDNSResolverNoStale] = v
		presenter.MarkAsChanged()
	})
	noStaleCheck.SetToolTip(locale.T("Resolve a node's hostname again once its TTL expires instead of dialing a cached address. Keeps nodes alive with providers that rotate addresses."))
	noStaleRow := container.NewHBox(layout.NewSpacer(), noStaleCheck)
	refreshNoStale := func() {
		m := presenter.Model()
		if m == nil || m.TemplateData == nil {
			return
		}
		tdl := m.TemplateData
		if _, ok := wizardtemplate.VarByName(tdl.Vars, wizardmodels.VarDNSResolverNoStale); !ok {
			noStaleRow.Hide()
			return
		}
		noStaleRow.Show()
		val := strings.TrimSpace(wizardtemplate.DisplaySettingValueFor(
			tdl.Vars, m.SettingsVars, tdl.RawTemplate, wizardmodels.VarDNSResolverNoStale, m.Target.Normalized()))
		noStaleProgrammatic = true
		noStaleCheck.SetChecked(val == "true")
		noStaleProgrammatic = false
	}
	refreshNoStale()
	if prevCacheRefresh := guiState.RefreshDNSCacheSettings; prevCacheRefresh != nil {
		guiState.RefreshDNSCacheSettings = func() {
			prevCacheRefresh()
			refreshNoStale()
		}
	} else {
		guiState.RefreshDNSCacheSettings = refreshNoStale
	}

	refreshList()

	// SPEC 062-F-N: единый ordered список DNS rules (preset + user
	// interleaved, drag ↑↓). Вместо двух разделённых секций bundled +
	// user — один VBox dispatch'ит по DNSRuleOrder.
	rulesPanel := container.NewVBox()
	var refreshAll func()
	rebuildUnified := func() {
		m := presenter.Model()
		// Reconcile defensively — if user added/removed presets in another
		// tab, DNSRuleOrder might have stale or missing slots.
		wizardmodels.ReconcileDNSRuleOrder(m)
		rules := buildUnifiedDNSRuleRows(presenter, m, dialogParent(), &selection, func() {
			if refreshAll != nil {
				refreshAll()
			}
		})
		showRows(rulesPanel, rules.block(locale.T("No DNS rules.")))
	}
	refreshAll = rebuildUnified

	previousRefresh := guiState.RefreshDNSList
	guiState.RefreshDNSList = func() {
		previousRefresh()
		refreshAll()
	}
	refreshAll()

	// [View All DNS Rules] и [+ Add Rule] — в шапке списка справа, как кнопки
	// у списка серверов. Правка правил общим JSON убрана: правило правится в
	// своём окне, общий JSON только смотрят.
	addRuleBtn := widget.NewButtonWithIcon(locale.T("Add Rule"), icons.Add, func() {
		showEditUserDNSRuleDialog(presenter, dialogParent(), -1, refreshAll)
	})
	addRuleBtn.Importance = widget.MediumImportance
	viewAllBtn := widget.NewButton(locale.T("View All DNS Rules"), func() {
		showViewAllDNSRulesDialog(presenter, dialogParent())
	})
	viewAllBtn.Importance = widget.LowImportance

	// Hide legacy MultiLineEntry rulesBlock — kept in code only for presenter
	// sync compat (SyncGUIToModel reads it on every Save). The toggle above
	// replaces it as the user-facing raw editor.
	_ = rulesBlock

	rulesHeader := container.NewHBox(rulesLabel, layout.NewSpacer(), viewAllBtn, addRuleBtn)

	// Ни у списка серверов, ни у списка правил своей прокрутки нет: оба
	// растут на полную высоту, а прокручивается вся вкладка целиком.
	// Колесо над полем размера кэша двигает вкладку.
	wheel := components.NewWheelThrough()
	bottom := container.NewVBox(
		strategyAndCacheRow,
		wheel.Wrap(cacheBlock),
		widget.NewSeparator(),
		rulesHeader,
		rulesPanel,
		widget.NewSeparator(),
		finalAndResolverRow,
		noStaleRow,
	)
	// Снаружи — VScroll: без него сумма обоих списков и нижнего блока
	// стала бы минимумом вкладки, AppTabs брал этот максимум по всем
	// вкладкам, и окно нельзя было бы сжать ни на одной.
	// Место под полосу прокрутки — одной колонкой справа от всей вкладки
	// (приём components.WrapInScrollWithGutter, только прокрутка вертикальная):
	// полоса не ложится ни на рамки панелей, ни на кнопки шапки. Своих
	// распорок в строках поэтому нет.
	scroll := container.NewVScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(),
		container.NewVBox(
			serversHeader,
			serversPanel,
			bottom,
		)))
	wheel.SetScroll(scroll)
	return scroll
}

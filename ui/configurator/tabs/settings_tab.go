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

	"singbox-launcher/core/build"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	"singbox-launcher/ui/configurator/treepick"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	settingsNoInboundWarningText = "⚠ No inbound is enabled — sing-box will start, but won't accept any traffic. Turn on Enable TUN above, or Enable Proxy-in below."
)

// isRemote — конфиг готовится для другой машины. От этого зависит, где
// показывать target-переменные: у удалённой машины есть своя вкладка Target,
// у локальной её нет вовсе, и раздача в LAN настраивается здесь.
func settingsVarVisible(v wizardtemplate.TemplateVar, goos string, isRemote bool) bool {
	ui := strings.ToLower(strings.TrimSpace(v.WizardUI))
	// internal (TEMPLATE_LANG §2.1, SPEC 166) — переменная только для сборки,
	// строки в форме нет.
	if ui == "hidden" || ui == "fix" || ui == wizardtemplate.WizardUIInternal {
		return false
	}
	// SPEC 097: "target"-vars (gateway_mode и LAN-интерфейсы) рендерит вкладка
	// Target — но она есть только у удалённой машины. В локальном режиме
	// вкладки нет, и эти поля показываются здесь, иначе раздача в LAN стала бы
	// недоступна вовсе.
	//
	// Порядок при этом сохраняется: от gateway_mode зависят default_value
	// других полей, а дефолты резолвятся однопроходно сверху вниз — в шаблоне
	// эти переменные объявлены первыми, поэтому и в списке Settings они выше
	// зависимых.
	if ui == wizardtemplate.WizardUITarget && isRemote {
		return false
	}
	if len(v.Platforms) == 0 {
		return true
	}
	for _, p := range v.Platforms {
		if p == goos {
			return true
		}
	}
	return false
}

// noInboundConfigured — true when neither TUN nor mixed-proxy inbound is
// effectively enabled (after resolver applies state + template defaults).
// Triggers the SPEC 066 follow-up warning row in Settings tab.
//
// "false" / missing / non-"true" all count as off.
func noInboundConfigured(resolved map[string]wizardtemplate.ResolvedVar) bool {
	tunOn := resolved["tun"].Scalar == "true"
	proxyOn := resolved["enable_proxy_in"].Scalar == "true"
	return !tunOn && !proxyOn
}

// buildNoInboundWarningRow — orange ⚠ banner explaining the trap state.
// Standalone row (no Reset button, no value), so it slots after the last
// var-row regardless of layout. Locale key: wizard.settings.no_inbound_warning.
func buildNoInboundWarningRow() fyne.CanvasObject {
	lbl := widget.NewLabel(locale.T(settingsNoInboundWarningText))
	lbl.Wrapping = fyne.TextWrapWord
	lbl.Importance = widget.WarningImportance
	return container.NewPadded(lbl)
}

func enumListContains(opts []string, v string) bool {
	for _, o := range opts {
		if o == v {
			return true
		}
	}
	return false
}

// templateVarUsedInAnotherVarConditional: имя bool-переменной в if/if_or
// ИЛИ в default_value.#if другой var — после её смены нужно пересобрать
// Settings.
//
// SPEC 097 добавил вторую форму зависимости: default_value может ветвиться
// по другой var (gateway_mode → proxy_in_listen). Без учёта этого случая
// поле сохраняло дефолт, посчитанный до переключения галки.
func templateVarUsedInAnotherVarConditional(td *wizardtemplate.TemplateData, name string) bool {
	if td == nil {
		return false
	}
	ref := "@" + name
	for _, v := range td.Vars {
		if defaultValueMentionsVar(v.DefaultValue, ref) {
			return true
		}
		// If/IfOr entries are canonical "@name" (SPEC 067 Phase 3); changedName is
		// the bare var name. Strip the @ before comparing, else the refresh trigger
		// never fires and dependent rows stay frozen on toggle.
		for _, x := range v.If {
			if strings.TrimPrefix(x, "@") == name {
				return true
			}
		}
		for _, x := range v.IfOr {
			if strings.TrimPrefix(x, "@") == name {
				return true
			}
		}
	}
	return false
}

// defaultValueMentionsVar — ссылается ли default_value этой var на @ref
// (в любой ветке #if-дерева). Сравнение по сериализованному дереву: точность
// «ссылка есть где-то внутри» здесь достаточна — цена ложного срабатывания
// это одна лишняя перерисовка, цена пропуска — залипшее значение в UI.
func defaultValueMentionsVar(dv wizardtemplate.VarDefaultValue, ref string) bool {
	if len(dv.PerPlatform) == 0 {
		return false
	}
	raw, err := json.Marshal(dv.PerPlatform)
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), `"`+ref+`"`)
}

func maybeRefreshSettingsAfterVarChange(gs *wizardpresentation.GUIState, td *wizardtemplate.TemplateData, changedName string) {
	if !templateVarUsedInAnotherVarConditional(td, changedName) {
		return
	}
	if gs.RefreshSettingsFromModel != nil {
		gs.RefreshSettingsFromModel()
	}
	// В удалённом режиме те же vars (gateway_mode + LAN-интерфейсы) живут на
	// вкладке Target — её тоже надо пересобрать, иначе поле include_interface
	// не разблокируется сразу после установки галки. В локальном режиме
	// вкладки нет, и хук пуст: поля уже обновлены выше, вместе с Settings.
	if gs.RefreshTargetTabFromModel != nil {
		gs.RefreshTargetTabFromModel()
	}
}

// dnsTabOwnedVar true для dns_* var, чьё «живое» значение во время сессии
// визарда держит не model.SettingsVars, а отдельное зеркальное поле модели
// (model.DNSStrategy / DNSFinal / DefaultDomainResolver), которое рисует
// DNS-вкладка и которое ПЕРЕЗАПИСЫВАЕТ SettingsVars перед сборкой
// (SyncDNSModelToSettingsVars, dns_settings_vars.go:97-110, вызывается из
// buildConfigWithExclusions). Если on_change поменял dns_strategy/dns_final/
// dns_default_domain_resolver только в SettingsVars, эта запись потеряется
// молча на первой же сборке конфига — правку обязаны увидеть И зеркальное
// поле, И DNS-вкладка.
func dnsTabOwnedVar(name string) bool {
	switch name {
	case wizardmodels.VarDNSStrategy, wizardmodels.VarDNSFinal, wizardmodels.VarDNSDefaultDomainResolver:
		return true
	default:
		return false
	}
}

// syncDNSMirrorFieldFromSettingsVars переносит on_change-запись из
// model.SettingsVars[name] в соответствующее зеркальное поле DNS-вкладки,
// иначе refreshDNSSelectsFromModel (presenter_sync.go:190) увидит старое
// model.DNSStrategy и не даст новому значению даже дойти до экрана.
func syncDNSMirrorFieldFromSettingsVars(model *wizardmodels.WizardModel, name string) {
	v, ok := model.SettingsVars[name]
	if !ok {
		return
	}
	switch name {
	case wizardmodels.VarDNSStrategy:
		model.DNSStrategy = strings.TrimSpace(v)
	case wizardmodels.VarDNSFinal:
		model.DNSFinal = strings.TrimSpace(v)
	case wizardmodels.VarDNSDefaultDomainResolver:
		model.DefaultDomainResolver = strings.TrimSpace(v)
		model.DefaultDomainResolverUnset = false
	}
}

// applyOnChangeAndRefresh — паритет с mobile _onVarChanged (settings_screen.dart:
// 247-250; SPEC 103). Вызывается ПОСЛЕ того, как виджет уже записал новое
// значение в model.SettingsVars[name]: применяет декларативный каскад
// on_change.set (ApplyOnChange, core/template/on_change.go) и, если он
// реально что-то поменял, форсит перерисовку Settings/Target/DNS — соседние
// поля (например dns_strategy/resolve_strategy от ipv6_enabled) могли
// поменять значение независимо от templateVarUsedInAnotherVarConditional
// (та проверка знает только про if/if_or/default_value-зависимости,
// on_change — отдельный, декларативный канал).
func applyOnChangeAndRefresh(presenter *wizardpresentation.WizardPresenter, td *wizardtemplate.TemplateData, model *wizardmodels.WizardModel, changedName string) {
	if td == nil || model == nil || presenter == nil {
		return
	}
	touched := wizardtemplate.ApplyOnChange(changedName, td.Vars, model.SettingsVars, model.Target.Normalized())

	// SPEC 107: батч = САМА изменённая переменная + цели каскада on_change.
	//
	// ApplyOnChange возвращает только цели, поэтому без явного добавления
	// changedName поля, гейт которых зависит от неё, не пересчитывались:
	// «Enable IPv6» включён, а «TUN IPv6 address» остаётся приглушённым.
	// Ранний выход при пустом каскаде имел тот же эффект для любой
	// переменной БЕЗ on_change — а таких гейтов большинство (@tun,
	// @gateway_mode).
	changed := append([]string{changedName}, touched...)
	needDNSRefresh := false
	for _, name := range touched {
		if dnsTabOwnedVar(name) {
			syncDNSMirrorFieldFromSettingsVars(model, name)
			needDNSRefresh = true
		}
	}
	gs := presenter.GUIState()
	if gs == nil {
		return
	}
	// SPEC 107 §8.3: пересчитываем ТОЛЬКО строки, подписанные на изменившиеся
	// переменные, и обновляем лишь те, у кого результат гейта реально
	// поменялся. Полная пересборка вкладки остаётся для смены шаблона или
	// таргета (RefreshSettingsFromModel) — там меняется сам набор строк.
	//
	// `touched` — уже батч (изменённая var + цели каскада on_change), поэтому
	// строка, зависящая от двух переменных каскада, пересчитается один раз.
	//
	// НО: точечный пересчёт умеет обновлять только гейты (enable/disable),
	// а не ЗНАЧЕНИЯ виджетов. Непустой каскад on_change как раз значения и
	// меняет (ipv6_enabled → resolve_strategy = prefer_ipv4), и Select цели
	// продолжал показывать старое, пока сборка уже брала новое, — UI и
	// конфиг расходились до полной пересборки. Каскад — один клик, не
	// горячий путь: полная пересборка здесь честнее рассинхрона.
	if len(touched) > 0 || !recomputeSettingsGates(gs, td, model, changed) {
		if gs.RefreshSettingsFromModel != nil {
			gs.RefreshSettingsFromModel()
		}
	}
	if gs.RefreshTargetTabFromModel != nil {
		gs.RefreshTargetTabFromModel()
	}
	// Параметры шаблонного DNS-сервера сюда больше не заходят (SPEC 129):
	// они живут в записи сервера, и перерисовку списка зовёт хранилище его
	// строк (dns_template_vars.go).
	if needDNSRefresh {
		presenter.RefreshDNSDependentSelectsOnly()
	}
}

// labels — подписи строки: их приглушение и есть главный видимый признак
// того, что поле неактивно. Само по себе Disable() у Entry в тёмной теме
// почти не меняет вид пустого поля — строка выглядит рабочей, и связь
// «галка → зависимое поле» не читается (наблюдалось на паре
// gateway_mode → LAN interfaces).
func applySettingsRowDisabled(rowEnabled bool, resetBtn *ttwidget.Button, extras ...fyne.Disableable) {
	setRowEnabled(rowEnabled, resetBtn, extras...)
}

// setRowEnabled приводит виджеты строки к состоянию гейта. В отличие от
// прежней версии умеет и ВКЛЮЧАТЬ: реактивный пересчёт (SPEC 107) вызывает её
// в обе стороны, а не только при первичной сборке.
func setRowEnabled(rowEnabled bool, resetBtn *ttwidget.Button, extras ...fyne.Disableable) {
	if rowEnabled {
		if resetBtn != nil {
			resetBtn.Enable()
		}
		for _, x := range extras {
			if x != nil {
				x.Enable()
			}
		}
		return
	}
	if resetBtn != nil {
		resetBtn.Disable()
	}
	for _, x := range extras {
		if x != nil {
			x.Disable()
		}
	}
}

// bindRowGate подписывает строку на изменения переменных её гейта
// (SPEC 107 §8.2). Строка без гейта не подписывается.
//
// titleLab приглушается вместе с блокировкой (D-063): у пустого Entry в
// тёмной теме Disable() почти не виден, и связь «галка → зависимое поле»
// иначе не читается.
func bindRowGate(
	gs *wizardpresentation.GUIState,
	vd wizardtemplate.TemplateVar,
	rowEnabled bool,
	titleLab *ttwidget.Label,
	resetBtn *ttwidget.Button,
	extras ...fyne.Disableable,
) {
	if gs == nil || gs.SettingsGates == nil {
		return
	}
	idx, ok := gs.SettingsGates.(*gateIndex)
	if !ok {
		return
	}
	idx.subscribe(vd, rowEnabled, func(enabled bool) {
		setRowEnabled(enabled, resetBtn, extras...)
		if titleLab != nil {
			if enabled {
				titleLab.Importance = widget.MediumImportance
			} else {
				titleLab.Importance = widget.LowImportance
			}
			titleLab.Refresh()
		}
	})
}

// bindInterfaceAutoDetect подписывает строку выбора аплинка на галку
// автоопределения.
//
// Отдельно от bindRowGate, потому что зависимость здесь не шаблонная: в
// wizard_template.json у bind_interface гейта нет (и требовать его от
// пользовательского шаблона нельзя — файл живёт на диске и переживает
// обновления), а приоритет auto_detect_interface над default_interface — это
// свойство самого sing-box. Через GateDeps такая строка не подписалась бы ни на
// что, и клик по галке не гасил бы дропдаун до пересборки вкладки.
//
// Значение поля при гашении НЕ стирается: пользователь вернётся к нему, сняв
// галку, и терять выбранное имя из-за временного включения автоопределения —
// худшее, что можно сделать.
func bindInterfaceAutoDetect(
	gs *wizardpresentation.GUIState,
	vd wizardtemplate.TemplateVar,
	model *wizardmodels.WizardModel,
	td *wizardtemplate.TemplateData,
	rowEnabled bool,
	titleLab *ttwidget.Label,
	resetBtn *ttwidget.Button,
	se *widget.SelectEntry,
	hint *widget.Label,
) {
	if gs == nil || gs.SettingsGates == nil || td == nil {
		return
	}
	idx, ok := gs.SettingsGates.(*gateIndex)
	if !ok {
		return
	}
	target := model.Target.Normalized()
	varByName := wizardtemplate.VarIndex(td.Vars)

	// Состояние строки = гейт шаблона И отсутствие подавления. Гейт
	// пересчитывается здесь же: он мог измениться тем же батчем.
	recalc := func(resolved map[string]wizardtemplate.ResolvedVar) bool {
		gate := wizardtemplate.VarUISatisfiedFor(vd, varByName, resolved, target)
		return interfaceRowEnabled(gate, resolved)
	}

	// Подписка идёт и на auto_detect_interface, и на переменные гейта шаблона:
	// иначе строка с гейтом получила бы две несогласованные точки пересчёта.
	deps := append([]string{autoDetectInterfaceVar}, vd.GateDeps()...)

	idx.subscribeOn(deps, rowEnabled, recalc, func(enabled bool) {
		setRowEnabled(enabled, resetBtn, se)
		if titleLab != nil {
			if enabled {
				titleLab.Importance = widget.MediumImportance
			} else {
				titleLab.Importance = widget.LowImportance
			}
			titleLab.Refresh()
		}
		if hint != nil {
			// Подпись обязана меняться вместе с полем: «Traffic will go through
			// this interface» под погашенным дропдауном — прямая ложь.
			resolved := wizardtemplate.ResolveTemplateVarsFor(
				td.Vars, model.SettingsVars, td.RawTemplate, target)
			suppressed := interfacePickSuppressed(resolved)
			_, hints, pending := interfacePickOptions(model, se.Text)
			hint.SetText(interfaceHintForRow(
				model, strings.TrimSpace(se.Text), hints, pending, suppressed))
		}
	})
}

func newSettingsTitleLabel(text string) *ttwidget.Label {
	l := ttwidget.NewLabel(text)
	// В container.NewBorder лейбл в позиции leading получает свою MinSize; при TextWrapWord
	// при узкой колонке MinWidth схлопывается, текст уезжает столбиком по символам.
	l.Wrapping = fyne.TextWrapOff
	return l
}

// newSettingsTitleLabelFor — подпись строки, приглушённая когда строка
// неактивна. Приглушение подписи и есть главный видимый признак блокировки:
// Disable() у пустого Entry в тёмной теме почти не меняет вид, строка
// выглядит рабочей, и связь «галка → зависимое поле» не читается
// (наблюдалось на паре gateway_mode → LAN interfaces).
func newSettingsTitleLabelFor(text string, rowEnabled bool) *ttwidget.Label {
	l := newSettingsTitleLabel(text)
	if !rowEnabled {
		l.Importance = widget.LowImportance
	}
	return l
}

// settingsSectionHeader — шапка раздела Settings (sections[], SPEC 183):
// заголовок и пояснение над островом строк раздела. Тексты приходят из шаблона
// и не переводятся — как подписи и подсказки переменных.
//
// Заголовок и пояснение стоят вплотную (отступ VBox между ними убран): шапка —
// одно целое, а не две строки формы. Пояснение — мелким кеглем обычным цветом:
// LowImportance совпадает с цветом погашенных строк и читается как неактивное
// поле. Только с переносом строк: метка без Wrapping держит минимальную ширину
// по всей длине текста и раздувает окно.
func settingsSectionHeader(sec wizardtemplate.TemplateSection) fyne.CanvasObject {
	text := container.New(layout.NewCustomPaddedVBoxLayout(0),
		widget.NewLabelWithStyle(sec.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	if sec.Description != "" {
		desc := widget.NewRichText(&widget.TextSegment{
			Text: sec.Description,
			Style: widget.RichTextStyle{
				ColorName: theme.ColorNameForeground,
				SizeName:  theme.SizeNameCaptionText,
			},
		})
		desc.Wrapping = fyne.TextWrapWord
		text.Add(desc)
	}
	return text
}

// settingsVarIsMultiline — переменная рисуется многострочным полем свободного
// ввода: text_list без закрытого списка options (у закрытого списка — чипы,
// buildOptionsListVarRow).
func settingsVarIsMultiline(vd wizardtemplate.TemplateVar) bool {
	if strings.TrimSpace(vd.Type) != "text_list" {
		return false
	}
	return len(vd.Options) == 0 || vd.OptionsOpen
}

// settingsMultilineRows — число строк, видимых в многострочном поле Settings.
const settingsMultilineRows = 3

// settingsMultilineEntry — многострочное поле строки переменной; nil, если
// переменная рисуется не им.
func settingsMultilineEntry(vd wizardtemplate.TemplateVar, row fyne.CanvasObject) *widget.Entry {
	if !settingsVarIsMultiline(vd) {
		return nil
	}
	return findMultilineEntry(row)
}

func findMultilineEntry(o fyne.CanvasObject) *widget.Entry {
	switch v := o.(type) {
	case *widget.Entry:
		if v.MultiLine {
			return v
		}
	case *fyne.Container:
		for _, child := range v.Objects {
			if e := findMultilineEntry(child); e != nil {
				return e
			}
		}
	}
	return nil
}

// settingsMultilineRow — строка многострочного поля: название и кнопка сброса
// на своей строке, поле — под ними на всю ширину. Рядом с названием
// многострочное поле получало остаток ширины после длинной подписи и
// выглядело узким столбиком.
func settingsMultilineRow(title, reset, field fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(
		container.NewBorder(nil, nil, nil, reset, title),
		field,
	)
}

// settingsSeparatorBlock — горизонтальная линия между строками Settings (vars.separator).
// Цвет InputBorder заметнее стандартного theme.Separator в тёмной теме; сверху/снизу — отступ.
func settingsSeparatorBlock() fyne.CanvasObject {
	gap := float32(theme.InnerPadding()) / 2
	if gap < 6 {
		gap = 6
	}
	top := canvas.NewRectangle(color.Transparent)
	top.SetMinSize(fyne.NewSize(1, gap))
	bot := canvas.NewRectangle(color.Transparent)
	bot.SetMinSize(fyne.NewSize(1, gap))

	var lineCol color.Color = color.Gray{Y: 0x55}
	if app := fyne.CurrentApp(); app != nil {
		lineCol = app.Settings().Theme().Color(theme.ColorNameInputBorder, app.Settings().ThemeVariant())
	}
	line := canvas.NewRectangle(lineCol)
	line.SetMinSize(fyne.NewSize(1, 2))
	return container.NewVBox(top, line, bot)
}

func setVarFieldToolTip(tip string, widgets ...fyne.CanvasObject) {
	tip = strings.TrimSpace(tip)
	if tip == "" {
		return
	}
	for _, o := range widgets {
		if o == nil {
			continue
		}
		fynewidget.SetToolTipSafe(o, tip)
	}
}

// CreateSettingsTab строит вкладку Settings из wizard_template.json vars.
func CreateSettingsTab(presenter *wizardpresentation.WizardPresenter) fyne.CanvasObject {
	model := presenter.Model()
	gs := presenter.GUIState()
	box := container.NewVBox()

	// SPEC 113-E (M6): подсказки для поля аплинка греем ЗАРАНЕЕ и в фоне —
	// у локального пути это подпроцесс `networksetup`, у remote — REST к
	// машине. Строки вкладки при этом строятся из кэша и не ждут ни того,
	// ни другого.
	WarmUpInterfaceHints(model)

	wheel := components.NewWheelThrough()

	refresh := func() {
		// SPEC 097: платформа ЦЕЛЕВОЙ машины, не той, где запущен лаунчер.
		// Для local Target нормализуется в runtime.GOOS, так что поведение
		// локального визарда не меняется.
		tgt := model.Target.Normalized()
		goos := tgt.GOOS
		box.RemoveAll()
		if model.TemplateData == nil || len(model.TemplateData.Vars) == 0 {
			box.Add(widget.NewLabel(locale.T("No template variables in this profile.")))
			box.Refresh()
			return
		}
		td := model.TemplateData
		vi := wizardtemplate.VarIndex(td.Vars)
		resolved := wizardtemplate.ResolveTemplateVarsFor(td.Vars, model.SettingsVars, td.RawTemplate, tgt)
		// SPEC 107: индекс гейтов пересобирается вместе со строками — он
		// производный от текущего набора виджетов и живёт ровно столько же.
		gs.SettingsGates = newGateIndex()
		// SPEC 183: шапка и остров раздела создаются перед первой нарисованной
		// строкой раздела — раздел без видимых строк (другая платформа,
		// удалённая цель) не оставляет ни шапки, ни рамки.
		sectionByID := make(map[string]wizardtemplate.TemplateSection, len(td.Sections))
		for _, sec := range td.Sections {
			sectionByID[sec.ID] = sec
		}
		drawnSection := ""
		var sectionRows *fyne.Container
		for _, vd := range td.Vars {
			if !settingsVarVisible(vd, goos, tgt.IsRemote()) {
				continue
			}
			if vd.Separator {
				box.Add(settingsSeparatorBlock())
				continue
			}
			// Условие, зависящее ТОЛЬКО от таргета/платформы (без ссылок на
			// другие vars), означает «этого поля для такой машины не
			// существует» — строку не рисуем вовсе. Условие, зависящее от
			// других vars (@tun), лишь ГАСИТ строку: пользователь может
			// включить переключатель выше и разблокировать её.
			if wizardtemplate.VarConditionIsTargetOnly(vd) &&
				!wizardtemplate.VarUISatisfiedFor(vd, vi, resolved, tgt) {
				continue
			}
			// Строки раздела лежат островом — в рамке с подложкой, как списки
			// вкладки DNS; шапка раздела — над островом. Строки шаблона в
			// плоской форме (без разделов) идут прямо в общий столбец.
			rows := box
			if vd.Section != "" {
				if vd.Section != drawnSection {
					if sec, ok := sectionByID[vd.Section]; ok {
						box.Add(settingsSectionHeader(sec))
					}
					sectionRows = container.NewVBox()
					box.Add(fynewidget.NewFramedPanel(sectionRows))
					drawnSection = vd.Section
				}
				rows = sectionRows
			}
			title := wizardtemplate.VarDisplayTitle(vd)
			toolTip := wizardtemplate.VarDisplayTooltip(vd)
			rowEnabled := wizardtemplate.VarUISatisfiedFor(vd, vi, resolved, tgt)
			row := buildSettingsVarRow(presenter, model, td, vd, title, toolTip, rowEnabled, gs)
			// Колесо над полем ввода двигает вкладку, а не уходит во
			// внутреннюю прокрутку поля. Многострочное поле забирает колесо,
			// только когда в нём есть что листать — строк больше, чем видно.
			if e := settingsMultilineEntry(vd, row); e != nil {
				var update func()
				row, update = wheel.WrapWhile(row, func() bool {
					return strings.Count(e.Text, "\n")+1 <= settingsMultilineRows
				})
				prev := e.OnChanged
				e.OnChanged = func(s string) {
					if prev != nil {
						prev(s)
					}
					update()
				}
			} else {
				row = wheel.Wrap(row)
			}
			rows.Add(row)
		}
		// SPEC 066 follow-up: trap-state warning. After SPEC 066 made `tun`
		// user-disableable on Win/Linux, the combination tun=false +
		// enable_proxy_in=false is reachable from the UI → sing-box would
		// start with zero inbounds → no traffic ever reaches it, silently.
		// Show a soft warning row when both resolve to false (we don't hard-
		// block, so power users can still test weird configs).
		if noInboundConfigured(resolved) {
			box.Add(buildNoInboundWarningRow())
		}
		box.Refresh()
	}
	gs.RefreshSettingsFromModel = refresh
	refresh()

	// Место под полосу прокрутки — одной колонкой справа от всей вкладки, как
	// на вкладке DNS: полоса не ложится ни на рамки островов, ни на кнопки
	// сброса в строках.
	scroll := container.NewVScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(), box))
	wheel.SetScroll(scroll)
	// Нижняя граница, а не высота: см. wizardTabScrollMinHeight.
	scroll.SetMinSize(fyne.NewSize(0, wizardTabScrollMinHeight))

	// Бэкап переехал на вкладку «Файлы»: прибитый к низу через Border, он
	// забирал свою высоту целиком, и прокрутке настроек доставался остаток —
	// нижние строки обрезались тем сильнее, чем уже окно.
	return scroll
}

// varRowStore — где живёт значение строки переменной (SPEC 129, ловушка Л3).
//
// Строку собирает один конструктор для двух хранилищ с разной семантикой.
// Корневые переменные вкладки Settings (model.SettingsVars) пишут выбранное
// как есть: ключ есть — «трогал». Значения переменных шаблонного DNS-сервера
// живут в записи и умолчание не хранят (Н4): выбор значения, равного
// умолчанию, и сброс снимают ключ, а построение строки — Fyne SetSelected
// само зовёт OnChanged — модель не пачкает. Своя копия конструктора для
// сервера разошлась бы с этим на первом же новом типе переменной.
type varRowStore struct {
	// values — значения, по которым резолвится показанное (с vars).
	values map[string]string
	// vars — объявления, видимые строке.
	vars []wizardtemplate.TemplateVar
	// stored — хранимое значение имени (ключ есть — выбрано).
	stored func(name string) (string, bool)
	// set — записать выбор; true — хранилище изменилось.
	set func(name, value string) bool
	// reset — снять выбор; true — хранилище изменилось.
	reset func(name string) bool
	// afterChange — каскад после записи. changed — изменилось ли хранилище;
	// rebuild — можно ли пересобирать вкладку (не на каждый введённый символ).
	afterChange func(name string, changed, rebuild bool)
	// afterReset — перерисовка после сброса.
	afterReset func(name string)
	// keepForeignEnum — значение enum вне списка вариантов не заменяется
	// первым вариантом при построении строки, а дописывается в список:
	// значение записи могло приехать из чужого шаблона (Л4).
	keepForeignEnum bool
}

// settingsVarRowStore — хранилище вкладки Settings: model.SettingsVars.
func settingsVarRowStore(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, td *wizardtemplate.TemplateData, gs *wizardpresentation.GUIState) varRowStore {
	return varRowStore{
		values: model.SettingsVars,
		vars:   td.Vars,
		stored: func(name string) (string, bool) {
			v, ok := model.SettingsVars[name]
			return v, ok
		},
		set: func(name, value string) bool {
			model.SettingsVars[name] = value
			return true
		},
		reset: func(name string) bool {
			delete(model.SettingsVars, name)
			return true
		},
		afterChange: func(name string, _ bool, rebuild bool) {
			applyOnChangeAndRefresh(presenter, td, model, name)
			if rebuild {
				maybeRefreshSettingsAfterVarChange(gs, td, name)
			}
		},
		afterReset: func(string) {
			if presenter.GUIState().RefreshSettingsFromModel != nil {
				presenter.GUIState().RefreshSettingsFromModel()
			}
		},
	}
}

func buildSettingsVarRow(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, td *wizardtemplate.TemplateData, vd wizardtemplate.TemplateVar, title, toolTip string, rowEnabled bool, gs *wizardpresentation.GUIState) fyne.CanvasObject {
	store := settingsVarRowStore(presenter, model, td, gs)
	if vd.Name == build.TunStackVar && build.TunStackIsGo(model.Target.Normalized()) {
		vd, toolTip, store = tunStackGoRow(vd, store)
	}
	return buildVarRow(presenter, model, td, vd, title, toolTip, rowEnabled, gs, store)
}

// tunStackGoRow — строка «TUN stack» для цели с ядром 1.15+ (SPEC 215): выбор
// из go и system, без выбора — go. Хранится имя, которое понимают обе линии
// ядра, `go` — только подпись; прежний `mixed` показывается тем же go.
func tunStackGoRow(vd wizardtemplate.TemplateVar, store varRowStore) (wizardtemplate.TemplateVar, string, varRowStore) {
	vd.Options = []string{build.TunStackOwn, build.TunStackSystem}
	vd.OptionTitles = []string{build.TunStackGo, build.TunStackSystem}

	values := make(map[string]string, len(store.values)+1)
	for k, v := range store.values {
		values[k] = v
	}
	values[build.TunStackVar] = build.TunStackStored(store.values[build.TunStackVar])
	store.values = values
	stored := store.stored
	store.stored = func(name string) (string, bool) {
		v, ok := stored(name)
		if ok && name == build.TunStackVar {
			v = build.TunStackStored(v)
		}
		return v, ok
	}
	return vd, locale.T("go (default) is the core's own TCP/IP stack; system uses the stack of the operating system."), store
}

// buildVarRow — строка переменной над хранилищем store (см. varRowStore).
func buildVarRow(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, td *wizardtemplate.TemplateData, vd wizardtemplate.TemplateVar, title, toolTip string, rowEnabled bool, gs *wizardpresentation.GUIState, store varRowStore) fyne.CanvasObject {
	name := vd.Name
	typ := vd.Type
	// Options carry actual values for substitution; object-form options
	// (`[{title, value}]`) add display titles (title != value), so every
	// options row maps picks back to values (titleForValue / valueForTitle).
	// Тип при этом не меняется (SPEC 143 Т8): `enum` на загрузке стал `text`.
	options := vd.Options
	viewMode := strings.EqualFold(strings.TrimSpace(vd.WizardUI), "view")
	// SPEC 097: значения полей резолвятся для ТАРГЕТА модели — иначе строка
	// показывала бы local-дефолт (singbox-tun0) там, где в конфиг уедет
	// remote-значение (lxd-tun0).
	rowTarget := model.Target.Normalized()

	st := store.values
	raw := td.RawTemplate
	vars := store.vars

	if strings.EqualFold(strings.TrimSpace(typ), "secret") {
		return buildSettingsSecretRow(presenter, model, td, vd, title, toolTip, viewMode, rowEnabled, gs)
	}

	reset := func() {
		if store.reset(name) {
			presenter.MarkAsChanged()
		}
		store.afterReset(name)
	}

	resetBtn := ttwidget.NewButtonWithIcon("", theme.ContentUndoIcon(), reset)
	resetBtn.Importance = widget.LowImportance
	resetBtn.SetToolTip(locale.T("Reset to the template default."))

	if viewMode {
		disp := strings.TrimSpace(wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget))
		if typ == "bool" {
			if disp != "true" && disp != "false" {
				disp = "false" // l10n-exempt: value of the variable
			}
		}
		valLab := ttwidget.NewLabel(disp)
		valLab.Wrapping = fyne.TextWrapWord
		titleLab := newSettingsTitleLabelFor(title, rowEnabled)
		row := container.NewBorder(nil, nil, titleLab, resetBtn, valLab)
		setVarFieldToolTip(toolTip, titleLab, valLab)
		applySettingsRowDisabled(rowEnabled, resetBtn)
		bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn)
		return row
	}

	// SPEC 143 Т12: список рисуется по наличию options, а не по имени типа.
	// bool с options отвергает загрузка шаблона. text_list + options без
	// options_open — закрытый множественный выбор (TEMPLATE_LANG §2.1);
	// с options_open остаётся многострочным полем со свободным вводом.
	if len(options) > 0 && typ == "text_list" && !vd.OptionsOpen {
		return buildOptionsListVarRow(presenter, vd, title, toolTip, rowEnabled, gs, store,
			wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget), resetBtn)
	}
	if len(options) > 0 && typ != "bool" && typ != "text_list" {
		return buildOptionsVarRow(presenter, vd, title, toolTip, rowEnabled, gs, store,
			wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget), resetBtn)
	}

	switch typ {
	case "bool":
		var prog bool
		var chkForDarwin *widget.Check
		titleLbl := newSettingsTitleLabelFor(title, rowEnabled)
		onChanged := func(checked bool) {
			if prog {
				return
			}
			if !checked {
				if maybeTunOffDarwin(presenter, model, td, name, chkForDarwin) {
					return
				}
			}
			value := "false"
			if checked {
				value = "true"
			}
			changed := store.set(name, value)
			if changed {
				presenter.MarkAsChanged()
			}
			store.afterChange(name, changed, true)
		}
		cwc := fynewidget.NewCheckWithContent(onChanged, titleLbl, fynewidget.CheckWithContentConfig{})
		chk := cwc.Check
		chkForDarwin = chk
		prog = true
		v, overridden := store.stored(name)
		checked := strings.TrimSpace(wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget)) == "true"
		if overridden {
			checked = v == "true"
		}
		chk.SetChecked(checked)
		prog = false
		row := container.NewBorder(nil, nil, cwc.CheckLeading, resetBtn, cwc.Content)
		setVarFieldToolTip(toolTip, titleLbl, chk)
		applySettingsRowDisabled(rowEnabled, resetBtn, chk)
		bindRowGate(gs, vd, rowEnabled, titleLbl, resetBtn, chk)
		return row

	case "interface":
		// Комбо-бокс, а не выпадающий список: имя интерфейса нужно уметь
		// вписать руками. На remote-таргете (lxd) интерфейсы чужой машины
		// отсюда не перечислить, и без ручного ввода настройка была бы там
		// недоступна вовсе. Тот же ввод спасает, когда адаптер временно
		// вынут, а настроить его нужно заранее.
		// auto_detect_interface перебивает default_interface в самом ядре:
		// при включённом автоопределении выбранное здесь имя игнорируется.
		// Поэтому состояние строки = гейт шаблона И отсутствие подавления —
		// иначе активный дропдаун обещал бы то, чего не будет.
		resolvedNow := wizardtemplate.ResolveTemplateVarsFor(vars, st, raw, rowTarget)
		suppressed := interfacePickSuppressed(resolvedNow)
		rowEnabled = interfaceRowEnabled(rowEnabled, resolvedNow)

		titleLab := newSettingsTitleLabelFor(title, rowEnabled)
		disp := wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget)
		if v, ok := store.stored(name); ok {
			disp = v
		}
		disp = strings.TrimSpace(disp)

		// В выпадающем списке — ЧИСТЫЕ имена: SelectEntry подставляет
		// выбранный пункт в поле дословно, и подпись вида «en0 — Wi-Fi»
		// уехала бы в конфиг целиком. Расшифровка живёт строкой ниже.
		//
		// SPEC 113-E (M6): ряд строится из того, что известно СЕЙЧАС. На
		// remote-таргете это кэш машины: раньше здесь синхронно ходил REST с
		// mTLS и дедлайном в десятки секунд — на каждый refresh вкладки, — и
		// неотвечающая машина вешала приложение целиком.
		names, hints, pending := interfacePickOptions(model, disp)
		se := widget.NewSelectEntry(names)
		se.SetText(disp)
		se.PlaceHolder = locale.T("empty — follow system default route")

		hint := newInterfaceHintLabel()
		hint.SetText(interfaceHintForRow(model, disp, hints, pending, suppressed))

		se.OnChanged = func(s string) {
			s = strings.TrimSpace(s)
			changed := store.set(name, s)
			hint.SetText(interfaceHintForRow(model, s, hints, pending, suppressed))
			if changed {
				presenter.MarkAsChanged()
			}
			store.afterChange(name, changed, true)
		}

		// Ответ доехал — дозаполняем список и подпись на месте, не пересобирая
		// вкладку: пользователь мог уже что-то печатать в поле. Подписка одна
		// на приложение и вытесняется следующей пересборкой строки.
		subscribeInterfaceHints(func() {
			fyne.Do(func() {
				freshNames, freshHints, stillPending := interfacePickOptions(model, se.Text)
				hints, pending = freshHints, stillPending
				se.SetOptions(freshNames)
				hint.SetText(interfaceHintForRow(model, strings.TrimSpace(se.Text), freshHints, stillPending, suppressed))
			})
		})

		field := container.NewVBox(se, hint)
		row := container.NewBorder(nil, nil, titleLab, resetBtn, field)
		setVarFieldToolTip(toolTip, titleLab, se)
		applySettingsRowDisabled(rowEnabled, resetBtn, se)
		bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, se)
		// Строка гаснет не только по гейту шаблона, но и по галке
		// автоопределения — на неё подписываемся отдельно. Без этого клик по
		// галке оставлял бы дропдаун в прежнем состоянии до пересборки вкладки:
		// у bind_interface в шаблоне гейта нет вовсе, и в индекс гейтов строка
		// не попадает.
		bindInterfaceAutoDetect(gs, vd, model, td, rowEnabled, titleLab, resetBtn, se, hint)
		return row

	case "outbound", "dns_server":
		// SPEC 109: типы-пикеры. `outbound` — Направления (тот же список,
		// что цель правила), `dns_server` — теги DNS-серверов. Оба падали в
		// обычное текстовое поле: пользователь должен был вписать тег
		// руками и по памяти, хотя весь смысл этих типов — выбор из
		// известного набора.
		titleLab := newSettingsTitleLabelFor(title, rowEnabled)
		var picks []string
		if typ == "outbound" {
			// Цели — как у правила, с корневыми узлами в ветке Servers
			// (SPEC 205): переменные выходов шаблонных DNS-серверов и
			// пресетов маршрута.
			opts := wizardbusiness.GetRuleTargetOptions(model)
			if name == corestate.VarSrsDownloadDetour {
				// Загрузка наборов — не цель правила: серверов папок нет.
				opts = wizardbusiness.GetRootTargetOptions(model)
			}
			picks = wizardbusiness.EnsureDefaultAvailableOutbounds(opts)
		} else {
			picks = wizardbusiness.DNSEnabledTagOptions(model)
		}
		disp := wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget)
		if v, ok := store.stored(name); ok {
			disp = v
		}
		// Текущее значение обязано быть в списке, даже если цель исчезла:
		// иначе выбор молча слетит на первый пункт при открытии вкладки.
		if disp != "" && !enumListContains(picks, disp) {
			picks = append([]string{disp}, picks...)
		}
		if typ == "outbound" {
			pick := treepick.New(nil, "")
			pick.SetOptions(picks, disp, wizardbusiness.RuleTargetChoices(model))
			pick.OnChanged = func(picked string) {
				changed := store.set(name, picked)
				if changed {
					presenter.MarkAsChanged()
				}
				store.afterChange(name, changed, true)
			}
			row := container.NewBorder(nil, nil, titleLab, resetBtn, pick.Widget())
			setVarFieldToolTip(toolTip, titleLab)
			applySettingsRowDisabled(rowEnabled, resetBtn, pick)
			bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, pick)
			return row
		}
		sel := widget.NewSelect(picks, func(picked string) {
			changed := store.set(name, picked)
			if changed {
				presenter.MarkAsChanged()
			}
			store.afterChange(name, changed, true)
		})
		sel.SetSelected(disp)
		row := container.NewBorder(nil, nil, titleLab, resetBtn, sel)
		setVarFieldToolTip(toolTip, titleLab, sel)
		applySettingsRowDisabled(rowEnabled, resetBtn, sel)
		bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, sel)
		return row

	case "text_list":
		// text_list + options без options_open сюда не доходит (закрытый
		// множественный выбор, buildOptionsListVarRow); здесь свободный ввод.
		titleLab := newSettingsTitleLabelFor(title, rowEnabled)
		e := widget.NewMultiLineEntry()
		e.SetMinRowsVisible(settingsMultilineRows)
		disp := wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget)
		if v, ok := store.stored(name); ok {
			disp = v
		}
		e.SetText(disp)
		e.OnChanged = func(s string) {
			changed := store.set(name, s)
			if changed {
				presenter.MarkAsChanged()
			}
			store.afterChange(name, changed, false)
		}
		// LAN-порты для tun.include_interface — тот же список интерфейсов, что
		// у пикера аплинка, но мягче отфильтрованный. Поле остаётся источником
		// правды и принимает ручной ввод: интерфейс может ещё не существовать.
		if lanIfacePickApplies(name) {
			field, addBtn := buildLANIfacePickField(gs, model, e)
			row := settingsMultilineRow(titleLab, resetBtn, field)
			setVarFieldToolTip(toolTip, titleLab, e)
			applySettingsRowDisabled(rowEnabled, resetBtn, e, addBtn)
			bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, e, addBtn)
			return row
		}
		row := settingsMultilineRow(titleLab, resetBtn, e)
		setVarFieldToolTip(toolTip, titleLab, e)
		applySettingsRowDisabled(rowEnabled, resetBtn, e)
		bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, e)
		return row

	default: // text
		titleLab := newSettingsTitleLabelFor(title, rowEnabled)
		disp := wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget)
		if v, ok := store.stored(name); ok {
			disp = v
		}
		onChanged := func(s string) {
			changed := store.set(name, s)
			if changed {
				presenter.MarkAsChanged()
			}
			store.afterChange(name, changed, false)
		}
		e := widget.NewEntry()
		e.SetText(disp)
		e.OnChanged = onChanged
		// int без options (MTU, порт) — то же поле, но с проверкой числа:
		// мусор всё равно уедет строкой и даст запись в «Итоге», а здесь
		// пользователь видит ошибку сразу.
		if wizardtemplate.IsIntVarType(typ) {
			e.Validator = numberEntryValidator
		}
		row := container.NewBorder(nil, nil, titleLab, resetBtn, e)
		setVarFieldToolTip(toolTip, titleLab, e)
		applySettingsRowDisabled(rowEnabled, resetBtn, e)
		bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, e)
		return row
	}
}

// buildOptionsVarRow — строка переменной с options (SPEC 143 Т9/Т12):
// закрытый список — выпадающий список, `options_open` — комбобокс со
// свободным вводом. Подписи объектной формы показываются, в хранилище
// уезжает value. У int со свободным вводом поле проверяется как число.
func buildOptionsVarRow(presenter *wizardpresentation.WizardPresenter, vd wizardtemplate.TemplateVar, title, toolTip string, rowEnabled bool, gs *wizardpresentation.GUIState, store varRowStore, disp string, resetBtn *ttwidget.Button) fyne.CanvasObject {
	name := vd.Name
	options := vd.Options
	titleLab := newSettingsTitleLabelFor(title, rowEnabled)
	// Object-form options surface display titles distinct from values;
	// legacy string-list form sets title == value. Map both directions
	// for the dropdown.
	optionTitles := make([]string, len(options))
	for i := range options {
		optionTitles[i] = vd.OptionTitle(i)
	}
	valueForTitle := func(t string) string {
		for i, ot := range optionTitles {
			if ot == t {
				return options[i]
			}
		}
		return t
	}
	titleForValue := func(val string) string {
		for i, v := range options {
			if v == val {
				return optionTitles[i]
			}
		}
		return val
	}
	if v, ok := store.stored(name); ok {
		disp = v
	}

	if vd.OptionsOpen {
		// Своё значение допустимо: список — подсказка, поле — источник
		// правды. Выбранный пункт SelectEntry кладёт в поле подпись, поэтому
		// на записи подпись переводится обратно в value.
		se := widget.NewSelectEntry(optionTitles)
		se.SetText(titleForValue(disp))
		if wizardtemplate.IsIntVarType(vd.Type) {
			se.Validator = func(s string) error {
				return numberEntryValidator(valueForTitle(s))
			}
		}
		se.OnChanged = func(s string) {
			changed := store.set(name, valueForTitle(s))
			if changed {
				presenter.MarkAsChanged()
			}
			store.afterChange(name, changed, false)
		}
		row := container.NewBorder(nil, nil, titleLab, resetBtn, se)
		setVarFieldToolTip(toolTip, titleLab, se)
		applySettingsRowDisabled(rowEnabled, resetBtn, se)
		bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, se)
		return row
	}

	if !enumListContains(options, disp) {
		if store.keepForeignEnum && disp != "" {
			// Значение из чужого шаблона не подменяется молча: оно
			// показывается как есть, пока пользователь не выберет другое.
			options = append([]string{disp}, options...)
			optionTitles = append([]string{disp}, optionTitles...)
		} else {
			disp = options[0]
			if cur, _ := store.stored(name); cur != disp {
				if store.set(name, disp) {
					presenter.MarkAsChanged()
				}
			}
		}
	}
	sel := widget.NewSelect(optionTitles, func(pickedTitle string) {
		changed := store.set(name, valueForTitle(pickedTitle))
		if changed {
			presenter.MarkAsChanged()
		}
		store.afterChange(name, changed, true)
	})
	sel.SetSelected(titleForValue(disp))
	row := container.NewBorder(nil, nil, titleLab, resetBtn, sel)
	setVarFieldToolTip(toolTip, titleLab, sel)
	applySettingsRowDisabled(rowEnabled, resetBtn, sel)
	bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, sel)
	return row
}

// listPickGate — выключатель строки множественного выбора: чип не умеет
// Disable, поэтому гейт строки (#enable) держит флаг, по которому нажатия на
// чипы игнорируются, и выключает выпадающий список добавления.
type listPickGate struct {
	off bool
	add *widget.Select
}

func (g *listPickGate) Enable()        { g.off = false; g.add.Enable() }
func (g *listPickGate) Disable()       { g.off = true; g.add.Disable() }
func (g *listPickGate) Disabled() bool { return g.off }

// buildOptionsListVarRow — строка text_list с закрытым списком options:
// выбранные значения чипами с «×» (нажатие убирает), добавление — выпадающим
// списком из ещё не выбранных. Свободного ввода нет: значение вне options
// ввести нельзя. Значение, уже лежащее в хранилище вне списка, показывается
// чипом и убирается, но не добавляется обратно. В хранилище — строки по
// одной на строку (TEMPLATE_LANG §2.2).
func buildOptionsListVarRow(presenter *wizardpresentation.WizardPresenter, vd wizardtemplate.TemplateVar, title, toolTip string, rowEnabled bool, gs *wizardpresentation.GUIState, store varRowStore, disp string, resetBtn *ttwidget.Button) fyne.CanvasObject {
	name := vd.Name
	titleLab := newSettingsTitleLabelFor(title, rowEnabled)
	if v, ok := store.stored(name); ok {
		disp = v
	}
	var picked []string
	for _, line := range strings.Split(disp, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !enumListContains(picked, line) {
			picked = append(picked, line)
		}
	}

	flow := fynewidget.NewFlowBox()
	gate := &listPickGate{}
	var rebuild func()
	commit := func() {
		changed := store.set(name, strings.Join(picked, "\n"))
		if changed {
			presenter.MarkAsChanged()
		}
		store.afterChange(name, changed, false)
		rebuild()
	}
	gate.add = widget.NewSelect(nil, func(pickedTitle string) {
		if pickedTitle == "" || gate.off {
			return
		}
		for i := range vd.Options {
			if vd.OptionTitle(i) == pickedTitle && !enumListContains(picked, vd.Options[i]) {
				picked = append(picked, vd.Options[i])
				break
			}
		}
		commit()
	})
	gate.add.PlaceHolder = locale.T("Add")
	rebuild = func() {
		chips := make([]fyne.CanvasObject, 0, len(picked))
		for _, val := range picked {
			val := val
			label := val
			for i, o := range vd.Options {
				if o == val {
					label = vd.OptionTitle(i)
					break
				}
			}
			chip := fynewidget.NewChip(label+" ×", false, func(bool) {
				if gate.off {
					rebuild() // сбросить подсветку нажатия у выключенной строки
					return
				}
				kept := picked[:0:0]
				for _, p := range picked {
					if p != val {
						kept = append(kept, p)
					}
				}
				picked = kept
				commit()
			})
			chips = append(chips, chip)
		}
		flow.SetObjects(chips)
		var rest []string
		for i, o := range vd.Options {
			if !enumListContains(picked, o) {
				rest = append(rest, vd.OptionTitle(i))
			}
		}
		gate.add.Options = rest
		gate.add.ClearSelected()
		gate.add.Refresh()
	}
	rebuild()

	field := container.NewBorder(nil, nil, nil, gate.add, flow)
	row := container.NewBorder(nil, nil, titleLab, resetBtn, field)
	setVarFieldToolTip(toolTip, titleLab)
	applySettingsRowDisabled(rowEnabled, resetBtn, gate)
	bindRowGate(gs, vd, rowEnabled, titleLab, resetBtn, gate)
	return row
}

// buildSettingsSecretRow renders any type:"secret" var uniformly: a masked
// password field (Fyne PasswordEntry → dots + built-in show/hide eye toggle),
// a regenerate button, and always-prefilled behaviour — when the row is active
// and the value is empty/placeholder, a random secret is generated and
// persisted (same generator as clash_secret). All secrets behave identically.
func buildSettingsSecretRow(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, td *wizardtemplate.TemplateData, vd wizardtemplate.TemplateVar, title, toolTip string, viewMode bool, rowEnabled bool, gs *wizardpresentation.GUIState) fyne.CanvasObject {
	name := vd.Name
	st := model.SettingsVars
	raw := td.RawTemplate
	vars := td.Vars
	rowTarget := model.Target.Normalized()

	titleLab := newSettingsTitleLabelFor(title, rowEnabled)

	disp := wizardtemplate.DisplaySettingValueFor(vars, st, raw, name, rowTarget)
	if v, ok := model.SettingsVars[name]; ok {
		disp = v
	}
	// Always pre-filled: generate + persist a value when the row is active and
	// the secret is empty/placeholder. Gated on rowEnabled so disabled (if-gated)
	// rows don't spawn secrets until their condition is met.
	if rowEnabled && !viewMode && wizardtemplate.SecretUnresolved(disp) {
		if gen, err := wizardtemplate.GenerateSecret(); err == nil {
			if model.SettingsVars == nil {
				model.SettingsVars = make(map[string]string)
			}
			model.SettingsVars[name] = gen
			disp = gen
			presenter.MarkAsChanged()
		} else {
			debuglog.WarnLog("settings_tab: GenerateSecret prefill %q: %v", name, err)
		}
	}

	e := widget.NewPasswordEntry() // masked dots + built-in reveal (eye) toggle
	e.SetText(disp)
	e.OnChanged = func(s string) {
		model.SettingsVars[name] = s
		presenter.MarkAsChanged()
		applyOnChangeAndRefresh(presenter, td, model, name)
	}
	if viewMode {
		e.Disable()
	}

	regenerate := func() {
		if model.SettingsVars == nil {
			model.SettingsVars = make(map[string]string)
		}
		gen, err := wizardtemplate.GenerateSecret()
		if err != nil {
			debuglog.WarnLog("settings_tab: GenerateSecret: %v", err)
			delete(model.SettingsVars, name)
		} else {
			model.SettingsVars[name] = gen
		}
		presenter.MarkAsChanged()
		applyOnChangeAndRefresh(presenter, td, model, name)
		if presenter.GUIState().RefreshSettingsFromModel != nil {
			presenter.GUIState().RefreshSettingsFromModel()
		}
	}
	regenBtn := ttwidget.NewButtonWithIcon("", theme.ViewRefreshIcon(), regenerate)
	regenBtn.Importance = widget.LowImportance
	regenBtn.SetToolTip(locale.T("Generate a new random secret."))

	row := container.NewBorder(nil, nil, titleLab, regenBtn, e)
	setVarFieldToolTip(toolTip, titleLab, e)
	applySettingsRowDisabled(rowEnabled, regenBtn, e)
	bindRowGate(gs, vd, rowEnabled, titleLab, regenBtn, e)
	return row
}

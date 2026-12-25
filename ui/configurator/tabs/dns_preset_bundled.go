// File dns_preset_bundled.go — read-only секция DNS tab для bundled DNS-серверов
// от активных preset-ref правил.
//
// Юзер видит **что preset реально добавит** в config.json::dns.servers[] — это
// важно для понимания: при активации Russian domains preset с use_dns_override
// у тебя в DNS будут yandex_udp/doh/dot (один из них реально попадает в config —
// тот что выбран через @dns_server var).
//
// Меняется через preset edit dialog (var dns_server picker), не через DNS tab.
package tabs

import (
	"encoding/json"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/uitheme"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// jsonMarshalIndent — thin alias for jsonPrettyMarshal callers (encapsulates std import).
func jsonMarshalIndent(v interface{}, prefix, indent string) ([]byte, error) {
	return json.MarshalIndent(v, prefix, indent)
}

// renderPresetBundledDNSRows — кладёт в rows DNS server rows для всех активных
// preset-ref'ов через ResolveDNS (SPEC 056-R-N follow-up).
//
// Использует resolver чтобы:
//   - Получить ВСЕ bundled servers (без consumption-фильтра)
//   - Получить Active flag (прошёл if/if_or)
//   - Получить InactiveReason для tooltip когда !Active
//
// onChanged — callback после toggle чекбокса.
// parentWindow — для View JSON dialog'а.
func renderPresetBundledDNSRows(m *wizardmodels.WizardModel, parentWindow fyne.Window, rows *rowList, onChanged func()) {
	if m == nil || m.TemplateData == nil {
		return
	}
	// Build shadow state из model для передачи в ResolveDNS.
	shadowState := buildShadowStateForResolve(m)
	// LxBox §578: серверы пресета с обходом узлов раскрываются по узлам — тем же
	// списком, что превью (SPEC 145 §7). Копия: TemplateData модели общая.
	td := *m.TemplateData
	td.PresetNodes = wizardbusiness.PresetNodesForView(m)
	resolved := build.ResolveDNS(shadowState, &td, gatherTemplateVars(m), m.Target)

	presetByID := make(map[string]*wizardtemplate.Preset, len(m.TemplateData.Presets))
	for i := range m.TemplateData.Presets {
		presetByID[m.TemplateData.Presets[i].ID] = &m.TemplateData.Presets[i]
	}

	for _, srv := range resolved.Servers {
		if srv.Source != build.DNSSourcePreset {
			continue
		}
		tpl := presetByID[srv.PresetID]
		if tpl == nil {
			continue
		}
		srvCopy := srv
		tplCopy := tpl
		// Найти PresetRefState для записи toggle (lazy lookup на каждый toggle —
		// model.PresetRefs может пересоздаваться).
		onToggle := func(v bool) {
			for _, pr := range m.PresetRefs {
				if pr != nil && pr.Ref == srvCopy.PresetID {
					pr.SetDNSServerEnabled(srvCopy.LocalTag, v)
					break
				}
			}
			if onChanged != nil {
				onChanged()
			}
		}
		onView := func() {
			body, _ := jsonPrettyMarshal(srvCopy.Body)
			header := presetHeader(tplCopy.DisplayLabel())
			helpLabel := widget.NewLabelWithStyle(
				locale.T("Read-only preset DNS server. Turn it on or off with the switch in the list."),
				fyne.TextAlignLeading, fyne.TextStyle{Italic: true},
			)
			helpLabel.Wrapping = fyne.TextWrapWord
			showJSONReadOnlyDialog(parentWindow, "DNS server details", header, helpLabel, body)
		}
		// Сервер пресета с for_each_node выключателя не имеет: сборка читает его
		// состояние по тегу без пространства пресета, а запись визарда
		// (<preset_id>:<тег>) до неё не доходит. Чекбокс показал бы
		// выключение, которого в конфиге не будет. У for_each_node_do серверы
		// раскрыты один раз с пространством пресета — выключатель как у обычного.
		if tplCopy.ForEachNode != nil {
			onToggle = nil
		}
		addPresetBundledDNSRow(rows, tplCopy, srvCopy, onToggle, onView)
	}
}

// buildShadowStateForResolve — конструирует временный state.State из model для
// передачи в build.ResolveDNS на render-time. Не полностью equivalent тому
// что напишется на диск — нам нужны только Rules (для preset-ref discovery)
// и DNS.Servers/Rules (для enabled overrides).
//
// SPEC 056-R-N follow-up: enabled читаем из PresetRefState.DNSServerEnabled /
// DNSRuleEnabled (default true). Раньше были отдельные карты в model.
func buildShadowStateForResolve(m *wizardmodels.WizardModel) *state.State {
	if m == nil {
		return nil
	}
	st := &state.State{}
	st.Rules = wizardmodels.SyncPresetRefsToStateRules(m.PresetRefs)
	// Для каждого PresetRefState собираем preset DNS entries с toggle'ами.
	// Render использует это для visualisation (ResolveDNS читает Enabled).
	for _, pr := range m.PresetRefs {
		if pr == nil || pr.Ref == "" {
			continue
		}
		for localTag, enabled := range pr.DNSServerEnabled {
			st.DNS.Servers = append(st.DNS.Servers, state.DNSServer{
				Kind:    state.DNSServerKindPreset,
				Ref:     pr.Ref + ":" + localTag,
				Enabled: enabled,
			})
		}
		if pr.DNSRuleEnabled != nil {
			st.DNS.Rules = append(st.DNS.Rules, state.DNSRule{
				Kind:    state.DNSRuleKindPreset,
				Ref:     pr.Ref,
				Enabled: *pr.DNSRuleEnabled,
			})
		}
	}
	return st
}

// gatherTemplateVars — собирает global template vars из model для substitute
// на render-time: значения SettingsVars и дефолты шаблона для имён, которых
// пользователь не трогал — то же правило, что у сборки (PresetGlobalVars).
func gatherTemplateVars(m *wizardmodels.WizardModel) map[string]string {
	if m == nil {
		return nil
	}
	globals := wizardbusiness.PresetGlobalVars(m)
	out := make(map[string]string, len(globals))
	for k, v := range globals {
		out[k] = v
	}
	return out
}

// SPEC 062-F-N: renderPresetBundledDNSRulesRows + buildPresetBundledDNSRuleRowFromResolved
// removed — unified rules path в `dns_unified_rules.go::buildSingleDNSPresetRuleRow`
// заменяет их. Read-only View JSON dialog по-прежнему вызывается из
// showBundledDNSRuleDetailsDialog ниже.

// showBundledDNSRuleDetailsDialog — read-only modal с DNS-rule preset'а.
// Изменения preset-bundled DNS rule НЕВОЗМОЖНЫ — содержимое определяется template'ом
// + значениями vars. Юзер для кастомных DNS-rules использует Extra rules editor
// (внизу DNS tab) — это полностью отдельный механизм.
func showBundledDNSRuleDetailsDialog(parent fyne.Window, tpl *wizardtemplate.Preset, rule map[string]interface{}) {
	body, _ := jsonPrettyMarshal(rule)
	showBundledReadOnlyDetails(parent, tpl, "DNS rule details", body)
}

// showBundledReadOnlyDetails — модал с monospace JSON preview через RichText,
// без редактирования (read-only). Юзер может выделять/копировать текст.
func showBundledReadOnlyDetails(parent fyne.Window, tpl *wizardtemplate.Preset, title, jsonBody string) {
	if parent == nil {
		return
	}
	desc := tpl.Label
	if desc == "" {
		desc = tpl.ID
	}
	header := presetHeader(desc)
	helpLabel := widget.NewLabelWithStyle(
		locale.T("Read-only. Edit via preset variables (Rules tab → Edit). For custom DNS rules use the Extra rules editor below."),
		fyne.TextAlignLeading, fyne.TextStyle{Italic: true},
	)
	helpLabel.Wrapping = fyne.TextWrapWord
	showJSONReadOnlyDialog(parent, title, header, helpLabel, jsonBody)
}

// presetHeader — «[замок] From preset: …»: запись пришла из пресета и здесь не
// правится.
func presetHeader(preset string) fyne.CanvasObject {
	l := fynewidget.NewIconLabel(icons.Lock, locale.Tf("From preset: %s", preset))
	l.Label.TextStyle = uitheme.Heading
	return l
}

// showJSONReadOnlyDialog — общий low-level: title + header + helpLabel + JSON pretty.
// Используется showBundledReadOnlyDetails (пресетные серверы и правила).
func showJSONReadOnlyDialog(parent fyne.Window, title string, header, helpLabel fyne.CanvasObject, jsonBody string) {
	if parent == nil {
		return
	}

	// JSONView, а не RichText: read-only значит «нельзя ПРАВИТЬ», а не «нельзя
	// прочитать». У RichText нет ни выделения, ни копирования — тело
	// сервера нельзя было ни забрать себе, ни показать кому-то.
	// Править нечего: тело живёт в шаблоне и пересобирается на каждой сборке.
	jsonEntry := fynewidget.NewJSONView(jsonBody)

	copyBtn := widget.NewButtonWithIcon(locale.T("Copy JSON"), theme.ContentCopyIcon(), func() {
		if parent != nil {
			parent.Clipboard().SetContent(jsonBody)
		}
	})
	copyBtn.Importance = widget.LowImportance

	content := container.NewBorder(
		container.NewVBox(header, helpLabel),
		container.NewHBox(copyBtn, layout.NewSpacer()),
		nil, nil,
		container.NewScroll(jsonEntry.Object()),
	)
	d := dialog.NewCustom(title, locale.T("Close"), content, parent)
	// Выше прежних 440: тело группы с девятью участниками в них не
	// помещалось, и низ уезжал под кнопку.
	d.Resize(fyne.NewSize(640, 620))
	d.Show()
}

// jsonPrettyMarshal — JSON pretty-print для bundled DNS server / rule deтail dialog'а.
func jsonPrettyMarshal(v interface{}) (string, error) {
	b, err := jsonMarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// addPresetBundledDNSRow — строка сервера пресета. Правки и удаления у неё нет:
// тело живёт в шаблоне. Сервер, который условие пресета сейчас не выпускает,
// не включить; причина — в подсказке.
func addPresetBundledDNSRow(
	rows *rowList,
	tpl *wizardtemplate.Preset,
	srv build.ResolvedDNSServer,
	onToggle func(bool),
	onView func(),
) {
	name := srv.LocalTag
	if name == "" {
		name = srv.Tag
	}
	row := fynewidget.NewListRow()
	row.SetName(icons.Storage, name, "")
	row.Off = !srv.Enabled || !srv.Active

	var details fynewidget.RowDetails
	dnsServerBodyDetails(&details, srv.Body, nil)
	details.Words(locale.T("from the library"))
	details.Data(tpl.DisplayLabel())
	row.SetDetails(details...)

	tips := []string{name}
	if desc := dnsJSONStringField(srv.Body, "description"); desc != "" {
		tips = append(tips, desc)
	}
	if !srv.Active && srv.InactiveReason != "" {
		tips = append(tips, "inactive ("+srv.InactiveReason+")")
	}
	row.ToolTip = strings.Join(tips, "\n")

	if onView != nil {
		row.AddAction("", theme.SearchIcon(), locale.T("View"), onView)
	}
	enable := fynewidget.NewSwitch(nil)
	enable.Checked = srv.Enabled
	enable.OnChanged = onToggle
	if !srv.Active || onToggle == nil {
		enable.Disable()
	}
	row.AddAlways(enable)
	rows.add(row, "preset server:"+srv.Tag, -1, false)
}

// SPEC 062-F-N: stripPresetPrefix removed with renderPresetBundledDNSRulesRows.
// Unified row builder (dns_unified_rules.go) uses preset label directly.

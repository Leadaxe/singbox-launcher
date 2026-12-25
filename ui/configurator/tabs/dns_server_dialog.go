// File dns_server_dialog.go — окно добавления и правки DNS-сервера: форма, JSON и
// запись результата в модель.
package tabs

import (
	"encoding/json"
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	dnsDialogViewHintParamsText = "This server is declared by the template: its body is fixed. Toggle it on or off with the checkbox in the list; Params below changes what it does let you set."
)

// applyDNSServerJSON parses JSON, validates tag and uniqueness, then replaces editIndex or appends (editIndex < 0).
// dnsServerDialogEntryMinHeight is the minimum height for the JSON editor in Add/Edit DNS server dialogs.
const dnsServerDialogEntryMinHeight = 240

func dnsServerDialogJSONArea(entry fyne.CanvasObject) fyne.CanvasObject {
	scroll := container.NewScroll(entry)
	scroll.Direction = container.ScrollBoth
	minH := canvas.NewRectangle(color.Transparent)
	minH.SetMinSize(fyne.NewSize(0, dnsServerDialogEntryMinHeight))
	return container.NewStack(minH, scroll)
}

func applyDNSServerJSON(p *wizardpresentation.WizardPresenter, w fyne.Window, text string, editIndex int) bool {
	if w == nil {
		w = p.DialogParent()
	}
	text = strings.TrimSpace(text)
	if text == "" {
		dialog.ShowError(fmt.Errorf("%s", locale.T("JSON must not be empty.")), w)
		return false
	}
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(text), &obj); err != nil {
		dialog.ShowError(fmt.Errorf("%s: %w", locale.T("Invalid JSON"), err), w)
		return false
	}
	tag := dnsJSONStringField(obj, "tag")
	if tag == "" {
		dialog.ShowError(fmt.Errorf("%s", locale.T("Server must have a non-empty \"tag\".")), w)
		return false
	}
	mod := p.Model()
	if editIndex >= 0 && editIndex < len(mod.DNSServers) {
		var cur map[string]interface{}
		_ = json.Unmarshal(mod.DNSServers[editIndex], &cur)
		if wizardbusiness.DNSTagFromTemplate(mod, dnsJSONStringField(cur, "tag")) {
			dialog.ShowError(fmt.Errorf("%s", locale.T("This DNS server cannot be edited (template config.dns).")), w)
			return false
		}
	}
	// SPEC 173: тег сервера каталога занят и тогда, когда строку удалили, —
	// своя запись с ним сохранилась бы шаблонной (syncDNSServersOnly
	// различает вид по тегу шаблона).
	if wizardbusiness.DNSTagFromTemplate(mod, tag) {
		dialog.ShowError(fmt.Errorf("%s: %s", locale.T("This tag belongs to a template DNS server; return it with Add from template"), tag), w)
		return false
	}
	for i, raw := range mod.DNSServers {
		if editIndex >= 0 && i == editIndex {
			continue
		}
		var o map[string]interface{}
		if json.Unmarshal(raw, &o) != nil {
			continue
		}
		if dnsJSONStringField(o, "tag") == tag {
			dialog.ShowError(fmt.Errorf("%s: %s", locale.T("Duplicate tag"), tag), w)
			return false
		}
	}
	compact, err := json.Marshal(obj)
	if err != nil {
		dialog.ShowError(err, w)
		return false
	}
	if editIndex >= 0 {
		mod.DNSServers[editIndex] = json.RawMessage(compact)
	} else {
		mod.DNSServers = append(mod.DNSServers, json.RawMessage(compact))
	}
	p.MarkAsChanged()
	p.RefreshDNSListAndSelects()
	return true
}

func showDNSServerAddDialog(p *wizardpresentation.WizardPresenter, w fyne.Window) {
	if w == nil {
		w = p.DialogParent()
	}
	if w == nil {
		return
	}
	form := newDNSServerForm(p, "")
	form.tagEntry.SetText(uniqueDNSTag(p))
	showDNSServerDialog(p, w, form, nil, -1,
		locale.T("Add DNS server"), locale.T("A new DNS server. The tag must be unique — rules and the DNS default refer to it."), false)
}

// showDNSServerDialog — общее окно добавления и правки: вкладка «Настройки»
// с формой и вкладка «JSON» под ней.
//
// JSON остаётся запасным путём (SPEC 109): формы покрывают пять типов из
// двенадцати, и без него всё остальное — hosts, fakeip, dhcp, quic/h3 —
// стало бы ненастраиваемым. Для типа без формы вкладка «Настройки» не
// показывается вовсе, чтобы форма не переписала чужое тело своими полями.
func showDNSServerDialog(
	p *wizardpresentation.WizardPresenter,
	w fyne.Window,
	form *dnsServerForm,
	body map[string]interface{},
	editIndex int,
	title, hint string,
	readOnly bool,
) {
	// Шаблонная запись (readOnly) сохранять нечего — её JSON только
	// читается, поэтому там просмотрщик, а не редактор.
	var jsonEditor fynewidget.JSONEditor
	var jsonViewer fynewidget.JSONView
	var jsonArea fyne.CanvasObject
	if readOnly {
		jsonViewer = fynewidget.NewJSONView("")
		jsonArea = jsonViewer.Object()
	} else {
		jsonEditor = fynewidget.NewJSONEditor("")
		jsonArea = jsonEditor.Object()
	}
	setJSONText := func(s string) {
		if jsonEditor != nil {
			jsonEditor.SetText(s)
		} else {
			jsonViewer.SetText(s)
		}
	}

	formOK := true
	if body != nil {
		formOK = form.Load(body)
	}

	// Текст JSON собирается из ФОРМЫ при переключении на вкладку — но
	// только пока пользователь сам его не правил: снимок формы поверх
	// живых правок JSON молча стирал их («заглянул на Настройки и
	// вернулся» — правки заменены). Правка JSON делает его источником
	// истины до конца сеанса окна.
	jsonDirty := false
	lastSyncedJSON := ""
	if jsonEditor != nil {
		jsonEditor.SetOnChanged(func(s string) {
			if s != lastSyncedJSON {
				jsonDirty = true
			}
		})
	}
	syncJSONFromForm := func() {
		if !formOK || jsonDirty {
			return
		}
		if b, err := json.MarshalIndent(form.Collect(), "", "  "); err == nil {
			lastSyncedJSON = string(b)
			setJSONText(lastSyncedJSON)
		}
	}
	if formOK {
		syncJSONFromForm()
	} else if body != nil {
		if b, err := json.MarshalIndent(body, "", "  "); err == nil {
			lastSyncedJSON = string(b)
			setJSONText(lastSyncedJSON)
		}
	}

	hintLabel := widget.NewLabel(hint)
	hintLabel.Wrapping = fyne.TextWrapWord

	wheel := components.NewWheelThrough()
	formBody := container.NewVBox(hintLabel)
	// SPEC 109: у шаблонной записи параметры — ЕДИНСТВЕННОЕ, что можно
	// менять. Прятать их за кнопку «Params» значит требовать лишний клик
	// ради того, за чем окно и открывают; тело же, наоборот, только
	// читается. Поэтому параметры идут сверху, до неизменяемых полей.
	if readOnly {
		if tag, _ := body["tag"].(string); tag != "" {
			if rows := dnsTemplateVarRows(p, tag, wheel); rows != nil {
				formBody.Add(rows)
				formBody.Add(widget.NewSeparator())
			}
		}
	}
	formBody.Add(wheel.Wrap(form.content))

	formScroll := container.NewVScroll(formBody)
	wheel.SetScroll(formScroll)
	formTab := container.NewTabItem(locale.T("Settings"), formScroll)
	jsonHint := widget.NewLabel(locale.T("The same entry as raw JSON, in sing-box dns.servers form. Types without a form are edited here."))
	jsonHint.Wrapping = fyne.TextWrapWord
	jsonTab := container.NewTabItem(locale.T("JSON"),
		container.NewBorder(jsonHint, nil, nil, nil, dnsServerDialogJSONArea(jsonArea)))

	var tabs *container.AppTabs
	if formOK {
		tabs = container.NewAppTabs(formTab, jsonTab)
	} else {
		// Тип без формы: только JSON, и сразу с пояснением почему.
		note := widget.NewLabel(locale.T("This server type has no form yet — edit it as JSON. The form covers udp, tcp, tls (DoT), https (DoH) and group."))
		note.Wrapping = fyne.TextWrapWord
		tabs = container.NewAppTabs(container.NewTabItem(
			locale.T("JSON"),
			container.NewBorder(note, nil, nil, nil, dnsServerDialogJSONArea(jsonArea))))
	}
	tabs.OnSelected = func(ti *container.TabItem) {
		if ti == jsonTab {
			syncJSONFromForm()
		}
	}

	// Отдельное окно, а не модальный диалог (как у правки DNS-правила,
	// dns_user_rules.go): диалог живёт внутри канвы родителя и не может
	// быть ни выше её, ни сдвинут. У формы сервера десяток полей, у группы
	// ещё и список участников — в модальном окне это упирается в потолок
	// визарда, а рядом с ним подсмотреть список серверов уже нельзя.
	controller := p.Controller()
	if controller == nil || controller.UIService == nil {
		return
	}
	editWin := controller.UIService.Application.NewWindow(title)
	if form != nil && form.detourSelect != nil {
		form.detourSelect.SetWindow(editWin)
	}

	if readOnly {
		form.SetReadOnly()
	}

	save := widget.NewButton(locale.T("Save"), func() {
		// readOnly-окно кнопки «Сохранить» не показывает (см. buttons ниже).
		if jsonEditor == nil {
			return
		}
		text := jsonEditor.Text()
		// С вкладки «Настройки» источник истины — форма: пользователь мог
		// не открывать JSON вовсе, и там лежал бы снимок начального
		// состояния.
		if formOK && tabs.Selected() == formTab {
			b, err := json.Marshal(form.Collect())
			if err != nil {
				dialog.ShowError(err, editWin)
				return
			}
			text = string(b)
		}
		if applyDNSServerJSON(p, editWin, text, editIndex) {
			editWin.Close()
		}
	})
	save.Importance = widget.HighImportance
	cancel := widget.NewButton(locale.T("Cancel"), func() {
		editWin.Close()
	})

	buttons := container.NewHBox(layout.NewSpacer(), cancel, save)
	if readOnly {
		// Шаблонная запись: сохранять нечего — тело живёт в шаблоне.
		// Правятся только её собственные параметры, и кнопка на них здесь
		// же, чтобы не искать её в списке.
		cancel.SetText(locale.T("Close"))
		buttons = container.NewHBox(layout.NewSpacer(), cancel)
	}
	fynewidget.SetWindowContent(editWin, container.NewBorder(nil, buttons, nil, nil, tabs))
	editWin.Resize(fyne.NewSize(660, 620))
	fynewidget.CenterOnScreen(editWin)
	p.HoldCloseWhileOpen(editWin)
	editWin.Show()
}

func showDNSServerEditor(p *wizardpresentation.WizardPresenter, w fyne.Window, index int) {
	if w == nil {
		w = p.DialogParent()
	}
	if w == nil {
		return
	}
	m := p.Model()
	if index < 0 || index >= len(m.DNSServers) {
		return
	}
	var cur map[string]interface{}
	_ = json.Unmarshal(m.DNSServers[index], &cur)
	// Шаблонная запись открывается ТЕМ ЖЕ окном, только в режиме чтения:
	// раньше она уходила в отдельный диалог с сырым JSON, и один и тот же
	// сервер выглядел формой у себя и текстом у шаблона.
	if wizardbusiness.DNSTagFromTemplate(m, dnsJSONStringField(cur, "tag")) {
		form := newDNSServerForm(p, dnsJSONStringField(cur, "tag"))
		// Подсказка по факту: обещать «Параметры» там, где их нет, значит
		// отправить пользователя искать кнопку, которой не будет.
		hint := locale.T("This server is declared by the template: its body is fixed. Toggle it on or off with the checkbox in the list.")
		if len(dnsServerVarsFor(p, dnsJSONStringField(cur, "tag"))) > 0 {
			hint = locale.T(dnsDialogViewHintParamsText)
		}
		showDNSServerDialog(p, w, form, cur, -1,
			locale.T("DNS server (from template)"), hint, true)
		return
	}
	form := newDNSServerForm(p, dnsJSONStringField(cur, "tag"))
	showDNSServerDialog(p, w, form, cur, index,
		locale.T("Edit DNS server"), locale.T("Edit the DNS server. Its tag is what rules and the DNS default refer to."), false)
}

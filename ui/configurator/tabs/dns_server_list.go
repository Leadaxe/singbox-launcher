// File dns_server_list.go — список DNS-серверов: подписи строк, включение и
// удаление, подсказки и каталог шаблона.
package tabs

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/build"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

func tooltipForDNSServerCheck(locked bool) string {
	if locked {
		return "This row comes from template config.dns: it cannot be edited, removed, or toggled here. The checkbox shows inclusion in the generated DNS config (from saved state / template); when included, dns_options for the same tag can override the skeleton body." // l10n-key
	}
	return "Include this server in the generated sing-box DNS config. Disabled servers stay in the list and in state; rules and Final must use enabled tags only." // l10n-key
}

func dnsServerSummaryFromInvalidRaw(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return locale.T("(invalid server JSON)")
	}
	const max = 64
	runes := []rune(s)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return s
}

// dnsVarValuesFor — значения, которые уедут в тело сервера tag (SPEC 129):
// переменные самого сервера — выбор из его записи, иначе умолчание для
// таргета модели; прочие имена — переменные шаблона (правки Settings поверх
// умолчаний). Те же правила, что у сборки (template.DNSServerVarValues):
// строка списка обязана показывать то, что реально уезжает в конфиг, а не
// служебное «@dns_ip».
func dnsVarValuesFor(m *wizardmodels.WizardModel, tag string) map[string]string {
	if m == nil || m.TemplateData == nil {
		return nil
	}
	td := m.TemplateData
	return wizardtemplate.DNSServerVarValues(td.DNSServerVars[tag], m.DNSTemplateVars[tag],
		td.Vars, m.SettingsVars, m.Target.Normalized())
}

// dnsResolvePlaceholder показывает ЗНАЧЕНИЕ переменной вместо её имени.
//
// Тела серверов UI берёт прямо из шаблона, где `@dns_ip` ещё не
// подставлен — подстановка живёт на пути сборки конфига. В строке списка
// пользователь должен видеть адрес, который реально уедет в конфиг, а не
// служебное имя переменной.
func dnsResolvePlaceholder(v string, vars map[string]string) string {
	if !strings.HasPrefix(v, "@") || vars == nil {
		return v
	}
	if val, ok := vars[strings.TrimPrefix(v, "@")]; ok && val != "" {
		return val
	}
	return v
}

func dnsServerSummaryFromObj(obj map[string]interface{}, vars map[string]string) string {
	if obj == nil {
		return locale.T("(invalid server JSON)")
	}
	tag := dnsJSONStringField(obj, "tag")
	typ := dnsJSONStringField(obj, "type")
	server := dnsResolvePlaceholder(dnsJSONStringField(obj, "server"), vars)
	if tag == "" {
		tag = locale.T("(no tag)")
	}
	var sum string
	if server != "" {
		sum = fmt.Sprintf("%s  ·  %s  ·  %s", tag, typ, server)
	} else {
		sum = fmt.Sprintf("%s  ·  %s", tag, typ)
	}
	if det := strings.TrimSpace(dnsResolvePlaceholder(dnsJSONStringField(obj, "detour"), vars)); det != "" {
		sum += " [" + det + "]"
	}
	return sum
}

// dnsGroupMembersSummary — состав группы строкой, где участники, которые в
// конфиг не попадут (liveTags — dnsConfigServerTags), зачёркнуты.
//
// Без этого включённая группа выглядит рабочей, а на сборке ужимается до
// тех, кто реально попал в конфиг (pruneDNSGroupMembers): «Shield DNS
// (multi-provider)» из девяти провайдеров молча превращался в одного.
// Зачёркивание показывает это на месте, до сборки.
//
// U+0336 (combining long stroke overlay) — зачёркивание символами, а не
// стилем: строка списка рисуется одним Label, отдельного стиля на кусок
// текста у него нет.
// dnsConfigServerTags — какие серверы списка попадут в конфиг (live) и какие
// группы сборка снимет пустыми (emptied) — SPEC 212. Сервер попадает в
// конфиг по правилу сборки (MergePresetsIntoDNS): включён, обязателен
// шаблону (`required`) или нужен DNS-опции правила маршрута (📎); серверы
// включённых пресетов — по их галке и условию пресета. Опустевшие группы
// считает сама сборка (build.EmptiedDNSGroups), вложенные тоже; они из live
// вычтены.
func dnsConfigServerTags(m *wizardmodels.WizardModel) (live, emptied map[string]bool) {
	live = map[string]bool{}
	if m == nil {
		return live, map[string]bool{}
	}
	var emitted []map[string]interface{}
	add := func(body map[string]interface{}, tag string) {
		if tag == "" || live[tag] {
			return
		}
		live[tag] = true
		emitted = append(emitted, map[string]interface{}{"tag": tag, "type": body["type"], "servers": body["servers"]})
	}
	for _, raw := range m.DNSServers {
		var obj map[string]interface{}
		if json.Unmarshal(raw, &obj) != nil {
			continue
		}
		tag := dnsJSONStringField(obj, "tag")
		if wizardbusiness.DNSServerWizardEnabledRaw(raw) || wizardbusiness.DNSTagLocked(m, tag) || len(ruleDNSServerUsers(m, tag)) > 0 {
			add(obj, tag)
		}
	}
	if m.TemplateData != nil {
		td := *m.TemplateData
		td.PresetNodes = wizardbusiness.PresetNodesForView(m)
		for _, srv := range build.ResolveDNS(buildShadowStateForResolve(m), &td, gatherTemplateVars(m), m.Target).Servers {
			if srv.Source != build.DNSSourcePreset || !srv.Active {
				continue
			}
			if srv.Enabled || len(ruleDNSServerUsers(m, srv.Tag)) > 0 {
				add(srv.Body, srv.Tag)
			}
		}
	}
	emptied = build.EmptiedDNSGroups(emitted)
	for tag := range emptied {
		delete(live, tag)
	}
	return live, emptied
}

// dnsGroupMembersAfterMarks — состав группы в виде, который дописывается к
// строке: после метки (🔒 ⚙ ⚠) двоеточие читалось бы как часть метки, там
// состав отделяется точкой, как остальные части строки.
func dnsGroupMembersAfterMarks(members, line string) string {
	if members == "" {
		return ""
	}
	for _, mark := range []string{"🔒", "⚙", "⚠", "📎"} {
		if strings.HasSuffix(line, mark) {
			return "  ·  " + strings.TrimPrefix(members, ":  ")
		}
	}
	return members
}

func dnsGroupMembersSummary(obj map[string]interface{}, liveTags map[string]bool) string {
	if obj == nil || obj["type"] != "group" {
		return ""
	}
	members, ok := obj["servers"].([]interface{})
	if !ok || len(members) == 0 {
		return ""
	}
	parts := make([]string, 0, len(members))
	for _, m := range members {
		tag, _ := m.(string)
		if tag == "" {
			continue
		}
		if liveTags[tag] {
			parts = append(parts, tag)
			continue
		}
		parts = append(parts, strikeThrough(tag))
	}
	if len(parts) == 0 {
		return ""
	}
	// Двоеточие, а не «→»: стрелки нет в шрифте Fyne по умолчанию, и она
	// рисуется квадратами-заглушками (та же ловушка, что с «→» в строках
	// DNS-правил).
	return ":  " + strings.Join(parts, ", ")
}

// strikeThrough зачёркивает строку комбинирующим символом.
// dnsCatalogPopupMaxRows / dnsCatalogPopupWidth — размер попапа каталога:
// строк без прокрутки и ширина (кнопка уже строки «описание · тег»).
const (
	dnsCatalogPopupMaxRows = 12
	dnsCatalogPopupWidth   = 440
)

// showDNSTemplateCatalogPopup — попап «Add from template» под кнопкой
// (SPEC 173): весь каталог шаблона компактными строками «описание · тег».
// Отсутствующий в списке сервер возвращается записью шаблона с его
// умолчаниями; сервер, который уже в списке (справа — «in list»),
// добавляется копией — своим сервером с телом, которое он эмитит сейчас, и
// сразу открывается редактором. Попап — плоский widget.List, как у выбора
// detour.
func showDNSTemplateCatalogPopup(presenter *wizardpresentation.WizardPresenter, win fyne.Window, anchor fyne.CanvasObject) {
	if win == nil {
		return
	}
	choices := wizardbusiness.DNSTemplateCatalog(presenter.Model())
	if len(choices) == 0 {
		return
	}
	var popup *widget.PopUp
	list := widget.NewList(
		func() int { return len(choices) },
		func() fyne.CanvasObject {
			label := widget.NewLabel("")
			label.Truncation = fyne.TextTruncateEllipsis
			mark := widget.NewLabel("")
			mark.Importance = widget.LowImportance
			return container.NewBorder(nil, nil, nil, mark, label)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(choices) {
				return
			}
			c := choices[id]
			row := obj.(*fyne.Container)
			label := row.Objects[0].(*widget.Label)
			mark := row.Objects[1].(*widget.Label)
			text := c.Title
			if text != c.Tag {
				text += " · " + c.Tag
			}
			label.SetText(text)
			if c.Listed {
				mark.SetText(locale.T("in list · copy"))
			} else {
				mark.SetText("")
			}
		},
	)
	list.OnSelected = func(id widget.ListItemID) {
		list.Unselect(id)
		if id < 0 || id >= len(choices) {
			return
		}
		popup.Hide()
		c := choices[id]
		m := presenter.Model()
		if !c.Listed {
			if wizardbusiness.AddDNSTemplateServer(m, c.Tag) {
				presenter.MarkAsChanged()
				presenter.RefreshDNSListAndSelects()
			}
			return
		}
		idx, ok := wizardbusiness.DNSTemplateServerCopy(m, c.Tag)
		if !ok {
			return
		}
		presenter.MarkAsChanged()
		presenter.RefreshDNSListAndSelects()
		showDNSServerEditor(presenter, win, idx)
	}

	popup = widget.NewPopUp(list, win.Canvas())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(anchor)
	pos.Y += anchor.Size().Height
	pad := theme.Padding()
	rowH := list.CreateItem().MinSize().Height + pad
	n := len(choices)
	if n > dnsCatalogPopupMaxRows {
		n = dnsCatalogPopupMaxRows
	}
	h := float32(n)*rowH + pad
	if room := win.Canvas().Size().Height - pos.Y - pad; room > rowH && h > room {
		h = room
	}
	w := float32(dnsCatalogPopupWidth)
	// Попап прижат правым краем к кнопке: она стоит у правого края вкладки.
	if x := pos.X + anchor.Size().Width - w; x > 0 {
		pos.X = x
	}
	popup.Resize(fyne.NewSize(w, h))
	popup.ShowAtPosition(pos)
}

// dnsLockedHintDuration — сколько висит подсказка о запертой галке.
const dnsLockedHintDuration = 3 * time.Second

// showDNSLockedHint — лёгкая подсказка под объектом (не модальная, без
// кнопок, сама прячется): галка используемого сервера не снялась, и
// пользователь должен узнать почему — как SnackBar у LxBox.
func showDNSLockedHint(win fyne.Window, anchor fyne.CanvasObject, text string) {
	if win == nil || anchor == nil {
		return
	}
	label := widget.NewLabel(text)
	pop := widget.NewPopUp(label, win.Canvas())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(anchor)
	pos.Y += anchor.Size().Height
	pop.ShowAtPosition(pos)
	go func() {
		<-time.After(dnsLockedHintDuration)
		fyne.Do(pop.Hide)
	}()
}

// dnsUsedByText — подсказка «кто держит сервер» по `used_by` удерживающей
// ссылки (state.DNSServerHolders, словарь контракта).
func dnsUsedByText(usedBy string) string {
	kind, src := usedBy, ""
	if i := strings.Index(usedBy, ":"); i >= 0 {
		kind, src = usedBy[:i], usedBy[i+1:]
	}
	switch kind {
	case "required":
		return locale.T("Required by the template: it cannot be deleted.")
	case "final":
		return locale.T("Used by the Final DNS setting: pick another server there to delete this one.")
	case "default_domain_resolver":
		return locale.T("Used by the default domain resolver: pick another server there to delete this one.")
	case "dns_rule":
		return locale.T("Used by a DNS rule: change or remove the rule to delete this server.")
	case "rule":
		return fmt.Sprintf(locale.T("Used by the DNS option of routing rule \"%s\": change it to delete this server."), src)
	case "group":
		return fmt.Sprintf(locale.T("Used by DNS group \"%s\": delete the group first."), src)
	case "server":
		return fmt.Sprintf(locale.T("Used as the domain resolver of DNS server \"%s\": delete that server first."), src)
	case "preset":
		return fmt.Sprintf(locale.T("Used by preset \"%s\": change its DNS server or turn it off to delete this one."), src)
	default:
		return fmt.Sprintf(locale.T("Used by %s."), usedBy)
	}
}

func strikeThrough(s string) string {
	var b strings.Builder
	for _, r := range s {
		b.WriteRune(r)
		b.WriteRune('\u0336')
	}
	return b.String()
}

// dnsEnabledByTag — карта «тег → включён» по текущему списку серверов.
func dnsEnabledByTag(servers []json.RawMessage) map[string]bool {
	out := make(map[string]bool, len(servers))
	for _, raw := range servers {
		var o map[string]interface{}
		if json.Unmarshal(raw, &o) != nil {
			continue
		}
		tag, _ := o["tag"].(string)
		if tag == "" {
			continue
		}
		en := true
		if v, has := o["enabled"].(bool); has {
			en = v
		}
		out[tag] = en
	}
	return out
}

// dnsJSONStringField reads a string-like value from unmarshaled JSON (tag/type/server are strings in sing-box).

// setDNSServerEnabledAt переключает сервер. Возвращает true, если вместе с
// ним изменились ДРУГИЕ строки списка (включение группы включает её
// участников) — тогда вызывающий обязан перестроить список, а не только
// обновить селекты: иначе галки участников стоят в модели, но не на экране.
func setDNSServerEnabledAt(p *wizardpresentation.WizardPresenter, index int, enabled bool) bool {
	mod := p.Model()
	if index < 0 || index >= len(mod.DNSServers) {
		return false
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(mod.DNSServers[index], &obj); err != nil {
		return false
	}
	obj["enabled"] = enabled
	b, err := json.Marshal(obj)
	if err != nil {
		return false
	}
	mod.DNSServers[index] = json.RawMessage(b)
	p.MarkAsChanged()

	// SPEC 053: параллельно пишем override в model.DNSTemplateOverrides по tag'у.
	// На Save синхронизируется в state.DNS.TemplateServers через SyncDNSToStateV6.
	// Если у юзера есть preset-ref'ы → save переключится на v6, и override повлияет
	// через MergePresetsIntoDNS на финальный config.json::dns.servers[].
	if tag, ok := obj["tag"].(string); ok && tag != "" {
		if mod.DNSTemplateOverrides == nil {
			mod.DNSTemplateOverrides = make(map[string]bool)
		}
		mod.DNSTemplateOverrides[tag] = enabled
	}

	// SPEC 109: включение ГРУППЫ включает её участников.
	//
	// Группа опрашивает участников по тегу, а выключенный сервер в конфиг не
	// эмитится вовсе. Включённая группа с выключенными участниками — это
	// либо отвергнутый конфиг («dependency[x] not found»), либо, после
	// чистки состава, группа из одного случайно включённого сервера. Ни то
	// ни другое пользователь не имел в виду, ставя галку на «Shield DNS
	// (multi-provider)».
	//
	// Выключение группы участников НЕ трогает: они могли быть нужны сами по
	// себе, и снимать их за пользователя — потеря его настройки.
	if enabled && obj["type"] == "group" {
		return enableDNSGroupMembers(p, mod, obj)
	}
	return false
}

// dnsServerInAnyGroup — тег перечислен в составе хотя бы одной группы списка
// или включённого пресета: её строка показывает состав и пустоту.
func dnsServerInAnyGroup(m *wizardmodels.WizardModel, tag string) bool {
	if m == nil || tag == "" {
		return false
	}
	lists := func(body map[string]interface{}) bool {
		if body == nil || body["type"] != "group" {
			return false
		}
		members, _ := body["servers"].([]interface{})
		for _, member := range members {
			if s, _ := member.(string); s == tag {
				return true
			}
		}
		return false
	}
	for _, raw := range m.DNSServers {
		var obj map[string]interface{}
		if json.Unmarshal(raw, &obj) == nil && lists(obj) {
			return true
		}
	}
	if m.TemplateData == nil {
		return false
	}
	td := *m.TemplateData
	td.PresetNodes = wizardbusiness.PresetNodesForView(m)
	for _, srv := range build.ResolveDNS(buildShadowStateForResolve(m), &td, gatherTemplateVars(m), m.Target).Servers {
		if srv.Source == build.DNSSourcePreset && srv.Active && lists(srv.Body) {
			return true
		}
	}
	return false
}

// enableDNSGroupMembers включает серверы, перечисленные в составе группы.
func enableDNSGroupMembers(p *wizardpresentation.WizardPresenter, mod *wizardmodels.WizardModel, group map[string]interface{}) bool {
	members, ok := group["servers"].([]interface{})
	if !ok || len(members) == 0 {
		return false
	}
	changed := false
	want := make(map[string]bool, len(members))
	for _, m := range members {
		if tag, ok := m.(string); ok && tag != "" {
			want[tag] = true
		}
	}
	for i, raw := range mod.DNSServers {
		var srv map[string]interface{}
		if json.Unmarshal(raw, &srv) != nil {
			continue
		}
		tag, _ := srv["tag"].(string)
		if tag == "" || !want[tag] {
			continue
		}
		if en, has := srv["enabled"].(bool); has && en {
			continue // уже включён
		}
		srv["enabled"] = true
		if b, err := json.Marshal(srv); err == nil {
			mod.DNSServers[i] = json.RawMessage(b)
		}
		if mod.DNSTemplateOverrides == nil {
			mod.DNSTemplateOverrides = make(map[string]bool)
		}
		mod.DNSTemplateOverrides[tag] = true
		changed = true
	}
	if changed {
		p.MarkAsChanged()
	}
	return changed
}

func dnsJSONStringField(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case fmt.Stringer:
		return strings.TrimSpace(t.String())
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func uniqueDNSTag(presenter *wizardpresentation.WizardPresenter) string {
	used := make(map[string]struct{})
	for _, raw := range presenter.Model().DNSServers {
		var o map[string]interface{}
		if json.Unmarshal(raw, &o) == nil {
			if t, ok := o["tag"].(string); ok {
				used[strings.TrimSpace(t)] = struct{}{}
			}
		}
	}
	for n := 1; n < 1000; n++ {
		candidate := fmt.Sprintf("dns_%d", n)
		if _, ok := used[candidate]; !ok {
			return candidate
		}
	}
	return "dns_new"
}

func deleteDNSServerAt(p *wizardpresentation.WizardPresenter, index int) {
	m := p.Model()
	if index < 0 || index >= len(m.DNSServers) {
		return
	}
	var deleted map[string]interface{}
	_ = json.Unmarshal(m.DNSServers[index], &deleted)
	delTag := dnsJSONStringField(deleted, "tag")
	// SPEC 173: шаблонный сервер удаляется, кроме `required` (удерживаемый
	// ссылкой отсекает кнопка: она недоступна).
	fromTemplate := wizardbusiness.DNSTagFromTemplate(m, delTag)
	if fromTemplate && wizardbusiness.DNSTagLocked(m, delTag) {
		return
	}
	m.DNSServers = append(m.DNSServers[:index], m.DNSServers[index+1:]...)
	if fromTemplate {
		wizardbusiness.ForgetDNSTemplateServer(m, delTag)
	}

	tags := wizardbusiness.DNSEnabledTagOptions(m)
	if delTag == m.DNSFinal && len(tags) > 0 {
		m.DNSFinal = tags[0]
	} else if len(tags) == 0 {
		m.DNSFinal = ""
	}
	if delTag == m.DefaultDomainResolver {
		m.DefaultDomainResolver = ""
		m.DefaultDomainResolverUnset = true
	}
	p.MarkAsChanged()
}

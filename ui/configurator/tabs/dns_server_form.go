// File dns_server_form.go — формы DNS-серверов (SPEC 109, фаза 1).
//
// До этого сервер добавлялся ТОЛЬКО написанием JSON: пустое поле и одна из
// двух заготовок, всё остальное — по памяти (порт, путь DoH, tls.server_name,
// domain_resolver, detour). Ядро поддерживает двенадцать типов, форм не было
// ни для одного.
//
// Формы покрывают восемь типов, осмысленных для пользователя: udp, tcp, tls
// (DoT), https (DoH), quic (DoQ), h3 (DoH3), group и tailscale (MagicDNS
// узла tailnet, SPEC 122). DoQ и DoH3 — как в LxBox (§411): DoQ устроен как
// DoT (порт 853, SNI), DoH3 — как DoH (порт 443, путь, SNI).
// Прочие (hosts, fakeip, dhcp, legacy*) правятся на вкладке JSON —
// она остаётся запасным путём, как у Направления, иначе типы без формы
// стали бы недоступны.
//
// Форма собирает map и отдаёт его в applyDNSServerJSON — тот же путь, что у
// ручного JSON. Второй путь записи означал бы вторую реализацию проверок
// (уникальность тега, блокировка шаблонных записей).
package tabs

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	"singbox-launcher/ui/configurator/treepick"
)

// Типы DNS-серверов, для которых есть форма (constant/dns.go ядра).
const (
	dnsTypeUDP   = "udp"
	dnsTypeTCP   = "tcp"
	dnsTypeTLS   = "tls"
	dnsTypeHTTPS = "https"
	dnsTypeQUIC  = "quic"
	dnsTypeH3    = "h3"
	dnsTypeGroup = "group"
	// SPEC 122: MagicDNS узла tailnet. Полей всего два — ссылка на узел
	// (endpoint) и галка «спрашивать и обычные резолверы»; адреса и порта
	// у него нет вовсе, за него ходит tsnet.
	dnsTypeTailscale = "tailscale"
)

// dnsFormTypes — порядок в выпадающем списке: от простого к составному.
var dnsFormTypes = []string{dnsTypeUDP, dnsTypeTCP, dnsTypeTLS, dnsTypeHTTPS, dnsTypeQUIC, dnsTypeH3, dnsTypeGroup, dnsTypeTailscale}

// dnsDefaultPort — порт по умолчанию для типа. Пользователь его почти
// никогда не меняет, но подставить обязаны: сервер без порта ядро
// отвергает.
func dnsDefaultPort(typ string) int {
	switch typ {
	case dnsTypeTLS, dnsTypeQUIC:
		return 853
	case dnsTypeHTTPS, dnsTypeH3:
		return 443
	default:
		return 53
	}
}

// dnsTypeHasTLS — тип шифрованный, у него есть tls.server_name.
func dnsTypeHasTLS(typ string) bool {
	switch typ {
	case dnsTypeTLS, dnsTypeHTTPS, dnsTypeQUIC, dnsTypeH3:
		return true
	}
	return false
}

// dnsTypeHasPath — у типа есть HTTP-путь (/dns-query): DoH и DoH3.
func dnsTypeHasPath(typ string) bool {
	return typ == dnsTypeHTTPS || typ == dnsTypeH3
}

// dnsNoDetour — подпись пункта «без детура» в списке Направлений.
func dnsNoDetour() string { return locale.T("(none)") }

// dnsServerForm — виджеты формы и её текущий тип.
type dnsServerForm struct {
	typeSelect     *widget.Select
	tagEntry       *widget.Entry
	serverEntry    *widget.Entry
	portEntry      *widget.Entry
	pathEntry      *widget.Entry
	sniEntry       *widget.Entry
	detourSelect   *treepick.Picker
	resolverSelect *widget.Select

	// Группа: участники — не текстовое поле, а список выбранных тегов с
	// кнопкой «+». Вписывать тег руками так же неверно, как вписывать
	// детур: имена приходят из шаблона и подписок, пользователь их не
	// сочиняет, а опечатка даёт ссылку в никуда.
	members       []string
	membersBox    *fyne.Container
	membersAddBtn *widget.Button
	membersAddRow *fyne.Container
	modeSelect    *widget.Select
	errorTTLEntry *widget.Entry
	winTTLEntry   *widget.Entry

	// Tailscale: ссылка на узел tailnet и галка резолверов по умолчанию.
	// endpointSelect — когда пул узлов знает хотя бы один узел схемы;
	// endpointEntry — когда не знает (пул не построен либо узлов нет):
	// поле выбора без вариантов не даёт ввести тег вовсе.
	endpointSelect  *widget.Select
	endpointEntry   *widget.Entry
	endpointWidget  fyne.CanvasObject
	acceptDefaultRs *widget.Check

	rows    map[string]fyne.CanvasObject
	content *fyne.Container

	// base — тело сервера, загруженное в форму. Collect начинает С НЕГО и
	// перекрывает только поля, которыми форма управляет: сборка «с нуля»
	// молча теряла всё, чего форма не знает, — enabled (выключенный сервер
	// включался самим фактом Save), description, domain_strategy,
	// tls.insecure и любые прочие поля sing-box.
	base map[string]interface{}

	// varValues — значения переменных сервера (SPEC 129: его запись поверх
	// умолчаний объявления). Тело сервера приходит сырым, с `@dns_ip` вместо
	// адреса: подстановка живёт на пути сборки конфига. В форме пользователь
	// должен видеть значение — то же, что и в строке списка.
	//
	// Подстановка односторонняя, только для показа: записи с переменными —
	// шаблонные, а они открываются в режиме чтения и не сохраняются. Если
	// когда-нибудь такую запись дадут править, Collect() запишет уже
	// подставленное значение и потеряет связь с переменной — тогда сюда
	// понадобится обратное отображение «значение → @имя».
	varValues map[string]string

	// enabledByTag — включённость серверов на момент открытия окна. Нужна,
	// чтобы вычеркнуть в составе тех, кто выключен: они не попадут в конфиг
	// (pruneDNSGroupMembers их отбросит), и группа окажется уже, чем
	// выглядит. Убирать их из состава за пользователя нельзя — он мог
	// выключить сервер временно.
	enabledByTag map[string]bool

	// readOnly — форма показывает шаблонную запись: поля заблокированы, у
	// участников группы нет кнопки удаления.
	readOnly bool

	// applying — правка идёт из кода. Без флага programmatic SetSelected
	// вызвал бы OnChanged, тот — перестроение формы, и она ушла бы в
	// рекурсию (ловушка SPEC 104).
	applying bool
}

// newDNSServerForm собирает форму. selfTag исключается из списка резолверов
// (сервер, резолвящий собственное имя, вешает старт).
func newDNSServerForm(p *wizardpresentation.WizardPresenter, selfTag string) *dnsServerForm {
	f := &dnsServerForm{
		rows:         map[string]fyne.CanvasObject{},
		enabledByTag: dnsEnabledByTag(p.Model().DNSServers),
		varValues:    dnsVarValuesFor(p.Model(), selfTag),
	}

	f.typeSelect = widget.NewSelect(dnsFormTypes, nil)
	f.tagEntry = widget.NewEntry()
	f.tagEntry.SetPlaceHolder("my-dns") // l10n-exempt: sample tag
	f.serverEntry = widget.NewEntry()
	f.serverEntry.SetPlaceHolder("1.1.1.1")
	f.portEntry = widget.NewEntry()
	f.pathEntry = widget.NewEntry()
	f.pathEntry.SetPlaceHolder("/dns-query") // l10n-exempt: wire path
	f.sniEntry = widget.NewEntry()
	f.sniEntry.SetPlaceHolder("cloudflare-dns.com") // l10n-exempt: sample host

	// Детур — тот же список, что цель правила: без групп подписок (SPEC 108)
	// и без парных auto-групп (SPEC 104). Писать тег руками пользователь не
	// обязан — в правилах он его выбирает.
	// SPEC 205: и корневые узлы — в свёрнутой ветке Servers. Окно попапа
	// выдаёт showDNSServerDialog (окно правки создаётся после формы).
	f.detourSelect = treepick.New(nil, dnsNoDetour())
	f.detourSelect.Title = locale.T("Detour")
	f.detourSelect.SetOptions(wizardbusiness.GetRuleTargetOptions(p.Model()), dnsNoDetour(),
		wizardbusiness.RuleTargetChoices(p.Model()))

	f.resolverSelect = widget.NewSelect(
		append([]string{dnsNoDetour()}, dnsResolverCandidates(p, selfTag)...), nil)
	f.resolverSelect.SetSelected(dnsNoDetour())

	f.membersBox = container.NewVBox()
	f.membersAddBtn = widget.NewButtonWithIcon(locale.T("Add member"), theme.ContentAddIcon(), func() {
		f.pickMember(p, selfTag)
	})
	f.modeSelect = widget.NewSelect([]string{"fastest", "random"}, nil)
	f.modeSelect.SetSelected("fastest")
	f.errorTTLEntry = widget.NewEntry()
	f.errorTTLEntry.SetPlaceHolder("5m") // l10n-exempt: duration literal
	f.winTTLEntry = widget.NewEntry()
	f.winTTLEntry.SetPlaceHolder("5m") // l10n-exempt: duration literal

	f.rows["server"] = dnsFormRow(locale.T("Address"), f.serverEntry)
	f.rows["port"] = dnsFormRow(locale.T("Port"), f.portEntry)
	f.rows["path"] = dnsFormRow(locale.T("Path"), f.pathEntry)
	f.rows["sni"] = dnsFormRow(locale.T("TLS server name (SNI)"), f.sniEntry)
	f.rows["detour"] = dnsFormRow(locale.T("Direction"), f.detourSelect.Widget())
	f.rows["resolver"] = dnsFormRow(locale.T("Resolve name via"), f.resolverSelect)
	// Кнопка «+» лежит отдельным объектом: в режиме чтения она не гасится,
	// а убирается совсем — погашенная кнопка занимает строку и предлагает
	// действие, которого нет.
	f.membersAddRow = container.NewHBox(f.membersAddBtn)
	f.rows["members"] = dnsFormRow(locale.T("Members"),
		container.NewVBox(f.membersBox, f.membersAddRow))
	// Tailscale: endpoint — тег УЗЛА, а не DNS-сервера, поэтому список
	// берётся из пула узлов, а не из model.DNSServers.
	tsTags := wizardbusiness.TailscaleEndpointTags(p.Model())
	if len(tsTags) > 0 {
		f.endpointSelect = widget.NewSelect(tsTags, func(string) {})
		f.endpointWidget = f.endpointSelect
	} else {
		f.endpointEntry = widget.NewEntry()
		f.endpointEntry.SetPlaceHolder("tailscale") // l10n-exempt: sample tag
		f.endpointWidget = f.endpointEntry
	}
	f.acceptDefaultRs = widget.NewCheck(locale.T("Also use the system resolvers"), nil)
	f.rows["endpoint"] = dnsFormRow(locale.T("Tailnet node"), f.endpointWidget)
	f.rows["accept_default_resolvers"] = dnsFormRow("", f.acceptDefaultRs)

	f.rows["mode"] = dnsFormRow(locale.T("Mode"), f.modeSelect)
	f.rows["error_ttl"] = dnsFormRow(locale.T("Error TTL"), f.errorTTLEntry)
	f.rows["win_ttl"] = dnsFormRow(locale.T("Win TTL"), f.winTTLEntry)

	f.rows["type"] = dnsFormRow(locale.T("Type"), f.typeSelect)
	f.rows["tag"] = dnsFormRow(locale.T("Tag"), f.tagEntry)

	f.content = container.NewVBox(
		f.rows["type"],
		f.rows["tag"],
		f.rows["server"], f.rows["port"], f.rows["path"], f.rows["sni"],
		f.rows["detour"], f.rows["resolver"],
		f.rows["members"], f.rows["mode"], f.rows["error_ttl"], f.rows["win_ttl"],
		f.rows["endpoint"], f.rows["accept_default_resolvers"],
	)

	// Обработчик ПОСЛЕ установки значения.
	f.typeSelect.SetSelected(dnsTypeUDP)
	f.syncRows()
	f.typeSelect.OnChanged = func(string) {
		if f.applying {
			return
		}
		f.portEntry.SetText(strconv.Itoa(dnsDefaultPort(f.typeSelect.Selected)))
		f.syncRows()
	}
	f.portEntry.SetText(strconv.Itoa(dnsDefaultPort(dnsTypeUDP)))

	return f
}

// syncRows показывает поля, осмысленные для текущего типа.
func (f *dnsServerForm) syncRows() {
	typ := f.typeSelect.Selected
	group := typ == dnsTypeGroup
	// Узел tailnet ходит в сеть сам (tsnet), поэтому адреса, порта, пути,
	// детура и резолвера у него нет — как у группы, но по другой причине.
	tailscale := typ == dnsTypeTailscale
	plain := !group && !tailscale
	tlsLike := dnsTypeHasTLS(typ)

	show := func(key string, on bool) {
		if o := f.rows[key]; o != nil {
			if on {
				o.Show()
			} else {
				o.Hide()
			}
		}
	}
	show("server", plain)
	show("port", plain)
	show("path", dnsTypeHasPath(typ))
	show("sni", tlsLike)
	// Группа не ходит в сеть — ходят её участники, и каждый своим детуром.
	// Детур на самой группе ядро не применяет; поле здесь означало бы
	// настройку, которая ничего не делает (частность перенесена из LxBox,
	// задача 319).
	show("detour", plain)
	show("resolver", plain)
	show("endpoint", tailscale)
	show("accept_default_resolvers", tailscale)
	show("members", group)
	show("mode", group)
	show("error_ttl", group)
	show("win_ttl", group)
	f.content.Refresh()
}

// SetReadOnly блокирует поля формы, оставляя их читаемыми.
//
// «Тело править нельзя» не значит «показывать нечем»: у шаблонной записи те
// же адрес, порт, канал и резолвер, и пользователь вправе увидеть их в том
// же виде, что у своей. Иначе один и тот же сервер выглядит формой у себя и
// сырым JSON у шаблона — а разница между ними только в том, кто владелец.
func (f *dnsServerForm) SetReadOnly() {
	f.readOnly = true

	// Значения показываем обычными Label, а не гашёными виджетами:
	// Disable() у Fyne приглушает текст до нечитаемого на тёмной теме —
	// «только для чтения» превращалось в «не разобрать, что написано».
	// Label берёт цвет обычного текста и остаётся выделяемым глазом.
	replace := func(key string, value string) {
		row, ok := f.rows[key]
		if !ok || row == nil {
			return
		}
		border, ok := row.(*fyne.Container)
		if !ok || len(border.Objects) == 0 {
			return
		}
		if value == "" {
			value = "—"
		}
		lbl := widget.NewLabel(value)
		lbl.Wrapping = fyne.TextWrapWord
		// Objects[0] у Border — центральный объект (само поле).
		border.Objects[0] = lbl
		border.Refresh()
	}

	replace("server", f.serverEntry.Text)
	replace("port", f.portEntry.Text)
	replace("path", f.pathEntry.Text)
	replace("sni", f.sniEntry.Text)
	replace("detour", pickerSelectedOrDash(f.detourSelect))
	replace("resolver", selectedOrDash(f.resolverSelect))
	replace("mode", selectedOrDash(f.modeSelect))
	replace("error_ttl", f.errorTTLEntry.Text)
	replace("win_ttl", f.winTTLEntry.Text)

	replace("endpoint", f.endpointValue())

	replace("type", f.typeSelect.Selected)
	replace("tag", f.tagEntry.Text)
	if f.acceptDefaultRs != nil {
		f.acceptDefaultRs.Disable()
	}
	if f.membersAddRow != nil {
		f.membersAddRow.Hide()
	}

	f.rebuildMembers()
}

// endpointValue — текущая ссылка на узел tailnet из того виджета, который
// форма построила (список либо поле).
func (f *dnsServerForm) endpointValue() string {
	if f.endpointSelect != nil {
		return strings.TrimSpace(f.endpointSelect.Selected)
	}
	if f.endpointEntry != nil {
		return strings.TrimSpace(f.endpointEntry.Text)
	}
	return ""
}

// dnsSelectHasOption — есть ли значение среди вариантов списка.
func dnsSelectHasOption(sel *widget.Select, want string) bool {
	if sel == nil {
		return false
	}
	for _, o := range sel.Options {
		if o == want {
			return true
		}
	}
	return false
}

// selectedOrDash — выбранное значение списка либо прочерк.
// pickerSelectedOrDash — то же для пикера с ветками.
func pickerSelectedOrDash(p *treepick.Picker) string {
	if p == nil || p.Selected() == "" || p.Selected() == dnsNoDetour() {
		return ""
	}
	return p.Selected()
}

func selectedOrDash(sel *widget.Select) string {
	if sel == nil || sel.Selected == "" || sel.Selected == dnsNoDetour() {
		return ""
	}
	return sel.Selected
}

// Load заполняет форму из тела сервера. Возвращает false, если тип не
// покрыт формой — тогда вызывающий показывает только вкладку JSON.
func (f *dnsServerForm) Load(obj map[string]interface{}) bool {
	typ := dnsJSONStringField(obj, "type")
	if typ == "" {
		typ = dnsTypeUDP
	}
	known := false
	for _, t := range dnsFormTypes {
		if t == typ {
			known = true
			break
		}
	}
	if !known {
		return false
	}

	f.applying = true
	defer func() { f.applying = false }()

	f.base = dnsDeepCopyMap(obj)

	f.typeSelect.SetSelected(typ)
	f.tagEntry.SetText(dnsJSONStringField(obj, "tag"))
	f.serverEntry.SetText(dnsResolvePlaceholder(dnsJSONStringField(obj, "server"), f.varValues))
	if n, ok := dnsJSONNumberField(obj, "server_port"); ok {
		f.portEntry.SetText(strconv.Itoa(n))
	} else {
		f.portEntry.SetText(strconv.Itoa(dnsDefaultPort(typ)))
	}
	f.pathEntry.SetText(dnsResolvePlaceholder(dnsJSONStringField(obj, "path"), f.varValues))
	if tlsObj, ok := obj["tls"].(map[string]interface{}); ok {
		f.sniEntry.SetText(dnsJSONStringField(tlsObj, "server_name"))
	} else {
		f.sniEntry.SetText("")
	}
	f.detourSelect.SetSelected(orNone(dnsResolvePlaceholder(dnsJSONStringField(obj, "detour"), f.varValues)))
	// Тега может не быть среди предлагаемых (группа, сервер пресета): Select
	// молча не выбрал бы его, и Save стёр бы настройку.
	resolver := orNone(dnsResolvePlaceholder(dnsResolverField(obj), f.varValues))
	if !dnsSelectHasOption(f.resolverSelect, resolver) {
		f.resolverSelect.Options = append(append([]string(nil), f.resolverSelect.Options...), resolver)
		f.resolverSelect.Refresh()
	}
	f.resolverSelect.SetSelected(resolver)

	f.setMembers(dnsJSONStringList(obj, "servers"))
	if m := dnsJSONStringField(obj, "mode"); m != "" {
		f.modeSelect.SetSelected(m)
	}
	f.errorTTLEntry.SetText(dnsJSONStringField(obj, "error_ttl"))
	f.winTTLEntry.SetText(dnsJSONStringField(obj, "win_ttl"))

	// SPEC 122: ссылка на узел tailnet. Тег, которого пул не знает (узел
	// выключен или ещё не разобран), НЕ теряется — Select с таким значением
	// показал бы пусто, а Collect записал бы пустую ссылку; поэтому чужой
	// тег дописывается в варианты как есть.
	ep := dnsJSONStringField(obj, "endpoint")
	if f.endpointSelect != nil {
		if ep == "" {
			// Пустую ссылку в Select не пишем: значения нет среди вариантов,
			// и Fyne на этом ругается в лог. Список остаётся невыбранным.
			f.endpointSelect.ClearSelected()
		} else {
			if !dnsSelectHasOption(f.endpointSelect, ep) {
				f.endpointSelect.Options = append(append([]string(nil), f.endpointSelect.Options...), ep)
				f.endpointSelect.Refresh()
			}
			f.endpointSelect.SetSelected(ep)
		}
	} else if f.endpointEntry != nil {
		f.endpointEntry.SetText(ep)
	}
	accept, _ := obj["accept_default_resolvers"].(bool)
	if f.acceptDefaultRs != nil {
		f.acceptDefaultRs.SetChecked(accept)
	}

	f.syncRows()
	return true
}

// Collect собирает тело сервера из формы.
//
// Незаполненные поля НЕ пишутся: ядро подставляет свои умолчания, а пустая
// строка в `path` или `domain_resolver` — не «по умолчанию», а явное пустое
// значение, на котором конфиг ломается.
func (f *dnsServerForm) Collect() map[string]interface{} {
	typ := f.typeSelect.Selected

	// База — загруженное тело за вычетом управляемых формой ключей: их
	// заново решает форма, остальное переживает правку нетронутым.
	out := dnsDeepCopyMap(f.base)
	for _, k := range []string{
		"type", "tag", "server", "server_port", "path",
		"detour", "domain_resolver", "servers", "mode", "error_ttl", "win_ttl",
		// SPEC 122: ключи tailscale тоже управляемые — иначе смена типа
		// оставила бы `endpoint` на udp-сервере, и ядро отвергло бы конфиг.
		"endpoint", "accept_default_resolvers",
	} {
		delete(out, k)
	}
	out["type"] = typ
	out["tag"] = strings.TrimSpace(f.tagEntry.Text)

	// tls: форма управляет только server_name — прочие ключи (insecure,
	// alpn) сохраняются.
	baseTLS, _ := out["tls"].(map[string]interface{})
	delete(out, "tls")
	setTLS := func(sni string) {
		tls := baseTLS
		if tls == nil {
			tls = map[string]interface{}{}
		}
		if sni != "" {
			tls["server_name"] = sni
		} else {
			delete(tls, "server_name")
		}
		if len(tls) > 0 {
			out["tls"] = tls
		}
	}

	if typ == dnsTypeTailscale {
		putIfSet(out, "endpoint", f.endpointValue())
		// Галка пишется только когда включена: false — это и есть дефолт
		// ядра, и явный false в теле ничего не меняет, кроме шума.
		if f.acceptDefaultRs != nil && f.acceptDefaultRs.Checked {
			out["accept_default_resolvers"] = true
		}
		return out
	}

	if typ == dnsTypeGroup {
		out["servers"] = append([]string(nil), f.members...)
		if m := f.modeSelect.Selected; m != "" {
			out["mode"] = m
		}
		putIfSet(out, "error_ttl", f.errorTTLEntry.Text)
		putIfSet(out, "win_ttl", f.winTTLEntry.Text)
		return out
	}

	putIfSet(out, "server", f.serverEntry.Text)
	if n, err := strconv.Atoi(strings.TrimSpace(f.portEntry.Text)); err == nil && n > 0 {
		out["server_port"] = n
	}
	if dnsTypeHasPath(typ) {
		putIfSet(out, "path", f.pathEntry.Text)
	}
	if dnsTypeHasTLS(typ) {
		setTLS(strings.TrimSpace(f.sniEntry.Text))
	}
	if d := f.detourSelect.Selected(); d != "" && d != dnsNoDetour() {
		out["detour"] = d
	}
	if r := f.resolverSelect.Selected; r != "" && r != dnsNoDetour() {
		// Объектная форма `{"server": "тег", …}` остаётся объектом: остальные
		// её ключи форма не показывает и терять не должна.
		if obj, ok := f.base["domain_resolver"].(map[string]interface{}); ok {
			kept := dnsDeepCopyMap(obj)
			kept["server"] = r
			out["domain_resolver"] = kept
		} else {
			out["domain_resolver"] = r
		}
	}
	return out
}

// dnsResolverField — тег из `domain_resolver`: значение бывает строкой и
// объектом `{"server": "тег"}`.
func dnsResolverField(obj map[string]interface{}) string {
	if o, ok := obj["domain_resolver"].(map[string]interface{}); ok {
		return dnsJSONStringField(o, "server")
	}
	return dnsJSONStringField(obj, "domain_resolver")
}

// dnsDeepCopyMap — JSON-глубокая копия тела сервера (nil-безопасна).
func dnsDeepCopyMap(m map[string]interface{}) map[string]interface{} {
	if len(m) == 0 {
		return map[string]interface{}{}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return map[string]interface{}{}
	}
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]interface{}{}
	}
	return out
}

// dnsResolverCandidates — теги серверов, годных в `domain_resolver`.
//
// Себя исключаем: сервер, резолвящий собственное имя, замыкает цепочку и
// вешает старт. Группы тоже: резолвер имени должен быть конкретным
// сервером, иначе цепочка удлиняется без пользы.
func dnsResolverCandidates(p *wizardpresentation.WizardPresenter, selfTag string) []string {
	m := p.Model()
	if m == nil {
		return nil
	}
	var out []string
	for _, raw := range m.DNSServers {
		var o struct {
			Tag  string `json:"tag"`
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &o) != nil || o.Tag == "" {
			continue
		}
		if o.Tag == selfTag || o.Type == dnsTypeGroup {
			continue
		}
		out = append(out, o.Tag)
	}
	sort.Strings(out)
	return out
}

// setMembers перестраивает список участников.
func (f *dnsServerForm) setMembers(tags []string) {
	f.members = append([]string(nil), tags...)
	f.rebuildMembers()
}

// rebuildMembers перерисовывает строки участников: тег и кнопка удаления.
func (f *dnsServerForm) rebuildMembers() {
	f.membersBox.Objects = f.membersBox.Objects[:0]
	for i, tag := range f.members {
		idx := i
		text := tag
		var label *fynewidget.Label
		if f.enabledByTag[tag] {
			label = fynewidget.NewLabel(text)
		} else {
			// Выключенный участник: вычеркнут и подписан. Он останется в
			// составе (пользователь мог выключить сервер временно), но в
			// конфиг не попадёт — и об этом надо сказать здесь, а не дать
			// обнаружить по факту укоротившейся группы.
			label = fynewidget.NewLabel(strikeThrough(text) + "   " +
				locale.T("(off — will be skipped)"))
			label.Importance = widget.LowImportance
		}
		if f.readOnly {
			f.membersBox.Add(label)
			continue
		}
		del := fynewidget.NewIconButton(theme.DeleteIcon(), locale.T("Delete"), func() {
			f.members = append(f.members[:idx:idx], f.members[idx+1:]...)
			f.rebuildMembers()
		})
		del.Importance = widget.LowImportance
		f.membersBox.Add(container.NewBorder(nil, nil, nil, del, label))
	}
	if len(f.members) == 0 {
		empty := fynewidget.NewLabel(locale.T("No members yet"))
		empty.Importance = widget.LowImportance
		f.membersBox.Add(empty)
	}
	f.membersBox.Refresh()
}

// pickMember показывает список серверов, которых ещё нет в составе.
//
// Уже выбранные и сама группа исключаются: дубль в составе бессмыслен, а
// группа внутри себя — цикл. Вложенные группы тоже не предлагаем: ядро
// ждёт в составе конкретные серверы.
func (f *dnsServerForm) pickMember(p *wizardpresentation.WizardPresenter, selfTag string) {
	chosen := make(map[string]bool, len(f.members))
	for _, t := range f.members {
		chosen[t] = true
	}
	var options []string
	for _, t := range dnsResolverCandidates(p, selfTag) {
		if !chosen[t] {
			options = append(options, t)
		}
	}
	w := p.DialogParent()
	if len(options) == 0 {
		dialog.ShowInformation(
			locale.T("Members"),
			locale.T("No other DNS servers to add. Create one first — a group queries existing servers."), w)
		return
	}
	sel := widget.NewSelect(options, nil)
	sel.SetSelected(options[0])
	dialog.ShowCustomConfirm(
		locale.T("Add member"), locale.T("Save"),
		locale.T("Cancel"), fynewidget.FitSelect(sel),
		func(ok bool) {
			if !ok || sel.Selected == "" {
				return
			}
			f.members = append(f.members, sel.Selected)
			f.rebuildMembers()
		}, w)
}

func dnsFormRow(label string, field fyne.CanvasObject) fyne.CanvasObject {
	const labelWidth = 170 // «Имя сервера TLS (SNI)» в 150 налезало на поле
	l := widget.NewLabel(label)
	box := container.NewGridWrap(fyne.NewSize(labelWidth, l.MinSize().Height), l)
	return container.NewBorder(nil, nil, box, nil, field)
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return dnsNoDetour()
	}
	return s
}

func putIfSet(m map[string]interface{}, key, val string) {
	if v := strings.TrimSpace(val); v != "" {
		m[key] = v
	}
}

func dnsJSONNumberField(m map[string]interface{}, key string) (int, bool) {
	switch t := m[key].(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	}
	return 0, false
}

func dnsJSONStringList(m map[string]interface{}, key string) []string {
	arr, ok := m[key].([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

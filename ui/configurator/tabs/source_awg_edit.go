// File source_awg_edit.go — обфускация AmneziaWG у ГОТОВОГО узла-сервера.
//
// Зачем отдельно от парсера ссылок. Поля AWG узел получает при импорте — из
// wireguard://-ссылки, vpn://-профиля Amnezia или вставленного .conf. Но
// сервер, на который узел ходит, может начать требовать обфускацию уже после
// того, как узел заведён, и переспрашивать у провайдера новую ссылку ради
// пяти чисел незачем: тело узла — обычный sing-box endpoint, и эти поля в нём
// правятся на месте.
//
// Что редактируется и почему именно это. Набор исчерпывающий:
//
//	ip  — протокол маскировки первого decoy-пакета, Off — без неё;
//	id  — домен маскировки; обязателен у quic, у stun его нет;
//	ib  — браузер, чей QUIC-отпечаток имитируется;
//	jc  — сколько мусорных датаграмм уходит до рукопожатия;
//	jmin/jmax — их размеры.
//
// Домены — тот же список, что у вкладки Manual окна «Get WARP», и свой ввод. MTU у AWG-узла правится своим полем
// формы и сохраняется как написан; выше 1360 узел получает предупреждение
// awg_mtu_high (реестр, wireguard.body.fields.mtu.max_when, контракт 1.1.227).
//
// Чего здесь нет намеренно. h1–h4 при значениях 1/2/3/4 — это и есть
// дефолтные типы сообщений WireGuard: писать их незачем, результат тот же.
// Любое ДРУГОЕ значение h1–h4, равно как и ненулевые s1–s4, сдвигает тип или
// размер реального пакета — сервер перестаёт узнавать рукопожатие и молча его
// дропает. Явные i1–i5 несовместимы с сахаром id/ip/ib: ядро отвергает пару.
// Такие наборы задаются вставкой ссылки или .conf, а не этой формой.
package tabs

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizarddialogs "singbox-launcher/ui/configurator/dialogs"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// awgBlockNoteText — пояснение под полями блока (ключ = английский текст,
// SPEC 111).
// awgDetourConflictText — узел несёт и detour, и обфускацию.
const awgDetourConflictText = "This node carries AmneziaWG obfuscation fields, but it dials through a detour — the transport is raised by the detour's outbound, so the fields do nothing here and still travel into the config. Clear the detour to edit or remove them."

const awgBlockNoteText = "Junk datagrams go out before the handshake, and the first one is disguised as traffic to the domain below. Packet padding (s1-s4) and magic headers (h1-h4) stay at the WireGuard defaults — any other value there and the server stops recognising the handshake. Not available with a detour: a node dialled through another outbound does not raise its own transport."

// Протоколы маскировки, которые форма отличает: у quic обязателен домен (правило
// реестра, wireguard.body.ip.requires) и есть браузер, у stun домена нет. Узлу без
// обфускации форма предлагает quic.
const (
	awgQuic = "quic"
	awgStun = "stun"
)

// awgBuildTag — тег сборки ядра, которым реестр помечает поля AmneziaWG
// (`build_tag` в wireguard.json). Набор полей обфускации форма берёт по нему,
// своего списка ключей у неё нет (SPEC 142 B5).
const awgBuildTag = "with_awg"

// Стартовый профиль для узла, у которого обфускации ещё нет. Это подсказка
// формы, а не правило: границы и допустимость значений судит реестр.
const (
	awgDefaultJC   = "4"
	awgDefaultJMin = "40"
	awgDefaultJMax = "70"
)

// awgEditedKeys — ключи тела, которые пишет форма. Снятие любого из них
// санитайзером = ввод негоден, и тело не пишется.
var awgEditedKeys = []string{"jc", "jmin", "jmax", "ip", "id", "ib"}

// awgBrowsers — значения ib из реестра (enum поля, без пустого «не задано»).
func awgBrowsers(scheme string) []string { return awgEnum(scheme, "ib") }

func awgEnum(scheme, field string) []string {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	return reg.FieldStrings(scheme, field)
}

// awgSchemeOfBody — схема реестра по типу тела, если у схемы есть поля
// AmneziaWG. Пусто — форма обфускации узлу не показывается.
func awgSchemeOfBody(ob map[string]interface{}) string {
	t, _ := ob["type"].(string)
	reg, err := registry.Get()
	if err != nil {
		return ""
	}
	scheme, ok := reg.NodeSchemeForSingboxType(t)
	if !ok || len(reg.FieldsWithBuildTag(scheme, awgBuildTag)) == 0 {
		return ""
	}
	return scheme
}

// awgSettings — состояние обфускации узла в виде, пригодном для формы.
type awgSettings struct {
	// Enabled — у узла есть поля обфускации прямо сейчас.
	Enabled  bool
	Protocol string // "" — без маскировки
	Domain   string
	Browser  string
	JC       string
	JMin     string
	JMax     string
}

// defaultAWGSettings — что показать, когда у узла обфускации ещё нет.
// Домен пуст намеренно: подставить сюда какой-либо адрес значило бы выбрать
// за пользователя, куда маскироваться, а выбор этот зависит от его трафика.
func defaultAWGSettings() awgSettings {
	browser := ""
	if list := awgBrowsers(awgDefaultScheme); len(list) > 0 {
		browser = list[0]
	}
	return awgSettings{
		Protocol: awgQuic,
		Browser:  browser,
		JC:       awgDefaultJC,
		JMin:     awgDefaultJMin,
		JMax:     awgDefaultJMax,
	}
}

// awgEditableNode — у узла есть тело WireGuard-endpoint'а, то есть форму
// обфускации ему показывать осмысленно.
//
// Проверка по ТЕЛУ, а не по происхождению: узел мог приехать из .conf, из
// ссылки или из вставленного JSON — тип в теле один и тот же.
func awgEditableNode(node *wizardmodels.Node) bool {
	if node == nil || len(node.Body) == 0 {
		return false
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return false
	}
	return awgSchemeOfBody(ob) != ""
}

// readAWGSettings достаёт настройки обфускации из тела узла.
//
// Числа приходят из JSON как float64 (или int64 после парсера ссылки) —
// разбираем оба, иначе форма показала бы пустые поля у настроенного узла.
func readAWGSettings(node *wizardmodels.Node) awgSettings {
	out := defaultAWGSettings()
	if node == nil || len(node.Body) == 0 {
		return out
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return out
	}

	domain, _ := ob["id"].(string)
	if domain != "" {
		out.Domain = domain
		out.Enabled = true
	}
	if browser, _ := ob["ib"].(string); browser != "" {
		out.Browser = browser
	}
	for key, dst := range map[string]*string{"jc": &out.JC, "jmin": &out.JMin, "jmax": &out.JMax} {
		if s, ok := awgNumberToString(ob[key]); ok {
			*dst = s
			out.Enabled = true
		}
	}
	protocol, _ := ob["ip"].(string)
	if protocol != "" {
		out.Enabled = true
	}
	if out.Enabled {
		out.Protocol = protocol
	}
	return out
}

// awgNumberToString приводит числовое поле тела к строке для поля ввода.
func awgNumberToString(v interface{}) (string, bool) {
	switch n := v.(type) {
	case float64:
		return strconv.FormatInt(int64(n), 10), true
	case int64:
		return strconv.FormatInt(n, 10), true
	case int:
		return strconv.Itoa(n), true
	case json.Number:
		return n.String(), true
	}
	return "", false
}

// validateAWGSettings — проверка ввода, которой реестр не выражает: поля
// формы заполнены все — форма пишет профиль целиком.
//
// Допустимость значений (тип, границы, enum, формат домена, «ip=quic требует
// id», jmin ≤ jmax — связь `ordered` реестра, SPEC 142 C8) судит реестр:
// форма прогоняет тело через nodeflow.Sanitize и отказывает, если санитайзер
// снял набранное поле (writeAWGBody).
func validateAWGSettings(s awgSettings) error {
	for _, f := range []struct{ raw, name string }{{s.JC, "jc"}, {s.JMin, "jmin"}, {s.JMax, "jmax"}} {
		if strings.TrimSpace(f.raw) == "" {
			return fmt.Errorf("%s", locale.Tf("%s is required", f.name))
		}
	}
	return nil
}

// awgNumberValue — число поля формы для тела: целое, если набрано целое,
// иначе строка как есть — её отвергнет санитайзер по типу поля реестра.
func awgNumberValue(raw string) interface{} {
	v := strings.TrimSpace(raw)
	if n, err := strconv.Atoi(v); err == nil {
		return n
	}
	return v
}

// applyAWGSettings записывает обфускацию в тело узла.
//
// Тело правится КЛЮЧАМИ, а не пересборкой: у узла могут быть поля, которых
// наша форма не знает (listen_port, s3/s4 из чужой ссылки), и пересборка
// молча их бы потеряла. Порядок ключей задаёт эмиттер реестра — тело всё
// равно перезаписывается целиком, так что сравнивать его побайтово с прежним
// смысла нет.
//
// Ошибка = ОТКАТ: узел остаётся прежним, вызывающий показывает причину.
func applyAWGSettings(node *wizardmodels.Node, s awgSettings) error {
	if node == nil || len(node.Body) == 0 {
		return fmt.Errorf("%s", locale.T("Node has no body to edit"))
	}
	if err := validateAWGSettings(s); err != nil {
		return err
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return err
	}

	ob["jc"] = awgNumberValue(s.JC)
	ob["jmin"] = awgNumberValue(s.JMin)
	ob["jmax"] = awgNumberValue(s.JMax)
	for key, v := range map[string]string{"ip": s.Protocol, "id": s.maskDomain(), "ib": s.maskBrowser()} {
		if v == "" {
			delete(ob, key)
		} else {
			ob[key] = v
		}
	}
	if s.Protocol == awgQuic && s.maskDomain() == "" {
		return fmt.Errorf("%s", locale.T("Domain is required for QUIC."))
	}
	// Явные i1/i2, с которыми ядро не принимает сахар id/ip/ib, снимает
	// санитайзер по `conflicts` реестра — с кодом field_conflict на узле.

	return writeAWGBody(node, ob, awgEditedKeys)
}

// maskDomain и maskBrowser — что пишется при выбранном протоколе: лишнее поле ядро
// отвергает вместе со всем конфигом.
func (s awgSettings) maskDomain() string {
	if s.Protocol == "" || s.Protocol == awgStun {
		return ""
	}
	return strings.TrimSpace(s.Domain)
}

func (s awgSettings) maskBrowser() string {
	if s.Protocol != awgQuic {
		return ""
	}
	return strings.TrimSpace(s.Browser)
}

// awgDefaultScheme — схема, чьи enum форма показывает до того, как узел
// прочитан (стартовый профиль). Тело же проверяется по схеме своего типа
// (awgSchemeOfBody).
const awgDefaultScheme = "wireguard"

// writeAWGBody — единственная запись тела обеими кнопками формы (Л23):
// stateedit.WriteBody — та же, что у формы схемы узла и у Debug API.
//
// keep — ключи, которые форма набрала: если санитайзер снял какой-то из них
// (значение не прошло правило реестра), это отказ с текстом кода, а не
// запись узла без того, о чём человек просил.
func writeAWGBody(node *wizardmodels.Node, ob map[string]interface{}, keep []string) error {
	scheme := awgSchemeOfBody(ob)
	if scheme == "" {
		return fmt.Errorf("%s", locale.T("Node has no body to edit"))
	}
	return wizardbusiness.BodyRefusalText(stateedit.WriteBody(node, scheme, ob, keep), nil)
}

// clearAWGSettings снимает обфускацию с узла: снятая галочка обязана вернуть
// обычный WireGuard, а не оставить половину полей.
//
// Снимаются и s1–s4 с h1–h4: если они пришли из чужой ссылки, без junk и
// маскировки они не обфускация, а ровно тот набор, который ломает рукопожатие
// с обычным сервером.
//
// Поля AWG 3.x (SPEC 123) снимаются той же кнопкой, хотя в форму не выведены:
// «обычный WireGuard» с header_protection_key ядро отвергает целиком, а
// диапазонный persistent_keepalive_interval оно на обычном WG не разберёт —
// поэтому диапазон схлопывается в свою нижнюю границу, а не удаляется: сам
// keepalive это настройка соединения, а не обфускация.
func clearAWGSettings(node *wizardmodels.Node) error {
	if node == nil || len(node.Body) == 0 {
		return fmt.Errorf("%s", locale.T("Node has no body to edit"))
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return err
	}
	scheme := awgSchemeOfBody(ob)
	reg, err := registry.Get()
	if err != nil {
		return err
	}
	// Набор AmneziaWG (1.x–3.x) — всё, чему реестр назначил build_tag
	// with_awg: корневые поля снимаются, форма-диапазон keepalive
	// (range_form) схлопывается в нижнюю границу.
	reg.StripBuildTag(scheme, ob, awgBuildTag)
	return writeAWGBody(node, ob, nil)
}

// awgBlock — блок обфускации в форме узла: виджеты плюс перечитывание из
// узла. Собран отдельным типом, потому что форма окна источника и без него
// длинная, а состояние блока (галочка, четыре поля, кнопка) живёт своей
// жизнью и переиспользуется двумя её местами — перестройкой раскладки и
// обновлением после Regen.
type awgBlock struct {
	check *fynewidget.Switch
	// protocol — ip; первый пункт — без маскировки.
	protocol *widget.Select
	domain   *widget.Entry
	browser  *widget.Select
	// domainRow, browserRow видны не у каждого протокола; status — почему набранное
	// не записано.
	domainRow, browserRow *fynewidget.SettingsRow
	status                *widget.Label
	statusRow             *fyne.Container
	jc                    *widget.Entry
	jmin                  *widget.Entry
	jmax                  *widget.Entry
	rows                  []fyne.CanvasObject
	// content — всё, что блок добавляет в форму, одним объектом.
	content *fynewidget.SettingsBlock
	// syncing — идёт программная запись значений; обработчики не считают её
	// правкой пользователя.
	syncing bool
}

// newAWGBlock собирает блок обфускации для узла.
//
// nodeRef отдаёт узел рабочей копии (правки буферизуются до Save, как и всё
// в этом окне), onApplied зовётся после успешной записи в тело — форма по
// нему перерисовывает вкладку JSON и помечает состояние изменённым.
func newAWGBlock(
	nodeRef func() *wizardmodels.Node,
	win fyne.Window,
	onApplied func(),
) *awgBlock {
	b := &awgBlock{}

	b.protocol = widget.NewSelect(append([]string{locale.T("Off")}, awgEnum(awgDefaultScheme, "ip")...), nil)
	combo, domainField := wizarddialogs.WarpNameField(func() []string { return warp.SNIPool })
	b.domain = combo.Entry
	b.status = widget.NewLabel("")
	b.status.Wrapping = fyne.TextWrapWord
	b.status.Importance = widget.WarningImportance
	b.statusRow = fynewidget.SettingsContent(b.status)
	// Плейсхолдер — форма записи, а не готовый адрес: подставлять сюда
	// конкретный домен значило бы выбрать за пользователя, куда маскироваться.
	b.domain.SetPlaceHolder(locale.T("domain to masquerade as, e.g. example.com"))
	b.browser = widget.NewSelect(awgBrowsers(awgDefaultScheme), nil)
	b.jc = awgNumEntry()
	b.jmin = awgNumEntry()
	b.jmax = awgNumEntry()

	// Правка полей пишется в узел сразу, без отдельной кнопки: узел и так
	// живёт в рабочей копии до Save окна, и вторая кнопка «применить» внутри
	// формы, у которой уже есть Save, только спрашивала бы дважды об одном.
	//
	// Негодный ввод в тело НЕ едет (validateAWGSettings внутри applyAWGSettings),
	// причина видна строкой под полями: модалка на каждый символ мешала бы.
	commit := func() {
		if b.syncing {
			return
		}
		node := nodeRef()
		if node == nil || !b.check.Checked {
			return
		}
		if err := applyAWGSettings(node, b.values()); err != nil {
			b.setStatus(err.Error())
			return
		}
		b.setStatus("")
		if onApplied != nil {
			onApplied()
		}
	}
	b.protocol.OnChanged = func(string) {
		b.setRowsVisible(b.check.Checked)
		commit()
	}
	b.domain.OnChanged = func(string) { commit() }
	b.browser.OnChanged = func(string) { commit() }
	b.jc.OnChanged = func(string) { commit() }
	b.jmin.OnChanged = func(string) { commit() }
	b.jmax.OnChanged = func(string) { commit() }

	b.check = fynewidget.NewSwitch(func(on bool) {
		if b.syncing {
			return
		}
		node := nodeRef()
		if node == nil {
			return
		}
		if !on {
			// Снятая галочка обязана вернуть обычный WireGuard сразу: держать
			// поля до нажатия кнопки значило бы показывать выключенным то,
			// что в теле ещё включено.
			if err := clearAWGSettings(node); err != nil {
				dialog.ShowError(err, win)
				return
			}
			b.load(node)
			if onApplied != nil {
				onApplied()
			}
			return
		}
		// Включение показывает поля; в тело они поедут, как только ввод
		// станет годным (домен у нового узла пуст — писать пока нечего).
		b.setRowsVisible(true)
		commit()
	})

	// Имена полей AmneziaWG (jc/jmin/jmax) — ключи протокола, а не подписи: ровно
	// так они пишутся в .conf и в awg://. Перевод увёл бы подпись от того, что
	// пользователь ищет в своём конфиге. У маскировки ключ стоит в скобках, как на
	// вкладке Manual окна «Get WARP».
	b.domainRow = sourceFieldRow(locale.T("Domain (id)"), domainField)
	b.browserRow = fynewidget.NewSettingsRow(locale.T("Browser (ib)"), "", fynewidget.FitSelect(b.browser))
	b.rows = []fyne.CanvasObject{
		fynewidget.NewSettingsRow(locale.T("Protocol (ip)"), "", fynewidget.FitSelect(b.protocol)),
		b.domainRow,
		b.browserRow,
		fynewidget.NewSettingsRow("jc", "", awgNumCell(b.jc, awgJCDigits)),        // l10n-exempt
		fynewidget.NewSettingsRow("jmin", "", awgNumCell(b.jmin, awgJSizeDigits)), // l10n-exempt
		fynewidget.NewSettingsRow("jmax", "", awgNumCell(b.jmax, awgJSizeDigits)), // l10n-exempt
		b.statusRow,
	}
	b.content = fynewidget.NewSettingsBlock("", append([]fyne.CanvasObject{
		fynewidget.NewSettingsRow(locale.T("AmneziaWG obfuscation"), locale.T(awgBlockNoteText), b.check)}, b.rows...)...)
	return b
}

// awgNumEntry — поле под число обфускации. Ширину ему задаёт awgNumCell при
// раскладке: сам Entry своего размера не знает.
func awgNumEntry() *widget.Entry { return widget.NewEntry() }

// awgNumCell — поле числа шириной под digits знаков.
//
// Ширина считается ИЗМЕРЕНИЕМ текста, а не пикселями наугад: при другом
// шрифте или масштабе интерфейса фиксированное число обрезало бы цифры или
// оставляло пустое место. К измеренной строке добавляется внутренний отступ
// поля с обеих сторон — без него текст упирался бы в рамку.
func awgNumCell(e *widget.Entry, digits int) fyne.CanvasObject {
	sample := strings.Repeat("8", digits) // самая широкая цифра в большинстве шрифтов
	textSize := theme.TextSize()
	w := fyne.MeasureText(sample, textSize, fyne.TextStyle{}).Width
	sizer := canvas.NewRectangle(color.Transparent)
	sizer.SetMinSize(fyne.NewSize(w+4*theme.Padding(), 0))
	return container.NewStack(sizer, e)
}

// Разрядность полей: jc — счётчик датаграмм (десятки), jmin/jmax — их размеры
// в байтах (сотни). Поле под свою величину и никак не шире.
const (
	awgJCDigits    = 2
	awgJSizeDigits = 3
)

// values — что сейчас набрано в форме.
func (b *awgBlock) values() awgSettings {
	protocol := b.protocol.Selected
	if b.protocol.SelectedIndex() == 0 {
		protocol = ""
	}
	return awgSettings{
		Enabled:  b.check.Checked,
		Protocol: protocol,
		Domain:   b.domain.Text,
		Browser:  b.browser.Selected,
		JC:       b.jc.Text,
		JMin:     b.jmin.Text,
		JMax:     b.jmax.Text,
	}
}

// load перечитывает состояние из узла: открытие окна, успешная запись,
// пересборка тела кнопкой Regen происхождения.
func (b *awgBlock) load(node *wizardmodels.Node) {
	s := readAWGSettings(node)
	b.syncing = true
	b.check.SetChecked(s.Enabled)
	if s.Protocol == "" {
		b.protocol.SetSelectedIndex(0)
	} else {
		b.protocol.SetSelected(s.Protocol)
	}
	b.domain.SetText(s.Domain)
	b.browser.SetSelected(s.Browser)
	b.jc.SetText(s.JC)
	b.jmin.SetText(s.JMin)
	b.jmax.SetText(s.JMax)
	b.syncing = false
	b.status.SetText("")
	b.setRowsVisible(s.Enabled)
}

// setStatus — почему набранное не записано; "" — записано.
func (b *awgBlock) setStatus(why string) {
	if b.status.Text != why {
		b.status.SetText(why)
		b.setRowsVisible(b.check.Checked)
	}
}

// unsaved — почему набранное не записано; "" — записано или обфускация выключена.
func (b *awgBlock) unsaved() string {
	if !b.check.Checked {
		return ""
	}
	return b.status.Text
}

// setRowsVisible прячет поля, пока обфускация выключена: выключенный блок не
// должен занимать место строками, которые ни на что не влияют.
func (b *awgBlock) setRowsVisible(on bool) {
	for _, row := range b.rows {
		if row == nil {
			continue
		}
		if on {
			row.Show()
			continue
		}
		row.Hide()
	}
	v := b.values()
	if v.Protocol == "" || v.Protocol == awgStun {
		b.domainRow.Hide()
	}
	if v.Protocol != awgQuic {
		b.browserRow.Hide()
	}
	if b.status.Text == "" {
		b.statusRow.Hide()
	}
	b.content.Refresh()
}

// awgDetourConflictNote — предупреждение для узла, у которого есть и detour,
// и поля обфускации.
//
// Форму мы в этом случае не показываем (обфусцировать нечего: транспорт
// поднимает outbound detour'а), но и молчать нельзя — поля лежат в теле и
// уедут в конфиг. Снимать их самим тоже нельзя: узел мог приехать таким из
// ссылки провайдера, и правка тела при одном лишь открытии окна — не то, чего
// от окна ждут. Поэтому текст, а не действие: снять обфускацию можно, убрав
// detour, а вернуть detour — уже после.
func awgDetourConflictNote() fyne.CanvasObject {
	l := widget.NewLabel(locale.T(awgDetourConflictText))
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.WarningImportance
	return l
}

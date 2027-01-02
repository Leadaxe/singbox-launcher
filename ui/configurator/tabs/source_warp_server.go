// File source_warp_server.go — строки Server, Port и HTTP version окна сервера WARP
// (SPEC 191 §6), у MASQUE и SNI: прямые адреса, шлюзы NAT64, свои значения, кубик. И подсказка у Detour, когда
// сервер стоит за шлюзом.
package tabs

import (
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	wizarddialogs "singbox-launcher/ui/configurator/dialogs"
	wizardmodels "singbox-launcher/ui/configurator/models"
	"singbox-launcher/ui/configurator/treepick"
)

const (
	warpBadAddressText = "Not a valid address."
	warpBadPortText    = "Enter a port from 1 to 65535."
	warpDiceText       = "Pick another random address and port"
	warpDicePortText   = "Pick another random port"
	// warpPortWidth — поле порта: пять цифр и стрелка.
	warpPortWidth = 120
	// warpCoreSNI — имя, с которым идёт ядро, когда своё не задано.
	warpCoreSNI = "consumer-masque.cloudflareclient.com"
)

const (
	warpHTTPNoHTTP2Text = "HTTP/2 is not available with a handshake detour: it works only over HTTP/3."
	warpHTTPUseText     = "Use %s"
)

// networkHasIPv6 — IPv6 в сети этого компьютера; тест подставляет своё.
var networkHasIPv6 = platform.NetworkHasIPv6

// warpServerBlock — строки Server и Port, у MASQUE ещё HTTP version и SNI. Видны у
// сервера WARP.
type warpServerBlock struct {
	server, port, sni *fynewidget.SettingsRow
	http              *fynewidget.SettingsRow
	httpField         *widget.Select
	// noIPv6 — адресу нужен IPv6, а в сети его нет.
	noIPv6 *wizarddialogs.WarnRow
	// httpUse — другой адрес, когда у этого нет выбранной версии HTTP.
	httpUse     *widget.Button
	httpUseRow  *fyne.Container
	httpOptions []config.WarpHTTP
	// filling — поля меняет окно, а не человек.
	filling     bool
	serverField *treepick.Combo
	portField   *treepick.Combo
	sniField    *treepick.Combo
	dice        *ttwidget.Button
	shown       bool
	now         config.WarpServer
	nowSNI      string
	handshake   bool   // выбран handshake detour
	core        string // ядро, которое исполнит конфиг
	edit        warpServerEdit
}

// warpServerEdit — запись в узел. Адрес и порт приходят вместе, что бы ни выбрали;
// ошибка имени сайта — его поле прежнее.
type warpServerEdit struct {
	server func(host string, port int)
	http   func(config.WarpHTTP)
	sni    func(name string) error
}

// newWarpServerBlock — wrap отдаёт колесо над полем прокрутке окна.
func newWarpServerBlock(wrap func(fyne.CanvasObject) fyne.CanvasObject, edit warpServerEdit) *warpServerBlock {
	b := &warpServerBlock{edit: edit}
	b.httpField = widget.NewSelect(nil, func(string) {
		if i := b.httpField.SelectedIndex(); !b.filling && i >= 0 && i < len(b.httpOptions) && b.httpOptions[i] != b.now.HTTP {
			b.edit.http(b.httpOptions[i])
		}
	})
	b.http = sourceFieldRow(locale.T(wizarddialogs.WarpHTTPTitleText), b.httpField)
	b.noIPv6 = wizarddialogs.NewWarnRow()
	b.httpUse = widget.NewButton("", nil)
	b.httpUseRow = container.NewHBox(b.httpUse)

	b.serverField = treepick.NewCombo(func() []treepick.Row { return wizarddialogs.WarpServerRows(b.lists()) })
	b.serverField.Selected = func() string {
		if block := b.lists().BlockOf(b.now.Host); block != "" {
			return block
		}
		return b.now.Host
	}
	b.serverField.OnPick = b.setHost
	b.serverField.Entry.OnChanged = func(s string) {
		if b.filling {
			return
		}
		host := warp.TrimHost(s)
		if !warp.ValidHost(host) {
			treepick.SetError(b.server, locale.T(warpBadAddressText), "")
			return
		}
		b.showServerNote()
		if host != b.now.Host {
			b.edit.server(host, b.now.Port)
		}
	}
	b.portField = treepick.NewCombo(b.portRows)
	b.portField.Entry.OnChanged = func(s string) {
		if b.filling {
			return
		}
		p, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || !warp.ValidPort(p) {
			treepick.SetError(b.port, locale.T(warpBadPortText), "")
			return
		}
		treepick.SetError(b.port, "", "")
		if p != b.now.Port {
			b.edit.server(b.now.Host, p)
		}
	}
	var sniBox fyne.CanvasObject
	b.sniField, sniBox = wizarddialogs.WarpNameField(warp.MasqueSNINames)
	b.sniField.Entry.SetPlaceHolder(warpCoreSNI)
	b.sniField.Entry.OnChanged = func(s string) {
		if b.filling {
			return
		}
		why := ""
		if err := b.edit.sni(strings.TrimSpace(s)); err != nil {
			why = err.Error()
		}
		treepick.SetError(b.sni, why, "")
	}
	b.dice = fynewidget.NewIconButton(icons.Random, locale.T(warpDiceText), func() {
		host, port := b.lists().Random(b.now.Host, b.now.Port, nil)
		b.put(host, port)
	})
	b.server = sourceFieldRow("", wrap(b.serverField.Entry))
	b.port = fynewidget.NewSettingsRow("", "",
		container.NewHBox(b.dice, fynewidget.FixedWidth(warpPortWidth, wrap(b.portField.Entry))))
	b.sni = sourceFieldRow("SNI", wrap(sniBox)) // l10n-exempt: protocol term
	return b
}

func (b *warpServerBlock) lists() warp.ServerLists {
	l := b.now.Lists(b.core)
	l.Handshake = b.handshake
	return l
}

// fill ставит в поле value, если человек не набрал его сам.
func (b *warpServerBlock) fill(e *widget.Entry, value, typed string) {
	if typed != value {
		e.SetText(value)
	}
}

// put пишет адрес и порт из списка или кубика: и в узел, и в поля.
func (b *warpServerBlock) put(host string, port int) {
	b.filling = true
	b.fill(b.serverField.Entry, host, b.serverField.Entry.Text)
	b.fill(b.portField.Entry, strconv.Itoa(port), b.portField.Entry.Text)
	b.filling = false
	treepick.SetError(b.port, "", "")
	if host != b.now.Host || port != b.now.Port {
		b.edit.server(host, port)
	}
	b.showServerNote()
}

// showHTTP — выбор версии HTTP; при handshake detour HTTP/2 в списке нет, причина под
// строкой.
func (b *warpServerBlock) showHTTP(handshake bool) {
	b.http.Hide()
	b.httpUseRow.Hide()
	if !b.now.Masque {
		return
	}
	var names []string
	b.httpOptions = nil
	selected, note := 0, ""
	for _, c := range wizarddialogs.WarpHTTPChoices {
		if c.HTTP == config.WarpHTTP2 && handshake && b.now.HTTP != c.HTTP {
			continue
		}
		if c.HTTP == b.now.HTTP {
			selected, note = len(names), locale.T(c.Hint)
		}
		names, b.httpOptions = append(names, locale.T(c.Name)), append(b.httpOptions, c.HTTP)
	}
	b.filling = true
	b.httpField.SetOptions(names)
	b.httpField.SetSelectedIndex(selected)
	b.filling = false
	if handshake {
		note += " " + locale.T(warpHTTPNoHTTP2Text)
	}
	if text, other := wizarddialogs.WarpMisfitText(b.lists(), b.now.Host); text != "" {
		note += " " + text
		b.httpUse.SetText(locale.Tf(warpHTTPUseText, other))
		b.httpUse.OnTapped = func() { b.setHost(other) }
		b.httpUseRow.Show()
	}
	b.http.SetNote(note)
	b.http.Show()
}

// show — вид под узел; не WARP — строк нет. handshake — у узла выбран handshake detour.
// Набранное, которое в узел не записано, остаётся, пока само значение узла прежнее.
// core — ядро, которое исполнит конфиг. noIPv6 — предупреждение об IPv6, "" — его нет.
func (b *warpServerBlock) show(node *wizardmodels.Node, handshake bool, core, noIPv6 string) {
	at, ok := config.WarpServerOf(node.Body)
	sni, was, first := config.WarpSNI(node.Body), *b, !b.shown
	b.now, b.nowSNI, b.handshake, b.core, b.shown = at, sni, handshake, core, ok
	b.showHTTP(handshake)
	if noIPv6 != "" {
		noIPv6 = locale.T(noIPv6)
	}
	b.noIPv6.Set(noIPv6)
	if !ok {
		b.server.Hide()
		b.port.Hide()
		b.sni.Hide()
		return
	}
	b.filling = true
	if first || at.Host != was.now.Host {
		b.fill(b.serverField.Entry, at.Host, warp.TrimHost(b.serverField.Entry.Text))
	}
	if first || at.Port != was.now.Port {
		b.fill(b.portField.Entry, strconv.Itoa(at.Port), strings.TrimSpace(b.portField.Entry.Text))
		treepick.SetError(b.port, "", "")
	}
	if first || sni != was.nowSNI {
		b.fill(b.sniField.Entry, sni, strings.TrimSpace(b.sniField.Entry.Text))
		treepick.SetError(b.sni, "", "")
	}
	b.filling = false
	proto, tip := "WireGuard", locale.T(warpDiceText) // l10n-exempt: protocol name
	if at.Masque {
		proto = "MASQUE" // l10n-exempt: protocol name
	}
	if warp.Nat64Of(at.Host) != nil {
		tip = locale.T(warpDicePortText)
	}
	b.server.Name.SetText(locale.T("Server") + " · " + proto)
	b.port.Name.SetText(locale.T("Port") + " · " + proto)
	b.dice.SetToolTip(tip)
	b.sni.Hidden = !at.Masque
	b.server.Show()
	b.port.Show()
	if warp.TrimHost(b.serverField.Entry.Text) == at.Host {
		b.showServerNote()
	}
}

// unsaved — поле, набранное в котором в узел не записано: «имя: причина»; "" — таких нет.
func (b *warpServerBlock) unsaved() string {
	if !b.shown {
		return ""
	}
	for _, row := range []*fynewidget.SettingsRow{b.server, b.port, b.sni} {
		if row.Visible() && row.Note.Importance == widget.DangerImportance && row.Note.Text != "" {
			return row.Name.Text + ": " + row.Note.Text
		}
	}
	return ""
}

// showServerNote — под адресом шлюза: какой это шлюз.
func (b *warpServerBlock) showServerNote() {
	note := ""
	host := warp.TrimHost(b.serverField.Entry.Text)
	for _, o := range b.lists().Gateways() {
		if o.Host == host {
			note = wizarddialogs.WarpGatewayName(*o.Gateway) + ". " + locale.T(wizarddialogs.WarpNat64NoteText)
		}
	}
	treepick.SetError(b.server, "", note)
}

// setHost — адрес из списка; у блока — случайный адрес из него.
func (b *warpServerBlock) setHost(host string) {
	if picked := b.lists().RandomInBlock(host, nil); picked != "" {
		host = picked
	}
	b.put(host, b.now.Port)
}

func (b *warpServerBlock) portRows() []treepick.Row {
	var rows []treepick.Row
	add := func(ports []int) {
		for _, p := range ports {
			row := treepick.Row{Key: strconv.Itoa(p), Text: strconv.Itoa(p)}
			switch b.lists().PortMark(b.now.Host, p) {
			case warp.PortMostReliable:
				row.Detail = locale.T("most reliable")
			case warp.PortReliable:
				row.Detail = locale.T("reliable")
			case warp.PortNotEverywhere:
				row.Detail = locale.T("HTTP/3 not on every network")
			}
			rows = append(rows, row)
		}
	}
	add(b.lists().Ports(b.now.Host))
	if more := b.lists().FallbackPorts(b.now.Host); len(more) > 0 {
		rows = append(rows, treepick.Row{Header: true, Text: locale.T("Fallback")})
		add(more)
	}
	return rows
}

// nat64HintText — подсказка у Detour на языке окна; name — как назвать сервер в
// Detour.
func nat64HintText(h *stateedit.Nat64Hint, name string) string {
	switch h.Kind {
	case stateedit.HintNoIPv6:
		return locale.T(stateedit.HintNoIPv6Text)
	case stateedit.HintMachine:
		return locale.T(stateedit.HintMachineText)
	case stateedit.HintDetour:
		return locale.Tf(stateedit.HintDetourText, name)
	case stateedit.HintDetourNoIPv6:
		return locale.Tf(stateedit.HintDetourNoIPv6Text, name)
	}
	return locale.T(stateedit.HintNetworkText)
}

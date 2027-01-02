// File source_warp_server.go — строки Server, Port и HTTP version окна сервера WARP
// (SPEC 191 §6): прямые адреса, шлюзы NAT64, свой адрес и порт, кубик. И подсказка у Detour, когда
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
	warpOwnAddressText = "Enter your own address…"
	warpOwnPortText    = "Enter your own port…"
	warpBadAddressText = "Not a valid address."
	warpBadPortText    = "Enter a port from 1 to 65535."
	warpDiceText       = "Pick another random address and port"
	warpDicePortText   = "Pick another random port"
	// warpPortWidth — поле порта: пять цифр и уголок.
	warpPortWidth = 110
)

const (
	warpHTTPTitleText   = "HTTP version"
	warpHTTPNoHTTP2Text = "HTTP/2 is not available with a handshake detour: it works only over HTTP/3."
	warpHTTPUseText     = "Use %s"
)

// warpHTTPChoices — версии HTTP у MASQUE; подпись под строкой говорит о выбранной.
var warpHTTPChoices = []struct {
	http       config.WarpHTTP
	name, hint string
}{
	{config.WarpHTTPAuto, "Auto (h3 → h2)", "HTTP/3 first, HTTP/2 if it does not connect."}, // l10n-key
	{config.WarpHTTP3, "HTTP/3 (QUIC)", "Only HTTP/3, over UDP."},                           // l10n-key
	{config.WarpHTTP2, "HTTP/2 (TCP)", "Only HTTP/2, over TCP. Try it if UDP is blocked."},  // l10n-key
}

// networkHasIPv6 — IPv6 в сети этого компьютера; тест подставляет своё.
var networkHasIPv6 = platform.NetworkHasIPv6

// warpServerBlock — строки Server и Port, у MASQUE ещё HTTP version. Видны у сервера
// WARP.
type warpServerBlock struct {
	server, port *fynewidget.SettingsRow
	http         *fynewidget.SettingsRow
	httpField    *widget.Select
	// httpUse — другой адрес, когда у этого нет выбранной версии HTTP.
	httpUse     *widget.Button
	httpUseRow  *fyne.Container
	httpOptions []config.WarpHTTP
	filling     bool
	serverField *treepick.Picker
	portField   *treepick.Picker
	dice        *ttwidget.Button
	now         config.WarpServer
	handshake   bool // выбран handshake detour
	onChange    func(host string, port int)
}

// newWarpServerBlock — onChange получает адрес и порт вместе, что бы ни выбрали.
func newWarpServerBlock(win fyne.Window, onChange func(host string, port int), onHTTP func(config.WarpHTTP)) *warpServerBlock {
	b := &warpServerBlock{onChange: onChange}
	b.httpField = widget.NewSelect(nil, func(string) {
		if i := b.httpField.SelectedIndex(); !b.filling && i >= 0 && i < len(b.httpOptions) && b.httpOptions[i] != b.now.HTTP {
			onHTTP(b.httpOptions[i])
		}
	})
	b.http = sourceFieldRow(locale.T(warpHTTPTitleText), b.httpField)
	b.httpUse = widget.NewButton("", nil)
	b.httpUseRow = container.NewHBox(b.httpUse)
	b.serverField, b.portField = treepick.New(win, ""), treepick.New(win, "")
	b.serverField.OnOpen, b.portField.OnOpen = b.pickServer, b.pickPort
	b.dice = fynewidget.NewIconButton(icons.Random, locale.T(warpDiceText), func() {
		b.onChange(b.lists().Random(b.now.Host, b.now.Port, nil))
	})
	b.server = sourceFieldRow(locale.T("Server"), b.serverField.Widget())
	b.port = fynewidget.NewSettingsRow(locale.T("Port"), "",
		container.NewHBox(b.dice, fynewidget.FixedWidth(warpPortWidth, b.portField.Widget())))
	return b
}

func (b *warpServerBlock) lists() warp.ServerLists {
	l := b.now.Lists()
	l.Handshake = b.handshake
	return l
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
	for _, c := range warpHTTPChoices {
		if c.http == config.WarpHTTP2 && handshake && b.now.HTTP != c.http {
			continue
		}
		if c.http == b.now.HTTP {
			selected, note = len(names), locale.T(c.hint)
		}
		names, b.httpOptions = append(names, locale.T(c.name)), append(b.httpOptions, c.http)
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
func (b *warpServerBlock) show(node *wizardmodels.Node, handshake bool) {
	at, ok := config.WarpServerOf(node.Body)
	b.now, b.handshake = at, handshake
	b.showHTTP(handshake)
	if !ok {
		b.server.Hide()
		b.port.Hide()
		return
	}
	name, note, tip := at.Host, "", locale.T(warpDiceText)
	if g := warp.Nat64Of(at.Host); g != nil {
		name, note, tip = wizarddialogs.WarpGatewayName(*g)+" · IPv6", at.Host, locale.T(warpDicePortText) // l10n-exempt: protocol term
		for _, o := range b.lists().Gateways() {
			if o.Host == at.Host {
				note = o.Shown
			}
		}
	}
	b.serverField.SetSelected(name)
	b.portField.SetSelected(strconv.Itoa(at.Port))
	b.dice.SetToolTip(tip)
	b.server.SetNote(note)
	b.server.Show()
	b.port.Show()
}

// listTitle — заголовок открытого списка: поле и протокол.
func (b *warpServerBlock) listTitle(field string) string {
	if b.now.Masque {
		return field + " · MASQUE" // l10n-exempt: protocol name
	}
	return field + " · WireGuard" // l10n-exempt: protocol name
}

func (b *warpServerBlock) pickServer(cnv fyne.Canvas) {
	selected := b.now.Host
	if block := b.lists().BlockOf(selected); block != "" {
		selected = block
	}
	treepick.ShowRows(cnv, b.listTitle(locale.T("Server")), wizarddialogs.WarpServerRows(b.lists()), selected,
		ownValue(locale.T(warpOwnAddressText), locale.T(wizarddialogs.WarpNat64NoteText), func(s string) (string, string) {
			if s = warp.TrimHost(s); !warp.ValidHost(s) {
				return "", locale.T(warpBadAddressText)
			}
			return s, ""
		}, b.setHost), b.setHost)
}

// setHost — адрес из списка или свой; у блока — случайный адрес из него.
func (b *warpServerBlock) setHost(host string) {
	if picked := b.lists().RandomInBlock(host, nil); picked != "" {
		host = picked
	}
	if host != b.now.Host {
		b.onChange(host, b.now.Port)
	}
}

func (b *warpServerBlock) pickPort(cnv fyne.Canvas) {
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
	pick := func(s string) {
		if p, _ := strconv.Atoi(s); p != b.now.Port {
			b.onChange(b.now.Host, p)
		}
	}
	treepick.ShowRows(cnv, b.listTitle(locale.T("Port")), rows, strconv.Itoa(b.now.Port),
		ownValue(locale.T(warpOwnPortText), "", func(s string) (string, string) {
			p, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil || !warp.ValidPort(p) {
				return "", locale.T(warpBadPortText)
			}
			return strconv.Itoa(p), ""
		}, pick), pick)
}

// ownValue — низ окна выбора: пояснение и поле своего значения. check отдаёт значение
// или причину, по которой оно не годится.
func ownValue(placeholder, note string, check func(string) (value, why string), pick func(string)) func(*treepick.Modal) fyne.CanvasObject {
	return func(m *treepick.Modal) fyne.CanvasObject {
		why := widget.NewLabel("")
		why.Importance = widget.DangerImportance
		why.Hide()
		entry := widget.NewEntry()
		entry.SetPlaceHolder(placeholder)
		use := func() {
			value, reason := check(entry.Text)
			if reason != "" {
				why.SetText(reason)
				why.Show()
				return
			}
			m.Hide()
			pick(value)
		}
		entry.OnSubmitted = func(string) { use() }
		ok := widget.NewButton(locale.T("OK"), use)
		ok.Disable()
		entry.OnChanged = func(s string) {
			why.Hide()
			if strings.TrimSpace(s) == "" {
				ok.Disable()
			} else {
				ok.Enable()
			}
		}
		box := container.NewVBox(widget.NewSeparator())
		if note != "" {
			l := fynewidget.NewLabel(note)
			l.Wrapping = fyne.TextWrapWord
			l.Importance = widget.LowImportance
			box.Add(l)
		}
		box.Add(container.NewBorder(nil, nil, nil, ok, entry))
		box.Add(why)
		return box
	}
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

// File source_warp_server.go — строки Server и Port окна сервера WARP (SPEC 191 §6):
// прямые адреса, шлюзы NAT64, свой адрес и порт, кубик. И подсказка у Detour, когда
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

// networkHasIPv6 — IPv6 в сети этого компьютера; тест подставляет своё.
var networkHasIPv6 = platform.NetworkHasIPv6

// warpServerBlock — строки Server и Port. Видны у сервера WARP.
type warpServerBlock struct {
	server, port *fynewidget.SettingsRow
	serverField  *treepick.Picker
	portField    *treepick.Picker
	dice         *ttwidget.Button
	now          config.WarpServer
	onChange     func(host string, port int)
}

// newWarpServerBlock — onChange получает адрес и порт вместе, что бы ни выбрали.
func newWarpServerBlock(win fyne.Window, onChange func(host string, port int)) *warpServerBlock {
	b := &warpServerBlock{onChange: onChange}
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
	return warp.ServerLists{Masque: b.now.Masque, HTTP2Only: b.now.HTTP2Only}
}

// show — вид под узел; не WARP — строк нет.
func (b *warpServerBlock) show(node *wizardmodels.Node) {
	at, ok := config.WarpServerOf(node.Body)
	b.now = at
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

func (b *warpServerBlock) pickServer(cnv fyne.Canvas) {
	treepick.ShowRows(cnv, locale.T("Server"), wizarddialogs.WarpServerRows(b.lists()), b.now.Host,
		ownValue(locale.T(warpOwnAddressText), locale.T(wizarddialogs.WarpNat64NoteText), func(s string) (string, string) {
			if s = warp.TrimHost(s); !warp.ValidHost(s) {
				return "", locale.T(warpBadAddressText)
			}
			return s, ""
		}, b.setHost), b.setHost)
}

func (b *warpServerBlock) setHost(host string) {
	if host != b.now.Host {
		b.onChange(host, b.now.Port)
	}
}

func (b *warpServerBlock) pickPort(cnv fyne.Canvas) {
	var rows []treepick.Row
	add := func(ports []int) {
		for _, p := range ports {
			rows = append(rows, treepick.Row{Key: strconv.Itoa(p), Text: strconv.Itoa(p)})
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
	treepick.ShowRows(cnv, locale.T("Port"), rows, strconv.Itoa(b.now.Port),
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

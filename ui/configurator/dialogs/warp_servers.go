package dialogs

// warp_servers.go — адреса WARP для выбора: прямые и за шлюзом NAT64. Общее у окна
// сервера (tabs/source_warp_server.go) и вкладки Manual окна «Get WARP».

import (
	"math/rand"
	"net"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/warp"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/configurator/treepick"
)

// WarpNat64NoteText — что надо знать о шлюзах.
const WarpNat64NoteText = "No IPv6 on your network? Set a WARP server in Detour. All traffic of this server goes through the gateway, which is run by a third party." // l10n-key

const ipv6Badge = "IPv6" // название протокола, не переводится

// WarpGatewayName — шлюз строкой: флаг и город.
func WarpGatewayName(g warp.Nat64Gateway) string {
	return strings.TrimSpace(warp.CountryFlag(g.Country) + " " + g.Name)
}

// warpDirectNote — пояснение к прямому адресу и к блоку.
func warpDirectNote(o warp.ServerOption) string {
	var parts []string
	if o.Recommended {
		parts = append(parts, locale.T("recommended"))
	}
	switch {
	case len(o.HTTP) == 2:
		parts = append(parts, locale.T("HTTP/3 and HTTP/2"))
	case len(o.HTTP) == 1 && o.HTTP[0] == "h3":
		parts = append(parts, locale.T("HTTP/3 only"))
	case len(o.HTTP) == 1:
		parts = append(parts, locale.T("HTTP/2 only"))
	}
	if len(o.HTTP) > 0 && !o.Handshake {
		parts = append(parts, locale.T("no handshake detour"))
	}
	if o.Block {
		parts = append(parts, locale.T("random address"))
	}
	if o.Unreliable {
		parts = append(parts, locale.T("unreliable"))
	}
	return strings.Join(parts, " · ")
}

// WarpMisfitText — адрес host не подходит выбранной версии HTTP; "" — подходит.
func WarpMisfitText(l warp.ServerLists, host string) (text, use string) {
	only, use := l.Misfit(host)
	switch only {
	case "h3":
		return locale.T("This address works only over HTTP/3."), use
	case "h2":
		return locale.T("This address works only over HTTP/2."), use
	}
	return "", ""
}

// WarpServerRows — список Server; ключ строки — адрес, который пишется в узел, или
// блок, из которого его берут.
func WarpServerRows(l warp.ServerLists) []treepick.Row {
	rows := []treepick.Row{{Header: true, Text: locale.T("Direct")}}
	for _, o := range l.Rows() {
		row := treepick.Row{Key: o.Host, Text: o.Host, Detail: warpDirectNote(o)}
		if o.IPv6 {
			row.Badge = ipv6Badge
		}
		rows = append(rows, row)
	}
	if gateways := l.Gateways(); len(gateways) > 0 {
		rows = append(rows, treepick.Row{Header: true, Text: locale.T("Through a NAT64 gateway")})
		for _, o := range gateways {
			rows = append(rows, treepick.Row{Key: o.Host, Text: WarpGatewayName(*o.Gateway), Badge: ipv6Badge, Detail: o.Shown})
		}
	}
	return rows
}

// WarpNameField — поле имени сайта: список готовых names, своё имя и кубик.
func WarpNameField(names func() []string) (*treepick.Combo, fyne.CanvasObject) {
	c := treepick.NewCombo(func() []treepick.Row { return treepick.TextRows(names()) })
	return c, c.With(randomButton(func() {
		list := names()
		for tries := 0; len(list) > 1 && tries < 20; tries++ {
			if name := list[rand.Intn(len(list))]; name != c.Entry.Text {
				c.Entry.SetText(name)
				return
			}
		}
	}))
}

// warpEndpointField — поле «адрес:порт» вкладки Manual: список, свой адрес и кубик.
type warpEndpointField struct {
	row   *fynewidget.SettingsRow
	entry *widget.Entry
	lists func() warp.ServerLists
}

func newWarpEndpointField(placeholder string, lists func() warp.ServerLists) *warpEndpointField {
	f := &warpEndpointField{lists: lists}
	c := treepick.NewCombo(func() []treepick.Row { return WarpServerRows(lists()) })
	f.entry = c.Entry
	f.entry.SetPlaceHolder(placeholder)
	f.entry.OnChanged = func(string) { f.showNote() }
	host := func() string {
		h, _, _ := net.SplitHostPort(strings.TrimSpace(f.entry.Text))
		return h
	}
	c.Selected = func() string {
		if block := lists().BlockOf(host()); block != "" {
			return block
		}
		return host()
	}
	c.OnPick = func(h string) {
		if picked := lists().RandomInBlock(h, nil); picked != "" {
			h = picked
		}
		f.entry.SetText(net.JoinHostPort(h, strconv.Itoa(lists().Ports(h)[0])))
	}
	dice := randomButton(func() {
		h, port, err := net.SplitHostPort(strings.TrimSpace(f.entry.Text))
		if err != nil {
			h, port = "", ""
		}
		now, _ := strconv.Atoi(port)
		h, now = lists().Random(h, now, nil)
		f.entry.SetText(net.JoinHostPort(h, strconv.Itoa(now)))
	})
	f.row = warpRow(locale.T("Endpoint"), c.With(dice))
	return f
}

// showNote — пояснение к адресу в поле: шлюз или не та версия HTTP.
func (f *warpEndpointField) showNote() {
	note := ""
	if host, _, err := net.SplitHostPort(strings.TrimSpace(f.entry.Text)); err == nil {
		if note, _ = WarpMisfitText(f.lists(), host); warp.Nat64Of(host) != nil {
			note = locale.T(WarpNat64NoteText)
		}
	}
	f.row.SetNote(note)
}

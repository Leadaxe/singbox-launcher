package dialogs

// warp_servers.go — адреса WARP для выбора: прямые и за шлюзом NAT64. Общее у окна
// сервера (tabs/source_warp_server.go) и вкладки Manual окна «Get WARP».

import (
	"net"
	"strconv"
	"strings"

	"fyne.io/fyne/v2/container"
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

// warpDirectNote — пояснение к прямому адресу.
func warpDirectNote(o warp.ServerOption) string {
	var parts []string
	if o.Recommended {
		parts = append(parts, locale.T("recommended"))
	}
	// Адрес, где в наших замерах отвечал один HTTP/3, не помечен: это замер одной сети.
	if len(o.HTTP) == 2 {
		parts = append(parts, locale.T("HTTP/3 and HTTP/2"))
	}
	return strings.Join(parts, " · ")
}

// WarpServerRows — список Server; ключ строки — адрес, который пишется в узел.
func WarpServerRows(l warp.ServerLists) []treepick.Row {
	rows := []treepick.Row{{Header: true, Text: locale.T("Direct")}}
	for _, o := range l.Direct() {
		rows = append(rows, treepick.Row{Key: o.Host, Text: o.Host, Detail: warpDirectNote(o)})
	}
	if gateways := l.Gateways(); len(gateways) > 0 {
		rows = append(rows, treepick.Row{Header: true, Text: locale.T("Through a NAT64 gateway")})
		for _, o := range gateways {
			detail := o.Shown
			if o.Gateway.Slow {
				detail += " · " + locale.T("slower")
			}
			rows = append(rows, treepick.Row{Key: o.Host, Text: WarpGatewayName(*o.Gateway), Badge: ipv6Badge, Detail: detail})
		}
	}
	return rows
}

// warpEndpointField — поле «адрес:порт» вкладки Manual: список, свой адрес и кубик.
type warpEndpointField struct {
	row   *fynewidget.SettingsRow
	entry *widget.SelectEntry
	lists func() warp.ServerLists
	// hosts — строка списка → адрес шлюза.
	hosts map[string]string
}

func newWarpEndpointField(placeholder string, lists func() warp.ServerLists) *warpEndpointField {
	f := &warpEndpointField{entry: widget.NewSelectEntry(nil), lists: lists}
	f.entry.SetPlaceHolder(placeholder)
	f.entry.OnChanged = func(s string) {
		if host := f.hosts[s]; host != "" { // выбран город: в поле встаёт его адрес
			f.entry.SetText(f.endpoint(host))
			return
		}
		note := ""
		if host, _, err := net.SplitHostPort(strings.TrimSpace(s)); err == nil && warp.Nat64Of(host) != nil {
			note = locale.T(WarpNat64NoteText)
		}
		f.row.SetNote(note)
	}
	dice := randomButton(func() {
		host, port, err := net.SplitHostPort(strings.TrimSpace(f.entry.Text))
		if err != nil {
			host, port = "", ""
		}
		now, _ := strconv.Atoi(port)
		host, now = f.lists().Random(host, now, nil)
		f.entry.SetText(net.JoinHostPort(host, strconv.Itoa(now)))
	})
	f.row = warpRow(locale.T("Endpoint"), container.NewBorder(nil, nil, nil, dice, f.entry))
	f.refresh()
	return f
}

func (f *warpEndpointField) endpoint(host string) string {
	return net.JoinHostPort(host, strconv.Itoa(f.lists().Ports(host)[0]))
}

// refresh — список под нынешние настройки формы.
func (f *warpEndpointField) refresh() {
	f.hosts = map[string]string{}
	var options []string
	for _, o := range f.lists().Direct() {
		options = append(options, f.endpoint(o.Host))
	}
	for _, o := range f.lists().Gateways() {
		name := WarpGatewayName(*o.Gateway) + " · " + ipv6Badge
		f.hosts[name] = o.Host
		options = append(options, name)
	}
	f.entry.SetOptions(options)
}

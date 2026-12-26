// File source_proxy_hint.go — подсказка «Add as HTTPS proxy» в строке подписки,
// которая ни разу не загрузилась, и окно подтверждения. Тексты и порядок — как
// в L×Box.
package tabs

import (
	"net"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

func addAsProxyText(link string) string {
	if proxyOverTLS(link) {
		return locale.T("Add as HTTPS proxy")
	}
	return locale.T("Add as HTTP proxy")
}

func proxyOverTLS(link string) bool { return strings.HasPrefix(link, "proxy-https://") }

// proxyHintPart — предложение в строке подписки; пустое — предлагать нечего.
func proxyHintPart(src *corestate.Source, onTap func()) fynewidget.RowPart {
	link, ok := wizardbusiness.FailedSubscriptionProxy(src)
	if !ok {
		return fynewidget.RowPart{}
	}
	return fynewidget.RowPart{
		Text:    addAsProxyText(link),
		Color:   theme.ColorNameHyperlink,
		Tapped:  onTap,
		ToolTip: locale.T("Is this a proxy, not a subscription?"),
	}
}

// showAddAsProxyDialog — подтверждение; до Add ничего не меняется.
func showAddAsProxyDialog(p *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, sourceID string) {
	p.MergeGUIToModel()
	m := p.Model()
	if m == nil {
		return
	}
	var src *corestate.Source
	for i := range m.Sources {
		if m.Sources[i].ID == sourceID {
			src = &m.Sources[i]
			break
		}
	}
	link, ok := wizardbusiness.FailedSubscriptionProxy(src)
	if !ok {
		return
	}
	content, skipCert := addAsProxyContent(src, link)
	d := dialog.NewCustomConfirm(addAsProxyText(link), locale.T("Add"), locale.T("Cancel"), content, func(ok bool) {
		if !ok {
			return
		}
		newID, err := wizardbusiness.ReplaceSubscriptionWithProxy(p.Model(), sourceID, skipCert())
		if err != nil {
			dialog.ShowError(locale.LocalErr(err), guiState.Window)
			return
		}
		if newID != "" {
			// Строк не прибавилось — сама подсветка новых не сработает.
			startCopyHighlight(rowKey{id: newID})
			p.SourcesChanged(wizardpresentation.SourcesChange{})
		}
	}, guiState.Window)
	d.Resize(fyne.NewSize(480, d.MinSize().Height))
	d.Show()
}

// addAsProxyContent — что добавится, и ответ «не проверять сертификат».
func addAsProxyContent(src *corestate.Source, link string) (fyne.CanvasObject, func() bool) {
	box := container.NewVBox()
	line := func(text string) *widget.Label {
		l := widget.NewLabel(text)
		l.Wrapping = fyne.TextWrapWord
		box.Add(l)
		return l
	}
	u, err := url.Parse(link)
	if err != nil {
		u = &url.URL{}
	}
	name := strings.TrimSpace(src.Name)
	if name == "" {
		name = u.Fragment
	}
	if name != "" {
		line(name).TextStyle = uitheme.Heading
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if proxyOverTLS(link) {
			port = "443"
		}
	}
	address := net.JoinHostPort(u.Hostname(), port)
	if user := u.User.Username(); user != "" {
		address += "\n" + locale.Tf("Username: %s", user)
	}
	line(address)
	line(locale.T("Replaces the subscription entry in the list."))
	if !proxyOverTLS(link) {
		return fynewidget.NewSettingsBlock("", fynewidget.SettingsContent(box)), func() bool { return false }
	}
	if wizardbusiness.ProxyCertCheckFailed(src) {
		box.Add(fynewidget.NewLevelLabel(locale.T("The server certificate did not pass verification. While verification is on, this proxy will not connect."), widget.WarningImportance))
	}
	row, skip := fynewidget.NewSwitchRow(locale.T("Do not verify the certificate"),
		locale.T("If turned on, someone on the network could pose as this proxy and see your username, password and unencrypted traffic."), nil)
	return fynewidget.NewSettingsBlock("", fynewidget.SettingsContent(box), row), func() bool { return skip.Checked }
}

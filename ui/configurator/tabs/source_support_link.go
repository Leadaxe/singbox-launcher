package tabs

import (
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/urlsafe"
)

// supportLink — ссылка провайдера на поддержку или страницу подписки:
// meta.SupportURL, без неё meta.ProfileWebPageURL. Значок — самолётик у
// Telegram, иначе цепочка. ok=false — ссылки нет. Небезопасная схема
// показывается, но не открывается (urlsafe).
func supportLink(meta *sourceDiag) (icon fyne.Resource, link string, open func(), ok bool) {
	if meta == nil {
		return nil, "", nil, false
	}
	raw := strings.TrimSpace(meta.supportURL())
	if raw == "" {
		raw = strings.TrimSpace(meta.profileWebPageURL())
	}
	if raw == "" {
		return nil, "", nil, false
	}
	icon = icons.Link
	if isTelegramURL(raw) {
		icon = icons.Send
	}
	return icon, raw, func() {
		if !urlsafe.IsSafeAnnounceURL(raw) {
			return
		}
		if err := platform.OpenURL(raw); err != nil {
			debuglog.WarnLog("source support link: open %q failed: %v", raw, err)
		}
	}, true
}

// supportLinkButton — supportLink кнопкой с адресом в подсказке; nil — ссылки
// нет.
func supportLinkButton(meta *sourceDiag) *ttwidget.Button {
	icon, link, open, ok := supportLink(meta)
	if !ok {
		return nil
	}
	btn := fynewidget.NewIconButton(icon, link, open)
	btn.Importance = widget.LowImportance
	return btn
}

// isTelegramURL reports whether raw is a Telegram link: scheme tg:// or a
// t.me / telegram.* host.
func isTelegramURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Scheme, "tg") {
		return true
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "t.me", "telegram.me", "telegram.org", "telegram.dog":
		return true
	}
	return strings.HasSuffix(host, ".t.me")
}

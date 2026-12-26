// Package tailscaledoc — кнопки «?» у галок и полей Tailscale: наведение
// показывает подсказку, нажатие открывает страницу официальной документации
// Tailscale о той же настройке (просьба владельца 12.12). Образец — кнопка
// «?» у фильтра группы и у поля ссылок на вкладке источников.
//
// Пакет общий для окна добавления узла (dialogs) и блока Tailscale в
// настройках узла (tabs): адрес одной настройки в обоих окнах один.
//
// Адреса — прямые /docs/…: старые tailscale.com/kb/NNNN/… Tailscale
// перенаправляет сюда же, лишний переход не нужен. Три настройки записи
// Taildrop (буфер и ссылки, «Загрузки», двойная копия) — свои у лаунчера,
// страницы у Tailscale о них нет, и кнопки у них нет.
package tailscaledoc

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

const (
	AuthKeyURL       = "https://tailscale.com/docs/features/access-control/auth-keys"
	ControlURLURL    = "https://tailscale.com/docs/reference/tailscale-cli/up" // --login-server: отдельной страницы нет
	HostnameURL      = "https://tailscale.com/docs/concepts/machine-names"
	EphemeralURL     = "https://tailscale.com/docs/features/ephemeral-nodes"
	SubnetRoutesURL  = "https://tailscale.com/docs/features/subnet-routers" // Advertise routes и Accept routes
	TaildropURL      = "https://tailscale.com/docs/features/taildrop"
	AdvertiseExitURL = "https://tailscale.com/docs/features/exit-nodes/configure"
	UseExitNodeURL   = "https://tailscale.com/docs/features/exit-nodes/use"
	TagsURL          = "https://tailscale.com/docs/features/tags"
)

// Button — компактная «?» (одна клетка 24×24), открывающая url.
func Button(url string) fyne.CanvasObject {
	b := ttwidget.NewButtonWithIcon("", icons.Help, func() {
		if err := platform.OpenURL(url); err != nil {
			debuglog.WarnLog("tailscale docs: %s not opened: %v", url, err)
		}
	})
	b.Importance = widget.LowImportance
	b.SetToolTip(locale.T("Tailscale documentation on this setting"))
	return container.NewGridWrap(fyne.NewSize(24, 24), b)
}

// With ставит «?» справа от o одной строкой. Прятать надо возвращённую
// строку, а не o: иначе кнопка останется висеть одна.
func With(o fyne.CanvasObject, url string) *fyne.Container {
	return container.NewBorder(nil, nil, nil, Button(url), o)
}

// File ipv6_unavailable.go — VPN не запустился, потому что Windows не дала
// туннелю IPv6-адрес (SPEC 219).
//
// Ядро пишет `configure tun interface: set ipv6 address: <текст Windows>`.
// Окончание — системный текст ошибки, на Windows другого языка он может прийти
// переведённым, поэтому ошибка узнаётся по началу, которое пишет само ядро.
// Чаще всего причина — IPv6, выключенный в реестре (DisabledComponents):
// тогда окно предлагает и включить его в Windows.
//
// go1.20-совместимо (Win7-джоба): без slices/maps/min/max/clear.
package core

import (
	"errors"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// ipv6AddressErrorMarker — часть текста ядра, по которой узнаётся ошибка.
const ipv6AddressErrorMarker = "set ipv6 address"

const varIPv6Enabled = "ipv6_enabled"

// Тексты окна (ключ = английский текст, SPEC 111).
const (
	ipv6OffInWindowsTitle  = "IPv6 is turned off in Windows"
	ipv6OffInWindowsText   = "The VPN did not start: IPv6 is turned off in Windows settings, so the tunnel could not get an IPv6 address."
	ipv6BlockedTitle       = "The tunnel could not get an IPv6 address"
	ipv6BlockedText        = "The VPN did not start: Windows did not let the tunnel use IPv6."
	ipv6OnInWindowsText    = "IPv6 is on in Windows settings, so something else blocks it, such as another network program."
	ipv6StartWithoutText   = "Start without IPv6 turns off Enable IPv6 in the launcher. You can turn it back on in Configurator → Settings."
	ipv6TurnOnWindowsText  = "Turn on IPv6 in Windows needs administrator rights and a Windows restart."
	ipv6StartWithoutButton = "Start without IPv6"
	ipv6TurnOnButton       = "Turn on IPv6 in Windows…"
	ipv6TurnedOnTitle      = "IPv6 is turned on in Windows"
	ipv6TurnedOnText       = "Restart Windows, then start the VPN."
	ipv6TurnOnFailedText   = "Could not turn on IPv6 in Windows: %s"
	// ipv6WaitingText — тот же ключ, что у команд службы (daemonRunWaitingText
	// собирается не на всех платформах).
	ipv6WaitingText = "Waiting for the administrator command…"
)

// isIPv6AddressError — текст ядра говорит, что туннелю не дали IPv6-адрес.
func isIPv6AddressError(text string) bool {
	return strings.Contains(text, ipv6AddressErrorMarker)
}

// showIPv6UnavailableIfMatches показывает окно IPv6 вместо общего окна
// ошибки запуска. false — ошибка не та, не Windows или окна нет; тогда
// вызывающий показывает ошибку как обычно.
func (ac *AppController) showIPv6UnavailableIfMatches(cause string) bool {
	if runtime.GOOS != "windows" || !isIPv6AddressError(cause) || !ac.hasUI() {
		return false
	}
	disabled, err := platform.IPv6DisabledInWindows()
	if err != nil {
		debuglog.WarnLog("ipv6: cannot read DisabledComponents: %v", err)
	}
	debuglog.WarnLog("ipv6: the tunnel got no IPv6 address (IPv6 off in Windows: %v): %s", disabled, cause)

	var title string
	var parts []string
	actions := []dialogs.Action{}
	switch {
	case disabled:
		title = locale.T(ipv6OffInWindowsTitle)
		parts = []string{locale.T(ipv6OffInWindowsText), locale.T(ipv6StartWithoutText), locale.T(ipv6TurnOnWindowsText)}
		actions = append(actions, ac.enableIPv6InWindowsAction())
	case err == nil:
		title = locale.T(ipv6BlockedTitle)
		parts = []string{locale.T(ipv6BlockedText) + " " + locale.T(ipv6OnInWindowsText), locale.T(ipv6StartWithoutText)}
	default:
		title = locale.T(ipv6BlockedTitle)
		parts = []string{locale.T(ipv6BlockedText), locale.T(ipv6StartWithoutText)}
	}
	actions = append(actions, ac.startWithoutIPv6Action())

	ac.UIService.ShowMainWindowOrFocusWizard()
	win := ac.UIService.MainWindow
	fyne.Do(win.RequestFocus)
	dialogs.ShowActions(win, title, strings.Join(parts, "\n\n"), actions, locale.T("Cancel"))
	return true
}

// startWithoutIPv6Action — снять Enable IPv6 и запустить VPN. При открытом
// локальном конфигураторе недоступна: его Save вернул бы галку.
func (ac *AppController) startWithoutIPv6Action() dialogs.Action {
	act := dialogs.Action{Label: locale.T(ipv6StartWithoutButton), Important: true}
	if ac.UIService.LocalWizardOpen() {
		act.Disabled = true
		act.Hint = locale.T("Close the configurator first")
		return act
	}
	act.Run = func(d *dialogs.ActionsDialog) {
		if ac.UIService.LocalWizardOpen() {
			d.SetStatus(locale.T("Close the configurator first"))
			return
		}
		d.Hide()
		go func() {
			if err := ac.StartWithoutIPv6(); err != nil {
				debuglog.ErrorLog("start without IPv6: %v", err)
				if !IsConfigRejected(err) { // отказ ядра уже показан
					ac.ShowRebuildError(err)
				}
			}
		}()
	}
	return act
}

// StartWithoutIPv6 снимает Enable IPv6 в state, пересобирает конфиг и
// запускает VPN через активный движок.
func (ac *AppController) StartWithoutIPv6() error {
	debuglog.InfoLog("start without IPv6: ipv6_enabled=false")
	if err := setLocalStateVars(ac, []state.SettingVar{{Name: varIPv6Enabled, Value: "false"}}); err != nil {
		return err
	}
	if err := ac.RebuildConfigIfDirty(true); err != nil {
		return err
	}
	StartSingBoxProcess()
	return nil
}

// enableIPv6InWindowsAction — удалить DisabledComponents (окно UAC) и
// попросить перезагрузить Windows. Компьютер лаунчер не перезагружает.
func (ac *AppController) enableIPv6InWindowsAction() dialogs.Action {
	return dialogs.Action{
		Label: locale.T(ipv6TurnOnButton),
		Run: func(d *dialogs.ActionsDialog) {
			d.SetBusyStatus(locale.T(ipv6WaitingText))
			go func() {
				err := platform.EnableIPv6InWindows()
				switch {
				case err == nil:
					debuglog.WarnLog("ipv6: DisabledComponents removed, Windows restart needed")
					d.Hide()
					dialogs.ShowInfo(ac.UIService.MainWindow, locale.T(ipv6TurnedOnTitle), locale.T(ipv6TurnedOnText))
				case errors.Is(err, platform.ErrElevationCancelled):
					debuglog.InfoLog("ipv6: the UAC prompt was cancelled")
					d.SetStatus(locale.T("The administrator prompt was cancelled."))
				default:
					debuglog.WarnLog("ipv6: turn on in Windows: %v", err)
					d.SetStatus(locale.Tf(ipv6TurnOnFailedText, err.Error()))
				}
			}()
		},
	}
}

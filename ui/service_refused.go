// File service_refused.go — настройки, которые служба выключила до разрешения
// администратора: запись в блоке сообщений и окно «Как разрешить» с командой.
package ui

import (
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/lxdclient"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	serviceRefusedTitleText   = "The service turned off some settings"                                                                                              // l10n-key
	serviceRefusedBodyText    = "The administrator of this computer has not allowed them: %s. Everything else works."                                               // l10n-key
	serviceRefusedIntroText   = "The service turned off these settings, because the administrator of the computer has not allowed them. Everything else works."     // l10n-key
	serviceRefusedRemoteText  = "To allow them, run this command on that computer. The service restarts, and the connection drops for a few seconds:"               // l10n-key
	serviceRefusedLocalText   = "To allow them, run this command as administrator. The service restarts, and the VPN drops for a few seconds:"                      // l10n-key
	serviceRefusedWindowsText = "To allow them, run this command in PowerShell opened as administrator. The service restarts, and the VPN drops for a few seconds:" // l10n-key
)

// serviceRefusedWidth — ширина окна с командой.
const serviceRefusedWidth float32 = 600

// updateRefusedNotice — запись, пока ядро службы работает без части настроек.
// Скрытая возвращается, когда состав выключенного меняется.
func (tab *CoreDashboardTab) updateRefusedNotice(running bool) {
	var list []lxdclient.RefusedSetting
	if running {
		list = tab.controller.ServiceRefusedSettings()
	}
	names := refusedSettingLines(list)
	key := strings.Join(names, "\n")
	if key == "" || key == tab.refusedHidden {
		tab.board.Set(noticeRefused)
		return
	}
	tab.board.Set(noticeRefused, boardNotice{
		Tone:   theme.ColorNameWarning,
		Title:  locale.T(serviceRefusedTitleText),
		Body:   locale.Tf(serviceRefusedBodyText, strings.Join(names, "; ")),
		Action: locale.T("How to allow"),
		Run: func() {
			command := allowSettingsHere(tab.controller, list)
			showRefusedSettings(tab.controller.UIService.MainWindow, locale.T(serviceRefusedTitleText), "", list, command, true)
		},
		Hide: func() {
			tab.refusedHidden = key
			tab.board.Set(noticeRefused)
		},
	})
}

func refusedSettingLines(list []lxdclient.RefusedSetting) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, core.RefusedSettingText(s))
	}
	return out
}

// showRefusedSettings — что выключено и команда администратору. before — текст
// над списком (итог Deploy); local — команда для этого компьютера.
func showRefusedSettings(win fyne.Window, title, before string, list []lxdclient.RefusedSetting, command string, local bool) {
	dlg := dialogs.NewCustom(title, refusedSettingsContent(win, before, list, command, local), nil, locale.T("Close"), win)
	dlg.Resize(fyne.NewSize(serviceRefusedWidth, dlg.MinSize().Height))
	dlg.Show()
}

func refusedSettingsContent(win fyne.Window, before string, list []lxdclient.RefusedSetting, command string, local bool) fyne.CanvasObject {
	text := func(s string) *widget.Label {
		l := widget.NewLabel(s)
		l.Wrapping = fyne.TextWrapWord
		return l
	}
	box := container.NewVBox()
	if before != "" {
		box.Add(text(before))
	}
	box.Add(text(locale.T(serviceRefusedIntroText)))
	names := text("• " + strings.Join(refusedSettingLines(list), "\n• "))
	names.TextStyle.Bold = true
	box.Add(names)
	if command != "" {
		label := serviceRefusedRemoteText
		if local {
			label = serviceRefusedLocalText
			if runtime.GOOS == "windows" {
				label = serviceRefusedWindowsText
			}
		}
		box.Add(wrappedCommandRow(win, label, command, local, serviceRefusedWidth-180))
	}
	return box
}

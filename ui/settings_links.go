package ui

import (
	"fyne.io/fyne/v2"

	"singbox-launcher/core"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/linkscheme"
	"singbox-launcher/internal/locale"
)

const openLinksText = "Open lxbox:// links in this app" // l10n-key

// linkHandlerControl — что умеет галка ссылок; у контроллера это система, в
// тесте — подставной ответ.
type linkHandlerControl interface {
	LinkHandlerState() core.LinkHandlerState
	SetLinkHandler(on bool) error
}

// buildLinkHandlerBlock — галка «Open lxbox:// links in this app» (SPEC 220):
// показывает, кого система откроет по ссылке, своего значения в
// settings.json у неё нет. Второе значение — refresh: перечитывает систему
// при выборе вкладки Settings.
func buildLinkHandlerBlock(ac *core.AppController) (fyne.CanvasObject, func()) {
	return linkHandlerBlock(ac, func(err error) { dialogs.ShowError(ac.UIService.MainWindow, err) },
		func(f func()) { go f() })
}

// linkHandlerBlock — то же без контроллера. async уводит вызовы системы с
// UI-потока: окно UAC и xdg-mime ждут.
func linkHandlerBlock(ctl linkHandlerControl, showError func(error), async func(func())) (fyne.CanvasObject, func()) {
	check := fynewidget.NewSwitch(nil)
	row := fynewidget.NewSettingsRow(locale.T(openLinksText), "", check)

	var show func(core.LinkHandlerState)
	apply := func(on bool) {
		check.Disable()
		async(func() {
			err := ctl.SetLinkHandler(on)
			st := ctl.LinkHandlerState()
			fyne.Do(func() {
				if err != nil {
					showError(err)
				}
				show(st)
			})
		})
	}
	show = func(st core.LinkHandlerState) {
		check.OnChanged = nil
		check.SetChecked(st.Holder == linkscheme.HolderThis)
		check.OnChanged = apply
		// Путь переносится где угодно, фразы — по словам.
		row.Note.Wrapping = fyne.TextWrapWord
		if st.Holder == linkscheme.HolderOther && !st.Handler.SystemChoice {
			row.Note.Wrapping = fyne.TextWrapBreak
		}
		row.SetNote(linkHandlerHint(st))
		if st.Locked || st.Permanent {
			check.Disable()
		} else {
			check.Enable()
		}
	}
	check.Disable() // до первого ответа системы
	refresh := func() {
		async(func() {
			st := ctl.LinkHandlerState()
			fyne.Do(func() { show(st) })
		})
	}
	refresh()
	return row, refresh
}

// linkHandlerHint — подсказка под галкой; "" — подсказывать нечего.
func linkHandlerHint(st core.LinkHandlerState) string {
	switch {
	case st.Locked:
		return locale.T("Change this in a normal start, not as administrator")
	case st.Permanent:
		return locale.T("macOS sets this up itself while the app is installed")
	case st.Holder == linkscheme.HolderOther && st.Handler.SystemChoice:
		return locale.T("Windows keeps another app for these links. Change it in Windows Settings → Apps → Default apps")
	case st.Holder == linkscheme.HolderOther:
		return locale.Tf("These links are now opened by: %s", st.Handler.Label())
	}
	return ""
}

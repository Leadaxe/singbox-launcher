package ui

import (
	"runtime"

	"fyne.io/fyne/v2"

	"singbox-launcher/core"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/configurator"
)

// OpenLink поднимает лаунчер и показывает, что несёт ссылка lxbox://
// (SPEC 220). Зовётся из любой горутины.
func OpenLink(ac *core.AppController, link string) {
	if runtime.GOOS == "darwin" {
		platform.RestoreDockIcon()
	}
	ac.UIService.ShowMainWindowOrFocusWizard()
	fyne.Do(func() { configurator.OpenLink(ac.UIService.MainWindow, link) })
}

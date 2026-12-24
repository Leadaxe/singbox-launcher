package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"

	"singbox-launcher/core"
	"singbox-launcher/internal/locale"
)

// ReadCurrentLogLevel — thin shim around core.ReadCurrentLogLevelFromState.
// Kept here as the canonical UI-facing accessor; the implementation moved
// to core/log_level.go so SPEC 059 debugapi /traffic/verbose can read the
// level without importing ui.
func ReadCurrentLogLevel(ac *core.AppController) (string, bool, error) {
	return core.ReadCurrentLogLevelFromState(ac)
}

// ApplyLogLevelAndReload — thin shim around core.ApplyLogLevelAndReloadCore.
// Active TCP/UDP connections will reset when sing-box restarts; UI callers
// should go through ConfirmAndApplyLogLevel below to show the confirm dialog.
func ApplyLogLevelAndReload(ac *core.AppController, level string) error {
	return core.ApplyLogLevelAndReloadCore(ac, level)
}

// ConfirmAndApplyLogLevel asks for user confirmation (one-line modal
// explaining that active connections will reset), then applies in the
// background. onDone fires on the UI thread, on success only. Errors are surfaced via dialog.
func ConfirmAndApplyLogLevel(ac *core.AppController, parent fyne.Window, level string, onDone func()) {
	if parent == nil {
		return
	}
	msg := locale.Tf("Switching sing-box log level to %q will reload the engine — active TCP/UDP connections will be reset.\n\nContinue?", level)
	dialog.ShowConfirm(locale.T("Reload sing-box?"), msg, func(yes bool) {
		if !yes {
			return
		}
		// В фоне: внутри пересборка config.json и проверка ядром.
		go func() {
			err := ApplyLogLevelAndReload(ac, level)
			fyne.Do(func() {
				if err != nil {
					// Отказ ядра сборка уже показала своим диалогом.
					if !core.IsConfigRejected(err) {
						dialog.ShowError(err, parent)
					}
					return
				}
				if onDone != nil {
					onDone()
				}
			})
		}()
	}, parent)
}

package ui

import (
	"errors"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
)

// saveSettings writes a change of settings.json for a control and tells the
// user when it did not reach the disk. false — nothing was saved: the control
// goes back to its previous position and the value is not applied in memory,
// otherwise the screen would promise what the next start takes back.
func saveSettings(win fyne.Window, binDir string, mutate func(*locale.Settings)) bool {
	err := locale.UpdateSettings(binDir, mutate)
	if err == nil {
		return true
	}
	debuglog.ErrorLog("ui: settings not saved: %v", err)
	dialogs.ShowError(win, errors.New(locale.Tf("Settings were not saved: %s", err.Error())))
	return false
}

// setCheckQuietly moves a checkbox without calling its OnChanged.
func setCheckQuietly(c *widget.Check, checked bool) {
	onChanged := c.OnChanged
	c.OnChanged = nil
	c.SetChecked(checked)
	c.OnChanged = onChanged
}

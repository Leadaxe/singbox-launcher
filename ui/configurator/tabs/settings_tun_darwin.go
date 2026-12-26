//go:build darwin

package tabs

import (
	"errors"
	"strings"

	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// maybeTunOffDarwin при снятии TUN на macOS: не даёт выключить, пока ядро запущено;
// после остановки удаляет остатки ядра (core.RemoveTunLeftovers).
// Возвращает true, если снятие галки отменено (чекбокс возвращён в true).
func maybeTunOffDarwin(presenter *wizardpresentation.WizardPresenter, model *wizardmodels.WizardModel, td *wizardtemplate.TemplateData, varName string, chk *widget.Check) bool {
	if varName != "tun" || presenter == nil || model == nil || td == nil || chk == nil {
		return false
	}
	// У подключённой машины своё ядро и свои файлы: этот Mac ни при чём.
	if model.Target.Normalized().IsRemote() {
		return false
	}

	st := model.SettingsVars
	vars := td.Vars
	raw := td.RawTemplate
	v, overridden := model.SettingsVars[varName]
	prevTrue := strings.TrimSpace(wizardtemplate.DisplaySettingValueFor(vars, st, raw, varName, model.Target.Normalized())) == "true"
	if overridden {
		prevTrue = v == "true"
	}
	if !prevTrue {
		return false
	}

	ac := presenter.Controller()
	if ac == nil || ac.RunningState == nil {
		return false
	}
	if why := ac.TunOffRefusal(true); why != "" {
		dialog.ShowError(errors.New(why), presenter.DialogParent())
		chk.SetChecked(true)
		return true
	}
	if ac.FileService == nil {
		return false
	}

	experimental, _, err := wizardbusiness.EffectiveConfigSection(model, "experimental")
	if err != nil {
		debuglog.WarnLog("maybeTunOffDarwin: EffectiveConfigSection: %v", err)
	}
	if err := ac.RemoveTunLeftovers(experimental); err != nil {
		dialog.ShowError(err, presenter.DialogParent())
	}
	return false
}

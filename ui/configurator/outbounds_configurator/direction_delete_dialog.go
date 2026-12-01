// File direction_delete_dialog.go — подтверждение удаления Направления с
// перечнем задетого и одной целью замены (SPEC 203, тексты общие с L×Box).
package outbounds_configurator

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// showDeleteDirectionDialog спрашивает подтверждение и цель замены; onDelete
// получает выбранную цель ("" — переводить нечего).
func showDeleteDirectionDialog(parent fyne.Window, model *wizardmodels.WizardModel, tag string, onDelete func(target string)) {
	imp := wizardbusiness.DirectionDeleteImpactOf(model, tag)
	if parent == nil {
		target := ""
		if imp.NeedsTarget() {
			target = wizardbusiness.DefaultReplacementTarget(wizardbusiness.DirectionReplacementTargets(model, tag))
		}
		onDelete(target)
		return
	}

	line := func(text string) *widget.Label {
		l := widget.NewLabel(text)
		l.Wrapping = fyne.TextWrapWord
		return l
	}
	header := func(text string) *widget.Label {
		l := line(text)
		l.TextStyle = fyne.TextStyle{Bold: true}
		return l
	}
	list := func(format string, names []string) *widget.Label {
		return line("• " + locale.Tf(format, strings.Join(names, ", ")))
	}

	box := container.NewVBox(line(locale.Tf("Direction %s will be deleted.", tag)))
	target := ""
	if imp.Empty() {
		box.Add(line(locale.T("Nothing refers to it.")))
	}
	if imp.NeedsTarget() {
		targets := wizardbusiness.DirectionReplacementTargets(model, tag)
		target = wizardbusiness.DefaultReplacementTarget(targets)
		sel := widget.NewSelect(targets, func(v string) { target = v })
		sel.SetSelected(target)
		box.Add(container.NewBorder(nil, nil, widget.NewLabel(locale.T("Switch to")), nil, sel))
		box.Add(header(locale.T("These will switch to the chosen target:")))
		if len(imp.Rules) > 0 {
			box.Add(list("Rules: %s", imp.Rules))
		}
		if imp.RouteFinal {
			box.Add(line("• " + locale.T("Default route")))
		}
		if len(imp.DNS) > 0 {
			box.Add(list("DNS servers: %s", imp.DNS))
		}
	}
	if len(imp.Detours) > 0 || len(imp.Groups) > 0 || len(imp.Directions) > 0 {
		box.Add(header(locale.T("These lose the link:")))
		if len(imp.Detours) > 0 {
			box.Add(list("Detour and chains: %s", imp.Detours))
		}
		if len(imp.Groups) > 0 {
			box.Add(list("Groups: %s", imp.Groups))
		}
		if len(imp.Directions) > 0 {
			box.Add(list("Direction options: %s", imp.Directions))
		}
	}

	d := dialog.NewCustomConfirm(locale.T("Delete Direction?"), locale.T("Delete"), locale.T("Cancel"), box,
		func(ok bool) {
			if ok {
				onDelete(target)
			}
		}, parent)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

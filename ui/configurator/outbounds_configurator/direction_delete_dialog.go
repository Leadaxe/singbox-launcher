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
	"singbox-launcher/internal/uitheme"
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
			target = wizardbusiness.DefaultReplacementTarget(model, wizardbusiness.DirectionReplacementTargets(model, tag))
		}
		onDelete(target)
		return
	}

	line, header, list := deleteDialogLine, deleteDialogHeader, deleteDialogList
	box := container.NewVBox(line(locale.Tf("Direction %s will be deleted.", tag)))
	target := ""
	if imp.Empty() {
		box.Add(line(locale.T("Nothing refers to it.")))
	}
	if imp.NeedsTarget() {
		var block fyne.CanvasObject
		block, target = NewSwitchTargetBlock(model, wizardbusiness.DirectionReplacementTargets(model, tag),
			imp.Rules, imp.RouteFinal, imp.DNS, func(v string) { target = v })
		box.Add(block)
	}
	if len(imp.Detours) > 0 || len(imp.Groups) > 0 || len(imp.Directions) > 0 {
		box.Add(header(locale.T("These lose the link:")))
		if len(imp.Detours) > 0 {
			box.Add(list(locale.Tf("Detour and chains: %s", strings.Join(imp.Detours, ", "))))
		}
		if len(imp.Groups) > 0 {
			box.Add(list(locale.Tf("Groups: %s", strings.Join(imp.Groups, ", "))))
		}
		if len(imp.Directions) > 0 {
			box.Add(list(locale.Tf("Direction options: %s", strings.Join(imp.Directions, ", "))))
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

// NewSwitchTargetBlock — выбор «Switch to» одной цели замены и перечень
// одиночных целей, которые на неё перейдут (SPEC 203). Общий для удаления
// Направления и группы. Возвращает блок и цель по умолчанию
// (DefaultReplacementTarget); onPick узнаёт о смене выбора.
func NewSwitchTargetBlock(model *wizardmodels.WizardModel, targets, rules []string, final bool, dns []string, onPick func(string)) (fyne.CanvasObject, string) {
	def := wizardbusiness.DefaultReplacementTarget(model, targets)
	sel := widget.NewSelect(targets, onPick)
	sel.SetSelected(def)
	box := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel(locale.T("Switch to")), nil, sel),
		deleteDialogHeader(locale.T("These will switch to the chosen target:")),
	)
	if len(rules) > 0 {
		box.Add(deleteDialogList(locale.Tf("Rules: %s", strings.Join(rules, ", "))))
	}
	if final {
		box.Add(deleteDialogLine("• " + locale.T("Default route")))
	}
	if len(dns) > 0 {
		box.Add(deleteDialogList(locale.Tf("DNS servers: %s", strings.Join(dns, ", "))))
	}
	return box, def
}

// Ловушка Fyne: текст без Wrapping задаёт окну min-width по длине строки.
func deleteDialogLine(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}

func deleteDialogHeader(text string) *widget.Label {
	l := deleteDialogLine(text)
	l.TextStyle = uitheme.Heading
	return l
}

// deleteDialogList — пункт перечня; text уже переведён (ключ литералом у
// вызова, иначе проверка локали его не видит).
func deleteDialogList(text string) *widget.Label {
	return deleteDialogLine("• " + text)
}

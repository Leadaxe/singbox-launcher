package tabs

import (
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Подписи — те же, что в L×Box.
const (
	directDetourTitleText = "Direct connections via detour"
	directDetourHintText  = "Off: devices connect to each other directly, bypassing the detour server. On: all Tailscale traffic goes through it."
)

// directDetourRow — переключатель direct_via_detour под Detour: прямые соединения
// Tailscale. Виден у своего узла Tailscale, когда detour есть, свой или папки.
type directDetourRow struct {
	row     *fynewidget.SettingsRow
	on      *fynewidget.Switch
	filling bool
}

// newDirectDetourRow — onSwitch получает выбор человека.
func newDirectDetourRow(onSwitch func(on bool)) *directDetourRow {
	b := &directDetourRow{}
	b.row, b.on = fynewidget.NewSwitchRow(locale.T(directDetourTitleText), locale.T(directDetourHintText), func(on bool) {
		if !b.filling {
			onSwitch(on)
		}
	})
	b.row.Hide()
	return b
}

// show — переключатель, который до ядра не дойдёт, неактивен и называет причину.
func (b *directDetourRow) show(m *wizardmodels.WizardModel, link wizardmodels.NodeLink, node *wizardmodels.Node, folderID string) {
	if m == nil || node == nil || node.Kind != wizardmodels.SourceKindServer || inSubscription(m, link) {
		b.row.Hide()
		return
	}
	core := ""
	if build.CoreVersionForTarget != nil {
		core = strings.TrimSpace(build.CoreVersionForTarget(m.Target.Normalized()))
	}
	r := stateedit.DirectDetourOf(m.Sources, node, folderID, core)
	if !r.Visible {
		b.row.Hide()
		return
	}
	b.filling = true
	b.on.SetChecked(r.On)
	b.filling = false
	note := locale.T(directDetourHintText)
	switch {
	case r.MinCore != "":
		note = locale.Tf(r.Why, r.MinCore)
	case r.Why != "":
		note = locale.T(r.Why)
	}
	b.row.SetNote(note)
	if r.Why == "" {
		b.on.Enable()
	} else {
		b.on.Disable()
	}
	b.row.SetEnabled(r.Why == "")
	b.row.Show()
}

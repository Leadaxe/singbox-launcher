package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Подписи — те же, что в L×Box (контракт 1.1.280).
const (
	warpProfileBlockTitle  = "WARP" // имя сервиса, не переводится
	warpProfileBlockNote   = "Only for Cloudflare WARP servers."
	warpProfileTitleText   = "Official WARP format"
	warpProfileHintText    = "Connects the way the Cloudflare app does. If WARP does not connect, turn this off."
	warpProfileHeadersText = "Not available: the server has AmneziaWG headers (S1–S4, H1–H4) that WARP does not understand."
	warpProfileCoreText    = "Not available: needs VPN core %s or newer."
)

// warpProfileBlock — переключатель warp_profile окна сервера. Виден у своего
// сервера WARP по WireGuard (у узла подписки записи нет).
type warpProfileBlock struct {
	content fyne.CanvasObject
	row     *fynewidget.SettingsRow
	on      *fynewidget.Switch
	filling bool
}

// newWarpProfileBlock — onSwitch получает выбор человека.
func newWarpProfileBlock(onSwitch func(on bool)) *warpProfileBlock {
	b := &warpProfileBlock{}
	b.row, b.on = fynewidget.NewSwitchRow(locale.T(warpProfileTitleText), locale.T(warpProfileHintText), func(on bool) {
		if !b.filling {
			onSwitch(on)
		}
	})
	b.content = container.NewVBox(widget.NewSeparator(),
		fynewidget.NewSettingsBlock(warpProfileBlockTitle, b.row).WithNote(locale.T(warpProfileBlockNote)))
	b.content.Hide()
	return b
}

// show — переключатель, который до ядра не дойдёт, неактивен и называет причину.
func (b *warpProfileBlock) show(m *wizardmodels.WizardModel, link wizardmodels.NodeLink, node *wizardmodels.Node) {
	if m == nil || node == nil || node.Kind != wizardmodels.SourceKindServer || inSubscription(m, link) {
		b.content.Hide()
		return
	}
	core := ""
	if build.CoreVersionForTarget != nil {
		core = strings.TrimSpace(build.CoreVersionForTarget(m.Target.Normalized()))
	}
	v := config.JudgeWarpProfile(node.Body, node.WarpProfile, core)
	if !v.Applies {
		b.content.Hide()
		return
	}
	b.filling = true
	b.on.SetChecked(v.On)
	b.filling = false
	note, works := locale.T(warpProfileHintText), true
	switch {
	case v.ForeignHeaders:
		note, works = locale.T(warpProfileHeadersText), false
	case v.OldCore:
		note, works = locale.Tf(warpProfileCoreText, v.MinCore), false
	}
	b.row.SetNote(note)
	if works {
		b.on.Enable()
	} else {
		b.on.Disable()
	}
	b.row.SetEnabled(works)
	b.content.Show()
}

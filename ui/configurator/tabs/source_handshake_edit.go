// File source_handshake_edit.go — строка «Handshake detour» окна сервера: через
// какой jump-сервер открывается туннель WARP (контракт 1.1.261). Что можно выбрать и
// попадёт ли сервер в VPN, решает business.HandshakeRowOf; здесь только вид.
package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	"singbox-launcher/ui/configurator/treepick"
)

const (
	handshakeTitleText        = "Handshake detour"
	handshakeHintText         = "WARP opens through a jump server and keeps its country. Traffic then goes directly."
	handshakeSetText          = "WARP opens through %s, then traffic goes directly. Websites see that server's country."
	handshakeGroupText        = "WARP opens through the server chosen in %s, then traffic goes directly."
	handshakeNewChoiceText    = "A new choice takes effect the next time WARP opens, for example after a restart of the VPN."
	handshakeDirectNowText    = "Direct is selected: the next time WARP opens, it exits in your country."
	handshakeDetourSetText    = "Not available with a detour server."
	handshakeNotAvailableText = "Not available: %s."
	handshakeLostText         = "%s is not available, so this server is left out of the VPN. Pick another jump server or none."
	handshakeLeftOutText      = "This server is left out of the VPN: %s."
	handshakeBothText         = "This server is left out of the VPN: it has both a detour server and a jump server. Keep one of them."
	handshakeCoreText         = "Needs core 1.15. Choose it on the Local tab, in the Core row."
	handshakeCoreOldRCText    = "Needs core %s or newer. Installed: %s."
	handshakeCoreMachineText  = "Needs core 1.15. Install it on the machine yourself."
	handshakeUntilThenText    = "Until then this server is left out of the VPN."

	warmupTitleText   = "Warm up the direct path"
	warmupCoreAnyText = "Needs core %s or newer."

	handshakeModeTitleText = "Mode"
	handshakeModeCoreText  = "Needs VPN core %s or newer."
)

// handshakeModes — как открывается туннель; подпись под строкой говорит о выбранном.
var handshakeModes = []struct {
	mode       config.HandshakeMode
	name, hint string
}{
	{config.HandshakeAuto, "Auto", "First over UDP; if that does not work, through a temporary HTTP/2 tunnel."},              // l10n-key
	{config.HandshakeH3, "UDP only", "Without UDP through the jump server the node does not open."},                          // l10n-key
	{config.HandshakeH2, "Over HTTP/2", "Through a temporary HTTP/2 tunnel at once. A jump server with TCP only is enough."}, // l10n-key
}

// warmupChoices — положения прогрева; подпись под строкой говорит о выбранном.
var warmupChoices = []struct {
	mode       config.WarmupMode
	name, hint string
}{
	{config.WarmupAuto, "Auto", "Tries with and without the warm-up in turn."},                                     // l10n-key
	{config.WarmupAlways, "Always", "Warms up on every connect. Try it if the tunnel opens and then goes silent."}, // l10n-key
	{config.WarmupNever, "Never", "Connects without the warm-up."},                                                 // l10n-key
}

// handshakeNote — текст под строкой: что будет с сервером. enabled — можно ли
// открыть выбор: выбранный jump-сервер снимается всегда.
func handshakeNote(r wizardbusiness.HandshakeRow) (text string, imp widget.Importance, enabled bool) {
	needs := func() string {
		switch {
		case r.Machine:
			return locale.T(handshakeCoreMachineText)
		case core.CoreLineOf(r.Core) == core.CoreLinePreview: // 1.15, но ранняя
			return locale.Tf(handshakeCoreOldRCText, r.MinCore, r.Core)
		}
		return locale.T(handshakeCoreText)
	}
	if !r.Set {
		switch {
		case r.OldCore:
			return needs(), widget.MediumImportance, false
		case r.Detour:
			return locale.T(handshakeDetourSetText), widget.MediumImportance, false
		case r.Conflict != "":
			return locale.Tf(handshakeNotAvailableText, r.Conflict), widget.MediumImportance, false
		}
		return locale.T(handshakeHintText), widget.MediumImportance, true
	}
	switch {
	case r.OldCore:
		return needs() + " " + locale.T(handshakeUntilThenText), widget.DangerImportance, true
	case r.Detour:
		return locale.T(handshakeBothText), widget.DangerImportance, true
	case r.Conflict != "":
		return locale.Tf(handshakeLeftOutText, r.Conflict), widget.DangerImportance, true
	case r.Lost:
		return locale.Tf(handshakeLostText, r.Target), widget.DangerImportance, true
	}
	if r.Group != "" {
		return locale.Tf(handshakeGroupText, r.Target) + " " + locale.T(handshakeNewChoiceText), widget.MediumImportance, true
	}
	return locale.Tf(handshakeSetText, r.Target), widget.MediumImportance, true
}

type handshakeBlock struct {
	content *fynewidget.SettingsRow
	// warmup — «Warm up the direct path», видна при выбранном jump-сервере.
	warmup     *fynewidget.SettingsRow
	warmupMode *widget.Select
	// mode — «Mode», видна там же.
	mode       *fynewidget.SettingsRow
	modeSelect *widget.Select
	filling    bool
	picker     *treepick.Picker
	none       string
	row        wizardbusiness.HandshakeRow
	// directNow — выбран ли сейчас в группе Direct; ходит в ядро.
	directNow func(group string) bool
	asked     int
}

// newHandshakeBlock — onPick получает выбранную ссылку (nil — «нет»), onKey — правку
// тела узла: положение прогрева или режим.
func newHandshakeBlock(win fyne.Window, directNow func(group string) bool, onPick func(*wizardmodels.NodeLink), onKey func(set func(body map[string]interface{}))) *handshakeBlock {
	b := &handshakeBlock{none: locale.T("(none)"), directNow: directNow}
	b.picker = newDetourTreePicker(win, b.none)
	b.picker.Title = locale.T(handshakeTitleText)
	b.picker.OnChanged = func(sel string) {
		var link *wizardmodels.NodeLink
		if c := b.row.Choices[sel]; c.Link != nil {
			l := *c.Link
			link = &l
		}
		onPick(link)
	}
	names := make([]string, len(warmupChoices))
	for i, c := range warmupChoices {
		names[i] = locale.T(c.name)
	}
	b.warmupMode = widget.NewSelect(names, func(string) {
		if i := b.warmupMode.SelectedIndex(); !b.filling && i >= 0 {
			onKey(func(body map[string]interface{}) { config.SetWarmup(body, warmupChoices[i].mode) })
		}
	})
	b.warmup = fynewidget.NewSettingsRow(locale.T(warmupTitleText), locale.T(warmupChoices[0].hint),
		fynewidget.FixedWidth(sourceFieldWidth, b.warmupMode))
	b.warmup.Hide()
	modes := make([]string, len(handshakeModes))
	for i, c := range handshakeModes {
		modes[i] = locale.T(c.name)
	}
	b.modeSelect = widget.NewSelect(modes, func(string) {
		if i := b.modeSelect.SelectedIndex(); !b.filling && i >= 0 {
			onKey(func(body map[string]interface{}) { config.SetHandshakeMode(body, handshakeModes[i].mode) })
		}
	})
	b.mode = fynewidget.NewSettingsRow(locale.T(handshakeModeTitleText), locale.T(handshakeModes[0].hint),
		fynewidget.FixedWidth(sourceFieldWidth, b.modeSelect))
	b.mode.Hide()
	b.content = sourceFieldRow(locale.T(handshakeTitleText), b.picker.Widget())
	help := fynewidget.NewIconButton(icons.Help, locale.T("What it is and when it helps"), func() {
		name := "handshake-detour.md"
		if locale.GetLang() == "ru" {
			name = "handshake-detour.ru.md"
		}
		if err := platform.OpenURL(constants.ExplainedDocsBaseURL + name); err != nil {
			dialogs.ShowError(win, err)
		}
	})
	help.Importance = widget.LowImportance
	b.content.SetControl(container.NewHBox(help, fynewidget.FixedWidth(sourceFieldWidth, b.picker.Widget())))
	return b
}

// showWarmup — без jump-сервера прогрев ни на что не влияет, и строки нет; ядру,
// которое ключа не знает, сборка его не пишет, и выбирать нечего.
func (b *handshakeBlock) showWarmup(r wizardbusiness.HandshakeRow) {
	if !r.Applies || !r.Set || r.WarmupMinCore == "" {
		b.warmup.Hide()
		return
	}
	note := ""
	for i, c := range warmupChoices {
		if c.mode == r.Warmup {
			b.filling = true
			b.warmupMode.SetSelectedIndex(i)
			b.filling = false
			note = locale.T(c.hint)
		}
	}
	needs := ""
	switch {
	case r.WarmupOldCore:
		needs = r.WarmupMinCore
	case r.Warmup == config.WarmupAlways && r.WarmupAlwaysOldCore:
		needs = r.WarmupAlwaysMinCore
	}
	if needs != "" {
		note = locale.Tf(warmupCoreAnyText, needs)
		if r.Core != "" {
			note = locale.Tf(handshakeCoreOldRCText, needs, r.Core)
		}
	}
	b.warmup.SetNote(note)
	if r.WarmupOldCore {
		b.warmupMode.Disable()
	} else {
		b.warmupMode.Enable()
	}
	b.warmup.SetEnabled(!r.WarmupOldCore)
	b.warmup.Show()
}

// showMode — режим; на ядре, которое его не знает, строка серая и называет нужное.
func (b *handshakeBlock) showMode(r wizardbusiness.HandshakeRow) {
	if !r.Applies || !r.Set || r.ModeMinCore == "" {
		b.mode.Hide()
		return
	}
	note := ""
	for i, c := range handshakeModes {
		if c.mode == r.Mode {
			b.filling = true
			b.modeSelect.SetSelectedIndex(i)
			b.filling = false
			note = locale.T(c.hint)
		}
	}
	if r.ModeOldCore {
		note = locale.Tf(handshakeModeCoreText, r.ModeMinCore)
		b.modeSelect.Disable()
	} else {
		b.modeSelect.Enable()
	}
	b.mode.SetNote(note)
	b.mode.SetEnabled(!r.ModeOldCore)
	b.mode.Show()
}

// writeHandshakeKey — правка ключей Handshake detour в теле узла.
func writeHandshakeKey(node *wizardmodels.Node, set func(body map[string]interface{})) error {
	scheme, ob := nodeFormBodyOf(node)
	if ob == nil {
		return nil
	}
	set(ob)
	return writeNodeFormBody(node, scheme, ob)
}

// show — вид под новое состояние узла. false — у протокола такой настройки нет.
func (b *handshakeBlock) show(r wizardbusiness.HandshakeRow) bool {
	b.row = r
	b.asked++
	b.showWarmup(r)
	b.showMode(r)
	if !r.Applies {
		b.content.Hide()
		return false
	}
	b.picker.SetOptions(r.Options, r.Selected, r.Choices)
	text, imp, enabled := handshakeNote(r)
	if enabled {
		b.picker.Enable()
	} else {
		b.picker.Disable()
	}
	if imp == widget.MediumImportance {
		imp = widget.LowImportance
	}
	b.content.Note.Importance = imp
	b.content.SetNote(text)
	b.content.Show()
	if r.Group != "" && !r.Lost && !r.OldCore && !r.Detour && r.Conflict == "" {
		go func(asked int) {
			if !b.directNow(r.Group) {
				return
			}
			fyne.Do(func() {
				if b.asked != asked { // строка уже о другом
					return
				}
				b.content.Note.Importance = widget.WarningImportance
				b.content.SetNote(locale.T(handshakeDirectNowText) + " " + locale.T(handshakeNewChoiceText))
			})
		}(b.asked)
	}
	return true
}

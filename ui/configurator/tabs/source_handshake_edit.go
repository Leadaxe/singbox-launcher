// File source_handshake_edit.go — строка «Handshake detour» окна сервера: через
// какой jump-сервер открывается туннель WARP (контракт 1.1.261). Что можно выбрать и
// попадёт ли сервер в VPN, решает business.HandshakeRowOf; здесь только вид.
package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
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
)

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
	picker  *treepick.Picker
	none    string
	row     wizardbusiness.HandshakeRow
	// directNow — выбран ли сейчас в группе Direct; ходит в ядро.
	directNow func(group string) bool
	asked     int
}

// newHandshakeBlock — onPick получает выбранную ссылку (nil — «нет»).
func newHandshakeBlock(win fyne.Window, directNow func(group string) bool, onPick func(*wizardmodels.NodeLink)) *handshakeBlock {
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

// show — вид под новое состояние узла. false — у протокола такой настройки нет.
func (b *handshakeBlock) show(r wizardbusiness.HandshakeRow) bool {
	b.row = r
	b.asked++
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

// File source_handshake_edit.go — строка «Handshake detour» окна сервера: через
// какой jump-сервер открывается туннель WARP (контракт 1.1.261). Что можно выбрать и
// попадёт ли сервер в VPN, решает business.HandshakeRowOf; здесь только вид.
package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	"singbox-launcher/ui/configurator/treepick"
)

const (
	handshakeTitleText        = "Handshake detour"
	handshakeHintText         = "WARP opens through a jump server and keeps its country. Traffic then goes directly."
	handshakeSetText          = "WARP opens through %s, then traffic goes directly. Websites see that server's country."
	handshakeBlocksDetourText = "Not available with a handshake detour."
	handshakeDetourSetText    = "Not available with a detour server."
	handshakeNotAvailableText = "Not available: %s."
	handshakeLostText         = "%s is not available, so this server is left out of the VPN. Pick another jump server or none."
	handshakeLeftOutText      = "This server is left out of the VPN: %s."
	handshakeBothText         = "This server is left out of the VPN: it has both a detour server and a jump server. Keep one of them."
	handshakeCoreText         = "Needs core %s or newer. Installed: %s."
	handshakeCoreUnknownText  = "Needs core %s or newer. The version of the core is unknown."
	handshakeUntilThenText    = "Until then this server is left out of the VPN."
	handshakeAddressText      = "This server address does not work with a handshake detour. Tested: %s."
)

// handshakeNote — текст под строкой: что будет с сервером. enabled — можно ли
// открыть выбор: выбранный jump-сервер снимается всегда.
func handshakeNote(r wizardbusiness.HandshakeRow) (text string, imp widget.Importance, enabled bool) {
	needs := func() string {
		if r.Core == "" {
			return locale.Tf(handshakeCoreUnknownText, r.MinCore)
		}
		return locale.Tf(handshakeCoreText, r.MinCore, r.Core)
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
	return locale.Tf(handshakeSetText, r.Target), widget.MediumImportance, true
}

type handshakeBlock struct {
	content fyne.CanvasObject
	picker  *treepick.Picker
	note    *widget.Label
	address *fyne.Container
	none    string
	row     wizardbusiness.HandshakeRow
}

// newHandshakeBlock — onPick получает выбранную ссылку (nil — «нет»), onFix ставит
// серверу подходящий адрес.
func newHandshakeBlock(win fyne.Window, onPick func(*wizardmodels.NodeLink), onFix func()) *handshakeBlock {
	b := &handshakeBlock{none: locale.T("(none)")}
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
	b.note = widget.NewLabel("")
	b.note.Wrapping = fyne.TextWrapWord
	warn := widget.NewLabel(locale.Tf(handshakeAddressText, config.HandshakeServerFix))
	warn.Wrapping = fyne.TextWrapWord
	warn.Importance = widget.WarningImportance
	b.address = container.NewBorder(nil, nil, nil, container.NewCenter(widget.NewButton(locale.T("Fix"), onFix)), warn)
	b.content = container.NewVBox(widget.NewLabel(locale.T(handshakeTitleText)), b.picker.Widget(), b.note, b.address)
	return b
}

// show — вид под новое состояние узла. false — у протокола такой настройки нет.
func (b *handshakeBlock) show(r wizardbusiness.HandshakeRow) bool {
	b.row = r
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
	b.note.Importance = imp
	b.note.SetText(text)
	if r.Set && r.BadServer {
		b.address.Show()
	} else {
		b.address.Hide()
	}
	b.content.Show()
	return true
}

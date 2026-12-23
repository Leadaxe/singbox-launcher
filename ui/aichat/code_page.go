package aichat

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

// codePage — the access code. Nothing leaves the computer before Activate.
type codePage struct {
	w        *chatWindow
	content  fyne.CanvasObject
	input    *widget.Entry
	err      *widget.Label
	activate *widget.Button
	busy     bool
}

func newCodePage(w *chatWindow) *codePage {
	p := &codePage{w: w, input: widget.NewEntry(), err: wrapped("")}
	p.input.SetPlaceHolder("XXXX-XXXX-XXXX") // l10n-exempt: a sample of a code
	p.input.OnChanged = func(string) {
		p.err.Hide()
		p.enable()
	}
	p.input.OnSubmitted = func(string) { p.send() }
	p.err.Importance = widget.DangerImportance
	p.err.Hide()
	p.activate = widget.NewButton(locale.T("Activate"), p.send)
	p.activate.Importance = widget.HighImportance
	p.enable()

	p.content = pageScroll(newColumn(theme.Padding(),
		wrapped(locale.T(introText)),
		bold(locale.T("Access code")),
		p.input,
		p.err,
		hint(locale.T("One code works on one device.")),
		consent(locale.T(activateConsentText)),
		container.NewHBox(layout.NewSpacer(), p.activate),
	))
	return p
}

func (p *codePage) enable() {
	if p.busy || strings.TrimSpace(p.input.Text) == "" {
		p.activate.Disable()
	} else {
		p.activate.Enable()
	}
}

func (p *codePage) send() {
	code := p.input.Text
	if p.busy || strings.TrimSpace(code) == "" {
		return
	}
	p.busy = true
	p.err.Hide()
	p.input.Disable()
	p.enable()
	var r chatcore.ActivateResult
	p.w.background(func() bool {
		r = p.w.chat.Activate(code)
		return r.OK
	}, func(ok bool) {
		p.busy = false
		p.input.Enable()
		if ok {
			p.input.SetText("")
			p.w.draw()
			return
		}
		p.err.SetText(activateError(r))
		p.err.Show()
		p.enable()
	})
}

// consent — a text about sending data with a link to what exactly is sent.
func consent(text string) fyne.CanvasObject {
	name := "AI_CHAT.md"
	if locale.GetLang() == "ru" {
		name = "AI_CHAT.ru.md"
	}
	link := widget.NewHyperlink(locale.T("Learn more"), nil)
	link.SizeName = theme.SizeNameCaptionText
	link.OnTapped = func() { openURL(constants.LauncherDocsBaseURL + name) }
	return newColumn(-theme.InnerPadding(), hint(text), container.NewHBox(link))
}

// pageScroll — a page with paddings that scrolls down.
func pageScroll(column fyne.CanvasObject) fyne.CanvasObject {
	scroll := components.WrapInScrollWithGutter(container.NewPadded(column))
	scroll.SetMinSize(fyne.NewSize(minPageWidth, 0))
	return scroll
}

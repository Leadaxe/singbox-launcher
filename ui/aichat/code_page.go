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
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

// startPage — the chat is not on yet: two ways to turn it on. Nothing leaves the
// computer from here.
type startPage struct {
	content fyne.CanvasObject
	back    *listButton
}

func newStartPage(w *chatWindow) *startPage {
	way := func(icon fyne.Resource, title, text string, page pageKind) fyne.CanvasObject {
		row := container.NewBorder(nil, nil, iconBeside(icon, 7, 8), container.NewCenter(fynewidget.NewIcon(theme.NavigateNextIcon())),
			newColumn(-theme.InnerPadding(), bold(title), hint(text)))
		return fynewidget.NewTapWrap(newPanel(cardStyle, cardPad, row), func() { w.open(page) })
	}
	p := &startPage{back: w.backToList()}
	scroll := pageScroll(newColumn(2*theme.Padding(),
		wrapped(locale.T(introText)),
		way(theme.MailComposeIcon(), locale.T("Enter promo code"), locale.T("The code comes from the L×Box developer."), pageCode),
		way(theme.LoginIcon(), locale.T("Connect your own model"), locale.T("Your key of Google or another service, no promo code."), pageOwn),
	))
	p.content = container.NewBorder(pageHead(container.NewHBox(p.back.Container, unwrappedBold(locale.T("AI chat")))), nil, nil, nil, scroll)
	return p
}

// codePage — the promo code. Nothing leaves the computer before Activate.
type codePage struct {
	innerPage
	w        *chatWindow
	input    *widget.Entry
	err      *widget.Label
	activate *widget.Button
	consent  fyne.CanvasObject
	busy     bool
	// then — what to do once the code is taken: the question a model refused.
	then func()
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

	p.consent = consent(locale.T(activateConsentText))
	p.innerPage = w.newInnerPage(locale.T("Promo code"), newColumn(theme.Padding(),
		p.input,
		p.err,
		hint(locale.T("One code works on one device.")),
		p.consent,
		container.NewHBox(layout.NewSpacer(), p.activate),
	))
	return p
}

func (p *codePage) update(v chatcore.View) { setVisible(p.consent, !v.Active) }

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
			then := p.then
			p.then = nil
			p.w.back()
			if then != nil {
				then()
			}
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

// policyURL — the AI policy in the language of the interface.
func policyURL() string {
	name := "AI_POLICY.md"
	if locale.GetLang() == "ru" {
		name = "AI_POLICY.ru.md"
	}
	return constants.LauncherDocsBaseURL + name
}

// pageScroll — a page with paddings that scrolls down, also when the wheel is
// turned over a field.
func pageScroll(column fyne.CanvasObject) *container.Scroll {
	scroll := components.WheelScroll(container.NewPadded(column), components.WrapInScrollWithGutter)
	scroll.SetMinSize(fyne.NewSize(minPageWidth, 0))
	return scroll
}

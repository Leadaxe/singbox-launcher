package aichat

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/locale"
)

// askServer — the question under a refusal by country: to ask the service
// through the L×Box server? The reason and the way stand above it, in the same
// block.
func askServer(name string, yes, no func()) fyne.CanvasObject {
	accept := widget.NewButton(locale.T("Through the L×Box server"), yes)
	accept.Importance = widget.HighImportance
	return newColumn(0,
		newColumn(-theme.InnerPadding(),
			bold(locale.Tf("%s does not answer from this country", name)),
			wrapped(locale.T("Requests can be sent through the L×Box server. Your key will pass through it."))),
		container.NewHBox(accept, widget.NewButton(locale.T("Not now"), no)))
}

// pathVia — the way of a request: "via Netherlands", "without VPN".
func pathVia(p chatcore.PathKind, exit *chatcore.PathExit) string {
	switch p {
	case chatcore.PathVPN:
		if name := exitName(exit); name != "" {
			return locale.Tf("via %s", name)
		}
		return locale.Tf("via %s", "VPN")
	case chatcore.PathDirect:
		return locale.Tf("via %s", "Direct")
	case chatcore.PathServer:
		return locale.T("through the L×Box server")
	case chatcore.PathProxy:
		return locale.T("via the proxy of the environment")
	case chatcore.PathOutside:
		return locale.T("past the VPN")
	case chatcore.PathVPNOff:
		return locale.T("without VPN")
	default:
		return locale.T("path unknown")
	}
}

// exitName — the server that carried the request or, when it is not known, the
// Direction; "" — neither is.
func exitName(exit *chatcore.PathExit) string {
	switch {
	case exit == nil:
		return ""
	case exit.Server != "":
		return exit.Server
	default:
		return exit.Direction
	}
}

// pathWhole — the same with the Direction and the pool: "via Netherlands · vpn-1
// · pool of 10 servers".
func pathWhole(p chatcore.PathKind, exit *chatcore.PathExit) string {
	parts := []string{pathVia(p, exit)}
	if p == chatcore.PathVPN && exit != nil {
		if exit.Server != "" && exit.Direction != "" {
			parts = append(parts, exit.Direction)
		}
		if exit.Pool > 0 {
			parts = append(parts, locale.Plural("pool of %d servers", exit.Pool))
		}
	}
	return strings.Join(parts, " · ")
}

// noLinkText — the service was not reached: a whole sentence for the chat.
func noLinkText(name string, p chatcore.PathKind, exit *chatcore.PathExit) string {
	switch p {
	case chatcore.PathVPN:
		switch {
		case exitName(exit) == "":
			return locale.Tf("No connection to %s through the VPN. Choose another server.", name)
		case exit.Server != "" && exit.Direction != "":
			return locale.Tf("No connection to %s through “%s” (Direction %s). Choose another server.", name, exit.Server, exit.Direction)
		default:
			return locale.Tf("No connection to %s through “%s”. Choose another server.", name, exitName(exit))
		}
	case chatcore.PathDirect:
		return locale.Tf("No connection to %s directly, without the VPN. A routing rule says so: choose a Direction in it.", name)
	case chatcore.PathProxy:
		return locale.Tf("No connection to %s through the proxy of the environment. Check that proxy.", name)
	case chatcore.PathOutside:
		return locale.Tf(noLinkOutsideText, name)
	case chatcore.PathVPNOff:
		return locale.Tf("No connection to %s. Try turning on the VPN.", name)
	default:
		return locale.Tf("No connection to %s.", name)
	}
}

// noLinkAdvice — the same as an advice: the check has already said the rest.
func noLinkAdvice(p chatcore.PathKind, exit *chatcore.PathExit) string {
	switch p {
	case chatcore.PathVPN:
		if exit != nil && exit.Direction != "" {
			return locale.Tf("Choose another server in the Direction %s.", exit.Direction)
		}
		return locale.T("Choose another server.")
	case chatcore.PathDirect:
		return locale.T("A routing rule sends it past the VPN: choose a Direction in it.")
	case chatcore.PathProxy:
		return locale.T("Check the proxy of the environment.")
	case chatcore.PathOutside:
		return locale.T(outsideAdviceText)
	case chatcore.PathVPNOff:
		return locale.T("Try turning on the VPN.")
	}
	return ""
}

// ownRefusalText — the words of the chat server and those of the model with its
// name.
func ownRefusalText(e chatcore.Entry) string {
	detail := e.Detail
	if detail != "" && e.Model != "" {
		detail = e.Model + ": " + detail
	}
	return strings.TrimSpace(e.Text + "\n" + detail)
}

// addOwnFacts — under the reason of a refusal: the way of the request and the
// question about the L×Box server. true — it is asked: the other buttons wait
// for "Not now".
func (p *talkPage) addOwnFacts(column *fyne.Container, e chatcore.Entry) bool {
	if e.Notice != chatcore.NoticeOwnModel {
		return false
	}
	if e.Answered {
		column.Add(hint(locale.Tf("Request path: %s", pathWhole(e.Path, e.Exit))))
	}
	own := p.view.Own
	if e.AskServer == "" || own == nil || !own.On || own.ViaServer || own.ServerName != e.AskServer {
		return false
	}
	column.Add(askServer(e.AskServer,
		func() { go p.w.chat.GoViaServer(e.ID) }, func() { p.w.chat.NotViaServer(e.ID) }))
	return true
}

// ─── the page of the own model ───

// refusedModels — the entered models that did not pass the check, with the
// reasons; one reason — one line.
func (p *ownPage) refusedModels() (reasons []string, names map[string][]string) {
	names = map[string][]string{}
	for _, name := range p.modelNames() {
		m, known := p.models.checks[name]
		if !known || m.State == chatcore.ModelAnswers && m.Tools {
			continue
		}
		reason := ""
		switch m.State {
		case chatcore.ModelNoConnection:
			reason = locale.T("No connection to the service")
		case chatcore.ModelAnswers:
			reason = locale.T("Cannot call functions")
		default:
			lines := strings.Split(checkReason(m), "\n")
			reason = lines[len(lines)-1]
		}
		if names[reason] == nil {
			reasons = append(reasons, reason)
		}
		names[reason] = append(names[reason], name)
	}
	return reasons, names
}

func (p *ownPage) modelNames() []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range ownLevelsUp {
		for _, name := range p.models.models[l] {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

func (p *ownPage) checkedAll() bool {
	for _, name := range p.modelNames() {
		if _, known := p.models.checks[name]; !known {
			return false
		}
	}
	return true
}

// drawRefused — over the buttons, after Connect: the models that did not fit;
// the question about the L×Box server stands under the reason, here or under the
// lines of the check.
func (p *ownPage) drawRefused() {
	p.refused.Objects, p.question.Objects = nil, nil
	reasons, names := p.refusedModels()
	if len(reasons) == 0 {
		p.anyway = false
	}
	p.connect.SetText(locale.TN(1, "Connect"))
	place, asks := p.question, false
	if p.anyway {
		p.connect.SetText(locale.T("Connect anyway"))
		texts := newColumn(-theme.InnerPadding(), wrapped(locale.T("Did not pass the check:")))
		for _, reason := range reasons {
			texts.Add(wrapped(strings.Join(names[reason], ", ") + " — " + reason))
		}
		block := newColumn(0, texts)
		if p.models.restore.Visible() {
			restore := widget.NewButton(locale.T("Restore defaults"), p.models.restore.OnTapped)
			setEnabled(restore, p.models.enabled)
			block.Add(container.NewHBox(restore))
		}
		p.refused.Add(container.NewBorder(nil, nil,
			iconBeside(theme.NewWarningThemedResource(theme.WarningIcon()), 7, 4), nil, block))
		place = p.refused
	}
	if name := p.offersServer(); name != "" && (p.anyway || len(p.link.content.Objects) > 0) && !p.link.running && !p.busy && !p.declined {
		asks = true // it has a blue button of its own
		place.Add(container.NewBorder(nil, nil, gap(iconBeside(theme.WarningIcon(), 7, 4).MinSize().Width), nil,
			askServer(name, func() {
				connect := p.anyway
				p.setVia(true)
				if connect {
					p.checkAndSend()
				} else {
					p.runCheck()
				}
			}, func() {
				p.declined = true
				p.enable()
			})))
	}
	if p.anyway { // apart from the buttons of the page
		space := canvas.NewRectangle(color.Transparent)
		space.SetMinSize(fyne.NewSize(0, theme.InnerPadding()))
		p.refused.Add(space)
	}
	p.refused.Refresh()
	p.question.Refresh()
	setMain(p.connect, !asks)
}

// offersServer — no model fits and the service refused by country.
func (p *ownPage) offersServer() string {
	name := ""
	for _, model := range p.modelNames() {
		m := p.models.checks[model]
		if m.State == chatcore.ModelAnswers && m.Tools {
			return ""
		}
		if m.AskServer != "" {
			name = m.AskServer
		}
	}
	return name
}

func (p *ownPage) setVia(on bool) {
	p.showVia(on)
	p.touched = true
	p.models.checks = nil // asked by another way
	p.models.draw()
	p.outdated()
	p.keep()
	p.enable()
}

func (p *ownPage) showVia(on bool) {
	was := p.filling
	p.filling = true
	p.via.SetChecked(on)
	p.filling = was
}

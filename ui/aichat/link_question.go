package aichat

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/locale"
)

// submit sends what is typed. A link the launcher does not know is asked about
// first; the text stays in the field until it is sent.
func (p *talkPage) submit() {
	text := p.message()
	if p.asking || strings.TrimSpace(text) == "" {
		return
	}
	if !strings.Contains(text, "://") {
		p.sent(text, p.w.chat.SendWith(p.view.Chat, text, chatcore.LinksByLook))
		return
	}
	p.asking = true
	var links []string
	id := p.view.Chat
	p.w.background(func() bool {
		links = p.w.chat.NewLinks(id, text)
		return len(links) > 0
	}, func(ask bool) {
		if p.view.Chat != id { // another conversation is on the screen: the text waits as a draft
			p.asking = false
			return
		}
		if ask && p.view.CanWrite {
			p.askLinks(text, links)
			return
		}
		p.sendWith(text, chatcore.LinksByLook)
	})
}

// sendWith — with an answer: may wait, so not in the thread of the window.
func (p *talkPage) sendWith(text string, choice chatcore.LinkChoice) {
	id := p.view.Chat
	p.w.background(func() bool { return p.w.chat.SendWith(id, text, choice) }, func(ok bool) {
		p.asking = false
		p.sent(text, ok)
	})
}

func (p *talkPage) sent(text string, ok bool) {
	if ok && p.message() == text { // else the person has typed on
		p.setMessage("", "") // the draft too
		p.focus()
	}
}

// askLinks — to cut the links out or to send them. Cancel: nothing is sent and
// the question comes again.
func (p *talkPage) askLinks(text string, links []string) {
	const width, shown, longest = 420, 3, 95
	title, send := locale.T("Your message has a link"), locale.T("Send with it")
	if len(links) > 1 {
		title, send = locale.T("Your message has links"), locale.T("Send with them")
	}
	box := container.NewVBox()
	for i, link := range links {
		if i == shown {
			box.Add(widget.NewLabel("…"))
			break
		}
		if r := []rune(link); len(r) > longest {
			link = string(r[:longest]) + "…"
		}
		l := widget.NewLabel(link)
		l.Wrapping = fyne.TextWrapBreak
		box.Add(container.NewGridWrap(fyne.NewSize(width, settle(l, width)), l))
	}
	d := dialog.NewCustomWithoutButtons(title, box, p.w.win)
	answered := false
	answer := func(choice chatcore.LinkChoice) func() {
		return func() {
			answered = true
			d.Hide()
			p.sendWith(text, choice)
		}
	}
	cut := widget.NewButton(locale.T("Cut out"), answer(chatcore.LinksCut))
	// "Always" is about sending.
	always := widget.NewCheck(locale.T("Always trust"), func(on bool) { setEnabled(cut, !on) })
	box.Add(always)
	keep := answer(chatcore.LinksKeep)
	yes := widget.NewButton(send, func() {
		if always.Checked {
			perm := p.view.Permissions
			perm.Links = true
			p.w.chat.SetPermissions(perm)
		}
		keep()
	})
	yes.Importance = widget.HighImportance
	d.SetButtons([]fyne.CanvasObject{widget.NewButton(locale.T("Cancel"), d.Hide), cut, yes})
	d.SetOnClosed(func() {
		if !answered {
			p.asking = false
			p.focus()
		}
	})
	d.Show()
}

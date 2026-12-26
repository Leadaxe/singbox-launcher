package aichat

import (
	"strings"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// limit — a longer text is shown by its beginning. Fyne lays a text out the
// slower the longer it is: a pasted journal of two thousand lines stopped the
// window for a quarter of a minute.
type limit struct{ lines, runes int }

var (
	bodyLimit    = limit{200, 8000} // the body of a request
	messageLimit = limit{100, 8000} // a message of the person, sent or not yet
	// answerLimit — its paragraphs are laid out one by one, which is fast, and
	// what the assistant writes itself must not be cut.
	answerLimit = limit{400, 20000}
)

func (l limit) over(text string) bool {
	return strings.Count(text, "\n") >= l.lines || utf8.RuneCountInString(text) > l.runes
}

// cut — what to show of a text and, when it is not all of it, a line about that.
func (l limit) cut(text string) (shown, note string) {
	if !l.over(text) {
		return text, ""
	}
	head := chatcore.HeadOf(text)
	if head.Shown == head.Lines { // cut inside of its only line
		head.Text += "…"
	}
	return head.Text, locale.Tf("Lines shown: %d of %d", head.Shown, head.Lines)
}

// copyAllButton copies more than the screen shows.
func (p *talkPage) copyAllButton(text string) *smallButton {
	return newSmallButton(theme.ContentCopyIcon(), locale.T("Copy all"), "", func() {
		fynewidget.SetClipboard(text)
		p.w.tell(locale.T("Copied"))
	})
}

// copyFor — the copy button under a message; note — see cut.
func (p *talkPage) copyFor(text, note string) *smallButton {
	if note != "" {
		return p.copyAllButton(text)
	}
	return p.copyButton(text)
}

// ─── a long text in the field ───

// heldText — a text too long for the field, kept over it as it is and shown by
// its beginning; what is typed next goes after it.
type heldText struct {
	content *fyne.Container // hidden — there is none
	text    string
	before  string // what was in the field when the text came
}

func newHeldText() *heldText {
	h := &heldText{content: newColumn(0)}
	h.content.Hide()
	return h
}

// message — all that will be sent.
func (p *talkPage) message() string {
	switch typed := p.input.Text; {
	case p.held.text == "":
		return typed
	case typed == "" || strings.HasSuffix(p.held.text, "\n"):
		return p.held.text + typed
	default:
		return p.held.text + "\n" + typed
	}
}

// setMessage replaces the message; typed — what to give back to the field when
// the person takes a long one away.
func (p *talkPage) setMessage(text, typed string) {
	if !messageLimit.over(text) {
		p.hold("", "")
		p.input.SetText(text)
		p.input.toEnd()
		return
	}
	p.hold(text, typed)
	p.input.SetText("")
}

// hold keeps a long text over the field; an empty one takes it away.
func (p *talkPage) hold(text, before string) {
	h := p.held
	if h.text == text {
		return
	}
	h.text, h.before = text, before
	h.content.Objects = nil
	if text != "" {
		const lines = 3
		head, note := messageLimit.cut(text)
		parts := strings.SplitN(head, "\n", lines+1)
		if len(parts) > lines {
			head = strings.Join(parts[:lines], "\n")
			note = locale.Tf("Lines shown: %d of %d", lines, strings.Count(text, "\n")+1)
		}
		label := codeLabel(head)
		label.Wrapping, label.Truncation = fyne.TextWrapOff, fyne.TextTruncateEllipsis
		drop := newSmallButton(theme.CancelIcon(), "", locale.T("Clear"), func() {
			p.setMessage(h.before+p.input.Text, "")
			p.focus()
		})
		h.content.Objects = []fyne.CanvasObject{
			newPanel(fieldStyle, 0, label),
			container.NewBorder(nil, nil, tight(unwrapped(note)), container.NewHBox(p.copyAllButton(text), drop), layout.NewSpacer()),
		}
	}
	setVisible(h.content, text != "")
	h.content.Refresh()
	p.typed()
}

func unwrapped(text string) *grayText {
	t := hint(text)
	t.Wrapping = fyne.TextWrapOff
	return t
}

// typed — the message has changed.
func (p *talkPage) typed() {
	p.w.chat.SetDraft(p.view.Chat, p.message())
	p.input.fitRows()
	p.updateSend()
}

// paste takes a long text past the field; false — the field takes it itself.
func (p *talkPage) paste(text string) bool {
	if !messageLimit.over(p.input.Text + text) {
		return false
	}
	if p.input.SelectedText() != "" {
		p.input.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	}
	was, at := []rune(p.input.Text), p.input.CursorTextOffset()
	if at > len(was) {
		at = len(was)
	}
	before := p.held.before + p.input.Text
	typed := string(was[:at]) + text + string(was[at:])
	if held := p.held.text; held != "" {
		if !strings.HasSuffix(held, "\n") {
			held += "\n"
		}
		typed = held + typed
	}
	p.setMessage(typed, before)
	return true
}

package aichat

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// stepAnswer — the answer of an unfolded call, read once.
type stepAnswer struct {
	ready bool
	saved bool // false — the answer was not kept
	head  chatcore.AnswerHead
}

// unfolds — is there anything to show under a call: before the run it is only
// the body.
func unfolds(e chatcore.Entry, c chatcore.CallView) bool {
	return c.Body != "" || c.Done || e.State != chatcore.CardWaiting
}

// answered — the launcher answered the call.
func answered(c chatcore.CallView) bool { return c.Done && !c.Skipped }

// unfold shows or hides the details of a call; the conversation stays where it
// is.
func (p *talkPage) unfold(ref callRef) {
	p.opened[ref] = !p.opened[ref]
	delete(p.answers, ref)
	at := p.scroll.Offset
	p.updateFeed(p.view)
	p.scroll.ScrollToOffset(at)
}

// answer — what is read of the answer of a call; the first time it begins to
// read it.
func (p *talkPage) answer(e chatcore.Entry, ref callRef) *stepAnswer {
	a := p.answers[ref]
	if a != nil {
		return a
	}
	a = &stepAnswer{}
	p.answers[ref] = a
	p.w.background(func() bool {
		full, ok := p.w.chat.StepAnswer(ref.entry, ref.call)
		if ok {
			a.head = chatcore.HeadOf(present(e, full))
		}
		return ok
	}, func(ok bool) {
		a.ready, a.saved = true, ok
		if p.answers[ref] == a {
			at := p.scroll.Offset
			p.updateFeed(p.view)
			p.scroll.ScrollToOffset(at)
		}
	})
	return a
}

// foldable — a line that unfolds with a click anywhere on it.
func (p *talkPage) foldable(content fyne.CanvasObject, ref callRef) fyne.CanvasObject {
	return fynewidget.NewTapWrap(content, func() { p.unfold(ref) })
}

// arrowed — a gray text with the arrow right after it; pad — its inner padding.
func (p *talkPage) arrowed(text string, pad float32, ref callRef) fyne.CanvasObject {
	icon := theme.MenuExpandIcon()
	if p.opened[ref] {
		icon = theme.MenuDropDownIcon()
	}
	label := hint(text)
	shown := fyne.CanvasObject(label)
	if pad == tightPadding {
		shown = tight(label)
	}
	return container.New(&arrowLayout{label: label, pad: pad}, shown, widget.NewIcon(icon))
}

const arrowSize = 20

// arrowLayout — a wrapped text and the arrow at its end; a text of several
// lines keeps it at the right of the last one.
type arrowLayout struct {
	label *grayText
	pad   float32
}

func (l *arrowLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, objects[0].MinSize().Height)
}

func (l *arrowLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	line := fyne.MeasureText(l.label.segment.Text, theme.CaptionTextSize(), fyne.TextStyle{})
	// A point over the measure: rounding must not wrap a line that fits.
	width := line.Width + 2*l.pad + 1
	if most := size.Width - arrowSize; width > most {
		width = most
	}
	height := settle(objects[0], width)
	objects[0].Move(fyne.Position{})
	objects[1].Resize(fyne.NewSquareSize(arrowSize))
	objects[1].Move(fyne.NewPos(width-l.pad+2, height-l.pad-(line.Height+arrowSize)/2))
}

// stepDetails — an unfolded call: what the launcher got and what it answered,
// as the assistant sees it: the name of its owner in place of a key.
func (p *talkPage) stepDetails(e chatcore.Entry, c chatcore.CallView, ref callRef) fyne.CanvasObject {
	column := newColumn(-theme.InnerPadding())
	if c.Body != "" {
		column.Add(caption(locale.T("Request body")))
		p.addBody(column, present(e, c.Body))
	}
	switch {
	case answered(c):
		a := p.answer(e, ref)
		switch {
		case !a.ready:
			column.Add(hint("…"))
		case !a.saved:
			column.Add(hint(locale.T("The answer was not saved.")))
		default:
			column.Add(caption(locale.T("Answer") + " · " + strconv.Itoa(c.Status)))
			column.Add(codeLabel(a.head.Text))
			name := locale.T("Copy")
			if a.head.Cut {
				column.Add(hint(locale.Tf("Lines shown: %d of %d", a.head.Shown, a.head.Lines)))
				name = locale.T("Copy all")
			}
			column.Add(container.NewHBox(p.copyAnswer(name, e, ref)))
		}
	case c.Done && hasErrors(e):
		column.Add(hint(locale.T("Not run: the step before it failed.")))
	case e.State == chatcore.CardRunning:
		column.Add(hint(locale.T("No answer yet.")))
	case e.State != chatcore.CardWaiting:
		column.Add(hint(locale.T("Not run.")))
	}
	return column
}

const (
	// maxBodyLines and maxBodyRunes — a longer body is shown by its beginning:
	// Fyne lays a text out the slower the longer it is, and thousands of lines
	// stop the window for seconds.
	maxBodyLines = 200
	maxBodyRunes = 8000
)

// addBody adds the body of a request; the end of a very long one is only copied.
func (p *talkPage) addBody(column *fyne.Container, body string) {
	if strings.Count(body, "\n") < maxBodyLines && utf8.RuneCountInString(body) <= maxBodyRunes {
		column.Add(codeLabel(body))
		return
	}
	head := chatcore.HeadOf(body)
	column.Add(codeLabel(head.Text))
	column.Add(hint(locale.Tf("Lines shown: %d of %d", head.Shown, head.Lines)))
	column.Add(container.NewHBox(newSmallButton(theme.ContentCopyIcon(), locale.T("Copy all"), "", func() {
		fynewidget.SetClipboard(body)
		p.w.tell(locale.T("Copied"))
	})))
}

func hasErrors(e chatcore.Entry) bool {
	for _, c := range e.Calls {
		if len(c.Errors) > 0 {
			return true
		}
	}
	return false
}

func caption(text string) fyne.CanvasObject {
	l := bold(text)
	l.SizeName = theme.SizeNameCaptionText
	return l
}

// copyAnswer copies the whole answer, not only the lines on the screen.
func (p *talkPage) copyAnswer(name string, e chatcore.Entry, ref callRef) fyne.CanvasObject {
	return newSmallButton(theme.ContentCopyIcon(), name, "", func() {
		text := ""
		p.w.background(func() bool {
			full, ok := p.w.chat.StepAnswer(ref.entry, ref.call)
			text = present(e, full)
			return ok
		}, func(ok bool) {
			if ok {
				fynewidget.SetClipboard(text)
				p.w.tell(locale.T("Copied"))
			} else {
				p.w.tell(locale.T("The answer was not saved."))
			}
		})
	})
}

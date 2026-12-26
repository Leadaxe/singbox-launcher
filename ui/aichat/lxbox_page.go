package aichat

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/core/lxboxlink"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// lengthFrom — the length of a message is shown when it is close to the limit.
const lengthFrom = chatcore.MaxLetter - 200

// lxBoxPage — the chat "L×Box": the news and the messages between the person and
// people of L×Box. It is there without the AI chat too.
type lxBoxPage struct {
	w       *chatWindow
	content fyne.CanvasObject
	view    chatcore.LxBoxView

	feedScroll
	back *listButton
	stop *ttwidget.Button
	rows map[string]feedRow
	// fresh — what was new when it came to the screen: the dots stay till the
	// person leaves the page.
	fresh map[string]bool
	// texts makes the parts of the lines; there is nowhere to quote to.
	texts *talkPage

	write       *widget.Button
	asking      bool // may the person write
	input       *messageEntry
	send        *widget.Button
	length      *grayText
	inputBox    *fyne.Container
	inputHeight float32
	closed      *grayText
}

func newLxBoxPage(w *chatWindow) *lxBoxPage {
	p := &lxBoxPage{w: w, rows: map[string]feedRow{}, fresh: map[string]bool{}, feedScroll: newFeedScroll(),
		texts: &talkPage{w: w, view: chatcore.View{Closed: true}}}
	p.back = w.backToList()
	p.stop = barButton(icons.Exit, w.askStopLetters)
	p.stop.SetToolTip(locale.T("Stop the correspondence"))
	bar := pageHead(container.NewHBox(p.back.Container, unwrappedBold(lxBoxName), layout.NewSpacer(), p.stop))

	p.write = widget.NewButtonWithIcon(locale.T("Write"), icons.Edit, p.askToWrite)

	p.input = newMessageEntry(p.submit)
	p.input.SetPlaceHolder(locale.T("Message"))
	p.input.onShortcut = w.shortcut
	p.input.OnChanged = func(string) { p.typed() }
	p.send = widget.NewButtonWithIcon(locale.T("Send"), theme.MailSendIcon(), p.submit)
	p.send.Importance = widget.HighImportance
	p.length = hint("")
	p.length.segment.Style.Alignment = fyne.TextAlignTrailing
	p.length.Hide()
	p.inputBox = newColumn(0, p.length, container.NewBorder(nil, nil, nil, container.NewVBox(layout.NewSpacer(), p.send), p.input))
	p.input.fitRows()

	p.closed = hint("")
	p.closed.segment.Style.Alignment = fyne.TextAlignCenter

	bottom := container.New(layout.NewCustomPaddedLayout(theme.Padding(), sideGap, sideGap, sideGap),
		container.NewStack(p.write, p.inputBox, p.closed))
	p.content = container.NewBorder(bar, bottom, nil, nil, container.New(stickLayout{&p.feedScroll}, p.scroll))
	return p
}

func (p *lxBoxPage) focus() {
	if p.inputBox.Visible() {
		p.w.win.Canvas().Focus(p.input)
	}
}

func (p *lxBoxPage) leave() { p.fresh = map[string]bool{} }

func (p *lxBoxPage) update(v chatcore.LxBoxView) {
	if !p.view.Loaded && p.input.Text == "" {
		p.input.SetText(p.w.chat.LetterDraft())
	}
	p.view = v
	setVisible(p.stop, v.Agreed)
	setEnabled(p.stop, !v.Sending)
	setVisible(p.closed, v.Closed != "")
	setVisible(p.write, v.Closed == "" && !v.Agreed)
	setVisible(p.inputBox, v.Closed == "" && v.Agreed)
	setEnabled(p.write, !p.asking)
	setMain(p.write, !p.w.wide)
	text := locale.T("Messages are not accepted right now.")
	if v.Closed == chatcore.LettersMuted {
		text = locale.T("You can't write from this device.")
	}
	p.closed.SetText(text)

	now, last := time.Now(), len(v.Lines)-1
	rows := make(map[string]feedRow, len(v.Lines)+1)
	objects := make([]fyne.CanvasObject, 0, len(v.Lines)+1)
	add := func(id, key string, draw func() fyne.CanvasObject) (isNew bool) {
		row, ok := p.rows[id]
		if !ok || row.key != key {
			row = feedRow{key: key, object: draw()}
		}
		rows[id] = row
		objects = append(objects, row.object)
		return !ok
	}
	add("", "", func() fyne.CanvasObject {
		return line(grayIcon(theme.AccountIcon()), locale.T("A person answers here, not an AI"))
	})
	if len(v.Lines) == 0 { // the news have their hours, the first ones are not here yet
		add("empty", "", func() fyne.CanvasObject { return wrapped(locale.T(lxBoxAboutText)) })
	}
	stick := p.atBottom()
	for i, l := range v.Lines {
		one := l
		if one.New {
			p.fresh[one.ID] = true
		}
		one.New = p.fresh[one.ID]
		b, err := json.Marshal(one)
		if err != nil {
			continue
		}
		waits := i == last && one.Sent // nothing after it yet
		date := dayText(one.At, now, true)
		key := string(b) + date + strconv.FormatBool(waits)
		wrote := add(string(one.Kind)+one.ID, key, func() fyne.CanvasObject {
			switch one.Kind {
			case chatcore.LineNews:
				return p.newsRow(one)
			case chatcore.LineMine:
				return p.mineRow(one, waits)
			}
			return p.teamRow(one, date)
		})
		stick = stick || wrote && one.Kind == chatcore.LineMine
	}
	p.rows = rows
	p.put(objects, stick)
}

// ─── the lines ───

// headLine — the bold beginning of a card with the dot of what is new; right — nil
// or what stands at its right.
func headLine(title string, isNew bool, right fyne.CanvasObject) fyne.CanvasObject {
	if !isNew {
		return container.NewBorder(nil, nil, nil, right, bold(title))
	}
	return container.NewBorder(nil, nil, nil, right, container.NewHBox(unwrappedBold(title), container.NewCenter(fynewidget.NewIcon(icons.DotWarning))))
}

func (p *lxBoxPage) newsRow(l chatcore.LxBoxLine) fyne.CanvasObject {
	column := newColumn(0, headLine(l.Title, l.New, nil), p.texts.newAnswerText(l.Text, l.Text))
	p.addButtons(column, l.Buttons)
	return newPanel(cardStyle, cardPad, column)
}

func (p *lxBoxPage) teamRow(l chatcore.LxBoxLine, date string) fyne.CanvasObject {
	when := hint(date)
	when.Wrapping = fyne.TextWrapOff
	column := newColumn(0, headLine(lxBoxName, l.New, when))
	if l.Letter {
		column.Add(container.New(layout.NewCustomPaddedLayout(0, tightPadding, theme.InnerPadding()-tightPadding, 0), tight(hint(aboutConversation(l.Started, l.About)))))
	}
	column.Add(p.texts.newAnswerText(l.Text, l.Text))
	p.addButtons(column, l.Buttons)
	column.Add(container.NewHBox(layout.NewSpacer(), p.texts.copyButton(l.Text)))
	return newPanel(cardStyle, cardPad, column)
}

func (p *lxBoxPage) addButtons(column *fyne.Container, buttons []chatcore.MessageButton) {
	if len(buttons) == 0 {
		return
	}
	row := container.New(layout.NewRowWrapLayout())
	for _, b := range buttons {
		link := b.URL
		button := ttwidget.NewButtonWithIcon(b.Label, linkIcon(b), func() { openMessageLink(link) }) // l10n-exempt: a text of the news or of the server
		button.SetToolTip(link)
		row.Add(button)
	}
	column.Add(container.New(layout.NewCustomPaddedLayout(theme.Padding(), theme.Padding(), theme.InnerPadding(), 0), row))
}

// linkIcon — nil when the caption begins with a picture of its own.
func linkIcon(b chatcore.MessageButton) fyne.Resource {
	if r, _ := utf8.DecodeRuneInString(b.Label); !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return nil
	}
	switch {
	case lxboxlink.Is(b.URL):
		return icons.Add
	case strings.HasSuffix(strings.SplitN(b.URL, "#", 2)[0], ".md"):
		return icons.Library
	}
	return icons.External
}

func (p *lxBoxPage) mineRow(l chatcore.LxBoxLine, waits bool) fyne.CanvasObject {
	part := newTextPart(fyne.TextWrapWord, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: l.Text})
	message := p.texts.newSelectText(l.Text, part, []*textPart{part})
	status := container.NewHBox(layout.NewSpacer())
	if !l.Sent {
		state := unwrapped(locale.T("Not sent"))
		state.segment.Style.ColorName = theme.ColorNameError
		if l.Sending {
			state = unwrapped(locale.T("Sending…"))
		}
		status.Add(tight(state))
	}
	status.Add(p.texts.copyButton(l.Text))
	column := newColumn(0, newHug(bubbleStyle, message, func() string { return l.Text }, userPart, false), status)
	if l.Note != "" {
		column.Add(line(grayIcon(icons.Rewritten), l.Note))
	}
	if !l.Sent && l.Error != "" {
		why := hint(l.Error)
		why.segment.Style.Alignment = fyne.TextAlignTrailing
		column.Add(tight(why))
	}
	if l.CanRetry {
		column.Add(container.NewHBox(layout.NewSpacer(), widget.NewButton(locale.TN(1, "Try again"), func() { p.w.chat.RetryLetters() })))
	}
	if waits {
		column.Add(line(grayIcon(theme.HistoryIcon()), locale.T("Sent. A person will answer, not at once")))
	}
	return column
}

// ─── writing ───

// askToWrite — the server is asked whether messages are taken, then the person
// whether they may go to it.
func (p *lxBoxPage) askToWrite() {
	p.asking = true
	p.write.Disable()
	p.w.background(p.w.chat.MayWrite, func(ok bool) {
		p.asking = false
		p.write.Enable()
		if !ok || p.w.page != pageLxBox { // a line in place of the button says why
			return
		}
		p.askConsent()
	})
}

func (p *lxBoxPage) askConsent() {
	text := strings.Join([]string{
		locale.T(writeConsentText),
		locale.T("An AI checks the message: it rewrites a rude one."),
		locale.T("A person answers, not an AI, so not at once."),
	}, "\n\n")
	p.w.ask(locale.T("Write to L×Box?"), text, locale.T("I agree"), false, func() {
		p.w.chat.AgreeToWrite()
		p.w.draw()
		p.focus()
	})
}

func (p *lxBoxPage) typed() {
	p.w.chat.SetLetterDraft(p.input.Text)
	p.input.fitRows()
	n := chatcore.LetterLength(strings.TrimSpace(p.input.Text))
	style := theme.ColorNamePlaceHolder
	if n > chatcore.MaxLetter {
		style = theme.ColorNameError
	}
	p.length.segment.Style.ColorName = style
	p.length.SetText(locale.Tf("%d of %d characters", n, chatcore.MaxLetter))
	setVisible(p.length, n > lengthFrom)
	setEnabled(p.send, n <= chatcore.MaxLetter)
	// The field or the line over it has another height.
	if h := p.inputBox.MinSize().Height; h != p.inputHeight && p.content != nil {
		p.inputHeight = h
		if c, ok := p.content.(*fyne.Container); ok {
			c.Layout.Layout(c.Objects, c.Size())
		}
	}
}

func (p *lxBoxPage) submit() {
	if p.w.chat.WriteLetter(p.input.Text) {
		p.input.SetText("")
		p.w.draw()
	}
	p.focus()
}

// openLxBox — the chat on the screen; with the consent it asks the server whether
// messages are taken.
func (w *chatWindow) openLxBox() {
	w.listOpen = false
	w.open(pageLxBox)
	w.draw()
	w.background(func() bool { w.chat.OpenLxBox(); return true }, func(bool) {})
}

func (w *chatWindow) stopLettersItem() *fyne.MenuItem {
	v := w.chat.LxBox()
	item := fyne.NewMenuItem(locale.T("Stop the correspondence"), w.askStopLetters)
	item.Icon, item.Disabled = icons.Exit, !v.Agreed || v.Sending
	return item
}

func (w *chatWindow) askStopLetters() {
	w.ask(locale.T("Stop the correspondence?"), locale.T(stopLettersText), locale.T("Stop the correspondence"), true, func() {
		w.background(w.chat.StopLetters, func(ok bool) {
			if !ok {
				w.tell(locale.T("No connection to the server. Nothing has changed."))
			}
		})
	})
}

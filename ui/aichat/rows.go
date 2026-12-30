package aichat

import (
	"image/color"
	"net/http"
	"singbox-launcher/core/ownaccess"
	"singbox-launcher/ui/accesstext"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

const (
	cardPad = 8
	// userPart — how much of the width a message of the person may take.
	userPart = 0.78
	// answerBarWidth — the line at the left of what the assistant says.
	answerBarWidth = 3
)

// newRow — parts are those of a batch, see batches.
func (p *talkPage) newRow(e chatcore.Entry, parts []chatcore.Entry, retry bool) fyne.CanvasObject {
	switch e.Kind {
	case chatcore.EntryUser:
		return p.userRow(e)
	case chatcore.EntryAnswer:
		return p.answerRow(e)
	case chatcore.EntryMessage:
		return p.messageRow(e)
	case chatcore.EntryLater:
		return p.laterRow(e)
	case chatcore.EntryData:
		return p.dataRow(e)
	case chatcore.EntryRun:
		return p.runRow(parts)
	case chatcore.EntryRating:
		return p.ratingRow(e)
	case chatcore.EntryStopped:
		return line(grayIcon(theme.MediaStopIcon()), locale.T("Stopped"))
	case chatcore.EntryCompressed:
		return line(grayIcon(icons.Compress), locale.T("The conversation is compressed"))
	case chatcore.EntryResumed:
		return line(resultIcon(true), locale.T(resumedText))
	case chatcore.EntrySaved, chatcore.EntryUndone, chatcore.EntryVPNBack, chatcore.EntryAsksFirst:
		icon := grayIcon(theme.InfoIcon())
		if e.Kind == chatcore.EntryUndone {
			icon = grayIcon(theme.ContentUndoIcon())
		}
		return line(icon, wayBackText(e))
	default:
		switch e.Notice {
		case chatcore.NoticeCompressShort, chatcore.NoticeCompressDone, chatcore.NoticeCompressBusy:
			return line(grayIcon(icons.Compress), noticeText(e))
		}
		return p.noticeRow(e, retry)
	}
}

// ─── messages ───

func (p *talkPage) userRow(e chatcore.Entry) fyne.CanvasObject {
	shown, note := messageLimit.cut(e.Text)
	part := newTextPart(fyne.TextWrapWord, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: shown})
	message := p.newSelectText(e.Text, part, []*textPart{part})
	return newColumn(0,
		newHug(bubbleStyle, message, func() string { return shown }, userPart, false),
		container.NewHBox(layout.NewSpacer(), tight(unwrapped(note)), p.copyFor(e.Text, note)))
}

func (p *talkPage) answerRow(e chatcore.Entry) fyne.CanvasObject {
	text := present(e, e.Text)
	flag := newSmallButton(iconFlag, "", locale.T("Report this answer"), func() { p.report(e.ID) })
	if e.Reported {
		flag = newSmallButton(theme.NewErrorThemedResource(iconFlag), "", locale.T("Report sent"), nil)
	}
	shown, note := answerLimit.cut(text)
	message := p.newAnswerText(shown, text)
	below := e.Model
	if below != "" && note != "" {
		below += " · "
	}
	column := newColumn(0, said(message))
	if row := p.createdKeys(e.CreatedKeys(e.Text)); row != nil {
		column.Add(row)
	}
	column.Add(
		container.NewBorder(nil, nil, nil, container.NewHBox(p.quoteButton(message), p.copyFor(text, note), flag), tight(hint(below+note))))
	return column
}

// messageRow — a message of the L×Box team: a card with the name; one written in
// the name of the assistant looks like its answer. The text is only shown.
func (p *talkPage) messageRow(e chatcore.Entry) fyne.CanvasObject {
	text := present(e, e.Text)
	shown, note := answerLimit.cut(text)
	message := p.newAnswerText(shown, text)
	below := container.NewHBox(layout.NewSpacer(), tight(unwrapped(note)), p.quoteButton(message), p.copyFor(text, note))
	column := newColumn(0)
	date := hint(messageDate(e))
	date.Wrapping = fyne.TextWrapOff
	if e.From == chatcore.FromAssistant {
		column.Add(said(message))
	} else {
		column.Add(container.NewBorder(nil, nil, nil, date, unwrappedBold(teamName())))
		column.Add(message)
	}
	if e.Letter {
		column.Add(container.New(layout.NewCustomPaddedLayout(0, tightPadding, theme.InnerPadding()-tightPadding, 0), tight(hint(letterNote(e)))))
	}
	if b := e.Button; b != nil {
		button := ttwidget.NewButton(b.Label, func() { openMessageLink(b.URL) }) // l10n-exempt: a text of the server
		button.SetToolTip(b.URL)
		column.Add(container.New(layout.NewCustomPaddedLayout(0, 0, theme.InnerPadding(), 0), container.NewHBox(button)))
	}
	if e.From == chatcore.FromAssistant {
		column.Add(container.NewBorder(nil, nil, tight(date), nil, below))
		return column
	}
	column.Add(below)
	return newPanel(cardStyle, cardPad, column)
}

// laterRow — a question the assistant promised to ask: a message with a clock.
func (p *talkPage) laterRow(e chatcore.Entry) fyne.CanvasObject {
	text := present(e, e.Text)
	column := newColumn(0)
	if e.At != nil {
		column.Add(line(theme.HistoryIcon(), e.At.Local().Format("02.01 "+clockFormat)))
	}
	shown, note := answerLimit.cut(text)
	message := p.newAnswerText(shown, text)
	column.Add(said(message))
	column.Add(container.NewHBox(layout.NewSpacer(), tight(unwrapped(note)), p.quoteButton(message), p.copyFor(text, note)))
	return column
}

// said marks a message of the assistant with a line at its left.
func said(content fyne.CanvasObject) fyne.CanvasObject {
	bar := canvas.NewRectangle(theme.Color(theme.ColorNamePrimary))
	bar.CornerRadius = answerBarWidth / 2.0
	bar.SetMinSize(fyne.NewSize(answerBarWidth, 0))
	return container.NewBorder(nil, nil, bar, nil, content)
}

// line — a small gray line with an icon: what was done without a question.
func line(icon fyne.Resource, text string) fyne.CanvasObject { return lineOf(icon, tight(hint(text))) }

func lineOf(icon fyne.Resource, text fyne.CanvasObject) fyne.CanvasObject {
	small := container.NewGridWrap(fyne.NewSquareSize(smallIcon), fynewidget.NewIcon(icon))
	return container.NewBorder(nil, nil, beside(small, 2, 2), nil, text)
}

func resultIcon(ok bool) fyne.Resource {
	if ok {
		return theme.NewSuccessThemedResource(theme.ConfirmIcon())
	}
	return theme.NewErrorThemedResource(theme.CancelIcon())
}

// grayIcon — in the gray of the small texts: the color of what is switched off
// is hardly seen on the dark theme.
func grayIcon(icon fyne.Resource) fyne.Resource {
	return theme.NewColoredResource(icon, theme.ColorNamePlaceHolder)
}

func waitIcon() fyne.Resource { return theme.NewDisabledResource(theme.MoreHorizontalIcon()) }

// buttons — the answer of the person to a card, at its right; between — other
// choices.
func buttons(no string, onNo func(), yes string, importance widget.Importance, onYes func(), between ...fyne.CanvasObject) fyne.CanvasObject {
	accept := widget.NewButton(yes, onYes) // l10n-exempt: translated by the caller
	accept.Importance = importance
	row := container.NewHBox(layout.NewSpacer(), widget.NewButton(no, onNo)) // l10n-exempt: translated by the caller
	for _, b := range between {
		row.Add(b)
	}
	row.Add(accept)
	return row
}

// ─── the card of data ───

func kindIcon(k chatcore.DataKind) fyne.Resource {
	switch k {
	case chatcore.KindConfig:
		return theme.SettingsIcon()
	case chatcore.KindLogs:
		return theme.DocumentIcon()
	case chatcore.KindDevice:
		return theme.ComputerIcon()
	default:
		return theme.StorageIcon()
	}
}

func (p *talkPage) dataRow(e chatcore.Entry) fyne.CanvasObject {
	switch e.State {
	case chatcore.CardCancelled:
		return line(resultIcon(false), locale.Tf("Not sent: %s", kindTitles(e.What)))
	case chatcore.CardRunning:
		return line(waitIcon(), kindTitles(e.What))
	case chatcore.CardDone:
		return line(resultIcon(true), locale.Tf("Sent: %s", kindTitles(e.What)))
	}
	column := newColumn(0, bold(locale.T("Data request")))
	if e.Text != "" {
		column.Add(wrapped(present(e, e.Text)))
	}
	for _, k := range e.What {
		column.Add(container.NewBorder(nil, nil, iconBeside(kindIcon(k), 7, 8), nil,
			newColumn(-theme.InnerPadding(), wrapped(kindTitle(k)), hint(kindText(k)))))
	}
	column.Add(consent(locale.T(dataConsentText)))
	column.Add(buttons(locale.T("Decline"), func() { p.w.chat.Decline(e.ID) },
		locale.T("Send"), widget.HighImportance, func() { p.w.chat.Approve(e.ID) }))
	return newPanel(cardStyle, cardPad, column)
}

// ─── calls ───

// runRow — a batch: reads done without a question are service lines, the rest is
// one card with the deletions in a red block at their place.
func (p *talkPage) runRow(parts []chatcore.Entry) fyne.CanvasObject {
	e, last := parts[0], parts[len(parts)-1]
	if !e.Changes && e.State != chatcore.CardWaiting {
		return p.readLines(e)
	}
	title, offers := locale.T("Checks"), false
	for _, part := range parts {
		if part.Changes {
			title = locale.T("Changes")
		}
		offers = offers || part.OffersUndo
	}
	column := newColumn(theme.Padding(), bold(title))
	back := undoNote(parts)
	for _, part := range parts {
		p.addPart(column, part, back)
	}
	for i, c := range last.Rest {
		column.Add(p.callRow(last, c, callRef{last.ID, len(last.Calls) + i}))
	}
	if text := thenText(last); text != "" {
		column.Add(hint(text))
	}
	if !isRed(last) || isMixed(last) {
		p.addAnswer(column, last)
	}
	if offers {
		undo := newColumn(0, container.NewHBox(layout.NewSpacer(), p.undoAllButton()))
		if back != "" {
			note := hint(back)
			note.segment.Style.Alignment = fyne.TextAlignTrailing
			undo.Add(note)
		}
		column.Add(undo)
	}
	return newPanel(cardStyle, cardPad, column)
}

func (p *talkPage) readLines(e chatcore.Entry) fyne.CanvasObject {
	column := newColumn(0)
	for i, c := range e.Calls {
		icon := resultIcon(c.Done && c.OK)
		if e.State == chatcore.CardRunning && !c.Done {
			icon = waitIcon()
		}
		ref := callRef{e.ID, i}
		column.Add(p.foldable(lineOf(icon, p.arrowed(callText(e, c), tightPadding, ref)), ref))
		if p.opened[ref] {
			column.Add(container.NewBorder(nil, nil, gap(20), nil, newPanel(cardStyle, cardPad, p.stepDetails(e, c, ref))))
		}
	}
	return column
}

func risky(c chatcore.CallView) bool { return c.Class == chatcore.ClassDangerous }

// isRed — the part is asked about apart from the others, in a red block.
func isRed(e chatcore.Entry) bool { return e.Dangerous && !switchedOff(e) }

// isMixed — a red part with ordinary changes in it: the VPN is turned off for
// the sake of a deletion. The answer is about all of it, the buttons stand under
// the card.
func isMixed(e chatcore.Entry) bool {
	if !isRed(e) {
		return false
	}
	for _, c := range e.Calls {
		if c.Class != chatcore.ClassRead && !risky(c) {
			return true
		}
	}
	return false
}

// addPart adds the calls of a part of a batch; back — see undoNote.
func (p *talkPage) addPart(column *fyne.Container, e chatcore.Entry, back string) {
	red, mixed := isRed(e), isMixed(e)
	lastRisky := len(e.Calls) - 1
	for mixed && !risky(e.Calls[lastRisky]) {
		lastRisky--
	}
	for from := 0; from < len(e.Calls); {
		to := from + 1
		for to < len(e.Calls) && (!mixed || risky(e.Calls[to]) == risky(e.Calls[from])) {
			to++
		}
		rows := column
		block := red && (!mixed || risky(e.Calls[from]))
		if block {
			rows = newColumn(theme.Padding(), blockTitle(e.Calls[from:to]))
		}
		for i := from; i < to; i++ {
			rows.Add(p.callRow(e, e.Calls[i], callRef{e.ID, i}))
		}
		if block {
			if to > lastRisky {
				addLoss(rows, e, back)
			}
			if !mixed {
				p.addAnswer(rows, e)
			}
			column.Add(newPanel(dangerStyle, cardPad, rows))
		}
		from = to
	}
}

func blockTitle(calls []chatcore.CallView) fyne.CanvasObject {
	text := locale.T("Needs attention")
	for _, c := range calls {
		if c.Method == http.MethodDelete {
			text = locale.T("Deletion")
		}
	}
	title := bold(text)
	title.Importance = widget.DangerImportance
	return container.NewBorder(nil, nil, iconBeside(theme.NewErrorThemedResource(theme.WarningIcon()), 7, 4), nil, title)
}

// addLoss — what goes and whether it can be brought back. What goes is said only
// while the person decides; of what is done the line at "Undo all" tells.
func addLoss(column *fyne.Container, e chatcore.Entry, back string) {
	asks := e.State == chatcore.CardWaiting
	texts := newColumn(-theme.InnerPadding())
	if lost := lostText(e); asks && lost != "" {
		texts.Add(bold(locale.T("What will be lost")))
		texts.Add(wrapped(lost))
	}
	if text := returnText(e); text != "" && (asks || back == "") {
		label := wrapped(text)
		if e.CannotUndo {
			label.Importance = widget.DangerImportance
		}
		texts.Add(label)
	}
	if len(texts.Objects) > 0 {
		column.Add(widget.NewSeparator())
		column.Add(texts)
	}
}

// addAnswer — the question about a part and its buttons or, when it was
// refused, a word about that.
func (p *talkPage) addAnswer(column *fyne.Container, e chatcore.Entry) {
	if e.State == chatcore.CardCancelled {
		column.Add(hint(locale.T("Cancelled")))
	}
	if e.State != chatcore.CardWaiting {
		return
	}
	yes, importance := locale.T("Allow"), widget.HighImportance
	if e.Changes {
		yes = locale.T("Apply all")
	}
	if e.DeletesOnly {
		yes = locale.T("Delete")
	}
	if e.Dangerous {
		importance = widget.DangerImportance
	}
	var between []fyne.CanvasObject
	if e.CanDisable {
		text := locale.T("You can disable it instead and enable it again later.")
		if len(e.Calls) > 1 {
			text += " " + locale.T("The other changes will be applied.")
		}
		column.Add(wrapped(text))
		between = append(between, widget.NewButton(locale.T("Disable"), func() {
			// The state is read again first; if it has changed, the card is
			// drawn anew without the button.
			p.w.background(func() bool { return p.w.chat.Disable(e.ID) }, func(bool) {})
		}))
	}
	if text := opensText(e); text != "" {
		label := wrapped(text)
		label.Importance = widget.DangerImportance
		column.Add(label)
	}
	if e.NoRollback && e.Changes {
		label := wrapped(locale.T(noRollbackText))
		label.Importance = widget.DangerImportance
		column.Add(label)
	}
	column.Add(buttons(locale.T("Cancel"), func() { p.w.chat.Decline(e.ID) },
		yes, importance, func() { p.w.chat.Approve(e.ID) }, between...))
}

// opensText — what the calls of a card open on this computer.
func opensText(e chatcore.Entry) string {
	var kinds []ownaccess.Kind
	for _, c := range e.Calls {
		kinds = append(kinds, c.Opens...)
	}
	return accesstext.Of(kinds)
}

// switchedOff — the person chose to switch the thing off instead of deleting it.
func switchedOff(e chatcore.Entry) bool {
	for _, c := range e.Calls {
		if c.Disabled != "" {
			return true
		}
	}
	return false
}

// thenText — the batch does not end with this part: what comes next.
func thenText(e chatcore.Entry) string {
	switch {
	case e.Next == nil:
		return ""
	case e.Next.Deletes:
		return locale.T("A deletion comes next, it will be asked about separately.")
	case e.Next.Dangerous:
		return locale.T("A change that needs attention comes next, it will be asked about separately.")
	default:
		return locale.Plural("Then %d more to do.", e.Next.Calls)
	}
}

// gap — an empty place at the left of a line.
func gap(width float32) fyne.CanvasObject {
	g := canvas.NewRectangle(color.Transparent)
	g.SetMinSize(fyne.NewSize(width, 0))
	return g
}

// callRow — a line of a card: the words of the model, under them the call
// itself, the keys it uses and its errors; the status at the right. A click
// unfolds it.
func (p *talkPage) callRow(e chatcore.Entry, c chatcore.CallView, ref callRef) fyne.CanvasObject {
	texts := newColumn(-theme.InnerPadding())
	if c.Label != "" {
		texts.Add(wrapped(present(e, c.Label)))
	}
	if unfolds(e, c) {
		texts.Add(p.arrowed(callText(e, c), theme.InnerPadding(), ref))
	} else {
		texts.Add(hint(callText(e, c)))
	}
	red := func(text string) {
		l := hint(text)
		l.segment.Style.ColorName = theme.ColorNameError
		texts.Add(l)
	}
	seen := map[string]bool{}
	for _, u := range c.Uses {
		if u.Link != "" { // not a key: the words of the person
			if !seen[u.Link] {
				seen[u.Link] = true
				texts.Add(hint(u.Link))
			}
			continue
		}
		text := locale.Tf("uses key: %s", keyName(u.KeyRef))
		if u.Host != "" {
			text = locale.Tf("uses key: %s → %s", keyName(u.KeyRef), u.Host)
		}
		if !seen[text] {
			seen[text] = true
			red(text)
		}
	}
	for _, x := range c.Errors {
		red(present(e, x))
	}

	number := hint(strconv.Itoa(e.Offset + ref.call + 1))
	number.segment.Style.SizeName = theme.SizeNameText
	number.Wrapping = fyne.TextWrapOff
	numbered := container.NewVBox(number)
	row := container.NewBorder(nil, nil, numbered, container.NewVBox(callStatus(e, c)), texts)
	if !unfolds(e, c) {
		return row
	}
	column := newColumn(0, p.foldable(row, ref))
	if p.opened[ref] {
		column.Add(container.NewBorder(nil, nil, gap(numbered.MinSize().Width), nil, p.stepDetails(e, c, ref)))
	}
	return column
}

func callStatus(e chatcore.Entry, c chatcore.CallView) fyne.CanvasObject {
	switch {
	case c.Done && e.Undone && c.OK && !c.Skipped:
		return iconBeside(grayIcon(theme.ContentUndoIcon()), 7, 0)
	case c.Done && c.Skipped:
		return iconBeside(grayIcon(theme.ContentRemoveIcon()), 7, 0)
	case c.Done:
		return iconBeside(resultIcon(c.OK), 7, 0)
	case e.State == chatcore.CardRunning:
		return iconBeside(waitIcon(), 7, 0)
	case e.State != chatcore.CardWaiting: // it never came to this one
		return iconBeside(grayIcon(theme.ContentRemoveIcon()), 7, 0)
	default:
		return canvas.NewRectangle(color.Transparent)
	}
}

// ─── notices ───

func (p *talkPage) noticeRow(e chatcore.Entry, retry bool) fyne.CanvasObject {
	icon, style := theme.InfoIcon(), cardStyle
	switch e.Notice {
	case chatcore.NoticeOffline, chatcore.NoticeUpstream, chatcore.NoticeCompressOffline, chatcore.NoticeCompressFailed, chatcore.NoticeStillOffline,
		chatcore.NoticeOwnModel, chatcore.NoticeUndoFailed, chatcore.NoticeUndoAsk, chatcore.NoticeUndoAskPlain:
		icon = theme.WarningIcon()
	case chatcore.NoticeHourLimit, chatcore.NoticeDayLimit, chatcore.NoticeCodeLimit:
		icon = theme.HistoryIcon()
	case chatcore.NoticeRevoked:
		icon, style = theme.NewErrorThemedResource(theme.ErrorIcon()), dangerStyle
	}
	column := newColumn(0, wrapped(noticeText(e)))
	asks := p.addOwnFacts(column, e)
	var action *widget.Button
	switch e.Notice {
	case chatcore.NoticeMessage, chatcore.NoticeRevoked:
	case chatcore.NoticeUndoFailed:
		action = widget.NewButton(locale.TN(1, "Try again"), func() { p.w.chat.UndoStep() })
	case chatcore.NoticeUndoAllFailed:
		action = widget.NewButton(locale.TN(1, "Try again"), func() { p.w.chat.UndoAll() })
	case chatcore.NoticeUndoAsk, chatcore.NoticeUndoAskPlain:
		action = widget.NewButton(locale.T("Undo changes"), func() { p.w.chat.UndoStep() })
	default:
		if retry {
			action = widget.NewButton(locale.TN(1, "Try again"), p.w.chat.Retry)
		}
	}
	own := e.Notice == chatcore.NoticeOwnModel && p.view.Own != nil && p.view.Own.On
	if own && e.RetryAt != nil {
		column.Add(p.w.retryLine(*e.RetryAt))
	}
	if asks { // one question, the other buttons come after "Not now"
	} else if own && retry {
		row := container.NewHBox(action)
		if p.view.HasPromo {
			row.Add(widget.NewButton(locale.T("Use the promo code"), func() { go p.w.chat.UsePromo() }))
		} else {
			row.Add(widget.NewButton(locale.T("Enter promo code"), func() {
				// The promo code opens the regular mode: the question goes in it.
				p.w.code.then = p.w.chat.Retry
				p.w.open(pageCode)
			}))
		}
		rows := newColumn(theme.Padding(), row)
		if page := p.view.Own.LimitsPage; e.ModelLimit && page != "" && providerName(e.Provider) == p.view.Own.Name { // on a line of its own: three do not fit a narrow window
			rows.Add(container.NewHBox(limitsButton(p.view.Own)))
		}
		column.Add(rows)
	} else if action != nil {
		row := container.NewHBox(action)
		if e.Notice == chatcore.NoticeStillOffline && p.view.CanUndo {
			row.Add(p.undoAllButton())
		}
		column.Add(row)
	}
	return newPanel(style, cardPad, container.NewBorder(nil, nil,
		iconBeside(icon, 7, 8), nil, column))
}

// ─── the rating ───

func (p *talkPage) ratingRow(e chatcore.Entry) fyne.CanvasObject {
	if e.Good != nil {
		icon := iconBad
		if *e.Good {
			icon = iconGood
		}
		return line(theme.NewDisabledResource(icon), locale.T("Thank you, the rating is sent"))
	}
	// One click sends it.
	var good, bad *widget.Button
	rate := func(isGood bool) {
		good.Disable()
		bad.Disable()
		p.w.background(func() bool { return p.w.chat.Rate(e.ID, isGood) }, func(ok bool) {
			if !ok {
				good.Enable()
				bad.Enable()
				p.w.tell(locale.T("The rating was not sent. Try again later."))
			}
		})
	}
	good = widget.NewButtonWithIcon(locale.T("Good"), iconGood, func() { rate(true) })
	bad = widget.NewButtonWithIcon(locale.T("Bad"), iconBad, func() { rate(false) })
	if p.view.ReadOnly != "" {
		good.Disable()
		bad.Disable()
	}
	return newPanel(cardStyle, cardPad, newColumn(theme.Padding(),
		wrapped(locale.T("How was the conversation?")), container.NewHBox(good, bad)))
}

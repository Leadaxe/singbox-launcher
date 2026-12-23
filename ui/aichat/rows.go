package aichat

import (
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/locale"
)

const (
	cardPad = 8
	// userPart — how much of the width a message of the person may take.
	userPart = 0.78
	// answerBarWidth — the line at the left of what the assistant says.
	answerBarWidth = 3
)

func (p *talkPage) newRow(e chatcore.Entry, retry bool) fyne.CanvasObject {
	switch e.Kind {
	case chatcore.EntryUser:
		return p.userRow(e)
	case chatcore.EntryAnswer:
		return p.answerRow(e)
	case chatcore.EntryLater:
		return p.laterRow(e)
	case chatcore.EntryData:
		return p.dataRow(e)
	case chatcore.EntryRun:
		return p.runRow(e)
	case chatcore.EntryRating:
		return p.ratingRow(e)
	default:
		return p.noticeRow(e, retry)
	}
}

// ─── messages ───

func (p *talkPage) userRow(e chatcore.Entry) fyne.CanvasObject {
	label := wrapped(e.Text)
	label.Selectable = true
	return newColumn(0,
		newHug(bubbleStyle, label, userPart, false),
		compact(container.NewHBox(layout.NewSpacer(), p.copyButton(e.Text))))
}

func (p *talkPage) answerRow(e chatcore.Entry) fyne.CanvasObject {
	text := present(e, e.Text)
	flag := ttwidget.NewButtonWithIcon("", iconFlag, func() { p.report(e.ID) })
	flag.Importance = widget.LowImportance
	flag.SetToolTip(locale.T("Report this answer"))
	if e.Reported {
		flag.SetIcon(theme.NewErrorThemedResource(iconFlag))
		flag.OnTapped = nil
		flag.SetToolTip(locale.T("Report sent"))
	}
	return newColumn(0, said(newAnswerText(text)),
		compact(container.NewHBox(layout.NewSpacer(), p.copyButton(text), flag)))
}

// laterRow — a question the assistant promised to ask: a message with a clock.
func (p *talkPage) laterRow(e chatcore.Entry) fyne.CanvasObject {
	text := present(e, e.Text)
	column := newColumn(0)
	if e.At != nil {
		column.Add(line(theme.HistoryIcon(), e.At.Local().Format("02.01 "+clockFormat)))
	}
	column.Add(said(newAnswerText(text)))
	column.Add(compact(container.NewHBox(layout.NewSpacer(), p.copyButton(text))))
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
func line(icon fyne.Resource, text string) fyne.CanvasObject {
	return compact(container.NewBorder(nil, nil, iconBeside(icon, 2, 2), nil, hint(text)))
}

func resultIcon(ok bool) fyne.Resource {
	if ok {
		return theme.NewSuccessThemedResource(theme.ConfirmIcon())
	}
	return theme.NewErrorThemedResource(theme.CancelIcon())
}

func waitIcon() fyne.Resource { return theme.NewDisabledResource(theme.MoreHorizontalIcon()) }

// buttons — the answer of the person to a card, at its right.
func buttons(no string, onNo func(), yes string, importance widget.Importance, onYes func()) fyne.CanvasObject {
	accept := widget.NewButton(yes, onYes) // l10n-exempt: translated by the caller
	accept.Importance = importance
	return container.NewHBox(layout.NewSpacer(), widget.NewButton(no, onNo), accept) // l10n-exempt: translated by the caller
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

func (p *talkPage) runRow(e chatcore.Entry) fyne.CanvasObject {
	if !e.Changes && e.State != chatcore.CardWaiting {
		column := newColumn(0)
		for _, c := range e.Calls {
			icon := resultIcon(c.Done && c.OK)
			if e.State == chatcore.CardRunning && !c.Done {
				icon = waitIcon()
			}
			column.Add(line(icon, callText(e, c)))
		}
		return column
	}

	style := cardStyle
	title := bold(runTitle(e))
	if e.Dangerous {
		style = dangerStyle
		title.Importance = widget.DangerImportance
	}
	column := newColumn(theme.Padding(), title)
	for i, c := range e.Calls {
		column.Add(p.callRow(e, c, callRef{e.ID, i}))
	}
	if e.Dangerous && (e.Deletes || e.Lost != "") {
		lost := locale.T("This cannot be undone.")
		if e.Lost != "" {
			lost = present(e, e.Lost)
		}
		column.Add(widget.NewSeparator())
		column.Add(newColumn(-theme.InnerPadding(), bold(locale.T("What will be lost")), wrapped(lost)))
	}
	switch e.State {
	case chatcore.CardCancelled:
		column.Add(hint(locale.T("Cancelled")))
	case chatcore.CardWaiting:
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
		column.Add(buttons(locale.T("Cancel"), func() { p.w.chat.Decline(e.ID) },
			yes, importance, func() { p.w.chat.Approve(e.ID) }))
	}
	return newPanel(style, cardPad, column)
}

func runTitle(e chatcore.Entry) string {
	switch {
	case e.Dangerous && e.Deletes:
		return locale.T("Changes that delete data")
	case e.Dangerous:
		return locale.T("Changes that need attention")
	case e.Changes:
		return locale.T("Changes")
	default:
		return locale.T("Checks")
	}
}

// callRow — a line of a card: the words of the model, under them the call
// itself, the keys it uses and its errors; the status at the right.
func (p *talkPage) callRow(e chatcore.Entry, c chatcore.CallView, ref callRef) fyne.CanvasObject {
	texts := newColumn(-theme.InnerPadding())
	call := c.Method + " " + present(e, c.API)
	if c.Label != "" {
		texts.Add(wrapped(present(e, c.Label)))
		texts.Add(hint(call))
	} else {
		texts.Add(wrapped(call))
	}
	red := func(text string) {
		l := hint(text)
		l.segment.Style.ColorName = theme.ColorNameError
		texts.Add(l)
	}
	seen := map[string]bool{}
	for _, u := range c.Uses {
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

	right := container.NewHBox(callStatus(e, c))
	column := newColumn(0)
	if c.Body != "" {
		icon := theme.MenuExpandIcon()
		if p.opened[ref] {
			icon = theme.MenuDropDownIcon()
		}
		toggle := widget.NewButtonWithIcon("", icon, func() { p.unfold(ref) })
		toggle.Importance = widget.LowImportance
		right.Add(toggle)
	}
	number := hint(strconv.Itoa(ref.call + 1))
	number.segment.Style.SizeName = theme.SizeNameText
	number.Wrapping = fyne.TextWrapOff
	column.Add(container.NewBorder(nil, nil, container.NewVBox(number), container.NewVBox(right), texts))
	if c.Body != "" && p.opened[ref] {
		column.Add(codeLabel(present(e, c.Body)))
	}
	return column
}

func callStatus(e chatcore.Entry, c chatcore.CallView) fyne.CanvasObject {
	switch {
	case c.Done && c.Skipped:
		return widget.NewIcon(theme.NewDisabledResource(theme.ContentRemoveIcon()))
	case c.Done:
		status := widget.NewLabel("")
		if c.Status > 0 {
			status.SetText(strconv.Itoa(c.Status))
		}
		status.Importance = widget.DangerImportance
		if c.OK {
			status.Importance = widget.SuccessImportance
		}
		return container.NewHBox(widget.NewIcon(resultIcon(c.OK)), status)
	case e.State == chatcore.CardRunning:
		return widget.NewIcon(waitIcon())
	default:
		return canvas.NewRectangle(color.Transparent)
	}
}

// ─── notices ───

func (p *talkPage) noticeRow(e chatcore.Entry, retry bool) fyne.CanvasObject {
	icon, style := theme.InfoIcon(), cardStyle
	switch e.Notice {
	case chatcore.NoticeOffline, chatcore.NoticeUpstream:
		icon = theme.WarningIcon()
	case chatcore.NoticeHourLimit, chatcore.NoticeDayLimit, chatcore.NoticeCodeLimit:
		icon = theme.HistoryIcon()
	case chatcore.NoticeRevoked:
		icon, style = theme.NewErrorThemedResource(theme.ErrorIcon()), dangerStyle
	}
	column := newColumn(0, wrapped(noticeText(e)))
	if retry && e.Notice != chatcore.NoticeMessage && e.Notice != chatcore.NoticeRevoked {
		column.Add(container.NewHBox(widget.NewButton(locale.T("Try again"), p.w.chat.Retry)))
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
	var good, bad, send *widget.Button
	note := widget.NewMultiLineEntry()
	note.Wrapping = fyne.TextWrapWord
	note.SetMinRowsVisible(2)
	note.SetPlaceHolder(locale.T("What went wrong? (optional)"))
	rate := func(isGood bool, text string) {
		all := []*widget.Button{good, bad, send}
		for _, b := range all {
			b.Disable()
		}
		p.w.background(func() bool { return p.w.chat.Rate(e.ID, isGood, text) }, func(ok bool) {
			for _, b := range all {
				b.Enable()
			}
			if !ok {
				p.w.tell(locale.T("The rating was not sent. Try again later."))
			}
		})
	}
	send = widget.NewButton(locale.T("Send"), func() { rate(false, note.Text) })
	send.Importance = widget.HighImportance
	field, _ := p.wheel.WrapMultiline(note, note)
	more := newColumn(theme.Padding(), field, container.NewHBox(layout.NewSpacer(), send))
	more.Hide()

	good = widget.NewButtonWithIcon(locale.T("Good"), iconGood, func() { rate(true, "") })
	bad = widget.NewButtonWithIcon(locale.T("Bad"), iconBad, func() {
		stick := p.atBottom()
		setVisible(more, !more.Visible())
		bad.Importance = widget.MediumImportance
		if more.Visible() {
			bad.Importance = widget.HighImportance
		}
		bad.Refresh()
		p.relayout()
		if stick {
			p.toBottom()
		}
	})
	return newPanel(cardStyle, cardPad, newColumn(theme.Padding(),
		wrapped(locale.T("How was the conversation?")), container.NewHBox(good, bad), more))
}

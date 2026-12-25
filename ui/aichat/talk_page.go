package aichat

import (
	"encoding/json"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

const (
	feedGap = 8
	// sideGap — the empty place at both sides of the conversation, of the field
	// under it and of the start page, inside the padding of the window; the bar
	// of the scroll stands in the right one.
	sideGap = 12
	// bottomSlack — so close to the end the conversation counts as scrolled down.
	bottomSlack = 24
)

// feedRow — an entry on the screen; it is made anew only when it changed.
type feedRow struct {
	key    string
	object fyne.CanvasObject
}

// callRef — a line of a run entry.
type callRef struct {
	entry int64
	call  int
}

// talkPage — the conversation.
type talkPage struct {
	asking  bool // the links of the message are being asked about
	w       *chatWindow
	content fyne.CanvasObject
	view    chatcore.View

	bar     fyne.CanvasObject
	buttons *fyne.Container
	level   *ttwidget.Button
	bypass  *ttwidget.Button
	back    *listButton      // see chatWindow.showBack
	squeeze *ttwidget.Button // "Compress"
	finish  *ttwidget.Button
	remove  *ttwidget.Button
	jump    bool // another conversation: to its end

	scroll   *container.Scroll
	wheel    *components.WheelThrough
	feed     *fyne.Container
	rows     map[int64]feedRow
	opened   map[callRef]bool // the calls unfolded by the person
	answers  map[callRef]*stepAnswer
	empty    *emptyPage
	middle   *fyne.Container
	thinking *thinking
	finished fyne.CanvasObject // the line at the end
	compress *compressing
	// selection — the message with the selected text; there is one at a time.
	selection *selectText

	inputBox *fyne.Container
	where    *widget.Hyperlink // where the messages go; opens the AI policy
	note     *grayText         // the limit, next to it
	whereRow *fyne.Container
	usage    *widget.Hyperlink // of the own model, in place of the limit
	input    *messageEntry
	held     *heldText // over the field
	send     *widget.Button
	stop     *widget.Button // in place of send, see updateSend
	another  *fyne.Container
	readOnly *fyne.Container // in place of the field
	why      *grayText
}

func newTalkPage(w *chatWindow) *talkPage {
	p := &talkPage{
		w: w, rows: map[int64]feedRow{}, opened: map[callRef]bool{}, answers: map[callRef]*stepAnswer{},
		wheel: components.NewWheelThrough(), thinking: newThinking(),
	}

	p.back = w.backToList()
	p.squeeze = barButton(icons.Compress, func() { w.askCompress(p.view.Chat) })
	p.finish = barButton(icons.Finish, func() { w.finishChat(p.view.Chat) })
	p.finish.SetToolTip(locale.T("Finish the conversation"))
	p.remove = barButton(icons.Delete, func() { w.askDelete(p.view.Chat) })
	p.remove.SetToolTip(locale.T("Delete this conversation"))
	p.finished = line(grayIcon(icons.Finish), locale.T("The conversation is finished"))
	p.compress = newCompressing()
	p.level = barButton(levelIcons[chatcore.LevelHigh], p.nextLevel)
	p.bypass = barButton(iconLock, p.toggleBypass)
	p.bypass.SetToolTip(locale.T("Bypass permissions"))
	gear := barButton(theme.SettingsIcon(), func() { w.open(pageSettings) })
	gear.SetToolTip(locale.T("AI chat settings"))
	title := unwrappedBold(locale.T("AI chat"))
	p.buttons = container.NewHBox(p.level, p.bypass, p.squeeze, p.finish, p.remove, gear)
	p.bar = pageHead(container.NewHBox(p.back.Container, title, layout.NewSpacer(), p.buttons))

	p.feed = newColumn(feedGap)
	p.scroll = container.NewScroll(sided(p.feed))
	p.scroll.SetMinSize(fyne.NewSize(minPageWidth, 0))
	p.wheel.SetScroll(p.scroll)
	p.empty = newEmptyPage(p)
	p.middle = container.New(stickLayout{p}, p.scroll)

	p.where = widget.NewHyperlink(locale.T("Messages are sent to L×Box servers and AI services."), nil)
	p.where.SizeName = theme.SizeNameCaptionText
	p.where.OnTapped = func() { openURL(policyURL()) }
	dot := hint("·")
	dot.Wrapping = fyne.TextWrapOff
	p.note = hint("")
	p.note.Wrapping = fyne.TextWrapOff // in a row: a wrapping text would take no width
	p.whereRow = container.New(&whereLayout{}, tight(p.where), tight(dot), tight(p.note))
	p.usage = widget.NewHyperlink("", nil)
	p.usage.Alignment = fyne.TextAlignCenter
	p.usage.SizeName = theme.SizeNameCaptionText
	p.usage.OnTapped = w.showUsage
	p.input = newMessageEntry(p.submit)
	p.input.SetPlaceHolder(locale.T("Message"))
	p.input.onPaste = p.paste
	p.input.onShortcut = w.shortcut
	p.held = newHeldText()
	p.input.OnChanged = func(string) { p.typed() }
	p.send = widget.NewButtonWithIcon(locale.T("Send"), theme.MailSendIcon(), p.submit)
	p.send.Importance = widget.HighImportance
	p.stop = widget.NewButtonWithIcon(locale.TN(1, "Stop"), theme.MediaStopIcon(), func() {
		w.chat.Stop()
		p.focus()
	})
	p.stop.Importance = widget.HighImportance
	p.stop.Hide()
	// Both take the same width: the field must not jump under the hand.
	width := fyne.Max(p.send.MinSize().Width, p.stop.MinSize().Width)
	sendCorner := container.NewVBox(layout.NewSpacer(), container.NewStack(gap(width), p.send, p.stop))
	p.inputBox = newColumn(0, newColumn(-theme.InnerPadding()*1.5, p.whereRow, p.usage), p.held.content, container.NewBorder(nil, nil, nil, sendCorner, p.input))

	p.input.fitRows() // the draft comes with the conversation, see switched

	another := widget.NewButton(locale.T("Turn on the chat again"), w.chat.EnterAnotherCode)
	another.Importance = widget.HighImportance
	p.another = container.NewCenter(another)

	p.why = hint("")
	p.why.segment.Style.Alignment = fyne.TextAlignCenter
	begin := widget.NewButton(locale.T("Start a new one"), func() {
		w.chat.NewConversation()
		w.draw()
		p.focus()
	})
	begin.Importance = widget.HighImportance
	p.readOnly = newColumn(theme.Padding(), p.why, container.NewCenter(begin))

	bottom := container.New(layout.NewCustomPaddedLayout(theme.Padding(), sideGap, sideGap, sideGap),
		container.NewStack(p.inputBox, p.another, p.readOnly))
	p.content = container.NewBorder(p.bar, bottom, nil, nil, p.middle)
	return p
}

func sided(o fyne.CanvasObject) *fyne.Container {
	return container.New(layout.NewCustomPaddedLayout(theme.Padding(), theme.Padding(), sideGap, sideGap), o)
}

// unwrappedBold — a title in a row: a wrapping text would take no width.
func unwrappedBold(text string) *widget.Label {
	l := bold(text)
	l.Wrapping = fyne.TextWrapOff
	return l
}

func barButton(icon fyne.Resource, tapped func()) *ttwidget.Button {
	b := ttwidget.NewButtonWithIcon("", icon, tapped)
	b.Importance = widget.LowImportance
	return b
}

func (p *talkPage) focus() {
	if !p.input.Disabled() && p.inputBox.Visible() {
		p.w.win.Canvas().Focus(p.input)
	}
}

// switched — another conversation is on the screen: its draft goes to the field.
func (p *talkPage) switched() {
	p.selection = nil
	p.jump = true
	p.setMessage(p.w.chat.Draft(p.view.Chat), "")
}

func (p *talkPage) update(v chatcore.View) {
	other := v.Chat != p.view.Chat
	p.view = v
	if other {
		p.switched()
	}
	setVisible(p.level, v.Active)
	setVisible(p.bypass, v.Active)
	setVisible(p.buttons.Objects[5], v.Active) // the settings
	setEnabled(p.squeeze, v.CompressBlock == "")
	p.squeeze.SetToolTip(compressCaption(v.CompressBlock))
	setEnabled(p.finish, v.CanFinish)
	setEnabled(p.remove, hasQuestion(v) || v.ReadOnly == chatcore.ReadOnlyBroken)
	setVisible(p.inputBox, !v.Closed && v.ReadOnly == "")
	setVisible(p.readOnly, !v.Closed && v.ReadOnly != "")
	place := locale.T("Message")
	if v.Compressing {
		place = locale.T("You can write when it is compressed")
	} else if v.State == chatcore.ChatFinished {
		place = locale.T("Write and open again")
	}
	if p.input.PlaceHolder != place {
		p.input.SetPlaceHolder(place)
	}
	p.why.SetText(readOnlyText(v.ReadOnly))
	setVisible(p.another, v.Closed)

	own := v.Own != nil && v.Own.On
	name, icon, tip := levelName(v.Level), levelIcons[v.Level], ""
	if own {
		name, icon, tip = levelName(v.Own.Level), ownLevelIcon(v.Own), ", "+locale.T("Own model")
	}
	p.level.SetText(name)
	p.level.SetIcon(icon)
	p.level.SetToolTip(locale.T("Intelligence") + ": " + name + tip)
	p.bypass.SetIcon(permissionsIcon(v.Permissions.Bypass))

	note := ""
	setVisible(p.usage, own)
	if own {
		p.usage.SetText(locale.Tf("Today: %s", usedText(v.Own.Today)))
	} else if v.UsedPercent != nil {
		note = locale.Tf("Limit used: %d%%", *v.UsedPercent)
	}
	if limit := p.whereRow.Objects[2]; note != p.note.segment.Text || limit.Visible() != (note != "") {
		p.note.SetText(note)
		setVisible(limit, note != "")
		p.whereRow.Refresh()
	}
	setEnabled(p.input, v.LockedUntil == nil)
	setEnabled(p.send, v.CanWrite)
	p.updateSend()

	middle := fyne.CanvasObject(p.scroll)
	if len(v.Entries) == 0 && !v.Busy && v.ReadOnly == "" {
		p.empty.update(v)
		middle = p.empty.content
	}
	if p.middle.Objects[0] != middle {
		p.middle.Objects[0] = middle
		p.middle.Refresh()
	}
	p.updateFeed(v)
}

// updateSend — Stop stands in place of Send while the assistant is at work or
// waits for a card and nothing is typed.
func (p *talkPage) updateSend() {
	stop := p.view.CanStop && (strings.TrimSpace(p.message()) == "" || p.view.Compressing)
	setVisible(p.send, !stop)
	setVisible(p.stop, stop)
}

func setVisible(o fyne.CanvasObject, on bool) {
	switch {
	case on && !o.Visible():
		o.Show()
	case !on && o.Visible():
		o.Hide()
	}
}

func (p *talkPage) updateFeed(v chatcore.View) {
	stick, own := p.atBottom() || p.jump, v.Own != nil && v.Own.On
	p.jump = false
	rows := make(map[int64]feedRow, len(v.Entries))
	objects := make([]fyne.CanvasObject, 0, len(v.Entries)+1)
	lastNotice := int64(-1)
	for _, e := range v.Entries {
		if e.Kind == chatcore.EntryNotice {
			lastNotice = e.ID
		}
	}
	parts, later := batches(v.Entries)
	for _, e := range v.Entries {
		if later[e.ID] {
			continue // it is on the card of the first part
		}
		retry := e.ID == lastNotice && v.CanRetry
		key := p.rowKey(e, retry)
		for _, part := range parts[e.ID] {
			if part.ID != e.ID {
				key += "|" + p.rowKey(part, false)
			}
			if part.OffersUndo {
				key += "|undo" + strconv.FormatBool(v.CanUndo)
			}
		}
		if e.Notice == chatcore.NoticeOwnModel {
			key += "|own" + strconv.FormatBool(own) + strconv.FormatBool(v.HasPromo)
			if own {
				key += v.Own.ServerName + strconv.FormatBool(v.Own.ViaServer)
			}
		}
		if e.Kind == chatcore.EntryNotice {
			key += "|undo" + strconv.FormatBool(v.CanUndo)
		}
		row, ok := p.rows[e.ID]
		if !ok || row.key != key {
			row = feedRow{key: key, object: p.newRow(e, parts[e.ID], retry)}
			if e.Kind == chatcore.EntryUser && !ok {
				stick = true // the person wrote: show what comes of it
			}
		}
		rows[e.ID] = row
		objects = append(objects, row.object)
	}
	p.rows = rows
	p.compress.show(v.Compressing)
	if v.Compressing {
		p.thinking.stop()
		objects = append(objects, p.compress.content)
	} else if v.Busy {
		status := v.Status
		if text := phaseText(v.Phase); text != "" {
			status = text
		}
		p.thinking.start(status)
		objects = append(objects, p.thinking.content)
	} else {
		p.thinking.stop()
	}
	if v.State == chatcore.ChatFinished {
		objects = append(objects, p.finished)
	}
	if sameObjects(p.feed.Objects, objects) {
		return
	}
	p.feed.Objects = objects
	if stick {
		p.toBottom()
	} else {
		p.relayout()
	}
}

// batches — the parts of every batch under the number of its first one, and
// which entries are not the first.
func batches(entries []chatcore.Entry) (parts map[int64][]chatcore.Entry, later map[int64]bool) {
	parts, later = map[int64][]chatcore.Entry{}, map[int64]bool{}
	first := map[string]int64{}
	for _, e := range entries {
		if e.Kind != chatcore.EntryRun {
			continue
		}
		if at, ok := first[e.Run]; ok && e.Offset > 0 {
			parts[at] = append(parts[at], e)
			later[e.ID] = true
			continue
		}
		first[e.Run] = e.ID
		parts[e.ID] = []chatcore.Entry{e}
	}
	return parts, later
}

func sameObjects(a, b []fyne.CanvasObject) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// rowKey — everything the look of a row depends on.
func (p *talkPage) rowKey(e chatcore.Entry, retry bool) string {
	b, err := json.Marshal(e)
	if err != nil {
		return ""
	}
	key := string(b)
	if p.view.Closed || p.view.ReadOnly != "" {
		key += "|closed" // there is nowhere to quote to
	}
	if e.Kind == chatcore.EntryMessage {
		key += messageDate(e) // "today" of yesterday
	}
	if retry {
		key += "|retry"
	}
	for i := 0; i < len(e.Calls)+len(e.Rest); i++ {
		if ref := (callRef{e.ID, i}); p.opened[ref] {
			key += "|" + strconv.Itoa(i)
			if a := p.answers[ref]; a != nil && a.ready {
				key += "+"
			}
		}
	}
	return key
}

// relayout puts the rows at their places and tells the scroll their height.
func (p *talkPage) relayout() {
	p.settleRows()
	// The bar is measured anew only when the place changes. Refresh would redraw
	// every text of the conversation, and that is felt at every click.
	at := p.scroll.Offset
	p.scroll.Offset.Y++
	p.scroll.ScrollToOffset(at)
}

// settleRows measures the texts at the width of the window; a row that did not
// change is only moved.
func (p *talkPage) settleRows() {
	width := p.scroll.Size().Width
	if width == 0 {
		return // not on the screen yet
	}
	p.feed.Layout.Layout(p.feed.Objects, p.feed.Size())
	settle(p.scroll.Content, width)
	canvas.Refresh(p.feed)
}

func (p *talkPage) atBottom() bool {
	return p.scroll.Offset.Y+p.scroll.Size().Height >= p.scroll.Content.MinSize().Height-bottomSlack
}

// stickLayout — a conversation scrolled down stays so when the window or the
// input changes its size: at another width the texts take another height.
type stickLayout struct{ p *talkPage }

func (stickLayout) MinSize(objects []fyne.CanvasObject) fyne.Size { return objects[0].MinSize() }

func (l stickLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	stick := l.p.atBottom()
	objects[0].Move(fyne.Position{})
	objects[0].Resize(size)
	if stick && objects[0] == fyne.CanvasObject(l.p.scroll) {
		l.p.toBottom()
	}
}

func (p *talkPage) toBottom() {
	p.settleRows()
	p.scroll.ScrollToBottom()
}

// ─── what the person does ───

func (p *talkPage) nextLevel() {
	if p.view.Own != nil && p.view.Own.On {
		p.w.pickOwnLevel()
		return
	}
	next := map[chatcore.Level]chatcore.Level{
		chatcore.LevelLow:    chatcore.LevelMedium,
		chatcore.LevelMedium: chatcore.LevelHigh,
		chatcore.LevelHigh:   chatcore.LevelLow,
	}[p.view.Level]
	p.w.chat.SetLevel(next)
	p.w.tell(locale.T("Intelligence") + ": " + levelName(next))
}

func (p *talkPage) toggleBypass() {
	perm := p.view.Permissions
	perm.Bypass = !perm.Bypass
	p.w.chat.SetPermissions(perm)
	if perm.Bypass {
		p.w.tell(locale.T("The assistant acts without asking"))
	} else {
		p.w.tell(locale.T("The assistant asks before what is not allowed in the settings"))
	}
}

// undoAll — the settings go back after a question.
func (p *talkPage) undoAll() {
	since := p.view.UndoSince
	if since == nil {
		return
	}
	p.w.ask(locale.T("Undo all changes?"), locale.Tf(undoAllText, since.Local().Format(clockFormat)), locale.T("Undo all"), false,
		func() { p.w.chat.UndoAll() })
}

// undoAllButton — grey while the chat is busy.
func (p *talkPage) undoAllButton() *widget.Button {
	b := widget.NewButtonWithIcon(locale.T("Undo all"), theme.ContentUndoIcon(), p.undoAll)
	setEnabled(b, p.view.CanUndo)
	return b
}

func (p *talkPage) report(id int64) {
	p.w.ask(locale.T("Report this answer?"),
		locale.T("The answer and your question will be sent to the L×Box developer."), locale.T("Report"), false,
		func() {
			p.w.background(func() bool { return p.w.chat.Report(id) }, func(ok bool) {
				if ok {
					p.w.tell(locale.T("Report sent"))
				} else {
					p.w.tell(locale.T("The report was not sent. Try again later."))
				}
			})
		})
}

// ─── the input ───

// messageEntry — Enter sends, Shift+Enter begins a new line.
type messageEntry struct {
	widget.Entry
	onSend func()
	// onPaste — true: the text is taken, it is too long for the field.
	onPaste func(text string) bool
	rows    int // see fitRows
	// onShortcut — true: it is of the window.
	onShortcut func(*desktop.CustomShortcut) bool
}

func newMessageEntry(onSend func()) *messageEntry {
	e := &messageEntry{onSend: onSend}
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.ExtendBaseWidget(e)
	return e
}

func (e *messageEntry) TypedKey(key *fyne.KeyEvent) {
	if (key.Name == fyne.KeyReturn || key.Name == fyne.KeyEnter) && !shiftHeld() {
		e.onSend()
		return
	}
	e.Entry.TypedKey(key)
}

func (e *messageEntry) TypedShortcut(s fyne.Shortcut) {
	if paste, ok := s.(*fyne.ShortcutPaste); ok && !e.Disabled() && e.onPaste != nil && e.onPaste(paste.Clipboard.Content()) {
		return
	}
	// The window has its own: the focused field gets them first.
	if own, ok := s.(*desktop.CustomShortcut); ok && e.onShortcut != nil && e.onShortcut(own) {
		return
	}
	e.Entry.TypedShortcut(s)
}

func shiftHeld() bool {
	d, ok := fyne.CurrentApp().Driver().(desktop.Driver)
	return ok && d.CurrentKeyModifiers()&fyne.KeyModifierShift != 0
}

// fitRows — the field grows with the message, from one line to six: with one
// line it is as tall as the button next to it.
func (e *messageEntry) fitRows() {
	const most = 6
	rows := strings.Count(e.Text, "\n") + 1
	if width := e.Size().Width - 2*theme.InputBorderSize(); width > 0 && rows < most {
		// A long line takes several.
		text := widget.NewRichText(&widget.TextSegment{Style: widget.RichTextStyleInline, Text: e.Text})
		text.Wrapping = e.Wrapping
		text.Resize(fyne.NewSize(width, 0))
		line := fyne.MeasureText("M", theme.TextSize(), fyne.TextStyle{}).Height
		rows = int((text.MinSize().Height-2*theme.InnerPadding())/line + 0.5)
	}
	if rows < 1 {
		rows = 1
	}
	if rows > most {
		rows = most
	}
	if rows != e.rows {
		e.rows = rows
		e.SetMinRowsVisible(rows)
	}
}

// Resize — at another width the message takes another number of lines.
func (e *messageEntry) Resize(size fyne.Size) {
	other := size.Width != e.Size().Width
	e.Entry.Resize(size)
	if other {
		e.fitRows()
	}
}

// toEnd puts the cursor after the message.
func (e *messageEntry) toEnd() { e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyPageDown}) }

// ─── before the first message ───

type emptyPage struct {
	content fyne.CanvasObject
	about   *grayText
	hints   []*widget.Button
}

func newEmptyPage(p *talkPage) *emptyPage {
	e := &emptyPage{about: hint("")}
	e.about.segment.Style.Alignment = fyne.TextAlignCenter
	e.about.segment.Style.SizeName = theme.SizeNameText
	title := bold(locale.T("What do you need help with?"))
	title.Alignment = fyne.TextAlignCenter
	icon := widget.NewIcon(theme.NewPrimaryThemedResource(iconChat))
	column := newColumn(theme.Padding(),
		container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(44), icon)), title, e.about)
	for _, text := range []string{
		locale.T("A site or an app does not open"),
		locale.T("Send one app through a certain country"),
		locale.T("Explain what my rules do"),
	} {
		question := text
		b := widget.NewButton(question, func() { p.w.chat.SendWith(p.view.Chat, question, chatcore.LinksByLook) })
		e.hints = append(e.hints, b)
		column.Add(b)
	}
	e.content = sided(container.NewVBox(layout.NewSpacer(), column, layout.NewSpacer()))
	return e
}

func (e *emptyPage) update(v chatcore.View) {
	about := locale.T(emptyAskText)
	if v.Permissions.Bypass {
		about = locale.T(emptyBypassText)
	}
	e.about.SetText(about)
	for _, b := range e.hints {
		setEnabled(b, v.CanWrite)
	}
}

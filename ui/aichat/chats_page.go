package aichat

import (
	"image/color"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
)

const (
	listWidth = 240
	// wideFrom — a wider window shows the list beside the conversation, in a
	// narrower one the list is a page of its own.
	wideFrom = listWidth + minPageWidth
)

// chatsPage — the list of the conversations.
type chatsPage struct {
	w       *chatWindow
	content fyne.CanvasObject
	list    *fyne.Container
	none    fyne.CanvasObject
	rows    map[string]*chatRow
	lxBox   *chatRow // the first one, always there
	ask     *widget.Button
}

func newChatsPage(w *chatWindow) *chatsPage {
	p := &chatsPage{w: w, rows: map[string]*chatRow{}, list: container.New(layout.NewCustomPaddedVBoxLayout(0))}
	p.ask = widget.NewButtonWithIcon(locale.T("Ask AI"), icons.AIChat, w.newChat)
	p.none = container.NewPadded(hint(locale.T("Your conversations with the assistant will be here.")))
	head := pageHead(bold(locale.T("Chats")))
	p.lxBox = newRow(p, icons.Pin, w.openLxBox, func() []*fyne.MenuItem { return []*fyne.MenuItem{w.stopLettersItem()} })
	pinned := container.NewVBox(head, p.lxBox, widget.NewSeparator())
	bottom := container.New(layout.NewCustomPaddedLayout(sideGap, sideGap, sideGap, sideGap), p.ask)
	p.content = container.NewBorder(pinned, bottom, nil, nil,
		container.NewStack(components.WheelScroll(p.list, func(o fyne.CanvasObject) *container.Scroll { return container.NewVScroll(o) }), container.NewVBox(p.none)))
	return p
}

// pageHead — the bar over a page: of one height everywhere, so that the lines
// under the list and under the conversation meet.
func pageHead(content fyne.CanvasObject) fyne.CanvasObject {
	height := widget.NewButtonWithIcon("", icons.Chat, nil).MinSize().Height
	tall := canvas.NewRectangle(color.Transparent)
	tall.SetMinSize(fyne.NewSize(0, height))
	in := container.New(layout.NewCustomPaddedLayout(0, 0, sideGap-theme.InnerPadding(), 0), content)
	return container.NewVBox(container.NewStack(tall, in), widget.NewSeparator())
}

// setMain — one button of the window is blue: the main thing to do now.
func setMain(b *widget.Button, on bool) {
	importance := widget.MediumImportance
	if on {
		importance = widget.HighImportance
	}
	if b.Importance != importance {
		b.Importance = importance
		b.Refresh()
	}
}

func (p *chatsPage) update(chats []chatcore.Chat, lx chatcore.LxBoxView, now time.Time) {
	last := lx.Last
	if last == "" {
		last = locale.T("A person answers here, not an AI")
	}
	setMain(p.ask, !p.w.wide)
	onLxBox := p.w.page == pageLxBox
	p.lxBox.show(lxBoxName, last, onLxBox && p.w.wide, lx.Unseen)
	rows := make(map[string]*chatRow, len(chats))
	objects := make([]fyne.CanvasObject, 0, len(chats))
	for _, c := range chats {
		row := p.rows[c.ID]
		if row == nil {
			row = newChatRow(p, c.ID)
		}
		c.OnScreen = c.OnScreen && p.w.wide && !onLxBox // in a narrow window nothing stands beside it
		row.set(c, now)
		rows[c.ID] = row
		objects = append(objects, row)
	}
	p.rows = rows
	setVisible(p.none, len(chats) == 0)
	if !sameObjects(p.list.Objects, objects) {
		p.list.Objects = objects
		p.list.Refresh()
	}
}

// chatRow — a line of the list: the beginning of the first question, the day and
// what is new. A click opens it, the right button has the rest.
type chatRow struct {
	ttwidget.ToolTipWidget
	p     *chatsPage
	open  func()
	menu  func() []*fyne.MenuItem
	title string
	about string
	on    bool
	dot   bool
	hover bool
	// See Chat.
	compressBlock chatcore.CompressBlock
	canFinish     bool

	bg     *canvas.Rectangle
	name   *widget.Label
	under  *grayText
	mark   *fynewidget.Icon
	object fyne.CanvasObject
}

func newChatRow(p *chatsPage, id string) *chatRow {
	var r *chatRow
	r = newRow(p, nil, func() { p.w.openChat(id) }, func() []*fyne.MenuItem {
		compress := fyne.NewMenuItem(compressCaption(r.compressBlock), func() { p.w.askCompress(id) }) // l10n-exempt: translated there
		compress.Icon, compress.Disabled = icons.Compress, r.compressBlock != ""
		finish := fyne.NewMenuItem(locale.T("Finish the conversation"), func() { p.w.finishChat(id) })
		finish.Icon, finish.Disabled = icons.Finish, !r.canFinish
		drop := fyne.NewMenuItem(locale.T("Delete"), func() { p.w.askDelete(id) })
		drop.Icon = icons.Delete
		return []*fyne.MenuItem{compress, finish, drop}
	})
	return r
}

// newRow — pin is an icon at the left, nil — none.
func newRow(p *chatsPage, pin fyne.Resource, open func(), menu func() []*fyne.MenuItem) *chatRow {
	r := &chatRow{p: p, open: open, menu: menu, bg: canvas.NewRectangle(color.Transparent), name: widget.NewLabel(""), under: hint("")}
	r.name.Truncation = fyne.TextTruncateEllipsis
	r.under.Wrapping, r.under.Truncation = fyne.TextWrapOff, fyne.TextTruncateEllipsis
	r.mark = fynewidget.NewIcon(icons.DotWarning)
	r.mark.Hide()
	column := container.New(layout.NewCustomPaddedVBoxLayout(-theme.InnerPadding()*1.6), r.name, r.under)
	left := sideGap - theme.InnerPadding()
	var icon fyne.CanvasObject
	if pin != nil {
		left = sideGap - theme.Padding()
		icon = container.NewCenter(fynewidget.NewIcon(pin))
	}
	r.object = container.NewStack(r.bg, container.New(layout.NewCustomPaddedLayout(0, 0, left, theme.Padding()),
		container.NewBorder(nil, nil, icon, container.NewCenter(r.mark), column)))
	r.ExtendBaseWidget(r)
	return r
}

func (r *chatRow) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(r.object) }

func (r *chatRow) MinSize() fyne.Size {
	r.ExtendBaseWidget(r)
	return fyne.NewSize(0, r.object.MinSize().Height)
}

func (r *chatRow) set(c chatcore.Chat, now time.Time) {
	title := c.Title
	if title == "" {
		title = locale.T("Conversation")
	}
	about := chatAbout(c, now)
	r.compressBlock, r.canFinish = c.CompressBlock, c.CanFinish
	r.show(title, about, c.OnScreen, c.Unseen)
}

func (r *chatRow) show(title, about string, on, unseen bool) {
	if r.title == title && r.about == about && r.on == on && r.dot == unseen {
		return
	}
	r.title, r.about, r.on, r.dot = title, about, on, unseen
	r.name.TextStyle = fyne.TextStyle{}
	if unseen {
		r.name.TextStyle = uitheme.Heading
	}
	r.name.SetText(title)
	r.under.SetText(about)
	setVisible(r.mark, unseen)
	r.Refresh()
}

func (r *chatRow) Refresh() {
	r.bg.FillColor = color.Transparent
	switch {
	case r.on:
		r.bg.FillColor = theme.Color(theme.ColorNameSelection)
	case r.hover:
		r.bg.FillColor = theme.Color(theme.ColorNameHover)
	}
	r.ToolTipWidget.Refresh()
}

func (r *chatRow) Tapped(*fyne.PointEvent) { r.open() }

func (r *chatRow) TappedSecondary(at *fyne.PointEvent) {
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", r.menu()...), r.p.w.win.Canvas(), at.AbsolutePosition)
}

func (r *chatRow) Cursor() desktop.Cursor { return desktop.PointerCursor }

func (r *chatRow) MouseIn(e *desktop.MouseEvent) {
	// The whole question, when the line has only its beginning.
	tip := ""
	if fyne.MeasureText(r.title, theme.TextSize(), r.name.TextStyle).Width > r.name.Size().Width-2*theme.InnerPadding() {
		tip = r.title
	}
	r.SetToolTip(tip)
	r.ToolTipWidget.MouseIn(e)
	r.hover = true
	r.Refresh()
}

func (r *chatRow) MouseMoved(e *desktop.MouseEvent) { r.ToolTipWidget.MouseMoved(e) }

func (r *chatRow) MouseOut() {
	r.ToolTipWidget.MouseOut()
	r.hover = false
	r.Refresh()
}

// chatAbout — the day of the last message and what matters about it.
func chatAbout(c chatcore.Chat, now time.Time) string {
	state := ""
	switch {
	case c.Waits:
		state = locale.T("waiting for you")
	case c.Compressing:
		state = locale.T("compressing…")
	case c.Busy:
		state = locale.T("answering…")
	case c.Wrote == chatcore.FromTeam:
		state = locale.T("the L×Box team wrote")
	case c.Unseen:
		state = locale.T("there is an answer")
	case c.ReadOnly != "":
		state = locale.T("read only")
	case c.State == chatcore.ChatFinished:
		state = locale.T("finished")
	}
	day := dayText(c.Last, now, state == "")
	switch {
	case state == "":
		return day
	case day == "":
		return state
	}
	return day + " · " + state
}

var dayKeys = [...]string{
	"January %d",   // l10n-key
	"February %d",  // l10n-key
	"March %d",     // l10n-key
	"April %d",     // l10n-key
	"May %d",       // l10n-key
	"June %d",      // l10n-key
	"July %d",      // l10n-key
	"August %d",    // l10n-key
	"September %d", // l10n-key
	"October %d",   // l10n-key
	"November %d",  // l10n-key
	"December %d",  // l10n-key
}

func dayText(at, now time.Time, clock bool) string {
	if at.IsZero() {
		return ""
	}
	at, now = at.Local(), now.Local()
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	switch {
	case day(at) == day(now) && clock:
		return locale.Tf("today, %s", at.Format(clockFormat))
	case day(at) == day(now):
		return locale.T("today")
	case day(at) == day(now.AddDate(0, 0, -1)):
		return locale.T("yesterday")
	}
	return dateText(at, now)
}

// dateText — the day of the month, with the year when it is another one.
func dateText(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	text := locale.Tf(dayKeys[at.Month()-1], at.Day())
	if at.Year() != now.Year() {
		text += " " + strconv.Itoa(at.Year())
	}
	return text
}

// ─── the list and the page beside it ───

// splitLayout — the list, a line and the page side by side; in a narrow window —
// one of the two.
type splitLayout struct{ w *chatWindow }

func (splitLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	height := fyne.Max(objects[0].MinSize().Height, objects[2].MinSize().Height)
	return fyne.NewSize(minPageWidth, height)
}

func (l splitLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	list, line, page := objects[0], objects[1], objects[2]
	w := l.w
	if wide := size.Width >= wideFrom; wide != w.wide {
		w.wide = wide
		w.drawLater()
	}
	setVisible(list, w.hasList && (w.wide || w.listOpen))
	setVisible(page, !w.hasList || w.wide || !w.listOpen)
	setVisible(line, w.hasList && w.wide)
	w.showBack()
	left := float32(0)
	if w.hasList && w.wide {
		left = listWidth + line.MinSize().Width
		line.Move(fyne.NewPos(listWidth, 0))
		line.Resize(fyne.NewSize(line.MinSize().Width, size.Height))
		list.Resize(fyne.NewSize(listWidth, size.Height))
	} else {
		list.Resize(size)
	}
	list.Move(fyne.Position{})
	page.Move(fyne.NewPos(left, 0))
	page.Resize(fyne.NewSize(size.Width-left, size.Height))
	// The line under the conversation takes one row or two by the width it has got
	// only now.
	if c, ok := w.talk.content.(*fyne.Container); ok && page.Visible() {
		c.Layout.Layout(c.Objects, c.Size())
	}
}

// openChat puts a conversation on the screen; its file may have to be read.
func (w *chatWindow) openChat(id string) {
	w.background(func() bool { return w.chat.OpenChat(id) }, func(ok bool) {
		if !ok {
			w.draw()
			return
		}
		w.listOpen = false
		w.open(pageTalk)
		w.draw()
		w.talk.focus()
	})
}

func (w *chatWindow) newChat() {
	w.listOpen = false
	w.chat.NewConversation()
	w.open(pageTalk)
	w.draw()
	w.talk.focus()
}

// The keys of the window, with Ctrl or, on a Mac, with Command: N — a new
// conversation, PageUp and PageDown — the one above and below in the list, with
// Shift and Backspace — delete this one.
func (w *chatWindow) addShortcuts() {
	def := fyne.KeyModifierShortcutDefault
	for _, s := range []*desktop.CustomShortcut{
		{KeyName: fyne.KeyN, Modifier: def}, {KeyName: fyne.KeyPageUp, Modifier: def}, {KeyName: fyne.KeyPageDown, Modifier: def},
		{KeyName: fyne.KeyBackspace, Modifier: def | fyne.KeyModifierShift},
	} {
		w.win.Canvas().AddShortcut(s, func(got fyne.Shortcut) {
			if own, ok := got.(*desktop.CustomShortcut); ok {
				w.shortcut(own)
			}
		})
	}
}

func (w *chatWindow) shortcut(s *desktop.CustomShortcut) bool {
	def := fyne.KeyModifierShortcutDefault
	if w.closed || w.win.Canvas().Overlays().Top() != nil {
		return false
	}
	switch {
	case s.KeyName == fyne.KeyN && s.Modifier == def:
		w.newChat()
	case s.KeyName == fyne.KeyPageUp && s.Modifier == def:
		w.openNext(-1)
	case s.KeyName == fyne.KeyPageDown && s.Modifier == def:
		w.openNext(1)
	case s.KeyName == fyne.KeyBackspace && s.Modifier == def|fyne.KeyModifierShift:
		if !w.talk.remove.Disabled() && w.body.Objects[0] == w.talk.content {
			w.askDelete(w.talk.view.Chat)
		}
	default:
		return false
	}
	return true
}

func (w *chatWindow) openNext(step int) {
	chats := w.chat.Chats()
	at := -1 // the L×Box chat; a new conversation stands there too
	for i, c := range chats {
		if c.OnScreen && w.page != pageLxBox {
			at = i
		}
	}
	switch at += step; {
	case at == -1 && w.page != pageLxBox:
		w.openLxBox()
	case at >= 0 && at < len(chats):
		w.openChat(chats[at].ID)
	}
}

// openList — Back of the conversation in a narrow window.
func (w *chatWindow) openList() {
	w.listOpen = true
	w.lxBox.leave()
	w.draw()
}

// compressCaption — with the reason when it cannot be done now: a line of a menu
// has no tooltip of its own.
func compressCaption(b chatcore.CompressBlock) string {
	text := locale.T("Compress the conversation")
	if why := compressBlockText(b); why != "" {
		text += " · " + why
	}
	return text
}

func (w *chatWindow) askCompress(id string) {
	text := locale.T(compressText) + "\n\n" + locale.T("On the screen the conversation stays whole.")
	if own := w.talk.view.Own; own != nil && own.On {
		text += " " + locale.T("With your own model it is one request of your key.")
	}
	w.ask(locale.T("Compress the conversation?"), text, locale.T("Compress"), false, func() {
		var why chatcore.CompressBlock
		w.background(func() bool { why = w.chat.CompressChat(id); return why == "" }, func(ok bool) {
			if text := compressBlockText(why); !ok && text != "" {
				w.tell(locale.T("The conversation was not compressed.") + " " + upperFirst(text) + ".")
			}
		})
	})
}

// finishChat — without a question: a new message opens the conversation again.
func (w *chatWindow) finishChat(id string) {
	w.background(func() bool { return w.chat.FinishChat(id) }, func(bool) {})
}

func (w *chatWindow) askDelete(id string) {
	w.ask(locale.T("Delete this conversation?"), locale.T(deleteChatText), locale.T("Delete"), true, func() {
		if w.chat.DeleteChat(id) {
			w.tell(locale.T("The conversation is deleted"))
		}
	})
}

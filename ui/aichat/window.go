package aichat

import (
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	fynetooltip "github.com/dweymouth/fyne-tooltip"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

const (
	windowWidth  = 620
	windowHeight = 760
	// minPageWidth — the bar over the conversation fits in it in every language.
	minPageWidth = 440
	// messageDelay — how long a message like "Copied" stays over the page.
	messageDelay = 2500 * time.Millisecond
	// focusPoll — how often the window looks whether it got the focus while
	// there is something unseen: Fyne does not tell about the focus of a window.
	focusPoll = time.Second
)

// chatWindow — the only window of the chat.
type chatWindow struct {
	chat *chatcore.Controller
	win  fyne.Window

	body    *fyne.Container // the page on the screen
	loading fyne.CanvasObject
	start   *startPage
	code    *codePage
	own     *ownPage
	talk    *talkPage
	setup   *settingsPage
	// page — what the person opened; pages — where Back leads.
	page  pageKind
	pages []pageKind

	message      *widget.Label // a short message over the page
	messagePanel *fyne.Container
	messageTimer *time.Timer

	drawDue atomic.Bool
	closed  bool
}

// pageKind — a page of the window. pageTalk is the conversation or, while the
// chat is off, the choice of how to turn it on.
type pageKind int

const (
	pageTalk pageKind = iota
	pageSettings
	pageCode
	pageOwn
)

// current is touched in the UI thread only.
var current *chatWindow

// Open shows the window of the chat or raises the open one. UI thread.
func Open(app fyne.App, chat *chatcore.Controller) {
	if chat == nil {
		debuglog.ErrorLog("aichat window: the chat is not available")
		return
	}
	if current != nil {
		current.win.Show()
		current.win.RequestFocus()
		return
	}
	current = newWindow(app, chat)
	current.win.Show()
	current.win.RequestFocus()
}

// EntranceLabel — the caption of the entrance to the chat: with a dot while
// there is an answer or a question the person has not seen.
func EntranceLabel(chat *chatcore.Controller) string {
	if chat != nil && chat.Unseen() {
		return locale.T("AI chat") + " ●"
	}
	return locale.T("AI chat")
}

// OnUnseenChange calls f in the UI thread when the caption of the entrance
// changes. For the whole life of the process.
func OnUnseenChange(chat *chatcore.Controller, f func()) {
	if chat == nil {
		return
	}
	shown := chat.Unseen()
	chat.Subscribe(func() { // always in the one goroutine of the chat
		if unseen := chat.Unseen(); unseen != shown {
			shown = unseen
			fyne.Do(f)
		}
	})
}

func newWindow(app fyne.App, chat *chatcore.Controller) *chatWindow {
	w := &chatWindow{chat: chat, win: app.NewWindow(locale.T("AI chat"))}
	w.loading = container.NewCenter(widget.NewLabel(locale.T("Loading...")))
	w.start = newStartPage(w)
	w.code = newCodePage(w)
	w.own = newOwnPage(w)
	w.talk = newTalkPage(w)
	w.setup = newSettingsPage(w)
	w.body = container.NewStack(w.loading)

	w.message = widget.NewLabel("")
	w.message.Wrapping = fyne.TextWrapWord
	w.messagePanel = newHug(toastStyle, w.message, func() string { return w.message.Text }, 0.9, true)
	w.messagePanel.Hide()

	root := container.NewStack(w.body, container.New(overlayLayout{top: 52}, w.messagePanel))
	w.win.SetContent(fynetooltip.AddWindowToolTipLayer(root, w.win.Canvas()))
	w.win.Resize(fyne.NewSize(windowWidth, windowHeight))
	fynewidget.CenterOnScreen(w.win)

	done := make(chan struct{})
	unsubscribe := chat.Subscribe(w.drawLater)
	w.win.SetOnClosed(func() {
		if w.page == pageOwn {
			w.own.leave()
		}
		w.setup.link.clear()
		w.closed = true
		unsubscribe()
		go chat.Left()
		close(done)
		w.talk.thinking.stop()
		if w.messageTimer != nil {
			w.messageTimer.Stop()
		}
		fynetooltip.DestroyWindowToolTipLayer(w.win.Canvas())
		current = nil
	})
	w.draw()
	go func() {
		chat.Open()
		chat.Entered()
		w.drawLater()
	}()
	go w.watchFocus(done)
	return w
}

// drawLater asks for a redraw from any goroutine; calls that come before it
// happens make one.
func (w *chatWindow) drawLater() {
	if w.drawDue.CompareAndSwap(false, true) {
		fyne.Do(func() {
			w.drawDue.Store(false)
			w.draw()
		})
	}
}

func (w *chatWindow) draw() {
	if w.closed {
		return
	}
	v := w.chat.View()
	var page fyne.CanvasObject
	switch {
	case !v.Loaded:
		page = w.loading
	case w.page == pageOwn:
		w.own.update(v)
		page = w.own.content
	case w.page == pageCode:
		w.code.update(v)
		page = w.code.content
	case w.page == pageSettings && v.Active:
		w.setup.update(v)
		page = w.setup.content
	case !v.Active && !v.Closed:
		page = w.start.content
	default:
		w.talk.update(v)
		page = w.talk.content
	}
	if w.body.Objects[0] != page {
		w.body.Objects[0] = page
		w.body.Refresh()
		switch page {
		case w.talk.content:
			w.talk.toBottom()
			w.talk.focus()
		case w.code.content:
			w.win.Canvas().Focus(w.code.input)
		}
	}
	w.markSeen()
}

// open shows a page; the conversation is the bottom of the pile.
func (w *chatWindow) open(page pageKind) {
	if page == w.page {
		return
	}
	w.pages = append(w.pages, w.page)
	if page == pageTalk {
		w.pages = nil
	}
	w.turnTo(page)
}

func (w *chatWindow) back() {
	page := pageTalk
	if n := len(w.pages); n > 0 {
		page, w.pages = w.pages[n-1], w.pages[:n-1]
	}
	w.turnTo(page)
}

func (w *chatWindow) turnTo(page pageKind) {
	switch w.page {
	case pageOwn:
		w.own.leave()
	case pageSettings:
		w.setup.link.clear()
	case pageCode:
		w.code.then = nil
	}
	w.page = page
	if page == pageOwn {
		w.own.open()
	}
	w.draw()
}

// innerPage — a page with its title and Back over it.
type innerPage struct {
	content fyne.CanvasObject
	column  *fyne.Container
	scroll  *container.Scroll
}

// relayout — a text or a line in the column has another height now.
func (p innerPage) relayout() {
	width := p.scroll.Size().Width
	if width == 0 {
		return // not on the screen yet
	}
	p.column.Refresh()
	settle(p.scroll.Content, width)
	p.scroll.Refresh()
}

func (w *chatWindow) newInnerPage(title string, column *fyne.Container) innerPage {
	back := fynewidget.NewIconButton(theme.NavigateBackIcon(), locale.T("Back"), w.back)
	back.Importance = widget.LowImportance
	head := container.NewVBox(container.NewBorder(nil, nil, back, nil, bold(title)), widget.NewSeparator())
	scroll := pageScroll(column)
	return innerPage{container.NewBorder(head, nil, nil, nil, scroll), column, scroll}
}

func (w *chatWindow) watchFocus(done <-chan struct{}) {
	ticker := time.NewTicker(focusPoll)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if !platform.IsSleeping() && w.chat.Unseen() {
				fyne.Do(w.markSeen)
			}
		}
	}
}

// markSeen — the last entry is before the eyes of the person: the window has
// the focus and the conversation is scrolled down.
func (w *chatWindow) markSeen() {
	if w.closed || w.body.Objects[0] != w.talk.content || !w.chat.Unseen() || !w.talk.atBottom() {
		return
	}
	// Linux does not say who has the focus: an open window counts as seen.
	if focused, known := fynewidget.WindowFocused(w.win); known && !focused {
		return
	}
	w.chat.MarkSeen()
}

// tell shows a short message over the page.
func (w *chatWindow) tell(text string) {
	if w.closed {
		return
	}
	w.message.SetText(text)
	w.messagePanel.Show()
	w.messagePanel.Refresh()
	if w.messageTimer != nil {
		w.messageTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(messageDelay, func() {
		fyne.Do(func() {
			if w.messageTimer == timer && !w.closed {
				w.messagePanel.Hide()
			}
		})
	})
	w.messageTimer = timer
}

// ask — a question with a long text and two buttons.
func (w *chatWindow) ask(title, text, yes string, danger bool, then func()) {
	const width = 400
	label := wrapped(text)
	box := container.NewGridWrap(fyne.NewSize(width, settle(label, width)), label)
	d := dialog.NewCustomConfirm(title, yes, locale.T("Cancel"), box, func(ok bool) {
		if ok && !w.closed {
			then()
		}
	}, w.win)
	if danger {
		d.SetConfirmImportance(widget.DangerImportance)
	}
	d.Show()
}

// background runs a call that waits for the server and hands its answer to the
// UI thread, unless the window was closed meanwhile.
func (w *chatWindow) background(call func() bool, then func(ok bool)) {
	go func() {
		ok := call()
		fyne.Do(func() {
			if !w.closed {
				then(ok)
			}
		})
	}()
}

// ─── small parts of the pages ───

func wrapped(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}

// grayText — small gray text. A Label of low importance takes the color of what
// is switched off and is hardly seen on the dark theme.
type grayText struct {
	widget.RichText
	segment *widget.TextSegment
}

func hint(text string) *grayText {
	style := widget.RichTextStyleInline
	style.ColorName = theme.ColorNamePlaceHolder
	style.SizeName = theme.SizeNameCaptionText
	t := &grayText{segment: &widget.TextSegment{Style: style, Text: text}}
	t.Segments = []widget.RichTextSegment{t.segment}
	t.Wrapping = fyne.TextWrapWord
	t.Scroll = container.ScrollNone // the zero value scrolls both ways
	t.ExtendBaseWidget(t)
	return t
}

func (t *grayText) SetText(text string) {
	if t.segment.Text != text {
		t.segment.Text = text
		t.Refresh()
	}
}

func bold(text string) *widget.Label {
	l := wrapped(text)
	l.TextStyle.Bold = true
	return l
}

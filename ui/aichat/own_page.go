package aichat

import (
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// ownPage — the own model: the key, the strength and how to get a key. What is
// entered is saved by itself, Connect only turns the model on.
type ownPage struct {
	innerPage
	w *chatWindow

	guide    *widget.Accordion
	key      *keyEntry
	levels   *levelList
	consent  fyne.CanvasObject
	needKey  *grayText
	check    *widget.Button
	connect  *widget.Button
	remove   *widget.Button
	failed   *widget.Label
	link     *linkView
	level    chatcore.Level
	touched  bool // not touched is not saved
	filling  bool
	busy     bool // connecting or deleting
	active   bool
	attached bool // the model is connected
}

func newOwnPage(w *chatWindow) *ownPage {
	p := &ownPage{w: w, failed: wrapped(""), needKey: hint(locale.T("Enter the key to connect the model."))}
	p.failed.Importance = widget.DangerImportance

	steps := newColumn(-theme.InnerPadding())
	for i, step := range []string{
		locale.T("Open Google AI Studio with the button below. You need a Google account."),
		locale.T("Click Create API key. If it asks for a project, choose Create project, any name will do."),
		locale.T("Copy the key (Copy key), come back here and paste it."),
		locale.T("Click “Check connection”."),
	} {
		steps.Add(wrapped(strconv.Itoa(i+1) + ". " + step))
	}
	open := widget.NewButtonWithIcon(locale.T("Open Google AI Studio"), theme.ComputerIcon(), func() { openURL(chatcore.OwnKeyPage) })
	p.guide = widget.NewAccordion(widget.NewAccordionItem(locale.Tf("How to get a %s key", chatcore.OwnProvider),
		newColumn(0, steps, hint(locale.T("You do not need to set up payment (Set up billing).")), container.NewHBox(open))))

	p.key = newKeyEntry(p.keep)
	p.key.OnChanged = func(string) {
		if !p.filling {
			p.edited()
		}
	}
	p.levels = newLevelList(func(l chatcore.Level) {
		p.level = l
		p.edited()
		p.keep()
	})
	p.consent = consent(locale.T(activateConsentText))
	p.check = widget.NewButton(locale.T("Check connection"), p.runCheck)
	p.connect = widget.NewButton(locale.TN(1, "Connect"), p.send)
	p.connect.Importance = widget.HighImportance
	p.remove = widget.NewButton(locale.T("Delete the key"), p.askRemove)
	p.remove.Importance = widget.DangerImportance
	p.link = newLinkView(w, p.enable)

	p.innerPage = w.newInnerPage(locale.T("Own model"), newColumn(theme.Padding(),
		newColumn(-theme.InnerPadding(), bold(locale.T("Provider")), wrapped(chatcore.OwnProvider)),
		p.guide,
		newColumn(0, bold(locale.T("API key")), p.key,
			hint(locale.T("The key stays on this device. The conversation is kept on our server for 30 days."))),
		newColumn(0, bold(locale.T("Intelligence")), p.levels.content),
		p.consent,
		p.needKey,
		container.NewHBox(p.check, p.connect, p.remove),
		p.failed,
		p.link.content,
	))
	return p
}

// open fills the page with what is saved.
func (p *ownPage) open() {
	in, connected := p.w.chat.OwnForm()
	p.attached, p.level, p.touched = connected, in.Level, false
	p.filling = true
	p.key.SetText(in.Key)
	p.filling = false
	if connected {
		p.guide.CloseAll()
	} else {
		p.guide.Open(0)
	}
	p.failed.Hide()
	p.link.clear()
	p.enable()
}

// leave — the page is closed by any way.
func (p *ownPage) leave() {
	p.keep()
	p.link.clear()
}

func (p *ownPage) update(v chatcore.View) {
	if p.active != v.Active || p.attached != (v.Own != nil) {
		p.active, p.attached = v.Active, v.Own != nil
		p.enable()
	}
	if p.consent.Visible() == v.Active {
		setVisible(p.consent, !v.Active)
		p.relayout()
	}
}

func (p *ownPage) input() chatcore.OwnInput {
	return chatcore.OwnInput{Key: p.key.Text, Level: p.level}
}

// keep saves what is entered: the key when the input is over, not at every
// letter.
func (p *ownPage) keep() {
	if p.touched && !p.busy {
		p.touched = false
		p.w.chat.KeepOwn(p.input())
	}
}

// edited — the last outcome is not about what is entered now.
func (p *ownPage) edited() {
	p.touched = true
	p.failed.Hide()
	p.link.clear()
	p.enable()
}

func (p *ownPage) enable() {
	ready, free := chatcore.CleanKey(p.key.Text) != "", !p.busy && !p.link.running
	setEnabled(p.key, free)
	setEnabled(p.check, ready && free)
	setEnabled(p.connect, ready && free)
	setEnabled(p.remove, free)
	setVisible(p.connect, !p.attached)
	setVisible(p.remove, p.attached)
	setVisible(p.needKey, !ready)
	p.levels.set(p.level, free)
	p.relayout()
}

func (p *ownPage) runCheck() {
	p.keep()
	p.failed.Hide()
	in := p.input()
	p.link.run(&in)
}

func (p *ownPage) send() {
	in := p.input()
	p.busy = true
	p.failed.Hide()
	p.link.clear()
	p.enable()
	var r chatcore.ActivateResult
	p.w.background(func() bool {
		r = p.w.chat.ConnectOwn(in)
		return r.OK
	}, func(ok bool) {
		p.busy = false
		p.enable()
		if ok {
			p.touched = false
			p.w.back()
			return
		}
		text := r.Message
		if r.Offline {
			text = locale.T("No connection to the chat server.")
		}
		if text == "" {
			text = r.Code
		}
		p.failed.SetText(text)
		p.failed.Show()
		p.relayout()
	})
}

func (p *ownPage) askRemove() {
	text := locale.T(removeKeyOffText)
	if p.w.chat.View().HasPromo {
		text = locale.T("The chat will go on with the promo code, the conversation stays.")
	}
	p.w.ask(locale.T("Delete the key?"), text, locale.T("Delete"), true, func() {
		p.busy, p.touched = true, false // leaving must not bring the key back
		p.enable()
		p.w.background(p.w.chat.RemoveOwn, func(ok bool) {
			p.busy = false
			p.enable()
			if ok {
				p.w.open(pageTalk)
				return
			}
			p.w.tell(locale.T("No connection to the chat server. The AI chat stays on."))
		})
	})
}

// ─── the strength ───

// levelList — the rows of the strength: the figure, the name and in small print
// its models.
type levelList struct {
	content *fyne.Container
	pick    func(chatcore.Level)
	level   chatcore.Level
	enabled bool
	drawn   bool
}

func newLevelList(pick func(chatcore.Level)) *levelList {
	return &levelList{content: newColumn(0), pick: pick}
}

func (l *levelList) set(level chatcore.Level, enabled bool) {
	if l.drawn && l.level == level && l.enabled == enabled {
		return
	}
	l.level, l.enabled, l.drawn = level, enabled, true
	l.content.Objects = nil
	for _, o := range chatcore.OwnLevels() {
		models := newColumn(-theme.InnerPadding() * 1.5)
		for _, m := range o.Models {
			models.Add(hint(m))
		}
		var tapped func()
		if this := o.Level; enabled {
			tapped = func() { l.pick(this) }
		}
		figure := container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(28), widget.NewIcon(levelIcons[o.Level])))
		l.content.Add(choice(o.Level == level, levelName(o.Level), models, figure, tapped))
	}
	l.content.Refresh()
}

// choice — a row of a radio list: the mark, the title with what is under it and
// something at the right; a click anywhere chooses it.
func choice(on bool, title string, under, right fyne.CanvasObject, tapped func()) fyne.CanvasObject {
	icon := theme.RadioButtonIcon()
	if on {
		icon = theme.NewPrimaryThemedResource(theme.RadioButtonCheckedIcon())
	}
	texts := newColumn(-theme.InnerPadding()*1.5, wrapped(title))
	if under != nil {
		texts.Add(under)
	}
	row := container.NewBorder(nil, nil, iconBeside(icon, 7, 4), right, texts)
	if tapped == nil {
		return row
	}
	return fynewidget.NewTapWrap(row, tapped)
}

// pickOwnLevel — a click on the figure over the conversation.
func (w *chatWindow) pickOwnLevel() {
	const width = 340
	own := w.chat.View().Own
	if own == nil {
		return
	}
	var d *dialog.CustomDialog
	list := newLevelList(func(l chatcore.Level) {
		d.Hide()
		w.chat.SetOwnLevel(l)
	})
	list.set(own.Level, true)
	setup := widget.NewButtonWithIcon(locale.T("Own model"), theme.SettingsIcon(), func() {
		d.Hide()
		w.open(pageOwn)
	})
	setup.Importance = widget.LowImportance
	box := newColumn(0, list.content, widget.NewSeparator(), container.NewHBox(setup))
	d = dialog.NewCustom(locale.T("Intelligence"), locale.T("Cancel"),
		container.NewGridWrap(fyne.NewSize(width, settle(box, width)), box), w.win)
	d.Show()
}

// ─── the key ───

// keyEntry — a hidden text that says when the input is over.
type keyEntry struct {
	widget.Entry
	done func()
}

func newKeyEntry(done func()) *keyEntry {
	e := &keyEntry{done: done}
	e.Password = true
	e.OnSubmitted = func(string) { done() }
	e.ExtendBaseWidget(e)
	return e
}

func (e *keyEntry) FocusLost() {
	e.Entry.FocusLost()
	e.done()
}

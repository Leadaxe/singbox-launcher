package aichat

import (
	"context"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// ownPage — the own model: the service, its address and key, the models. What is
// entered is saved by itself, Connect only turns the model on.
type ownPage struct {
	innerPage
	w *chatWindow

	service *widget.Select
	address *lineEntry
	builtIn *widget.Label // in place of address when it is not the person's
	fixed   fyne.CanvasObject
	// plain — the address has no encryption, warning — of a custom address; each
	// with a key and without one.
	plain, warning [2]fyne.CanvasObject
	key            *lineEntry
	getKey         *fyne.Container
	keyNote        *grayText
	listLine       *fyne.Container
	models         *modelsView
	via            *fynewidget.Switch // through the L×Box server
	viaRow         fyne.CanvasObject
	consent        fyne.CanvasObject
	needs          *grayText // what is missing
	check          *widget.Button
	connect        *widget.Button
	remove         *widget.Button
	failed         *widget.Label
	link           *linkView
	refused        *fyne.Container // the models Connect found unfit
	question       *fyne.Container // about the L×Box server, under the check

	id string // of the service
	// place — whom the key in the field is given to: with another one the field
	// is emptied. "" — no address yet.
	place    string
	touched  bool // not touched is not saved
	filling  bool
	busy     bool // connecting or deleting
	active   bool
	attached bool // the model on the screen is connected
	saved    bool // something is saved for the place
	keyless  bool // and there is no key in it
	// connecting — the check was begun by Connect; anyway — some models did not
	// pass it, the person decides; declined — "Not now".
	connecting, anyway, declined bool

	listOf   string // the address and the key the list was asked with
	listStop context.CancelFunc
}

func newOwnPage(w *chatWindow) *ownPage {
	p := &ownPage{w: w, failed: wrapped(""), needs: hint(""), keyNote: hint(""), listLine: newColumn(0), getKey: newColumn(0), refused: newColumn(0), question: newColumn(0)}
	p.failed.Importance = widget.DangerImportance

	var names []string
	for _, s := range chatcore.OwnServices() {
		names = append(names, serviceName(s))
	}
	p.service = widget.NewSelect(names, func(string) {
		if i := p.service.SelectedIndex(); !p.filling && i >= 0 {
			p.choose(chatcore.OwnServices()[i].ID)
		}
	})
	p.address = newLineEntry(func() {
		p.settleAddress()
		p.entered()
	})
	p.address.OnChanged = func(string) {
		if !p.filling {
			p.edited()
		}
	}
	p.address.SetPlaceHolder("https://example.com/v1") // l10n-exempt: a sample of an address
	p.builtIn = wrapped("")
	p.builtIn.Selectable = true
	p.fixed = newPanel(fieldStyle, 0, p.builtIn)
	p.key = newLineEntry(p.entered)
	p.key.Password = true
	p.key.OnChanged = p.address.OnChanged
	warn := func(text string) fyne.CanvasObject {
		return linkLine(theme.NewWarningThemedResource(theme.WarningIcon()), text, "")
	}
	p.plain = [2]fyne.CanvasObject{warn(locale.T("An http:// address: the key goes unencrypted")), warn(locale.T("An http:// address: the conversation goes unencrypted"))}
	p.warning = [2]fyne.CanvasObject{warn(locale.T("The owner of this address sees your key and the conversation")), warn(locale.T("The owner of this address sees the conversation"))}
	p.models = newModelsView(func() {
		p.touched = true
		p.outdated()
		p.keep()
		p.enable() // с первой моделью адрес без ключа готов: его можно и удалить
	}, func() { p.relayout() })

	p.via = fynewidget.NewSwitch(func(on bool) {
		if !p.filling {
			p.setVia(on)
		}
	})
	p.viaRow = fynewidget.NewSettingsBlock("", fynewidget.NewSettingsRow(locale.T("Go through the L×Box server"),
		locale.T("Turn on if the service does not answer from your country. The key passes through the server."), p.via))

	p.consent = consent(locale.T(activateConsentText))
	p.check = widget.NewButton(locale.T("Check connection"), p.runCheck)
	p.connect = widget.NewButton(locale.TN(1, "Connect"), p.checkAndSend)
	p.connect.Importance = widget.HighImportance
	p.remove = widget.NewButton(locale.T("Delete the key"), p.askRemove)
	p.remove.Importance = widget.DangerImportance
	p.link = newLinkView(w, p.enable)
	p.link.checked = func(c chatcore.LinkCheck) {
		p.models.checks = map[string]chatcore.ModelCheck{}
		for _, m := range c.Models {
			p.models.checks[m.Model] = m
		}
		p.models.checking = c.Running
		p.models.draw()
		if !c.Running && p.connecting {
			p.connecting = false
			p.checkedToSend()
		}
	}

	p.innerPage = w.newInnerPage(locale.T("Own model"), newColumn(theme.Padding(),
		newColumn(0, bold(locale.TN(1, "Service")), p.service),
		newColumn(0, bold(locale.T("API address (URL)")), p.address, p.fixed,
			hint(locale.T("Protocol: OpenAI-compatible"))),
		p.plain[0], p.plain[1],
		p.warning[0], p.warning[1],
		newColumn(0, bold(locale.T("API key")), p.key, p.getKey, p.keyNote),
		p.listLine,
		p.models.content,
		p.viaRow,
		p.consent,
		p.needs,
		p.refused,
		container.NewHBox(p.check, p.connect, p.remove),
		p.failed,
		p.link.content,
		p.question,
	))
	return p
}

func serviceName(s chatcore.OwnService) string {
	if s.Custom {
		return locale.T(s.Name)
	}
	return s.Name
}

// open fills the page with what is saved.
func (p *ownPage) open() {
	p.fill(p.w.chat.OwnForm())
	p.models.unfold(chatcore.OwnServiceOf(p.id).Custom || p.input().Changed())
	p.askList()
}

// fill puts a saved service on the page.
func (p *ownPage) fill(in chatcore.OwnInput, connected bool) {
	s := chatcore.OwnServiceOf(in.Service)
	p.dropList()
	p.id, p.attached, p.touched = s.ID, connected, false
	p.place = ""
	if in.Address != "" || !s.Custom {
		p.place = in.Place()
	}
	p.filling = true
	p.service.SetSelected(serviceName(s))
	p.address.SetText(in.Address)
	p.key.SetText(in.Key)
	p.via.SetChecked(in.ViaServer)
	p.filling = false
	p.savedIs(in)
	p.builtIn.SetText(in.Address)
	setVisible(p.address, s.Custom)
	setVisible(p.fixed, !s.Custom)
	p.fillGetKey(s)
	p.models.checks = p.w.chat.OwnChecks(in)
	p.models.fill(s, in.Models)
	p.failed.Hide()
	p.link.clear()
	p.enable()
}

// savedIs — what is on the disk for the place: a key or a ready address without one.
func (p *ownPage) savedIs(in chatcore.OwnInput) {
	p.saved, p.keyless = in.Key != "" || in.Ready(), in.Key == ""
	text := locale.T("Delete the key")
	if p.keyless {
		text = locale.T("Delete the address")
	}
	if p.remove.Text != text {
		p.remove.SetText(text)
	}
}

// fillGetKey — "Get a key" unfolds how to do it.
func (p *ownPage) fillGetKey(s chatcore.OwnService) {
	p.getKey.Objects = nil
	if s.KeyPage != "" {
		steps := newColumn(-theme.InnerPadding())
		for i, step := range s.KeySteps {
			steps.Add(wrapped(strconv.Itoa(i+1) + ". " + locale.T(step)))
		}
		open := widget.NewButtonWithIcon(locale.Tf("Open %s", s.KeySite), icons.External, func() { openURL(s.KeyPage) })
		guide := newColumn(0, steps, hint(locale.T("You do not need to set up payment (Set up billing).")), container.NewHBox(open))
		guide.Hide()
		link := widget.NewHyperlink(locale.T("Get a key"), nil)
		link.OnTapped = func() {
			setVisible(guide, !guide.Visible())
			p.relayout()
		}
		p.getKey.Objects = []fyne.CanvasObject{container.NewHBox(link), guide}
	}
	p.getKey.Refresh()
}

// choose — another service: with its own key.
func (p *ownPage) choose(id string) {
	if id == p.id {
		return
	}
	p.keep()
	p.fill(p.w.chat.OwnFormOf(id, ""))
	p.models.unfold(chatcore.OwnServiceOf(id).Custom || p.input().Changed())
	p.touched = true // where the page was left is remembered
	p.askList()
}

// settleAddress — the input of the address is over. A key belongs to the scheme,
// the host and the port: with another one the field gets the key saved for it
// or is emptied.
func (p *ownPage) settleAddress() {
	if !chatcore.OwnServiceOf(p.id).Custom {
		return
	}
	clean := chatcore.CleanAddress(p.address.Text)
	if clean == "" {
		return
	}
	if clean != p.address.Text {
		p.putText(p.address, clean)
	}
	now := p.input()
	place := now.Place()
	if place == p.place {
		return
	}
	saved, connected := p.w.chat.OwnFormOf(p.id, clean)
	switch {
	case (saved.Key != "" || saved.Ready()) && (p.place != "" || p.key.Text == ""):
		p.fill(saved, connected)
	case p.place != "":
		p.putText(p.key, "")
		p.showVia(false) // the choice was made for another service
		p.attached, p.saved = false, false
	default: // a key typed before the address has not been anybody's yet
		p.attached = connected
	}
	p.place = place
	p.touched = true
	p.outdated()
	p.models.checks = nil
	p.models.draw()
}

func (p *ownPage) putText(e *lineEntry, text string) {
	p.filling = true
	e.SetText(text)
	p.filling = false
}

// entered — the input of a field is over: it is saved and the service is asked
// for its models. Not at every letter: a half of an address is another host.
func (p *ownPage) entered() {
	p.keep()
	p.askList()
	p.enable()
}

// leave — the page is closed by any way.
func (p *ownPage) leave() {
	p.keep()
	p.dropList()
	p.link.clear()
}

func (p *ownPage) update(v chatcore.View) {
	attached := v.Own != nil && p.place == v.Own.Place
	if p.active != v.Active || p.attached != attached {
		p.active, p.attached = v.Active, attached
		p.enable()
	}
	if p.consent.Visible() == v.Active {
		setVisible(p.consent, !v.Active)
		p.relayout()
	}
}

func (p *ownPage) input() chatcore.OwnInput {
	return chatcore.OwnInput{Service: p.id, Address: p.address.Text, Key: p.key.Text, Models: p.models.models, ViaServer: p.via.Checked}
}

// keep saves what is entered: when the input is over, not at every letter.
func (p *ownPage) keep() {
	p.settleAddress()
	if p.touched && !p.busy {
		p.touched = false
		in := p.input()
		p.w.chat.KeepOwn(in)
		if p.place != "" && in.Place() == p.place {
			saved, _ := p.w.chat.OwnFormOf(p.id, in.Address)
			p.savedIs(saved)
		}
	}
}

// edited — a letter of the address or of the key: what is known is not about
// them.
func (p *ownPage) edited() {
	p.touched = true
	p.dropList()
	if p.models.checks != nil {
		p.models.checks = nil
		p.models.draw()
	}
	p.outdated()
}

// outdated — the last outcome is not about what is entered now.
func (p *ownPage) outdated() {
	p.connecting, p.anyway, p.declined = false, false, false
	p.failed.Hide()
	p.link.clear()
}

func (p *ownPage) enable() {
	in, free := p.input(), !p.busy && !p.link.running
	custom, noKey := chatcore.OwnServiceOf(p.id).Custom, chatcore.CleanKey(p.key.Text) == ""
	needs := ""
	switch {
	case custom && strings.TrimSpace(p.address.Text) == "":
		needs = locale.T("Enter the API address.")
	case custom && chatcore.CleanAddress(p.address.Text) == "":
		needs = locale.T("Enter an address like https://example.com/v1")
	case noKey && in.NeedsKey():
		needs = locale.T("Enter the key to connect the model.")
	case len(in.Queue(chatcore.LevelLow)) == 0:
		needs = locale.T("Add at least one model to Low.")
	}
	plain := custom && strings.HasPrefix(chatcore.CleanAddress(p.address.Text), "http://")
	for i, on := range []bool{!noKey, noKey} {
		setVisible(p.plain[i], plain && on)
		setVisible(p.warning[i], custom && on)
	}
	p.needs.SetText(needs)
	setVisible(p.needs, needs != "")
	onServer := in.ServerName() != ""
	setVisible(p.viaRow, onServer)
	note := locale.T("The key does not go to our server. The conversation is kept there for 30 days.")
	if onServer {
		note = locale.T("The key stays on this device unless “Go through the L×Box server” is on. The conversation is kept on our server for 30 days.")
	}
	if noKey && !in.NeedsKey() {
		note = locale.T("Leave empty if this address needs no key.") + " " + note
	}
	p.keyNote.SetText(note)
	setEnabled(p.via, free)
	setEnabled(p.service, free)
	setEnabled(p.address, free)
	setEnabled(p.key, free)
	// A name typed in the field of Low and not entered counts too.
	ready := needs == "" || len(in.Queue(chatcore.LevelLow)) == 0 && p.models.waits() && !(noKey && in.NeedsKey()) && chatcore.CleanAddress(in.Address) != ""
	setEnabled(p.check, ready && free)
	setEnabled(p.connect, ready && free)
	setEnabled(p.remove, free)
	setVisible(p.connect, !p.attached)
	// While another address is being typed there is nothing to delete.
	setVisible(p.remove, p.saved && p.place == in.Place())
	if p.models.enabled != free || p.models.checking && !p.link.running {
		p.models.enabled, p.models.checking = free, p.link.running
		p.models.draw()
	}
	p.drawRefused()
	p.relayout()
}

// ready takes what is typed; false — the key in the field was of another
// address, or something else is missing.
func (p *ownPage) ready() bool {
	p.models.typed()
	p.keep()
	p.enable()
	return p.input().Ready()
}

func (p *ownPage) runCheck() {
	if !p.ready() {
		return
	}
	p.failed.Hide()
	p.declined = false
	in := p.input()
	p.models.unfold(true)
	p.link.run(&in)
}

// checkAndSend — Connect asks the models that have not been checked yet first:
// what does not fit is named, and the person decides.
func (p *ownPage) checkAndSend() {
	if !p.ready() {
		return
	}
	if p.anyway || p.checkedAll() {
		p.checkedToSend()
		return
	}
	p.runCheck()
	p.connecting = p.link.running
}

func (p *ownPage) checkedToSend() {
	if p.w.closed || p.busy || p.link.running {
		return
	}
	if reasons, _ := p.refusedModels(); len(reasons) > 0 && !p.anyway {
		p.anyway = true
		p.enable()
		p.scroll.ScrollToBottom()
		return
	}
	p.send()
}

func (p *ownPage) send() {
	if !p.ready() {
		return
	}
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

// ─── the list of models ───

// dropList — the list is of another key or address; its late answer is not
// taken.
func (p *ownPage) dropList() {
	if p.listStop != nil {
		p.listStop()
		p.listStop = nil
	}
	p.listOf, p.listLine.Objects = "", nil
	p.listLine.Refresh()
	if p.models.list != nil {
		p.models.list = nil
		p.models.draw()
	}
}

func listOf(in chatcore.OwnInput) string {
	return in.Place() + " " + chatcore.CleanAddress(in.Address) + " " + chatcore.CleanKey(in.Key)
}

func (p *ownPage) askList() {
	in := p.input()
	custom := chatcore.OwnServiceOf(p.id).Custom
	if chatcore.CleanKey(in.Key) == "" && in.NeedsKey() || custom && chatcore.CleanAddress(in.Address) == "" || p.busy || listOf(in) == p.listOf {
		return
	}
	p.dropList()
	ctx, stop := context.WithCancel(context.Background())
	p.listOf, p.listStop = listOf(in), stop
	go func() {
		list := p.w.chat.ListModels(ctx, in)
		fyne.Do(func() {
			if ctx.Err() != nil || p.w.closed {
				return
			}
			stop()
			p.listStop = nil
			p.showList(in, list)
		})
	}()
}

func (p *ownPage) showList(in chatcore.OwnInput, list chatcore.ModelList) {
	if chatcore.OwnServiceOf(p.id).Custom && list.Address != p.address.Text {
		// The same host, the path is that of the API.
		p.putText(p.address, list.Address)
		in.Address, p.touched = list.Address, true
		p.listOf = listOf(in)
		p.keep()
	}
	icon, text := fyne.Resource(theme.NewWarningThemedResource(theme.WarningIcon())), ""
	switch list.State {
	case chatcore.ListReceived:
		icon, text = resultIcon(true), locale.T("The service sent a list: 1 model")
		if n := len(list.Models); n != 1 {
			text = locale.Plural("The service sent a list: %d models", n)
		}
	case chatcore.ListKeyRefused:
		icon, text = resultIcon(false), locale.T("The service did not accept the key.")
		if chatcore.CleanKey(in.Key) == "" {
			text = locale.T("This address needs a key.")
		}
	case chatcore.ListNoConnection:
		icon, text = resultIcon(false), locale.Tf("No connection to %s.", in.Name())
	default:
		text = locale.T("The service did not send a list of models. The ones below are already chosen.")
		if chatcore.OwnServiceOf(p.id).Custom {
			text = locale.T("The service did not send a list of models. Type the names by hand")
		}
	}
	p.listLine.Objects = []fyne.CanvasObject{linkLine(icon, text, "")}
	p.listLine.Refresh()
	p.models.list = list.Models
	p.models.draw()
}

// askRemove deletes the key of the service on the screen, connected or not.
func (p *ownPage) askRemove() {
	in, connected := p.input(), p.attached
	title, text := locale.T("Delete the key?"), locale.T(removeKeyOffText)+" "+locale.T(lxBoxStaysText)
	if p.keyless {
		title, text = locale.T("Delete the address?"), locale.T(removeAddressOffText)+" "+locale.T(lxBoxStaysText)
	}
	switch {
	case !connected && p.keyless:
		text = locale.T("The chat does not use this address, the conversation stays.")
	case !connected:
		text = locale.T("The chat does not use this key, the conversation stays.")
	case p.w.chat.View().HasPromo:
		text = locale.T("The chat will go on with the promo code, the conversation stays.")
	}
	p.w.ask(title, text, locale.T("Delete"), true, func() {
		p.busy, p.touched = true, false // leaving must not bring the key back
		p.enable()
		p.w.background(func() bool { return p.w.chat.DeleteOwn(in) }, func(ok bool) {
			p.busy = false
			switch {
			case ok && connected:
				p.enable()
				p.w.open(pageTalk)
			case ok:
				// The address stays on the screen, nothing of it is on the disk.
				p.fill(chatcore.OwnInput{Service: in.Service, Address: in.Address}, false)
			default:
				p.enable()
				p.w.tell(locale.T("No connection to the chat server. The AI chat stays on."))
			}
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

func (l *levelList) set(levels []chatcore.OwnLevel, level chatcore.Level, enabled bool) {
	if l.drawn && l.level == level && l.enabled == enabled {
		return
	}
	l.level, l.enabled, l.drawn = level, enabled, true
	l.content.Objects = nil
	for _, o := range levels {
		models := newColumn(-theme.InnerPadding() * 1.5)
		for _, m := range o.Models {
			models.Add(hint(m))
		}
		var tapped func()
		if this := o.Level; enabled {
			tapped = func() { l.pick(this) }
		}
		figure := container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(28), fynewidget.NewIcon(levelIcons[o.Level])))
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
	list.set(own.Levels, own.Level, true)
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

// ─── the fields ───

// lineEntry — a field that says when the input is over.
type lineEntry struct {
	widget.Entry
	done func()
}

func newLineEntry(done func()) *lineEntry {
	e := &lineEntry{done: done}
	e.OnSubmitted = func(string) { done() }
	e.ExtendBaseWidget(e)
	return e
}

func (e *lineEntry) FocusLost() {
	e.Entry.FocusLost()
	e.done()
}

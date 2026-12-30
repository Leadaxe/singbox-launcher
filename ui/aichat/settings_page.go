package aichat

import (
	"os"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// settingsPage — the gear of the chat: what the assistant does by itself and
// what it asks about.
type settingsPage struct {
	innerPage
	w *chatWindow

	view     chatcore.View
	updating bool // the page is being filled: the checks must not answer

	bypass  *fynewidget.SettingsRow
	logs    *fynewidget.SettingsRow
	config  *fynewidget.SettingsRow
	change  *fynewidget.SettingsRow
	keys    *fynewidget.SettingsRow
	links   *fynewidget.SettingsRow
	api     *fynewidget.SettingsRow
	levels  map[chatcore.Level]*widget.Button
	share   *widget.Button
	id      *widget.Label
	turnOff *widget.Button

	who       *fyne.Container // who answers: the promo code or an own model
	whoKey    string
	link      *linkView
	checkLink *widget.Button
	linkBox   fyne.CanvasObject
	levelBox  fyne.CanvasObject // of the promo code
	ownBox    fyne.CanvasObject // of the own model
	ownLevel  *widget.Button
	off       *fynewidget.SettingsRow
}

func newSettingsPage(w *chatWindow) *settingsPage {
	p := &settingsPage{w: w, levels: map[chatcore.Level]*widget.Button{}}
	row := func(name, note string, set func(*chatcore.Permissions, bool)) *fynewidget.SettingsRow {
		return fynewidget.NewSettingsRow(name, note, fynewidget.NewSwitch(func(on bool) { // l10n-exempt: translated by the caller
			if !p.updating {
				perm := p.view.Permissions
				set(&perm, on)
				p.w.chat.SetPermissions(perm)
			}
		}))
	}
	p.bypass = row(locale.T("Bypass permissions"), "", func(x *chatcore.Permissions, on bool) { x.Bypass = on })
	p.logs = row(locale.T("Read logs"), locale.T("May contain addresses of sites and servers."),
		func(x *chatcore.Permissions, on bool) { x.Logs = on })
	p.config = row(locale.T("Read configs"), locale.T("Servers, rules, subscriptions. Keys, passwords and the secret part of subscription links are cut out; a list of more than 500 servers goes with an open link."),
		func(x *chatcore.Permissions, on bool) { x.Config = on })
	p.change = row(locale.T("Change configuration"), locale.T("Servers, rules, Directions, DNS, settings and VPN restart."),
		func(x *chatcore.Permissions, on bool) { x.Change = on })
	p.keys = row(locale.T("Send keys to new addresses"), locale.T("The key of a server or a subscription, where it is not used yet. Without this the assistant asks every time."),
		func(x *chatcore.Permissions, on bool) { x.Keys = on })
	p.links = row(locale.T("Send links from messages"), locale.T("Without asking. The keys the app already has are always hidden."),
		func(x *chatcore.Permissions, on bool) { x.Links = on })
	p.api = row(locale.T("Use the app API"), locale.T("Checks, information about the computer and the network."),
		func(x *chatcore.Permissions, on bool) { x.API = on })

	levels := container.NewGridWithColumns(3)
	for _, l := range []chatcore.Level{chatcore.LevelLow, chatcore.LevelMedium, chatcore.LevelHigh} {
		level := l
		b := widget.NewButtonWithIcon(levelName(level), levelIcons[level], func() { p.w.chat.SetLevel(level) })
		p.levels[level] = b
		levels.Add(b)
	}

	p.share = widget.NewButtonWithIcon(locale.T("Save"), theme.DocumentSaveIcon(), p.save)
	p.id = widget.NewLabel("")
	p.who = newColumn(0)
	p.checkLink = widget.NewButton(locale.T("Check connection"), func() { p.link.run(nil) })
	p.link = newLinkView(w, func() {
		setEnabled(p.checkLink, !p.link.running)
		p.relayout()
	})
	// An own model is checked on its own page.
	p.linkBox = newColumn(0, container.NewHBox(p.checkLink), p.link.content)
	p.levelBox = fynewidget.NewSettingsBlock(locale.T("Intelligence"), fynewidget.SettingsContent(levels)).
		WithNote(locale.T("Higher is smarter and uses up the limit faster."))
	p.ownLevel = widget.NewButton("", w.pickOwnLevel)
	p.ownBox = fynewidget.NewSettingsBlock("", fynewidget.NewSettingsRow(locale.T("Intelligence"), "", p.ownLevel))
	p.turnOff = widget.NewButton(locale.T("Turn off"), p.askTurnOff)
	p.turnOff.Importance = widget.DangerImportance
	p.off = fynewidget.NewSettingsRow(locale.T("Turn off AI chat"), "", p.turnOff)

	p.innerPage = w.newInnerPage(locale.T("AI chat settings"), newColumn(theme.InnerPadding(),
		newPanel(cardStyle, theme.Padding(), p.who),
		p.linkBox,
		fynewidget.NewSettingsBlock("", p.bypass),
		fynewidget.NewSettingsBlock("", p.logs, p.config, p.change, p.keys, p.links, p.api),
		p.levelBox,
		p.ownBox,
		fynewidget.NewSettingsBlock("",
			fynewidget.NewSettingsRow(locale.T("Save conversation"), locale.T("A text file: the messages and what the assistant did."), p.share),
			fynewidget.NewSettingsRow(locale.T("ID"), locale.T(supportIDText), valueRow(p.id)),
		),
		fynewidget.NewSettingsBlock("", p.off),
	))
	return p
}

// updateWho — who answers. A way that is not set up opens its page.
func (p *settingsPage) updateWho(v chatcore.View) {
	code, own := p.w.chat.AccessCode(), v.Own != nil && v.Own.On
	key := code + "|" + strconv.FormatBool(v.HasPromo) + strconv.FormatBool(own)
	if v.Own != nil {
		key += "|" + v.Own.Name + "|" + string(v.Own.Level)
	}
	if key == p.whoKey {
		return
	}
	p.whoKey = key
	promo := choice(!own, locale.T("Enter promo code"), hint(locale.T("The code comes from the L×Box developer.")), nil,
		func() { p.w.open(pageCode) })
	if v.HasPromo {
		button := fynewidget.NewCopyButton(locale.T("Copy"), func() (string, bool) { return code, true })
		promo = choice(!own, locale.T("Promo code"), hint(code), container.NewCenter(button), func() { p.w.chat.SetOwnOn(false) })
	}
	model := choice(false, locale.T("Connect your own model"), hint(locale.T("Your key of Google or another service, no promo code.")), nil,
		func() { p.w.open(pageOwn) })
	if v.Own != nil {
		edit := widget.NewButtonWithIcon(locale.T("Edit"), theme.DocumentCreateIcon(), func() { p.w.open(pageOwn) })
		model = choice(own, locale.T("Own model"), hint(v.Own.Name+", "+levelName(v.Own.Level)),
			container.NewCenter(edit), func() { p.w.chat.SetOwnOn(true) })
	}
	p.who.Objects = []fyne.CanvasObject{promo, model}
	p.who.Refresh()
}

// valueRow — a value to select or to copy with a button.
func valueRow(value *widget.Label) fyne.CanvasObject {
	value.Selectable = true
	button := fynewidget.NewCopyButton(locale.T("Copy"), func() (string, bool) { return value.Text, value.Text != "" })
	return container.NewHBox(value, button)
}

func (p *settingsPage) update(v chatcore.View) {
	p.view = v
	perm := v.Permissions
	p.updating = true
	p.bypass.Switch.SetChecked(perm.Bypass)
	about := locale.T(bypassOffText)
	if perm.Bypass {
		about = locale.T(bypassOnText)
	}
	p.bypass.SetNote(about)
	for _, o := range []struct {
		row *fynewidget.SettingsRow
		on  bool
	}{{p.logs, perm.Logs}, {p.config, perm.Config}, {p.change, perm.Change}, {p.links, perm.Links}, {p.api, perm.API}} {
		// Bypass turns the others on and locks them.
		o.row.Switch.SetChecked(perm.Bypass || o.on)
		setEnabled(o.row.Switch, !perm.Bypass)
	}
	p.keys.Switch.SetChecked(perm.Keys) // its own: Bypass does not cover it
	p.updating = false

	for level, b := range p.levels {
		importance := widget.MediumImportance
		if level == v.Level {
			importance = widget.HighImportance
		}
		if b.Importance != importance {
			b.Importance = importance
			b.Refresh()
		}
	}
	setEnabled(p.share, hasQuestion(v))
	if p.id.Text != v.SupportID {
		p.id.SetText(v.SupportID)
	}
	p.updateWho(v)
	own := v.Own != nil && v.Own.On
	setVisible(p.linkBox, !own)
	setVisible(p.levelBox, !own)
	setVisible(p.ownBox, own)
	if own {
		if name := levelName(v.Own.Level); p.ownLevel.Text != name {
			p.ownLevel.SetText(name)
			p.ownLevel.SetIcon(ownLevelIcon(v.Own))
		}
	}
	if v.HasPromo {
		p.off.SetNote(locale.T("All conversations are removed from this device, the code can be used again."))
	} else {
		p.off.SetNote(locale.T("All conversations and the saved API keys of all your models are removed from this device."))
	}
	setEnabled(p.turnOff, !v.Applying)
	p.relayout()
}

func setEnabled(o fyne.Disableable, on bool) {
	switch {
	case on && o.Disabled():
		o.Enable()
	case !on && !o.Disabled():
		o.Disable()
	}
}

// hasQuestion — the person or the L×Box team wrote something in this conversation.
func hasQuestion(v chatcore.View) bool {
	for _, e := range v.Entries {
		if e.Kind == chatcore.EntryUser || e.Kind == chatcore.EntryMessage {
			return true
		}
	}
	return false
}

func (p *settingsPage) askTurnOff() {
	text := locale.T(turnOffOwnText)
	if p.view.HasPromo {
		text = locale.T(turnOffText)
	}
	text += " " + locale.T(lxBoxStaysText)
	if p.view.HasOwnKeys {
		text += " " + locale.T("The saved API keys of all your models are removed too.")
	}
	p.w.ask(locale.T("Turn off the AI chat?"), text, locale.T("Turn off"), true, func() {
		p.turnOff.Disable()
		p.w.background(p.w.chat.TurnOff, func(ok bool) {
			p.turnOff.Enable()
			if !ok {
				p.w.tell(locale.T("No connection to the chat server. The AI chat stays on."))
				return
			}
			p.w.open(pageTalk)
		})
	})
}

// save writes the conversation to a text file the person chooses.
func (p *settingsPage) save() {
	now := time.Now()
	text := []byte(p.w.chat.WithoutOwnKey(transcript(p.w.chat.View(), now)))
	name := "ai-chat-" + now.Format("2006-01-02-15-04") + ".txt"
	fynewidget.PickNative(p.w.win, func() (string, bool, error) {
		return platform.PickSaveFile(locale.T("Save conversation"), name)
	}, func(path string, ok bool, err error) {
		switch {
		case err == platform.ErrNativeDialogUnavailable:
			p.saveInApp(text, name)
		case err != nil:
			debuglog.WarnLog("aichat window: save dialog: %v", err)
			dialogs.ShowError(p.w.win, err)
		case ok:
			if !strings.HasSuffix(strings.ToLower(path), ".txt") {
				path += ".txt"
			}
			go func() { p.saved(os.WriteFile(path, text, 0o600)) }()
		}
	})
}

// saveInApp — a dialog of the launcher where the system has none.
func (p *settingsPage) saveInApp(text []byte, name string) {
	d := dialog.NewFileSave(func(f fyne.URIWriteCloser, err error) {
		if err != nil {
			p.saved(err)
			return
		}
		if f == nil {
			return // cancelled
		}
		go func() {
			_, err := f.Write(text)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			p.saved(err)
		}()
	}, p.w.win)
	d.SetFileName(name)
	d.Show()
}

func (p *settingsPage) saved(err error) {
	fyne.Do(func() {
		if p.w.closed {
			return
		}
		if err != nil {
			debuglog.WarnLog("aichat window: save the conversation: %v", err)
			dialogs.ShowError(p.w.win, err)
			return
		}
		p.w.tell(locale.T("The conversation is saved"))
	})
}

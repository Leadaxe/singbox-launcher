package aichat

import (
	"os"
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
	w       *chatWindow
	content fyne.CanvasObject

	view     chatcore.View
	updating bool // the page is being filled: the checks must not answer

	bypass     *widget.Check
	bypassHint *grayText
	logs       *widget.Check
	config     *widget.Check
	change     *widget.Check
	keys       *widget.Check
	api        *widget.Check
	levels     map[chatcore.Level]*widget.Button
	share      *widget.Button
	id, code   *widget.Label
	codeRow    fyne.CanvasObject
	turnOff    *widget.Button
}

func newSettingsPage(w *chatWindow) *settingsPage {
	p := &settingsPage{w: w, bypassHint: hint(""), levels: map[chatcore.Level]*widget.Button{}}
	check := func(text string, set func(*chatcore.Permissions, bool)) *widget.Check {
		return widget.NewCheck(text, func(on bool) { // l10n-exempt: translated by the caller
			if !p.updating {
				perm := p.view.Permissions
				set(&perm, on)
				p.w.chat.SetPermissions(perm)
			}
		})
	}
	p.bypass = check(locale.T("Bypass permissions"), func(x *chatcore.Permissions, on bool) { x.Bypass = on })
	p.logs = check(locale.T("Read logs"), func(x *chatcore.Permissions, on bool) { x.Logs = on })
	p.config = check(locale.T("Read configs"), func(x *chatcore.Permissions, on bool) { x.Config = on })
	p.change = check(locale.T("Change configuration"), func(x *chatcore.Permissions, on bool) { x.Change = on })
	p.keys = check(locale.T("Send keys to new addresses"), func(x *chatcore.Permissions, on bool) { x.Keys = on })
	p.api = check(locale.T("Use the app API"), func(x *chatcore.Permissions, on bool) { x.API = on })

	levels := container.NewGridWithColumns(3)
	for _, l := range []chatcore.Level{chatcore.LevelLow, chatcore.LevelMedium, chatcore.LevelHigh} {
		level := l
		b := widget.NewButtonWithIcon(levelName(level), levelIcons[level], func() { p.w.chat.SetLevel(level) })
		p.levels[level] = b
		levels.Add(b)
	}

	p.share = widget.NewButtonWithIcon(locale.T("Save conversation"), theme.DocumentSaveIcon(), p.save)
	p.id, p.code = widget.NewLabel(""), widget.NewLabel("")
	p.codeRow = newColumn(0, bold(locale.T("Promo code")), valueRow(p.code))
	p.turnOff = widget.NewButton(locale.T("Turn off AI chat"), p.askTurnOff)
	p.turnOff.Importance = widget.DangerImportance

	back := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() { w.openSettings(false) })
	back.Importance = widget.LowImportance
	head := container.NewVBox(
		container.NewBorder(nil, nil, back, nil, bold(locale.T("AI chat settings"))),
		widget.NewSeparator(),
	)
	p.content = container.NewBorder(head, nil, nil, nil, pageScroll(newColumn(theme.Padding(),
		option(p.bypass, p.bypassHint),
		widget.NewSeparator(),
		option(p.logs, hint(locale.T("May contain addresses of sites and servers."))),
		option(p.config, hint(locale.T("Servers, rules, subscriptions. Keys, passwords and the secret part of subscription links are cut out."))),
		option(p.change, hint(locale.T("Servers, rules, Directions, DNS, settings and VPN restart."))),
		option(p.keys, hint(locale.T("The key of a server or a subscription, where it is not used yet."))),
		option(p.api, hint(locale.T("Checks, information about the computer and the network."))),
		widget.NewSeparator(),
		newColumn(0, bold(locale.T("Intelligence")), levels,
			hint(locale.T("Higher is smarter and uses up the limit faster."))),
		widget.NewSeparator(),
		newColumn(0, container.NewHBox(p.share),
			hint(locale.T("A text file: the messages and what the assistant did."))),
		newColumn(0, bold(locale.T("ID")), valueRow(p.id), hint(locale.T(supportIDText))),
		p.codeRow,
		widget.NewSeparator(),
		newColumn(0, container.NewHBox(p.turnOff),
			hint(locale.T("The conversation is removed from this device, the code can be used again."))),
	)))
	return p
}

// option — a switch with what it means under it.
func option(check *widget.Check, about *grayText) fyne.CanvasObject {
	return newColumn(-theme.InnerPadding(), check, about)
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
	p.bypass.SetChecked(perm.Bypass)
	about := locale.T(bypassOffText)
	if perm.Bypass {
		about = locale.T(bypassOnText)
	}
	p.bypassHint.SetText(about)
	for _, o := range []struct {
		check *widget.Check
		on    bool
	}{{p.logs, perm.Logs}, {p.config, perm.Config}, {p.change, perm.Change}, {p.keys, perm.Keys}, {p.api, perm.API}} {
		// Bypass turns the others on and locks them.
		o.check.SetChecked(perm.Bypass || o.on)
		setEnabled(o.check, !perm.Bypass)
	}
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
	p.id.SetText(v.SupportID)
	code := p.w.chat.AccessCode()
	p.code.SetText(code)
	if code == "" {
		p.codeRow.Hide()
	} else {
		p.codeRow.Show()
	}
	setEnabled(p.turnOff, !v.Applying)
}

func setEnabled(o fyne.Disableable, on bool) {
	switch {
	case on && o.Disabled():
		o.Enable()
	case !on && !o.Disabled():
		o.Disable()
	}
}

// hasQuestion — the person wrote something in this conversation.
func hasQuestion(v chatcore.View) bool {
	for _, e := range v.Entries {
		if e.Kind == chatcore.EntryUser {
			return true
		}
	}
	return false
}

func (p *settingsPage) askTurnOff() {
	p.w.ask(locale.T("Turn off the AI chat?"), locale.T(turnOffText), locale.T("Turn off"), true, func() {
		p.turnOff.Disable()
		p.w.background(p.w.chat.TurnOff, func(ok bool) {
			p.turnOff.Enable()
			if !ok {
				p.w.tell(locale.T("No connection to the chat server. The AI chat stays on."))
			}
			p.w.draw()
		})
	})
}

// save writes the conversation to a text file the person chooses.
func (p *settingsPage) save() {
	now := time.Now()
	text := []byte(transcript(p.w.chat.View(), now))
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

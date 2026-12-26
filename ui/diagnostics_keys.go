// File diagnostics_keys.go — страницы «Exact time», «WireGuard keys» и «UUID»
// окна Diagnostics. Часы лаунчер не переводит, ключи нигде не сохраняет.
package ui

import (
	"context"
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/nettools"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

func newTimePage(w *diagWindow) diagPage {
	if w.remote() {
		return diagPage{content: diagPageBody(components.NewWheelThrough(), diagnosticsCaption(
			locale.T("The core of a machine does not tell its clock. The clock of this computer is checked in the Diagnostics window of the Local tab.")))}
	}
	out := newDiagSlot()
	var run *widget.Button
	var stop context.CancelFunc
	began, closed := false, false
	check := func() {
		if stop != nil {
			return
		}
		began = true
		ctx, cancel := context.WithCancel(context.Background())
		stop = cancel
		run.SetText(locale.T("Checking…"))
		run.Disable()
		if len(out.Objects) == 0 {
			out.show(diagVerdict(locale.T("Asking for the exact time…"), widget.MediumImportance))
		}
		go func() {
			defer cancel()
			r := nettools.ClockCheck{}.Run(ctx)
			fyne.Do(func() {
				stop = nil
				if closed {
					return
				}
				run.SetText(locale.T("Check again"))
				run.Enable()
				out.show(clockResult(r)...)
			})
		}()
	}
	run = diagMainButton(locale.T("Check now"), check)
	return diagPage{
		content: diagPageBody(components.NewWheelThrough(), out.Container, diagLeft(run),
			diagnosticsCaption(locale.T("The time is asked from time.cloudflare.com, time.google.com and pool.ntp.org; if they are silent, from the sites of Cloudflare, Google and Yandex."))),
		shown: func() {
			if !began {
				check()
			}
		},
		stop: func() {
			closed = true
			if stop != nil {
				stop()
			}
		},
	}
}

func clockResult(r nettools.Clock) []fyne.CanvasObject {
	if r.Outcome != nettools.OutcomeOK || r.OffsetMs == nil || r.WithinLimit == nil || r.ExactTime == nil {
		return []fyne.CanvasObject{
			diagVerdict(locale.T("The exact time is not known"), widget.DangerImportance),
			diagnosticsCaption(locale.T("No time server answered. Check the network and repeat the check.")),
			diagnosticsCaption(diagErrorLine(r.Error)),
		}
	}
	verdict := diagVerdict(locale.T("The clock is right"), widget.SuccessImportance)
	if !*r.WithinLimit {
		offset := time.Duration(*r.OffsetMs) * time.Millisecond
		text := locale.Tf("The clock is ahead by %s", clockAmountText(offset))
		if offset < 0 {
			text = locale.Tf("The clock is behind by %s", clockAmountText(-offset))
		}
		verdict = diagVerdict(text, widget.DangerImportance)
	}
	source := locale.Tf("From %s", r.Server)
	if r.Source == nettools.ClockHTTPS {
		source = locale.Tf("From the site %s, accurate to a second", r.Server)
	}
	out := []fyne.CanvasObject{verdict}
	if !*r.WithinLimit {
		fix := widget.NewLabel(locale.T("A part of the servers will not connect: Shadowsocks 2022 allows 30 seconds.") + "\n" + clockFixText())
		fix.Wrapping = fyne.TextWrapWord
		out = append(out, fix)
	}
	return append(out, fynewidget.NewSettingsBlock("",
		diagValueRow(locale.T("On the computer"), clockText(r.DeviceTime), r.Zone),
		diagValueRow(locale.T("Exact time"), clockText(*r.ExactTime), source),
		diagValueRow(locale.T("Difference"), clockOffsetText(time.Duration(*r.OffsetMs)*time.Millisecond), ""),
	))
}

func clockFixText() string {
	switch runtime.GOOS {
	case "darwin":
		return locale.T("Open System Settings → General → Date & Time and turn on “Set time and date automatically”.")
	case "windows":
		return locale.T("Open Settings → Time & language → Date & time, turn on “Set time automatically” and press “Sync now”.")
	}
	return locale.T("Turn on time synchronization: timedatectl set-ntp true")
}

func clockText(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format("02.01.2006 15:04:05")
}

// clockOffsetText — «отстают на 42 с».
func clockOffsetText(d time.Duration) string {
	switch {
	case d < time.Second && d > -time.Second:
		return locale.T("under a second")
	case d < 0:
		return locale.Tf("behind by %s", clockAmountText(-d))
	}
	return locale.Tf("ahead by %s", clockAmountText(d))
}

func clockAmountText(d time.Duration) string {
	s := int(d.Seconds() + 0.5)
	text := ""
	switch {
	case s < 60:
		text = locale.Tf("%d s", s)
	case s < 3600:
		text = locale.Tf("%d min %d s", s/60, s%60)
	case s < 48*3600:
		text = locale.Tf("%d h %d min", s/3600, s%3600/60)
	default:
		text = locale.Plural("%d days", s/86400)
	}
	return text
}

// ─── ключи ───

func newKeysPage(*diagWindow) diagPage {
	wheel := components.NewWheelThrough()
	out := newDiagSlot()
	generate := func() {
		keys, err := nettools.NewWireGuardKeys()
		if err != nil {
			debuglog.ErrorLog("diagnostics: new keys: %v", err)
			out.show(diagVerdict(err.Error(), widget.DangerImportance))
			return
		}
		showPair(out, keys, false)
	}
	public := newDiagSlot()
	public.Hide()
	var block *fynewidget.SettingsBlock
	showPublic := func(rows ...fyne.CanvasObject) {
		public.show(rows...)
		public.Hidden = len(rows) == 0
		block.Refresh()
	}
	errL := diagErrorLabel()
	own := widget.NewPasswordEntry()
	own.OnChanged = func(text string) {
		if strings.TrimSpace(text) == "" {
			setDiagError(errL, "")
			showPublic()
			return
		}
		key, err := nettools.WireGuardPublicKey(text)
		if err != nil {
			setDiagError(errL, locale.T("A private key is 32 bytes in base64, 44 characters."))
			showPublic()
			return
		}
		setDiagError(errL, "")
		showPublic(diagCopyRow(locale.T("Public key"), key))
	}
	block = fynewidget.NewSettingsBlock(locale.T("Public key from a private one"), diagField(wheel, locale.T("Private key"), own), public.Container)
	page := diagPageBody(wheel,
		out.Container,
		diagLeft(diagMainButton(locale.T("New pair"), generate)),
		diagnosticsCaption(locale.T("This computer makes the keys and saves them nowhere: copy them before you close the window.")),
		block, errL,
	)
	return diagPage{content: page, shown: func() {
		if len(out.Objects) == 0 {
			generate()
		}
	}}
}

// showPair — приватный ключ скрыт, пока его не попросят показать: окно видно и
// другим.
func showPair(out diagSlot, keys nettools.Keys, open bool) {
	text, value := locale.T("Show"), widget.NewLabel(strings.Repeat("•", len(keys.PrivateKey)))
	if open {
		text, value = locale.T("Hide"), monoLabel(keys.PrivateKey)
	}
	row := fynewidget.NewSettingsRow(locale.T("Private key"), "", container.NewHBox(
		widget.NewButton(text, func() { showPair(out, keys, !open) }),
		NewCopyButton("Copy", func() (string, bool) { return keys.PrivateKey, true })))
	row.SetWide(value)
	out.show(fynewidget.NewSettingsBlock("", row, diagCopyRow(locale.T("Public key"), keys.PublicKey)))
}

func newUUIDPage(*diagWindow) diagPage {
	out := newDiagSlot()
	generate := func() {
		id, err := nettools.NewUUID()
		if err != nil {
			debuglog.ErrorLog("diagnostics: new UUID: %v", err)
			out.show(diagVerdict(err.Error(), widget.DangerImportance))
			return
		}
		out.show(fynewidget.NewSettingsBlock("", diagCopyRow("UUID", id.UUID))) // l10n-exempt: a name
	}
	button := diagMainButton(locale.T("New UUID"), generate)

	return diagPage{
		content: diagPageBody(components.NewWheelThrough(), out.Container, diagLeft(button),
			diagnosticsCaption(locale.T("It serves as the key of a VLESS, VMess or TUIC server. It is saved nowhere."))),
		shown: func() {
			if len(out.Objects) == 0 {
				generate()
			}
		},
	}
}

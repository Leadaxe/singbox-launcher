// File servers_node_openconnect_tab.go — вкладка Network окна узла
// OpenConnect (SPEC 194 §3, LxBox 764): состояние подключения к шлюзу.
//
// Данные — кеш стрима SubscribeOpenConnectStatus, поднятого для входа
// (SPEC 167 §2.5): своего ядра в daemon-режиме или выбранной машины.
// Перечитывается раз в секунду, перерисовка — только при смене
// показываемого. Шлюз, адреса и DNS в журнал не пишутся.
package ui

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/certpin"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// openConnectNetworkView — что вкладка показывает (таблица §3).
type openConnectNetworkView int

const (
	ocViewVPNOff openConnectNetworkView = iota
	ocViewWaiting
	ocViewNotRunning
	ocViewStatus
)

// openConnectCoreRunning — работает ли ядро цели. Remote — живость стрима
// машины (как TailscaleCoreRunning).
func openConnectCoreRunning(ac *core.AppController, t core.CoreTarget) bool {
	if t.Scope == services.ScopeRemote {
		return ac.OpenConnectLive(t)
	}
	return ac.RunningState != nil && ac.RunningState.IsRunning()
}

func openConnectNetworkTab(ac *core.AppController, win fyne.Window, tag string, scope services.ProxyScope) fyne.CanvasObject {
	box, root := fynewidget.NewSections()
	target, bound := nodeWindowTarget(scope)
	var last string
	// fix — блок ошибки сертификата (SPEC 196); трогается только в UI-потоке.
	var fix *ocCertFix
	refresh := func() {
		view := ocViewVPNOff
		var st services.OpenConnectStatus
		if bound && openConnectCoreRunning(ac, target) {
			var ok bool
			st, ok = ac.OpenConnectStatus(target, tag)
			switch {
			case ok:
				view = ocViewStatus
			case ac.OpenConnectLive(target):
				view = ocViewNotRunning
			default:
				view = ocViewWaiting
			}
		}
		rows := openConnectNetworkRows(st, time.Now())
		certErr := ""
		if view == ocViewStatus && openConnectCertError(st) {
			certErr = st.Error
		}
		key := fmt.Sprint(view, st.State, st.PendingChallengeID(), rows, certErr)
		if key == last {
			return
		}
		last = key
		fyne.Do(func() {
			switch {
			case certErr == "":
				fix = nil
			case fix == nil || fix.errText != certErr:
				fix = newOCCertFix(ac, win, target, scope, tag, certErr)
			}
			fynewidget.ClearBox(box)
			buildOpenConnectNetwork(ac, scope, box, tag, view, st, rows)
			if fix != nil {
				box.Add(fix.content)
			}
			box.Refresh()
		})
	}
	go func() {
		refresh()
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for range t.C {
			if !windowOpen(win) {
				return
			}
			refresh()
		}
	}()
	return withScrollGutter(root)
}

// ocRow — строка вкладки: подпись и значение.
type ocRow struct{ key, value string }

// openConnectNetworkRows — строки по статусу (§3): State всегда, остальное
// только при connected; пустое значение — строки нет.
func openConnectNetworkRows(st services.OpenConnectStatus, now time.Time) []ocRow {
	var rows []ocRow
	add := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			rows = append(rows, ocRow{k, v})
		}
	}
	pending := st.PendingChallengeID() != ""
	switch {
	case st.State == services.OpenConnectStateAuthPending || pending:
		add(locale.T("State"), locale.T("Waiting for sign-in"))
		add("", st.StateText)
		return rows
	case st.State == services.OpenConnectStateConnecting:
		add(locale.T("State"), locale.T("Connecting…"))
		return rows
	case st.State == services.OpenConnectStateError:
		add(locale.T("State"), locale.T("Error"))
		if openConnectCertError(st) {
			// Причину и исходный текст несёт блок ошибки сертификата.
			return rows
		}
		msg := st.Error
		if strings.TrimSpace(msg) == "" {
			msg = st.StateText
		}
		add(locale.T("Error"), msg)
		return rows
	case st.State != services.OpenConnectStateConnected:
		word := st.StateText
		if strings.TrimSpace(word) == "" {
			word = st.State
		}
		add(locale.T("State"), word)
		return rows
	}
	state := locale.T("Connected")
	tn := st.Tunnel
	if tn != nil && tn.ConnectedSince > 0 {
		state = locale.Tf("Connected · since %s", openConnectSince(time.Unix(tn.ConnectedSince, 0), now))
	}
	add(locale.T("State"), state)
	if tn == nil {
		return rows
	}
	gw := tn.Server
	if tn.Flavor != "" {
		if gw != "" {
			gw += " · "
		}
		gw += tn.Flavor
	}
	add(locale.T("Gateway"), gw)
	add(locale.T("Transport"), tn.Transport)
	var addrs []string
	for _, a := range tn.IPv4 {
		addrs = append(addrs, strings.TrimSuffix(a, "/32"))
	}
	for _, a := range tn.IPv6 {
		addrs = append(addrs, strings.TrimSuffix(a, "/128"))
	}
	add(locale.T("Address"), strings.Join(addrs, " · "))
	add(locale.T("DNS"), strings.Join(tn.DNS, ", "))
	if tn.MTU > 0 {
		add(locale.T("MTU"), fmt.Sprint(tn.MTU))
	}
	return rows
}

// openConnectCertError — ошибка узла — ошибка сертификата (SPEC 196 §1).
func openConnectCertError(st services.OpenConnectStatus) bool {
	return st.State == services.OpenConnectStateError && certpin.ClassifyText(st.Error) != certpin.ClassNone
}

// openConnectSince — время подключения: тот же день — часы, иначе дата.
func openConnectSince(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

func buildOpenConnectNetwork(ac *core.AppController, scope services.ProxyScope, box *fyne.Container, tag string,
	view openConnectNetworkView, st services.OpenConnectStatus, rows []ocRow) {
	note := func(text string) {
		l := fynewidget.NewLabel(text)
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.LowImportance
		box.Add(l)
	}
	switch view {
	case ocViewVPNOff:
		note(locale.T("Start VPN to see the network."))
		return
	case ocViewWaiting:
		box.Add(widget.NewProgressBarInfinite())
		return
	case ocViewNotRunning:
		note(locale.T("The node is not in the running config."))
		return
	}
	for _, r := range rows {
		if r.key == "" {
			note(r.value)
			continue
		}
		value := r.value
		row, _ := infoRowLabel(r.key, value)
		box.Add(container.NewBorder(nil, nil, nil, NewCopyButton("Copy", func() (string, bool) { return value, true }), row))
	}
	if st.PendingChallengeID() != "" {
		b := widget.NewButton(locale.T("Sign in"), func() {
			ShowOpenConnectChallengeFor(ac, scope, tag)
			// Диалог входа живёт на главном окне — поднять его над окном Info.
			if ac.UIService != nil && ac.UIService.MainWindow != nil {
				ac.UIService.MainWindow.Show()
				ac.UIService.MainWindow.RequestFocus()
			}
		})
		b.Importance = widget.HighImportance
		box.Add(container.NewHBox(b))
	}
}

// File servers_node_info_masque.go — раздел «Tunnel» окна Info у узла WARP MASQUE:
// открыт ли туннель, по какой версии HTTP и через какой jump-сервер (SPEC 203/204 ядра).
//
// Есть только там, где ядро отдаёт статус: служба и удалённая машина с ядром
// 1.15.0-lx.1-rc.10 и новее. Прочим ядрам и без службы раздела нет.
package ui

import (
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// masqueStateText — слова состояния и значок. Неизвестное — как есть. jump — имя
// jump-сервера.
func masqueStateText(st services.MasqueStatus, jump string) (text string, icon fyne.Resource) {
	switch st.State {
	case services.MasqueStateUp:
		text = locale.T("connected")
		switch st.Transport {
		case "h3":
			text += " · HTTP/3"
		case "h2":
			text += " · HTTP/2"
		case "h1":
			text += " · HTTP/1.1"
		}
		return text, icons.DotOK
	case services.MasqueStateConnecting:
		switch st.Opening.Stage {
		case services.MasqueStageUDP:
			return locale.Tf("Opening over UDP through %s…", jump), icons.DotWarning
		case services.MasqueStageTunnel:
			return locale.T("Opening through a temporary HTTP/2 tunnel…"), icons.DotWarning
		case services.MasqueStageMoving:
			return locale.T("Moving to the direct line…"), icons.DotWarning
		}
		return locale.T("connecting…"), icons.DotWarning
	case services.MasqueStateDown:
		return locale.T("not connected, trying again"), icons.DotWarning
	case services.MasqueStateAsleep:
		return locale.T("asleep, wakes up on use"), icons.DotOff
	}
	return st.State, icons.DotOff
}

// masqueOpenedText — каким путём открыт туннель; "" — ядро этого не говорит.
func masqueOpenedText(o services.MasqueOpening, jump string) string {
	switch {
	case o.Tunnel == services.MasquePathOK:
		text := locale.Tf("Opened through %s over HTTP/2", jump)
		if o.UDP == services.MasquePathFailed {
			text += ". " + locale.Tf("UDP through %s did not work.", jump)
		}
		return text
	case o.UDP == services.MasquePathOK:
		return locale.Tf("Opened through %s over UDP", jump)
	}
	return ""
}

// masqueFailureText — почему туннель не открылся и что делать; withError — к тексту
// прикладывается ошибка ядра. Незнакомый код — "": показывается одна ошибка.
func masqueFailureText(code, jump string) (text string, withError bool) {
	switch code {
	case services.MasqueFailureHelper:
		return locale.Tf("Could not connect through %s. Check that this server works.", jump), true
	case services.MasqueFailureNoUDP:
		return locale.Tf("%s carries no UDP, and the mode is UDP only. Set the mode to Auto or choose another jump server.", jump), false
	case services.MasqueFailureServerNoHTTP2:
		return locale.T("This WARP address opens only through a jump server with UDP. Choose another WARP address or another jump server."), false
	case services.MasqueFailureServerNoHTTP3:
		return locale.T("This WARP address does not accept HTTP/3. Choose another WARP address."), false
	case services.MasqueFailureHandshake:
		return locale.Tf("WARP was reached through %s but did not open the tunnel.", jump), true
	case services.MasqueFailureDirectLine:
		return locale.Tf("Opened through %s, but your network does not pass UDP to WARP directly.", jump), false
	}
	return "", true
}

// masqueErrorText — прошлая ошибка для человека.
func masqueErrorText(st services.MasqueStatus, jump string) string {
	text, withError := masqueFailureText(st.Opening.Failure, jump)
	switch {
	case text == "":
		return st.LastError
	case withError && st.LastError != "":
		return text + "\n" + st.LastError
	}
	return text
}

// masqueJump — имя jump-сервера: его называет открытый туннель, иначе — конфиг узла.
func masqueJump(st services.MasqueStatus, configured string) string {
	switch {
	case st.HandshakeDetour != "":
		return st.HandshakeDetour
	case configured != "":
		return configured
	}
	return locale.T("the jump server")
}

// masqueMemory помнит код последнего отказа: пока идёт следующее открытие, ядро отдаёт
// только его ошибку, и текст под ней менялся бы при каждой попытке.
type masqueMemory struct {
	at      time.Time
	text    string
	failure string
}

func (m *masqueMemory) fill(st services.MasqueStatus) services.MasqueStatus {
	if st.Opening.Failure != "" {
		m.at, m.text, m.failure = st.LastErrorAt, st.LastError, st.Opening.Failure
	} else if st.State != services.MasqueStateUp && m.failure != "" && st.LastError == m.text && st.LastErrorAt.Equal(m.at) {
		st.Opening.Failure = m.failure
	}
	return st
}

// masqueRefresh — через сколько спросить снова: открытие через jump-сервер идёт по шагам
// в несколько секунд.
func masqueRefresh(st services.MasqueStatus, configured string) time.Duration {
	if st.State == services.MasqueStateConnecting && configured != "" {
		return time.Second
	}
	return endpointRefreshSteps * time.Second
}

// masqueRow — строка раздела; Error — красным.
type masqueRow struct {
	Key, Value string
	Error      bool
}

// masqueRows — что показать под состоянием. Прошлая ошибка открытого туннеля не
// показывается: она осталась от прежней попытки.
func masqueRows(st services.MasqueStatus, jump string, now time.Time) []masqueRow {
	ago := func(at time.Time, text string) string {
		if at.IsZero() {
			return text
		}
		d := now.Sub(at)
		if d < 0 {
			d = 0
		}
		return locale.Tf("%s ago", humanAge(d)) + ": " + text
	}
	up := st.State == services.MasqueStateUp
	var rows []masqueRow
	if up && !st.ConnectedSince.IsZero() {
		format := "15:04"
		if y, m, d := st.ConnectedSince.Date(); y != now.Year() || m != now.Month() || d != now.Day() {
			format = "2006-01-02 15:04"
		}
		rows = append(rows, masqueRow{Key: locale.T("Connected at"), Value: st.ConnectedSince.Format(format)})
	}
	if up && st.HandshakeDetour != "" {
		if text := masqueOpenedText(st.Opening, jump); text != "" {
			rows = append(rows, masqueRow{Key: "Handshake detour", Value: text}) // l10n-exempt: name of the setting
		} else {
			rows = append(rows, masqueRow{Key: locale.T("Opened through"), Value: st.HandshakeDetour})
		}
	}
	if text := masqueErrorText(st, jump); !up && text != "" {
		rows = append(rows, masqueRow{Key: locale.T("Last error"), Value: ago(st.LastErrorAt, text), Error: st.State == services.MasqueStateDown})
	}
	if st.HTTP3Error != "" && (!up || st.Transport != "h3") {
		rows = append(rows, masqueRow{Key: "HTTP/3", Value: ago(st.HTTP3ErrorAt, st.HTTP3Error)})
	}
	return rows
}

// addMasqueSection добавляет раздел, если ядро окна отдаёт статус этого тега. jump —
// jump-сервер узла в конфиге, "" — его нет.
func addMasqueSection(ac *core.AppController, target core.CoreTarget, body *fyne.Container, win fyne.Window, tag, jump string) {
	read := func() (services.MasqueStatus, bool) {
		tr, ok := proxyTransportFor(ac, target)
		if !ok {
			return services.MasqueStatus{}, false
		}
		src, ok := tr.(services.MasqueSource)
		if !ok {
			return services.MasqueStatus{}, false
		}
		st, ok, err := src.MasqueStatus(tag)
		if err != nil {
			debuglog.DebugLog("node info: tunnel state of %s: %v", tag, err)
			return services.MasqueStatus{}, false
		}
		return st, ok
	}
	box := container.NewVBox()
	body.Add(widget.NewSeparator())
	body.Add(box)
	go func() {
		st, ok := read()
		if !ok {
			return
		}
		fyne.Do(func() { buildMasqueSection(read, box, win, st, jump) })
	}()
}

func buildMasqueSection(read func() (services.MasqueStatus, bool), box *fyne.Container, win fyne.Window, initial services.MasqueStatus, configured string) {
	mark, state := fynewidget.NewIcon(nil), widget.NewLabel("")
	state.Wrapping = fyne.TextWrapWord
	rows := container.NewVBox()
	shown := ""
	var memory masqueMemory
	apply := func(st services.MasqueStatus) {
		st = memory.fill(st)
		jump := masqueJump(st, configured)
		text, icon := masqueStateText(st, jump)
		mark.SetResource(icon)
		state.SetText(text)
		list := masqueRows(st, jump, time.Now())
		var sum strings.Builder
		for _, r := range list {
			sum.WriteString(r.Key + "\x00" + r.Value + "\x00")
		}
		if sum.String() == shown {
			return // выделенный мышью текст не сбрасывать
		}
		shown = sum.String()
		rows.Objects = nil
		for _, r := range list {
			obj, value := infoRowLabel(r.Key, r.Value)
			value.Truncation = fyne.TextTruncateOff
			value.Wrapping = fyne.TextWrapWord
			if r.Error {
				value.Importance = widget.DangerImportance
			}
			rows.Add(obj)
		}
		rows.Refresh()
	}
	box.Add(container.NewBorder(nil, nil, container.NewHBox(sectionHeader(locale.T("Tunnel")), mark), nil, state))
	box.Add(rows)
	apply(initial)
	box.Refresh()

	stop := make(chan struct{})
	win.SetOnClosed(func() { close(stop) })
	go func() {
		timer := time.NewTimer(masqueRefresh(initial, configured))
		defer timer.Stop()
		for {
			select {
			case <-stop:
				return
			case <-timer.C:
			}
			st, ok := read()
			timer.Reset(masqueRefresh(st, configured))
			if !ok {
				continue
			}
			fyne.Do(func() {
				select {
				case <-stop:
				default:
					apply(st)
				}
			})
		}
	}()
}

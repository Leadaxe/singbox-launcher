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
	"singbox-launcher/internal/locale"
)

// masqueStateText — слова состояния и отметка. Неизвестное — как есть.
func masqueStateText(st services.MasqueStatus) (text, mark string, imp widget.Importance) {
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
		return text, "●", widget.SuccessImportance
	case services.MasqueStateConnecting:
		return locale.T("connecting…"), "●", widget.WarningImportance
	case services.MasqueStateDown:
		return locale.T("not connected, trying again"), "●", widget.WarningImportance
	case services.MasqueStateAsleep:
		return locale.T("asleep, wakes up on use"), "○", widget.LowImportance
	}
	return st.State, "○", widget.LowImportance
}

// masqueRow — строка раздела; Error — красным.
type masqueRow struct {
	Key, Value string
	Error      bool
}

// masqueRows — что показать под состоянием. Прошлая ошибка открытого туннеля не
// показывается: она осталась от прежней попытки.
func masqueRows(st services.MasqueStatus, now time.Time) []masqueRow {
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
		rows = append(rows, masqueRow{Key: locale.T("Opened through"), Value: st.HandshakeDetour})
	}
	if !up && st.LastError != "" {
		rows = append(rows, masqueRow{Key: locale.T("Last error"), Value: ago(st.LastErrorAt, st.LastError), Error: st.State == services.MasqueStateDown})
	}
	if st.HTTP3Error != "" && (!up || st.Transport != "h3") {
		rows = append(rows, masqueRow{Key: "HTTP/3", Value: ago(st.HTTP3ErrorAt, st.HTTP3Error)})
	}
	return rows
}

// addMasqueSection добавляет раздел, если ядро окна отдаёт статус этого тега.
func addMasqueSection(ac *core.AppController, target core.CoreTarget, body *fyne.Container, win fyne.Window, tag string) {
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
	body.Add(box)
	go func() {
		st, ok := read()
		if !ok {
			return
		}
		fyne.Do(func() { buildMasqueSection(read, box, win, st) })
	}()
}

func buildMasqueSection(read func() (services.MasqueStatus, bool), box *fyne.Container, win fyne.Window, initial services.MasqueStatus) {
	mark, state := widget.NewLabel(""), widget.NewLabel("")
	state.Truncation = fyne.TextTruncateEllipsis
	rows := container.NewVBox()
	shown := ""
	apply := func(st services.MasqueStatus) {
		text, sign, imp := masqueStateText(st)
		mark.Importance = imp
		mark.SetText(sign)
		state.SetText(text)
		list := masqueRows(st, time.Now())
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
	box.Add(widget.NewSeparator())
	box.Add(container.NewBorder(nil, nil, container.NewHBox(sectionHeader(locale.T("Tunnel")), mark), nil, state))
	box.Add(rows)
	apply(initial)
	box.Refresh()

	stop := make(chan struct{})
	win.SetOnClosed(func() { close(stop) })
	go func() {
		ticker := time.NewTicker(endpointRefreshSteps * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			st, ok := read()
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

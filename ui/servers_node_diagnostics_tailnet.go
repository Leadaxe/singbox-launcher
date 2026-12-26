// File servers_node_diagnostics_tailnet.go — секция Tailnet вкладки
// Diagnostics узла Tailscale (SPEC 158): путь каждого пира (direct / peer
// relay / DERP), возраст хендшейка и предупреждения ядра.
//
// Данные — запросный GetTailscaleStatus (SPEC 115 ядра), а не кеш потока:
// смена пути событием IPN-шины не является, и в потоке путь живёт только до
// следующего события. Опрос раз в tailnetPollInterval, пока окно открыто
// (windowOpen, как таймер вкладки Network); со старым ядром — одна строка и
// опрос останавливается. Имена устройств и адреса в журнал не пишутся.
package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// tailnetPollInterval — ориентир CONSUMERS ядра: 2–5 с, в фоне не опрашивать.
const tailnetPollInterval = 3 * time.Second

// addTailnetSection добавляет секцию и запускает опрос ядра окна (target).
func addTailnetSection(ac *core.AppController, target core.CoreTarget, body *fyne.Container, win fyne.Window, tag string) {
	if ac == nil || body == nil || !ac.TailscaleControlAvailable(target) {
		return
	}
	box := container.NewVBox(widget.NewProgressBarInfinite())
	body.Add(widget.NewSeparator())
	body.Add(diagnosticsHeader(locale.T("Tailnet"), locale.Tf("live status, refreshed every %d s", int(tailnetPollInterval.Seconds()))))
	body.Add(box)

	go func() {
		last := ""
		t := time.NewTicker(tailnetPollInterval)
		defer t.Stop()
		for {
			st, ok, err := ac.TailscaleStatusNow(target, tag)
			unsupported := errors.Is(err, services.ErrTailscalePathUnsupported)
			if err != nil && !unsupported {
				debuglog.WarnLog("node diagnostics: tailnet status %s: %v", tag, err)
			}
			lines := tailnetLines(st, ok, err, time.Now())
			if key := strings.Join(lines, "\n"); key != last {
				last = key
				fyne.Do(func() {
					fynewidget.ClearBox(box)
					buildTailnetSection(box, st, ok, err, time.Now())
					box.Refresh()
				})
			}
			if unsupported {
				return
			}
			<-t.C
			if !windowOpen(win) {
				return
			}
		}
	}()
}

// tailnetLines — содержимое секции строками: ключ перерисовки, чтобы не
// пересобирать виджеты на каждый тик без изменений.
func tailnetLines(st services.TailscaleStatus, ok bool, err error, now time.Time) []string {
	if err != nil {
		return []string{"err:" + err.Error()}
	}
	if !ok {
		return []string{"not-running"}
	}
	lines := append([]string(nil), st.Health...)
	if tr := st.Transport; tr != nil {
		lines = append(lines, fmt.Sprintf("transport:%s:%s:%s:%s:%t:%s", tr.ConfiguredMode, tr.AppliedMode, tr.ProfileID, tr.ProfileFingerprint, tr.Applied, tr.LastError))
	}
	if st.ExitNode != nil {
		lines = append(lines, "exit:"+tailnetPeerDetails(*st.ExitNode, now)+st.ExitNode.HostName)
	} else {
		lines = append(lines, "exit:none")
	}
	for _, p := range tailnetPeersWithPath(st) {
		lines = append(lines, p.StableID+":"+tailnetPeerDetails(p, now))
	}
	return lines
}

// tailnetPeersWithPath — устройства, к которым путь выбран, в порядке
// вкладки Network; выход в список не входит — у него своя строка выше.
func tailnetPeersWithPath(st services.TailscaleStatus) []services.TailscalePeer {
	var all []services.TailscalePeer
	for _, g := range st.UserGroups {
		all = append(all, g.Peers...)
	}
	var out []services.TailscalePeer
	for _, p := range services.SortDevices(all) {
		if p.Path == services.TailscalePathNone {
			continue
		}
		if st.ExitNode != nil && p.StableID != "" && p.StableID == st.ExitNode.StableID {
			continue
		}
		out = append(out, p)
	}
	return out
}

// tailnetPeerDetails — «direct 1.2.3.4:41641 · handshake 36s ago»; знак
// пути — SVG перед строкой (tailscalePeerLines).
func tailnetPeerDetails(p services.TailscalePeer, now time.Time) string {
	parts := make([]string, 0, 2)
	if path := tailscalePathWords(p); path != "" {
		parts = append(parts, path)
	}
	if p.LastHandshake.IsZero() {
		parts = append(parts, locale.T("no handshake"))
	} else {
		parts = append(parts, locale.Tf("handshake %s ago", humanAge(now.Sub(p.LastHandshake))))
	}
	return strings.Join(parts, " · ")
}

// buildTailnetSection — тело секции по ответу ядра.
func buildTailnetSection(box *fyne.Container, st services.TailscaleStatus, ok bool, err error, now time.Time) {
	note := func(text string, imp widget.Importance) {
		l := fynewidget.NewLabel(text)
		l.Wrapping = fyne.TextWrapWord
		l.Importance = imp
		box.Add(l)
	}
	switch {
	case errors.Is(err, services.ErrTailscalePathUnsupported):
		note(locale.T("This core does not report peer paths (needs sing-box-lx 1.14.2-lx.12)."), widget.LowImportance)
		return
	case err != nil:
		l := newChainErrLabel()
		l.SetText(err.Error())
		l.Show()
		box.Add(l)
		return
	case !ok:
		note(locale.T("The node is not running in the core."), widget.LowImportance)
		return
	}

	if tr := st.Transport; tr != nil {
		note(locale.Tf("Peer transport: configured %s, applied %s", tr.ConfiguredMode, tr.AppliedMode), widget.MediumImportance)
		if tr.ProfileID != "" {
			note(locale.Tf("AWG profile: %s", tr.ProfileID), widget.LowImportance)
		}
		if tr.ProfileFingerprint != "" {
			note(locale.Tf("Profile fingerprint: %s", tr.ProfileFingerprint), widget.LowImportance)
		}
		if tr.LastError != "" {
			note(tr.LastError, widget.WarningImportance)
		}
		note(locale.T("Transport configuration does not prove peer reachability."), widget.LowImportance)
	}
	for _, h := range st.Health {
		note(h, widget.WarningImportance)
	}

	// Exit node: через какой выход идёт трафик и как к нему идёт путь.
	if st.ExitNode != nil {
		box.Add(container.NewBorder(nil, nil, infoKeyCell(locale.T("Exit node")), nil, tailnetPeerRow(*st.ExitNode, now)))
	} else {
		box.Add(infoRow(locale.T("Exit node"), locale.T("None")))
	}

	// Устройства с выбранным путём; без трафика — только счётчик: у них
	// пути нет по определению, и список из «пусто» ничего не скажет.
	peers := tailnetPeersWithPath(st)
	_, total := st.PeersOnline()
	if len(peers) > 0 {
		box.Add(container.NewBorder(nil, nil, infoKeyCell(locale.T("Devices")), nil, tailnetPeerRow(peers[0], now)))
		for _, p := range peers[1:] {
			box.Add(container.NewBorder(nil, nil, infoKeyCell(""), nil, tailnetPeerRow(p, now)))
		}
	}
	if st.ExitNode != nil {
		total--
	}
	if rest := total - len(peers); rest > 0 {
		box.Add(container.NewBorder(nil, nil, infoKeyCell(""), nil, diagnosticsCaption(locale.Tf("%d devices without traffic", rest))))
	}
}

// tailnetPeerRow — устройство той же строкой, что на вкладке Network
// (tailscalePeerLines), без меню и без раскрытия адресов:
//
//	● GL-MT2500                    100.104.79.7
//	  linux         fd7a:115c:a1e0::9f01:4f07
//	  ☁ relay ams · handshake 2m ago
func tailnetPeerRow(p services.TailscalePeer, now time.Time) fyne.CanvasObject {
	return tailscalePeerLines(p, tailnetPeerDetails(p, now), false, nil)
}

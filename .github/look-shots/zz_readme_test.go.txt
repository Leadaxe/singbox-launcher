package ui

import (
	"fmt"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/services"
	tprof "singbox-launcher/internal/traffic"
	"singbox-launcher/ui/configurator"
)

// zzReadme — the windows of the pictures of README, twice as large.
func zzReadme(t *testing.T, app fyne.App, a *App, ac *core.AppController, w fyne.Window) {
	size := fyne.NewSize(860, 700)
	big := func(x fyne.Window) { x.Canvas().(test.WindowlessCanvas).SetScale(2) }
	big(w)
	w.Resize(size)
	ac.StateService.SetAutoPingAfterConnectEnabled(false)
	proxies := []api.ProxyInfo{
		{Name: "auto-proxy-out", ClashType: "URLTest", Delay: 48}, {Name: "🇳🇱 Netherlands", ClashType: "VLESS", Delay: 48},
		{Name: "🇩🇪 Germany", ClashType: "Trojan", Delay: 56}, {Name: "🇫🇮 Finland", ClashType: "Trojan", Delay: 71},
		{Name: "🇸🇪 Sweden", ClashType: "VLESS", Delay: 74}, {Name: "🇬🇧 London", ClashType: "VLESS", Delay: 92},
		{Name: "🇫🇷 Paris", ClashType: "Shadowsocks", Delay: 63}, {Name: "🇺🇸 New York", ClashType: "Trojan", Delay: 168},
		{Name: "🇯🇵 Tokyo", ClashType: "VLESS", Delay: 284}, {Name: "Home", ClashType: "VLESS", Delay: 31},
	}
	ac.RunningState.Set(true)
	test.Pump(700 * time.Millisecond)
	ac.APIService.SetProxiesListIn(services.ScopeLocal, proxies)
	ac.APIService.SetActiveProxyNameIn(services.ScopeLocal, "🇳🇱 Netherlands")
	for i := noticeTopic(0); i < noticeTopics; i++ {
		a.dashboard.board.Set(i)
	}
	a.dashboard.startedAt = time.Now().Add(-134 * time.Minute)
	a.localPanel.refreshChangedRows()
	a.dashboard.updateSummary()
	for i := range a.tabs.Items {
		if i == 4 {
			continue
		}
		a.tabs.SelectIndex(i)
		test.Pump(400 * time.Millisecond)
		zzShot(t, w, fmt.Sprintf("readme-main-%d", i))
	}
	before := map[fyne.Window]bool{}
	for _, x := range app.Driver().AllWindows() {
		before[x] = true
	}
	configurator.ShowConfigWizard(w)
	zzProfiler(ac)
	test.Pump(1 * time.Second)
	for i, e := range []tprof.TrafficEvent{
		{Kind: tprof.EventDNSResolve, Domain: "mail.example.com", IP: "203.0.113.10", ProcessName: "Mail"},
		{Kind: tprof.EventTCPOpen, Domain: "mail.example.com", IP: "203.0.113.10", Port: 993, ProcessName: "Mail", OutboundChain: []string{"direct-out"}, Rule: "Work"},
		{Kind: tprof.EventDNSResolve, Domain: "video.example.net", IP: "198.51.100.24", ProcessName: "Browser"},
		{Kind: tprof.EventUDPOpen, Domain: "video.example.net", IP: "198.51.100.24", Port: 443, ProcessName: "Browser", OutboundChain: []string{"🇩🇪 Germany", "video-out"}, Rule: "Video", UpBytes: 48210, DownBytes: 7340032},
		{Kind: tprof.EventDNSFail, Domain: "old.example.org", ProcessName: "Browser"},
		{Kind: tprof.EventTCPClose, Domain: "chat.example.com", IP: "192.0.2.61", Port: 443, ProcessName: "Messenger", OutboundChain: []string{"🇳🇱 Netherlands", "proxy-out"}, Rule: "Messengers", UpBytes: 18432, DownBytes: 262144, Duration: 74 * time.Second},
		{Kind: tprof.EventTCPOpen, Domain: "git.example.dev", IP: "192.0.2.77", Port: 443, ProcessName: "git", OutboundChain: []string{"🇳🇱 Netherlands", "proxy-out"}, Rule: "Work", UpBytes: 2048, DownBytes: 91750},
		{Kind: tprof.EventUDPClose, Domain: "time.example.com", IP: "192.0.2.5", Port: 123, ProcessName: "timed", OutboundChain: []string{"direct-out"}, UpBytes: 48, DownBytes: 48, Duration: time.Second},
	} {
		e.TS, e.Confidence, e.ProcessPath = time.Now().Add(time.Duration(i-9)*time.Second), tprof.ConfVerified, "/usr/bin/"+e.ProcessName
		e.Network = "tcp"
		if e.Kind == tprof.EventUDPOpen || e.Kind == tprof.EventUDPClose {
			e.Network = "udp"
		}
		tprof.GetInstance().PushEvent(e)
	}
	test.Pump(3 * time.Second)
	for _, x := range app.Driver().AllWindows() {
		if before[x] || zzTabs(x.Content()) == nil {
			continue
		}
		big(x)
		tabs := zzTabs(x.Content())
		name := "wizard"
		if len(tabs.Items) < 5 {
			name = "profiler"
		}
		x.Resize(fyne.NewSize(fyne.Max(760, x.Content().MinSize().Width), 700))
		for i := range tabs.Items {
			tabs.SelectIndex(i)
			test.Pump(1500 * time.Millisecond)
			zzShot(t, x, fmt.Sprintf("readme-%s-%d", name, i))
		}
	}
}

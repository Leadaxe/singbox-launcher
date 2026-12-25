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
	test.Pump(4 * time.Second)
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

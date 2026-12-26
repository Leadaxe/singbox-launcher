package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/uitheme"
)

// Машина на экране подключается, стареет, замолкает и отключается: блок каждый
// раз раскладывает строки с новым числом частей, и строка ядра при этом впервые
// появляется на экране. Лаунчер на этом падал при нажатии Connect.
func TestMachineRowConnectsOnScreen(t *testing.T) {
	d := services.RemoteDaemon{ID: "m", Name: "Router", Addr: "192.0.2.1:9443", GOOS: "linux", GOARCH: "arm64"}
	ok := services.RemoteHealth{Version: "1.14.99-lx.99", CoreStatus: "started"}
	steps := []struct {
		name    string
		active  bool
		attempt int
		health  *services.RemoteHealth
		live    machineLiveness
		core    bool // строка ядра видна
	}{
		{name: "не подключена"},
		{name: "подключается", active: true, attempt: 2},
		{name: "подключена", active: true, health: &ok, core: true},
		{name: "ядро старое", active: true, health: &services.RemoteHealth{Version: "1.14.1-lx.1", CoreStatus: "started"}, core: true},
		{name: "ядро остановлено", active: true, health: &services.RemoteHealth{Version: "1.14.99-lx.99", CoreStatus: "idle", InterruptedApply: true}, core: true},
		{name: "не отвечает", active: true, health: &services.RemoteHealth{Err: "dial tcp: connection refused"}, live: machineLiveness{FailStreak: 3}, core: true},
		{name: "снова отвечает", active: true, health: &ok, core: true},
		{name: "отключена"},
	}
	for _, width := range []float32{1, 470, 1200} { // 1 — самая узкая, какую даёт содержимое
		test.NewTempApp(t).Settings().SetTheme(uitheme.New("dark"))
		data := paths.DataDir(t.TempDir())
		p := &machineListPanel{
			ac:       &core.AppController{FileService: &services.FileService{Layout: paths.Layout{Data: data}}},
			registry: services.NewRemoteRegistry(data),
			rows:     map[string]*machineRow{}, health: map[string]services.RemoteHealth{},
			connectAttempt: map[string]int{}, moreOpen: map[string]bool{"m": true}, liveness: map[string]machineLiveness{},
			builtSums: map[string]builtConfigSum{}, builtForCore: map[string]builtForCore{}, deployDrift: map[string]bool{}, unbuilt: map[string]bool{}, building: map[string]bool{},
		}
		row := newMachineRow(p)
		row.update(d, false)
		w := test.NewTempWindow(t, row.block)
		w.Resize(fyne.NewSize(width, 400))
		for _, s := range steps {
			delete(p.health, d.ID)
			if s.health != nil {
				p.health[d.ID] = *s.health
			}
			p.connectAttempt[d.ID], p.liveness[d.ID] = s.attempt, s.live
			row.update(d, s.active)
			w.Resize(fyne.NewSize(width, 400))
			if row.core.Visible() != s.core {
				t.Errorf("ширина %v, %s: строка ядра видна = %v", width, s.name, row.core.Visible())
			}
		}
	}
}

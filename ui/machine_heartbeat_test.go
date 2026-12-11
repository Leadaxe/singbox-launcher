package ui

import (
	"strings"
	"testing"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/lxdclient"
)

// Маркер — единственное, что сообщает о падении удалённой машины, и вся его
// правда сходится в markerFor. Тест держит именно её: границу «моргнуло» и
// «легло», и то, что ответ с плохой новостью не красится зелёным.
func TestMarkerFor(t *testing.T) {
	live := func(fails int) machineLiveness { return machineLiveness{FailStreak: fails} }

	cases := []struct {
		name      string
		connected bool
		health    services.RemoteHealth
		liveness  machineLiveness
		want      markerState
	}{
		{
			name:      "не подключались — серый",
			connected: false,
			health:    services.RemoteHealth{CoreStatus: "started"},
			want:      markerIdle,
		},
		{
			name:      "отвечает, ядро работает — зелёный",
			connected: true,
			health:    services.RemoteHealth{CoreStatus: "started"},
			want:      markerLive,
		},
		{
			name:      "ядро остановлено, но машина отвечает — зелёный (это про канал)",
			connected: true,
			health:    services.RemoteHealth{CoreStatus: "idle"},
			want:      markerLive,
		},
		{
			name:      "один промах — жёлтый, вердикт не вынесен",
			connected: true,
			health:    services.RemoteHealth{CoreStatus: "started"},
			liveness:  live(1),
			want:      markerFlaky,
		},
		{
			name:      "два промаха подряд — красный",
			connected: true,
			health:    services.RemoteHealth{CoreStatus: "started"},
			liveness:  live(heartbeatFailThreshold),
			want:      markerDown,
		},
		{
			name:      "отвечает, но ядро упало — красный, а не зелёный",
			connected: true,
			health:    services.RemoteHealth{CoreStatus: "fatal"},
			want:      markerDown,
		},
		{
			name:      "последний опрос вернул ошибку — красный",
			connected: true,
			health:    services.RemoteHealth{Err: "connection refused"},
			want:      markerDown,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := markerFor(c.connected, c.health, c.liveness); got != c.want {
				t.Errorf("markerFor() = %v, ожидалось %v", got, c.want)
			}
		})
	}
}

// Выключенное демоном из-за папки (path_problems) доходит до строки машины:
// новая запись перерисовывает строку, ⚙ получает красную точку, а строка о
// старом ядре при этом не теряется.
func TestMachinePathProblemsReachRow(t *testing.T) {
	prob := lxdclient.PathProblem{Key: "tailscale.dir", Path: "/var/lib/x", Problem: "not writable", Off: "Taildrop"}
	base := services.RemoteHealth{CoreStatus: "started", Version: constants.RequiredCoreVersion}
	withProb := base
	withProb.PathProblems = []lxdclient.PathProblem{prob}

	if !healthChanged(base, withProb) {
		t.Fatal("появившаяся запись path_problems не перерисовывает строку")
	}
	same := base
	same.PathProblems = []lxdclient.PathProblem{prob}
	if healthChanged(withProb, same) {
		t.Fatal("одинаковые path_problems перерисовывают строку каждый тик")
	}

	if level, _, _ := machineServiceVerdict(base, machineLiveness{}, true); level != serviceLevelOK {
		t.Fatalf("без проблем: level %v", level)
	}
	level, _, tip := machineServiceVerdict(withProb, machineLiveness{}, true)
	if level != serviceLevelPaths || !strings.Contains(tip, "/var/lib/x") || !strings.Contains(tip, "Taildrop") {
		t.Fatalf("с проблемой: level %v tip %q", level, tip)
	}

	old := withProb
	old.Version = "1.14.7-lx.40"
	level, line, _ := machineServiceVerdict(old, machineLiveness{}, true)
	if level != serviceLevelPaths || line == "" {
		t.Fatalf("старое ядро + проблема: level %v, строка о ядре %q", level, line)
	}
}

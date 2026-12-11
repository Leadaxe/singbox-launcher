package ui

import (
	"testing"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// Состояние проверки авто-группы в окне узла (ядро lx.51): подписи «Last
// check» / «Next check», штрафы и задержка участника — паритет с L×Box.
func TestGroupCheckTexts(t *testing.T) {
	g := func(last int64, running, forced, urgent bool) *daemonpb.Group {
		return &daemonpb.Group{IntervalSeconds: 180, LastCheckTime: last,
			CheckRunning: running, CheckForced: forced, CheckUrgent: urgent}
	}
	cases := []struct {
		name, got, want string
	}{
		{"never", lastCheckText(5000, g(0, false, false, false)), "Never"},
		{"just now", lastCheckText(1003, g(1000, false, false, false)), "just now"},
		{"future clock", lastCheckText(990, g(1000, false, false, false)), "just now"},
		{"seconds", lastCheckText(1045, g(1000, false, false, false)), "45 s ago"},
		{"minutes", lastCheckText(1150, g(1000, false, false, false)), "2 min ago"},
		{"hours", lastCheckText(8300, g(1000, false, false, false)), "2h ago"},
		{"no next before first", nextCheckText(5000, g(0, false, false, false)), ""},
		{"checking", nextCheckText(1, g(0, true, false, false)), "Checking…"},
		{"forced", nextCheckText(1, g(1000, true, true, false)), "Checking… · forced"},
		{"urgent", nextCheckText(1, g(1000, true, true, true)), "Checking… · urgent switch"},
		{"in min", nextCheckText(1000, g(1000, false, false, false)), "in 3 min"},
		{"in s", nextCheckText(1135, g(1000, false, false, false)), "in 45 s"},
		{"due", nextCheckText(1185, g(1000, false, false, false)), "in 0 s"},
		{"late within 30 s", nextCheckText(1210, g(1000, false, false, false)), "in 0 s"},
		{"overdue", nextCheckText(1211, g(1000, false, false, false)), "Overdue"},
		{"long overdue", nextCheckText(1391, g(1000, false, false, false)), "Overdue"},
		{"no penalties", penaltiesText(0), ""},
		{"one penalty", penaltiesText(1), "1 penalty"},
		{"two penalties", penaltiesText(2), "2 penalties"},
		{"bad", penaltiesText(3), "⚠ 3 penalties"},
		{"untested", memberDelayText(&daemonpb.GroupItem{}), "—"},
		{"delay", memberDelayText(&daemonpb.GroupItem{UrlTestTime: 9, UrlTestDelay: 167}), "167 ms"},
		{"failed", memberDelayText(&daemonpb.GroupItem{UrlTestTime: 9}), "Error"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
	if groupHasCheckStatus(&daemonpb.Group{}) || groupHasCheckStatus(nil) {
		t.Error("a group without interval_seconds has no check status")
	}
	if !staleTest(1000, 600, 180) || staleTest(1000, 700, 180) || staleTest(1000, 0, 180) {
		t.Error("staleTest: older than two intervals only")
	}
}

func TestGroupLastCheckHold(t *testing.T) {
	g := &daemonpb.Group{Hold: true, LastCheckTime: 1000, Selected: "a",
		Items: []*daemonpb.GroupItem{{Tag: "a", UrlTestTime: 1500}, {Tag: "b", UrlTestTime: 2000}}}
	if got := groupLastCheck(g); got != 1500 {
		t.Fatalf("hold: want 1500 (held node test), got %d", got)
	}
	g.Hold = false
	if got := groupLastCheck(g); got != 1000 {
		t.Fatalf("not hold: want core time 1000, got %d", got)
	}
}

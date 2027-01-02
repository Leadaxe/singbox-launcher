package lxdclient

import (
	"reflect"
	"testing"
)

// Текст — из ядра 1.14.13-lx.66 (lxd/features.go): разойдётся формат —
// предупреждение пропадёт молча.
func TestRefusedSettingsOfApply(t *testing.T) {
	const how = " is not allowed by this daemon; to allow it, the administrator adds \"%\" to \"security\": {\"allowed_features\": [...]} in /var/lib/sing-box-lxd/state/daemon.json (or runs `sing-box lxd feature allow %`) and restarts the daemon"
	line := func(head, name string) string {
		out := head
		for _, r := range how {
			if r == '%' {
				out += name
			} else {
				out += string(r)
			}
		}
		return out
	}
	got := parseRefused("save last-good: disk is full\n" +
		line("node [🏠 home [ts]]: Tailscale `ssh_server`", "tailscale.ssh_server") + "\n" +
		line("NTP `write_to_system`", "ntp.write_to_system"))
	want := []RefusedSetting{{Node: "🏠 home [ts]", Name: "tailscale.ssh_server"}, {Name: "ntp.write_to_system"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

package services

import (
	"encoding/base64"
	"testing"

	"google.golang.org/protobuf/proto"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// TestDaemonLogTextMatchesCore: a core of the 1.15 line sends a log line as
// separate values; the launcher must show the same string the core glued before.
// wire is Log.Message as the core v1.15.0-lx.1-rc.7 marshals it, glued is what
// log.PlatformEntry.GluedMessage of that core returns for the same line.
func TestDaemonLogTextMatchesCore(t *testing.T) {
	cases := []struct{ name, wire, glued string }{
		{"info_tag", "CAQSB3N0YXJ0ZWSgBvu+vP2zM6oGBnJvdXRlcsAGuWA=", "\x1b[36mINFO\x1b[0m[0012] router: started"},
		{"conn_ms", "CAUSJm91dGJvdW5kIGNvbm5lY3Rpb24gdG8gZXhhbXBsZS5jb206NDQzoAb7vrz9szOqBhVvdXRib3VuZC92bGVzc1twcm94eV2wBpIhuAblvbz9szPABrgX", "\x1b[37mDEBUG\x1b[0m[0003] [\x1b[38;5;85m4242\x1b[0m 150ms] outbound/vless[proxy]: outbound connection to example.com:443"},
		{"conn_s", "CAMSD2V4Y2hhbmdlIGZhaWxlZKAG+768/bMzqgYDZG5zsAYHuAbH3rv9szPABpi61y8=", "\x1b[33mWARN\x1b[0m[99999] [\x1b[38;5;224m7\x1b[0m 12.34s] dns: exchange failed"},
		{"conn_min", "CAISFmNvbm5lY3Rpb24gY2xvc2VkOiBFT0agBvu+vP2zM6oGE2luYm91bmQvdHVuW3R1bi1pbl2wBpWa7zq4BtOZsf2zM8AGyNwD", "\x1b[31mERROR\x1b[0m[0061] [\x1b[38;5;37m123456789\x1b[0m 3m5s] inbound/tun[tun-in]: connection closed: EOF"},
		{"trace_notag", "CAYSBHRpY2ugBvu+vP2zM8AG9AM=", "\x1b[37mTRACE\x1b[0m[0000] tick"},
		{"bare_daemon", "CAISGXN0YXJ0IHNlcnZpY2U6IGJhZCBjb25maWegBvu+vP2zMw==", "start service: bad config"},
		{"fatal", "CAESAXigBvu+vP2zM6oGA2JveMAG0A8=", "\x1b[31mFATAL\x1b[0m[0002] box: x"},
		{"conn_dark", "CAQSCm11bHRpCmxpbmWgBvu+vP2zM6oGAXSwBhC4Bvu+vP2zM8AG0A8=", "\x1b[36mINFO\x1b[0m[0002] [\x1b[38;5;32m16\x1b[0m 0ms] t: multi\nline"},
	}
	for _, c := range cases {
		raw, err := base64.StdEncoding.DecodeString(c.wire)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var m daemonpb.Log_Message
		if err := proto.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := DaemonLogText(&m); got != c.glued {
			t.Errorf("%s:\n got  %q\n want %q", c.name, got, c.glued)
		}
	}

	// A core without separate values sends the glued string: shown as is.
	old := &daemonpb.Log_Message{Level: daemonpb.LogLevel_INFO, Message: "\x1b[36mINFO\x1b[0m[0012] router: started"}
	if got := DaemonLogText(old); got != old.Message {
		t.Errorf("glued string changed: %q", got)
	}
}

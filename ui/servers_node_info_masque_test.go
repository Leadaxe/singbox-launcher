package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
)

// What the Tunnel section says for every answer of the core: the step that runs, the way
// the tunnel opened, the reason it did not; a core without these fields — as before.
func TestMasqueOpeningTexts(t *testing.T) {
	now := time.Now()
	say := func(st services.MasqueStatus) string {
		jump := masqueJump(st, "NL")
		text, _ := masqueStateText(st, jump)
		out := []string{text}
		for _, r := range masqueRows(st, jump, now) {
			out = append(out, r.Key+": "+r.Value)
		}
		return strings.Join(out, " | ")
	}
	up := services.MasqueStatus{State: "up", Transport: "h3", HandshakeDetour: "NL", LastError: "raw", LastErrorAt: now}
	with := func(st services.MasqueStatus, o services.MasqueOpening) services.MasqueStatus {
		st.Opening = o
		return st
	}
	wait := services.MasqueStatus{State: "connecting"}
	down := services.MasqueStatus{State: "down", LastError: "raw"}
	for _, c := range []struct {
		st   services.MasqueStatus
		want string
	}{
		{wait, "connecting…"},
		{with(wait, services.MasqueOpening{Stage: "udp"}), "Opening over UDP through NL…"},
		{with(wait, services.MasqueOpening{Stage: "tunnel", UDP: "failed"}), "Opening through a temporary HTTP/2 tunnel…"},
		{with(wait, services.MasqueOpening{Stage: "moving", UDP: "ok"}), "Moving to the direct line…"},
		{with(wait, services.MasqueOpening{Stage: "later"}), "connecting…"},
		{up, "connected · HTTP/3 | Opened through: NL"},
		{with(up, services.MasqueOpening{UDP: "ok", Moved: true}), "connected · HTTP/3 | Jump server: Opened through NL over UDP"},
		{with(up, services.MasqueOpening{Tunnel: "ok", Moved: true}), "connected · HTTP/3 | Jump server: Opened through NL over HTTP/2"},
		{with(up, services.MasqueOpening{UDP: "failed", Tunnel: "ok"}), "connected · HTTP/3 | Jump server: Opened through NL over HTTP/2. UDP through NL did not work."},
		{down, "not connected, trying again | Last error: raw"},
		{with(down, services.MasqueOpening{Failure: "later"}), "not connected, trying again | Last error: raw"},
		{with(down, services.MasqueOpening{Failure: "helper"}), "not connected, trying again | Last error: Could not connect through NL. Check that this server works.\nraw"},
		{with(down, services.MasqueOpening{Failure: "no_udp"}), "not connected, trying again | Last error: NL carries no UDP, and the mode is UDP only. Set the mode to Auto or choose another jump server."},
		{with(down, services.MasqueOpening{Failure: "server_no_http2"}), "not connected, trying again | Last error: This WARP address opens only through a jump server with UDP. Choose another WARP address or another jump server."},
		{with(down, services.MasqueOpening{Failure: "server_no_http3"}), "not connected, trying again | Last error: This WARP address does not accept HTTP/3. Choose another WARP address."},
		{with(down, services.MasqueOpening{Failure: "handshake"}), "not connected, trying again | Last error: WARP was reached through NL but did not open the tunnel.\nraw"},
		{with(down, services.MasqueOpening{Failure: "direct_line"}), "not connected, trying again | Last error: Opened through NL, but your network does not pass UDP to WARP directly."},
	} {
		if got := say(c.st); got != c.want {
			t.Errorf("%+v:\n got %s\nwant %s", c.st, got, c.want)
		}
	}

	// The next attempt: the core clears the code, the error is the same.
	var m masqueMemory
	m.fill(with(down, services.MasqueOpening{Failure: "no_udp"}))
	next := with(services.MasqueStatus{State: "connecting", LastError: "raw"}, services.MasqueOpening{Stage: "udp"})
	if got := m.fill(next).Opening.Failure; got != "no_udp" {
		t.Errorf("while the next attempt runs: %q", got)
	}
	next.LastError = "another"
	if got := m.fill(next).Opening.Failure; got != "" {
		t.Errorf("another error: %q", got)
	}
	if masqueRefresh(wait, "NL") != time.Second || masqueRefresh(wait, "") == time.Second || masqueRefresh(up, "NL") == time.Second {
		t.Error("the interval of the questions")
	}
}

// The section as it is drawn. LAUNCHER_SHOTS — a folder for the pictures.
func TestMasqueSectionDrawn(t *testing.T) {
	locale.LoadExternalLocales(filepath.Join("..", "bin", "locale"))
	defer locale.SetLang("en")
	at := time.Now().Add(-40 * time.Second)
	const raw = "handshake detour Amsterdam: dial tcp 192.0.2.10:443: i/o timeout"
	for _, lang := range []string{"en", "ru"} {
		locale.SetLang(lang)
		for name, st := range map[string]services.MasqueStatus{
			"opening":   {State: "connecting", Opening: services.MasqueOpening{Stage: "udp"}},
			"open":      {State: "up", Transport: "h3", ConnectedSince: at, HandshakeDetour: "Amsterdam", Opening: services.MasqueOpening{UDP: "failed", Tunnel: "ok", Moved: true}},
			"not-open":  {State: "down", LastError: raw, LastErrorAt: at, Opening: services.MasqueOpening{UDP: "failed", Tunnel: "failed", Failure: "helper"}},
			"no-udp":    {State: "down", LastError: raw, LastErrorAt: at, Opening: services.MasqueOpening{Failure: "no_udp"}},
			"old-cores": {State: "up", Transport: "h3", ConnectedSince: at, HandshakeDetour: "Amsterdam"},
		} {
			test.NewTempApp(t).Settings().SetTheme(theme.DefaultTheme())
			w, box := test.NewWindow(nil), container.NewVBox()
			w.SetContent(box)
			w.Resize(fyne.NewSize(560, 190))
			buildMasqueSection(func() (services.MasqueStatus, bool) { return st, true }, box, w, st, "Amsterdam")
			if len(box.Objects) != 2 {
				t.Errorf("%s: %d objects", name, len(box.Objects))
			}
			if dir := os.Getenv("LAUNCHER_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, "launcher-tunnel-"+name+"-"+lang+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, w.Canvas().Capture()); err != nil {
					t.Fatal(err)
				}
				_ = f.Close()
			}
			w.Close()
		}
	}
}

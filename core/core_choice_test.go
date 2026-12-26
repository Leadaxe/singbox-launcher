package core

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

func TestCoreLineOf(t *testing.T) {
	for version, want := range map[string]CoreLine{
		constants.RequiredCoreVersion: CoreLineBase, constants.PreviewCoreVersion: CoreLinePreview,
		"1.14.12-lx.70-dev.3": CoreLineBase, "v1.16.0": CoreLinePreview, "1.13.0": CoreLineBase, "": "", "unknown": "",
	} {
		if got := CoreLineOf(version); got != want {
			t.Errorf("%q: %q, want %q", version, got, want)
		}
	}
}

// Without the network the core and the choice stay as they were, the reason is kept
// for the screen, and a second installation does not start over a running one.
func TestInstallCoreFailureKeepsChoice(t *testing.T) {
	if CoreNeedsNewerMacOS() {
		t.Skip("no core build for this macOS")
	}
	_ = CreateHTTPClient(0) // TLS roots are set up once, before the swap
	orig := defaultSharedTransport
	defer func() { defaultSharedTransport = orig }()
	defer returnedToBase.Store(false)
	asked, release := make(chan struct{}, 100), make(chan struct{})
	defaultSharedTransport = &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		asked <- struct{}{}
		<-release
		return nil, errors.New("no network")
	}}
	data := paths.DataDir(t.TempDir())
	core := filepath.Join(data.Bin(), platform.GetExecutableNames())
	if err := os.MkdirAll(data.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core, []byte("working"), 0o755); err != nil {
		t.Fatal(err)
	}
	ac := &AppController{FileService: &services.FileService{Layout: paths.Layout{Data: data}, SingboxBundledPath: core, SingboxPath: core}}
	done := make(chan CoreInstall, 1)
	ac.OnCoreInstall = func(s CoreInstall) {
		if !s.Running {
			done <- s
		}
	}
	if err := ac.InstallCore("1.13"); !errors.Is(err, ErrCoreLineUnknown) {
		t.Fatalf("an unknown line: %v", err)
	}
	if err := ac.InstallCore(CoreLinePreview); err != nil {
		t.Fatal(err)
	}
	<-asked
	if err := ac.InstallCore(CoreLineBase); !errors.Is(err, ErrCoreInstallRunning) {
		t.Fatalf("a second installation: %v", err)
	}
	close(release)
	select {
	case s := <-done:
		if s.Err == nil || s.Version != constants.PreviewCoreVersion {
			t.Fatalf("result: %+v", s)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the installation has not ended")
	}
	if raw, _ := os.ReadFile(core); string(raw) != "working" {
		t.Fatalf("core = %q", raw)
	}
	if saved := locale.LoadSettings(data.Bin()).CoreChoice; saved != "" {
		t.Fatalf("saved choice = %q", saved)
	}
}

package core

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// A core that does not match the release checksum is not installed, and a
// failed installation brings the working core back.
func TestDownloadCore_FailureKeepsWorkingCore(t *testing.T) {
	if CoreNeedsNewerMacOS() {
		t.Skip("no core build for this macOS")
	}
	entries := map[string]string{"core/" + platform.GetExecutableNames(): "tampered"}
	archive := ""
	if strings.HasSuffix(SingboxAssetSuffix(), ".zip") {
		archive = writeTestZip(t, t.TempDir(), entries)
	} else {
		archive = writeTestTarGz(t, t.TempDir(), entries)
	}
	const version = "9.9.9-lx.1"
	asset, err := directAssetName(version)
	if err != nil {
		t.Skip(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case targetCoreSumsFile:
			_, _ = w.Write([]byte(strings.Repeat("0", 64) + "  " + asset + "\n"))
		case asset:
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeFile(w, r, archive)
		default: // api.github.com
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	_ = CreateHTTPClient(0) // TLS roots are set up once, before the swap
	orig := defaultSharedTransport
	defer func() { defaultSharedTransport = orig }()
	toStub := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	defaultSharedTransport = &http.Transport{DialContext: toStub, DialTLSContext: toStub, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}}

	data := paths.DataDir(t.TempDir())
	core := filepath.Join(data.Bin(), platform.GetExecutableNames())
	if err := os.MkdirAll(data.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core, []byte("working"), 0o755); err != nil {
		t.Fatal(err)
	}
	onlyWorkingCore := func(when string) {
		t.Helper()
		if raw, err := os.ReadFile(core); err != nil || string(raw) != "working" {
			t.Fatalf("%s: core = %q, %v", when, raw, err)
		}
		if left, _ := filepath.Glob(core + ".*"); len(left) != 0 {
			t.Fatalf("%s: left behind %v", when, left)
		}
	}

	ac := &AppController{FileService: &services.FileService{Layout: paths.Layout{Data: data}, SingboxBundledPath: core}}
	progress := make(chan DownloadProgress, 100)
	go ac.DownloadCore(context.Background(), version, progress)
	var last DownloadProgress
	for p := range progress {
		last = p
	}
	if !errors.As(last.Error, &CoreChecksumError{}) {
		t.Fatalf("last progress = %+v, want a checksum error", last)
	}
	onlyWorkingCore("checksum mismatch")

	if err := ac.installBinary(filepath.Join(t.TempDir(), "missing"), core); err == nil {
		t.Fatal("installBinary succeeded without a source file")
	}
	onlyWorkingCore("missing source")

	fresh := filepath.Join(t.TempDir(), "fresh")
	if err := os.WriteFile(fresh, []byte("fresh"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ac.installBinary(fresh, core); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(core); string(raw) != "fresh" {
		t.Fatalf("core after install = %q", raw)
	}

	// The archive is accepted only when the sum matches.
	sha, _ := sha256File(archive)
	if _, ok, err := verifyCoreArchive(archive, asset, map[string]string{asset: strings.ToUpper(sha)}); !ok || err != nil {
		t.Fatalf("matching sum: %v, %v", ok, err)
	}
	if _, ok, err := verifyCoreArchive(archive, asset, nil); ok || !errors.Is(err, CoreUnverifiedError{}) {
		t.Fatalf("no sums: %v, %v", ok, err)
	}
}

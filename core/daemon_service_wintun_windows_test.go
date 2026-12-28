//go:build windows && !386

package core

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/internal/constants"
)

// wintun.dll в защищённой копии: своя принимается, чужая с тем же именем — отказ,
// даже если такая же лежит рядом с ядром лаунчера; ядру, которое файл грузит, он
// обязателен, прежнему — нет.
func TestProtectedCopyWintun(t *testing.T) {
	r, err := zip.OpenReader(filepath.Join("..", "assets", "wintun-"+WinTunVersion+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var ours []byte
	for _, f := range r.File {
		if f.Name == "wintun/bin/amd64/wintun.dll" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			ours, _ = io.ReadAll(rc)
			_ = rc.Close()
		}
	}
	foreign := []byte("MZ not wintun")
	for _, c := range []struct {
		name, version  string
		inCopy, atCore []byte
		refused        bool
	}{
		{"ours", "1.15.0-lx.1-rc.16", ours, ours, false},
		{"foreign in both", "1.15.0-lx.1-rc.16", foreign, foreign, true},
		{"foreign in the copy", "1.15.0-lx.1-rc.16", foreign, ours, true},
		{"foreign in the copy of an older core", "1.14.11-lx.62", foreign, foreign, true},
		{"none in the copy", "1.15.0-lx.1-rc.16", nil, ours, true},
		{"none in the copy of an older core", "1.14.11-lx.62", nil, ours, false},
	} {
		copyDir, coreDir := t.TempDir(), t.TempDir()
		corePath, launcherCore := filepath.Join(copyDir, "sing-box-lxd.exe"), filepath.Join(coreDir, "sing-box.exe")
		write := func(path string, data []byte) {
			if data == nil {
				return
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(corePath, []byte("core"))
		write(launcherCore, []byte("core"))
		write(daemonServiceSidecarPath(corePath), []byte(`{"version":"`+c.version+`"}`))
		write(filepath.Join(copyDir, constants.WinTunDLLName), c.inCopy)
		write(filepath.Join(coreDir, constants.WinTunDLLName), c.atCore)
		name, _, detail, err := daemonSetMismatch(corePath, launcherCore, &fileHashCache{})
		if err != nil || (name != "") != c.refused {
			t.Errorf("%s: %q %s %v", c.name, name, detail, err)
		}
	}
}

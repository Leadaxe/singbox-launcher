package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
)

// Сменили ядро — config.json, собранный под прежнее, перед запуском
// собирается заново: ключ, который одно ядро пишет, другое отвергает.
func TestConfigBuiltForOtherCore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake core is a shell script")
	}
	data := paths.DataDir(t.TempDir())
	core := filepath.Join(t.TempDir(), "sing-box")
	if err := os.WriteFile(core, []byte("#!/bin/sh\necho 'sing-box version 1.14.10-lx.57'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	ac := &AppController{FileService: &services.FileService{Layout: paths.Layout{Data: data}, SingboxPath: core}}
	for _, c := range []struct {
		built string
		want  bool
	}{{"", true}, {"1.14.9-lx.56", true}, {"1.14.10-lx.57", false}} {
		if err := locale.MarkConfigCoreVersion(data.Bin(), c.built); err != nil {
			t.Fatal(err)
		}
		if got := ac.configBuiltForOtherCore(); got != c.want {
			t.Errorf("built for %q: %v, want %v", c.built, got, c.want)
		}
	}
	ac.FileService.SingboxPath += "-missing"
	if ac.configBuiltForOtherCore() {
		t.Error("unknown core version must not force a rebuild")
	}
}

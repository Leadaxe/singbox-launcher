package core

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/services"
)

// Временное ядро, которое вышло само (не приняло узел, порт занят), — отказ этой
// пробы со словами ядра, а не вечное ожидание: иначе Get WARP не идёт дальше первого
// адреса.
func TestWARPProbeOfACoreThatExits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in of the core is a shell script")
	}
	bin := filepath.Join(t.TempDir(), "sing-box")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'FATAL the node is refused' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ac := &AppController{FileService: &services.FileService{SingboxPath: bin}}
	done := make(chan error, 1)
	go func() {
		_, err := ac.ProbeWARPCandidate(context.Background(), "trojan://pw@192.0.2.1:443#w")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "the node is refused") {
			t.Fatalf("the reason of the core is lost: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the probe hangs after the core has exited")
	}
}

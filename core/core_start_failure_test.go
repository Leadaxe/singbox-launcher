package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Причина берётся только из строк этого запуска: FATAL прошлого запуска в
// том же файле не подставляется, префикс уровня и ANSI снимаются.
func TestCoreStartFailureCauseFromThisRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sing-box.log")
	old := "+0300 2026-12-21 10:50:00 FATAL[0000] start service: old failure\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := &ProcessService{}
	svc.markCoreRun(path)

	if got := svc.coreRunExited(); got.fatal != "" || !got.startFailed {
		t.Fatalf("no new lines: fatal=%q startFailed=%v, want empty and true (early exit)", got.fatal, got.startFailed)
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("+0300 2026-12-21 10:56:01 INFO[0000] network: updated default interface\n" +
		"\x1b[31m+0300 2026-12-21 10:56:02 FATAL\x1b[0m[0001] start service: start inbound: start inbound/tun[tun-in]: configure tun interface: set ipv6 address: Element not found.\r\n")
	_ = f.Close()

	got := svc.coreRunExited()
	want := "start service: start inbound: start inbound/tun[tun-in]: configure tun interface: set ipv6 address: Element not found."
	if got.fatal != want || !got.startFailed {
		t.Fatalf("fatal=%q startFailed=%v, want %q and true", got.fatal, got.startFailed, want)
	}

	// Ротация обрезала файл короче отметки — читается с начала.
	if err := os.WriteFile(path, []byte("FATAL[0000] decode config: bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := svc.coreRunExited(); got.fatal != "decode config: bad" {
		t.Fatalf("after rotation fatal=%q", got.fatal)
	}
}

// Ошибка IPv6 узнаётся по тексту ядра при любом языке Windows; прочие
// отказы туннеля — нет (SPEC 219).
func TestIPv6AddressErrorRecognized(t *testing.T) {
	cases := map[string]bool{
		"start service: start inbound: start inbound/tun[tun-in]: configure tun interface: set ipv6 address: Element not found.": true,
		"start service: start inbound: start inbound/tun[tun-in]: configure tun interface: set ipv6 address: Элемент не найден.": true,
		"start service: start inbound: start inbound/tun[tun-in]: configure tun interface: set ipv4 address: Element not found.": false,
		"decode config: outbounds[2]: unknown outbound type: chain":                                                              false,
	}
	for text, want := range cases {
		if got := isIPv6AddressError(text); got != want {
			t.Errorf("isIPv6AddressError(%q) = %v, want %v", text, got, want)
		}
	}
}

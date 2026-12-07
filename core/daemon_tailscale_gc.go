//go:build darwin || (windows && !386)

package core

import (
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
)

// gcDaemonTailscaleState — уборка каталогов tailscale под корнем локального
// демона после успешного apply (SPEC 207). Ничего не делает, если эта
// платформа не переносит каталоги к демону (macOS до второго корня ядра) или
// ожидаемый набор последней локальной сборки неизвестен.
func gcDaemonTailscaleState(admin services.TailscaleStateAdmin, movesToDaemon bool) {
	if admin == nil || !movesToDaemon {
		return
	}
	expected, ok := config.LastTailscaleStateExpected()
	if !ok {
		debuglog.DebugLog("daemon: tailscale state GC skipped — the expected set is unknown")
		return
	}
	services.RemoveTailscaleStateOrphans(admin, expected, "local daemon")
}

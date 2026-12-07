//go:build darwin || (windows && !386)

package core

import (
	"strings"
	"sync/atomic"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
)

// syncTailscaleState — каталоги tailscale под локальным демоном (SPEC 207):
// удаления из очереди и продление каталогов узлов последней локальной
// сборки, в том числе выключенных.
func (b *DaemonBackend) syncTailscaleState() {
	if b == nil || b.admin == nil {
		return
	}
	tags, _ := config.LastTailscaleNodeTags()
	services.SyncTailscaleState(b.admin, "", tags, "local daemon")
}

// startTailscaleTouchLoop — раз в час проверить, не пора ли продлить
// каталоги: без apply неделю автоуборка демона снесла бы каталоги
// выключенных узлов. Один цикл на backend, до его остановки.
func (b *DaemonBackend) startTailscaleTouchLoop() {
	if b == nil || !atomic.CompareAndSwapInt32(&b.tailscaleTouchLoop, 0, 1) {
		return
	}
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-b.ctx.Done():
				return
			case <-t.C:
				if b.isActive() && services.TailscaleTouchDue("") {
					b.syncTailscaleState()
				}
			}
		}
	}()
}

// tailscaleExistingDirs — каталоги под <state_dir>/tailscale демона в нижнем
// регистре (SPEC 207 §4). nil — шаг не нужен или список не прочитан: тогда
// путь переезжает как раньше и повторного входа нет.
func (b *DaemonBackend) tailscaleExistingDirs(opts daemonPrepOptions) map[string]bool {
	if b == nil || b.admin == nil || opts.tailscaleLocalRoot == "" || opts.tailscaleDropAll {
		return nil
	}
	list, err := b.admin.TailscaleStates()
	if err != nil {
		debuglog.DebugLog("daemon: tailscale state list: %v — paths kept", err)
		return nil
	}
	out := make(map[string]bool, len(list.Directories))
	for _, d := range list.Directories {
		out[strings.ToLower(d.Name)] = true
	}
	return out
}

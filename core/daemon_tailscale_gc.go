//go:build darwin || (windows && !386)

package core

import (
	"sync/atomic"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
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

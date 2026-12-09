//go:build darwin || (windows && !386)

package core

import (
	"sync/atomic"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// syncTailscaleState — каталоги tailscale под локальным демоном (SPEC 207):
// удаления из очереди и продление каталогов узлов этой машины, в том числе
// выключенных. Теги — из последней локальной сборки, до неё — из state.json.
func (b *DaemonBackend) syncTailscaleState() {
	if b == nil || b.admin == nil {
		return
	}
	tags, ok := config.LastTailscaleNodeTags()
	if !ok {
		tags = b.localTailscaleTags()
	}
	services.SyncTailscaleState(b.admin, "", tags, "local daemon")
}

// localTailscaleTags — теги узлов tailnet локального профиля с диска.
func (b *DaemonBackend) localTailscaleTags() []string {
	if b.ac == nil || b.ac.FileService == nil {
		return nil
	}
	st, err := state.Load(platform.GetWizardStatePath(b.ac.FileService.Layout.Data))
	if err != nil {
		debuglog.DebugLog("tailscale state (local daemon): profile not readable — touch skipped: %v", err)
		return nil
	}
	pc := config.ParserConfig(st.ParserConfig)
	tags, _ := config.CollectTailscaleNodeTags(&pc, nil)
	return tags
}

// tailscaleTouchCheckEvery — как часто проверять, отвечает ли демон.
const tailscaleTouchCheckEvery = 10 * time.Minute

// startTailscaleTouchLoop — продлевать каталоги, пока лаунчер работает:
// при каждом подключении к демону (первый ответ и ответ после перерыва) и
// раз в сутки. Заодно освежает паспорт демона: по его версии дашборд
// показывает «ядро старее требуемого» (как строка машины у роутера). Без продления автоуборка демона через неделю его работы
// снесла бы каталоги выключенных узлов. VPN для этого поднимать не нужно.
// Один цикл на backend, до его остановки.
func (b *DaemonBackend) startTailscaleTouchLoop() {
	if b == nil || !atomic.CompareAndSwapInt32(&b.tailscaleTouchLoop, 0, 1) {
		return
	}
	go func() {
		t := time.NewTicker(tailscaleTouchCheckEvery)
		defer t.Stop()
		reachable := false
		for {
			_, err := b.admin.Status()
			switch {
			case err != nil:
				reachable = false
			case !reachable || services.TailscaleTouchDue(""):
				reachable = true
				b.syncTailscaleState()
			}
			if err == nil {
				b.refreshPassport()
			}
			select {
			case <-b.ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// refreshPassport — /admin/info в кэш сессии; сменилась версия — UI
// перерисовывает статус ядра. Старый демон без /admin/info — молча.
func (b *DaemonBackend) refreshPassport() {
	info, err := b.admin.Info()
	if err != nil || !NoteDaemonPassport(info) {
		return
	}
	b.refreshUI()
}

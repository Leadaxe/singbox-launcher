//go:build darwin || (windows && !386)

package core

import (
	"strings"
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
// раз в сутки. Без продления автоуборка демона через неделю его работы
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
			select {
			case <-b.ctx.Done():
				return
			case <-t.C:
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

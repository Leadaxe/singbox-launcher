package core

import (
	"context"
	"sync/atomic"
	"time"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
)

// privilegedLaunchExitWait — сколько выход ждёт ядро, которое в этот момент
// стартует под root, чтобы оно было остановлено.
const privilegedLaunchExitWait = 3 * time.Second

// LegacyBackend — классический движок: делегирует в ProcessService. Вся логика
// (диалоги, привилегированный запуск, Monitor, авто-перезапуск) — там.
//
// Start, Stop и Restart уходят в фон, как у DaemonBackend: кнопки зовут их из
// UI-потока, а ждут они сборку, сеть и пароль администратора. Повторное
// нажатие, пока идёт прежнее, ничего не делает.
type LegacyBackend struct {
	ac *AppController
	// stopping / restarting — операция уже идёт. У запуска свой флаг в
	// ProcessService: его зовёт ещё и авто-перезапуск.
	stopping    atomic.Bool
	restarting  atomic.Bool
	tailCache   services.TailscaleStatusCache
	tailCancel  context.CancelFunc
	tailEnabled atomic.Bool
}

// NewLegacyBackend constructs the classic spawn backend.
func NewLegacyBackend(ac *AppController) *LegacyBackend {
	b := &LegacyBackend{ac: ac}
	b.startTailscaleAPI()
	return b
}

// Mode implements CoreBackend.
func (b *LegacyBackend) Mode() BackendMode { return BackendClassic }

// StartVPN implements CoreBackend via ProcessService.Start.
func (b *LegacyBackend) StartVPN(skipRunningCheck ...bool) {
	svc := b.ac.ProcessService
	// Занимается сразу, а не в горутине: Stop, нажатый следом, обязан его отменить.
	gen, ok := svc.beginStart()
	if !ok {
		return
	}
	go func() { _ = svc.runStart(gen, skipRunningCheck...) }()
}

func (b *LegacyBackend) startPhase() StartPhase {
	if b.ac.ProcessService == nil {
		return StartIdle
	}
	return b.ac.ProcessService.startPhase()
}

// StopVPN implements CoreBackend via ProcessService.Stop.
func (b *LegacyBackend) StopVPN() {
	b.runInBackground("stop", &b.stopping, b.ac.ProcessService.Stop)
}

// RestartVPN implements CoreBackend via ProcessService.KillForRestart —
// watcher (Monitor / onPrivilegedScriptExited) поднимет процесс обратно.
func (b *LegacyBackend) RestartVPN() {
	b.runInBackground("restart", &b.restarting, b.ac.ProcessService.KillForRestart)
}

func (b *LegacyBackend) runInBackground(name string, busy *atomic.Bool, op func()) {
	if !busy.CompareAndSwap(false, true) {
		debuglog.WarnLog("classic: %s is already in progress, skipping", name)
		return
	}
	go func() {
		defer busy.Store(false)
		op()
	}()
}

// OnAppExit implements CoreBackend: classic всегда останавливает ядро при
// выходе из лаунчера. Синхронно: GracefulExit ждёт остановки.
func (b *LegacyBackend) OnAppExit() bool {
	b.ac.ProcessService.Stop()
	b.ac.ProcessService.waitPrivilegedLaunch(privilegedLaunchExitWait)
	return true
}

// Close implements CoreBackend: движок сменяется. Фоновых ресурсов у режима
// нет, но запуск, который ещё готовится, отменяется — иначе classic-ядро
// поднялось бы уже при движке daemon.
func (b *LegacyBackend) Close() {
	if b.tailCancel != nil {
		b.tailCancel()
	}
	if b.ac.ProcessService != nil {
		b.ac.ProcessService.cancelPendingStart()
	}
}

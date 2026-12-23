package core

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"singbox-launcher/internal/debuglog"
)

// Чем занято ядро этого компьютера: сколько раз поднималось и на каком
// config.json работает. Нужно тем, кто ждёт итога запуска (Debug API, wait) и
// решает, действуют ли сохранённые настройки (откат изменений AI-чата).

const (
	coreWaitPoll = 100 * time.Millisecond
	// coreRestartGap — сколько ядро может не работать между остановкой и новым
	// запуском при перезапуске в классическом режиме.
	coreRestartGap = 5 * time.Second
	// CoreStopLimit — сколько остановка ждёт ядро, если срок не задан.
	CoreStopLimit = 10 * time.Second
)

// Состояния ядра для ответов Debug API — имена как в L×Box.
const (
	coreStateConnected    = "connected"
	coreStateConnecting   = "connecting"
	coreStateDisconnected = "disconnected"
)

var (
	errCoreWaitTimeout  = errors.New("the VPN has not come up in time, the start goes on")
	errCoreStoppedEarly = errors.New("sing-box stopped right after the start, see the core log")
	errCoreNotStarted   = errors.New("the VPN did not start, see the launcher log")
)

// coreRuns — счёт подъёмов ядра за время работы лаунчера.
type coreRuns struct {
	mu     sync.Mutex
	starts int
	// config — отпечаток config.json, на котором ядро поднято; known — он
	// известен: ядро службы могло работать и до запуска лаунчера.
	config [sha256.Size]byte
	known  bool
	// problem — почему не состоялся последний запуск.
	problem error
}

// noteCoreStarted — ядро поднялось. applied — на нынешнем config.json: так
// всегда в классическом режиме, а у службы — после принятого ею конфига.
func (ac *AppController) noteCoreStarted(applied bool) {
	var sum [sha256.Size]byte
	known := false
	if applied {
		sum, known = ac.configSum()
	}
	ac.coreRuns.mu.Lock()
	defer ac.coreRuns.mu.Unlock()
	ac.coreRuns.starts++
	if applied {
		ac.coreRuns.config, ac.coreRuns.known = sum, known
	}
}

func (ac *AppController) configSum() ([sha256.Size]byte, bool) {
	if ac.FileService == nil {
		return [sha256.Size]byte{}, false
	}
	data, err := os.ReadFile(ac.FileService.ConfigPath)
	if err != nil {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256(data), true
}

// coreStarts — сколько раз ядро поднималось; растёт и при перезапуске.
func (ac *AppController) coreStarts() int {
	ac.coreRuns.mu.Lock()
	defer ac.coreRuns.mu.Unlock()
	return ac.coreRuns.starts
}

// coreOnSavedConfig — ядро работает на том config.json, что лежит на диске.
// Неизвестно — нет.
func (ac *AppController) coreOnSavedConfig() bool {
	if ac.RunningState == nil || !ac.RunningState.IsRunning() {
		return false
	}
	sum, ok := ac.configSum()
	ac.coreRuns.mu.Lock()
	defer ac.coreRuns.mu.Unlock()
	return ok && ac.coreRuns.known && ac.coreRuns.config == sum
}

func (ac *AppController) noteStartProblem(err error) {
	ac.coreRuns.mu.Lock()
	defer ac.coreRuns.mu.Unlock()
	ac.coreRuns.problem = err
}

func (ac *AppController) startProblem() error {
	ac.coreRuns.mu.Lock()
	defer ac.coreRuns.mu.Unlock()
	return ac.coreRuns.problem
}

func (ac *AppController) coreState() string {
	switch {
	case ac.StartPhase() != StartIdle:
		return coreStateConnecting
	case ac.RunningState != nil && ac.RunningState.IsRunning():
		return coreStateConnected
	}
	return coreStateDisconnected
}

// startCore начинает запуск активного движка. done — его итог в классическом
// режиме; nil — итог виден по StartPhase.
func (ac *AppController) startCore() (done <-chan error, err error) {
	b := ac.Backend()
	switch {
	case b == nil:
		return nil, errors.New("the engine is not ready")
	case ac.IsStorageSwitching():
		return nil, errors.New("the data of the launcher is being moved")
	case ac.rebuildGate.awaitingAnswer():
		ac.showPendingQuestion()
		return nil, ErrRebuildAwaitingAnswer
	}
	ac.noteStartProblem(nil)
	if ac.BackendMode() == BackendClassic && ac.ProcessService != nil {
		ch := make(chan error, 1)
		go func() { ch <- ac.ProcessService.Start() }()
		return ch, nil
	}
	b.StartVPN()
	return nil, nil
}

// StartCoreWait поднимает ядро и ждёт до wait, пока оно заработает. nil — оно
// работает; уже работающее не трогается.
func (ac *AppController) StartCoreWait(wait time.Duration) error {
	deadline := time.Now().Add(wait)
	if ac.coreState() == coreStateConnected {
		return nil
	}
	var done <-chan error
	if ac.StartPhase() == StartIdle { // иначе ждём уже идущий запуск
		var err error
		if done, err = ac.startCore(); err != nil {
			return err
		}
	}
	for {
		select {
		case err := <-done:
			if err != nil {
				return err
			}
			done = nil
		default:
		}
		if done == nil && ac.StartPhase() == StartIdle {
			if ac.RunningState.IsRunning() {
				return ac.coreSettled()
			}
			return ac.startFailure()
		}
		if !time.Now().Before(deadline) {
			return errCoreWaitTimeout
		}
		time.Sleep(coreWaitPoll)
	}
}

// coreSettled — в классическом режиме отвергнутый на старте конфиг роняет ядро
// сразу после запуска; служба отвечает уже о поднятом.
func (ac *AppController) coreSettled() error {
	if ac.BackendMode() != BackendClassic {
		return nil
	}
	time.Sleep(debugAPIStartSettle)
	if !ac.RunningState.IsRunning() {
		return errCoreStoppedEarly
	}
	return nil
}

func (ac *AppController) startFailure() error {
	if err := ac.startProblem(); err != nil {
		return err
	}
	return errCoreNotStarted
}

// ReconnectCore перезапускает ядро на сохранённых настройках; выключенное —
// запускает. wait 0 — не ждать, иначе ждать нового подъёма: прежний не в счёт.
func (ac *AppController) ReconnectCore(wait time.Duration) error {
	b := ac.Backend()
	if b == nil {
		return errors.New("the engine is not ready")
	}
	if ac.coreState() != coreStateConnected {
		if wait == 0 {
			_, err := ac.startCore()
			return err
		}
		return ac.StartCoreWait(wait)
	}
	before := ac.coreStarts()
	ac.noteStartProblem(nil)
	debuglog.InfoLog("core: restart requested, wait %v", wait)
	b.RestartVPN()
	if wait == 0 {
		return nil
	}
	seen := time.Now() // когда ядро ещё работало или запускалось
	for deadline := time.Now().Add(wait); time.Now().Before(deadline); time.Sleep(coreWaitPoll) {
		if ac.StartPhase() != StartIdle {
			seen = time.Now()
			continue
		}
		running := ac.RunningState.IsRunning()
		switch {
		case running && ac.coreStarts() > before:
			return ac.coreSettled()
		case ac.startProblem() != nil:
			return ac.startProblem()
		case running && ac.BackendMode() == BackendClassic:
			seen = time.Now() // ещё останавливается
		case running:
			// Запуск у службы занят самим RestartVPN: кончился без подъёма.
			return errCoreNotStarted
		case time.Since(seen) > coreRestartGap:
			return errCoreNotStarted
		}
	}
	return errCoreWaitTimeout
}

// StopCore останавливает ядро и ждёт до limit: nil — оно не работает и запуск,
// если он шёл, отменён. already — и до вызова не работало.
func (ac *AppController) StopCore(limit time.Duration) (already bool, err error) {
	already = !ac.CoreRunningOrStarting()
	if b := ac.Backend(); b != nil {
		b.StopVPN()
	}
	for deadline := time.Now().Add(limit); ac.CoreRunningOrStarting(); time.Sleep(coreWaitPoll / 2) {
		if time.Now().Before(deadline) {
			continue
		}
		if ac.RunningState.IsRunning() {
			return already, fmt.Errorf("sing-box is still running after %d s: the stop failed or its password prompt is open", int(limit/time.Second))
		}
		return already, errors.New("the start is cancelled but has not finished yet (its password prompt may be open)")
	}
	return already, nil
}

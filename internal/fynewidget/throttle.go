package fynewidget

import (
	"sync"
	"time"
)

// NewThrottled оборачивает fn: вызовы trigger сливаются так, что fn идёт не
// чаще раза в gap и никогда не параллельно себе, а последний сигнал не
// теряется — пришедший во время работы fn запускает её ещё раз. fn зовётся в
// своей горутине. stop гасит отложенный запуск.
//
// Перерисовке по частым событиям внутри fn нужен fyne.DoAndWait: с fyne.Do
// кадры копились бы в очереди, когда UI-поток не успевает.
func NewThrottled(gap time.Duration, fn func()) (trigger func(), stop func()) {
	var (
		mu      sync.Mutex
		last    time.Time
		timer   *time.Timer // отложенный запуск; nil — не ждёт
		running bool
		again   bool // сигнал пришёл, пока fn работала
		stopped bool
		run     func()
	)
	schedule := func() { // под mu
		wait := gap - time.Since(last)
		if wait < 0 {
			wait = 0
		}
		timer = time.AfterFunc(wait, run)
	}
	run = func() {
		mu.Lock()
		timer = nil
		if stopped {
			mu.Unlock()
			return
		}
		running, last = true, time.Now()
		mu.Unlock()
		fn()
		mu.Lock()
		defer mu.Unlock()
		running = false
		if again && !stopped {
			again = false
			schedule()
		}
	}
	trigger = func() {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case stopped || timer != nil:
		case running:
			again = true
		default:
			schedule()
		}
	}
	stop = func() {
		mu.Lock()
		defer mu.Unlock()
		stopped = true
		if timer != nil {
			timer.Stop()
			timer = nil
		}
	}
	return trigger, stop
}

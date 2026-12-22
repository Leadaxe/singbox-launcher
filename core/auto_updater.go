package core

import (
	"sync"
	"time"
)

// autoUpdater — память автообновления: ожидающие повторы и защита от частых
// VPN-событий у подписок (sources) и наборов правил (ruleSets), плашка
// «обновились» (notice). Только в памяти процесса. Что и когда загружать,
// решают auto_update.go, srs_refresh.go и source_update_notice.go.
//
// Нулевое значение готово к работе.
type autoUpdater struct {
	sources  sourceRetries
	ruleSets srsRefreshTracker
	notice   sourceNotice
}

// sourceRetries — повторы загрузки подписок после сбоя (SPEC 052 phase 8).
type sourceRetries struct {
	mu sync.Mutex
	// timers — source.ID → ожидающий повтор. Один на первый сбой подряд;
	// следующая попытка — на часовом обходе или по VPN-событию.
	timers map[string]*time.Timer
	// lastEvent — время последней загрузки источника по VPN-событию.
	lastEvent map[string]time.Time
}

// schedule ставит повтор источника через autoUpdateRetryDelay; прежний
// ожидающий повтор снимается.
func (r *sourceRetries) schedule(sourceID string, retry func()) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.timers == nil {
		r.timers = make(map[string]*time.Timer)
	}
	if existing, ok := r.timers[sourceID]; ok {
		existing.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(autoUpdateRetryDelay, func() {
		// В карте не этот таймер — его отменили или сменили новым, когда он
		// уже сработал (Stop такой не останавливает): загружать не нужно, а
		// чужую запись трогать нельзя.
		r.mu.Lock()
		current := r.timers[sourceID] == timer
		if current {
			delete(r.timers, sourceID)
		}
		r.mu.Unlock()
		if current {
			retry()
		}
	})
	r.timers[sourceID] = timer
}

// cancel снимает ожидающий повтор источника: после удачной загрузки и перед
// ручным обновлением.
func (r *sourceRetries) cancel(sourceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if timer, ok := r.timers[sourceID]; ok {
		timer.Stop()
		delete(r.timers, sourceID)
	}
}

// cancelAll снимает все повторы: перед ручным обновлением всех подписок и при
// завершении приложения.
func (r *sourceRetries) cancelAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, timer := range r.timers {
		timer.Stop()
		delete(r.timers, id)
	}
}

// allowEvent — можно ли загрузить источник по VPN-событию: с прошлой такой
// загрузки прошло не меньше autoUpdateEventCooldown. true отмечает новую.
func (r *sourceRetries) allowEvent(sourceID string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if last, ok := r.lastEvent[sourceID]; ok && now.Sub(last) < autoUpdateEventCooldown {
		return false
	}
	if r.lastEvent == nil {
		r.lastEvent = make(map[string]time.Time)
	}
	r.lastEvent[sourceID] = now
	return true
}

// srsRefreshTracker — неудачи и повтор загрузки наборов правил (SPEC 185).
type srsRefreshTracker struct {
	mu        sync.Mutex
	lastFail  map[string]time.Time // путь файла → время неудачи
	retry     *time.Timer
	lastEvent time.Time
}

func (t *srsRefreshTracker) inBackoff(path string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	at, ok := t.lastFail[path]
	return ok && now.Sub(at) < srsFailureBackoff
}

func (t *srsRefreshTracker) note(path string, failed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !failed {
		delete(t.lastFail, path)
		return
	}
	if t.lastFail == nil {
		t.lastFail = make(map[string]time.Time)
	}
	t.lastFail[path] = time.Now()
}

func (t *srsRefreshTracker) hasFailures() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.lastFail) > 0
}

// schedule ставит один повтор на все наборы; прежний снимается.
func (t *srsRefreshTracker) schedule(retry func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.retry != nil {
		t.retry.Stop()
	}
	t.retry = time.AfterFunc(autoUpdateRetryDelay, retry)
}

// cancel снимает повтор при завершении приложения.
func (t *srsRefreshTracker) cancel() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.retry != nil {
		t.retry.Stop()
		t.retry = nil
	}
}

// allowEvent — как у подписок, одна отметка на все наборы.
func (t *srsRefreshTracker) allowEvent(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.lastEvent) < autoUpdateEventCooldown {
		return false
	}
	t.lastEvent = now
	return true
}

// sourceNotice — плашка «подписки / наборы правил обновились».
type sourceNotice struct {
	mu    sync.Mutex
	value SourceUpdateNotice
}

func (n *sourceNotice) get() SourceUpdateNotice {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.value
}

func (n *sourceNotice) update(change func(*SourceUpdateNotice)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	change(&n.value)
}

// File rebuild_gate.go — очередь сборок config.json.
//
// Сборки идут по одной. Одна из них может встать на вопросе страховки
// «продолжать ли проверку» (SPEC 132 §6.2) и ждать человека сколько угодно:
// диалог легко оставить без ответа, закрыв окно в трей. Остальные такую сборку
// не ждут — получают ErrRebuildAwaitingAnswer.
//
// go1.20-совместимо (Win7-джоба): без slices/maps/min/max/clear.
package core

import (
	"sync"

	"singbox-launcher/internal/locale"
)

// ErrRebuildAwaitingAnswer — config.json не собирался: другая сборка ждёт
// ответа в окне лаунчера. Отметка «конфиг устарел» остаётся, правка попадёт в
// следующую сборку.
var ErrRebuildAwaitingAnswer error = rebuildAwaitingAnswerError{}

type rebuildAwaitingAnswerError struct{}

// Error — текст для человека: его показывают итог обновления подписок и окна.
func (rebuildAwaitingAnswerError) Error() string {
	return locale.T("another config build is waiting for your answer in the launcher window")
}

// rebuildGate — пропуск на сборку. Нулевое значение готово к работе.
type rebuildGate struct {
	mu   sync.Mutex
	busy bool
	// abandoned — для кого идёт сборка: true — запуск ядра, ради которого её
	// начали, отменён. nil — сборка сама по себе (Save, Rebuild), Stop её не
	// касается.
	abandoned func() bool
	// question не nil — идущая сборка ждёт ответа; закрытие отменяет вопрос.
	question chan struct{}
	// wake закрывается при каждой смене состояния: будит ждущих в enter.
	wake chan struct{}
}

// enter ждёт свою очередь. Ошибка — идущая сборка ждёт человека либо запуск
// отменили, пока он стоял в очереди. abandoned — см. rebuildGate.
func (g *rebuildGate) enter(abandoned func() bool) error {
	for {
		if abandoned != nil && abandoned() {
			return errStartCancelled
		}
		g.mu.Lock()
		if g.question != nil {
			g.mu.Unlock()
			return ErrRebuildAwaitingAnswer
		}
		if !g.busy {
			g.busy = true
			g.abandoned = abandoned
			g.mu.Unlock()
			return nil
		}
		if g.wake == nil {
			g.wake = make(chan struct{})
		}
		wake := g.wake
		g.mu.Unlock()
		<-wake
	}
}

func (g *rebuildGate) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.busy = false
	g.abandoned = nil
	g.wakeAll()
}

// ask отмечает, что сборка ждёт ответа. Канал закроется, если ответ больше не
// нужен (startAbandoned); у запуска, отменённого раньше вопроса, он закрыт
// сразу.
func (g *rebuildGate) ask() <-chan struct{} {
	g.mu.Lock()
	question := make(chan struct{})
	g.question = question
	abandoned := g.abandoned
	g.wakeAll()
	g.mu.Unlock()
	// После публикации вопроса: Stop сначала отменяет запуск, потом зовёт
	// startAbandoned — одна из сторон заметит другую.
	if abandoned != nil && abandoned() {
		g.startAbandoned()
	}
	return question
}

func (g *rebuildGate) answered() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.question = nil
}

// startAbandoned — запуск отменён: вопрос его сборки снимается, она получит
// ответ «остановиться», а запуск, стоящий в очереди, проснётся и выйдет.
func (g *rebuildGate) startAbandoned() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.wakeAll()
	if g.question == nil || g.abandoned == nil {
		return
	}
	select {
	case <-g.question: // уже отменён, сборка ещё не успела это заметить
	default:
		close(g.question)
	}
}

// awaitingAnswer — вопрос на экране, ответа нет.
func (g *rebuildGate) awaitingAnswer() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.question != nil
}

// wakeAll — под mu.
func (g *rebuildGate) wakeAll() {
	if g.wake != nil {
		close(g.wake)
		g.wake = nil
	}
}

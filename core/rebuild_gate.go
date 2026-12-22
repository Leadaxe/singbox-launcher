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
	"errors"
	"sync"
)

// ErrRebuildAwaitingAnswer — config.json не собирался: другая сборка ждёт
// ответа в окне лаунчера. Отметка «конфиг устарел» остаётся, правка попадёт в
// следующую сборку.
var ErrRebuildAwaitingAnswer = errors.New("another config build is waiting for your answer in the launcher window")

// rebuildGate — пропуск на сборку. Нулевое значение готово к работе.
type rebuildGate struct {
	mu   sync.Mutex
	busy bool
	// question не nil — идущая сборка ждёт ответа; закрытие отменяет вопрос.
	question chan struct{}
	// wake закрывается при каждой смене состояния: будит ждущих в enter.
	wake chan struct{}
}

// enter ждёт свою очередь. Ошибка — идущая сборка ждёт человека.
func (g *rebuildGate) enter() error {
	for {
		g.mu.Lock()
		if g.question != nil {
			g.mu.Unlock()
			return ErrRebuildAwaitingAnswer
		}
		if !g.busy {
			g.busy = true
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
	g.wakeAll()
}

// ask отмечает, что сборка ждёт ответа. Канал закроется, если ответ больше не
// нужен (cancelQuestion).
func (g *rebuildGate) ask() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.question = make(chan struct{})
	g.wakeAll()
	return g.question
}

func (g *rebuildGate) answered() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.question = nil
}

// cancelQuestion снимает висящий вопрос: сборка получит ответ «остановиться».
func (g *rebuildGate) cancelQuestion() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.question == nil {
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

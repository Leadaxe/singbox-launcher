//go:build darwin || (windows && !386)

package core

import (
	"context"
	"sync"
	"time"
)

// coreGate — работает ли ядро в демоне, по стриму его статуса. Подписки на
// соединения, DNS, tailnet и openconnect ядро отдаёт, только пока работает:
// стоящему ядру повторять их незачем, а запуск — чей бы он ни был — будит их
// сразу, не дожидаясь паузы между попытками.
type coreGate struct {
	mu   sync.Mutex
	open bool
	// gen растёт на каждом открытии, next закрывается на следующем.
	gen  uint64
	next chan struct{}
}

func (g *coreGate) lock() {
	g.mu.Lock()
	if g.next == nil {
		g.next = make(chan struct{})
	}
}

// set — ядро работает или запускается (true); стоит либо связи с демоном нет.
func (g *coreGate) set(open bool) {
	g.lock()
	defer g.mu.Unlock()
	if open && !g.open {
		g.gen++
		close(g.next)
		g.next = make(chan struct{})
	}
	g.open = open
}

// wait ждёт работающего ядра и отдаёт номер открытия для pause; false — конец
// подписки (ctx или stop).
func (g *coreGate) wait(ctx context.Context, stop <-chan struct{}) (uint64, bool) {
	for {
		g.lock()
		open, gen, next := g.open, g.gen, g.next
		g.mu.Unlock()
		if open {
			return gen, ctx.Err() == nil
		}
		select {
		case <-ctx.Done():
			return 0, false
		case <-stop:
			return 0, false
		case <-next:
		}
	}
}

// pause — пауза backoff перед повтором подписки, начатой при открытии seen;
// отдаёт следующую паузу. Ядро с тех пор запустили заново — пауза кончается
// сразу, и отсчёт пауз начинается сначала.
func (g *coreGate) pause(ctx context.Context, stop <-chan struct{}, seen uint64, backoff time.Duration) time.Duration {
	g.lock()
	gen, next := g.gen, g.next
	g.mu.Unlock()
	if gen != seen {
		return time.Second
	}
	timer := time.NewTimer(backoff)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-stop:
	case <-next:
		return time.Second
	case <-timer.C:
	}
	if backoff < 10*time.Second {
		backoff *= 2
	}
	return backoff
}

package core

import "sync"

// LinkInbox держит ссылки, открытые снаружи, пока окно не готово их показать:
// ссылка приходит и до первого кадра (ею запустили лаунчер). Нулевое
// значение готово к работе.
type LinkInbox struct {
	mu      sync.Mutex
	open    func(link string)
	pending []string
}

// Deliver отдаёт ссылку окну или откладывает до Start.
func (b *LinkInbox) Deliver(link string) {
	b.mu.Lock()
	open := b.open
	if open == nil {
		b.pending = append(b.pending, link)
	}
	b.mu.Unlock()
	if open != nil {
		open(link)
	}
}

// Start — окно готово: отложенные ссылки уходят в open, следующие — сразу.
func (b *LinkInbox) Start(open func(link string)) {
	b.mu.Lock()
	b.open = open
	pending := b.pending
	b.pending = nil
	b.mu.Unlock()
	for _, l := range pending {
		open(l)
	}
}

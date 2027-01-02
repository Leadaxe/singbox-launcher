package core

// Прямые соединения узла Tailscale через его detour: пометка у устройств в статусе.
// Что включено, говорит конфиг РАБОТАЮЩЕГО ядра — запись действует после перезапуска.

import (
	"sync"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
)

// directDetourTTL — сколько верить ответу ядра: статус перечитывают при каждой
// перерисовке списка, а меняется конфиг только с запуском ядра.
const directDetourTTL = 15 * time.Second

type directDetourKey struct {
	target TailscaleTarget
	tag    string
}

type directDetourFact struct {
	via    bool
	at     time.Time
	asking bool
}

// directDetourCache — ответы ядра по узлам; нулевое значение готово к работе.
type directDetourCache struct {
	mu    sync.Mutex
	facts map[directDetourKey]directDetourFact
}

// known отдаёт последний ответ; ask — он устарел, и спросить должен вызвавший.
func (c *directDetourCache) known(k directDetourKey, now time.Time) (via, ask bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.facts[k]
	if f.asking || !f.at.IsZero() && now.Sub(f.at) < directDetourTTL {
		return f.via, false
	}
	f.asking = true
	c.put(k, f)
	return f.via, true
}

func (c *directDetourCache) set(k directDetourKey, via bool, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.put(k, directDetourFact{via: via, at: now})
}

func (c *directDetourCache) put(k directDetourKey, f directDetourFact) {
	if c.facts == nil {
		c.facts = map[directDetourKey]directDetourFact{}
	}
	c.facts[k] = f
}

// TailscaleDirectViaDetour — идут ли прямые соединения узла через его detour. Ходит в
// ядро; не ответило — считается, что нет.
func (ac *AppController) TailscaleDirectViaDetour(t TailscaleTarget, tag string) bool {
	running, err := ac.NodeOutboundConfig(t, tag)
	via := err == nil && config.DirectGoesViaDetour(running.Effective)
	ac.directDetour.set(directDetourKey{t, tag}, via, time.Now())
	return via
}

// markViaDetour помечает устройства с прямым путём. wait — можно ждать ответа ядра;
// иначе берётся последний известный, а новый придёт к следующей перерисовке.
func (ac *AppController) markViaDetour(t TailscaleTarget, tag string, st services.TailscaleStatus, wait bool) services.TailscaleStatus {
	if !st.HasDirectPath() {
		return st
	}
	via, ask := ac.directDetour.known(directDetourKey{t, tag}, time.Now())
	if ask && wait {
		via = ac.TailscaleDirectViaDetour(t, tag)
	} else if ask {
		go ac.TailscaleDirectViaDetour(t, tag)
	}
	if !via {
		return st
	}
	return st.DirectViaDetour()
}

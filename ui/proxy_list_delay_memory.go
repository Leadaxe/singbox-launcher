// File proxy_list_delay_memory.go — память замеров списка Servers по паре
// (группа, узел) (SPEC 202).
//
// Ядро держит историю задержек одну на тег узла, а не на группу: авто-группы
// с разными URL проверки перезаписывают её друг за другом, а неудачное
// соединение через авто-группу её стирает (route/conn.go ядра). Поэтому при
// возврате на группу GetGroups мог отдать ноль, и «~219 ms» сменялось на
// «Ping». Лаунчер помнит последние показанные цифры каждой группы сам: свой
// пинг и замер ядра. Только память процесса до выхода, на диск не пишется.
package ui

import (
	"sync"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
)

// groupDelayRec — последняя цифра узла в группе.
type groupDelayRec struct {
	Delay     int64 // >0 — ms, -1 — ошибка своего пинга
	FromCore  bool  // Delay намерило ядро («~»)
	CoreDelay int64
	Err       string // текст ошибки своего пинга
}

var (
	groupDelayMu  sync.Mutex
	groupDelayMem = map[string]map[string]groupDelayRec{}
)

// groupDelayKey — ядро (этот компьютер или машина) и группа: у разных машин
// группы с одним именем — разные.
func groupDelayKey(scope services.ProxyScope, group string) string {
	owner := "local"
	if scope == services.ScopeRemote {
		owner = "remote"
		if id, _, ok := GetLxdRemoteOverride(); ok {
			owner += ":" + id
		}
	}
	return owner + "|" + group
}

// rememberGroupDelay записывает цифру узла; свежая перезаписывает прежнюю.
// Строка без цифры (Delay 0 и нет замера ядра) ничего не стирает.
func rememberGroupDelay(scope services.ProxyScope, group, name string, rec groupDelayRec) {
	if group == "" || name == "" || (rec.Delay == 0 && rec.CoreDelay <= 0) {
		return
	}
	key := groupDelayKey(scope, group)
	groupDelayMu.Lock()
	defer groupDelayMu.Unlock()
	m := groupDelayMem[key]
	if m == nil {
		m = map[string]groupDelayRec{}
		groupDelayMem[key] = m
	}
	m[name] = rec
}

// rememberGroupDelays — снимок показанного списка группы перед уходом с неё.
// lastErr — текст ошибки своего пинга узла (nil — без него).
func rememberGroupDelays(scope services.ProxyScope, group string, list []api.ProxyInfo, lastErr func(name string) string) {
	for _, p := range list {
		rec := groupDelayRec{Delay: p.Delay, FromCore: p.DelayFromCore, CoreDelay: p.CoreDelay}
		if p.Delay == -1 && lastErr != nil {
			rec.Err = lastErr(p.Name)
		}
		rememberGroupDelay(scope, group, p.Name, rec)
	}
}

// recallGroupDelay — запомненная цифра узла в группе.
func recallGroupDelay(scope services.ProxyScope, group, name string) (groupDelayRec, bool) {
	groupDelayMu.Lock()
	defer groupDelayMu.Unlock()
	rec, ok := groupDelayMem[groupDelayKey(scope, group)][name]
	return rec, ok
}

// asProxy — запись в форме строки списка для keepOwnDelay.
func (r groupDelayRec) asProxy() api.ProxyInfo {
	return api.ProxyInfo{Delay: r.Delay, DelayFromCore: r.FromCore, CoreDelay: r.CoreDelay}
}

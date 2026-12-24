// Адрес и транспорт прокси-операций для вкладок Local и Remote: Local говорит
// со своим ядром, Remote — с машиной, выбранной в списке (lxd_remote_override.go).
//
//   - `EffectiveClashAPIConfigIn` — Clash API области (baseURL, token);
//   - `EffectiveProxyTransportIn` — транспорт прокси-операций области;
//   - `CurrentGeneration` — счётчик смен машины: ответ, начатый до смены,
//     отбрасывается;
//   - `OnOverrideChanged` — подписка на смену машины.
package ui

import (
	"sync"
	"sync/atomic"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
)

var (
	// clashConfigGeneration — растёт при каждом выборе и отключении машины.
	// Фоновые запросы вкладки снимают значение на старте и сверяют его в
	// `fyne.Do`: сместилось — ответ устарел и в окно не пишется.
	//
	// Тот же приём, что у `pingAllGeneration` в `proxy_list_panel.go`.
	clashConfigGeneration uint64

	overrideListenersMu sync.RWMutex
	overrideListeners   []func()
)

// OnOverrideChanged — register callback. Goroutine-safe. Несколько листенеров
// поддерживается (порядок вызова не гарантирован semantically; listeners должны
// быть idempotent).
//
// Listeners вызываются за пределами lock'а выбора машины: listener сам вправе
// его читать.
func OnOverrideChanged(cb func()) {
	if cb == nil {
		return
	}
	overrideListenersMu.Lock()
	defer overrideListenersMu.Unlock()
	overrideListeners = append(overrideListeners, cb)
}

// notifyOverrideChanged — internal helper, копирует listener-slice под RLock'ом
// и вызывает каждый колл-бек за пределами lock'а.
func notifyOverrideChanged() {
	overrideListenersMu.RLock()
	cbs := make([]func(), len(overrideListeners))
	copy(cbs, overrideListeners)
	overrideListenersMu.RUnlock()
	for _, cb := range cbs {
		cb()
	}
}

// CurrentGeneration — atomic load для drop-stale check'ов в refresh-goroutine'ах.
//
// Pattern:
//
//	go func() {
//	    gen := ui.CurrentGeneration()
//	    baseURL, token, _, _ := ui.EffectiveClashAPIConfigIn(ac, scope)
//	    result, err := fetch(baseURL, token)
//	    fyne.Do(func() {
//	        if gen != ui.CurrentGeneration() { return } // машину сменили по дороге
//	        renderResult(result, err)
//	    })
//	}()
func CurrentGeneration() uint64 {
	return atomic.LoadUint64(&clashConfigGeneration)
}

// EffectiveClashAPIConfigIn — адрес Clash API области панели.
//
//   - baseURL, token — адрес и секрет;
//   - enabled — операции с прокси доступны;
//   - remote  — область смотрит на выбранную машину.
//
// Выбранная машина lxd (SPEC 097) — свойство вкладки Remote. Вкладка Local
// всегда говорит с локальным ядром: без этого подключение к удалённой машине
// уводило локальную панель на пустой baseURL, и «Тест» падал с
// `unsupported protocol scheme ""`.
func EffectiveClashAPIConfigIn(ac *core.AppController, scope services.ProxyScope) (baseURL, token string, enabled, remote bool) {
	if scope == services.ScopeLocal {
		if ac == nil || ac.APIService == nil {
			return "", "", false, false
		}
		if base, tok, ok := ac.DaemonClashEndpoint(); ok {
			return base, tok, true, false
		}
		base, tok, en := ac.APIService.GetClashAPIConfig()
		return base, tok, en, false
	}
	// SPEC 097: удалённый демон lxd управляется по gRPC — Clash-адреса у него
	// нет. Возвращаем enabled=true с пустым baseURL: это гейт доступности
	// вкладки, а сами запросы всё равно идут через EffectiveProxyTransportIn.
	// Без этого Servers оставался бы выключенным при живом gRPC-подключении.
	if _, _, ok := GetLxdRemoteOverride(); ok {
		return "", "", true, true
	}
	if ac == nil || ac.APIService == nil {
		return "", "", false, false
	}
	// Бэкенд может переопределять Clash-адрес своего ядра. Сегодня
	// DaemonBackend всегда отвечает ok=false (Clash вырезан из daemon-конфига,
	// всё по gRPC) — ветка остаётся швом на случай бэкенда, у которого Clash
	// живёт на собственном адресе, а не по config.json.
	if base, tok, ok := ac.DaemonClashEndpoint(); ok {
		return base, tok, true, false
	}
	base, tok, en := ac.APIService.GetClashAPIConfig()
	return base, tok, en, false
}

// EffectiveProxyTransportIn — транспорт для конкретной области. Оба пути
// читают источники напрямую, а не APIService.TransportOverride(): его
// содержимое меняется по вкладкам главного окна (на Local — свой движок, на
// Remote — выбранная машина), и вызов с чужой вкладки получал бы чужое ядро.
//
// ScopeLocal — всегда своё ядро (core.LocalProxyTransport): транспорт
// удалённой машины сюда не попадает никогда.
//
// ScopeRemote, по приоритету:
//  1. выбранная машина lxd (SPEC 097) — из её выбора: у remote-конфига Clash
//     API нет by design, и HTTP-путь дал бы гарантированно нерабочее
//     подключение;
//  2. gRPC-транспорт своего бэкенда (daemon-режим);
//  3. Clash API своего ядра по config.json.
//
// Всегда возвращает готовый транспорт: при выключенном clash_api это
// ClashTransport с пустым baseURL — запрос завершится ошибкой соединения.
func EffectiveProxyTransportIn(ac *core.AppController, scope services.ProxyScope) services.ProxyTransport {
	if scope == services.ScopeLocal {
		return ac.LocalProxyTransport()
	}
	if t := lxdOverrideTransportOrNil(); t != nil {
		return t
	}
	if t, ok := ac.OwnDaemonTransport(); ok {
		return t
	}
	baseURL, token, _, _ := EffectiveClashAPIConfigIn(ac, scope)
	return services.NewClashTransport(baseURL, token)
}

// nodeWindowTarget — ядро, которое описывает окно узла, открытое из области
// scope. У Remote окно привязано к машине, выбранной при открытии (как
// вкладка Network): её id в цели, и после смены выбора команды окна в другую
// машину не уходят — отвечают «not available». Remote без выбранной машины
// ни к какому ядру не привязан: пустой id значил бы «выбранная сейчас», и
// окно поехало бы за чужим выбором; bound=false.
func nodeWindowTarget(scope services.ProxyScope) (target core.CoreTarget, bound bool) {
	if scope != services.ScopeRemote {
		return core.CoreIn(scope), true
	}
	id, _, ok := GetLxdRemoteOverride()
	if !ok || id == "" {
		return core.CoreTarget{Scope: services.ScopeRemote}, false
	}
	return core.CoreTarget{Scope: services.ScopeRemote, MachineID: id}, true
}

// proxyTransportFor — транспорт ядра цели окна узла. Local — своё ядро;
// Remote с машиной — только эта машина (ok=false, если выбор сменили).
func proxyTransportFor(ac *core.AppController, t core.CoreTarget) (services.ProxyTransport, bool) {
	if t.Scope != services.ScopeRemote {
		return EffectiveProxyTransportIn(ac, t.Scope), true
	}
	if t.MachineID == "" {
		return nil, false
	}
	tr, ok := lxdOverrideTransportForID(t.MachineID)
	if !ok {
		return nil, false
	}
	return tr, true
}

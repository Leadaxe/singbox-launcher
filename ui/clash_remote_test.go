package ui

import (
	"testing"

	"singbox-launcher/core/services"
)

func resetOverrideListenersForTest() {
	// Иначе тесты «протекают» друг в друга через listeners.
	overrideListenersMu.Lock()
	overrideListeners = nil
	overrideListenersMu.Unlock()
}

// Отключение машины меняет поколение и зовёт подписчиков: по поколению
// отбрасываются ответы прежней машины, подписчики перерисовывают вкладку.
func TestClearMachineBumpsGenerationAndNotifies(t *testing.T) {
	resetOverrideListenersForTest()
	defer resetOverrideListenersForTest()
	calls := 0
	OnOverrideChanged(func() { calls++ })

	before := CurrentGeneration()
	ClearLxdRemoteOverride(nil)
	mid := CurrentGeneration()
	ClearLxdRemoteOverride(nil)
	if after := CurrentGeneration(); mid <= before || after <= mid {
		t.Errorf("поколение не растёт: %d → %d → %d", before, mid, after)
	}
	if calls != 2 {
		t.Errorf("подписчик вызван %d раз, ждали 2", calls)
	}
}

// Без контроллера адреса нет, но и паники нет.
func TestEffectiveClashAPIConfigIn_NilAC(t *testing.T) {
	for _, scope := range []services.ProxyScope{services.ScopeLocal, services.ScopeRemote} {
		base, tok, en, rem := EffectiveClashAPIConfigIn(nil, scope)
		if base != "" || tok != "" || en || rem {
			t.Errorf("%v: ждали пустой адрес, получено (%q,%q,%v,%v)", scope, base, tok, en, rem)
		}
	}
}

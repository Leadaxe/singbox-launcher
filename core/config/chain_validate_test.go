// File chain_validate_test.go — проверки состава цепочки (SPEC 110, фаза 4).
package config

import (
	"testing"

	"singbox-launcher/core/config/configtypes"
)

func TestChainNestedConflict(t *testing.T) {
	chains := map[string]bool{"inner": true}
	// Позиция 0 — единственная разрешённая для вложенной цепочки.
	ok := &configtypes.SourceChain{Hops: []string{"inner", "node-a"}}
	if got := ChainNestedConflict(ok, chains); len(got) != 0 {
		t.Errorf("вложенная цепочка первой позицией признана конфликтом: %v", got)
	}
	bad := &configtypes.SourceChain{Hops: []string{"node-a", "inner"}}
	if got := ChainNestedConflict(bad, chains); len(got) != 1 || got[0] != "inner" {
		t.Errorf("конфликт = %v, ожидали [inner]", got)
	}
}

func TestChainInternalTag(t *testing.T) {
	// Формат ядра — `<tag>#<index>` (protocol/chain/chain.go:135).
	for _, tag := range []string{"my-chain#0", "my-chain#12", "a#1"} {
		if !ChainInternalTag(tag) {
			t.Errorf("%q не опознан как внутренний тег звена", tag)
		}
	}
	for _, tag := range []string{"", "#0", "my-chain#", "my-chain#a", "my-chain", "vpn ①"} {
		if ChainInternalTag(tag) {
			t.Errorf("%q ошибочно опознан как внутренний тег", tag)
		}
	}
}

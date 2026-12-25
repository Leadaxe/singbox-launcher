// File group_mode.go — режим отбора узла в группе: знак и слово для подписи.
//
// go1.20-совместимо (Win7-джоба).
package business

import (
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// GroupModeLabel — знак (icons.Mark…) и подпись режима urltest по телу группы
// (SPEC 195: обе пары имён ядра, «держать» = fastest + tolerance:false). Одна
// на список серверов, превью, Sources и выбор цели правила. Незнакомый режим
// показывается как есть.
func GroupModeLabel(raw string, tolerance interface{}) (mark, mode string) {
	switch configtypes.URLTestGroupModeKind(raw, tolerance) {
	case configtypes.GroupModeKindBalancer:
		return icons.MarkBalancer, locale.T("balancer")
	case configtypes.GroupModeKindHold:
		return icons.MarkHold, locale.T("hold")
	case configtypes.GroupModeKindOrdered:
		return icons.MarkFailover, locale.T("failover")
	case configtypes.GroupModeKindFastest:
		return icons.MarkFastest, locale.T("fastest")
	}
	return icons.MarkFastest, raw
}

// File group_now.go — что выбрано в группе работающего ядра.
package core

import (
	"strings"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
)

// GroupNowDirect — выбран ли сейчас в группе прямой выход, вглубь вложенных групп.
// machineID пуст — ядро этого компьютера. Ходит в ядро: не из потока окна. Ядро не
// работает, не отвечает или группы не знает — false.
func (ac *AppController) GroupNowDirect(machineID, group string) bool {
	if ac == nil || strings.TrimSpace(group) == "" {
		return false
	}
	if machineID == "" {
		if !ac.RunningState.IsRunning() {
			return false
		}
		return groupNowDirect(services.GroupLookup(ac.LocalProxyTransport()), group)
	}
	if ac.FileService == nil {
		return false
	}
	t, err := services.NewRemoteRegistry(ac.FileService.Layout.Data).Transport(machineID)
	if err != nil {
		return false
	}
	defer func() { _ = t.Close() }()
	return groupNowDirect(services.GroupLookup(t), group)
}

func groupNowDirect(lookup func(string) ([]api.ProxyInfo, string, error), group string) bool {
	for depth := 0; depth < 16; depth++ {
		rows, now, err := lookup(group)
		if err != nil || now == "" {
			return false
		}
		group = ""
		for i := range rows {
			if rows[i].Name != now {
				continue
			}
			if strings.EqualFold(rows[i].ClashType, "direct") {
				return true
			}
			if rows[i].Now != "" {
				group = now
			}
			break
		}
		if group == "" {
			return false
		}
	}
	return false
}

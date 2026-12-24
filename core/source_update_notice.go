// File source_update_notice.go — плашка «обновились подписки / наборы правил»
// на вкладке ядра (решение владельца 09.12.2026, образец — L×Box 801).
//
// Плашку поднимает только автообновление (старт, heartbeat, повтор,
// VPN-событие) и только при реальном изменении: у подписки сменился состав
// узлов, у набора правил заменён файл. Провал загрузки и тот же ответ не
// поднимают ничего. Ручное обновление показывает свой итог в панели
// обновления и плашку не трогает.
//
// Плашка живёт в памяти: закрывается крестиком, а также сама
// при старте VPN — обновление тогда уже применено.
package core

import (
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// SourceUpdateNotice — что показывает плашка.
type SourceUpdateNotice struct {
	// Subscriptions — у какой-то подписки сменился состав узлов.
	Subscriptions bool
	// Servers — серверов во включённых подписках на момент последнего
	// такого обновления.
	Servers int
	// RuleSets — заменён файл какого-то набора правил.
	RuleSets bool
}

// Visible — есть что показывать.
func (n SourceUpdateNotice) Visible() bool {
	return n.Subscriptions || n.RuleSets
}

// SourceUpdateNotice — снимок плашки.
func (ac *AppController) SourceUpdateNotice() SourceUpdateNotice {
	return ac.autoUpdate.notice.get()
}

// DismissSourceUpdateNotice — убрать плашку (крестик, нажатие, старт VPN).
func (ac *AppController) DismissSourceUpdateNotice() {
	was := false
	ac.autoUpdate.notice.update(func(n *SourceUpdateNotice) {
		was = n.Visible()
		*n = SourceUpdateNotice{}
	})
	if was {
		ac.fireSourceUpdateNotice()
	}
}

// noteSubscriptionsUpdated — автообновление сменило состав узлов подписки.
func (ac *AppController) noteSubscriptionsUpdated() {
	servers := ac.enabledSubscriptionServers()
	ac.autoUpdate.notice.update(func(n *SourceUpdateNotice) {
		n.Subscriptions = true
		n.Servers = servers
	})
	debuglog.InfoLog("Auto-update: subscriptions updated, %d servers — notice shown", servers)
	ac.fireSourceUpdateNotice()
}

// noteRuleSetsUpdated — автообновление заменило файл набора правил.
func (ac *AppController) noteRuleSetsUpdated() {
	ac.autoUpdate.notice.update(func(n *SourceUpdateNotice) { n.RuleSets = true })
	debuglog.InfoLog("Auto-update: rule sets updated — notice shown")
	ac.fireSourceUpdateNotice()
}

func (ac *AppController) fireSourceUpdateNotice() {
	if f := ac.OnSourceUpdateNotice; f != nil {
		f()
	}
}

// enabledSubscriptionServers — серверов во включённых подписках (записи,
// которые разобрать не удалось, не считаются).
func (ac *AppController) enabledSubscriptionServers() int {
	if ac.FileService == nil {
		return 0
	}
	s, err := state.Load(platform.GetWizardStatePath(ac.FileService.Layout.Data))
	if err != nil || s == nil {
		return 0
	}
	n := 0
	for i := range s.Sources {
		src := &s.Sources[i]
		if src.Kind != state.SourceKindSubscription || !src.Enabled {
			continue
		}
		for j := range src.Nodes {
			if !src.Nodes[j].IsUnsupported() {
				n++
			}
		}
	}
	return n
}

// File source_update_banner.go — «подписки / наборы правил обновились» в блоке
// сообщений (решение владельца 09.12.2026, образец — L×Box 801). Что поднимает и
// что гасит запись — core/source_update_notice.go.
package ui

import (
	"fyne.io/fyne/v2"

	"singbox-launcher/core"
	"singbox-launcher/internal/locale"
)

// watchSourceUpdates держит запись в блоке: сообщение, а не предупреждение.
func watchSourceUpdates(ac *core.AppController, board *noticeBoard) {
	refresh := func() {
		text := sourceUpdateText(ac.SourceUpdateNotice())
		if text == "" {
			board.Set(noticeSources)
			return
		}
		board.Set(noticeSources, boardNotice{Title: text, Hide: ac.DismissSourceUpdateNotice})
	}
	ac.OnSourceUpdateNotice = func() { fyne.Do(refresh) }
	refresh()
}

// sourceUpdateText — текст записи; пусто — показывать нечего.
func sourceUpdateText(n core.SourceUpdateNotice) string {
	switch {
	case n.Subscriptions && n.RuleSets:
		return locale.Tf("Subscriptions and rule sets updated: %d servers", n.Servers)
	case n.Subscriptions:
		return locale.Tf("Subscriptions updated: %d servers", n.Servers)
	case n.RuleSets:
		return locale.T("Rule sets updated")
	}
	return ""
}

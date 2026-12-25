// File source_update_banner.go — синяя плашка «подписки / наборы правил
// обновились» на вкладке ядра (решение владельца 09.12.2026, образец —
// L×Box 801). Что поднимает и что гасит плашку — core/source_update_notice.go.
package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// sourceUpdateBanner — строка плашки с крестиком.
type sourceUpdateBanner struct {
	ac    *core.AppController
	box   *fyne.Container
	label *widget.Label
}

func newSourceUpdateBanner(ac *core.AppController) *sourceUpdateBanner {
	b := &sourceUpdateBanner{ac: ac}
	b.label = widget.NewLabel("")
	b.label.Importance = widget.HighImportance
	b.label.Wrapping = fyne.TextWrapWord
	closeBtn := fynewidget.NewIconButton(theme.CancelIcon(), locale.T("Close"), func() {
		ac.DismissSourceUpdateNotice()
	})
	closeBtn.Importance = widget.LowImportance
	b.box = container.NewVBox(container.NewBorder(nil, nil, nil, closeBtn, b.label), widget.NewSeparator())
	b.box.Hide()
	ac.OnSourceUpdateNotice = func() { fyne.Do(b.refresh) }
	b.refresh()
	return b
}

// sourceUpdateText — текст плашки; пусто — показывать нечего.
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

// refresh — перерисовать по снимку. Только UI-поток.
func (b *sourceUpdateBanner) refresh() {
	text := sourceUpdateText(b.ac.SourceUpdateNotice())
	// Container.Show/Hide окно не перерисовывают: без Refresh строка не
	// появлялась до следующей перерисовки вкладки.
	if text == "" {
		b.box.Hide()
		b.box.Refresh()
		return
	}
	b.label.SetText(text)
	b.box.Show()
	b.box.Refresh()
}

// File core_dashboard_subs_status.go — ход и итог обновления подписок: строка
// под Configurator (SPEC 052).
//
//   - идёт: что делается сейчас и полоса хода;
//   - итог: ✓ или ✗, текст и ×; сам уходит через subsToastTTL.
package ui

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// subsToastTTL — сколько финальный (success/error) тост висит до
// автоскрытия (или до клика на ×). Промежуточный (in-progress) toast
// не имеет TTL — он живёт до перехода в final state.
const subsToastTTL = 20 * time.Second

// createSubsStatusBlock — место хода и итога; пустого на экране нет.
func (tab *CoreDashboardTab) createSubsStatusBlock() fyne.CanvasObject {
	tab.subsToastBox = container.NewStack()
	tab.subsToastBox.Hide()
	return tab.subsToastBox
}

// setSubsToastInProgress — обновление идёт: text — что делается, done — 0…1.
func (tab *CoreDashboardTab) setSubsToastInProgress(text string, done float64) {
	if tab.subsToastBox == nil {
		return
	}
	if tab.subsToastTimer != nil {
		tab.subsToastTimer.Stop()
		tab.subsToastTimer = nil
	}
	tab.parserProgressBar.SetValue(done)
	tab.parserProgressBar.Show()
	note := fynewidget.NewNote(text)
	note.SizeName = theme.SizeNameCaptionText
	tab.showSubs(container.NewVBox(note, tab.parserProgressBar))
}

func (tab *CoreDashboardTab) showSubs(content fyne.CanvasObject) {
	tab.subsToastBox.Objects = []fyne.CanvasObject{fynewidget.SettingsContent(content)}
	tab.subsToastBox.Show()
	tab.subsToastBox.Refresh()
}

// setSubsToastResult — финальный статус: success → зелёная ✓, иначе
// красная ✗. Кнопка × закрывает немедленно. Auto-hide через subsToastTTL.
func (tab *CoreDashboardTab) setSubsToastResult(message string, success bool) {
	if tab.subsToastBox == nil {
		return
	}
	if tab.subsToastTimer != nil {
		tab.subsToastTimer.Stop()
		tab.subsToastTimer = nil
	}

	var icon fyne.CanvasObject
	if success {
		icon = fynewidget.NewIcon(icons.OK)
	} else {
		icon = fynewidget.NewIcon(icons.Error)
	}

	msg := widget.NewLabel(message)
	msg.Wrapping = fyne.TextWrapWord

	closeBtn := fynewidget.NewIconButton(theme.CancelIcon(), locale.T("Close"), func() {
		tab.hideSubsToast()
	})
	closeBtn.Importance = widget.LowImportance

	// Прячем progress bar — финальное состояние не нуждается в нём.
	tab.parserProgressBar.Hide()

	body := container.NewBorder(nil, nil, icon, closeBtn, msg)
	tab.showSubs(body)

	tab.subsToastTimer = time.AfterFunc(subsToastTTL, func() {
		fyne.Do(func() { tab.hideSubsToast() })
	})
}

// hideSubsToast — закрывает toast (×-клик или auto-hide TTL).
func (tab *CoreDashboardTab) hideSubsToast() {
	if tab.subsToastBox == nil {
		return
	}
	if tab.subsToastTimer != nil {
		tab.subsToastTimer.Stop()
		tab.subsToastTimer = nil
	}
	tab.subsToastBox.Objects = nil
	tab.subsToastBox.Hide()
	tab.subsToastBox.Refresh()
}

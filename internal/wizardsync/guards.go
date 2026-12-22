// Package wizardsync содержит чистую логику синхронизации визарда GUI→модель без импорта Fyne,
// чтобы юнит-тесты не тянули GL/CGO. Риск: затереть модель пустыми виджетами до завершения первого
// applyWizardWidgetsFromModel или до того, как Select отразит загруженный state.
package wizardsync

import "strings"

// GuiTextAwaitingProgrammaticFill: пустой Entry/strategy до WizardWidgetsReady при непустой модели —
// это «ещё не SetText/SetSelected», а не очистка пользователем.
func GuiTextAwaitingProgrammaticFill(ready bool, widgetText, modelText string) bool {
	return !ready && strings.TrimSpace(widgetText) == "" && strings.TrimSpace(modelText) != ""
}

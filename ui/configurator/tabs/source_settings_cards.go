package tabs

import (
	"fyne.io/fyne/v2"

	"singbox-launcher/internal/fynewidget"
)

// sourceFieldWidth — поля вкладки Settings окна источника одной ширины.
const sourceFieldWidth float32 = 300

// sourceFieldRow — строка с полем справа.
func sourceFieldRow(name string, field fyne.CanvasObject) *fynewidget.SettingsRow {
	return fynewidget.NewSettingsRow(name, "", fynewidget.FixedWidth(sourceFieldWidth, field))
}

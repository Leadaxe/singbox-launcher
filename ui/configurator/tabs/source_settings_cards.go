package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
)

// sourceFieldWidth — поля вкладки Settings окна источника одной ширины.
const sourceFieldWidth float32 = 300

// sourceFieldRow — строка с полем справа.
func sourceFieldRow(name string, field fyne.CanvasObject) *fynewidget.SettingsRow {
	return fynewidget.NewSettingsRow(name, "", fynewidget.FixedWidth(sourceFieldWidth, field))
}

// sourceCards — содержимое, которое уже собрано из блоков и в блок не
// заворачивается.
type sourceCards struct{ inner fyne.Layout }

func (c sourceCards) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	c.inner.Layout(objects, size)
}

func (c sourceCards) MinSize(objects []fyne.CanvasObject) fyne.Size { return c.inner.MinSize(objects) }

func newSourceCards(inner fyne.Layout, objects ...fyne.CanvasObject) *fyne.Container {
	return container.New(sourceCards{inner}, objects...)
}

// sourceSettingsCards собирает вкладку Settings в блоки: разделитель кончает
// блок, строки ложатся в него как есть, остальное — содержимым во всю ширину.
func sourceSettingsCards(objects []fyne.CanvasObject) []fyne.CanvasObject {
	var out, rows []fyne.CanvasObject
	flush := func() {
		if len(rows) > 0 {
			out = append(out, fynewidget.NewSettingsBlock("", rows...))
			rows = nil
		}
	}
	for _, o := range objects {
		switch o := o.(type) {
		case *widget.Separator:
			flush()
		case *fynewidget.SettingsBlock:
			flush()
			out = append(out, o)
		case *fynewidget.SettingsRow:
			rows = append(rows, o)
		case *fyne.Container:
			if _, ready := o.Layout.(sourceCards); ready {
				flush()
				out = append(out, o)
				continue
			}
			rows = append(rows, fynewidget.SettingsContent(o))
		default:
			rows = append(rows, fynewidget.SettingsContent(o))
		}
	}
	flush()
	return out
}

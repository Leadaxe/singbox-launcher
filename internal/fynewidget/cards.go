package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// cards — содержимое, которое уже собрано из блоков: Cards его не заворачивает.
type cards struct{ inner fyne.Layout }

func (c cards) Layout(objects []fyne.CanvasObject, size fyne.Size) { c.inner.Layout(objects, size) }

func (c cards) MinSize(objects []fyne.CanvasObject) fyne.Size { return c.inner.MinSize(objects) }

// CardsLayout — столбец блоков с просветом между ними.
func CardsLayout() fyne.Layout { return layout.NewCustomPaddedVBoxLayout(theme.InnerPadding()) }

// NewCards — блоки столбцом.
func NewCards(blocks ...fyne.CanvasObject) *fyne.Container {
	return container.New(cards{CardsLayout()}, blocks...)
}

// AsCards — один объект, внутри которого уже блоки (например, под слоем колеса).
func AsCards(o fyne.CanvasObject) *fyne.Container {
	return container.New(cards{layout.NewStackLayout()}, o)
}

// GroupCards собирает содержимое формы в блоки: разделитель кончает блок,
// SettingsRow ложится в него строкой, готовые блоки остаются собой, остальное
// — содержимым во всю ширину.
func GroupCards(objects []fyne.CanvasObject) []fyne.CanvasObject {
	var out, rows []fyne.CanvasObject
	flush := func() {
		if len(rows) > 0 {
			out = append(out, NewSettingsBlock("", rows...))
			rows = nil
		}
	}
	for _, o := range objects {
		switch o := o.(type) {
		case *widget.Separator:
			flush()
		case *SettingsBlock:
			flush()
			out = append(out, o)
		case *SettingsRow:
			rows = append(rows, o)
		case *fyne.Container:
			switch o.Layout.(type) {
			case cards:
				flush()
				out = append(out, o)
			case settingsContentLayout:
				rows = append(rows, o)
			default:
				rows = append(rows, SettingsContent(o))
			}
		default:
			rows = append(rows, SettingsContent(o))
		}
	}
	flush()
	return out
}

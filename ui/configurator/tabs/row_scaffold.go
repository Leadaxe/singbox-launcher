package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// rowList собирает строки одного списка вкладок Rules, DNS и Mixins. Что
// написано в строке и что делают её кнопки, решает построитель строки; здесь
// то, что у всех одинаково: выделение, меню правой кнопки, ручка порядка.
type rowList struct {
	rows      []fyne.CanvasObject
	selection *fynewidget.RowSelection
	group     *fynewidget.DragReorderGroup
}

// add кладёт строку элемента key. slot — место в порядке списка, -1 — строка в
// порядке не участвует; группе нужны все строки, и те, что сами не двигаются.
func (l *rowList) add(row *fynewidget.ListRow, key interface{}, slot int, movable bool) {
	if slot >= 0 && l.group != nil {
		if movable {
			grip := fynewidget.NewDragHandle(l.group, slot, nil)
			grip.SetToolTip(locale.T("Drag to reorder"))
			row.SetGrip(grip)
		}
		l.group.Register(slot, row)
	}
	l.selection.Add(row, key)
	l.rows = append(l.rows, row)
}

// addBlock кладёт строки, которые переставляют только вместе: ручка — у head.
func (l *rowList) addBlock(head *fynewidget.ListRow, rows []fyne.CanvasObject, slot int, movable bool) {
	// Своя рамка внутри общего списка: видно, что строки вставлены целиком.
	block := container.NewPadded(fynewidget.NewFramedPanel(
		container.New(layout.NewCustomPaddedVBoxLayout(0), append([]fyne.CanvasObject{head}, rows...)...)))
	if slot >= 0 && l.group != nil {
		if movable {
			grip := fynewidget.NewDragHandle(l.group, slot, nil)
			grip.SetToolTip(locale.T("Drag to reorder"))
			head.SetGrip(grip)
		}
		l.group.Register(slot, block)
	}
	l.selection.Add(head, "block")
	l.rows = append(l.rows, block)
}

// block — строки на общем фоне; без строк — пояснение empty.
func (l *rowList) block(empty string) fyne.CanvasObject {
	if len(l.rows) == 0 {
		return fynewidget.NewNote(empty)
	}
	return fynewidget.NewSettingsBlock("", l.rows...)
}

// showRows ставит в место списка новый блок вместо прежнего.
func showRows(place *fyne.Container, block fyne.CanvasObject) {
	place.RemoveAll()
	place.Add(block)
}

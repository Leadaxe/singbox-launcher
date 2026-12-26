package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/icons"
)

// FoldBlock — блок, строки которого открывает нажатие на его первую строку.
type FoldBlock struct {
	Block *SettingsBlock // что ставят в окно
	arrow *widget.Icon
	rows  []fyne.CanvasObject
	open  bool
}

// NewFoldBlock собирает закрытый блок.
func NewFoldBlock(title string, rows ...fyne.CanvasObject) *FoldBlock {
	b := &FoldBlock{arrow: widget.NewIcon(icons.ChevronDown), rows: rows}
	head := NewSettingsRow(title, "", b.arrow)
	head.OnTapped = func() { b.SetOpen(!b.open) }
	b.Block = NewSettingsBlock("", append([]fyne.CanvasObject{head}, rows...)...)
	for _, row := range rows {
		row.Hide()
	}
	return b
}

// SetOpen открывает или закрывает блок.
func (b *FoldBlock) SetOpen(open bool) {
	b.open = open
	icon := icons.ChevronDown
	if open {
		icon = icons.ChevronUp
	}
	b.arrow.SetResource(icon)
	for _, row := range b.rows {
		if open {
			row.Show()
		} else {
			row.Hide()
		}
	}
	b.Block.Refresh()
}

// IsOpen — открыт ли блок.
func (b *FoldBlock) IsOpen() bool { return b.open }

// NewWideRow — строка с полем под именем во всю ширину.
func NewWideRow(name, note string, field fyne.CanvasObject) *SettingsRow {
	r := NewSettingsRow(name, note, nil)
	r.SetWide(field)
	return r
}

package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/icons"
)

// FoldBlock — блок, строки которого открывает нажатие на его первую строку.
type FoldBlock struct {
	Block *SettingsBlock // что ставят в окно
	// OnOpen — блок открыли нажатием.
	OnOpen func()

	head  *SettingsRow
	arrow *widget.Icon
	rows  []fyne.CanvasObject
	open  bool
}

// NewFoldBlock собирает закрытый блок.
func NewFoldBlock(title string, rows ...fyne.CanvasObject) *FoldBlock {
	b := &FoldBlock{arrow: widget.NewIcon(icons.ChevronDown), rows: rows}
	b.head = NewSettingsRow(title, "", b.arrow)
	b.head.OnTapped = func() {
		b.SetOpen(!b.open)
		if b.open && b.OnOpen != nil {
			b.OnOpen()
		}
	}
	b.Block = NewSettingsBlock("", append([]fyne.CanvasObject{b.head}, rows...)...)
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

// SetTitle меняет слова первой строки.
func (b *FoldBlock) SetTitle(title string) {
	if b.head.Name.Text != title {
		b.head.Name.SetText(title)
		b.Block.Refresh()
	}
}

// IsOpen — открыт ли блок.
func (b *FoldBlock) IsOpen() bool { return b.open }

// NewWideRow — строка с полем под именем во всю ширину.
func NewWideRow(name, note string, field fyne.CanvasObject) *SettingsRow {
	r := NewSettingsRow(name, note, nil)
	r.SetWide(field)
	return r
}

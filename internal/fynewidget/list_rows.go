// File list_rows.go — общее для списков из ListRow: выделенная строка, меню
// правой кнопки, строка подробностей.
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"unicode"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// RowSelection — выделенная строка списка: одна или ни одной. Список
// пересобирают целиком, поэтому выделение помнит ключ элемента, а не строку.
type RowSelection struct {
	// Key — ключ выделенного элемента; nil — ничего не выделено.
	Key interface{}

	row  *ListRow
	rows map[interface{}]*ListRow
}

// Add подключает строку элемента key: нажатие выделяет её, правая кнопка
// выделяет и открывает меню с действиями строки.
func (s *RowSelection) Add(row *ListRow, key interface{}) {
	if s.rows == nil {
		s.rows = make(map[interface{}]*ListRow)
	}
	s.rows[key] = row
	row.Selected = key != nil && s.Key == key
	if row.Selected {
		s.row = row
	}
	row.OnTapped = func(fyne.KeyModifier) { s.choose(row, key) }
	row.OnSecondary = func(e *fyne.PointEvent) {
		s.choose(row, key)
		row.ShowMenu(e.AbsolutePosition)
	}
}

// Select выделяет строку элемента key, если она есть в списке.
func (s *RowSelection) Select(key interface{}) {
	if row := s.rows[key]; row != nil {
		s.choose(row, key)
	}
}

func (s *RowSelection) choose(row *ListRow, key interface{}) {
	s.Key = key
	if s.row != nil && s.row != row && s.row.Selected {
		s.row.Selected = false
		s.row.Refresh()
	}
	s.row = row
	if !row.Selected {
		row.Selected = true
		row.Refresh()
	}
}

// ShowMenu — меню с теми же действиями, что у кнопок строки.
func (r *ListRow) ShowMenu(at fyne.Position) {
	var items []*fyne.MenuItem
	for _, b := range r.actions {
		if b.Unavailable {
			continue
		}
		text := b.MenuText
		if text == "" {
			text = b.Text
		}
		if text == "" {
			text = b.ToolTip()
		}
		item := fyne.NewMenuItem(text, b.OnTapped)
		item.Icon, item.Disabled = b.Icon, b.Disabled()
		items = append(items, item)
	}
	c := fyne.CurrentApp().Driver().CanvasForObject(r)
	if len(items) == 0 || c == nil {
		return
	}
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items...), c, at)
}

// RowDetails собирает строку подробностей: ListRow.SetDetails(d...).
type RowDetails []RowPart

// Data — значение как есть: адрес, имя, список.
func (d *RowDetails) Data(text string) {
	if text != "" {
		*d = append(*d, RowPart{Text: text})
	}
}

// Words — слова интерфейса; первые в строке идут с большой буквы.
func (d *RowDetails) Words(text string) { d.Part(RowPart{Text: text}) }

// Part — слова со своим цветом, нажатием или подсказкой.
func (d *RowDetails) Part(p RowPart) {
	if p.Text == "" {
		return
	}
	if len(*d) == 0 {
		first, n := utf8.DecodeRuneInString(p.Text)
		p.Text = string(unicode.ToUpper(first)) + p.Text[n:]
	}
	*d = append(*d, p)
}

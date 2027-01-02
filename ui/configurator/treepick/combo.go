package treepick

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
)

// Combo — поле, в котором печатают своё значение, а стрелка открывает список готовых:
// с разделами, пометками и пояснениями, чего widget.SelectEntry не умеет. Список стоит
// под полем, а когда там мало места — над ним, и самого поля не закрывает.
type Combo struct {
	Entry *widget.Entry
	// Rows — строки на момент открытия.
	Rows func() []Row
	// Selected — ключ строки с галкой; nil — текст поля.
	Selected func() string
	// OnPick — выбрана строка; nil — её ключ становится текстом поля.
	OnPick func(key string)

	pop *widget.PopUp
}

// comboGap — отступ списка от поля и от края окна.
const comboGap = 4

// comboEnough — под полем хватает места: длинный список прокручивается там, а не
// закрывает строки над полем.
const comboEnough = 200

// NewCombo собирает поле со списком rows.
func NewCombo(rows func() []Row) *Combo {
	c := &Combo{Entry: widget.NewEntry(), Rows: rows}
	arrow := widget.NewButtonWithIcon("", theme.Icon(theme.IconNameArrowDropDown), c.open)
	arrow.Importance = widget.LowImportance
	c.Entry.ActionItem = arrow
	return c
}

// TextRows — строки из одних значений.
func TextRows(values []string) []Row {
	rows := make([]Row, 0, len(values))
	for _, v := range values {
		rows = append(rows, Row{Key: v, Text: v})
	}
	return rows
}

func (c *Combo) open() {
	cnv := fyne.CurrentApp().Driver().CanvasForObject(c.Entry)
	rows := c.Rows()
	if cnv == nil || len(rows) == 0 {
		return
	}
	selected := c.Entry.Text
	if c.Selected != nil {
		selected = c.Selected()
	}
	list := newRowList(rows, selected, func(key string) {
		c.pop.Hide()
		if c.OnPick != nil {
			c.OnPick(key)
		} else {
			c.Entry.SetText(key)
		}
	})
	c.pop = widget.NewPopUp(list, cnv)
	at := fyne.CurrentApp().Driver().AbsolutePositionForObject(c.Entry)
	pos, size := comboPlace(at, c.Entry.Size(), rowsSize(list, rows), cnv.Size())
	c.pop.ShowAtPosition(pos)
	c.pop.Resize(size)
	for i, row := range rows {
		if !row.Header && row.Key == selected {
			list.ScrollTo(i)
		}
	}
}

// comboPlace — место списка want у поля field в окне: правые края совпадают, высота — по
// той стороне, где список помещается.
func comboPlace(at fyne.Position, field, want, window fyne.Size) (fyne.Position, fyne.Size) {
	width := want.Width
	if width < field.Width {
		width = field.Width
	}
	if limit := window.Width - 2*comboGap; width > limit {
		width = limit
	}
	x := at.X + field.Width - width
	if x < comboGap {
		x = comboGap
	}
	top, below, above := at.Y+field.Height, window.Height-at.Y-field.Height-comboGap, at.Y-comboGap
	height := want.Height
	if height > below && below < comboEnough && above > below {
		if height > above {
			height = above
		}
		return fyne.NewPos(x, at.Y-height), fyne.NewSize(width, height)
	}
	if height > below {
		height = below
	}
	return fyne.NewPos(x, top), fyne.NewSize(width, height)
}

// rowsSize — размер, при котором все строки видны целиком.
func rowsSize(list *widget.List, rows []Row) fyne.Size {
	item, pad := list.CreateItem().MinSize(), theme.Padding()
	badge, width := newBadge().MinSize().Width, float32(0)
	measure := func(s string, bold bool) float32 {
		return fyne.MeasureText(s, theme.TextSize(), fyne.TextStyle{Bold: bold}).Width
	}
	for _, r := range rows {
		w := item.Width + measure(r.Text, r.Header) + measure(r.Detail, false)
		if r.Badge != "" {
			w += badge + measure(r.Badge, false)
		}
		if w > width {
			width = w
		}
	}
	n := float32(len(rows))
	return fyne.NewSize(width+4*pad+2*theme.InnerPadding(), n*item.Height+(n-1)*pad+2*pad) // с полями попапа
}

// With — поле с кнопками справа.
func (c *Combo) With(buttons ...fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil, container.NewHBox(buttons...), c.Entry)
}

// SetError показывает под строкой, чем набранное не годится; "" — прежнее пояснение.
func SetError(row *fynewidget.SettingsRow, why, note string) {
	imp := widget.LowImportance
	if why != "" {
		imp, note = widget.DangerImportance, why
	}
	if row.Note.Importance != imp {
		row.Note.Importance = imp
		row.Note.Refresh()
	}
	row.SetNote(note)
}

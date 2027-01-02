package treepick

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/uitheme"
)

// Row — строка списка поля Combo (адрес и порт сервера WARP).
type Row struct {
	// Header — заголовок раздела: не выбирается.
	Header bool
	Key    string
	Text   string
	// Badge — короткая пометка за текстом.
	Badge string
	// Detail — пояснение справа.
	Detail string
}

// newRowList — список rows; выбор отдаёт ключ строки.
func newRowList(rows []Row, selected string, pick func(key string)) *widget.List {
	list := widget.NewList(
		func() int { return len(rows) },
		func() fyne.CanvasObject {
			_, check := SmallIcon(nil)
			detail := fynewidget.NewLabel("")
			detail.Importance = widget.LowImportance
			return container.NewBorder(nil, nil, check, detail,
				container.NewHBox(fynewidget.NewLabel(""), container.NewCenter(newBadge())))
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(rows) {
				return
			}
			row, c := rows[id], obj.(*fyne.Container)
			center := c.Objects[0].(*fyne.Container)
			text, badge := center.Objects[0].(*fynewidget.Label), center.Objects[1].(*fyne.Container)
			text.TextStyle = fyne.TextStyle{}
			if row.Header {
				text.TextStyle = uitheme.Heading
			}
			text.SetText(row.Text)
			badge.Objects[0].(*fyne.Container).Objects[1].(*fyne.Container).Objects[0].(*canvas.Text).Text = row.Badge
			badge.Hidden = row.Badge == ""
			c.Objects[1].(*fyne.Container).Hidden = row.Header
			check := c.Objects[1].(*fyne.Container).Objects[0].(*fyne.Container).Objects[0].(*fynewidget.Icon)
			check.SetResource(nil)
			if !row.Header && row.Key == selected {
				check.SetResource(Check)
			}
			c.Objects[2].(*fynewidget.Label).SetText(row.Detail)
			center.Refresh()
			c.Refresh()
		},
	)
	list.OnSelected = func(id widget.ListItemID) {
		list.Unselect(id)
		if id >= 0 && id < len(rows) && !rows[id].Header {
			pick(rows[id].Key)
		}
	}
	return list
}

// newBadge — пометка в рамке.
func newBadge() *fyne.Container {
	back := canvas.NewRectangle(color.Transparent)
	back.StrokeColor, back.StrokeWidth = theme.Color(theme.ColorNamePrimary), 1
	back.CornerRadius = 4
	text := canvas.NewText("", theme.Color(theme.ColorNamePrimary))
	text.TextSize = theme.CaptionTextSize()
	return container.NewStack(back, container.New(badgePadding{}, text))
}

type badgePadding struct{}

func (badgePadding) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize().AddWidthHeight(10, 2)
}

func (badgePadding) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Move(fyne.NewPos(5, 1))
	objects[0].Resize(size.SubtractWidthHeight(10, 2))
}

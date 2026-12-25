// File text_line.go — строка списка из надписей и значков вперемешку:
// «имя [замок] пресет [карандаш]».
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

// rowIconSize — сторона значка внутри строки текста: чуть мельче значка
// кнопки, чтобы пометка не спорила с именем.
func rowIconSize() float32 { return theme.IconInlineSize() * 0.8 }

// RowIcon — значок-пометка для NewTextLine.
func RowIcon(icon fyne.Resource) fyne.CanvasObject {
	img := canvas.NewImageFromResource(icon)
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSquareSize(rowIconSize()))
	return img
}

// NewTextLine ставит объекты подряд, как слова одной строки. Не хватило ширины —
// надписи ужимаются с последней, значки остаются видны целиком; у надписей
// должна быть включена обрезка (Truncation).
func NewTextLine(objects ...fyne.CanvasObject) *fyne.Container {
	return container.New(textLineLayout{}, objects...)
}

type textLineLayout struct{}

// lineText — текст и стиль надписи; ok=false — это не надпись.
func lineText(o fyne.CanvasObject) (text string, style fyne.TextStyle, ok bool) {
	switch l := o.(type) {
	case *ttwidget.Label:
		return l.Text, l.TextStyle, true
	case *TipLabel:
		return l.Text, l.TextStyle, true
	case *Label:
		return l.Text, l.TextStyle, true
	case *widget.Label:
		return l.Text, l.TextStyle, true
	}
	return "", fyne.TextStyle{}, false
}

// lineItem — место одного видимого объекта строки.
type lineItem struct {
	obj    fyne.CanvasObject
	gap    float32 // отступ слева; у надписи после значка — отрицательный
	width  float32
	min    float32
	isText bool
}

// items — видимые объекты с желаемой шириной и сумма вместе с отступами.
func (textLineLayout) items(objects []fyne.CanvasObject) (items []lineItem, total float32) {
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		text, style, isText := lineText(o)
		it := lineItem{obj: o, isText: isText, min: o.MinSize().Width}
		it.width = it.min
		if isText {
			// Точка запаса: на ширине впритык Label уже обрезает конец.
			it.width = fyne.MeasureText(text, theme.TextSize(), style).Width + 2*theme.InnerPadding() + 1
		}
		switch first := len(items) == 0; {
		case first && !isText:
			it.gap = theme.Padding()
		case !first && isText && !items[len(items)-1].isText:
			it.gap = -theme.Padding()
		case !first && !isText && !items[len(items)-1].isText:
			it.gap = theme.Padding()
		}
		total += it.gap + it.width
		items = append(items, it)
	}
	return items, total
}

func (l textLineLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	items, _ := l.items(objects)
	var size fyne.Size
	for _, it := range items {
		size.Width += it.gap + it.min
		size.Height = fyne.Max(size.Height, it.obj.MinSize().Height)
	}
	return size
}

func (l textLineLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	items, total := l.items(objects)
	if n := len(items); n > 0 && items[n-1].isText && total < size.Width {
		items[n-1].width += size.Width - total
	}
	for i := len(items) - 1; i >= 0 && total > size.Width; i-- {
		if !items[i].isText {
			continue
		}
		w := fyne.Max(items[i].min, items[i].width-(total-size.Width))
		total -= items[i].width - w
		items[i].width = w
	}
	var x float32
	for _, it := range items {
		x += it.gap
		height := size.Height
		if !it.isText {
			height = fyne.Min(height, it.obj.MinSize().Height)
		}
		it.obj.Resize(fyne.NewSize(it.width, height))
		it.obj.Move(fyne.NewPos(x, (size.Height-height)/2))
		x += it.width
	}
}

// CaptionPart — часть мелкой подписи под строкой списка: значок и текст.
type CaptionPart struct {
	Icon fyne.Resource // nil — без значка
	Tip  string        // подсказка у значка
	Text string
}

// NewCaptionLine — мелкая приглушённая подпись из частей: «[часы] 5m ago
// [диск] 30 GB».
func NewCaptionLine(parts []CaptionPart) fyne.CanvasObject {
	size := theme.CaptionTextSize()
	line := container.New(layout.NewCustomPaddedHBoxLayout(theme.Padding()))
	for i, p := range parts {
		if i > 0 {
			line.Add(newFixedSpacer(theme.Padding(), 0))
		}
		if p.Icon != nil {
			line.Add(tipIcon(p.Icon, p.Tip, size+2))
		}
		if p.Text != "" {
			text := canvas.NewText(p.Text, theme.Color(theme.ColorNamePlaceHolder))
			text.TextSize = size
			line.Add(text)
		}
	}
	return line
}

// tipIcon — значок со стороной side и подсказкой tip; пусто — без подсказки.
func tipIcon(icon fyne.Resource, tip string, side float32) fyne.CanvasObject {
	if tip == "" {
		img := canvas.NewImageFromResource(icon)
		img.FillMode = canvas.ImageFillContain
		img.SetMinSize(fyne.NewSquareSize(side))
		return img
	}
	i := ttwidget.NewIcon(icon)
	i.SetToolTip(tip)
	return container.NewGridWrap(fyne.NewSquareSize(side), i)
}

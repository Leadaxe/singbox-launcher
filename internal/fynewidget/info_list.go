package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// infoKeyShare — доля ширины, больше которой колонка имён не занимает.
const infoKeyShare = 0.4

// InfoList — сведения только для чтения: приглушённые имена одной колонкой,
// справа значения, их можно выделить и скопировать.
type InfoList struct{ box *fyne.Container }

// NewInfoList — пустой список.
func NewInfoList() *InfoList { return &InfoList{container.New(&infoListLayout{})} }

// NewInfoBlock — список внутри блока с заголовком.
func NewInfoBlock(title string) (*SettingsBlock, *InfoList) {
	l := NewInfoList()
	return NewSettingsBlock(title, SettingsContent(l.box)), l
}

// Object — объект для раскладки.
func (l *InfoList) Object() *fyne.Container { return l.box }

// Add добавляет строку и отдаёт её значение; пустое показано прочерком.
func (l *InfoList) Add(key, value string) *widget.Label {
	if value == "" {
		value = "—"
	}
	v := widget.NewLabel(value)
	v.Selectable = true
	v.Wrapping = fyne.TextWrapBreak
	l.AddObject(key, v)
	return v
}

// AddObject — строка со своим значением.
func (l *InfoList) AddObject(key string, value fyne.CanvasObject) {
	k := NewNote(key)
	l.box.Objects = append(l.box.Objects, k, value)
}

type infoListLayout struct{ width float32 }

// overlap — поля двух соседних надписей накладываются.
func (*infoListLayout) overlap() float32 { return theme.InnerPadding() }

func (l *infoListLayout) keyWidth(objects []fyne.CanvasObject, width float32) float32 {
	var w float32
	for i := 0; i+1 < len(objects); i += 2 {
		if k := objects[i].(*Label); k.Visible() {
			w = fyne.Max(w, fyne.MeasureText(k.Text, theme.TextSize(), k.TextStyle).Width)
		}
	}
	w += 2*theme.InnerPadding() + 2
	if width > 0 {
		w = fyne.Min(w, width*infoKeyShare)
	}
	return w
}

func (l *infoListLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var h, value float32
	for i := 0; i+1 < len(objects); i += 2 {
		if !objects[i+1].Visible() {
			continue
		}
		v := objects[i+1].MinSize()
		value = fyne.Max(value, v.Width)
		h += fyne.Max(objects[i].MinSize().Height, v.Height) - l.overlap()
	}
	return fyne.NewSize(fyne.Min(l.keyWidth(objects, 0), 120)+value, fyne.Max(h-l.overlap(), 0))
}

func (l *infoListLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	x, y := -theme.InnerPadding(), -theme.InnerPadding()
	key := l.keyWidth(objects, size.Width)
	for i := 0; i+1 < len(objects); i += 2 {
		k, v := objects[i], objects[i+1]
		if !v.Visible() {
			k.Hide()
			continue
		}
		width := size.Width - x - key
		k.Resize(fyne.NewSize(key, k.Size().Height))
		v.Resize(fyne.NewSize(width, v.Size().Height))
		h := fyne.Max(k.MinSize().Height, v.MinSize().Height) // уже при новой ширине
		k.Move(fyne.NewPos(x, y))
		k.Resize(fyne.NewSize(key, h))
		v.Move(fyne.NewPos(x+key, y))
		v.Resize(fyne.NewSize(width, h))
		y += h - l.overlap()
	}
}

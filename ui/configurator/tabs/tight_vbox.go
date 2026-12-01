package tabs

import (
	"fyne.io/fyne/v2"
)

// tightVBox — вертикальная компоновка без theme.Padding между элементами.
// Используется для title/subtitle строк source-row, чтобы они визуально
// "прилипали" друг к другу (стандартный VBox даёт ~12px воздуха).
type tightVBox struct {
	// pullFirst — на сколько вторая строка подтянута к первой. Первая строка
	// (заголовок с галкой и кнопками) выше своего текста, и подстрока под ней
	// иначе висит с зазором; остальные строки идут вплотную, как прежде.
	pullFirst float32
}

func (l tightVBox) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var w, h float32
	visible := 0
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		if ms.Width > w {
			w = ms.Width
		}
		h += ms.Height
		visible++
	}
	if visible > 1 {
		h -= l.pullFirst
	}
	return fyne.NewSize(w, h)
}

func (l tightVBox) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	var y float32
	first := true
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		o.Resize(fyne.NewSize(size.Width, ms.Height))
		o.Move(fyne.NewPos(0, y))
		y += ms.Height
		if first {
			y -= l.pullFirst
			first = false
		}
	}
}

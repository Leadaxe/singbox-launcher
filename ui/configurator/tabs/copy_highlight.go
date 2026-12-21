// File copy_highlight.go — оранжевая подсветка строки свежей копии после
// «Duplicate» (решение владельца 21.12.2026: вместо всплывающего окна —
// уведомление системы и подсветка нового узла на 3,5 секунды: 1,5 с сжатие, 2 с угасание).
//
// Одно место на все списки, где копия может появиться: корень Sources,
// состав папки в том же списке и Preview окна источника. Подсветка — это
// состояние «какая строка и до какого момента», а не флаг на виджете:
// списки пересобираются целиком (и не раз за одну мутацию), и строка,
// построенная заново до начала угасания, обязана подсветиться снова.
package tabs

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

const copyHighlightDuration = 1500 * time.Millisecond

// Подсветка — оранжевая (цвет предупреждения темы, 50 %) тень по нижнему краю строки, градиент снизу вверх на
// copyHighlightShadow пикселей (владелец 21.12.2026: «тень снизу вверх
// градиентом»; 5 px читались линией, поэтому 16). В конце она плавно гаснет за copyHighlightFade.
const (
	copyHighlightShadow = 16
	// За 1,5 с тень сжимается с 16 до 5 px, потом 2 с гаснет — всего 3,5 с (владелец 21.12.2026).
	copyHighlightShadowEnd = 5
	copyHighlightShrink    = 1500 * time.Millisecond
	copyHighlightAlpha     = 0x80
	copyHighlightFade      = 2 * time.Second
)

// copyHighlightKey — адрес строки копии: scope — ULID папки, в составе
// которой лежит копия; пусто — корень Sources. name — сырой тег узла.
type copyHighlightKey struct {
	scope string
	name  string
}

// copyHL — текущая подсветка. Живёт только на UI-потоке: ставит её обработчик
// меню, снимает таймер через fyne.Do.
var copyHL struct {
	key   copyHighlightKey
	until time.Time
	// gen — номер подсветки: таймер прежней копии не гасит более новую.
	gen uint64
	// started — момент начала: толщина тени считается от него, так что и
	// строка, построенная посреди сжатия, получает текущую толщину.
	started time.Time
	// rects — заливки, показанные под текущей подсветкой (в том числе в
	// переиспользуемых строках widget.List); по истечении гасятся все.
	rects []*fyne.Container
	// fading — рамки прежней копии, которые ещё гаснут.
	fading []*fyne.Container
	// scrollPending / row — строку копии надо показать прокруткой один раз,
	// на первой пересборке списка, где она построена.
	scrollPending bool
	row           fyne.CanvasObject
}

// startCopyHighlight включает подсветку копии. Звать ДО пересборки списков:
// строки, построенные после, подсвечиваются сами.
func startCopyHighlight(key copyHighlightKey) {
	if key.name == "" {
		return
	}
	hideCopyHighlightRects()
	copyHL.gen++
	gen := copyHL.gen
	copyHL.key = key
	copyHL.until = time.Now().Add(copyHighlightDuration)
	copyHL.started = time.Now()
	shrink := fyne.NewAnimation(copyHighlightShrink, func(float32) {
		if gen != copyHL.gen {
			return
		}
		for _, l := range copyHL.rects {
			sizeCopyHighlight(l)
		}
	})
	shrink.Curve = fyne.AnimationLinear // кривая — в copyHighlightHeight
	shrink.Start()
	copyHL.scrollPending = true
	copyHL.row = nil
	time.AfterFunc(copyHighlightDuration, func() {
		fyne.Do(func() { endCopyHighlight(gen) })
	})
}

func endCopyHighlight(gen uint64) {
	if gen != copyHL.gen {
		return
	}
	copyHL.key = copyHighlightKey{}
	copyHL.scrollPending = false
	copyHL.row = nil
	rects := copyHL.rects
	copyHL.fading = rects
	fadeOutCopyHighlight(rects, gen)
}

// fadeOutCopyHighlight плавно гасит рамки; новая подсветка (другой gen)
// обрывает угасание прежней, чтобы не трогать уже чужие строки.
func fadeOutCopyHighlight(rects []*fyne.Container, gen uint64) {
	if len(rects) == 0 {
		return
	}
	a := fyne.NewAnimation(copyHighlightFade, func(f float32) {
		k := 1 - f
		if gen != copyHL.gen {
			return // новая подсветка уже погасила эти рамки и могла взять их строки
		}
		for _, l := range rects {
			paintCopyHighlight(l, uint8(float32(copyHighlightAlpha)*k))
			if f >= 1 {
				l.Hide()
			}
		}
	})
	a.Curve = fyne.AnimationEaseOut
	a.Start()
}

func hideCopyHighlightRects() {
	for _, r := range append(copyHL.rects, copyHL.fading...) {
		r.Hide()
		r.Refresh()
	}
	copyHL.rects = nil
	copyHL.fading = nil
}

// copyHighlightActive — строка с этим адресом сейчас подсвечена.
func copyHighlightActive(key copyHighlightKey) bool {
	return key.name != "" && key == copyHL.key && time.Now().Before(copyHL.until)
}

func copyHighlightColor(alpha uint8) color.Color {
	r, g, b, _ := theme.Color(theme.ColorNameWarning).RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: alpha}
}

// newCopyHighlightRect — слой тени под строкой, скрытый до setCopyHighlight:
// градиент прижат к нижнему краю строки.
func newCopyHighlightRect() *fyne.Container {
	g := canvas.NewVerticalGradient(color.Transparent, color.Transparent)
	g.SetMinSize(fyne.NewSize(0, copyHighlightShadow))
	c := container.NewBorder(nil, g, nil, nil)
	c.Hide()
	return c
}

// copyHighlightHeight — толщина тени сейчас: 16 → 5 px за copyHighlightShrink.
func copyHighlightHeight() float32 {
	f := float32(time.Since(copyHL.started)) / float32(copyHighlightShrink)
	if f > 1 {
		f = 1
	}
	if f < 0 {
		f = 0
	}
	f = 1 - (1-f)*(1-f) // ease-out
	return copyHighlightShadow - (copyHighlightShadow-copyHighlightShadowEnd)*f
}

// sizeCopyHighlight подгоняет толщину тени слоя под текущий момент.
func sizeCopyHighlight(l *fyne.Container) {
	if l == nil || len(l.Objects) == 0 {
		return
	}
	if g, ok := l.Objects[0].(*canvas.LinearGradient); ok {
		g.SetMinSize(fyne.NewSize(0, copyHighlightHeight()))
		l.Refresh()
	}
}

// paintCopyHighlight красит тень слоя: сверху прозрачно, снизу оранжевый alpha.
func paintCopyHighlight(l *fyne.Container, alpha uint8) {
	if l == nil || len(l.Objects) == 0 {
		return
	}
	g, ok := l.Objects[0].(*canvas.LinearGradient)
	if !ok {
		return
	}
	g.SetMinSize(fyne.NewSize(0, copyHighlightHeight()))
	g.StartColor = copyHighlightColor(0)
	g.EndColor = copyHighlightColor(alpha)
	g.Refresh()
}

// setCopyHighlight показывает или гасит заливку строки по её адресу. Для
// переиспользуемых строк widget.List зовётся на каждой привязке.
func setCopyHighlight(r *fyne.Container, key copyHighlightKey) {
	if r == nil {
		return
	}
	if copyHighlightActive(key) {
		paintCopyHighlight(r, copyHighlightAlpha)
		r.Show()
		copyHL.rects = append(copyHL.rects, r)
	} else {
		r.Hide()
	}
	r.Refresh()
}

// withCopyHighlight подкладывает заливку под содержимое строки, если строка —
// подсвеченная копия; иначе возвращает содержимое как есть.
func withCopyHighlight(content fyne.CanvasObject, key copyHighlightKey) fyne.CanvasObject {
	if !copyHighlightActive(key) {
		return content
	}
	r := newCopyHighlightRect()
	setCopyHighlight(r, key)
	return container.NewStack(r, content)
}

// markCopyHighlightRow запоминает строку списка (прямого потомка VBox
// списка), которую надо показать прокруткой.
func markCopyHighlightRow(row fyne.CanvasObject, key copyHighlightKey) {
	if copyHL.scrollPending && copyHighlightActive(key) {
		copyHL.row = row
	}
}

// scrollCopyHighlightIntoView докручивает список до строки копии, если она
// построена в этом наборе строк и не видна целиком. Один раз на копию.
func scrollCopyHighlightIntoView(box *fyne.Container, scroll *container.Scroll) {
	row := copyHL.row
	if !copyHL.scrollPending || row == nil || box == nil || scroll == nil {
		return
	}
	found := false
	for _, o := range box.Objects {
		if o == row {
			found = true
			break
		}
	}
	if !found {
		return
	}
	copyHL.scrollPending = false
	copyHL.row = nil
	view := scroll.Size().Height
	if view <= 0 {
		return
	}
	y := rowOffsetInBox(box, row)
	h := row.MinSize().Height
	top := scroll.Offset.Y
	switch {
	case y < top:
		scroll.ScrollToOffset(fyne.NewPos(0, y))
	case y+h > top+view:
		scroll.ScrollToOffset(fyne.NewPos(0, y+h-view))
	}
}

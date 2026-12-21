// File copy_highlight.go — оранжевая подсветка строки свежей копии после
// «Duplicate» (решение владельца 21.12.2026: вместо всплывающего окна —
// уведомление системы и подсветка нового узла на 3,5 секунды: 1,5 с сжатие, 2 с угасание).
// Тот же приём — на всё, что пользователь добавляет: узлы по ссылке, подписки,
// папки, цепочки, группы (решение владельца 21.12.2026: «прием запомнить как
// для новых узлов»). Тогда новых строк бывает много — подсвечиваются все,
// прокрутка — к первой.
//
// Включает подсветку только подписка на событие новых строк onNewRows
// (new_rows.go): ни места добавления, ни Duplicate её не зовут.
//
// Одно место на все списки, где новая строка может появиться: корень Sources,
// состав папки в том же списке и Preview окна источника. Подсветка — это
// состояние «какая строка и до какого момента», а не флаг на виджете:
// списки пересобираются целиком (и не раз за одну мутацию), и строка,
// построенная заново до начала угасания, обязана подсветиться снова.
//
// Отсчёт 3,5 с идёт с момента, когда окно со строками в фокусе (владелец
// 21.12.2026): до того тень полной высоты и не гаснет (copy_highlight_focus.go).
package tabs

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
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

// Подсветка — единственный подписчик события новых строк (new_rows.go):
// места добавления её не зовут, список сам сообщает, что в нём появилось.
func init() {
	onNewRows(func(keys []rowKey) { startCopyHighlight(keys...) })
}

// copyHL — текущая подсветка. Живёт только на UI-потоке: ставит её событие
// onNewRows, снимает таймер через fyne.Do.
var copyHL struct {
	// keys — все подсвеченные строки одной операции (пачка узлов по ссылке).
	keys  map[rowKey]bool
	until time.Time
	// recent — ключи последней подсветки; живут и в угасании, чтобы второе
	// добавление в пределах 3,5 с не погасило первое, а подсветило оба.
	recent map[rowKey]bool
	// gen — номер подсветки: таймер прежней копии не гасит более новую.
	gen uint64
	// started — момент начала: толщина тени считается от него, так что и
	// строка, построенная посреди сжатия, получает текущую толщину.
	started time.Time
	// waiting — отсчёт ещё не начат: окно со строками не в фокусе
	// (pollCopyHighlightFocus). Тень полной высоты, не гаснет. waitSince —
	// с какого момента ждём.
	waiting   bool
	waitSince time.Time
	// rects — заливки, показанные под текущей подсветкой (в том числе в
	// переиспользуемых строках widget.List); по истечении гасятся все.
	rects []*fyne.Container
	// fading — рамки прежней копии, которые ещё гаснут.
	fading []*fyne.Container
	// scrollPending / row — строку копии надо показать прокруткой один раз,
	// на первой пересборке списка, где она построена. Новых строк несколько —
	// row первая из них в порядке постройки (сверху вниз).
	scrollPending bool
	row           fyne.CanvasObject
	// listScrolledGen — подсветка, к строке которой уже прокручен
	// виртуальный список (Preview окна источника).
	listScrolledGen uint64
}

// startCopyHighlight включает подсветку строк keys; строки, построенные
// после, подсвечиваются сами. Строки прошлой подсветки, ещё не погасшие,
// подсвечиваются заново вместе с новыми. Без единого годного ключа ничего не
// делает и текущую подсветку не трогает.
func startCopyHighlight(keys ...rowKey) {
	set := make(map[rowKey]bool, len(keys))
	for _, k := range keys {
		if k.valid() {
			set[k] = true
		}
	}
	if len(set) == 0 {
		return
	}
	if copyHL.waiting || time.Since(copyHL.started) < copyHighlightShrink+copyHighlightFade {
		for k := range copyHL.recent {
			set[k] = true
		}
	}
	copyHL.recent = set
	hideCopyHighlightRects()
	copyHL.gen++
	gen := copyHL.gen
	copyHL.keys = set
	copyHL.scrollPending = true
	copyHL.row = nil
	// Отсчёт — с момента, когда окно со строками в фокусе (владелец
	// 21.12.2026): новые строки могли появиться, пока пользователь в окне
	// Add WARP или в другом приложении. До того тень полной высоты.
	copyHL.waiting = true
	copyHL.waitSince = time.Now()
	fyne.Do(func() { pollCopyHighlightFocus(gen) })
}

// copyHighlightFocusPoll — шаг опроса фокуса окна, пока подсветка ждёт.
const copyHighlightFocusPoll = 150 * time.Millisecond

// copyHighlightFocusMaxWait — дольше не ждать: строки так и не построены
// (список закрыт) — опрос не должен жить вечно.
const copyHighlightFocusMaxWait = 30 * time.Minute

// pollCopyHighlightFocus запускает отсчёт подсветки gen, как только окно с её
// строками в фокусе; иначе проверяет снова через copyHighlightFocusPoll.
// Новая подсветка (другой gen) или её конец опрос прекращают.
func pollCopyHighlightFocus(gen uint64) {
	if gen != copyHL.gen || !copyHL.waiting {
		return
	}
	if copyHighlightFocused() || time.Since(copyHL.waitSince) > copyHighlightFocusMaxWait {
		beginCopyHighlightCountdown(gen)
		return
	}
	scheduleCopyHighlightPoll(func() { pollCopyHighlightFocus(gen) })
}

// scheduleCopyHighlightPoll — следующий шаг опроса на UI-потоке через
// copyHighlightFocusPoll. Подменяется в тестах (без фонового таймера).
var scheduleCopyHighlightPoll = func(f func()) {
	time.AfterFunc(copyHighlightFocusPoll, func() { fyne.Do(f) })
}

// beginCopyHighlightCountdown — начало отсчёта: 1,5 с сжатие, потом угасание.
func beginCopyHighlightCountdown(gen uint64) {
	if gen != copyHL.gen || !copyHL.waiting {
		return
	}
	copyHL.waiting = false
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
	time.AfterFunc(copyHighlightDuration, func() {
		fyne.Do(func() { endCopyHighlight(gen) })
	})
}

func endCopyHighlight(gen uint64) {
	if gen != copyHL.gen {
		return
	}
	copyHL.keys = nil
	copyHL.waiting = false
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

// copyHighlightActive — строка с одним из этих адресов сейчас подсвечена
// (у строки корня их два: тег узла и ULID источника).
func copyHighlightActive(keys ...rowKey) bool {
	if len(copyHL.keys) == 0 || (!copyHL.waiting && !time.Now().Before(copyHL.until)) {
		return false
	}
	for _, k := range keys {
		if k.valid() && copyHL.keys[k] {
			return true
		}
	}
	return false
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
	if copyHL.waiting {
		return copyHighlightShadow
	}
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
func setCopyHighlight(r *fyne.Container, keys ...rowKey) {
	if r == nil {
		return
	}
	if copyHighlightActive(keys...) {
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
func withCopyHighlight(content fyne.CanvasObject, keys ...rowKey) fyne.CanvasObject {
	if !copyHighlightActive(keys...) {
		return content
	}
	r := newCopyHighlightRect()
	setCopyHighlight(r, keys...)
	return container.NewStack(r, content)
}

// beginCopyHighlightRows — начало пересборки списка: строка прошлой
// сборки для прокрутки больше не годится.
func beginCopyHighlightRows() {
	copyHL.row = nil
}

// markCopyHighlightRow запоминает строку списка (прямого потомка VBox
// списка), которую надо показать прокруткой: первую подсвеченную в сборке.
func markCopyHighlightRow(row fyne.CanvasObject, keys ...rowKey) {
	if copyHL.scrollPending && copyHL.row == nil && copyHighlightActive(keys...) {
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
	case y+h > top+view && len(copyHL.keys) > 1:
		// Новых строк пачка: первая встаёт к верху, под ней видны следующие.
		scroll.ScrollToOffset(fyne.NewPos(0, y))
	case y+h > top+view:
		scroll.ScrollToOffset(fyne.NewPos(0, y+h-view))
	}
}

// firstCopyHighlightIndex — индекс первой подсвеченной строки из n (адрес
// строки i — keyAt(i)); -1, если подсвеченной нет.
func firstCopyHighlightIndex(n int, keyAt func(int) rowKey) int {
	for i := 0; i < n; i++ {
		if copyHighlightActive(keyAt(i)) {
			return i
		}
	}
	return -1
}

// scrollListToCopyHighlight прокручивает виртуальный список к первой
// подсвеченной строке — один раз на подсветку: список пересобирается не раз
// за мутацию, и каждая пересборка не должна дёргать прокрутку заново.
func scrollListToCopyHighlight(list *widget.List, n int, keyAt func(int) rowKey) {
	if list == nil || copyHL.listScrolledGen == copyHL.gen {
		return
	}
	i := firstCopyHighlightIndex(n, keyAt)
	if i < 0 {
		return
	}
	copyHL.listScrolledGen = copyHL.gen
	list.ScrollTo(i)
}

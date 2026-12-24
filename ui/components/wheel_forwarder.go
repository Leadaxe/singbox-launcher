package components

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// WheelThrough отдаёт колесо мыши прокрутке формы там, где его иначе забрало
// бы поле ввода.
//
// Зачем: Fyne отдаёт событие колеса самому верхнему Scrollable под курсором, а
// у каждого widget.Entry внутри есть свой Scroll — даже у однострочного. Над
// полем ввода колесо уходило в это поле и форму не двигало.
//
// Как: строка формы оборачивается Wrap — поверх неё ложится невидимый слой,
// который сам Scrollable и передаёт событие прокрутке формы. Клики, фокус,
// наведение и курсор слой не трогает: Fyne ищет получателя по интерфейсу, а
// слой реализует только fyne.Scrollable. Выпадающие списки — отдельное дерево
// overlay, на них слой не действует.
//
// У строки с многострочным полем слой условный (WrapWhile): пока текст поля
// помещается целиком, слой включён и колесо двигает форму; когда строк больше,
// чем видно, слой убирается, и колесо листает само поле.
type WheelThrough struct {
	scroll *container.Scroll
}

// NewWheelThrough — пустая связка; прокрутку задаёт SetScroll, когда она
// создана (строки формы строятся раньше неё).
func NewWheelThrough() *WheelThrough { return &WheelThrough{} }

// SetScroll задаёт прокрутку, которой достаётся колесо.
func (t *WheelThrough) SetScroll(s *container.Scroll) { t.scroll = s }

// Wrap кладёт поверх obj слой, отдающий колесо прокрутке формы.
func (t *WheelThrough) Wrap(obj fyne.CanvasObject) fyne.CanvasObject {
	layer := &wheelLayer{owner: t}
	layer.ExtendBaseWidget(layer)
	return container.NewStack(obj, layer)
}

// WrapWhile — как Wrap, но слой действует, только пока active() истинно.
// Возвращённую функцию вызывают после каждого изменения, от которого зависит
// active: она включает или убирает слой.
func (t *WheelThrough) WrapWhile(obj fyne.CanvasObject, active func() bool) (fyne.CanvasObject, func()) {
	layer := &wheelLayer{owner: t}
	layer.ExtendBaseWidget(layer)
	update := func() {
		if active() {
			layer.Show()
		} else {
			layer.Hide()
		}
	}
	update()
	return container.NewStack(obj, layer), update
}

// WrapMultiline — WrapWhile для строки obj с многострочным полем e: слой
// действует, пока текст поля помещается в него целиком, с учётом переноса.
// Пересчёт — на правку текста, загрузку через SetText и смену размера поля.
//
// Звать после того, как полю задан OnChanged: метод оборачивает его. Кто
// меняет OnChanged или текст в обход него позже, зовёт возвращённую функцию.
func (t *WheelThrough) WrapMultiline(obj fyne.CanvasObject, e *widget.Entry) (fyne.CanvasObject, func()) {
	measure := widget.NewRichText(&widget.TextSegment{})
	wrapped, update := t.WrapWhile(obj, func() bool { return entryTextFits(measure, e) })
	stack := wrapped.(*fyne.Container)
	stack.Objects[1].(*wheelLayer).onResize = update
	prev := e.OnChanged
	e.OnChanged = func(s string) {
		if prev != nil {
			prev(s)
		}
		update()
	}
	return wrapped, update
}

// entryTextFits — помещается ли текст поля по высоте без прокрутки. Поле без
// размера (ещё не на экране) считается вместившим.
func entryTextFits(measure *widget.RichText, e *widget.Entry) bool {
	size := e.Size()
	width := size.Width - 2*theme.InputBorderSize()
	if width <= 0 || size.Height <= 0 {
		return true
	}
	if float32(strings.Count(e.Text, "\n"))*theme.TextSize() > size.Height {
		return false // длинный файл: мерить перенос незачем
	}
	seg := measure.Segments[0].(*widget.TextSegment)
	seg.Text = e.Text
	seg.Style.TextStyle = e.TextStyle
	measure.Wrapping = e.Wrapping
	measure.Resize(fyne.NewSize(width, size.Height))
	measure.Refresh()
	// Полпикселя — на округление раскладки.
	return measure.MinSize().Height <= size.Height+0.5
}

// WheelScroll — прокрутка формы без многострочных полей и вложенных прокруток:
// колесо в любом её месте двигает саму форму. wrap строит прокрутку
// (container.NewVScroll, WrapInScrollWithGutter).
func WheelScroll(form fyne.CanvasObject, wrap func(fyne.CanvasObject) *container.Scroll) *container.Scroll {
	t := NewWheelThrough()
	s := wrap(t.Wrap(form))
	t.SetScroll(s)
	return s
}

type wheelLayer struct {
	widget.BaseWidget
	owner *WheelThrough
	// onResize — пересчёт условного слоя: от ширины поля зависит число строк.
	onResize func()
}

func (w *wheelLayer) Resize(size fyne.Size) {
	w.BaseWidget.Resize(size)
	if w.onResize != nil {
		w.onResize()
	}
}

func (w *wheelLayer) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

// Scrolled отдаёт колесо прокрутке формы.
func (w *wheelLayer) Scrolled(ev *fyne.ScrollEvent) {
	if w.owner != nil && w.owner.scroll != nil {
		w.owner.scroll.Scrolled(ev)
	}
}

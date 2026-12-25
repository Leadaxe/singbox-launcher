// File machine_list_widgets.go — мелкие виджеты строки машины: цветная точка в углу
// кнопки и блок, который выезжает по высоте.
package ui

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

// revealDuration — длительность выезда блока «Ещё». Короткая: это подсказка
// «раскрылось вот это», а не эффект ради эффекта.
const revealDuration = 180 * time.Millisecond

// dottedButton — кнопка с цветной точкой в правом верхнем углу. Точка —
// canvas.Circle, кликов не ловит: нажатия и подсказка уходят кнопке.
type dottedButton struct {
	*ttwidget.Button
	box *fyne.Container
	dot *canvas.Circle
}

func newDottedButton(btn *ttwidget.Button) *dottedButton {
	b := &dottedButton{Button: btn, dot: canvas.NewCircle(color.Transparent)}
	b.dot.Hide()
	b.box = container.New(&cornerDotLayout{size: 8}, btn, b.dot)
	return b
}

// set — цвет точки ("" — точки нет), подсказка и доступность.
func (b *dottedButton) set(dot fyne.ThemeColorName, tip string, enabled bool) {
	b.dot.Hidden = dot == ""
	if dot != "" {
		b.dot.FillColor = theme.Color(dot)
	}
	b.dot.Refresh()
	b.SetToolTip(tip)
	setEnabled(b.Button, enabled)
}

// setEnabled не трогает кнопку, если она уже такая: Enable и Disable
// перерисовывают её.
func setEnabled(o fyne.Disableable, on bool) {
	switch {
	case on && o.Disabled():
		o.Enable()
	case !on && !o.Disabled():
		o.Disable()
	}
}

// cornerDotLayout: первый объект занимает всю площадь, второй — круг
// фиксированного диаметра у правого верхнего угла.
type cornerDotLayout struct{ size float32 }

func (l *cornerDotLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize()
}

func (l *cornerDotLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Resize(size)
	objects[0].Move(fyne.NewPos(0, 0))
	objects[1].Resize(fyne.NewSize(l.size, l.size))
	objects[1].Move(fyne.NewPos(size.Width-l.size-3, 3))
}

// dotLayout рисует единственный объект кругом фиксированного диаметра,
// центрируя его по вертикали в выданной площади.
//
// Нужен, потому что canvas.Circle сообщает MinSize 1×1 и растягивается на всю
// ячейку: и GridWrap, и Center давали точку размером с иконку. Здесь размер
// задаёт раскладка, а не сам объект.
type dotLayout struct{ size float32 }

func (d *dotLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	// Ширина с полем справа — маркер не должен липнуть к имени.
	return fyne.NewSize(d.size+6, d.size)
}

func (d *dotLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Resize(fyne.NewSize(d.size, d.size))
		o.Move(fyne.NewPos(0, (size.Height-d.size)/2))
	}
}

// newRevealBox оборачивает содержимое в контейнер, который «выезжает» по
// высоте от нуля до своей минимальной.
//
// Fyne не анимирует появление объектов сам: без этого блок возникает рывком,
// и связь между нажатой стрелкой и тем, что раскрылось, теряется — особенно
// когда машин в списке несколько.
//
// Выезжает он от animate, то есть от нажатия на стрелку: перерисовка строки
// при ответе машины раскрытый блок не трогает.
func newRevealBox(content fyne.CanvasObject) *revealBox {
	box := &revealBox{content: content, progress: 1}
	box.ExtendBaseWidget(box)
	return box
}

type revealBox struct {
	widget.BaseWidget
	content  fyne.CanvasObject
	progress float32 // 0 — свёрнут, 1 — раскрыт целиком
}

func (b *revealBox) animate() {
	anim := canvas.NewSizeAnimation(
		fyne.NewSize(0, 0), fyne.NewSize(0, 1), revealDuration,
		func(s fyne.Size) {
			b.progress = s.Height
			b.Refresh()
		})
	anim.Curve = fyne.AnimationEaseOut
	anim.Start()
}

func (b *revealBox) CreateRenderer() fyne.WidgetRenderer {
	return &revealRenderer{box: b}
}

type revealRenderer struct{ box *revealBox }

func (r *revealRenderer) Layout(size fyne.Size) {
	r.box.content.Resize(fyne.NewSize(size.Width, r.box.content.MinSize().Height))
	r.box.content.Move(fyne.NewPos(0, 0))
}

func (r *revealRenderer) MinSize() fyne.Size {
	full := r.box.content.MinSize()
	return fyne.NewSize(full.Width, full.Height*r.box.progress)
}

func (r *revealRenderer) Refresh() { canvas.Refresh(r.box) }

func (r *revealRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.box.content} }

func (r *revealRenderer) Destroy() {}

package fynewidget

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

// Icon — значок цветом темы вместо widget.Icon. При смене темы Fyne обходит
// только то, что стоит в окне, а widget.Icon с прежним рисунком потом не
// перерисовывает: на странице, которой в тот миг в окне не было, он остался бы
// прежнего цвета, то есть невидимым. Icon сверяет цвет на каждом Refresh.
type Icon struct {
	widget.BaseWidget
	Resource fyne.Resource
}

// NewIcon — значок res; nil — пусто.
func NewIcon(res fyne.Resource) *Icon {
	i := &Icon{Resource: res}
	i.ExtendBaseWidget(i)
	return i
}

// SetResource меняет рисунок.
func (i *Icon) SetResource(res fyne.Resource) {
	i.Resource = res
	i.Refresh()
}

func (i *Icon) CreateRenderer() fyne.WidgetRenderer {
	i.ExtendBaseWidget(i)
	return newIconRenderer(func() fyne.Resource { return i.Resource })
}

// TipIcon — Icon с подсказкой под мышью.
type TipIcon struct {
	ttwidget.ToolTipWidget
	Resource fyne.Resource
}

// NewTipIcon — значок res; подсказку задаёт SetToolTip.
func NewTipIcon(res fyne.Resource) *TipIcon {
	i := &TipIcon{Resource: res}
	i.ExtendBaseWidget(i)
	return i
}

// SetResource меняет рисунок.
func (i *TipIcon) SetResource(res fyne.Resource) {
	i.Resource = res
	i.Refresh()
}

func (i *TipIcon) CreateRenderer() fyne.WidgetRenderer {
	i.ExtendBaseWidget(i)
	return newIconRenderer(func() fyne.Resource { return i.Resource })
}

type iconRenderer struct {
	resource func() fyne.Resource
	image    *canvas.Image
	shown    fyne.Resource
	color    color.Color
}

func newIconRenderer(resource func() fyne.Resource) *iconRenderer {
	r := &iconRenderer{resource: resource, image: canvas.NewImageFromResource(resource())}
	r.image.FillMode = canvas.ImageFillContain
	r.shown, r.color = resource(), iconColor(resource())
	return r
}

// iconColor — цвет, которым тема сейчас красит рисунок; nil — рисунок не
// тематический.
func iconColor(res fyne.Resource) color.Color {
	themed, ok := res.(fyne.ThemedResource)
	if !ok {
		return nil
	}
	return theme.Color(themed.ThemeColorName())
}

func (r *iconRenderer) Refresh() {
	res := r.resource()
	c := iconColor(res)
	if res == r.shown && c == r.color {
		return
	}
	r.shown, r.color = res, c
	r.image.Resource = res
	if res == nil {
		r.image.Image = nil
	}
	r.image.Refresh()
}

func (r *iconRenderer) Layout(size fyne.Size) { r.image.Resize(size) }

func (r *iconRenderer) MinSize() fyne.Size { return fyne.NewSquareSize(theme.IconInlineSize()) }

func (r *iconRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.image} }

func (r *iconRenderer) Destroy() {}

// File switch.go — переключатель: настройка, которая действует сразу.
//
// go1.20-совместимо (Win7-джоба).
package fynewidget

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

const (
	switchWidth  float32 = 36
	switchHeight float32 = 21
	switchKnob   float32 = 17
)

// Switch — widget.Check в виде переключателя: поля, методы, пробел с
// клавиатуры и OnChanged те же. Без подписи: имя настройки пишет SettingsRow.
//
// Галочка остаётся там, где выбирают из списка и где выбор подтверждает
// кнопка.
type Switch struct {
	widget.Check
	ttwidget.ToolTipWidgetExtend
	focused bool
	onHover func(bool) // строка списка, внутри которой он стоит
}

// NewSwitch создаёт переключатель; changed может быть nil.
func NewSwitch(changed func(bool)) *Switch {
	s := &Switch{Check: widget.Check{OnChanged: changed}}
	s.ExtendToolTipWidget(s)
	s.ExtendBaseWidget(s)
	return s
}

// FocusGained — рамка вокруг выбранного с клавиатуры.
func (s *Switch) FocusGained() {
	s.focused = !s.Disabled()
	s.Check.FocusGained()
}

// FocusLost снимает рамку.
func (s *Switch) FocusLost() {
	s.focused = false
	s.Check.FocusLost()
}

// MouseIn implements desktop.Hoverable.
func (s *Switch) MouseIn(e *desktop.MouseEvent) {
	s.ToolTipWidgetExtend.MouseIn(e)
	s.Check.MouseIn(e)
	if s.onHover != nil {
		s.onHover(true)
	}
}

// MouseMoved implements desktop.Hoverable.
func (s *Switch) MouseMoved(e *desktop.MouseEvent) {
	s.ToolTipWidgetExtend.MouseMoved(e)
	s.Check.MouseMoved(e)
}

// MouseOut implements desktop.Hoverable.
func (s *Switch) MouseOut() {
	s.ToolTipWidgetExtend.MouseOut()
	s.Check.MouseOut()
	if s.onHover != nil {
		s.onHover(false)
	}
}

// CreateRenderer implements fyne.Widget.
func (s *Switch) CreateRenderer() fyne.WidgetRenderer {
	r := &switchRenderer{s: s, track: canvas.NewRectangle(nil), knob: canvas.NewCircle(nil)}
	r.track.CornerRadius = switchHeight / 2
	r.paint()
	return r
}

type switchRenderer struct {
	s     *Switch
	track *canvas.Rectangle
	knob  *canvas.Circle
}

func (r *switchRenderer) MinSize() fyne.Size {
	return fyne.NewSize(switchWidth+theme.Padding(), switchHeight+2*theme.Padding())
}

func (r *switchRenderer) Layout(size fyne.Size) {
	x, y := (size.Width-switchWidth)/2, (size.Height-switchHeight)/2
	r.track.Move(fyne.NewPos(x, y))
	r.track.Resize(fyne.NewSize(switchWidth, switchHeight))
	gap := (switchHeight - switchKnob) / 2
	if r.s.Checked {
		x += switchWidth - switchKnob - gap
	} else {
		x += gap
	}
	r.knob.Move(fyne.NewPos(x, y+gap))
	r.knob.Resize(fyne.NewSquareSize(switchKnob))
}

func (r *switchRenderer) paint() {
	th, v := r.s.Theme(), fyne.CurrentApp().Settings().ThemeVariant()
	r.track.FillColor = th.Color(theme.ColorNameInputBorder, v)
	if r.s.Checked {
		r.track.FillColor = th.Color(theme.ColorNamePrimary, v)
	}
	r.knob.FillColor = color.White
	if r.s.Disabled() {
		r.track.FillColor = faded(r.track.FillColor)
		r.knob.FillColor = th.Color(theme.ColorNameDisabled, v)
	}
	r.track.StrokeWidth = 0
	if r.s.focused {
		r.track.StrokeColor = th.Color(theme.ColorNameForeground, v)
		r.track.StrokeWidth = 1
	}
}

// faded — тот же цвет, прозрачный на две трети.
func faded(c color.Color) color.Color {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	n.A /= 3
	return n
}

func (r *switchRenderer) Refresh() {
	r.paint()
	r.Layout(r.s.Size())
	r.track.Refresh()
	r.knob.Refresh()
}

func (r *switchRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.track, r.knob}
}

func (r *switchRenderer) Destroy() {}

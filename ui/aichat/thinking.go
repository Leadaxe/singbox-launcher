package aichat

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

const (
	dotSize  = 8
	dotDelay = 350 * time.Millisecond
)

// thinking — three dots that light up in turn and, next to them, what the
// assistant is doing, when the server said it.
type thinking struct {
	content *fyne.Container
	dots    [3]*canvas.Circle
	status  *grayText
	done    chan struct{} // not nil — the dots move
}

func newThinking() *thinking {
	t := &thinking{status: hint("")}
	row := container.NewHBox()
	for i := range t.dots {
		t.dots[i] = canvas.NewCircle(color.Transparent)
		row.Add(container.NewGridWrap(fyne.NewSquareSize(dotSize), t.dots[i]))
	}
	t.content = container.NewBorder(nil, nil, container.NewPadded(container.NewCenter(row)), nil, t.status)
	t.light(0)
	return t
}

func (t *thinking) light(step int) {
	base := color.NRGBAModel.Convert(theme.Color(theme.ColorNamePrimary)).(color.NRGBA)
	for i, d := range t.dots {
		// The brightest is the dot of this step, the one before it fades.
		base.A = [3]uint8{255, 80, 150}[(i-step%3+3)%3]
		d.FillColor = base
		d.Refresh()
	}
}

func (t *thinking) start(status string) {
	t.status.SetText(status)
	if t.done != nil {
		return
	}
	done := make(chan struct{})
	t.done = done
	go func() {
		ticker := time.NewTicker(dotDelay)
		defer ticker.Stop()
		for step := 1; ; step++ {
			select {
			case <-done:
				return
			case <-ticker.C:
				now := step
				fyne.Do(func() { t.light(now) })
			}
		}
	}()
}

func (t *thinking) stop() {
	if t.done != nil {
		close(t.done)
		t.done = nil
	}
}

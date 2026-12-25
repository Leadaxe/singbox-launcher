// File core_dashboard_power.go — большой знак ядра, слова под ним и строка
// «сервер · задержка · время работы».
//
// go1.20-совместимо (Win7-джоба).
package ui

import (
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
)

const (
	powerMarkSize float32 = 96
	powerMarkIcon float32 = 38
)

// powerMark — круг со знаком питания: цвет говорит о состоянии, нажатие
// включает и выключает. С клавиатуры то же делают кнопки под ним.
type powerMark struct {
	ttwidget.ToolTipWidget
	tone    fyne.ThemeColorName
	onTap   func() // nil — не нажимается
	hovered bool
}

func newPowerMark() *powerMark {
	m := &powerMark{tone: uitheme.ColorMuted}
	m.ExtendBaseWidget(m)
	return m
}

func (m *powerMark) set(tone fyne.ThemeColorName, tip string, onTap func()) {
	changed := m.tone != tone || (m.onTap == nil) != (onTap == nil)
	m.tone, m.onTap = tone, onTap
	m.SetToolTip(tip)
	if changed {
		m.Refresh()
	}
}

// Tapped implements fyne.Tappable.
func (m *powerMark) Tapped(*fyne.PointEvent) {
	if m.onTap != nil {
		m.onTap()
	}
}

// Cursor implements desktop.Cursorable.
func (m *powerMark) Cursor() desktop.Cursor {
	if m.onTap != nil {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}

// MouseIn implements desktop.Hoverable.
func (m *powerMark) MouseIn(e *desktop.MouseEvent) {
	m.ToolTipWidget.MouseIn(e)
	m.hovered = true
	m.Refresh()
}

// MouseOut implements desktop.Hoverable.
func (m *powerMark) MouseOut() {
	m.ToolTipWidget.MouseOut()
	m.hovered = false
	m.Refresh()
}

// CreateRenderer implements fyne.Widget.
func (m *powerMark) CreateRenderer() fyne.WidgetRenderer {
	r := &powerMarkRenderer{m: m, circle: canvas.NewCircle(nil), icon: canvas.NewImageFromResource(nil)}
	r.icon.FillMode = canvas.ImageFillContain
	r.paint()
	return r
}

type powerMarkRenderer struct {
	m      *powerMark
	circle *canvas.Circle
	icon   *canvas.Image
}

func (r *powerMarkRenderer) paint() {
	c := r.m.Theme().Color(r.m.tone, fyne.CurrentApp().Settings().ThemeVariant())
	fill := uint8(0x22)
	if r.m.hovered && r.m.onTap != nil {
		fill = 0x3c
	}
	r.circle.FillColor = withAlpha(c, fill)
	r.circle.StrokeColor = c
	r.circle.StrokeWidth = 2
	r.icon.Resource = icons.Colored(icons.Power, r.m.tone)
}

func (r *powerMarkRenderer) MinSize() fyne.Size { return fyne.NewSquareSize(powerMarkSize) }

func (r *powerMarkRenderer) Layout(size fyne.Size) {
	r.circle.Resize(fyne.NewSquareSize(powerMarkSize))
	r.circle.Move(fyne.NewPos((size.Width-powerMarkSize)/2, (size.Height-powerMarkSize)/2))
	r.icon.Resize(fyne.NewSquareSize(powerMarkIcon))
	r.icon.Move(fyne.NewPos((size.Width-powerMarkIcon)/2, (size.Height-powerMarkIcon)/2))
}

func (r *powerMarkRenderer) Refresh() {
	r.paint()
	r.circle.Refresh()
	r.icon.Refresh()
}

func (r *powerMarkRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.circle, r.icon}
}
func (r *powerMarkRenderer) Destroy() {}

// --- «сервер · задержка · время» --------------------------------------------

// startedAtSource — транспорт, который знает, когда запустилось ядро службы.
type startedAtSource interface {
	StartedAt() (time.Time, error)
}

// noteCoreRunning следит, с какого момента работает ядро. Своё ядро запускает
// сам лаунчер, и момент — это сейчас; у службы его спрашивают: она работает и
// без лаунчера. Неизвестно — время не показывается.
func (tab *CoreDashboardTab) noteCoreRunning(running bool) {
	if running == tab.coreRunning {
		return
	}
	tab.coreRunning = running
	tab.startedAt = time.Time{}
	tab.startedAtGen++
	if !running {
		return
	}
	if tab.controller.BackendMode() != core.BackendDaemon {
		tab.startedAt = time.Now()
		return
	}
	gen := tab.startedAtGen
	tr, _ := tab.controller.OwnDaemonTransport()
	src, ok := tr.(startedAtSource)
	if !ok {
		return
	}
	go func() {
		at, err := src.StartedAt()
		if err != nil {
			debuglog.DebugLog("dashboard: the core start time is unknown: %v", err)
			return
		}
		fyne.Do(func() {
			if tab.startedAtGen == gen {
				tab.startedAt = at
				tab.updateSummary()
			}
		})
	}()
}

// updateSummary сверяет строку под состоянием; перерисовка — только на перемену.
func (tab *CoreDashboardTab) updateSummary() {
	if tab.summaryLabel == nil {
		return
	}
	text := tab.stateNote
	if text == "" && tab.showServer {
		text = tab.coreSummary()
	}
	if text == tab.summaryLabel.Text {
		return
	}
	tab.summaryLabel.SetText(text)
	if text == "" {
		tab.summaryLabel.Hide()
	} else {
		tab.summaryLabel.Show()
	}
}

func (tab *CoreDashboardTab) coreSummary() string {
	var parts []string
	if api := tab.controller.APIService; api != nil {
		if name := api.ActiveProxyNameIn(services.ScopeLocal); name != "" {
			server, delay := name, ""
			for _, p := range api.ProxiesViewIn(services.ScopeLocal) {
				if p.Name != name {
					continue
				}
				server = p.DisplayOrName()
				if now := p.NowOrEmpty(); now != "" {
					server += " " + groupNowSeparator + " " + now
				}
				if p.Delay > 0 {
					delay, _ = serversDelayLabel(p)
				}
				break
			}
			parts = append(parts, server)
			if delay != "" {
				parts = append(parts, delay)
			}
		}
	}
	if !tab.startedAt.IsZero() {
		parts = append(parts, coreUptime(time.Since(tab.startedAt)))
	}
	// Ядро падало и поднялось само: человек этого мог не заметить.
	if tab.controller.ConsecutiveCrashAttempts > 0 {
		parts = append(parts, locale.T("restarted after a crash"))
	}
	return strings.Join(parts, " · ")
}

// coreUptime — «2 h 14 min»: обновляется раз в минуту, поэтому без секунд.
func coreUptime(d time.Duration) string {
	m := int(d.Minutes())
	switch {
	case m < 1:
		return locale.T("just started")
	case m < 60:
		return locale.Tf("%d min", m)
	case m < 24*60:
		return locale.Tf("%d h %d min", m/60, m%60)
	default:
		return locale.Tf("%d d %d h", m/60/24, m/60%24)
	}
}

// SetTabActive / SetWindowVisible — минутный счёт времени идёт, только пока
// вкладку видно.
func (tab *CoreDashboardTab) SetTabActive(on bool) {
	tab.clock.SetTabActive(on)
	if on {
		tab.updateSummary()
	}
}

// SetWindowVisible — см. SetTabActive.
func (tab *CoreDashboardTab) SetWindowVisible(on bool) {
	tab.clock.SetWindowVisible(on)
	if on {
		fyne.Do(tab.updateSummary)
	}
}

// centerFlow — ряд по центру; не помещается — переносится.
type centerFlow struct{ width float32 }

func (l *centerFlow) lines(objects []fyne.CanvasObject, width float32) [][]fyne.CanvasObject {
	var out [][]fyne.CanvasObject
	x := float32(0)
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		w := o.MinSize().Width
		if len(out) == 0 || x+w > width {
			out, x = append(out, nil), 0
		}
		out[len(out)-1] = append(out[len(out)-1], o)
		x += w + theme.Padding()
	}
	return out
}

// Layout implements fyne.Layout.
func (l *centerFlow) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	l.width = size.Width
	y := float32(0)
	for _, line := range l.lines(objects, size.Width) {
		total, height := -theme.Padding(), float32(0)
		for _, o := range line {
			m := o.MinSize()
			total += m.Width + theme.Padding()
			height = fyne.Max(height, m.Height)
		}
		x := (size.Width - total) / 2
		for _, o := range line {
			m := o.MinSize()
			o.Move(fyne.NewPos(x, y))
			o.Resize(fyne.NewSize(m.Width, height))
			x += m.Width + theme.Padding()
		}
		y += height + theme.Padding()
	}
}

// MinSize implements fyne.Layout: высота — при ширине последней раскладки.
func (l *centerFlow) MinSize(objects []fyne.CanvasObject) fyne.Size {
	width := l.width
	if width == 0 {
		width = 10000
	}
	var out fyne.Size
	for i, line := range l.lines(objects, width) {
		height := float32(0)
		for _, o := range line {
			m := o.MinSize()
			out.Width = fyne.Max(out.Width, m.Width)
			height = fyne.Max(height, m.Height)
		}
		if i > 0 {
			out.Height += theme.Padding()
		}
		out.Height += height
	}
	return out
}

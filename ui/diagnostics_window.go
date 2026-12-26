// File diagnostics_window.go — окно «Diagnostics» одного ядра, своего или
// удалённой машины: слева список инструментов тремя группами, справа страница
// выбранного. Открывается под Start/Stop на Local, у машины на Remote и со
// вкладки Diagnostics.
//
// Страницы строятся при первом выборе и живут до закрытия окна: ответ не
// пропадает, когда смотришь другой инструмент. Адрес, вписанный в одном
// инструменте для сайта, стоит и в остальных.
package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/events"
	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// Инструменты окна.
const (
	diagToolAddress  = "address"
	diagToolExits    = "exits"
	diagToolRuleSets = "rule-sets"
	diagToolDNS      = "dns"
	diagToolQuality  = "network-quality"
	diagToolSTUN     = "stun"
	diagToolTime     = "time"
	diagToolKeys     = "keys"
	diagToolUUID     = "uuid"
)

// diagPage — страница инструмента. Любая функция может быть nil.
type diagPage struct {
	content fyne.CanvasObject
	// shown — страницу открыли: взять общий адрес, начать то, что начинается само.
	shown func()
	// vpnChanged — ядро запустилось или остановилось.
	vpnChanged func()
	// stop — окно закрывается.
	stop func()
}

type diagTool struct {
	id    string
	name  string
	icon  fyne.Resource
	build func(*diagWindow) diagPage
}

type diagGroup struct {
	name  string
	tools []diagTool
}

func diagTools() []diagGroup {
	return []diagGroup{
		{locale.T("Site"), []diagTool{
			{diagToolAddress, locale.T("Address check"), icons.Window, newAddressPage},
			{diagToolExits, locale.T("Which server opens it"), icons.Nodes, newExitsPage},
			{diagToolRuleSets, locale.T("Which rule set holds it"), icons.Library, newRuleSetsPage},
			{diagToolDNS, locale.T("DNS and WHOIS"), icons.Search, newDNSPage},
		}},
		{locale.T("Network"), []diagTool{
			{diagToolQuality, locale.T("Network Quality"), icons.Traffic, func(w *diagWindow) diagPage {
				content, stop := networkQualityContent(w.ac, w.target)
				return diagPage{content: content, stop: stop}
			}},
			{diagToolSTUN, locale.T("NAT and UDP"), icons.Switch, func(w *diagWindow) diagPage {
				return diagPage{content: stunContent(w.ac, w.target)}
			}},
		}},
		{locale.T("Keys and time"), []diagTool{
			{diagToolTime, locale.T("Exact time"), icons.Waiting, newTimePage},
			{diagToolKeys, locale.T("WireGuard keys"), icons.Key, newKeysPage},
			{diagToolUUID, "UUID", icons.Random, newUUIDPage}, // l10n-exempt: a name
		}},
	}
}

type diagWindow struct {
	ac     *core.AppController
	target core.CoreTarget
	win    fyne.Window

	// site — последний адрес, который вписал человек; "" — ещё ничего.
	site string

	tools   map[string]diagTool
	pages   map[string]*diagPage
	rows    map[string]*diagNavRow
	current string
	right   *fyne.Container
}

const (
	diagNavWidth     float32 = 232
	diagWindowWidth  float32 = 980
	diagWindowHeight float32 = 700
	diagMinWidth     float32 = 780
	diagMinHeight    float32 = 440
)

// openCoreDiagnosticsWindow — окно Diagnostics ядра target; subject — имя в
// заголовке («This computer» или имя машины).
func openCoreDiagnosticsWindow(ac *core.AppController, target core.CoreTarget, subject string) {
	openDiagnosticsTool(ac, target, subject, diagToolAddress)
}

// openDiagnosticsTool — то же окно, открытое на инструменте tool.
func openDiagnosticsTool(ac *core.AppController, target core.CoreTarget, subject, tool string) {
	w := &diagWindow{
		ac: ac, target: target, win: ac.UIService.Application.NewWindow(locale.T("Diagnostics") + " — " + subject),
		tools: map[string]diagTool{}, pages: map[string]*diagPage{}, rows: map[string]*diagNavRow{},
		right: container.NewStack(),
	}
	nav := container.NewVBox()
	for i, g := range diagTools() {
		if i > 0 {
			nav.Add(diagGap(theme.Padding()))
		}
		title := fynewidget.NewLabel(g.name)
		title.TextStyle.Bold = true
		title.Importance = widget.LowImportance
		nav.Add(title)
		for _, t := range g.tools {
			t := t
			row := newDiagNavRow(t.icon, t.name, func() { w.open(t.id) })
			w.tools[t.id], w.rows[t.id] = t, row
			nav.Add(row)
		}
	}
	navScroll := container.NewVScroll(nav)
	navScroll.SetMinSize(fyne.NewSize(diagNavWidth, 0))

	var unsubscribe func()
	if ac.EventBus != nil {
		unsubscribe = ac.EventBus.Subscribe(events.VpnStateChanged, func(events.Event) {
			fyne.Do(func() {
				for _, p := range w.pages {
					if p.vpnChanged != nil {
						p.vpnChanged()
					}
				}
			})
		})
	}
	w.win.SetOnClosed(func() {
		if unsubscribe != nil {
			unsubscribe()
		}
		for _, p := range w.pages {
			if p.stop != nil {
				p.stop()
			}
		}
		fynewidget.DestroyWindowToolTipLayer(w.win)
	})
	pad := theme.InnerPadding()
	fynewidget.SetWindowContent(w.win, container.New(&minSizeBox{min: fyne.NewSize(diagMinWidth, diagMinHeight)}, container.NewBorder(nil, nil,
		container.NewBorder(nil, nil, nil, widget.NewSeparator(), container.New(layout.NewCustomPaddedLayout(pad, pad, pad, pad), navScroll)), nil,
		container.New(layout.NewCustomPaddedLayout(pad, pad, pad, 0), w.right))))
	w.open(tool)
	w.win.Resize(fyne.NewSize(diagWindowWidth, diagWindowHeight))
	fynewidget.CenterOnScreen(w.win)
	w.win.Show()
}

// open показывает страницу инструмента.
func (w *diagWindow) open(id string) {
	t, ok := w.tools[id]
	if !ok || w.current == id {
		return
	}
	if row := w.rows[w.current]; row != nil {
		row.setSelected(false)
	}
	w.current = id
	w.rows[id].setSelected(true)
	p := w.pages[id]
	if p == nil {
		page := t.build(w)
		p = &page
		w.pages[id] = p
	}
	w.right.Objects = []fyne.CanvasObject{p.content}
	w.right.Refresh()
	if p.shown != nil {
		p.shown()
	}
}

// diagCoreState — можно ли спросить ядро окна.
type diagCoreState int

const (
	diagCoreReady   diagCoreState = iota
	diagCoreOff                   // VPN этого компьютера выключен
	diagCoreClassic               // ядро — процесс лаунчера: оно таких вопросов не принимает
	diagCoreGone                  // машина не отвечает
)

// core — транспорт ядра окна и что от него можно получить.
func (w *diagWindow) core() (services.ProxyTransport, diagCoreState) {
	tr, ok := proxyTransportFor(w.ac, w.target)
	if w.target.Scope != services.ScopeLocal {
		if !ok {
			return nil, diagCoreGone
		}
		return tr, diagCoreReady
	}
	if !ok || !w.ac.RunningState.IsRunning() {
		return nil, diagCoreOff
	}
	if w.ac.BackendMode() != core.BackendDaemon {
		return tr, diagCoreClassic
	}
	return tr, diagCoreReady
}

// pastVPN — что из запросов самого лаунчера уходит мимо включённого VPN этого
// компьютера.
func (w *diagWindow) pastVPN() nettools.PastVPN {
	if !w.ac.RunningState.IsRunning() {
		return nettools.PastVPN{}
	}
	tun, err := config.TunTakesTraffic(w.ac.FileService.ConfigPath)
	return nettools.RequestsPastVPN(true, tun && err == nil)
}

// remote — окно открыто для другой машины.
func (w *diagWindow) remote() bool { return w.target.Scope != services.ScopeLocal }

// ─── список слева ───

// diagNavRow — строка списка инструментов.
type diagNavRow struct {
	widget.BaseWidget
	icon     fyne.Resource
	text     string
	onTapped func()

	selected, hovered, focused bool
	bg                         *canvas.Rectangle
}

var (
	_ fyne.Tappable     = (*diagNavRow)(nil)
	_ fyne.Focusable    = (*diagNavRow)(nil)
	_ desktop.Hoverable = (*diagNavRow)(nil)
)

func newDiagNavRow(icon fyne.Resource, text string, tapped func()) *diagNavRow {
	r := &diagNavRow{icon: icon, text: text, onTapped: tapped, bg: canvas.NewRectangle(color.Transparent)}
	r.ExtendBaseWidget(r)
	return r
}

// CreateRenderer implements fyne.Widget.
func (r *diagNavRow) CreateRenderer() fyne.WidgetRenderer {
	label := widget.NewLabel(r.text)
	label.Wrapping = fyne.TextWrapWord
	icon := container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(theme.IconInlineSize()), fynewidget.NewIcon(r.icon)))
	r.paint()
	return widget.NewSimpleRenderer(container.NewStack(r.bg,
		container.NewBorder(nil, nil, container.New(layout.NewCustomPaddedLayout(0, 0, theme.InnerPadding(), 0), icon), nil, label)))
}

func (r *diagNavRow) paint() {
	name := fyne.ThemeColorName("")
	switch {
	case r.selected:
		name = theme.ColorNameSelection
	case r.hovered || r.focused:
		name = theme.ColorNameHover
	}
	r.bg.CornerRadius = theme.Size(theme.SizeNameInputRadius)
	r.bg.FillColor = color.Transparent
	if name != "" {
		r.bg.FillColor = theme.Color(name)
	}
}

// Refresh — сменилась тема.
func (r *diagNavRow) Refresh() {
	r.paint()
	r.BaseWidget.Refresh()
}

func (r *diagNavRow) repaint() {
	r.paint()
	r.bg.Refresh()
}

func (r *diagNavRow) setSelected(on bool) {
	r.selected = on
	r.repaint()
}

// Tapped implements fyne.Tappable.
func (r *diagNavRow) Tapped(*fyne.PointEvent) { r.onTapped() }

// MouseIn implements desktop.Hoverable.
func (r *diagNavRow) MouseIn(*desktop.MouseEvent) { r.hovered = true; r.repaint() }

// MouseMoved implements desktop.Hoverable.
func (r *diagNavRow) MouseMoved(*desktop.MouseEvent) {}

// MouseOut implements desktop.Hoverable.
func (r *diagNavRow) MouseOut() { r.hovered = false; r.repaint() }

// FocusGained implements fyne.Focusable.
func (r *diagNavRow) FocusGained() { r.focused = true; r.repaint() }

// FocusLost implements fyne.Focusable.
func (r *diagNavRow) FocusLost() { r.focused = false; r.repaint() }

// TypedRune implements fyne.Focusable.
func (r *diagNavRow) TypedRune(rune) {}

// TypedKey — выбор с клавиатуры.
func (r *diagNavRow) TypedKey(e *fyne.KeyEvent) {
	switch e.Name {
	case fyne.KeySpace, fyne.KeyReturn, fyne.KeyEnter:
		r.onTapped()
	}
}

// File diagnostics_address.go — страница «Address check» окна Diagnostics: куда
// пойдёт адрес и открывается ли он.
//
// До проверки ядро не спрашивается и на странице только условия. Проверка по
// кнопке или Enter: первым — куда пойдёт адрес, ниже — этапы, насколько глубоко
// просили (diagnostics_address_result.go); история прогонов — SPEC 199.
package ui

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/components"
)

type addressPage struct {
	w     *diagWindow
	wheel *components.WheelThrough

	urlField     *widget.SelectEntry
	lastText     string
	app          string // путь программы, "" — любая
	appButton    *widget.Button
	appClear     *widget.Button
	device       *widget.Entry // окно машины: адрес устройства в её сети
	depth        int           // место в diagDepths
	depthButton  *widget.Button
	headersField *widget.Entry
	headersRow   *fyne.Container
	headersBtn   *widget.Button
	fresh        *fynewidget.Switch
	run          *widget.Button

	whyL    *fynewidget.Label // почему проверить нельзя
	errL    *widget.Label
	savedL  *fynewidget.Label
	out     diagSlot // итог последней проверки
	history *diagHistoryBlock
	scroll  *container.Scroll

	runStop context.CancelFunc
	closed  bool
	// folds — этапы, которые человек раскрыл или свернул в показанном прогоне.
	folds map[int]bool
}

// diagDepths — глубина проверки по порядку списка.
var diagDepths = []string{services.DepthHTTP, services.DepthConnect, services.DepthRoute, services.DepthDNS}

func diagDepthName(i int) string {
	return []string{locale.T("Full"), locale.T("Connection only"), locale.T("Route"), "DNS"}[i]
}

// diagDepthNote — главное о глубине: откроется ли сайт.
func diagDepthNote(i int) string {
	switch diagDepths[i] {
	case services.DepthConnect:
		return locale.T("The site is not opened: only a connection to the server")
	case services.DepthRoute:
		return locale.T("The site is not opened: only the rule and the server")
	case services.DepthDNS:
		return locale.T("The site is not opened: only the DNS answer")
	}
	return locale.T("Opens the site and shows its answer")
}

func newAddressPage(w *diagWindow) diagPage {
	p := &addressPage{w: w, wheel: components.NewWheelThrough(), out: newDiagSlot()}

	p.urlField = widget.NewSelectEntry(diagnosticsOptions())
	p.urlField.SetPlaceHolder("example.com") // l10n-exempt: sample host
	p.headersField = widget.NewMultiLineEntry()
	p.headersField.SetPlaceHolder("Origin: https://example.com") // l10n-exempt: sample header
	p.headersField.SetMinRowsVisible(3)
	p.headersField.SetText(formatHeaders(diagnosticChecks[0].Headers))
	p.urlField.SetText(diagnosticChecks[0].Value)
	p.lastText = p.urlField.Text
	p.urlField.OnChanged = p.addressEdited
	p.urlField.OnSubmitted = func(string) { p.start() }

	p.appButton = widget.NewButtonWithIcon("", icons.ChevronRight, func() {
		showProgramPicker(w.win, p.setProgram)
	})
	p.appButton.IconPlacement = widget.ButtonIconTrailingText
	p.appClear = widget.NewButtonWithIcon("", icons.Close, func() { p.setProgram("") })
	p.appClear.Importance = widget.LowImportance
	p.device = widget.NewEntry()
	p.device.SetPlaceHolder("192.168.1.20") // l10n-exempt: sample address
	p.device.OnChanged = func(string) { p.edited() }
	p.device.OnSubmitted = func(string) { p.start() }

	p.depthButton = widget.NewButtonWithIcon(diagDepthName(0), icons.ChevronDown, p.pickDepth)
	p.depthButton.IconPlacement = widget.ButtonIconTrailingText
	p.headersBtn = widget.NewButtonWithIcon("", icons.ChevronDown, p.toggleHeaders)
	p.headersBtn.IconPlacement = widget.ButtonIconTrailingText
	headersBody, _ := p.wheel.WrapMultiline(p.headersField, p.headersField)
	p.headersRow = fynewidget.SettingsContent(headersBody)
	p.headersRow.Hide()
	p.countHeaders()
	changed := p.headersField.OnChanged
	p.headersField.OnChanged = func(text string) {
		if changed != nil {
			changed(text)
		}
		p.countHeaders()
		p.edited()
	}
	p.fresh = fynewidget.NewSwitch(func(bool) { p.edited() })

	p.run = diagMainButton("", nil)
	p.whyL, p.errL, p.savedL = diagnosticsCaption(""), diagErrorLabel(), diagnosticsCaption("")
	p.savedL.Hide()
	p.history = newDiagHistoryBlock(diagHistoryFor(diagHistoryURL, w.target), p.showSaved)

	who := fynewidget.NewSettingsRow(locale.T("Program"), locale.T("Rules may depend on the program"), container.NewHBox(p.appClear, p.appButton))
	if w.remote() {
		// Программ другой машины лаунчер не видит; на роутере правила зависят от устройства.
		who = fynewidget.NewSettingsRow(locale.T("Device in its network"), locale.T("Rules may depend on the device. Empty — any."), fynewidget.FixedWidth(180, p.wheel.Wrap(p.device)))
	}
	p.showProgram()
	p.scroll = diagPageBody(p.wheel,
		fynewidget.NewSettingsBlock("", diagField(p.wheel, locale.T("Site"), p.urlField), who),
		fynewidget.NewSettingsBlock(locale.T("Check"),
			fynewidget.NewSettingsRow(locale.T("Depth"), "", p.depthButton),
			fynewidget.NewSettingsRow(locale.T("Headers"), "", p.headersBtn),
			p.headersRow,
			fynewidget.NewSettingsRow(locale.T("From scratch"), locale.T("Bypass the DNS cache and open new connections"), p.fresh),
		),
		diagLeft(p.run), p.whyL, p.errL, p.savedL, p.out.Container, p.history.box,
	)
	p.showRunning(false)
	return diagPage{
		content: p.scroll,
		shown: func() {
			if w.site != "" && w.site != p.urlField.Text {
				p.urlField.SetText(w.site)
			}
		},
		vpnChanged: func() { p.showRunning(p.runStop != nil) },
		stop: func() {
			p.closed = true
			if p.runStop != nil {
				p.runStop()
			}
		},
	}
}

// ─── что проверяется ───

func (p *addressPage) addressEdited(text string) {
	if text == diagnosticsDivider {
		p.urlField.SetText(p.lastText)
		return
	}
	for _, c := range diagnosticChecks {
		if text == diagTargetName(c) {
			p.headersField.SetText(formatHeaders(c.Headers))
			p.urlField.SetText(c.Value)
			return
		}
	}
	if text == p.lastText {
		return
	}
	p.lastText = text
	p.w.site = strings.TrimSpace(text)
	p.edited()
}

// edited — человек что-то поменял: итог на экране к этому не относится.
func (p *addressPage) edited() {
	if p.runStop == nil {
		p.clearResults()
	}
}

func (p *addressPage) clearResults() {
	p.folds = nil
	setDiagError(p.errL, "")
	if p.savedL.Visible() {
		p.savedL.Hide()
	}
	if len(p.out.Objects) > 0 {
		p.out.show()
	}
}

func (p *addressPage) setProgram(path string) {
	if p.app == path {
		return
	}
	p.app = path
	p.showProgram()
	p.edited()
}

func (p *addressPage) showProgram() {
	name := locale.T("Any program")
	if p.app != "" {
		name = programName(p.app)
		p.appClear.Show()
	} else {
		p.appClear.Hide()
	}
	p.appButton.SetText(name)
}

func (p *addressPage) toggleHeaders() {
	if p.headersRow.Visible() {
		p.headersRow.Hide()
		p.headersBtn.SetIcon(icons.ChevronDown)
	} else {
		p.headersRow.Show()
		p.headersBtn.SetIcon(icons.ChevronUp)
	}
	p.scroll.Content.Refresh()
}

func (p *addressPage) countHeaders() {
	list, ok := parseRequestHeaders(p.headersField.Text)
	text := strconv.Itoa(len(list))
	if !ok {
		text = "!"
	}
	if p.headersBtn.Text != text {
		p.headersBtn.SetText(text)
	}
}

func (p *addressPage) setDepth(i int) {
	if p.depth == i {
		return
	}
	p.depth = i
	p.depthButton.SetText(diagDepthName(i))
	p.edited()
}

// pickDepth — список глубин: у каждой сказано, откроется ли сайт.
func (p *addressPage) pickDepth() {
	var popup *widget.PopUp
	rows := make([]fyne.CanvasObject, len(diagDepths))
	for i := range diagDepths {
		i := i
		row := fynewidget.NewSettingsRow(diagDepthName(i), diagDepthNote(i), nil)
		if i == p.depth {
			row.SetControl(fynewidget.NewIcon(icons.Check))
		}
		row.OnTapped = func() {
			popup.Hide()
			p.setDepth(i)
		}
		rows[i] = row
	}
	list := fynewidget.FixedWidth(420, fynewidget.NewSettingsBlock("", rows...))
	popup = widget.NewPopUp(list, p.w.win.Canvas())
	size := popup.MinSize()
	at := fyne.CurrentApp().Driver().AbsolutePositionForObject(p.depthButton)
	at = at.AddXY(p.depthButton.Size().Width-size.Width, p.depthButton.Size().Height)
	if room := p.w.win.Canvas().Size().Height - size.Height; at.Y > room {
		at.Y = fyne.Max(0, room)
	}
	popup.ShowAtPosition(at)
}

// ─── проверка ───

func (p *addressPage) showRunning(on bool) {
	_, state := p.w.core()
	why := ""
	switch state {
	case diagCoreOff:
		why = locale.T("Start the VPN to check")
	case diagCoreClassic:
		why = locale.T("In the classic mode the core does not check addresses. Switch to the daemon mode.")
	case diagCoreGone:
		why = locale.T("The machine's core does not answer.")
	}
	if p.whyL.Text != why || p.whyL.Visible() == (why == "") {
		p.whyL.Hidden = why == ""
		p.whyL.SetText(why)
	}
	text, tapped := locale.T("Check now"), p.start
	if on {
		text, tapped = locale.TN(1, "Stop"), func() { p.runStop() }
	}
	if p.run.Text != text {
		p.run.SetText(text)
	}
	p.run.OnTapped = tapped
	able := on || state == diagCoreReady
	if able == p.run.Disabled() {
		if able {
			p.run.Enable()
		} else {
			p.run.Disable()
		}
	}
	for _, d := range []fyne.Disableable{p.urlField, p.headersField, p.depthButton, p.fresh, p.appButton, p.appClear, p.device} {
		if on != d.Disabled() {
			if on {
				d.Disable()
			} else {
				d.Enable()
			}
		}
	}
	p.history.setEnabled(!on)
}

func (p *addressPage) start() {
	tr, state := p.w.core()
	if p.runStop != nil || p.closed || state != diagCoreReady {
		return
	}
	link, ok := normalizeDiagnosticsURL(p.urlField.Text)
	if !ok {
		setDiagError(p.errL, locale.T("Enter an http or https address."))
		return
	}
	headers, ok := parseRequestHeaders(p.headersField.Text)
	if !ok {
		setDiagError(p.errL, locale.T("Each header line is Name: value."))
		return
	}
	src, ok := tr.(services.ConnectionProbeSource)
	if !ok {
		setDiagError(p.errL, errEndpointSourceGone.Error())
		return
	}
	rememberDiagnosticsURL(link)
	p.urlField.SetOptions(diagnosticsOptions())
	p.clearResults()

	run := &addressRun{page: p, tr: tr, src: src, headers: headers, saved: addressSaved{
		Link: link, Headers: p.headersField.Text, Depth: p.depth, App: p.app, Fresh: p.fresh.Checked, Running: true,
		Stages: map[uint32]services.ConnectionTestStage{},
	}}
	run.config = p.w.ac.FileService.ConfigPath
	if p.w.remote() {
		run.config = platform.GetRemoteConfigPathFor(p.w.ac.FileService.Layout.Data, p.w.target.MachineID)
		run.saved.Device = strings.TrimSpace(p.device.Text)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.runStop = cancel
	p.showRunning(true)
	p.showResult(run.saved)
	go func() {
		defer cancel()
		run.do(ctx)
		done := run.snapshot()
		done.Running = false
		fyne.Do(func() {
			p.runStop = nil
			if p.closed {
				return
			}
			p.showRunning(false)
			p.showResult(done)
			text, level := addressResultText(done)
			p.history.add(&diagHistoryEntry{At: time.Now(), Title: link, Result: text, Level: level, Payload: done})
		})
	}()
}

// addressSaved — прогон: он на экране и в истории.
type addressSaved struct {
	Link, Headers, App, Device string
	Depth                      int
	Fresh, Running             bool
	// Way — куда пойдёт; nil — ещё не известно. На глубине DNS из него нужен
	// только DNS.
	Way    *nettools.RouteReport
	Owners map[string]core.RuleSetOwner
	// NameLost — соединение пошло не по предсказанному правилу: «только
	// соединение» ничего не шлёт, и имени сайта ядро не видит.
	NameLost bool
	Stages   map[uint32]services.ConnectionTestStage
	Res      *services.ConnectionTestResult
	ErrText  string
}

func (s addressSaved) depth() string { return diagDepths[s.Depth] }

// addressRun — идущая проверка.
type addressRun struct {
	page    *addressPage
	tr      services.ProxyTransport
	src     services.ConnectionProbeSource
	headers []services.HTTPHeader
	config  string // конфиг работающего ядра

	mu    sync.Mutex
	saved addressSaved
}

func (r *addressRun) snapshot() addressSaved {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.saved
	out.Stages = make(map[uint32]services.ConnectionTestStage, len(r.saved.Stages))
	for k, v := range r.saved.Stages {
		out.Stages[k] = v
	}
	return out
}

// set меняет прогон и показывает его.
func (r *addressRun) set(change func(*addressSaved)) {
	r.mu.Lock()
	change(&r.saved)
	r.mu.Unlock()
	now := r.snapshot()
	fyne.Do(func() {
		if r.page.runStop != nil && !r.page.closed {
			r.page.showResult(now)
		}
	})
}

func (r *addressRun) do(ctx context.Context) {
	tun, err := config.ConfigHasTun(r.config)
	tun = tun || err != nil
	types, _ := config.OutboundTypes(r.config) // не прочитан — тип просто не назван
	depth := r.saved.depth()

	var wait sync.WaitGroup
	if depth != services.DepthDNS {
		wait.Add(1)
		go func() {
			defer wait.Done()
			way := nettools.RouteReport{Outcome: nettools.OutcomeUnsupported}
			if decide := nettools.NewRouteDecider(r.tr, tun, types); decide != nil {
				limited, cancel := context.WithTimeout(ctx, services.ConnectionTestTimeout)
				defer cancel()
				way = decide(limited, nettools.RouteQuery{URL: r.saved.Link, App: r.saved.App, SourceIP: r.saved.Device})
			}
			if ctx.Err() == nil {
				owners := r.page.w.ac.RuleSetOwners(r.page.w.target.MachineID)
				r.set(func(s *addressSaved) { s.Way, s.Owners = &way, owners })
			}
		}()
	}
	if depth != services.DepthRoute {
		r.probe(ctx, services.ConnectionProbe{
			URL: r.saved.Link, Headers: r.headers, Depth: depth, Fresh: r.saved.Fresh, ProcessPath: r.saved.App, SourceIP: r.saved.Device,
			AppDNS: tun || depth == services.DepthDNS,
		})
	}
	wait.Wait()

	r.mu.Lock()
	defer r.mu.Unlock()
	s := &r.saved
	switch {
	case depth == services.DepthDNS:
		way := nettools.RouteReport{DNS: nettools.DNSOfStages(s.Stages)}
		s.Way = &way
	case depth != services.DepthRoute && s.Way != nil:
		way, differs := nettools.RealRoute(*s.Way, s.Stages, r.tr, types)
		if differs {
			debuglog.InfoLog("diagnostics: address check %s: expected %s, the connection went %s", s.Link, wayLogText(*s.Way), wayLogText(way))
		}
		s.Way, s.NameLost = &way, differs && depth == services.DepthConnect
	}
}

func (r *addressRun) probe(ctx context.Context, probe services.ConnectionProbe) {
	res, err := r.src.ConnectionProbe(ctx, probe, func(st services.ConnectionTestStage) {
		r.set(func(s *addressSaved) { s.Stages[st.ID] = st })
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case ctx.Err() != nil: // остановил человек
	case errors.Is(err, services.ErrConnectionTestUnsupported):
		r.saved.ErrText = locale.T("Update the core to see the check stages.")
	case err != nil:
		debuglog.WarnLog("diagnostics: address check %s: %v", probe.URL, err)
		r.saved.ErrText = diagErrorLine(err.Error())
	default:
		r.saved.Res = &res
	}
}

// wayLogText — правило и Направление для журнала.
func wayLogText(r nettools.RouteReport) string {
	rule := "final"
	if r.Rule != nil && r.Rule.Text != nil {
		rule = *r.Rule.Text
	}
	return rule + " → " + diagPathText(r)
}

func (p *addressPage) showSaved(e *diagHistoryEntry) {
	s, ok := e.Payload.(addressSaved)
	if !ok {
		return
	}
	p.headersField.SetText(s.Headers)
	p.urlField.SetText(s.Link)
	p.setDepth(s.Depth)
	p.fresh.SetChecked(s.Fresh)
	p.device.SetText(s.Device)
	p.setProgram(s.App)
	p.clearResults()
	p.savedL.SetText(diagSavedCaption(e))
	p.savedL.Show()
	p.showResult(s)
	p.scroll.ScrollToTop()
}

// ─── выбор программы ───

func programName(path string) string {
	name := filepath.Base(strings.ReplaceAll(path, `\`, "/"))
	return strings.TrimSuffix(name, ".exe")
}

// showProgramPicker — запущенные программы с поиском. Путь программы, которая
// не запущена, вписывают в то же поле.
func showProgramPicker(win fyne.Window, onPick func(path string)) {
	list, err := platform.ListProcesses()
	if err != nil {
		debuglog.WarnLog("diagnostics: list of programs: %v", err)
	}
	showProgramList(win, list, onPick)
}

func showProgramList(win fyne.Window, all []platform.ProcessEntry, onPick func(path string)) {
	type program struct{ name, path string }
	var programs []program
	seen := map[string]bool{}
	for _, e := range all {
		if e.Path != "" && !seen[e.Path] {
			seen[e.Path] = true
			name := e.DisplayName
			if name == "" {
				name = programName(e.Path)
			}
			programs = append(programs, program{name, e.Path})
		}
	}
	sort.SliceStable(programs, func(i, j int) bool { return strings.ToLower(programs[i].name) < strings.ToLower(programs[j].name) })

	shown := programs
	var popup *widget.PopUp
	pick := func(path string) {
		popup.Hide()
		onPick(path)
	}
	view := widget.NewList(
		func() int { return len(shown) },
		func() fyne.CanvasObject {
			row := fynewidget.NewSettingsRow("name", "path", nil) // l10n-exempt: a template of a row
			row.Name.Wrapping, row.Note.Wrapping = fyne.TextWrapOff, fyne.TextWrapOff
			row.Name.Truncation, row.Note.Truncation = fyne.TextTruncateEllipsis, fyne.TextTruncateEllipsis
			return row
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= len(shown) {
				return
			}
			row, item := o.(*fynewidget.SettingsRow), shown[i]
			row.Name.SetText(item.name)
			row.SetNote(item.path)
			row.OnTapped = func() { pick(item.path) }
		})
	search := widget.NewEntry()
	search.SetPlaceHolder(locale.T("Name or path of a program"))
	search.OnChanged = func(text string) {
		text = strings.ToLower(strings.TrimSpace(text))
		shown = nil
		for _, item := range programs {
			if strings.Contains(strings.ToLower(item.name+" "+item.path), text) {
				shown = append(shown, item)
			}
		}
		view.Refresh()
	}
	search.OnSubmitted = func(text string) {
		if text = strings.TrimSpace(text); strings.ContainsAny(text, `/\`) {
			pick(text)
		} else if len(shown) > 0 {
			pick(shown[0].path)
		}
	}
	head := container.NewVBox(sectionHeader(locale.T("Program")), search)
	foot := container.NewHBox(widget.NewButton(locale.T("Any program"), func() { pick("") }))
	cancel := widget.NewButton(locale.T("Cancel"), func() { popup.Hide() })
	popup = widget.NewModalPopUp(container.NewBorder(head, container.NewBorder(nil, nil, foot, cancel), nil, nil, view), win.Canvas())
	size := win.Canvas().Size()
	popup.Resize(fyne.NewSize(fyne.Min(560, size.Width-4*theme.Padding()), fyne.Min(520, size.Height-4*theme.Padding())))
	popup.Show()
	win.Canvas().Focus(search)
}

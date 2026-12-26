// File diagnostics_address.go — страница «Address check» окна Diagnostics: куда
// пойдёт адрес и открывается ли он.
//
// «Куда пойдёт» считается по Enter, по выбору адреса из списка и по кнопке в
// блоке, не при наборе: недописанные имена в DNS не уходят. Ядро называет правило
// и путь, сайт не открывается. Проверка по кнопке открывает сайт через
// работающее ядро: этапы, ответ сервера, история прогонов (SPEC 199).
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
	depth        *widget.Select
	headersField *widget.Entry
	headersRow   *fyne.Container
	headersBtn   *widget.Button
	fresh        *fynewidget.Switch
	run          *widget.Button

	errL     *widget.Label
	where    diagSlot
	verdict  diagSlot
	savedL   *fynewidget.Label
	connectL *fynewidget.Label
	stages   *fyne.Container
	response *fyne.Container
	history  *diagHistoryBlock
	scroll   *container.Scroll

	filling    bool // адрес ставит окно, а не человек: путь не считается
	routeRun   int  // номер расчёта: новый отменяет прежний
	routeStop  context.CancelFunc
	routeShown string // что стоит в блоке «куда пойдёт», чтобы не рисовать то же
	runStop    context.CancelFunc
	closed     bool
}

// diagDepths — глубина проверки по порядку списка.
var diagDepths = []string{services.DepthHTTP, services.DepthConnect, services.DepthRoute, services.DepthDNS}

func diagDepthNames() []string {
	return []string{locale.T("Full"), locale.T("Connection only"), locale.T("Route"), "DNS"}
}

func diagDepthNote(i int) string {
	switch i {
	case 1:
		return locale.T("Connects to the server and sends nothing to the site")
	case 2:
		return locale.T("The rule and the server, without a connection")
	case 3:
		return locale.T("Only the DNS answer")
	}
	return ""
}

func newAddressPage(w *diagWindow) diagPage {
	p := &addressPage{w: w, wheel: components.NewWheelThrough(), where: newDiagSlot(), verdict: newDiagSlot()}

	p.urlField = widget.NewSelectEntry(diagnosticsOptions())
	p.urlField.SetPlaceHolder("example.com") // l10n-exempt: sample host
	p.headersField = widget.NewMultiLineEntry()
	p.headersField.SetPlaceHolder("Origin: https://example.com") // l10n-exempt: sample header
	p.headersField.SetMinRowsVisible(3)
	p.headersField.SetText(formatHeaders(diagnosticChecks[0].Headers))
	p.urlField.SetText(diagnosticChecks[0].Value)
	p.lastText = p.urlField.Text
	p.urlField.OnChanged = p.addressEdited
	p.urlField.OnSubmitted = func(string) { p.askRoute() }

	p.appButton = widget.NewButtonWithIcon("", icons.ChevronRight, func() {
		showProgramPicker(w.win, p.setProgram)
	})
	p.appButton.IconPlacement = widget.ButtonIconTrailingText
	p.appClear = widget.NewButtonWithIcon("", icons.Close, func() { p.setProgram("") })
	p.appClear.Importance = widget.LowImportance
	p.device = widget.NewEntry()
	p.device.SetPlaceHolder("192.168.1.20") // l10n-exempt: sample address
	p.device.OnChanged = func(string) { p.edited(); p.resetRoute() }
	p.device.OnSubmitted = func(string) { p.askRoute() }

	names := diagDepthNames()
	depthRow := fynewidget.NewSettingsRow(locale.T("Depth"), diagDepthNote(0), nil)
	p.depth = widget.NewSelect(names, func(string) {
		depthRow.SetNote(diagDepthNote(p.depth.SelectedIndex()))
		p.edited()
	})
	p.depth.Selected = names[0]
	depthRow.Compact = true
	depthRow.SetControl(fynewidget.FitSelect(p.depth))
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
	p.errL, p.savedL, p.connectL = diagErrorLabel(), diagnosticsCaption(""), diagnosticsCaption(
		locale.T("“Connection only” sends no data, so rules by domain are not matched. Take “Full” to see the route of a rule by domain."))
	p.savedL.Hide()
	p.connectL.Hide()
	p.stages, p.response = container.NewVBox(), container.NewVBox()
	p.history = newDiagHistoryBlock(diagHistoryFor(diagHistoryURL, w.target), p.showSaved)

	who := fynewidget.NewSettingsRow(locale.T("Program"), locale.T("Rules may depend on the program"), container.NewHBox(p.appClear, p.appButton))
	if w.remote() {
		// Программ другой машины лаунчер не видит; на роутере правила зависят от устройства.
		who = fynewidget.NewSettingsRow(locale.T("Device in its network"), locale.T("Rules may depend on the device. Empty — any."), fynewidget.FixedWidth(180, p.wheel.Wrap(p.device)))
	}
	p.showProgram()
	check := fynewidget.NewSettingsBlock(locale.T("Check"),
		depthRow,
		fynewidget.NewSettingsRow(locale.T("Headers"), "", p.headersBtn),
		p.headersRow,
		fynewidget.NewSettingsRow(locale.T("From scratch"), locale.T("Bypass the DNS cache and open new connections"), p.fresh),
	)
	p.scroll = diagPageBody(p.wheel,
		fynewidget.NewSettingsBlock("", diagField(p.wheel, locale.T("Site"), p.urlField), who),
		container.NewGridWithColumns(2, p.where.Container, container.NewVBox(check)),
		diagLeft(p.run),
		p.errL, p.savedL, p.verdict.Container, p.connectL, diagSections(p.stages, p.response), p.history.box,
	)
	p.showRunning(false)
	return diagPage{
		content: p.scroll,
		shown: func() {
			if w.site != "" && w.site != p.urlField.Text {
				p.filling = true
				p.urlField.SetText(w.site)
				p.filling = false
			}
			if p.routeShown == "" {
				p.resetRoute()
			}
		},
		vpnChanged: func() {
			p.showRunning(p.runStop != nil)
			p.resetRoute()
		},
		stop: func() {
			p.closed = true
			p.dropRoute()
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
		if text == c.Label {
			p.headersField.SetText(formatHeaders(c.Headers))
			p.urlField.SetText(c.Value)
			p.askRoute()
			return
		}
	}
	if text == p.lastText {
		return
	}
	// Недавний адрес подставлен целиком — его выбрали; буква за буквой — набирают.
	picked := isRecentURL(text) && len(text)-len(p.lastText) != 1
	p.lastText = text
	p.w.site = strings.TrimSpace(text)
	p.edited()
	p.resetRoute()
	if picked && !p.filling {
		p.askRoute()
	}
}

// edited — итог на экране относится к прошлым условиям.
func (p *addressPage) edited() {
	if p.runStop == nil {
		p.clearResults()
	}
}

func (p *addressPage) clearResults() {
	setDiagError(p.errL, "")
	p.savedL.Hide()
	p.connectL.Hide()
	if len(p.verdict.Objects) > 0 {
		p.verdict.show()
	}
	for _, box := range []*fyne.Container{p.stages, p.response} {
		if len(box.Objects) > 0 {
			box.Objects = nil
			box.Refresh()
		}
	}
}

func (p *addressPage) setProgram(path string) {
	if p.app == path {
		return
	}
	p.app = path
	p.showProgram()
	p.edited()
	p.resetRoute()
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

// ─── куда пойдёт ───

func (p *addressPage) dropRoute() {
	p.routeRun++
	if p.routeStop != nil {
		p.routeStop()
		p.routeStop = nil
	}
}

// resetRoute — человек что-то поменял, прежний путь к этому не относится: в
// блоке снова кнопка.
func (p *addressPage) resetRoute() {
	p.dropRoute()
	if p.closed {
		return
	}
	_, state := p.w.core()
	switch {
	case state != diagCoreReady:
		p.showRouteText(diagWhyNoRoute(state))
	case strings.TrimSpace(p.urlField.Text) == "":
		p.showRouteText(locale.T("Enter a site to see where it goes"))
	default:
		p.showWhere("?", p.routeButton())
	}
}

func (p *addressPage) routeButton() fyne.CanvasObject {
	return fynewidget.SettingsContent(container.NewVBox(
		widget.NewButton(locale.T("Show the way"), p.askRoute),
		diagnosticsCaption(locale.T("The site is not opened, only a DNS query goes out"))))
}

// askRoute считает путь; новый расчёт отменяет прежний.
func (p *addressPage) askRoute() {
	if _, state := p.w.core(); p.closed || state != diagCoreReady {
		return
	}
	link, err := nettools.ParseURL(p.urlField.Text)
	if err != nil {
		setDiagError(p.errL, locale.T("Enter an http or https address."))
		return
	}
	setDiagError(p.errL, "")
	p.dropRoute()
	p.countRoute(p.routeRun, link)
}

func diagWhyNoRoute(state diagCoreState) string {
	switch state {
	case diagCoreClassic:
		return locale.T("In the classic mode the core does not tell the route. Switch to the daemon mode to see it.")
	case diagCoreGone:
		return locale.T("The machine's core does not answer.")
	}
	return locale.T("Start the VPN to see where it goes")
}

func (p *addressPage) countRoute(run int, link string) {
	tr, _ := p.w.core()
	path := p.w.ac.FileService.ConfigPath
	if p.w.remote() {
		path = platform.GetRemoteConfigPathFor(p.w.ac.FileService.Layout.Data, p.w.target.MachineID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), services.ConnectionTestTimeout)
	p.routeStop = cancel
	p.showRouteText(locale.T("Finding the way…"))
	q := nettools.RouteQuery{URL: link, App: p.app}
	if p.w.remote() {
		q.SourceIP = strings.TrimSpace(p.device.Text)
	}
	go func() {
		defer cancel()
		tun, err := config.ConfigHasTun(path)
		types, _ := config.OutboundTypes(path) // не прочитан — тип просто не назван
		decide := nettools.NewRouteDecider(tr, tun || err != nil, types)
		out := nettools.RouteReport{Outcome: nettools.OutcomeUnsupported}
		if decide != nil {
			out = decide(ctx, q)
		}
		var owners map[string]core.RuleSetOwner
		if out.RuleSet != nil || len(out.RuleSets) > 0 {
			owners = p.w.ac.RuleSetOwners(p.w.target.MachineID)
		}
		fyne.Do(func() {
			if run != p.routeRun || p.closed {
				return
			}
			p.routeStop = nil
			p.showRoute(out, owners)
		})
	}()
}

// showRouteText — одна строка вместо пути.
func (p *addressPage) showRouteText(text string) {
	p.showWhere(text, fynewidget.NewSettingsRow(text, "", nil))
}

// showWhere рисует блок; то же самое второй раз не рисуется.
func (p *addressPage) showWhere(key string, rows ...fyne.CanvasObject) {
	if p.routeShown == key {
		return
	}
	p.routeShown = key
	p.where.show(fynewidget.NewSettingsBlock(locale.T("Where it goes"), rows...))
}

func (p *addressPage) showRoute(r nettools.RouteReport, owners map[string]core.RuleSetOwner) {
	if r.Outcome != nettools.OutcomeOK || r.Route == nil || r.Rule == nil {
		note := r.Error
		if r.DNS.Error != "" {
			note = r.DNS.Error
		}
		if r.Outcome == nettools.OutcomeBusy {
			note = locale.T("Too many checks at once, try again")
		}
		p.showWhere("!"+note, fynewidget.NewSettingsRow(locale.T("The way is not known"), note, nil), p.routeButton())
		return
	}
	name, note := locale.T("Through the VPN"), ""
	switch {
	case r.Route.Blocked:
		name = locale.T("Blocked")
	case r.Route.Direct:
		name = locale.T("Directly, without the VPN")
	default:
		note = diagPathText(r)
	}
	way := fynewidget.NewSettingsRow(name, note, nil)
	if r.Route.Blocked {
		way.Name.Importance = widget.DangerImportance
	}
	value, rule := "", ""
	switch {
	case r.Rule.Final:
		value, rule = locale.T("By default"), locale.T("No rule matched")
	case r.Rule.Text != nil:
		rule = *r.Rule.Text
	}
	if r.RuleSet != nil {
		set := owners[*r.RuleSet]
		value = set.Rule
		if value == "" {
			value = *r.RuleSet
		}
	}
	address, server := "—", ""
	if n := len(r.DNS.Addresses); n > 0 {
		address = r.DNS.Addresses[0]
		if n > 1 {
			address += " +" + strconv.Itoa(n-1)
		}
	}
	switch {
	case r.DNS.Error != "":
		server = r.DNS.Error
	case r.DNS.Server != nil:
		server = locale.Tf("Answered by %s", *r.DNS.Server)
	}
	rows := []fyne.CanvasObject{way, diagHalfRow(locale.T("Rule"), value, rule), diagHalfRow(locale.T("Address from DNS"), address, server)}
	key := []string{name, note, value, rule, address, server}
	setName := func(tag string) string {
		if name := owners[tag].Set; name != "" {
			return name
		}
		return tag
	}
	var others []string
	for _, tag := range r.RuleSets {
		if r.RuleSet == nil || tag != *r.RuleSet {
			others = append(others, setName(tag))
		}
	}
	sets := strings.Join(others, ", ")
	switch {
	case r.RuleSet != nil:
		set, also := setName(*r.RuleSet), ""
		if sets != "" {
			also = locale.Tf("Also in the sets: %s", sets)
		}
		rows = append(rows, diagHalfRow(locale.T("Rule set"), set, also))
		key = append(key, set, also)
	case sets != "":
		rows = append(rows, fynewidget.NewSettingsRow(locale.T("In the rule sets"), sets, nil))
		key = append(key, sets)
	}
	for _, u := range diagUnknownRules(r.Findings) {
		title := locale.T("Rule not checked")
		if len(u.rules) > 1 {
			title = locale.Tf("Rules not checked: %d", len(u.rules))
		}
		shown := u.rules
		if len(shown) > unknownRulesShown {
			shown = append(append([]string{}, shown[:unknownRulesShown]...), "…")
		}
		rules := strings.Join(shown, "\n")
		row := fynewidget.NewSettingsRow(title, u.reason, nil)
		row.SetWide(monoLabel(rules))
		rows = append(rows, row)
		key = append(key, title, u.reason, rules)
	}
	for _, f := range r.Findings {
		title, text := diagFinding(f)
		if title == "" {
			continue
		}
		rows = append(rows, fynewidget.NewSettingsRow(title, text, nil))
		key = append(key, title, text)
	}
	p.showWhere(strings.Join(key, "\n"), rows...)
}

func diagPathText(r nettools.RouteReport) string {
	names := make([]string, 0, len(r.Path))
	for _, s := range r.Path {
		names = append(names, s.Tag)
	}
	return strings.Join(names, " → ")
}

// unknownRulesShown — столько нерешённых правил названо; остальные — «…».
const unknownRulesShown = 5

type diagUnknown struct {
	reason string
	rules  []string
}

// diagUnknownRules — правила, исход которых ядро назвать не может, по причинам:
// у адреса без имени так отвечает каждое правило по домену.
func diagUnknownRules(findings []string) []diagUnknown {
	var out []diagUnknown
	for _, f := range findings {
		rest := strings.TrimPrefix(f, nettools.FindingNotEvaluated+": ")
		if rest == f {
			continue
		}
		reason, rule, _ := strings.Cut(rest, ": ")
		switch reason {
		case "the domain of the connection is unknown":
			reason = locale.T("The core learns the name of the site from the first packets, here it is not known. The rule may fire or may not.")
		case "the address of the domain is unknown":
			reason = locale.T("The core does not know the address of the site here. The rule may fire or may not.")
		case "the protocol of the connection is unknown":
			reason = locale.T("The core learns the protocol from the first packets, here it is not known. The rule may fire or may not.")
		case "the client of the connection is unknown":
			reason = locale.T("The core learns the client (Chrome, Safari) from the first packets, here it is not known. The rule may fire or may not.")
		}
		at := -1
		for i := range out {
			if out[i].reason == reason {
				at = i
			}
		}
		if at < 0 {
			out, at = append(out, diagUnknown{reason: reason}), len(out)
		}
		out[at].rules = append(out[at].rules, rule)
	}
	return out
}

// diagFinding — вывод ядра о пути словами; "" — показывать нечего.
func diagFinding(code string) (title, text string) {
	switch code {
	case "ip_rules_not_evaluated":
		return locale.T("Rules by IP were not checked: the address is not known"), ""
	case "excluded_from_vpn":
		return locale.T("This program does not go through the VPN. The way shown is conditional"), ""
	case "resolve_cycle":
		return locale.T("Resolve cycle: the address of a server is resolved through itself"), ""
	case "quic_rejected":
		return locale.T("UDP 443 is rejected: browsers go over to TCP"), ""
	}
	return "", ""
}

// ─── проверка ───

func (p *addressPage) showRunning(on bool) {
	_, state := p.w.core()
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
	for _, d := range []fyne.Disableable{p.urlField, p.headersField, p.depth, p.fresh, p.appButton, p.appClear, p.device} {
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
	tr, _ := p.w.core()
	src, ok := tr.(services.ConnectionProbeSource)
	if !ok {
		setDiagError(p.errL, errEndpointSourceGone.Error())
		return
	}
	rememberDiagnosticsURL(link)
	p.urlField.SetOptions(diagnosticsOptions())
	p.clearResults()
	p.askRoute()

	depth := p.depth.SelectedIndex()
	probe := services.ConnectionProbe{
		URL: link, Headers: headers, Depth: diagDepths[depth], Fresh: p.fresh.Checked, ProcessPath: p.app,
		AppDNS: diagDepths[depth] == services.DepthDNS || diagDepths[depth] == services.DepthRoute,
	}
	if p.w.remote() {
		probe.SourceIP = strings.TrimSpace(p.device.Text)
	}
	saved := addressSaved{Link: link, Headers: p.headersField.Text, Depth: depth, App: p.app, Device: probe.SourceIP, Fresh: probe.Fresh}
	ctx, cancel := context.WithCancel(context.Background())
	p.runStop = cancel
	p.showRunning(true)
	fillDiagnosticsStages(p.stages, nil, nil)
	go func() {
		defer cancel()
		var mu sync.Mutex
		stages := map[uint32]services.ConnectionTestStage{}
		snapshot := func() map[uint32]services.ConnectionTestStage {
			mu.Lock()
			defer mu.Unlock()
			out := make(map[uint32]services.ConnectionTestStage, len(stages))
			for k, v := range stages {
				out[k] = v
			}
			return out
		}
		res, err := src.ConnectionProbe(ctx, probe, func(st services.ConnectionTestStage) {
			mu.Lock()
			stages[st.ID] = st
			mu.Unlock()
			now := snapshot()
			fyne.Do(func() {
				if p.runStop != nil && !p.closed {
					fillDiagnosticsStages(p.stages, now, nil)
				}
			})
		})
		saved.Stages = snapshot()
		switch {
		case ctx.Err() != nil: // остановил человек
		case errors.Is(err, services.ErrConnectionTestUnsupported):
			saved.ErrText = locale.T("Update the core to see the check stages.")
		case err != nil:
			debuglog.WarnLog("diagnostics: address check %s: %v", link, err)
			saved.ErrText = err.Error()
		default:
			saved.Res = &res
		}
		fyne.Do(func() {
			p.runStop = nil
			if p.closed {
				return
			}
			p.showRunning(false)
			p.showResult(saved)
			text, level := urlCheckResultText(saved.Res, saved.Stages, saved.ErrText)
			p.history.add(&diagHistoryEntry{At: time.Now(), Title: link, Result: text, Level: level, Payload: saved})
		})
	}()
}

// addressSaved — прогон для показа из истории.
type addressSaved struct {
	Link, Headers, App, Device string
	Depth                      int
	Fresh                      bool
	Stages                     map[uint32]services.ConnectionTestStage
	Res                        *services.ConnectionTestResult
	ErrText                    string
}

func (p *addressPage) showResult(s addressSaved) {
	text, level := urlCheckResultText(s.Res, s.Stages, s.ErrText)
	if s.Res != nil && s.Res.Status > 0 && s.Res.Status < 400 {
		text = locale.Tf("Opens · %d ms", s.Res.Elapsed.Milliseconds())
	}
	imp := widget.SuccessImportance
	switch level {
	case diagLevelWarning:
		imp = widget.WarningImportance
	case diagLevelError:
		imp = widget.DangerImportance
	case diagLevelStopped:
		imp = widget.MediumImportance
	}
	p.verdict.show(diagVerdict(text, imp))
	if diagDepths[s.Depth] == services.DepthConnect {
		p.connectL.Show()
	}
	if s.ErrText == "" {
		fillDiagnosticsStages(p.stages, s.Stages, s.Res)
	} else {
		p.stages.Objects = nil
		p.stages.Refresh()
	}
	if s.Res != nil && diagDepths[s.Depth] == services.DepthHTTP {
		fillDiagnosticsResponse(p.response, connTestReply(*s.Res), true, false)
	}
}

func (p *addressPage) showSaved(e *diagHistoryEntry) {
	s, ok := e.Payload.(addressSaved)
	if !ok {
		return
	}
	p.headersField.SetText(s.Headers)
	p.filling = true
	p.urlField.SetText(s.Link)
	p.filling = false
	p.depth.SetSelectedIndex(s.Depth)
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

// File diagnostics_address_result.go — итог «Address check»: куда пойдёт адрес,
// под ним этапы — DNS, соединение, TLS, ответ. Отдельного этапа «маршрут» нет:
// его подробности раскрывает первая строка «куда пойдёт».
package ui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// addressResultText — итог строкой истории и его уровень.
func addressResultText(s addressSaved) (string, int) {
	if s.blocked() {
		text := locale.T("Blocked")
		if name := s.ruleName(); name != "" {
			text = locale.Tf("Blocked by the rule “%s”", name)
		}
		if s.depth() == services.DepthRoute {
			return text, diagLevelSuccess // спрашивали только путь, и он известен
		}
		return text, diagLevelError
	}
	switch s.depth() {
	case services.DepthRoute:
		if s.Way == nil {
			return locale.T("Stopped"), diagLevelStopped
		}
		if !wayKnown(*s.Way) {
			return locale.T("The way is not known"), diagLevelError
		}
		name, path := wayText(*s.Way)
		if path != "" {
			name += " · " + path
		}
		return name, diagLevelSuccess
	case services.DepthDNS:
		if s.Way != nil && len(s.Way.DNS.Addresses) > 0 {
			return s.Way.DNS.Addresses[0], diagLevelSuccess
		}
		if s.Way != nil && s.Way.DNS.Error != "" {
			return diagErrorLine(s.Way.DNS.Error), diagLevelError
		}
		if target, err := nettools.ParseTarget(s.Link); err == nil && target.Kind() == nettools.KindIP {
			return locale.T("This is an IP address, DNS is not asked"), diagLevelStopped
		}
		if checkPassed(s.Res) {
			return locale.T("No records"), diagLevelWarning
		}
	}
	if s.ErrText == "" && s.Res != nil && s.Res.RootCause != 0 {
		// Этап — тем же словом, что строкой ниже, а не именем стадии ядра.
		for step, part := range addressSteps(s.Stages) {
			if hasCause(part, s.Res) {
				return diagFailedAt(stepName(step), part[s.Res.RootCause].Error), diagLevelError
			}
		}
	}
	return urlCheckResultText(s.Res, s.Stages, s.ErrText)
}

// blocked — адрес не пустило правило: дальше маршрута соединение не шло.
func (s addressSaved) blocked() bool {
	return s.Way != nil && s.depth() != services.DepthDNS && wayKnown(*s.Way) && s.Way.Route.Blocked
}

// ruleName — сработавшее правило: имя из настроек, без него набор или условие.
func (s addressSaved) ruleName() string {
	r := *s.Way
	if r.RuleSet != nil {
		if name := s.Owners[*r.RuleSet].Rule; name != "" {
			return name
		}
		return s.setName(*r.RuleSet)
	}
	if r.Rule != nil && r.Rule.Text != nil {
		return *r.Rule.Text
	}
	return ""
}

func (s addressSaved) setName(tag string) string {
	if name := s.Owners[tag].Set; name != "" {
		return name
	}
	return tag
}

// showResult рисует прогон, идущий или законченный.
func (p *addressPage) showResult(s addressSaved) {
	var out []fyne.CanvasObject
	depth := s.depth()
	steps := addressSteps(s.Stages)
	if s.Way != nil && depth != services.DepthDNS {
		out = append(out, fynewidget.NewSettingsBlock(locale.T("Where it goes"), whereRows(s, steps[stepRoute], p.fold)...))
		if s.NameLost {
			out = append(out, diagnosticsCaption(locale.T("“Connection only” sends no data, so rules by domain are not matched. Take “Full” to see the route of a rule by domain.")))
		}
	}
	switch {
	case s.Running:
		out = append(out, diagVerdict(locale.T("Checking…"), widget.MediumImportance))
	case depth == services.DepthDNS && s.Way != nil && len(s.Way.DNS.Addresses) > 0:
		out = append(out, fynewidget.NewSettingsBlock("", diagCopyRow(locale.T("Address from DNS"), strings.Join(s.Way.DNS.Addresses, "\n")),
			diagValueRow(locale.T("DNS server"), dnsServerText(s.Way.DNS), "")))
	case depth != services.DepthRoute || s.Way == nil:
		text, level := addressResultText(s)
		imp := widget.SuccessImportance
		switch level {
		case diagLevelWarning:
			imp = widget.WarningImportance
		case diagLevelError:
			imp = widget.DangerImportance
		case diagLevelStopped:
			imp = widget.MediumImportance
		}
		out = append(out, diagVerdict(text, imp))
	}
	if depth == services.DepthHTTP || depth == services.DepthConnect {
		var rows []fyne.CanvasObject
		times := stepTimes(steps, s.Res)
		for _, step := range []int{stepDNS, stepConnection, stepTLS, stepReply} {
			if step > stepDNS && s.blocked() {
				break
			}
			if part := steps[step]; len(part) > 0 {
				rows = append(rows, stepRows(step, part, times[step], s, p.fold)...)
			}
		}
		if len(rows) > 0 {
			out = append(out, fynewidget.NewSettingsBlock("", rows...))
		}
		if s.Res != nil {
			if s.Res.StagesTruncated {
				out = append(out, diagnosticsCaption(locale.T("Too many stages — the tree is incomplete.")))
			}
			for _, f := range s.Res.Findings {
				if s.shows(f.Code) {
					out = append(out, stageFinding(f))
				}
			}
		}
	}
	p.out.show(out...)
}

// rowFold — раскрыта ли строка этапа и что делать, когда её раскрыли или
// свернули.
type rowFold struct {
	open   bool
	turned func(open bool)
}

// fold — строка этапа step: каждое событие прогона рисует итог заново, поэтому
// выбор человека помнит страница, до следующего прогона (clearResults). Он
// главнее byDefault — раскрытия этапа, на котором проверка упала.
func (p *addressPage) fold(step int, byDefault bool) rowFold {
	open, chosen := p.folds[step]
	if !chosen {
		open = byDefault
	}
	return rowFold{open: open, turned: func(open bool) {
		if p.folds == nil {
			p.folds = map[int]bool{}
		}
		p.folds[step] = open
		p.out.Refresh()
	}}
}

// ─── куда пойдёт ───

func wayKnown(r nettools.RouteReport) bool {
	return r.Outcome == nettools.OutcomeOK && r.Route != nil && r.Rule != nil
}

func wayText(r nettools.RouteReport) (name, path string) {
	switch {
	case r.Route.Blocked:
		return locale.T("Blocked"), ""
	case r.Route.Direct:
		return locale.T("Directly, without the VPN"), ""
	}
	return locale.T("Through the VPN"), diagPathText(r)
}

func diagPathText(r nettools.RouteReport) string {
	names := make([]string, 0, len(r.Path))
	for _, s := range r.Path {
		names = append(names, s.Tag)
	}
	return strings.Join(names, " → ")
}

func dnsServerText(d nettools.RouteDNS) string {
	if d.Server == nil {
		return "—"
	}
	return *d.Server
}

// whereRows — строки блока; route — этапы маршрута настоящего соединения, их
// раскрывает первая строка.
func whereRows(s addressSaved, route map[uint32]services.ConnectionTestStage, fold func(step int, byDefault bool) rowFold) []fyne.CanvasObject {
	r := *s.Way
	if !wayKnown(r) {
		note := diagErrorLine(r.Error)
		if r.DNS.Error != "" {
			note = diagErrorLine(r.DNS.Error)
		}
		if r.Outcome == nettools.OutcomeBusy {
			note = locale.T("Too many checks at once, try again")
		}
		return unfolding(locale.T("The way is not known"), note, nil, stagePart(route, s), fold(stepRoute, hasCause(route, s.Res)))
	}
	name, path := wayText(r)
	rows := unfolding(name, path, nil, stagePart(route, s), fold(stepRoute, hasCause(route, s.Res) && !r.Route.Blocked))
	if r.Route.Blocked {
		rows[0].(*fynewidget.SettingsRow).Name.Importance = widget.DangerImportance
	}
	value, rule := "", ""
	switch {
	case r.Rule.Final:
		value, rule = locale.T("By default"), locale.T("No rule matched")
	case r.Rule.Text != nil:
		rule = *r.Rule.Text
	}
	if r.RuleSet != nil {
		value = s.ruleName()
	}
	rows = append(rows, diagValueRow(locale.T("Rule"), value, rule))

	var others []string
	for _, tag := range r.RuleSets {
		if r.RuleSet == nil || tag != *r.RuleSet {
			others = append(others, s.setName(tag))
		}
	}
	sets := strings.Join(others, ", ")
	switch {
	case r.RuleSet != nil:
		also := ""
		if sets != "" {
			also = locale.Tf("Also in the sets: %s", sets)
		}
		rows = append(rows, diagValueRow(locale.T("Rule set"), s.setName(*r.RuleSet), also))
	case sets != "":
		rows = append(rows, fynewidget.NewSettingsRow(locale.T("In the rule sets"), sets, nil))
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
		server = diagErrorLine(r.DNS.Error)
	case r.DNS.Server != nil:
		server = locale.Tf("Answered by %s", *r.DNS.Server)
	}
	rows = append(rows, diagValueRow(locale.T("Address from DNS"), address, server))

	for _, u := range diagUnknownRules(r.Findings) {
		title := locale.T("Rule not checked")
		if len(u.rules) > 1 {
			title = locale.Tf("Rules not checked: %d", len(u.rules))
		}
		shown := u.rules
		if len(shown) > unknownRulesShown {
			shown = append(append([]string{}, shown[:unknownRulesShown]...), "…")
		}
		row := fynewidget.NewSettingsRow(title, u.reason, nil)
		row.SetWide(monoLabel(strings.Join(shown, "\n")))
		rows = append(rows, row)
	}
	for _, f := range r.Findings {
		if text := diagFinding(f); text != "" && s.shows(f) {
			rows = append(rows, fynewidget.NewSettingsRow(text, "", nil))
		}
	}
	return rows
}

// unknownRulesShown — столько нерешённых правил названо; остальные — «…».
const unknownRulesShown = 5

type diagUnknown struct {
	reason string
	rules  []string
}

// findingQUICRejected — UDP 443 не пускает правило.
const findingQUICRejected = "quic_rejected"

// shows — вывод ядра относится к итогу: у адреса, заблокированного целиком,
// переходить на TCP некуда.
func (s addressSaved) shows(code string) bool {
	return code != findingQUICRejected || !s.blocked()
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
func diagFinding(code string) string {
	switch code {
	case "ip_rules_not_evaluated":
		return locale.T("Rules by IP were not checked: the address is not known")
	case "excluded_from_vpn":
		return locale.T("This program does not go through the VPN. The way shown is conditional")
	case "resolve_cycle":
		return locale.T("Resolve cycle: the address of a server is resolved through itself")
	case findingQUICRejected:
		return locale.T("UDP 443 is rejected: browsers go over to TCP")
	}
	return ""
}

// ─── этапы ───

const (
	stepRoute = iota
	stepDNS
	stepConnection
	stepTLS
	stepReply
)

func stepName(step int) string {
	switch step {
	case stepRoute:
		return locale.T("Route")
	case stepDNS:
		return "DNS"
	case stepConnection:
		return locale.TN(1, "Connection")
	case stepTLS:
		return "TLS"
	}
	return locale.T("Response")
}

// addressSteps — стадии ядра по этапам: этап решает верхняя стадия ветки.
func addressSteps(stages map[uint32]services.ConnectionTestStage) map[int]map[uint32]services.ConnectionTestStage {
	out := map[int]map[uint32]services.ConnectionTestStage{}
	for id, st := range stages {
		root := st
		for i := 0; i <= len(stages); i++ {
			up, ok := stages[root.Parent]
			if !ok || up.ID == root.ID {
				break
			}
			root = up
		}
		step := stepConnection
		switch root.Kind {
		case "route", "group", "chain":
			step = stepRoute
		case "app_dns":
			step = stepDNS
		case "target_tls":
			step = stepTLS
		case "first_byte", "http":
			step = stepReply
		}
		if out[step] == nil {
			out[step] = map[uint32]services.ConnectionTestStage{}
		}
		out[step][id] = st
	}
	return out
}

func hasCause(part map[uint32]services.ConnectionTestStage, res *services.ConnectionTestResult) bool {
	if res == nil || res.RootCause == 0 {
		return false
	}
	_, ok := part[res.RootCause]
	return ok
}

// checkPassed — путь прошёл целиком: неудачные попытки по дороге не отказ.
func checkPassed(res *services.ConnectionTestResult) bool {
	return res != nil && res.Error == "" && res.RootCause == 0 && !res.NoAnswer
}

// stepResult — чем кончился этап по его верхним стадиям: упал, прошёл или до
// него не дошло (skipped).
func stepResult(part map[uint32]services.ConnectionTestStage, res *services.ConnectionTestResult) string {
	if hasCause(part, res) {
		return services.StageFailed
	}
	passed := checkPassed(res)
	hasAddress := len(nettools.DNSOfStages(part).Addresses) > 0
	out := services.StageSkipped
	for _, st := range part {
		if _, inner := part[st.Parent]; inner && st.Parent != st.ID {
			continue
		}
		switch st.Result {
		case services.StageFailed:
			if hasAddress && st.Kind == "app_dns" {
				continue // адрес уже есть: второй запрос ничего не решает
			}
			if !passed {
				return services.StageFailed
			}
		case services.StageRunning:
			if out == services.StageSkipped {
				out = services.StageRunning
			}
		case services.StageOK, services.StageReused, services.StageNoAck:
			out = services.StageOK
		}
	}
	if passed {
		return services.StageOK
	}
	return out
}

// stepTimes — сколько занял каждый этап после предыдущих. Стадии ядра
// накладываются: TLS с сайтом начинается вместе с соединением и ждёт его, и по
// своим стадиям этап TLS включал бы время соединения. Вместе не больше времени
// всей проверки res: ядро округляет стадии отдельно от него.
func stepTimes(steps map[int]map[uint32]services.ConnectionTestStage, res *services.ConnectionTestResult) map[int]time.Duration {
	out := map[int]time.Duration{}
	var before time.Duration // конец предыдущих этапов
	for _, step := range []int{stepDNS, stepRoute, stepConnection, stepTLS, stepReply} {
		var from, to time.Duration
		first := true
		for _, st := range steps[step] {
			start := time.Duration(st.StartMs) * time.Millisecond
			if first || start < from {
				from, first = start, false
			}
			if end := start + st.Duration; end > to {
				to = end
			}
		}
		if first {
			continue
		}
		if res != nil && res.Elapsed > 0 && to > res.Elapsed {
			to = res.Elapsed
		}
		if from < before {
			from = before
		}
		if to > from {
			out[step] = to - from
		}
		if to > before {
			before = to
		}
	}
	return out
}

func stagePart(part map[uint32]services.ConnectionTestStage, s addressSaved) fyne.CanvasObject {
	if len(part) == 0 {
		return nil
	}
	return stageTree(part, s.Res, true)
}

// stepRows — этап строкой: что получилось, время; стрелка раскрывает стадии.
func stepRows(step int, part map[uint32]services.ConnectionTestStage, took time.Duration, s addressSaved, fold func(step int, byDefault bool) rowFold) []fyne.CanvasObject {
	host := ""
	if u, err := url.Parse(s.Link); err == nil {
		host = u.Hostname()
	}
	about := ""
	switch step {
	case stepDNS:
		dns := nettools.DNSOfStages(part)
		if len(dns.Addresses) > 0 {
			about = dns.Addresses[0]
		}
		if dns.Server != nil {
			about = strings.TrimPrefix(about+" · "+*dns.Server, " · ")
		}
	case stepConnection:
		if s.Way != nil && s.Way.Route != nil {
			about = s.Way.Route.Exit
		}
		if about == "" {
			about = firstSubject(part, "dial")
		}
	case stepTLS:
		about = host
	case stepReply:
		if s.Res != nil && s.Res.Status > 0 {
			about = fmt.Sprintf("%d · %s", s.Res.Status, diagBytes(len(s.Res.Body)))
		}
	}
	result := stepResult(part, s.Res)
	var value fyne.CanvasObject
	switch ms := took.Milliseconds(); {
	case result == services.StageFailed:
		value = diagValue(locale.T("Failed"), widget.DangerImportance)
	case result == services.StageOK && ms > 0:
		imp := widget.SuccessImportance
		if step == stepReply && s.Res != nil {
			_, imp = siteAnswerText(s.Res.Status)
		}
		value = diagValue(locale.Tf("%d ms", ms), imp)
	case result == services.StageSkipped:
		value = diagValue(locale.T("skipped"), widget.LowImportance)
	}
	detail := stageTree(part, s.Res, step == stepDNS)
	if step == stepReply && s.Res != nil && s.Res.Status > 0 {
		reply := container.NewVBox()
		fillDiagnosticsResponse(reply, connTestReply(*s.Res), true, false)
		detail = container.NewVBox(detail, reply)
	}
	return unfolding(stepName(step), about, value, detail, fold(step, hasCause(part, s.Res)))
}

func diagBytes(n int) string {
	if n < 1024 {
		return locale.Tf("%d B", n)
	}
	return locale.Tf("%.1f KB", float64(n)/1024)
}

func firstSubject(part map[uint32]services.ConnectionTestStage, kind string) string {
	var first *services.ConnectionTestStage
	for _, st := range part {
		st := st
		if st.Kind == kind && st.Subject != "" && (first == nil || st.ID < first.ID) {
			first = &st
		}
	}
	if first == nil {
		return ""
	}
	return first.Subject
}

// unfolding — строка со стрелкой и подробности под ней; detail nil — без стрелки.
func unfolding(name, note string, value, detail fyne.CanvasObject, fold rowFold) []fyne.CanvasObject {
	if detail == nil {
		return []fyne.CanvasObject{fynewidget.NewSettingsRow(name, note, value)}
	}
	body := fynewidget.SettingsContent(detail)
	icon := func() fyne.Resource {
		if body.Visible() {
			return icons.ChevronUp
		}
		return icons.ChevronDown
	}
	if !fold.open {
		body.Hide()
	}
	arrow := widget.NewButtonWithIcon("", icon(), nil)
	arrow.Importance = widget.LowImportance
	flip := func() {
		if body.Visible() {
			body.Hide()
		} else {
			body.Show()
		}
		arrow.SetIcon(icon())
		fold.turned(body.Visible())
	}
	arrow.OnTapped = flip
	control := fyne.CanvasObject(arrow)
	if value != nil {
		control = container.NewHBox(value, arrow)
	}
	row := fynewidget.NewSettingsRow(name, note, control)
	row.OnTapped = flip
	return []fyne.CanvasObject{row, body}
}

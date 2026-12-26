// File diagnostics_exits.go — страница «Which server opens it» окна Diagnostics:
// сайт напрямую и через серверы группы. Выбранный сервер не меняется, ответы
// появляются по мере готовности.
package ui

import (
	"context"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

type exitsPage struct {
	w      *diagWindow
	url    *widget.Entry
	group  *widget.Select
	run    *widget.Button
	errL   *widget.Label
	stateL *fynewidget.Label
	pastL  *fynewidget.Label // что увидит провайдер
	out    diagSlot
	stop   context.CancelFunc
	closed bool
}

func newExitsPage(w *diagWindow) diagPage {
	p := &exitsPage{w: w, errL: diagErrorLabel(), stateL: diagnosticsCaption(""), pastL: diagnosticsCaption(""), out: newDiagSlot()}
	wheel := components.NewWheelThrough()
	var sync func()
	p.url, sync = w.newSiteEntry(p.start)
	p.group = widget.NewSelect(nil, nil)
	p.run = diagMainButton("", p.start)
	body := diagPageBody(wheel,
		fynewidget.NewSettingsBlock("",
			diagField(wheel, locale.T("Site"), p.url),
			fynewidget.NewSettingsRow(locale.T("Servers"), locale.Tf("Up to %d: the selected one, then the fastest", nettools.DefaultExitsLimit), fynewidget.FitSelect(p.group)),
		),
		p.stateL, p.pastL, diagLeft(p.run), p.errL, p.out.Container,
		diagnosticsCaption(locale.T("The selected server does not change. A check takes a few kilobytes per server.")),
	)
	p.showState()
	return diagPage{
		content: body,
		shown:   func() { sync(); p.loadGroups() },
		vpnChanged: func() {
			p.showState()
			p.loadGroups()
		},
		stop: func() {
			p.closed = true
			if p.stop != nil {
				p.stop()
			}
		},
	}
}

// showState — кнопка и строка о том, что сейчас возможно.
func (p *exitsPage) showState() {
	_, state := p.w.core()
	text, able := "", true
	switch state {
	case diagCoreOff:
		text = locale.T("The VPN is off: only the direct way is checked. Start the VPN to try the servers.")
	case diagCoreClassic:
		text = locale.T("In the classic mode the core tells only whether an https site answers and how fast. An Auto group may change the server by itself for a moment after the check.")
	case diagCoreGone:
		text, able = locale.T("The machine's core does not answer."), false
	}
	setDiagNote(p.stateL, text)
	past := ""
	if state == diagCoreReady || state == diagCoreClassic {
		past = locale.T("The request also goes past the VPN: your provider will see the site name")
		if p.w.remote() {
			past = locale.T("The request also goes past the VPN: the provider of the machine will see the site name")
		}
	}
	setDiagNote(p.pastL, past)
	name := locale.T("Check now")
	if p.stop != nil {
		name, able = locale.TN(1, "Stop"), true
	}
	if p.run.Text != name {
		p.run.SetText(name)
	}
	if able {
		p.run.Enable()
	} else {
		p.run.Disable()
	}
}

func (p *exitsPage) loadGroups() {
	tr, state := p.w.core()
	path := p.w.ac.FileService.ConfigPath
	selected := ""
	if p.w.ac.APIService != nil {
		selected = p.w.ac.APIService.SelectedClashGroupIn(p.w.target.Scope)
	}
	remote := p.w.remote()
	go func() {
		var groups []string
		var err error
		if remote {
			if src, ok := tr.(interface{ Groups() ([]string, error) }); ok && state == diagCoreReady {
				groups, err = src.Groups()
			}
		} else {
			groups, _, err = config.GetSelectorGroupsFromConfig(path)
		}
		if err != nil {
			debuglog.DebugLog("diagnostics: groups: %v", err)
		}
		fyne.Do(func() {
			if p.closed || len(groups) == 0 || strings.Join(groups, "\n") == strings.Join(p.group.Options, "\n") {
				return
			}
			was := p.group.Selected
			p.group.SetOptions(groups)
			for _, want := range []string{was, selected, groups[0]} {
				if containsString(groups, want) {
					p.group.SetSelected(want)
					return
				}
			}
		})
	}()
}

func (p *exitsPage) start() {
	if p.stop != nil {
		p.stop()
		return
	}
	link, err := nettools.ParseURL(p.url.Text)
	if err != nil {
		p.out.show()
		setDiagError(p.errL, locale.T("Enter an http or https address."))
		return
	}
	setDiagError(p.errL, "")
	tr, state := p.w.core()
	if state == diagCoreGone {
		p.showState()
		return
	}
	check := nettools.ExitsCheck{URL: link, Direction: p.group.Selected}
	if state != diagCoreOff {
		check.Transport = tr
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.stop = cancel
	p.showState()
	p.show(nettools.ExitsReport{Outcome: nettools.OutcomeOK}, true)
	check.OnUpdate = func(r nettools.ExitsReport) {
		fyne.Do(func() {
			if p.stop != nil && !p.closed {
				p.show(r, true)
			}
		})
	}
	go func() {
		defer cancel()
		r, err := check.Run(ctx)
		fyne.Do(func() {
			p.stop = nil
			if p.closed {
				return
			}
			p.showState()
			if err != nil {
				p.out.show()
				setDiagError(p.errL, err.Error())
				return
			}
			p.show(r, false)
		})
	}()
}

func (p *exitsPage) show(r nettools.ExitsReport, running bool) {
	var out []fyne.CanvasObject
	s := r.Summary
	planned := s.Total
	if planned > nettools.DefaultExitsLimit {
		planned = nettools.DefaultExitsLimit
	}
	switch {
	case r.Outcome == nettools.OutcomeUnsupported:
		setDiagError(p.errL, locale.T("In the classic mode only https sites can be checked."))
		if r.Error == services.ErrConnectionTestUnsupported.Error() {
			setDiagError(p.errL, locale.T("Update the core to check sites through servers."))
		}
		p.out.show()
		return
	case !running && !r.Complete && planned == 0:
		out = append(out, diagVerdict(locale.T("Stopped"), widget.MediumImportance))
	case !running && !r.Complete:
		out = append(out, diagVerdict(locale.Tf("Stopped, checked %d of %d", s.Checked, planned), widget.MediumImportance))
	case running && s.Checked == 0:
		out = append(out, diagVerdict(locale.T("Checking…"), widget.MediumImportance))
	case s.Opened > 0 && s.Refused > 0:
		out = append(out, diagVerdict(locale.Tf("Opens through %d of %d, refused: %d", s.Opened, s.Checked, s.Refused), widget.SuccessImportance))
	case s.Opened > 0:
		out = append(out, diagVerdict(locale.Tf("Opens through %d of %d", s.Opened, s.Checked), widget.SuccessImportance))
	case s.Refused > 0:
		out = append(out, diagVerdict(locale.Tf("Does not open through any server, refused: %d", s.Refused), widget.DangerImportance))
	case s.Checked > 0:
		out = append(out, diagVerdict(locale.T("Does not open through any server"), widget.DangerImportance))
	}
	if running && s.Checked > 0 {
		out = append(out, diagnosticsCaption(locale.Tf("Checked %d of %d", s.Checked, planned)))
	}
	var rows []fyne.CanvasObject
	if r.Direct != nil {
		rows = append(rows, exitRow(locale.T("Directly, without a server"), *r.Direct))
	}
	for _, x := range r.Results {
		rows = append(rows, exitRow(x.Exit, x))
	}
	if len(rows) > 0 {
		out = append(out, fynewidget.NewSettingsBlock("", rows...))
	}
	if r.Complete && s.NotChecked > 0 {
		out = append(out, diagnosticsCaption(locale.Tf("Servers not checked: %d.", s.NotChecked)))
	}
	p.out.show(out...)
}

// siteAnswerText — код ответа сайта словами; одно правило с «Address check».
func siteAnswerText(status int) (string, widget.Importance) {
	switch nettools.SiteAnswerOf(status) {
	case nettools.SiteRefuses:
		return locale.Tf("The site refused: %d", status), widget.WarningImportance
	case nettools.SiteFails:
		return locale.Tf("Error of the site: %d", status), widget.WarningImportance
	}
	return locale.Tf("Answer %d", status), widget.SuccessImportance
}

func exitRow(name string, r nettools.ExitResult) fyne.CanvasObject {
	note, value, imp := "", locale.T("no"), widget.DangerImportance
	if r.Outcome == nettools.OutcomeOK {
		value, imp = locale.T("yes"), widget.SuccessImportance
		if r.ElapsedMs != nil {
			value = locale.Tf("%d ms", *r.ElapsedMs)
		}
		if r.HTTPStatus != nil {
			note, imp = siteAnswerText(*r.HTTPStatus)
		}
	} else {
		note = exitFailText(r)
	}
	return fynewidget.NewSettingsRow(name, note, diagValue(value, imp))
}

// exitFailText — на чём остановилось: словами, а незнакомое — как сказало ядро.
func exitFailText(r nettools.ExitResult) string {
	text := ""
	switch r.FailedStage {
	case nettools.StageDNS:
		text = locale.T("The name was not found")
	case nettools.StageRoute:
		text = locale.T("No way out")
	case nettools.StageTunnel:
		text = locale.T("The server did not answer")
	case nettools.StageConnect:
		text = locale.T("No connection")
	case nettools.StageTLS:
		text = locale.T("The site broke off TLS")
	case nettools.StageHTTP:
		text = locale.T("The site sent no answer")
	}
	if text == "" && r.Outcome == nettools.OutcomeTimeout {
		return locale.T("No answer in time")
	}
	if text == "" {
		return diagErrorLine(r.Error)
	}
	why := diagErrorText(r.Error)
	if why == "" || why == nettools.NoSiteAnswer || r.FailedStage == nettools.StageDNS && why == locale.T("name not found") {
		return text
	}
	return text + ": " + why
}

// ─── набор правил ───

func newRuleSetsPage(w *diagWindow) diagPage {
	wheel := components.NewWheelThrough()
	errL, out := diagErrorLabel(), newDiagSlot()
	var stop context.CancelFunc
	var run *widget.Button
	var entry *widget.Entry
	closed := false
	find := func() {
		if stop != nil {
			return
		}
		target, ok := diagTarget(entry.Text, errL)
		if !ok {
			out.show()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), nettools.RuleSetsTimeout)
		stop = cancel
		run.SetText(locale.T("Searching…"))
		run.Disable()
		go func() {
			defer cancel()
			r, err := w.ac.FindInRuleSets(ctx, w.target.MachineID, target, nettools.Addresses)
			fyne.Do(func() {
				stop = nil
				if closed {
					return
				}
				run.SetText(locale.T("Find"))
				run.Enable()
				if err != nil {
					out.show()
					setDiagError(errL, err.Error())
					return
				}
				out.show(ruleSetsResult(r)...)
			})
		}()
	}
	run = diagMainButton(locale.T("Find"), find)
	var sync func()
	entry, sync = w.newSiteEntry(find)
	about := locale.T("“In the set” does not mean that the rule fires: the order of the rules and their other conditions decide too. The way of a site is on the “Address check” page.")
	pastL := diagnosticsCaption("")
	tellPast := func() {
		text := ""
		if w.pastVPN().SystemDNS {
			text = locale.T("If the name is in no set, its addresses are asked past the VPN: your provider will see the site name")
		}
		setDiagNote(pastL, text)
	}
	tellPast()
	return diagPage{
		content: diagPageBody(wheel,
			fynewidget.NewSettingsBlock("", diagField(wheel, locale.T("Site or IP"), entry)),
			pastL, diagLeft(run), errL, out.Container, diagnosticsCaption(about)),
		shown:      func() { sync(); tellPast() },
		vpnChanged: tellPast,
		stop: func() {
			closed = true
			if stop != nil {
				stop()
			}
		},
	}
}

func ruleSetsResult(r nettools.RuleSetAnswer) []fyne.CanvasObject {
	var out []fyne.CanvasObject
	if len(r.Matches) == 0 {
		out = append(out, diagVerdict(locale.T("In none of the sets"), widget.MediumImportance))
	} else {
		out = append(out, diagVerdict(locale.Tf("Found in sets: %d", len(r.Matches)), widget.SuccessImportance))
		var rows []fyne.CanvasObject
		for _, m := range r.Matches {
			lines := []string{}
			for _, rule := range m.Rules {
				lines = append(lines, ruleSetRuleText(rule))
			}
			switch {
			case m.MatchedBy == nettools.KindIP && r.Kind == nettools.KindDomain && m.IP != nil:
				lines = append(lines, locale.Tf("By the address %s", *m.IP))
			case m.MatchedBy == nettools.KindIP:
				lines = append(lines, locale.T("The address is in the set"))
			default:
				lines = append(lines, locale.T("The name is in the set"))
			}
			value, imp := locale.T("In the set"), widget.SuccessImportance
			if m.Conditional {
				value, imp = locale.T("Partly"), widget.WarningImportance
				lines = append(lines, locale.T("The set also asks for something else: a port, a program or a network"))
			}
			rows = append(rows, fynewidget.NewSettingsRow(m.RuleSet, strings.Join(lines, "\n"), diagValue(value, imp)))
		}
		out = append(out, fynewidget.NewSettingsBlock("", rows...))
	}
	checked := locale.Tf("Sets checked: %d.", r.Checked)
	if r.DNSError != "" {
		checked += " " + locale.T("DNS did not answer: only the name was checked, not its addresses.")
	}
	out = append(out, diagnosticsCaption(checked))
	if len(r.NotChecked) > 0 {
		var rows []fyne.CanvasObject
		for _, s := range r.NotChecked {
			reason := locale.T("Not downloaded")
			if s.Reason == nettools.ReasonUnreadable {
				reason = locale.T("The file cannot be read")
			}
			lines := []string{}
			for _, rule := range s.Rules {
				lines = append(lines, ruleSetRuleText(rule))
			}
			rows = append(rows, fynewidget.NewSettingsRow(s.RuleSet, strings.Join(lines, "\n"), diagValue(reason, widget.LowImportance)))
		}
		out = append(out, fynewidget.NewSettingsBlock(locale.Tf("Not checked: %s", strconv.Itoa(len(rows))), rows...))
	}
	return out
}

// ruleSetRuleText — «YouTube → proxy-out · правило выключено».
func ruleSetRuleText(r nettools.RuleSetRule) string {
	text := r.Name
	switch {
	case r.Direction != nil:
		text += " → " + *r.Direction
	case r.Action == "reject":
		text += " → " + locale.T("blocked")
	case r.Action != "route":
		text += " → " + r.Action
	}
	if !r.Enabled {
		text += " · " + locale.T("rule is off")
	}
	return text
}

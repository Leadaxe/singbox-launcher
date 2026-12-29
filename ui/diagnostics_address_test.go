package ui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/uitheme"
)

// TestFailedStageIsNotGreen — a stage that fell is red although the core named
// another one the cause; on the way to a site that has opened it is not a refusal.
func TestFailedStageIsNotGreen(t *testing.T) {
	test.NewTempApp(t).Settings().SetTheme(uitheme.New("dark"))
	stages := map[uint32]services.ConnectionTestStage{
		1: {ID: 1, Kind: "app_dns", Result: services.StageFailed, Error: "refused"},
		2: {ID: 2, Kind: "dial", Result: services.StageFailed},
	}
	importance := func(res services.ConnectionTestResult) (out widget.Importance) {
		box := container.NewVBox()
		fillDiagnosticsStages(box, stages, &res)
		var walk func(o fyne.CanvasObject)
		walk = func(o fyne.CanvasObject) {
			switch o := o.(type) {
			case *fyne.Container:
				for _, c := range o.Objects {
					walk(c)
				}
			case *fynewidget.IconLabel:
				if strings.HasPrefix(o.Label.Text, "app_dns") {
					out = o.Label.Importance
				}
			}
		}
		walk(box)
		return out
	}
	if got := importance(services.ConnectionTestResult{RootCause: 2}); got != widget.DangerImportance {
		t.Errorf("the check failed elsewhere, the stage that fell: %v", got)
	}
	if got := importance(services.ConnectionTestResult{Status: 200}); got == widget.DangerImportance {
		t.Error("the site has opened, and the second query is shown as a refusal")
	}
	part := map[uint32]services.ConnectionTestStage{1: stages[1]}
	for want, res := range map[string]*services.ConnectionTestResult{
		services.StageFailed: {RootCause: 2}, services.StageOK: {Status: 200},
	} {
		if got := stepResult(part, res); got != want {
			t.Errorf("a step that fell, %+v: %s", res, got)
		}
	}
	twoQueries := map[uint32]services.ConnectionTestStage{1: stages[1],
		3: {ID: 3, Kind: "app_dns", Subject: "site.example", Result: services.StageOK, Attrs: map[string]string{"type": "A"}, Answers: []string{"A 60 192.0.2.1"}}}
	if got := stepResult(twoQueries, &services.ConnectionTestResult{RootCause: 2}); got != services.StageOK {
		t.Errorf("the address has come, the second query fell: %s", got)
	}
	if got := stepResult(map[uint32]services.ConnectionTestStage{3: {ID: 3, Result: services.StageSkipped}}, &services.ConnectionTestResult{RootCause: 2}); got != services.StageSkipped {
		t.Errorf("a step that was not reached: %s", got)
	}
	if _, level := urlCheckResultText(&services.ConnectionTestResult{}, nil, ""); level != diagLevelSuccess {
		t.Errorf("a check that ends before the answer of the site: level %d", level)
	}
	for status, want := range map[int]int{200: diagLevelSuccess, 404: diagLevelSuccess, 403: diagLevelWarning, 502: diagLevelWarning} {
		if text, level := urlCheckResultText(&services.ConnectionTestResult{Status: status}, nil, ""); level != want {
			t.Errorf("HTTP %d: level %d, %s", status, level, text)
		}
	}
	if _, level := urlCheckResultText(&services.ConnectionTestResult{NoAnswer: true}, stages, ""); level != diagLevelError {
		t.Errorf("no answer of the site: level %d", level)
	}
}

// TestAddressSteps — TLS with the site begins together with the connection: its
// time is what is left after it. A rule that blocks is named, and nothing after
// the route is shown.
func TestAddressSteps(t *testing.T) {
	stage := func(kind string, start uint32, ms int) services.ConnectionTestStage {
		return services.ConnectionTestStage{Kind: kind, StartMs: start, Duration: time.Duration(ms) * time.Millisecond, Result: services.StageOK}
	}
	stages := map[uint32]services.ConnectionTestStage{
		1: stage("app_dns", 0, 20), 2: stage("route", 20, 1), 3: stage("dial", 21, 99), 4: stage("target_tls", 21, 160),
		5: stage("first_byte", 181, 60), 6: stage("http", 241, 9),
	}
	for id, st := range stages {
		st.ID = id
		stages[id] = st
	}
	sumOf := func(times map[int]time.Duration) (sum time.Duration) {
		for _, d := range times {
			sum += d
		}
		return sum
	}
	times := stepTimes(addressSteps(stages), nil)
	sum := sumOf(times)
	if times[stepConnection] != 99*time.Millisecond || times[stepTLS] != 61*time.Millisecond || times[stepReply] != 69*time.Millisecond || sum != 250*time.Millisecond {
		t.Errorf("times %v, sum %v", times, sum)
	}

	for _, total := range []time.Duration{248 * time.Millisecond, 250 * time.Millisecond, 300 * time.Millisecond} {
		if sum := sumOf(stepTimes(addressSteps(stages), &services.ConnectionTestResult{Status: 200, Elapsed: total})); sum > total {
			t.Errorf("the steps take %v of %v", sum, total)
		}
	}
	// The cause is in words, the text of the core stays in the step.
	fell := func(err string) string {
		text, _ := addressResultText(addressSaved{Res: &services.ConnectionTestResult{RootCause: 1},
			Stages: map[uint32]services.ConnectionTestStage{1: {ID: 1, Kind: "dial", Result: services.StageFailed, Error: err}}})
		return text
	}
	if known, other := fell("dial tcp 192.0.2.1:443: connect: connection refused"), fell("outbound/vless[x]: strange"); strings.Contains(known, "dial tcp") ||
		!strings.HasSuffix(known, ": connection refused") || strings.Contains(other, "strange") {
		t.Errorf("%q, %q", known, other)
	}

	set := "ads-1234"
	s := addressSaved{Owners: map[string]core.RuleSetOwner{set: {Set: "ads", Rule: "No ads"}},
		Way: &nettools.RouteReport{Outcome: nettools.OutcomeOK, RuleSet: &set, Rule: &nettools.RouteRule{Action: "reject"}, Route: &nettools.RouteView{Blocked: true}},
		Res: &services.ConnectionTestResult{RootCause: 2}, Stages: stages}
	if text, level := addressResultText(s); !strings.Contains(text, "No ads") || level != diagLevelError {
		t.Errorf("blocked: %q, %d", text, level)
	}
}

// TestBlockedHidesQUIC — "browsers go over to TCP" is not said of an address that
// is blocked as a whole, neither in the way nor below; of an open one it is.
func TestBlockedHidesQUIC(t *testing.T) {
	test.NewTempApp(t).Settings().SetTheme(uitheme.New("dark"))
	said := func(blocked bool) int {
		s := addressSaved{Link: "https://site.example",
			Way: &nettools.RouteReport{Outcome: nettools.OutcomeOK, Findings: []string{findingQUICRejected},
				Rule: &nettools.RouteRule{Action: "route"}, Route: &nettools.RouteView{Blocked: blocked}},
			Res: &services.ConnectionTestResult{Status: 200, Findings: []services.ConnectionTestFinding{{Code: findingQUICRejected}}}}
		p := &addressPage{out: newDiagSlot()}
		p.showResult(s)
		n := 0
		var walk func(o fyne.CanvasObject)
		walk = func(o fyne.CanvasObject) {
			switch o := o.(type) {
			case *canvas.Text:
				if strings.HasPrefix(o.Text, "UDP 443") {
					n++
				}
			case *fyne.Container:
				for _, c := range o.Objects {
					walk(c)
				}
			case fyne.Widget:
				for _, c := range test.WidgetRenderer(o).Objects() {
					walk(c)
				}
			}
		}
		p.out.Resize(fyne.NewSize(700, 900))
		walk(p.out.Container)
		return n
	}
	if open, blocked := said(false), said(true); open != 2 || blocked != 0 {
		t.Errorf("said %d times of an open address, %d of a blocked one", open, blocked)
	}
}

// TestStepStaysAsLeft — every event of a check draws its result anew: a step the
// person opened or closed stays so until the next check, also a step that failed
// and opens by itself; the page does not scroll away.
func TestStepStaysAsLeft(t *testing.T) {
	test.NewTempApp(t).Settings().SetTheme(uitheme.New("dark"))
	p := &addressPage{out: newDiagSlot(), errL: diagErrorLabel(), savedL: diagnosticsCaption("")}
	scroll := container.NewVScroll(p.out.Container)
	scroll.Resize(fyne.NewSize(700, 120))
	// rows — the rows with an arrow by name and whether what is under them is seen.
	rows := func() (map[string]*fynewidget.SettingsRow, map[string]bool) {
		byName, open := map[string]*fynewidget.SettingsRow{}, map[string]bool{}
		var walk func(o fyne.CanvasObject)
		walk = func(o fyne.CanvasObject) {
			var inside []fyne.CanvasObject
			switch o := o.(type) {
			case *fyne.Container:
				inside = o.Objects
			case fyne.Widget:
				inside = test.WidgetRenderer(o).Objects()
			}
			for i, inner := range inside {
				if row, ok := inner.(*fynewidget.SettingsRow); ok && row.OnTapped != nil && i+1 < len(inside) {
					byName[row.Name.Text], open[row.Name.Text] = row, inside[i+1].Visible()
				}
				walk(inner)
			}
		}
		walk(p.out.Container)
		return byName, open
	}
	s := addressSaved{Link: "https://site.example", Running: true, Stages: map[uint32]services.ConnectionTestStage{},
		Way: &nettools.RouteReport{Outcome: nettools.OutcomeOK, Rule: &nettools.RouteRule{Final: true}, Route: &nettools.RouteView{Direct: true}}}
	event := func(id uint32, kind, result string) {
		s.Stages[id] = services.ConnectionTestStage{ID: id, Kind: kind, Result: result}
		p.showResult(s)
	}
	event(1, "app_dns", services.StageOK)
	event(2, "route", services.StageOK)
	way, _ := wayText(*s.Way)
	dns, connection := stepName(stepDNS), stepName(stepConnection)
	byName, open := rows()
	if byName[dns] == nil || byName[way] == nil || open[dns] || open[way] {
		t.Fatalf("the steps at the start: %v", open)
	}
	byName[dns].OnTapped()
	byName[way].OnTapped()
	scroll.ScrollToOffset(fyne.NewPos(0, 40))
	at := scroll.Offset.Y
	event(3, "dial", services.StageFailed)
	if _, open = rows(); !open[dns] || !open[way] || open[connection] || at == 0 || scroll.Offset.Y != at {
		t.Errorf("after one more event: %v, scrolled to %v of %v", open, scroll.Offset.Y, at)
	}
	s.Running, s.Res = false, &services.ConnectionTestResult{RootCause: 3}
	p.showResult(s)
	if byName, open = rows(); !open[dns] || !open[way] || !open[connection] {
		t.Errorf("after the end: %v", open)
	}
	byName[connection].OnTapped()
	p.showResult(s)
	if _, open = rows(); open[connection] || !open[dns] {
		t.Errorf("the step that failed was closed: %v", open)
	}
	p.clearResults()
	p.showResult(s)
	if _, open = rows(); open[dns] || open[way] || !open[connection] {
		t.Errorf("the next check starts anew: %v", open)
	}
}

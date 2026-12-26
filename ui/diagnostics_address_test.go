package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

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
	if _, level := urlCheckResultText(&services.ConnectionTestResult{NoAnswer: true}, stages, ""); level != diagLevelError {
		t.Errorf("no answer of the site: level %d", level)
	}
}

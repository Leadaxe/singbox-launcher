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
)

// TestFailedStageIsNotGreen — a stage that fell is red although the core named
// another one the cause; on the way to a site that has opened it is not a refusal.
func TestFailedStageIsNotGreen(t *testing.T) {
	test.NewTempApp(t)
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
	if _, level := urlCheckResultText(&services.ConnectionTestResult{}, nil, ""); level != diagLevelSuccess {
		t.Errorf("a check that ends before the answer of the site: level %d", level)
	}
	if _, level := urlCheckResultText(&services.ConnectionTestResult{NoAnswer: true}, stages, ""); level != diagLevelError {
		t.Errorf("no answer of the site: level %d", level)
	}
}

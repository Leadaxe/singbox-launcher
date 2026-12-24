package fynewidget

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestFitSelect_WidthFollowsLongestOption(t *testing.T) {
	test.NewTempApp(t)
	s := widget.NewSelect([]string{"a"}, nil)
	fit := FitSelect(s)
	row := container.NewHBox(widget.NewLabel("If"), fit)
	w := test.NewWindow(row)
	defer w.Close()

	narrow := fit.MinSize().Width
	s.SetOptions([]string{"a", "Не задано (по умолчанию)"})
	if got := fit.MinSize().Width; got <= narrow {
		t.Errorf("пункты сменились, ширина осталась %v", got)
	}
	s.SetOptions([]string{strings.Repeat("длинное имя ", 40)})
	if got := fit.MinSize().Width; got != fitSelectMaxWidth {
		t.Errorf("ширина %v, предел %v", got, fitSelectMaxWidth)
	}
}

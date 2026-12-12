package dialogs

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestRuleDNSAutoBlockHTTPS(t *testing.T) {
	for _, tc := range []struct {
		fromDefault, toServer, want bool
	}{
		{true, true, true},   // Default → Dedicated server
		{false, true, false}, // Fixed IP → Dedicated server
		{true, false, false}, // Default → Fixed IP
		{false, false, false},
	} {
		if got := ruleDNSAutoBlockHTTPS(tc.fromDefault, tc.toServer); got != tc.want {
			t.Errorf("fromDefault=%v toServer=%v: %v, want %v", tc.fromDefault, tc.toServer, got, tc.want)
		}
	}
}

func TestSelectWidthFor_FitsLongestTitle(t *testing.T) {
	test.NewTempApp(t)
	titles := []string{"IPv4 only", "Не задано (по умолчанию)"}
	text := fyne.MeasureText(titles[1], theme.TextSize(), fyne.TextStyle{}).Width
	if w := selectWidthFor(titles); w < text+theme.IconInlineSize() {
		t.Errorf("width %v does not fit %q (%v) and the drop-down icon", w, titles[1], text)
	}
}

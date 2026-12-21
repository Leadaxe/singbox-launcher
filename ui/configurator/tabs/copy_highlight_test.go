package tabs

import (
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// Подсветка копии переживает пересборку строк, а таймер прежней копии не
// гасит более новую.
func TestCopyHighlight_StaleTimerKeepsNewer(t *testing.T) {
	test.NewTempApp(t)
	t.Cleanup(func() { endCopyHighlight(copyHL.gen) })

	a := copyHighlightKey{name: "A #2"}
	b := copyHighlightKey{scope: "folder", name: "B #2"}

	startCopyHighlight(a)
	oldGen := copyHL.gen
	if !copyHighlightActive(a) {
		t.Fatal("first copy is not highlighted")
	}
	startCopyHighlight(b)
	if copyHighlightActive(a) {
		t.Fatal("previous copy still highlighted after a newer one")
	}

	// Строка, собранная заново, получает заливку.
	r := newCopyHighlightRect()
	setCopyHighlight(r, b)
	if !r.Visible() {
		t.Fatal("rebuilt row of the copy is not highlighted")
	}

	endCopyHighlight(oldGen)
	if !copyHighlightActive(b) || !r.Visible() {
		t.Fatal("stale timer cleared a newer highlight")
	}

	endCopyHighlight(copyHL.gen)
	if copyHighlightActive(b) || r.Visible() {
		t.Fatal("highlight not cleared on expiry")
	}

	// Чужая строка (тот же тег, другой адрес) не подсвечивается.
	startCopyHighlight(b)
	if withCopyHighlight(widget.NewLabel("x"), copyHighlightKey{name: "B #2"}) == nil {
		t.Fatal("nil row")
	}
	if copyHighlightActive(copyHighlightKey{name: "B #2"}) {
		t.Fatal("same tag in another scope is highlighted")
	}
}

package tabs

import (
	"testing"
	"time"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// resetCopyHighlightForTest — тест начинает без прошлой подсветки: иначе
// startCopyHighlight объединил бы его ключи с ключами соседнего теста.
// Окно со строками считается в фокусе: отсчёт идёт сразу, опроса нет.
func resetCopyHighlightForTest(t *testing.T) {
	t.Helper()
	savedFocused := copyHighlightFocused
	copyHighlightFocused = func() bool { return true }
	t.Cleanup(func() { copyHighlightFocused = savedFocused })
	endCopyHighlight(copyHL.gen)
	copyHL.recent = nil
	copyHL.started = time.Time{}
	t.Cleanup(func() {
		endCopyHighlight(copyHL.gen)
		copyHL.recent = nil
		copyHL.started = time.Time{}
	})
}

// Подсветка копии переживает пересборку строк, а таймер прежней копии не
// гасит более новую.
func TestCopyHighlight_StaleTimerKeepsNewer(t *testing.T) {
	test.NewTempApp(t)
	resetCopyHighlightForTest(t)

	a := rowKey{name: "A #2"}
	b := rowKey{scope: "folder", name: "B #2"}

	startCopyHighlight(a)
	oldGen := copyHL.gen
	if !copyHighlightActive(a) {
		t.Fatal("first copy is not highlighted")
	}
	startCopyHighlight(b)
	if !copyHighlightActive(a) || !copyHighlightActive(b) {
		t.Fatal("a second addition within the highlight window dropped the first")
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
	if withCopyHighlight(widget.NewLabel("x"), rowKey{name: "B #2"}) == nil {
		t.Fatal("nil row")
	}
	if copyHighlightActive(rowKey{name: "B #2"}) {
		t.Fatal("same tag in another scope is highlighted")
	}
}

// Пачка новых строк подсвечивается вся, прокрутка метит первую в сборке,
// а пустой набор ключей текущую подсветку не трогает.
func TestCopyHighlight_ManyKeys(t *testing.T) {
	test.NewTempApp(t)
	resetCopyHighlightForTest(t)

	a := rowKey{id: "SRC-A"}
	b := rowKey{scope: "folder", name: "B"}
	other := rowKey{id: "SRC-OLD"}

	startCopyHighlight(a, b, rowKey{})
	if !copyHighlightActive(a) || !copyHighlightActive(b) {
		t.Fatal("not every new row is highlighted")
	}
	if copyHighlightActive(other) || copyHighlightActive(rowKey{}) {
		t.Fatal("an old or empty address is highlighted")
	}
	// Строка корня несёт два адреса: тег узла и ULID источника.
	if !copyHighlightActive(rowKey{name: "X"}, a) {
		t.Fatal("row matched by its second address is not highlighted")
	}

	gen := copyHL.gen
	startCopyHighlight()
	startCopyHighlight(rowKey{scope: "folder"})
	if copyHL.gen != gen || !copyHighlightActive(a) {
		t.Fatal("an empty start replaced the current highlight")
	}

	// Прокрутка — к первой подсвеченной строке сборки.
	rowOld, rowA, rowB := widget.NewLabel("old"), widget.NewLabel("a"), widget.NewLabel("b")
	box := container.NewVBox(rowOld, rowA, rowB)
	beginCopyHighlightRows()
	markCopyHighlightRow(rowOld, other)
	markCopyHighlightRow(rowA, a)
	markCopyHighlightRow(rowB, b)
	if copyHL.row != rowA {
		t.Fatal("scroll target is not the first new row")
	}
	// Новая сборка — строка прошлой сборки забыта.
	beginCopyHighlightRows()
	if copyHL.row != nil {
		t.Fatal("stale row kept across rebuilds")
	}
	markCopyHighlightRow(rowB, b)
	scrollCopyHighlightIntoView(box, container.NewVScroll(box))
	if copyHL.scrollPending {
		t.Fatal("scroll stayed pending after the row was shown")
	}
}

// Пока окно со строками не в фокусе, отсчёт не идёт: тень полной высоты и
// не гаснет, новое добавление дописывает ключи. Фокус — отсчёт пошёл.
func TestCopyHighlight_CountdownWaitsForFocus(t *testing.T) {
	test.NewTempApp(t)
	resetCopyHighlightForTest(t)
	focused := false
	copyHighlightFocused = func() bool { return focused }
	polls := 0
	savedSchedule := scheduleCopyHighlightPoll
	scheduleCopyHighlightPoll = func(func()) { polls++ }
	t.Cleanup(func() { scheduleCopyHighlightPoll = savedSchedule })

	a, b := rowKey{id: "A"}, rowKey{id: "B"}
	startCopyHighlight(a)
	if !copyHL.waiting || !copyHL.started.IsZero() {
		t.Fatal("countdown started without focus")
	}
	if h := copyHighlightHeight(); h != copyHighlightShadow {
		t.Fatalf("shadow before focus = %v, want %v", h, copyHighlightShadow)
	}
	r := newCopyHighlightRect()
	setCopyHighlight(r, a)
	if !r.Visible() {
		t.Fatal("row is not highlighted while waiting for focus")
	}

	// Опрос без фокуса отсчёт не начинает; новое добавление дописывает ключи.
	pollCopyHighlightFocus(copyHL.gen)
	startCopyHighlight(b)
	if !copyHL.waiting || !copyHighlightActive(a) || !copyHighlightActive(b) {
		t.Fatal("waiting highlight lost keys or started on a new addition")
	}
	if h := copyHighlightHeight(); h != copyHighlightShadow {
		t.Fatalf("shadow shrank before focus: %v", h)
	}

	// Опрос прежней подсветки чужую не запускает.
	focused = true
	pollCopyHighlightFocus(copyHL.gen - 1)
	if !copyHL.waiting {
		t.Fatal("a stale poll started the countdown")
	}

	if polls == 0 {
		t.Fatal("no further focus poll was scheduled while waiting")
	}
	pollCopyHighlightFocus(copyHL.gen)
	if copyHL.waiting || copyHL.started.IsZero() {
		t.Fatal("countdown did not start on focus")
	}
	if !time.Now().Before(copyHL.until) || !copyHighlightActive(a) || !copyHighlightActive(b) {
		t.Fatal("highlight not active right after focus")
	}
	copyHL.started = copyHL.started.Add(-copyHighlightShrink)
	if h := copyHighlightHeight(); h != copyHighlightShadowEnd {
		t.Fatalf("shadow after the shrink = %v, want %v", h, copyHighlightShadowEnd)
	}
}

// File diagnostics_history.go — история проверок окна Diagnostics (SPEC 199,
// по образцу LxBox 765): блок History внизу вкладок URL check, STUN и
// Network Quality. До 20 записей на вкладку, новые сверху, каждый прогон —
// своя запись. Только память процесса до выхода из лаунчера: ни диска, ни
// бэкапа. Своя история у каждого ядра (этот компьютер, каждая машина).
// Нажатие на строку показывает сохранённый результат без нового запроса.
package ui

import (
	"strconv"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// diagHistoryMax — записей на вкладку одного ядра.
const diagHistoryMax = 20

// Вкладки с историей.
const (
	diagHistoryURL  = "url"
	diagHistorySTUN = "stun"
	diagHistoryNQ   = "nq"
)

// Уровень итога записи — значок и его цвет.
const (
	diagLevelSuccess = iota
	diagLevelWarning
	diagLevelError
	diagLevelStopped
)

// diagHistoryEntry — один прогон: что проверяли, итог строкой и данные для
// показа сохранённого результата (Payload — своя форма у каждой вкладки).
type diagHistoryEntry struct {
	At      time.Time
	Title   string
	Result  string
	Level   int
	Payload any
}

type diagHistory struct {
	mu      sync.Mutex
	entries []*diagHistoryEntry
}

var (
	diagHistoriesMu sync.Mutex
	diagHistories   = map[string]*diagHistory{}
)

// diagHistoryFor — история вкладки tab для ядра target.
func diagHistoryFor(tab string, target core.CoreTarget) *diagHistory {
	key := tab + "|" + strconv.Itoa(int(target.Scope)) + "|" + target.MachineID
	diagHistoriesMu.Lock()
	defer diagHistoriesMu.Unlock()
	h := diagHistories[key]
	if h == nil {
		h = &diagHistory{}
		diagHistories[key] = h
	}
	return h
}

// add ставит запись первой; самая старая сверх лимита вытесняется.
func (h *diagHistory) add(e *diagHistoryEntry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*diagHistoryEntry, 0, diagHistoryMax)
	out = append(out, e)
	for _, old := range h.entries {
		if len(out) == diagHistoryMax {
			break
		}
		out = append(out, old)
	}
	h.entries = out
}

func (h *diagHistory) list() []*diagHistoryEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*diagHistoryEntry(nil), h.entries...)
}

// diagHistoryBlock — блок History; виден, когда история не пуста.
type diagHistoryBlock struct {
	box     *fyne.Container
	store   *diagHistory
	onPick  func(*diagHistoryEntry)
	enabled bool
}

func newDiagHistoryBlock(store *diagHistory, onPick func(*diagHistoryEntry)) *diagHistoryBlock {
	b := &diagHistoryBlock{box: container.NewVBox(), store: store, onPick: onPick, enabled: true}
	b.refresh()
	return b
}

// add записывает прогон и перерисовывает блок.
func (b *diagHistoryBlock) add(e *diagHistoryEntry) {
	b.store.add(e)
	b.refresh()
}

// setEnabled — во время проверки строки не нажимаются.
func (b *diagHistoryBlock) setEnabled(on bool) { b.enabled = on }

func (b *diagHistoryBlock) refresh() {
	b.box.Objects = nil
	var rows []fyne.CanvasObject
	for _, e := range b.store.list() {
		e := e
		row := fynewidget.NewSettingsRow(e.Title, e.At.Format("15:04")+" · "+e.Result, widget.NewIcon(diagLevelIcon(e.Level)))
		row.OnTapped = func() {
			if b.enabled && b.onPick != nil {
				b.onPick(e)
			}
		}
		rows = append(rows, row)
	}
	if len(rows) > 0 {
		b.box.Add(fynewidget.NewSettingsBlock(locale.T("History"), rows...))
	}
	b.box.Refresh()
}

// diagSavedCaption — пометка над показанным сохранённым результатом.
func diagSavedCaption(e *diagHistoryEntry) string {
	return locale.Tf("Saved result from %s", e.At.Format("15:04"))
}

func diagLevelIcon(level int) fyne.Resource {
	switch level {
	case diagLevelSuccess:
		return icons.OK
	case diagLevelWarning:
		return icons.Warning
	case diagLevelStopped:
		return icons.Stop
	}
	return icons.Error
}

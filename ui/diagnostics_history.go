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
	buttons []*widget.Button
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
func (b *diagHistoryBlock) setEnabled(on bool) {
	b.enabled = on
	for _, btn := range b.buttons {
		if on {
			btn.Enable()
		} else {
			btn.Disable()
		}
	}
}

func (b *diagHistoryBlock) refresh() {
	b.box.Objects = nil
	b.buttons = nil
	entries := b.store.list()
	if len(entries) == 0 {
		b.box.Refresh()
		return
	}
	b.box.Add(widget.NewSeparator())
	b.box.Add(diagnosticsHeader(locale.T("History"), ""))
	for _, e := range entries {
		e := e
		mark := widget.NewIcon(diagLevelIcon(e.Level))
		title := widget.NewLabel(e.Title)
		title.Truncation = fyne.TextTruncateEllipsis
		sub := fynewidget.NewLabel(e.At.Format("15:04") + " · " + e.Result)
		sub.Importance = widget.LowImportance
		sub.Truncation = fyne.TextTruncateEllipsis
		btn := widget.NewButton("", func() {
			if b.enabled && b.onPick != nil {
				b.onPick(e)
			}
		})
		btn.Importance = widget.LowImportance
		if !b.enabled {
			btn.Disable()
		}
		b.buttons = append(b.buttons, btn)
		row := container.NewBorder(nil, nil, mark, nil, container.NewVBox(title, sub))
		b.box.Add(container.NewStack(btn, row))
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

func diagLevelImportance(level int) widget.Importance {
	switch level {
	case diagLevelSuccess:
		return widget.SuccessImportance
	case diagLevelWarning:
		return widget.WarningImportance
	case diagLevelStopped:
		return widget.LowImportance
	}
	return widget.DangerImportance
}

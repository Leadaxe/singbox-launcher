// File copy_highlight_focus.go — в фокусе ли окно, где стоят подсвеченные
// строки (решение владельца 21.12.2026: «угасание подсветки считать с
// момента как окно в фокусе»).
//
// Окно строки — то, чей канвас её держит (корень Sources — главное окно,
// Preview — окно источника). Фокус окна: macOS и Windows — признак системы
// (fynewidget.WindowFocused). Где признака нет (Linux, тестовый драйвер) —
// запасной путь: приложение на переднем плане (Lifecycle).
package tabs

import (
	"sync"

	"fyne.io/fyne/v2"

	"singbox-launcher/internal/fynewidget"
)

// copyHighlightFocused — хоть одно окно с подсвеченной строкой в фокусе.
// Подменяется в тестах. Зовётся на UI-потоке.
var copyHighlightFocused = copyHighlightRowsWindowFocused

func copyHighlightRowsWindowFocused() bool {
	app := fyne.CurrentApp()
	if app == nil {
		return true
	}
	d := app.Driver()
	wins := d.AllWindows()
	for _, r := range copyHL.rects {
		if r == nil || !r.Visible() {
			continue
		}
		c := d.CanvasForObject(r)
		if c == nil {
			continue
		}
		for _, w := range wins {
			if w.Canvas() != c {
				continue
			}
			focused, known := fynewidget.WindowFocused(w)
			if !known {
				focused = appInForeground()
			}
			if focused {
				return true
			}
		}
	}
	return false
}

// appFG — приложение на переднем плане, по событиям Lifecycle. Обработчики
// ставятся при первом запросе: до него о переходах не известно, и считается,
// что приложение впереди (так было до решения о фокусе). Других обработчиков
// Entered/ExitedForeground в лаунчере нет (main.go ставит только OnStarted),
// а прочитать чужой fyne не даёт — поэтому только здесь.
var appFG struct {
	once sync.Once
	mu   sync.Mutex
	back bool
}

func appInForeground() bool {
	appFG.once.Do(func() {
		lc := fyne.CurrentApp().Lifecycle()
		lc.SetOnEnteredForeground(func() { setAppBackground(false) })
		lc.SetOnExitedForeground(func() { setAppBackground(true) })
	})
	appFG.mu.Lock()
	defer appFG.mu.Unlock()
	return !appFG.back
}

func setAppBackground(back bool) {
	appFG.mu.Lock()
	appFG.back = back
	appFG.mu.Unlock()
}

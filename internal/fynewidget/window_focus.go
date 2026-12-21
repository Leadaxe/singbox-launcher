package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// WindowFocused — окно w сейчас в фокусе (получает ввод с клавиатуры).
// known = false: на этой системе признака нет (Linux, тестовый драйвер),
// и решать вызывающему. Звать на UI-потоке (fyne.Do): RunNative macOS
// требует главного потока.
//
// У fyne 2.8.4 колбэка фокуса окна нет (processFocused закрыт), поэтому
// признак берётся у системы: macOS — -[NSWindow isKeyWindow] при активном
// приложении, Windows — GetForegroundWindow.
func WindowFocused(w fyne.Window) (focused, known bool) {
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return false, false
	}
	nw.RunNative(func(ctx any) {
		focused, known = nativeWindowFocused(ctx)
	})
	return focused, known
}

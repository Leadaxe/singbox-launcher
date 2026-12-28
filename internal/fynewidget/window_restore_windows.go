//go:build windows

package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

const swRestore = 9

var (
	procIsIconic   = screenUser32.NewProc("IsIconic")
	procShowWindow = screenUser32.NewProc("ShowWindow")
)

// RestoreMinimized разворачивает свёрнутое окно: Show и RequestFocus в Windows
// оставляют его на панели задач. Звать на UI-потоке.
func RestoreMinimized(w fyne.Window) {
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return
	}
	nw.RunNative(func(ctx any) {
		wc, ok := ctx.(driver.WindowsWindowContext)
		if !ok || wc.HWND == 0 {
			return
		}
		if iconic, _, _ := procIsIconic.Call(wc.HWND); iconic != 0 {
			_, _, _ = procShowWindow.Call(wc.HWND, swRestore)
		}
	})
}

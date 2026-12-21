//go:build windows

package fynewidget

import (
	"fyne.io/fyne/v2/driver"
	"golang.org/x/sys/windows"
)

func nativeWindowFocused(ctx any) (focused, known bool) {
	wc, ok := ctx.(driver.WindowsWindowContext)
	if !ok || wc.HWND == 0 {
		return false, false
	}
	return uintptr(windows.GetForegroundWindow()) == wc.HWND, true
}

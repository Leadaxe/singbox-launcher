//go:build darwin

package fynewidget

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

// launcherWindowIsKey — окно ключевое (в фокусе) и приложение активно.
static int launcherWindowIsKey(uintptr_t w) {
	if (w == 0) {
		return 0;
	}
	return ([NSApp isActive] && [(NSWindow *)w isKeyWindow]) ? 1 : 0;
}
*/
import "C"

import "fyne.io/fyne/v2/driver"

func nativeWindowFocused(ctx any) (focused, known bool) {
	mc, ok := ctx.(driver.MacWindowContext)
	if !ok || mc.NSWindow == 0 {
		return false, false
	}
	return C.launcherWindowIsKey(C.uintptr_t(mc.NSWindow)) != 0, true
}

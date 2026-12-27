package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// Положение окон относительно друг друга. У Fyne его нет: окно можно только
// поставить по центру экрана, и окно поменьше открывается ровно внутри большего.
// Пока сделано для macOS; на других системах окна стоят, как поставил Fyne.

// CascadeWindow ставит окно w лесенкой от base: ниже и левее, так чтобы край
// выглядывал; слева нет места — правее. step — какое это окно по счёту, у
// следующего сдвиг больше. Звать после Show, на UI-потоке.
func CascadeWindow(w, base fyne.Window, step int) {
	withNative(w, func(win uintptr) {
		withNative(base, func(from uintptr) { nativeCascade(win, from, step) })
	})
}

// WindowMostlyCovered — окно w больше чем наполовину закрыто окном by, которое
// стоит над ним. Звать на UI-потоке.
func WindowMostlyCovered(w, by fyne.Window) (covered bool) {
	withNative(w, func(win uintptr) {
		withNative(by, func(over uintptr) { covered = nativeCovered(win, over) })
	})
	return covered
}

func withNative(w fyne.Window, use func(handle uintptr)) {
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return
	}
	nw.RunNative(func(ctx any) {
		if h := nativeHandle(ctx); h != 0 {
			use(h)
		}
	})
}

package fynewidget

import (
	"sync/atomic"

	"fyne.io/fyne/v2"
)

// nativeFileDialogOpen — системный диалог выбора файла уже на экране.
var nativeFileDialogOpen atomic.Bool

// PickNative показывает системный диалог выбора файла, не занимая UI-поток:
// pick (platform.PickOpenFile и родня) ждёт ответа человека в своей горутине,
// then получает ответ в UI-потоке. Пока один диалог открыт, второй не
// показывается. Звать из UI-потока.
//
// Программа всё это время живая: окно win могли закрыть — тогда ответ
// отбрасывается. win == nil — then зовётся всегда и проверяет своё окно само
// (WindowOpen).
func PickNative[T any](win fyne.Window, pick func() (T, bool, error), then func(picked T, ok bool, err error)) {
	if !nativeFileDialogOpen.CompareAndSwap(false, true) {
		return
	}
	go func() {
		picked, ok, err := pick()
		fyne.Do(func() {
			nativeFileDialogOpen.Store(false)
			if win == nil || WindowOpen(win) {
				then(picked, ok, err)
			}
		})
	}()
}

// WindowOpen — окно ещё не закрыто. Только UI-поток.
func WindowOpen(win fyne.Window) bool {
	app := fyne.CurrentApp()
	if app == nil {
		return false
	}
	for _, w := range app.Driver().AllWindows() {
		if w == win {
			return true
		}
	}
	return false
}

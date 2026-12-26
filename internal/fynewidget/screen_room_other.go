//go:build !windows && !darwin

package fynewidget

import "fyne.io/fyne/v2"

// screenRoom — на Linux размер экрана не спрашивается: оконный менеджер сам не
// даёт окну выйти за рабочую область.
func screenRoom() (fyne.Size, bool) { return fyne.Size{}, false }

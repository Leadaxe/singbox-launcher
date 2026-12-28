//go:build !windows

package fynewidget

import "fyne.io/fyne/v2"

// RestoreMinimized — только Windows.
func RestoreMinimized(fyne.Window) {}

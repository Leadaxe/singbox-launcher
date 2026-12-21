//go:build !darwin && !windows

package fynewidget

// На Linux (X11 и Wayland) надёжного признака без новой зависимости нет:
// решает вызывающий.
func nativeWindowFocused(any) (focused, known bool) { return false, false }

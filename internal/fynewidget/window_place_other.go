//go:build !darwin

package fynewidget

func nativeHandle(any) uintptr          { return 0 }
func nativeCascade(_, _ uintptr, _ int) {}
func nativeCovered(_, _ uintptr) bool   { return false }

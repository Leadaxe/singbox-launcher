//go:build !linux || !cgo || (wayland && !x11)

package platform

// KeepRunningWhenX11WindowIsGone: there is no X11 in this build.
func KeepRunningWhenX11WindowIsGone() {}

//go:build !linux || !cgo || (wayland && !x11) || ci || mobile || test_web_driver

package platform

func HandleX11ClipboardErrors() {}

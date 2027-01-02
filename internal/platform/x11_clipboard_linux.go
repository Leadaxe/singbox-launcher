//go:build linux && cgo && (!wayland || x11) && !ci && !mobile && !test_web_driver

package platform

/*
#cgo pkg-config: x11
#include <X11/Xlibint.h>

static Bool (*previousBadWindow)(Display *, XErrorEvent *, xError *);

static Bool handleClipboardBadWindow(Display *display, XErrorEvent *event, xError *wire) {
	// A selection requestor can close its window before GLFW reads its MULTIPLE
	// targets, writes the selection data, or sends the notification. Those X11
	// requests are allowed to fail when the window belongs to another client.
	if ((event->resourceid & ~display->resource_mask) != display->resource_base) {
		switch (event->request_code) {
		case X_GetProperty:
		case X_ChangeProperty:
		case X_SendEvent:
			return False;
		}
	}
	return previousBadWindow ? previousBadWindow(display, event, wire) : True;
}

static void handleX11ClipboardErrors(Display *display) {
	// The wire handler belongs to this Display and runs before Xlib's fatal
	// default error handler. Xlib discards the hook when the display closes.
	previousBadWindow = XESetWireToError(display, BadWindow, handleClipboardBadWindow);
}
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"
)

// HandleX11ClipboardErrors handles a closed requestor window on GLFW's X11 display.
// Call once from the UI thread after GLFW initialization.
func HandleX11ClipboardErrors() {
	if glfw.GetPlatform() == glfw.PlatformX11 {
		C.handleX11ClipboardErrors((*C.Display)(unsafe.Pointer(glfw.GetX11Display())))
	}
}

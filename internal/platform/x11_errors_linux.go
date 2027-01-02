//go:build linux && cgo && (x11 || !wayland)

package platform

/*
#cgo LDFLAGS: -lX11
#include <X11/Xlib.h>
#include <X11/Xproto.h>

static XErrorHandler launcherPreviousXErrorHandler;

static int launcherXErrorHandler(Display *display, XErrorEvent *event) {
	if (event->error_code == BadWindow &&
	    (event->request_code == X_ChangeProperty ||
	     event->request_code == X_GetProperty ||
	     event->request_code == X_SendEvent)) {
		return 0;
	}
	return launcherPreviousXErrorHandler(display, event);
}

static void launcherKeepRunningWithoutWindow(void) {
	launcherPreviousXErrorHandler = XSetErrorHandler(launcherXErrorHandler);
}
*/
import "C"

// KeepRunningWhenX11WindowIsGone: the launcher that owns the X11 clipboard writes
// the text into the window of the program that asked for it. The program may close
// that window before the answer; the X server then reports BadWindow, and the
// standard handler of Xlib ends the process. GLFW (x11_window.c,
// handleSelectionRequest) does not guard these requests, so BadWindow of the three
// it makes to a foreign window is ignored; any other error goes to the handler that
// was there before.
//
// Called once, before the first window: GLFW sets its own handler for a moment and
// puts this one back.
func KeepRunningWhenX11WindowIsGone() {
	C.launcherKeepRunningWithoutWindow()
}

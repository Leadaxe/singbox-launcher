#!/usr/bin/env python3
"""A program asks for the clipboard and closes its window before the answer: the
launcher must stay running and answer the next one.

On X11 the owner of the clipboard writes the text into the window of the program
that asked. When that window is gone, the X server answers with the error BadWindow,
and the standard handler of Xlib ends the whole process.

Linux with a display, for example under xvfb-run:

    go build -tags idlecheck -o /tmp/launcher .
    xvfb-run -a python3 build/check_clipboard_x11.py /tmp/launcher
"""
import ctypes
import ctypes.util
import os
import sys
import tempfile
import time

from check_idle_redraws import ask, broken, start, wait_sections

TEXT = "copied-by-the-launcher"

X = ctypes.CDLL(ctypes.util.find_library("X11") or "libX11.so.6")
X.XOpenDisplay.restype = ctypes.c_void_p
X.XDefaultRootWindow.argtypes = [ctypes.c_void_p]
X.XDefaultRootWindow.restype = ctypes.c_ulong
X.XCreateSimpleWindow.argtypes = [ctypes.c_void_p, ctypes.c_ulong, ctypes.c_int, ctypes.c_int, ctypes.c_uint,
                                  ctypes.c_uint, ctypes.c_uint, ctypes.c_ulong, ctypes.c_ulong]
X.XCreateSimpleWindow.restype = ctypes.c_ulong
X.XDestroyWindow.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
X.XInternAtom.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_int]
X.XInternAtom.restype = ctypes.c_ulong
X.XGetSelectionOwner.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
X.XGetSelectionOwner.restype = ctypes.c_ulong
X.XConvertSelection.argtypes = [ctypes.c_void_p] + [ctypes.c_ulong] * 5
X.XSync.argtypes = [ctypes.c_void_p, ctypes.c_int]
X.XGrabServer.argtypes = [ctypes.c_void_p]
X.XUngrabServer.argtypes = [ctypes.c_void_p]
X.XFree.argtypes = [ctypes.c_void_p]
X.XGetWindowProperty.argtypes = [ctypes.c_void_p, ctypes.c_ulong, ctypes.c_ulong, ctypes.c_long, ctypes.c_long,
                                 ctypes.c_int, ctypes.c_ulong, ctypes.POINTER(ctypes.c_ulong),
                                 ctypes.POINTER(ctypes.c_int), ctypes.POINTER(ctypes.c_ulong),
                                 ctypes.POINTER(ctypes.c_ulong), ctypes.POINTER(ctypes.c_void_p)]


class Client:
    """A separate X11 program."""

    def __init__(self):
        self.display = X.XOpenDisplay(None)
        if not self.display:
            broken("no display")
        self.clipboard, self.property = self.atom("CLIPBOARD"), self.atom("CHECK_CLIPBOARD")

    def atom(self, name):
        return X.XInternAtom(self.display, name.encode(), 0)

    def ask(self, target):
        window = X.XCreateSimpleWindow(self.display, X.XDefaultRootWindow(self.display), 0, 0, 1, 1, 0, 0, 0)
        X.XConvertSelection(self.display, self.clipboard, self.atom(target), self.property, window, 0)
        return window

    def ask_and_close(self, target):
        # While the server is grabbed it takes nothing from the launcher, so the
        # window is always gone before the answer.
        X.XGrabServer(self.display)
        X.XDestroyWindow(self.display, self.ask(target))
        X.XUngrabServer(self.display)
        X.XSync(self.display, 0)

    def read(self):
        window = self.ask("UTF8_STRING")
        text = b""
        for _ in range(50):
            X.XSync(self.display, 0)
            kind, size, count, rest, data = (ctypes.c_ulong(), ctypes.c_int(), ctypes.c_ulong(), ctypes.c_ulong(),
                                             ctypes.c_void_p())
            X.XGetWindowProperty(self.display, window, self.property, 0, 1024, 0, 0, kind, size, count, rest, data)
            if kind.value:
                text = ctypes.string_at(data, count.value)
                X.XFree(data)
                break
            time.sleep(0.1)
        X.XDestroyWindow(self.display, window)
        X.XSync(self.display, 0)
        return text.decode()


def main():
    launcher = start(os.path.abspath(sys.argv[1]), tempfile.mkdtemp(prefix="clipboard-x11-"))
    try:
        wait_sections(launcher)
        client = Client()
        ask("/copy?text=" + TEXT)
        if not X.XGetSelectionOwner(client.display, client.clipboard):
            broken("the launcher does not own the clipboard after a copy")
        if client.read() != TEXT:
            broken("the clipboard of the launcher is not read even by a window that stays")
        for target in ("UTF8_STRING", "TARGETS", "SAVE_TARGETS", "MULTIPLE"):
            client.ask_and_close(target)
            time.sleep(2)
            if launcher.poll() is not None:
                sys.exit("The launcher has exited with %s: the window that asked for %s was closed." % (launcher.returncode, target))
            if client.read() != TEXT:
                sys.exit("The launcher does not answer after the window that asked for %s was closed." % target)
            print("%-12s the window is closed, the launcher answers the next one" % target, flush=True)
    finally:
        launcher.kill()
        launcher.wait()


if __name__ == "__main__":
    try:
        main()
    except Exception as e:
        broken(repr(e))

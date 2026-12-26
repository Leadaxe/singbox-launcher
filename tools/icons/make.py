#!/usr/bin/env python3
"""Draws the icon set of the launcher: internal/icons/svg/*.svg.

An icon is written here as lines of one width on a 24x24 grid. Fyne recolors the
fill of an SVG and leaves the stroke as it is, so the lines are turned into
filled outlines: one path per icon, which looks the same and takes any color.

    pip install skia-pathops fonttools
    python3 tools/icons/make.py

A new icon: add a line to ICONS, run the script, add the name to
internal/icons/icons.go.
"""
import os

from fontTools.svgLib.path import parse_path
from pathops import LineCap, LineJoin, Path, PathVerb, op, PathOp

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "internal", "icons", "svg")
WIDTH = 1.75


def p(*lines):
    return [("line", d) for d in lines]


def circle_d(x, y, r):
    return (f"M{x + r} {y}a{r} {r} 0 0 1 {-r} {r}a{r} {r} 0 0 1 {-r} {-r}"
            f"a{r} {r} 0 0 1 {r} {-r}a{r} {r} 0 0 1 {r} {r}z")


def c(x, y, r):
    return p(circle_d(x, y, r))


def rect_d(x, y, w, h, q):
    return (f"M{x + q} {y}h{w - 2 * q}a{q} {q} 0 0 1 {q} {q}v{h - 2 * q}a{q} {q} 0 0 1 {-q} {q}"
            f"h{-(w - 2 * q)}a{q} {q} 0 0 1 {-q} {-q}v{-(h - 2 * q)}a{q} {q} 0 0 1 {q} {-q}z")


def r(x, y, w, h, q):
    return p(rect_d(x, y, w, h, q))


def dot(x, y, q=1.1):
    return [("fill", circle_d(x, y, q))]


def solid(d):
    return [("fill", d)]


def cut(*items):
    """What the items cover is taken out of everything drawn before them."""
    return [("cut", [i for part in items for i in part])]


FILE = p("M13.5 3.5H7.5a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h9a2 2 0 0 0 2-2V8.5z", "M13.5 3.5v5h5")
LOCAL = r(3, 4, 18, 12.5, 2.5) + p("M12 16.5V20", "M8 20h8")
CHAT = "M7 4.5h10a3 3 0 0 1 3 3v6a3 3 0 0 1-3 3h-4.5L8 20v-3.5H7a3 3 0 0 1-3-3v-6a3 3 0 0 1 3-3z"
LENS = c(10.7, 10.7, 6.2) + p("M15.3 15.3 20 20")

ICONS = {
    # tabs
    "local": LOCAL,
    "remote": r(3.5, 4, 17, 6.5, 2) + r(3.5, 13.5, 17, 6.5, 2) + dot(7.3, 7.25) + dot(7.3, 16.75)
    + p("M11 7.25h5.5", "M11 16.75h5.5"),
    "diagnostics": p("M3 12h4l2.5-6.5 5 13L17 12h4"),
    "settings": p("M4 7h8.5", "M17.5 7H20", "M4 17h2.5", "M11.5 17H20") + c(15, 7, 2.5) + c(9, 17, 2.5),
    "ai-chat": p("M12.5 4H7a3 3 0 0 0-3 3v7a3 3 0 0 0 3 3h1v3.5L12.5 17H17a3 3 0 0 0 3-3v-1.5",
                 "M18 3.2c.35 2.3 1.2 3.15 3.3 3.5-2.1.35-2.95 1.2-3.3 3.5-.35-2.3-1.2-3.15-3.3-3.5 2.1-.35 2.95-1.2 3.3-3.5z"),
    "help": c(12, 12, 8.5) + p("M9.6 9.4a2.5 2.5 0 1 1 3.7 2.4c-.85.5-1.3 1-1.3 1.9") + dot(12, 16.6),
    # the core
    "start": p("M8 5.6v12.8a.8.8 0 0 0 1.2.7l10-6.4a.8.8 0 0 0 0-1.4l-10-6.4a.8.8 0 0 0-1.2.7z"),
    "stop": r(6, 6, 12, 12, 2.5),
    "pause": p("M9 6v12", "M15 6v12"),
    "record": c(12, 12, 8.5) + dot(12, 12, 3.6),
    "restart": p("M19.5 12a7.5 7.5 0 1 1-2.6-5.7L19.5 8.5", "M19.5 4v4.5H15"),
    "power": p("M12 3.5v8", "M7 6.6a7.5 7.5 0 1 0 10 0"),
    "exit": p("M14 4.5H7a2.5 2.5 0 0 0-2.5 2.5v10A2.5 2.5 0 0 0 7 19.5h7", "M10 12h10", "M16.5 8.5 20 12l-3.5 3.5"),
    "login": p("M10 4.5h7a2.5 2.5 0 0 1 2.5 2.5v10a2.5 2.5 0 0 1-2.5 2.5h-7", "M4 12h10", "M10.5 8.5 14 12l-3.5 3.5"),
    "traffic": p("M4 20h16", "M7 16v-4", "M12 16V5", "M17 16V9"),
    "configurator": p("M12 3.5 19.5 7.7v8.6L12 20.5l-7.5-4.2V7.7z", "M4.5 7.7 12 12l7.5-4.3", "M12 12v8.5"),
    "download": p("M12 4v11", "M7.5 10.8 12 15.2l4.5-4.4", "M4.5 19.5h15"),
    "upload": p("M12 15.2V4.2", "M7.5 8.4 12 4l4.5 4.4", "M4.5 19.5h15"),
    "refresh": p("M4.5 10a7.7 7.7 0 0 1 14-2.2L19.5 9", "M19.5 4.5V9H15", "M19.5 14a7.7 7.7 0 0 1-14 2.2L4.5 15",
                 "M4.5 19.5V15H9"),
    "saved": p("M7 4h10a1.5 1.5 0 0 1 1.5 1.5V20L12 15.7 5.5 20V5.5A1.5 1.5 0 0 1 7 4z"),
    # lists
    "switch": p("M4 8.5h15", "M15.5 5 19 8.5 15.5 12", "M20 15.5H5", "M8.5 12 5 15.5 8.5 19"),
    "order": p("M4 6h7", "M4 12h7", "M4 18h7", "M17.5 4.5v15", "M14.5 7.5l3-3 3 3", "M14.5 16.5l3 3 3-3"),
    "sort-name": p("M4 9.5 6.7 4l2.7 5.5", "M4.8 8h3.8", "M4.3 14h4.8l-4.8 6h4.8", "M16.5 4.5v15",
                   "M13 16l3.5 3.5L20 16"),
    "sort-name-desc": p("M4.3 4h4.8l-4.8 6h4.8", "M4 20l2.7-5.5L9.4 20", "M4.8 18.5h3.8", "M16.5 4.5v15",
                        "M13 16l3.5 3.5L20 16"),
    "sort-ping": p("M4 6h5", "M4 12h7", "M4 18h9", "M17.5 4.5v15", "M14.5 7.5l3-3 3 3"),
    "sort-ping-desc": p("M4 6h9", "M4 12h7", "M4 18h5", "M17.5 4.5v15", "M14.5 16.5l3 3 3-3"),
    "copy": r(8.5, 8.5, 11.5, 11.5, 2.5)
    + p("M15.5 5.5A2 2 0 0 0 13.5 4H6.5A2.5 2.5 0 0 0 4 6.5v7a2 2 0 0 0 1.5 2"),
    "cut": c(6.5, 17.5, 2.7) + c(17.5, 17.5, 2.7) + p("M8 15.2 16.5 4", "M16 15.2 7.5 4"),
    "paste": p("M15.5 5.5H17a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2h1.5")
    + r(8.5, 3.5, 7, 4, 1.5),
    "search": LENS,
    "zoom-in": LENS + p("M10.7 8.2v5", "M8.2 10.7h5"),
    "zoom-out": LENS + p("M8.2 10.7h5"),
    "zoom-fit": p("M4 9V6a2 2 0 0 1 2-2h3", "M15 4h3a2 2 0 0 1 2 2v3", "M20 15v3a2 2 0 0 1-2 2h-3",
                  "M9 20H6a2 2 0 0 1-2-2v-3"),
    "eye": p("M2.8 12S6 5.8 12 5.8 21.2 12 21.2 12 18 18.2 12 18.2 2.8 12 2.8 12z") + c(12, 12, 2.8),
    "eye-off": p("M6.4 7.2C4 9 2.8 12 2.8 12S6 18.2 12 18.2c1.8 0 3.3-.5 4.6-1.3",
                 "M10 6c.6-.15 1.3-.2 2-.2 6 0 9.2 6.2 9.2 6.2a14 14 0 0 1-2 2.7", "M4 4l16 16"),
    "ping": p("M4.5 17.5a8.5 8.5 0 1 1 15 0", "M12 14l4-4.5") + dot(12, 14.3, 1.4),
    "add": p("M12 5v14", "M5 12h14"),
    "remove": p("M5 12h14"),
    "close": p("M6 6l12 12", "M18 6 6 18"),
    "check": p("M5 12.5l4.5 4.5L19 7"),
    "compress": p("M12 3v5.5", "M9.3 6 12 8.7 14.7 6", "M4.5 12h15", "M12 21v-5.5", "M9.3 18 12 15.3 14.7 18"),
    "undo": p("M4.5 9.5H14a5.25 5.25 0 0 1 0 10.5H9", "M8.5 5.5l-4 4 4 4"),
    "redo": p("M19.5 9.5H10a5.25 5.25 0 0 0 0 10.5h5", "M15.5 5.5l4 4-4 4"),
    "edit": p("M4.5 19.5l1-4.2L15.8 5a2 2 0 0 1 2.8 0l.4.4a2 2 0 0 1 0 2.8L8.7 18.5z", "M13.8 7l3.2 3.2"),
    "delete": p("M4.5 7h15", "M9 7V5.2A1.2 1.2 0 0 1 10.2 4h3.6A1.2 1.2 0 0 1 15 5.2V7",
                "M6.5 7l.8 11.2A2 2 0 0 0 9.3 20h5.4a2 2 0 0 0 2-1.8L17.5 7", "M10.3 11v5", "M13.7 11v5"),
    "folder": p("M3.5 17V6.8A1.8 1.8 0 0 1 5.3 5h4l2.2 2.5h7.2a1.8 1.8 0 0 1 1.8 1.8V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"),
    "folder-new": p("M3.5 17V6.8A1.8 1.8 0 0 1 5.3 5h4l2.2 2.5h7.2a1.8 1.8 0 0 1 1.8 1.8V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z",
                    "M12 10.5v5.5", "M9.25 13.25h5.5"),
    "folder-open": p("M3.8 18.3V6.8A1.8 1.8 0 0 1 5.6 5h3.7l2.2 2.5h5.7A1.8 1.8 0 0 1 19 9.3v1.2",
                     "M3.8 18.3l2.4-6.6a1.8 1.8 0 0 1 1.7-1.2h12.3a1 1 0 0 1 .95 1.35l-2.2 6a1.8 1.8 0 0 1-1.7 1.15H4.4a.65.65 0 0 1-.6-.7z"),
    "file": FILE,
    "file-text": FILE + p("M8.8 12.5h6.4", "M8.8 16h6.4"),
    "save": p("M4.5 6.5a2 2 0 0 1 2-2h9l4 4v9a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2z", "M8 19.5v-6h8v6", "M8 4.5v4h6v-4"),
    "home": p("M4 11.5 12 4.5l8 7", "M6 10v8a1.5 1.5 0 0 0 1.5 1.5h9A1.5 1.5 0 0 0 18 18v-8", "M10 19.5V14h4v5.5"),
    "storage": p("M4.5 6.5c0-1.4 3.4-2.5 7.5-2.5s7.5 1.1 7.5 2.5S16.1 9 12 9 4.5 7.9 4.5 6.5z",
                 "M4.5 6.5v11C4.5 18.9 7.9 20 12 20s7.5-1.1 7.5-2.5v-11", "M4.5 12c0 1.4 3.4 2.5 7.5 2.5s7.5-1.1 7.5-2.5"),
    "link": p("M10 14a4 4 0 0 0 5.7 0l3.1-3.1a4 4 0 0 0-5.7-5.7L12 6.3",
              "M14 10a4 4 0 0 0-5.7 0l-3.1 3.1a4 4 0 0 0 5.7 5.7L12 17.7"),
    "external": p("M10.5 5H7a2.5 2.5 0 0 0-2.5 2.5V17A2.5 2.5 0 0 0 7 19.5h9.5A2.5 2.5 0 0 0 19 17v-3.5", "M14.5 4.5h5v5",
                  "M19.3 4.7 11 13"),
    "auto": p("M13 3.5 5.5 13.5h5.7L10.5 20.5 18.5 10.3h-5.9z"),
    "nodes": c(12, 6, 2.3) + c(6, 17, 2.3) + c(18, 17, 2.3) + p("M10.9 8 7.1 15", "M13.1 8l3.8 7", "M8.3 17h7.4"),
    "clip": p("M19 11.5 12 18.5a4.6 4.6 0 0 1-6.5-6.5l7.3-7.3a3 3 0 0 1 4.3 4.3l-7.3 7.3a1.4 1.4 0 0 1-2-2l6.6-6.6"),
    "library": p("M12 6.8C10.3 5.4 7.7 5 4 5v12.5c3.7 0 6.3.4 8 1.8 1.7-1.4 4.3-1.8 8-1.8V5c-3.7 0-6.3.4-8 1.8z",
                 "M12 6.8v12.5"),
    "random": r(4.5, 4.5, 15, 15, 3) + dot(8.7, 8.7, 1.25) + dot(15.3, 8.7, 1.25) + dot(12, 12, 1.25)
    + dot(8.7, 15.3, 1.25) + dot(15.3, 15.3, 1.25),
    "globe": c(12, 12, 8.5) + p("M3.5 12h17", "M12 3.5c2.4 2.3 3.6 5.1 3.6 8.5s-1.2 6.2-3.6 8.5c-2.4-2.3-3.6-5.1-3.6-8.5s1.2-6.2 3.6-8.5z"),
    "lock": r(5, 10.5, 14, 9.5, 2.5) + p("M8 10.5V8a4 4 0 0 1 8 0v2.5"),
    "key": c(8, 16, 4) + p("M10.9 13.1 20 4", "M16.2 7.8l3 3", "M13.4 10.6l2 2"),
    "lock-open": r(5, 10.5, 14, 9.5, 2.5) + p("M8 10.5V8a4 4 0 0 1 7.6-1.7"),
    "more": dot(12, 5.5, 1.5) + dot(12, 12, 1.5) + dot(12, 18.5, 1.5),
    "more-h": dot(5.5, 12, 1.5) + dot(12, 12, 1.5) + dot(18.5, 12, 1.5),
    "menu": p("M4.5 7h15", "M4.5 12h15", "M4.5 17h15"),
    "list": dot(5, 7) + dot(5, 12) + dot(5, 17) + p("M9 7h11", "M9 12h11", "M9 17h11"),
    "grid": r(4.5, 4.5, 6, 6, 1.5) + r(13.5, 4.5, 6, 6, 1.5) + r(4.5, 13.5, 6, 6, 1.5) + r(13.5, 13.5, 6, 6, 1.5),
    "window": r(3.5, 4.5, 17, 15, 2.5) + p("M3.5 9h17", "M7 12.8h7", "M7 16h4.5"),
    "terminal": r(3.5, 4.5, 17, 15, 2.5) + p("M7.2 9.2l2.9 2.8-2.9 2.8", "M12.5 15h4"),
    "account": c(12, 8, 3.7) + p("M4.8 19.5c.8-3.3 3.6-5 7.2-5s6.4 1.7 7.2 5"),
    "calendar": r(4.5, 5.5, 15, 14, 2.5) + p("M4.5 10h15", "M8.5 3.8v3.2", "M15.5 3.8v3.2"),
    "cloud": p("M7.2 18.5a4.2 4.2 0 0 1-.5-8.4 5.6 5.6 0 0 1 10.9-.6 4.5 4.5 0 0 1-.6 9z"),
    "announce": p("M4.5 10v4a1 1 0 0 0 1 1H8l8.5 4V5L8 9H5.5a1 1 0 0 0-1 1z", "M8 15l1 4.5h2.5", "M19.8 10v4"),
    # arrows
    "arrow-up": p("M12 19V5", "M6.5 10.5 12 5l5.5 5.5"),
    "arrow-down": p("M12 5v14", "M6.5 13.5 12 19l5.5-5.5"),
    "arrow-left": p("M19 12H5", "M10.5 6.5 5 12l5.5 5.5"),
    "arrow-right": p("M5 12h14", "M13.5 6.5 19 12l-5.5 5.5"),
    "chevron-down": p("M7 10l5 5 5-5"),
    "chevron-up": p("M7 14.5l5-5 5 5"),
    "chevron-right": p("M10 7l5 5-5 5"),
    # the chat
    "chat": p(CHAT),
    "compose": p("M12 5H7a2.5 2.5 0 0 0-2.5 2.5V17A2.5 2.5 0 0 0 7 19.5h9.5A2.5 2.5 0 0 0 19 17v-5",
                 "M9.5 14.5l.6-2.7 7.3-7.3a1.5 1.5 0 0 1 2.1 2.1l-7.3 7.3z"),
    "rewritten": p("M4.5 19.5 13.5 10.5", "M17 3.2c.35 2.6 1.3 3.55 3.8 3.9-2.5.35-3.45 1.3-3.8 3.9-.35-2.6-1.3-3.55-3.8-3.9 2.5-.35 3.45-1.3 3.8-3.9z")
    + dot(8.2, 6.5, 1.2) + dot(18.5, 15.8, 1.2),
    "send": p("M20 4 3.8 10.2l6.7 3.3L13.8 20.2z", "M20 4l-9.5 9.5"),
    # how a group chooses its server
    "mode-fastest": p("M13 3L5.5 13.5h6L10.5 21L18.5 10.5h-6z"),
    "mode-hold": p("M9 4h6", "M10 4v6l-3.5 4h11L14 10V4", "M12 14v6.5"),
    "mode-failover": p("M4 7h9a4 4 0 0 1 4 4v7", "M13.5 14.5L17 18l3.5-3.5", "M4 17h5"),
    "mode-balancer": p("M3.5 12h5", "M8.5 12C12 12 12 6 16 6h4", "M8.5 12C12 12 12 18 16 18h4", "M8.5 12h11.5"),
    "mode-manual": p("M9 11V5.2a1.6 1.6 0 0 1 3.2 0V10", "M12.2 10.5a1.6 1.6 0 0 1 3.2 0V12", "M15.4 12a1.6 1.6 0 0 1 3.2 0v3.5a5 5 0 0 1-5 5h-1.4a5 5 0 0 1-4-2L5 14.2a1.5 1.5 0 0 1 2.3-1.9L9 14"),
    "flag": p("M6 20.5V4.5", "M6 5c4-2 7 1.8 12.5.2v8.6C13 15.4 10 11.6 6 13.6"),
    "quote": p("M9.5 7.5C6.3 8.5 5 10.5 5 14.2", "M18.5 7.5c-3.2 1-4.5 3-4.5 6.7") + c(7.3, 14.7, 2.3) + c(16.3, 14.7, 2.3),
    "good": p("M7.5 10.5v9H5A1.5 1.5 0 0 1 3.5 18v-6A1.5 1.5 0 0 1 5 10.5z",
              "M7.5 10.5 11.3 4c1.5 0 2.5 1 2.5 2.4L13.2 10h5.2a1.9 1.9 0 0 1 1.85 2.3l-1.2 5.6a2 2 0 0 1-1.95 1.6H7.5"),
    "bad": p("M7.5 13.5v-9H5A1.5 1.5 0 0 0 3.5 6v6A1.5 1.5 0 0 0 5 13.5z",
             "M7.5 13.5 11.3 20c1.5 0 2.5-1 2.5-2.4L13.2 14h5.2a1.9 1.9 0 0 0 1.85-2.3l-1.2-5.6a2 2 0 0 0-1.95-1.6H7.5"),
    # states
    "ok": c(12, 12, 8.5) + p("M8.3 12.3l2.6 2.6 4.9-5.4"),
    "warning": p("M10.6 4.8 3.3 17.6A1.6 1.6 0 0 0 4.7 20h14.6a1.6 1.6 0 0 0 1.4-2.4L13.4 4.8a1.6 1.6 0 0 0-2.8 0z",
                 "M12 9.5v4") + dot(12, 16.6),
    "error": c(12, 12, 8.5) + p("M9.2 9.2l5.6 5.6", "M14.8 9.2l-5.6 5.6"),
    "info": c(12, 12, 8.5) + p("M12 11.3v4.7") + dot(12, 8),
    "waiting": c(12, 12, 8.5) + p("M12 7.5V12l3 2"),
    "dot": dot(12, 12, 5),
    "circle-small": c(12, 12, 4.1),
    # check boxes and radio buttons of Fyne, in the places of its own ones
    "box": r(3.9, 3.9, 16.2, 16.2, 3.2),
    "box-fill": solid(rect_d(3.4, 3.4, 17.2, 17.2, 3.6)),
    "box-checked": solid(rect_d(3, 3, 18, 18, 4)) + cut(p("M7.3 12.4l3.3 3.3 6.1-6.7")),
    "box-partial": solid(rect_d(3, 3, 18, 18, 4)) + cut(p("M7.5 12h9")),
    "radio": c(12, 12, 9.1),
    "radio-checked": c(12, 12, 9.1) + dot(12, 12, 5),
    "radio-fill": solid(circle_d(12, 12, 6.2)),
}


def to_path(d):
    path = Path()
    parse_path(d, path.getPen(glyphSet=None))
    return path


def build(items):
    out = Path()
    for kind, d in items:
        if kind == "cut":
            out = op(out, build(d), PathOp.DIFFERENCE, fix_winding=True)
            continue
        part = to_path(d)
        if kind == "line":
            part.stroke(WIDTH, LineCap.ROUND_CAP, LineJoin.ROUND_JOIN, 4)
            part.convertConicsToQuads(0.02)
        part.simplify(fix_winding=True)
        out = op(out, part, PathOp.UNION, fix_winding=True) if len(list(out)) else part
    return out


def num(v):
    s = f"{v:.2f}".rstrip("0").rstrip(".")
    return "0" if s in ("-0", "") else s


def to_d(path):
    letters = {PathVerb.MOVE: "M", PathVerb.LINE: "L", PathVerb.QUAD: "Q", PathVerb.CUBIC: "C", PathVerb.CLOSE: "Z"}
    return "".join(letters[verb] + " ".join(num(v) for pt in pts for v in pt) for verb, pts in path)


def write(name, body):
    svg = f'<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">{body}</svg>\n'
    with open(os.path.join(OUT, name + ".svg"), "w", newline="\n") as f:
        f.write(svg)


def main():
    os.makedirs(OUT, exist_ok=True)
    for name, items in ICONS.items():
        write(name, f'<path fill="#000000" d="{to_d(build(items))}"/>')
    # The Local tab: the screen and the light of the core. Two colors, so
    # internal/icons paints this one itself (LocalState).
    ring, light = solid(circle_d(19, 18.5, 5)), dot(19, 18.5, 3.4)
    write("local-state", f'<path fill="SHAPE" d="{to_d(build(LOCAL + cut(ring)))}"/>'
          f'<path fill="LIGHT" d="{to_d(build(light))}"/>')
    # The Chats tab with something unseen, painted there too (AIChatNew).
    write("ai-chat-new", f'<path fill="SHAPE" d="{to_d(build(ICONS["ai-chat"] + cut(ring)))}"/>'
          f'<path fill="LIGHT" d="{to_d(build(light))}"/>')
    print(len(ICONS) + 2, "icons")


if __name__ == "__main__":
    main()

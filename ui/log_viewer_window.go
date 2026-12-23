// Package ui: log viewer window for Diagnostics (Internal, Core, API tabs).

package ui

import (
	"regexp"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

const (
	logViewerMaxLines = 300
	coreRefreshSec    = 5
)

var (
	logViewerMu     sync.Mutex
	logViewerWindow fyne.Window
)

// coreLogANSI matches terminal colour sequences the core writes into its log.
var coreLogANSI = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// coreLogRows turns core log entries into list rows: one row per text line.
// A List row has a fixed height, so an entry with embedded newlines (a
// goroutine dump from the daemon log stream) would paint over its neighbours.
// The list shows the newest row first, so the lines of one entry are stored
// in reverse order here and read top-down on screen.
func coreLogRows(entries []string) []string {
	rows := make([]string, 0, len(entries))
	for _, entry := range entries {
		entry = coreLogANSI.ReplaceAllString(entry, "")
		entry = strings.ReplaceAll(entry, "\r", "")
		entry = strings.ReplaceAll(entry, "\t", "    ")
		parts := strings.Split(strings.TrimRight(entry, "\n"), "\n")
		for i := len(parts) - 1; i >= 0; i-- {
			rows = append(rows, parts[i])
		}
	}
	if len(rows) > logViewerMaxLines {
		rows = rows[len(rows)-logViewerMaxLines:]
	}
	return rows
}

type logEntry struct {
	level debuglog.Level
	line  string
}

// parseCoreLevel returns a level hint for Core tab line coloring (by keywords in the line).
func parseCoreLevel(line string) debuglog.Level {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "error") {
		return debuglog.LevelError
	}
	if strings.Contains(lower, "warn") {
		return debuglog.LevelWarn
	}
	if strings.Contains(lower, "info") {
		return debuglog.LevelInfo
	}
	if strings.Contains(lower, "debug") || strings.Contains(lower, "verbose") {
		return debuglog.LevelVerbose
	}
	if strings.Contains(lower, "trace") {
		return debuglog.LevelTrace
	}
	return debuglog.LevelInfo
}

func levelColor(l debuglog.Level) string {
	switch l {
	case debuglog.LevelError:
		return "[ERROR]"
	case debuglog.LevelWarn:
		return "[WARN]"
	case debuglog.LevelInfo:
		return "[INFO]"
	case debuglog.LevelVerbose:
		return "[DEBUG]"
	case debuglog.LevelTrace:
		return "[TRACE]"
	default:
		return ""
	}
}

// OpenLogViewerWindow opens a separate window with Internal, Core, and API log tabs.
// If the window is already open, focuses it instead of opening a duplicate.
// Registers sinks on show and clears them on close. Core tab reads ac.CoreLogPath() (SPEC 137.1: the log in the root-owned folder after a TUN start on macOS).
func OpenLogViewerWindow(ac *core.AppController) {
	logViewerMu.Lock()
	if logViewerWindow != nil {
		w := logViewerWindow
		logViewerMu.Unlock()
		w.RequestFocus()
		return
	}
	logViewerMu.Unlock()

	app := ac.UIService.Application
	win := app.NewWindow(locale.T("Logs"))
	win.Resize(fyne.NewSize(700, 500))

	var (
		internalMu    sync.Mutex
		internalLines []logEntry
		internalList  *widget.List
		internalLevel debuglog.Level
		apiMu         sync.Mutex
		apiLines      []logEntry
		apiList       *widget.List
		apiLevel      debuglog.Level
		coreLines     []string
		coreList      *widget.List
		internalCh    = make(chan logEntry, 64)
		apiCh         = make(chan logEntry, 64)
		// done stops the consumers. The entry channels are never closed: a
		// goroutine inside Log() may still hold the old sink after
		// clearSinks, and a send on a closed channel panics.
		done           = make(chan struct{})
		coreTickStop   func()
		coreTabIndex   int
		coreRefreshBtn *widget.Button
	)

	trimToMax := func(entries []logEntry) []logEntry {
		if len(entries) <= logViewerMaxLines {
			return entries
		}
		return entries[len(entries)-logViewerMaxLines:]
	}

	// Internal tab: store all entries; filter by level for display
	internalLevel = debuglog.LevelTrace
	internalList = widget.NewList(
		func() int {
			internalMu.Lock()
			n := 0
			for _, e := range internalLines {
				if e.level <= internalLevel {
					n++
				}
			}
			internalMu.Unlock()
			return n
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("")
		},
		func(id widget.ListItemID, o fyne.CanvasObject) {
			internalMu.Lock()
			var e logEntry
			n := 0
			for _, ent := range internalLines {
				if ent.level <= internalLevel {
					n++
				}
			}
			// id 0 = newest (last filtered), id 1 = second newest, ...
			displayIdx := n - 1 - int(id)
			idx := 0
			for i := range internalLines {
				if internalLines[i].level <= internalLevel {
					if idx == displayIdx {
						e = internalLines[i]
						break
					}
					idx++
				}
			}
			internalMu.Unlock()
			lbl := o.(*widget.Label)
			// Line from debuglog already contains level prefix (e.g. [DEBUG], [ERROR])
			lbl.SetText(e.line)
		},
	)
	levelNames := []string{locale.TN(1, "Error"), locale.T("Warn"), locale.T("Info"), locale.T("Verbose"), locale.T("Trace")}
	levelByIndex := []debuglog.Level{debuglog.LevelError, debuglog.LevelWarn, debuglog.LevelInfo, debuglog.LevelVerbose, debuglog.LevelTrace}
	internalSelect := widget.NewSelect(levelNames, func(s string) {
		for i, n := range levelNames {
			if n == s {
				internalLevel = levelByIndex[i]
				break
			}
		}
		internalList.Refresh()
	})
	internalSelect.SetSelected(locale.T("Trace"))
	internalTop := container.NewHBox(widget.NewLabel(locale.T("Level:")), fynewidget.FitSelect(internalSelect))
	internalContent := container.NewBorder(internalTop, nil, nil, nil, internalList)

	// API tab: store all; filter by level for display
	apiLevel = debuglog.LevelTrace
	apiList = widget.NewList(
		func() int {
			apiMu.Lock()
			n := 0
			for _, e := range apiLines {
				if e.level <= apiLevel {
					n++
				}
			}
			apiMu.Unlock()
			return n
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("")
		},
		func(id widget.ListItemID, o fyne.CanvasObject) {
			apiMu.Lock()
			var e logEntry
			n := 0
			for _, ent := range apiLines {
				if ent.level <= apiLevel {
					n++
				}
			}
			// id 0 = newest (last filtered), id 1 = second newest, ...
			displayIdx := n - 1 - int(id)
			idx := 0
			for i := range apiLines {
				if apiLines[i].level <= apiLevel {
					if idx == displayIdx {
						e = apiLines[i]
						break
					}
					idx++
				}
			}
			apiMu.Unlock()
			lbl := o.(*widget.Label)
			lbl.SetText(levelColor(e.level) + " " + e.line)
		},
	)
	apiSelect := widget.NewSelect(levelNames, func(s string) {
		for i, n := range levelNames {
			if n == s {
				apiLevel = levelByIndex[i]
				break
			}
		}
		apiList.Refresh()
	})
	apiSelect.SetSelected(locale.T("Trace"))
	apiTop := container.NewHBox(widget.NewLabel(locale.T("Level:")), fynewidget.FitSelect(apiSelect))
	apiContent := container.NewBorder(apiTop, nil, nil, nil, apiList)

	// Core tab: в daemon-режиме логи ядра приходят по gRPC SubscribeLog
	// (файл лога принадлежит службе и недоступен пользователю), иначе —
	// из файла ac.CoreLogPath(): logs/sing-box.log или, после старта с TUN
	// на macOS, root-owned /Library/Logs/sing-box-lxd/classic.log.
	loadCore := func() {
		if lines, ok := ac.DaemonCoreLogLines(logViewerMaxLines); ok {
			fyne.Do(func() {
				if len(lines) == 0 {
					lines = []string{locale.T("(daemon log buffer is empty — no core output yet)")}
				}
				coreLines = coreLogRows(lines)
				if coreList != nil {
					coreList.Refresh()
				}
			})
			return
		}
		lines, err := services.ReadLastLines(ac.CoreLogPath(), logViewerMaxLines)
		if err != nil {
			debuglog.WarnLog("logViewer: Core read failed: %v", err)
			fyne.Do(func() {
				coreLines = []string{locale.T("Log file not available.")}
				if coreList != nil {
					coreList.Refresh()
				}
			})
			return
		}
		if lines == nil {
			fyne.Do(func() {
				coreLines = []string{locale.T("Log file not available.")}
				if coreList != nil {
					coreList.Refresh()
				}
			})
			return
		}
		fyne.Do(func() {
			coreLines = coreLogRows(lines)
			if coreList != nil {
				coreList.Refresh()
			}
		})
	}
	coreRefreshBtn = widget.NewButton(locale.T("Refresh"), func() {
		loadCore()
	})
	coreList = widget.NewList(
		func() int {
			return len(coreLines)
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("")
		},
		func(id widget.ListItemID, o fyne.CanvasObject) {
			// id 0 = newest (last line from file), id 1 = second newest, ...
			idx := len(coreLines) - 1 - int(id)
			if idx >= 0 {
				line := coreLines[idx]
				lbl := o.(*widget.Label)
				lvl := parseCoreLevel(line)
				lbl.SetText(levelColor(lvl) + " " + line)
			}
		},
	)
	coreTop := container.NewHBox(coreRefreshBtn)
	coreContent := container.NewBorder(coreTop, nil, nil, nil, coreList)

	// Tabs
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon(locale.T("Internal"), theme.DocumentIcon(), internalContent),
		container.NewTabItemWithIcon(locale.T("Core"), theme.ViewRefreshIcon(), coreContent),
		container.NewTabItemWithIcon(locale.T("API"), theme.MailComposeIcon(), apiContent),
	)
	coreTabIndex = 1

	tabs.OnSelected = func(t *container.TabItem) {
		idx := tabs.SelectedIndex()
		if idx == coreTabIndex {
			if coreTickStop != nil {
				coreTickStop()
			}
			ticker := time.NewTicker(coreRefreshSec * time.Second)
			done := make(chan struct{})
			coreTickStop = func() {
				close(done)
				ticker.Stop()
				coreTickStop = nil
			}
			go func() {
				for {
					select {
					case <-done:
						return
					case <-ticker.C:
						if platform.IsSleeping() {
							continue
						}
						loadCore()
					}
				}
			}()
			loadCore()
		} else {
			if coreTickStop != nil {
				coreTickStop()
				coreTickStop = nil
			}
		}
	}

	win.SetContent(tabs)

	// Sink callbacks: non-blocking send
	setSinks := func() {
		debuglog.SetInternalLogSink(func(level debuglog.Level, line string) {
			select {
			case internalCh <- logEntry{level, line}:
			default:
			}
		})
		api.SetAPILogSink(func(level debuglog.Level, line string) {
			select {
			case apiCh <- logEntry{level, line}:
			default:
			}
		})
	}
	clearSinks := func() {
		debuglog.ClearInternalLogSink()
		api.ClearAPILogSink()
	}

	// Goroutines that consume channels and update UI (store all; filter by level in list callbacks)
	go func() {
		for {
			select {
			case <-done:
				return
			case e := <-internalCh:
				internalMu.Lock()
				internalLines = trimToMax(append(internalLines, e))
				internalMu.Unlock()
				fyne.Do(func() {
					internalList.Refresh()
				})
			}
		}
	}()
	go func() {
		for {
			select {
			case <-done:
				return
			case e := <-apiCh:
				apiMu.Lock()
				apiLines = trimToMax(append(apiLines, e))
				apiMu.Unlock()
				fyne.Do(func() {
					apiList.Refresh()
				})
			}
		}
	}()

	setSinks()
	debuglog.DebugLog("logViewer: Logs window opened, sinks registered")

	win.SetOnClosed(func() {
		logViewerMu.Lock()
		if logViewerWindow == win {
			logViewerWindow = nil
		}
		logViewerMu.Unlock()
		if coreTickStop != nil {
			coreTickStop()
		}
		clearSinks()
		close(done)
	})

	logViewerMu.Lock()
	logViewerWindow = win
	logViewerMu.Unlock()
	win.Show()
}

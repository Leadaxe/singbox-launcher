package uiservice

import (
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/uitheme"
)

// UIService manages UI-related state, callbacks, and tray menu logic.
// It encapsulates all Fyne components and UI state to reduce AppController complexity.
// Placed in a separate package from other core services so that non-UI packages
// (e.g. ui/wizard/business) can import core/services without pulling in Fyne.
type UIService struct {
	// Fyne Components
	Application fyne.App
	MainWindow  fyne.Window
	// wizardWindows — открытые окна Конфигуратора по ключу цели
	// (TargetSpec.WizardWindowKey: "local" | "machine:<id>", SPEC 178): по
	// одному окну на цель, окна разных целей сосуществуют. Доступ только из
	// UI-потока — как и у прежнего одиночного поля.
	wizardWindows  map[string]WizardWindowEntry
	TrayIcon       fyne.Resource
	ApiStatusLabel *widget.Label

	// UI State Fields
	ProxiesListWidget *widget.List
	ListStatusLabel   *widget.Label

	// Icon Resources
	AppIconData   fyne.Resource
	GreenIconData fyne.Resource
	GreyIconData  fyne.Resource
	RedIconData   fyne.Resource

	// Parser progress UI
	ParserProgressBar *widget.ProgressBar
	ParserStatusLabel *widget.Label

	// Tray menu update protection
	TrayMenuUpdateInProgress bool
	TrayMenuUpdateMutex      sync.Mutex
	TrayMenuUpdateTimer      *time.Timer

	// Dock icon visibility state (macOS only)
	HideAppFromDock bool

	// Callbacks for UI logic
	RefreshAPIFunc         func()
	ResetAPIStateFunc      func()
	UpdateCoreStatusFunc   func()
	UpdateConfigStatusFunc func()
	// ShowServersListFunc — показать главное окно на вкладке со списком
	// узлов (Local). Ставит ui/app.go; пункт трея «Ещё N…» (SPEC 197).
	ShowServersListFunc      func()
	UpdateTrayMenuFunc       func()
	UpdateParserProgressFunc func(progress float64, status string)

	// ShowSubsResultFunc — финальный статус subscription operation
	// (success/error). Вызывается из core/config_service.go вместо
	// legacy `dialogs.ShowAutoHideInfo` popup'а — результат рендерится
	// in-place под Exit-кнопкой (см. ui/core_dashboard_subs_status.go).
	ShowSubsResultFunc func(success bool, message string)
	// AutoPingAfterConnectFunc is scheduled by the controller ~5s after sing-box
	// transitions into the running state, so node latency in the Servers tab is
	// fresh by the time the user looks at it. Registered by the Servers tab;
	// no-op until then. Controlled by StateService.IsAutoPingAfterConnectEnabled().
	AutoPingAfterConnectFunc func()

	// LxdOverride*Func — управление remote-override вкладки Servers из
	// Debug API (SPEC 100 §3.8): то же, что кнопки Connect/Disconnect на
	// вкладке Remote. Регистрируются UI-слоем (ui/lxd_remote_override.go);
	// nil = UI ещё не создан или лаунчер headless — API отвечает 503.
	LxdOverrideConnectFunc    func(id string) error
	LxdOverrideDisconnectFunc func()
	LxdOverrideStateFunc      func() (id, name string, active bool)
	// LxdMachineTransportFunc — транспорт подключённой машины из её выбора,
	// а не из APIService (там при взгляде на Local стоит транспорт своего
	// движка): machineID "" — выбранная сейчас машина, иначе только она.
	// ok=false — машина не подключена. Регистрируется UI-слоем
	// (RegisterOverrideAPIHooks); значение — *services.LxdRemoteTransport
	// (interface{}, чтобы uiservice не зависел от services).
	LxdMachineTransportFunc func(machineID string) (interface{}, bool)
	ShowUpdatePopupFunc     func(currentVersion, latestVersion string) // Called to show update popup

	// Dependencies (passed from AppController)
	RunningStateIsRunning func() bool
	SingboxPath           string
	// OnStateChange — опциональный callback, который вызывается при изменениях
	// UI-связанного состояния (например, открытие/закрытие визарда).
	// Используется для того, чтобы UI-компоненты (например, overlay) могли
	// подстраиваться под текущее состояние без жёсткой связи между слоями.
	OnStateChange func() // Called when UI state changes
	// OnWindowShown — опциональный callback, который вызывается после открытия главного окна
	// Используется для проверки обновлений при первом открытии окна после запуска с -tray
	OnWindowShown func() // Called after main window is shown
	// OnWindowHidden — парный к OnWindowShown: окно ушло в трей.
	//
	// Нужен потребителям с периодическим опросом (авто-обновление списка
	// узлов на Remote): пока окно скрыто, их запросы уходят в никуда — данные
	// никто не видит, а сеть и удалённая машина нагружаются.
	OnWindowHidden func() // Called after main window is hidden to tray

	// eventLoopStopped поднимается, когда Application.Run() вернул управление
	// (RunEventLoop). С этого момента GLFW терминирован, и QuitApplication
	// больше не обращается к драйверу.
	eventLoopStopped atomic.Bool
}

// RunEventLoop крутит цикл событий Fyne и возвращается, когда он закончился.
//
// Закончиться цикл может двумя путями. Выходы самого лаунчера (Quit в трее,
// Exit на дашборде, перезапуск ради рендерера) идут через GracefulExit и
// просят Fyne завершиться, пока цикл жив. Но драйвер glfw гасит цикл и сам,
// раньше любой нашей строки: по SIGINT/SIGTERM (catchTerm в
// internal/driver/glfw/driver_desktop.go) и по запросу закрыть его скрытое
// окно SystrayMonitor, у которого перехватчик закрытия — Quit драйвера. К
// возврату из Run() runGL уже вызвал glfw.Terminate() (loop.go), и
// GracefulExit из main() застаёт мёртвую библиотеку.
func (ui *UIService) RunEventLoop() {
	ui.Application.Run()
	ui.eventLoopStopped.Store(true)
}

// HideMainWindow прячет главное окно в трей, уведомляя подписчиков.
//
// Существует ради OnWindowHidden: прямой MainWindow.Hide() в местах вызова
// оставлял бы фоновые тикеры работать на невидимое окно.
func (ui *UIService) HideMainWindow() {
	if ui == nil || ui.MainWindow == nil {
		return
	}
	ui.MainWindow.Hide()
	if ui.OnWindowHidden != nil {
		ui.OnWindowHidden()
	}
}

// NewUIService creates and initializes a new UIService instance.
func NewUIService(appIconData, greyIconData, greenIconData, redIconData []byte,
	runningStateIsRunning func() bool, singboxPath string, onStateChange func()) (*UIService, error) {
	ui := &UIService{
		RunningStateIsRunning: runningStateIsRunning,
		SingboxPath:           singboxPath,
		OnStateChange:         onStateChange,
	}

	// Initialize icon resources
	ui.AppIconData = fyne.NewStaticResource("appIcon", appIconData)
	ui.GreyIconData = fyne.NewStaticResource("trayIcon", greyIconData)
	ui.GreenIconData = fyne.NewStaticResource("runningIcon", greenIconData)
	ui.RedIconData = fyne.NewStaticResource("errorIcon", redIconData)

	// Initialize Fyne application
	debuglog.InfoLog("UIService: Initializing Fyne application...")
	ui.Application = app.NewWithID("com.singbox.launcher")
	ui.Application.SetIcon(ui.AppIconData)

	ui.Application.Settings().SetTheme(uitheme.New(constants.AppTheme))

	// Initialize callbacks with default no-op handlers
	ui.RefreshAPIFunc = func() { debuglog.DebugLog("RefreshAPIFunc handler is not set yet.") }
	ui.ResetAPIStateFunc = func() { debuglog.DebugLog("ResetAPIStateFunc handler is not set yet.") }
	ui.UpdateCoreStatusFunc = func() {} // placeholder until dashboard sets real handler
	ui.UpdateConfigStatusFunc = func() { debuglog.DebugLog("UpdateConfigStatusFunc handler is not set yet.") }
	ui.UpdateTrayMenuFunc = func() { debuglog.DebugLog("UpdateTrayMenuFunc handler is not set yet.") }
	ui.UpdateParserProgressFunc = func(progress float64, status string) {
		debuglog.DebugLog("UpdateParserProgressFunc handler is not set yet. Progress: %.0f%%, Status: %s", progress, status)
	}
	ui.AutoPingAfterConnectFunc = func() {
		debuglog.DebugLog("AutoPingAfterConnectFunc handler is not set yet.")
	}
	ui.ShowUpdatePopupFunc = func(currentVersion, latestVersion string) {
		debuglog.DebugLog("ShowUpdatePopupFunc handler is not set yet. Current: %s, Latest: %s", currentVersion, latestVersion)
	}

	return ui, nil
}

// forceRepaint marks a window's content dirty right after Show().
//
// Un-hiding takes Fyne's doShowAgain path, which repaints immediately while
// the canvas may still be growing to the content's MinSize (content mutated
// in the background — subscription refresh, status changes — is only applied
// on the first repaint, since hidden windows don't redraw). That repaint sets
// the GL viewport from canvas.Size() rather than the real framebuffer, so the
// frame renders taller than the buffer and, OpenGL's origin being bottom-left,
// the top of the UI (the tab strip) is cut off. The window then catches up in
// size, but the resize is a no-op that leaves no dirty flag, so the broken
// frame stays on screen until something happens to repaint.
//
// Refresh() sets that dirty flag, so the next frame renders with geometry the
// window and canvas agree on. Windows-only in practice (see issue #92): on
// macOS orderFront forces an honest repaint anyway. Cheap enough not to gate
// on GOOS.
func forceRepaint(w fyne.Window) {
	if c := w.Canvas(); c != nil {
		if content := c.Content(); content != nil {
			content.Refresh()
		}
	}
}

// NudgeWindowsAfterWake grows every window by one pixel and shrinks it back.
//
// macOS only: after the system sleeps, windows keep handling clicks and Fyne
// keeps painting frames, but the screen shows the pre-sleep picture until the
// window is resized. Moving the window (which only re-binds the GL context)
// does not help; a size change makes the window server allocate a new
// surface, and that does. The two steps are apart in time so the intermediate
// size actually reaches the window server.
func (ui *UIService) NudgeWindowsAfterWake() {
	if ui == nil || ui.Application == nil || runtime.GOOS != "darwin" {
		return
	}
	fyne.Do(func() {
		var wins []fyne.Window
		var sizes []fyne.Size
		for _, w := range ui.Application.Driver().AllWindows() {
			c := w.Canvas()
			if c == nil {
				continue
			}
			s := c.Size()
			if s.Width < 50 || s.Height < 50 { // tray helper window and the like
				continue
			}
			w.Resize(fyne.NewSize(s.Width+1, s.Height))
			wins = append(wins, w)
			sizes = append(sizes, s)
		}
		debuglog.DebugLog("NudgeWindowsAfterWake: resized %d window(s) by 1px", len(wins))
		time.AfterFunc(300*time.Millisecond, func() {
			fyne.Do(func() {
				for i, w := range wins {
					w.Resize(sizes[i])
					forceRepaint(w)
				}
			})
		})
	})
}

// WizardWindowEntry — открытое окно Конфигуратора и фокус его дочерних окон
// (View, Outbound Edit, диалог правила): дочерние окна у каждого
// Конфигуратора свои, поэтому функция живёт в записи окна, а не в UIService.
type WizardWindowEntry struct {
	Window            fyne.Window
	FocusChildWindows func()
	// OpenSource открывает окно правки источника с этим тегом (цепочка,
	// сервер); false — такого источника в окне нет. Нужен баннеру «цепочка
	// не собрана» главного окна (SPEC 189).
	OpenSource func(tag string) bool
	// OpenLink показывает в этом окне, что несёт ссылка lxbox:// (SPEC 220).
	OpenLink func(link string)
}

// WizardWindowFor — окно Конфигуратора цели по ключу. Только UI-поток.
func (ui *UIService) WizardWindowFor(key string) (WizardWindowEntry, bool) {
	if ui == nil {
		return WizardWindowEntry{}, false
	}
	e, ok := ui.wizardWindows[key]
	return e, ok && e.Window != nil
}

// SetWizardWindow регистрирует окно Конфигуратора цели. Только UI-поток.
func (ui *UIService) SetWizardWindow(key string, e WizardWindowEntry) {
	if ui.wizardWindows == nil {
		ui.wizardWindows = make(map[string]WizardWindowEntry)
	}
	ui.wizardWindows[key] = e
}

// RemoveWizardWindow снимает окно цели из реестра. Только UI-поток.
func (ui *UIService) RemoveWizardWindow(key string) {
	delete(ui.wizardWindows, key)
}

// AnyWizardWindow — окно, которое поднимать по клику в главное окно:
// локальное приоритетно (Конфигуратор этой машины), иначе любое открытое.
func (ui *UIService) AnyWizardWindow() (WizardWindowEntry, bool) {
	if ui == nil {
		return WizardWindowEntry{}, false
	}
	if e, ok := ui.WizardWindowFor(wizardWindowKeyLocal); ok {
		return e, true
	}
	for _, e := range ui.wizardWindows {
		if e.Window != nil {
			return e, true
		}
	}
	return WizardWindowEntry{}, false
}

// LocalWizardOpen — открыт ли Конфигуратор этой машины: его Save пишет
// локальный state, окна машин к нему отношения не имеют.
func (ui *UIService) LocalWizardOpen() bool {
	_, ok := ui.WizardWindowFor(wizardWindowKeyLocal)
	return ok
}

// WizardWindowCount — сколько окон Конфигуратора открыто.
func (ui *UIService) WizardWindowCount() int {
	if ui == nil {
		return 0
	}
	return len(ui.wizardWindows)
}

// wizardWindowKeyLocal — ключ окна локальной цели. Литерал совпадает с
// template.TargetLocal (= TargetSpec.WizardWindowKey у Local); uiservice —
// листовой пакет и core/template не импортирует.
const wizardWindowKeyLocal = "local"

// ShowMainWindowOrFocusWizard ensures the main window is shown (unhidden),
// then if the Wizard is open it brings the Wizard to front and focuses it.
// This avoids the case where both windows are hidden and clicking "Open" does nothing.
func (ui *UIService) ShowMainWindowOrFocusWizard() {
	if ui == nil {
		return
	}
	fyne.Do(func() {
		if ui.MainWindow != nil {
			fynewidget.RestoreMinimized(ui.MainWindow)
			ui.MainWindow.Show()
			ui.MainWindow.RequestFocus()
			forceRepaint(ui.MainWindow)
		}

		if e, ok := ui.AnyWizardWindow(); ok {
			fynewidget.RestoreMinimized(e.Window)
			e.Window.Show()
			e.Window.RequestFocus()
			forceRepaint(e.Window)
		}

		if ui.OnWindowShown != nil {
			ui.OnWindowShown()
		}
	})
}

// RaiseCoveredWizards поднимает Конфигураторы, которые закрыло главное окно, вместе
// с их окнами правки. macOS при возвращении в программу поднимает только то окно, на
// которое нажали, а Конфигуратор меньше главного: он остаётся под ним, и кажется,
// что он закрылся. Конфигуратор этого компьютера — последним, он сверху.
func (ui *UIService) RaiseCoveredWizards(covered func(w, by fyne.Window) bool) {
	if ui == nil || ui.MainWindow == nil {
		return
	}
	raise := func(e WizardWindowEntry) {
		if e.Window == nil || !covered(e.Window, ui.MainWindow) {
			return
		}
		e.Window.RequestFocus()
		if e.FocusChildWindows != nil {
			e.FocusChildWindows()
		}
	}
	for key, e := range ui.wizardWindows {
		if key != wizardWindowKeyLocal {
			raise(e)
		}
	}
	raise(ui.wizardWindows[wizardWindowKeyLocal])
}

// UpdateUI updates all UI elements based on the current application state.
func (ui *UIService) UpdateUI() {
	fyne.Do(func() {
		if desk, ok := ui.Application.(desktop.App); ok {
			if ui.GreenIconData == nil || ui.GreyIconData == nil || ui.RedIconData == nil {
				debuglog.WarnLog("UpdateUI: Icons not initialized, skipping icon update")
				return
			}

			var iconToSet fyne.Resource

			if ui.RunningStateIsRunning() {
				iconToSet = ui.GreenIconData
			} else {
				if _, err := os.Stat(ui.SingboxPath); os.IsNotExist(err) {
					iconToSet = ui.RedIconData
				} else {
					iconToSet = ui.GreyIconData
				}
			}

			desk.SetSystemTrayIcon(iconToSet)
		}

		if !ui.RunningStateIsRunning() && ui.ResetAPIStateFunc != nil {
			debuglog.DebugLog("UpdateUI: Triggering API state reset because state is 'Down'.")
			ui.ResetAPIStateFunc()
		}

		if ui.UpdateTrayMenuFunc != nil {
			ui.UpdateTrayMenuFunc()
		}

		if ui.UpdateCoreStatusFunc != nil {
			ui.UpdateCoreStatusFunc()
		}
	})
}

// StopTrayMenuUpdateTimer safely stops the tray menu update timer.
func (ui *UIService) StopTrayMenuUpdateTimer() {
	ui.TrayMenuUpdateMutex.Lock()
	defer ui.TrayMenuUpdateMutex.Unlock()
	if ui.TrayMenuUpdateTimer != nil {
		ui.TrayMenuUpdateTimer.Stop()
		ui.TrayMenuUpdateTimer = nil
	}
}

// QuitApplication quits the Fyne application.
//
// Fyne's glfw driver runs its tray teardown (d.trayStop) inside Quit() only
// when `curWindow != nil`, i.e. when one of our windows currently holds focus
// (internal/driver/glfw/driver.go). Quitting from the tray menu with the main
// window hidden or unfocused therefore skips trayStop: on Windows the
// notification-area icon is never NIM_DELETE'd and systray's message pump
// keeps running, which is how quit-from-tray leaves a ghost icon and a
// lingering process behind (tray issue reported 2026-08).
//
// systray.Quit() below is the exact function fyne's own trayStop ends with
// (RunWithExternalLoop's `end` = nativeEnd + Quit) and it is guarded by a
// sync.Once, so calling it explicitly is safe whether or not the driver later
// gets to its own teardown. On Windows it posts WM_CLOSE to the systray window
// and deletes the notify icon immediately.
//
// Application.Quit() then closes all windows and unconditionally closes the
// driver's done channel, unwinding Run(). If the event loop still refuses to
// exit, the watchdog armed in GracefulExit force-exits the process.
//
// fyne.Do is correct from every caller context: tray actions and widget
// callbacks already run on the UI thread (the driver marshals tray actions
// via runOnMain), where Do queues for the next loop iteration — which only
// comes once the caller (GracefulExit, including its wait for the core to
// stop) has returned; nothing here runs concurrently with that teardown.
// Running on the UI thread also makes the darwin systray.Quit (AppKit
// NSStatusItem removal) thread-correct.
//
// Once the loop has ended there is nothing left to quit, and nothing may be
// touched: the driver ended it on its own (SIGTERM/SIGINT — see RunEventLoop)
// and has already called glfw.Terminate(). fyne.Do would then run inline
// (drained fast-path in runOnMainWithWait), and Application.Quit() would
// close every window through the dead library — a NotInitialized panic after
// a clean teardown, and a false entry in logs/crash.log.
func (ui *UIService) QuitApplication() {
	if ui.Application == nil || ui.eventLoopStopped.Load() {
		return
	}

	fyne.Do(func() {
		systray.Quit()
		ui.Application.Quit()
	})
}

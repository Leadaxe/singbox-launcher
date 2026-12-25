package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
	"singbox-launcher/ui/configurator"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	singboxHelpExtractText  = "Extract the binary into the bin folder.\n\n"
	singboxHelpLookForText  = "Look for: %s\n"
	singboxHelpMsgText      = "sing-box is the core binary.\n\n"
	wintunHelpInArchiveText = "In the download archive, take wintun.dll \n\n Your system is %s.\n\n "
	wintunHelpMsgText       = "wintun.dll is required for TUN mode on Windows.\n\n"
	wintunHelpPlaceText     = "Place it in the bin folder: bin\n\n"
)

// CoreDashboardTab управляет вкладкой Core Dashboard
type CoreDashboardTab struct {
	controller *core.AppController

	// board — блок сообщений; пустого на экране нет.
	board *noticeBoard
	// chains — «цепочка не собрана» (SPEC 189).
	chains *chainNotices

	// Состояние ядра: знак, слова, строка «сервер · задержка · время».
	power        *powerMark
	stateLabel   *fynewidget.Label
	summaryLabel *fynewidget.Label
	stateNote    string // что сказать вместо сервера: причина ошибки
	showServer   bool
	// serviceBtn — связь со своей службой; виден только в её режиме.
	serviceBtn *ttwidget.Button
	// startedAt — с какого момента работает ядро; ноль — неизвестно.
	coreRunning  bool
	startedAt    time.Time
	startedAtGen uint64
	clock        *proxyAutoRefresh // раз в минуту сверяет время работы

	startButton   *widget.Button
	stopButton    *widget.Button
	restartButton *ttwidget.Button
	// pendingOp — нажат Stop, ядро ещё не остановилось. Пока true,
	// updateRunningStatus не трогает кнопки: иначе промежуточный опрос
	// статуса вернул бы им активный вид посреди операции. О запуске знает
	// core (StartPhase), своего признака у окна нет.
	pendingOp              bool
	pendingOpGen           uint64 // поколение операции — отсекает просроченный таймаут
	pendingOpMismatchTicks int    // подряд тиков со СТАБИЛЬНО противоположным состоянием
	// restartHidden — отметка изменений, для которых «нужен перезапуск» скрыт;
	// linkHidden, coreOldHidden — то же у службы и версии её ядра.
	restartHidden uint64
	linkHidden    bool
	coreOldHidden string

	// connBtn / connDot — настройки подключения и жёлтая точка на них: ядро
	// службы старее требуемого.
	connBtn *ttwidget.Button
	connDot *canvas.Circle

	// Блок настроек: Configurator, Saved states, Core, Wintun.
	configRow          *fynewidget.SettingsRow
	stateRow           *fynewidget.SettingsRow
	coreRow            *fynewidget.SettingsRow
	wintunRow          *fynewidget.SettingsRow
	updateConfigButton *ttwidget.Button // обновить подписки
	moreConfigButton   *ttwidget.Button
	wizardButton       *widget.Button
	templateButton     *widget.Button
	stateSelect        *widget.Select
	coreDownload       *downloadControl
	wintunDownload     *downloadControl
	// Чего не хватает для запуска: по этому выбирается синяя кнопка.
	needCore, needWintun, needTemplate, needConfig bool

	// Ход и итог обновления подписок — под строкой Configurator.
	parserProgressBar *widget.ProgressBar
	subsToastBox      *fyne.Container
	subsToastTimer    *time.Timer

	openConnection func()

	// Data
	downloadInProgress       bool // Flag for sing-box download process
	wintunDownloadInProgress bool // Flag for wintun.dll download process
	rebuildInProgress        bool // «Rebuild config only» идёт в фоне; только UI-поток
}

// newCoreDashboard строит правую колонку вкладки Local.
func newCoreDashboard(ac *core.AppController, board *noticeBoard) (*CoreDashboardTab, fyne.CanvasObject) {
	tab := &CoreDashboardTab{controller: ac, board: board}
	tab.clock = &proxyAutoRefresh{interval: time.Minute, tick: func() { fyne.Do(tab.updateSummary) }}
	tab.chains = &chainNotices{ac: ac, board: board, hidden: map[string]string{}}
	watchSourceUpdates(ac, board)

	rows := []fyne.CanvasObject{tab.createConfigBlock(), tab.createStateBlock(), tab.createVersionBlock()}
	tab.wintunRow = tab.createWintunBlock()
	tab.wintunRow.Hidden = runtime.GOOS != "windows"
	rows = append(rows, tab.wintunRow)

	for _, r := range []*fynewidget.SettingsRow{tab.configRow, tab.stateRow, tab.coreRow, tab.wintunRow} {
		r.Compact = true
	}

	diagBtn := widget.NewButtonWithIcon(locale.T("Diagnostics"), icons.Diagnostics, func() {
		openCoreDiagnosticsWindow(tab.controller, core.CoreIn(services.ScopeLocal), locale.T("This computer"))
	})
	exitBtn := widget.NewButtonWithIcon(locale.T("Exit"), icons.Exit, ac.GracefulExit)
	profilerBtn := newTrafficProfilerButton(tab.controller)
	for _, b := range []*widget.Button{profilerBtn, diagBtn, exitBtn} {
		b.Importance = widget.LowImportance
	}

	column := container.NewVBox(
		tab.createStatusBlock(),
		gap(theme.Padding()),
		board.box,
		fynewidget.NewSettingsBlock("", rows...),
		gap(theme.Padding()),
		container.New(&centerFlow{}, profilerBtn, diagBtn, exitBtn),
	)
	// Прокрутка: при крупном шрифте и нескольких сообщениях колонка выше окна.
	content := components.WheelScroll(container.NewPadded(column), func(o fyne.CanvasObject) *container.Scroll {
		return container.NewVScroll(container.NewBorder(nil, nil, gap(components.ScrollbarGutterWidth-theme.Padding()), components.NewScrollGutter(), o))
	})

	// Регистрируем callback для обновления статуса при изменении RunningState
	// Сохраняем оригинальный callback, если он есть
	originalUpdateCoreStatusFunc := tab.controller.UIService.UpdateCoreStatusFunc
	tab.controller.UIService.UpdateCoreStatusFunc = func() {
		// Вызываем оригинальный callback, если он есть
		if originalUpdateCoreStatusFunc != nil {
			originalUpdateCoreStatusFunc()
		}
		// Вызываем наш callback
		fyne.Do(func() {
			tab.updateRunningStatus()
		})
	}

	// Признак «конфиг устарел» поднимает и фон (автообновление подписки,
	// появившийся набор правил): без перерисовки по событию запись «нужен
	// перезапуск» появлялась только при следующем изменении статуса ядра.
	if ac.EventBus != nil {
		ac.EventBus.Subscribe(events.StateChanged, func(ev events.Event) {
			p, ok := ev.Payload.(events.StateChangedPayload)
			if !ok {
				return
			}
			for _, c := range p.Changed {
				if c == "restart_dirty" || c == "restart_dirty_cleared" {
					fyne.Do(tab.updateRunningStatus)
					return
				}
			}
		})
	}

	// Регистрируем callback для обновления статуса конфига.
	// SPEC 047 phase 6: этот legacy-callback ещё дёргается из UI-путей
	// (configurator Save, dashboard Rebuild/Update/state-switch), поэтому
	// поле остаётся. Но core-пути (rebuild.go / config_service.go) больше
	// его не зовут — они публикуют events.ConfigBuilt, который ловит
	// подписчик ниже. См. SUB-TASK 3 (SPEC 070).
	tab.controller.UIService.UpdateConfigStatusFunc = func() {
		fyne.Do(func() {
			tab.updateConfigInfo()
		})
	}

	// SPEC 047 phase 6: config-status UI refresh теперь приходит через
	// EventBus. RebuildConfigIfDirty (rebuild.go) и UpdateConfigFromSubscriptions
	// (config_service.go) публикуют events.ConfigBuilt из core-goroutine'ы; здесь
	// мы делаем тот же refresh, что раньше делал прямой UpdateConfigStatusFunc
	// callback. Обёрнуто в fyne.Do — событие приходит не из UI-потока.
	if tab.controller.EventBus != nil {
		tab.controller.EventBus.Subscribe(events.ConfigBuilt, func(_ events.Event) {
			fyne.Do(func() {
				tab.updateConfigInfo()
			})
		})
	}

	// Регистрируем callback для обновления прогресса парсера. Поток:
	// строка под Configurator обновляется по каждому progress callback'у.
	tab.controller.UIService.UpdateParserProgressFunc = func(progress float64, status string) {
		fyne.Do(func() {
			if tab.parserProgressBar == nil {
				return
			}
			if progress < 0 {
				// Error state — финальный toast будет показан через ShowSubsResultFunc.
				tab.parserProgressBar.Hide()
				tab.updateConfigInfo()
				return
			}
			tab.setSubsToastInProgress(status, progress/100.0)
		})
	}

	// Финальный тост от RunParserProcess (success/error). Заменяет
	// in-progress toast зелёной ✓ / красной ✗ карточкой (auto-hide 20s).
	tab.controller.UIService.ShowSubsResultFunc = func(success bool, message string) {
		fyne.Do(func() {
			tab.setSubsToastResult(message, success)
			tab.updateConfigInfo()
		})
	}

	// Первоначальное обновление
	tab.updateRunningStatus()
	tab.updateConfigInfo()

	// Sing-box version is pinned via constants.RequiredCoreVersion (SPEC 046)
	// — no background latest-version polling here. Launcher self-update check
	// is independent (CheckLauncherVersionOnStartup, called from main.go).

	// Регистрируем callback для показа попапа обновления
	tab.controller.UIService.ShowUpdatePopupFunc = tab.showUpdatePopup

	return tab, content
}

// gap — пустое место заданного размера.
func gap(size float32) fyne.CanvasObject {
	r := canvas.NewRectangle(nil)
	r.SetMinSize(fyne.NewSquareSize(size))
	return r
}

// createStatusBlock — знак и состояние ядра, запуск и остановка.
func (tab *CoreDashboardTab) createStatusBlock() fyne.CanvasObject {
	// Настройки подключения ЛОКАЛЬНОГО ядра: движок (classic/daemon) и
	// сопряжение со своим демоном (SPEC 098).
	//
	// Место — рядом со знаком ядра, к которому они относятся: в шапке списка,
	// который может показывать узлы роутера, они читались бы как настройка
	// удалённой машины.
	openConn := func() {
		OpenConnectionWindow(tab.controller, func() {
			// Сменился движок или сопряжение — список прокси должен перечитать
			// данные нового транспорта.
			if tab.controller.UIService != nil && tab.controller.UIService.ResetAPIStateFunc != nil {
				tab.controller.UIService.ResetAPIStateFunc()
			}
			if tab.controller.UIService != nil && tab.controller.UIService.RefreshAPIFunc != nil {
				tab.controller.UIService.RefreshAPIFunc()
			}
			// Движок мог смениться classic↔daemon — маркер канала должен
			// появиться или исчезнуть вместе с ним.
			if tab.controller.UIService != nil && tab.controller.UIService.UpdateCoreStatusFunc != nil {
				tab.controller.UIService.UpdateCoreStatusFunc()
			}
		})
	}
	tab.connBtn = fynewidget.NewIconButton(icons.Settings, locale.T("Connection settings: core engine and daemon pairing"), openConn)
	tab.connBtn.Importance = widget.LowImportance
	tab.connDot = canvas.NewCircle(theme.Color(theme.ColorNameWarning))
	tab.connDot.Hide()
	tab.openConnection = openConn

	tab.power = newPowerMark()
	tab.stateLabel = fynewidget.NewLabel(locale.T("Checking..."))
	tab.stateLabel.SizeName = theme.SizeNameSubHeadingText
	tab.stateLabel.TextStyle = uitheme.Heading
	tab.stateLabel.Alignment = fyne.TextAlignCenter
	tab.stateLabel.Wrapping = fyne.TextWrapWord
	tab.summaryLabel = fynewidget.NewNote("")
	tab.summaryLabel.Alignment = fyne.TextAlignCenter
	tab.summaryLabel.Hide()

	// Связь со службой — про канал, а не про ядро: в её режиме «Off» без этой
	// строки читалось бы как поломка.
	tab.serviceBtn = ttwidget.NewButtonWithIcon(locale.TN(1, "Service"), icons.DotIdle, openConn)
	tab.serviceBtn.Importance = widget.LowImportance
	tab.serviceBtn.Hide()

	// Start/Stop уходят в фон (сборка, проверка ядром, пароль или gRPC), и
	// ответ может прийти через секунды. «Starting…» рисует updateRunningStatus
	// по StartPhase — одинаково для кнопки, меню, трея и Debug API.
	tab.startButton = widget.NewButtonWithIcon(locale.TN(1, "Start"), icons.Start, tab.start)
	tab.stopButton = widget.NewButtonWithIcon(locale.TN(1, "Stop"), icons.Stop, tab.stop)
	tab.stopButton.Hide()
	tab.restartButton = ttwidget.NewButtonWithIcon(locale.T("Restart"), icons.Restart, tab.restart)
	tab.restartButton.SetToolTip(locale.Tf("Restart sing-box (%s+R)", platform.ShortcutModifierLabel()))

	corner := container.New(&cornerDotLayout{size: 8}, tab.connBtn, tab.connDot)
	// Знак стоит на одной высоте с настройками: пустой полосы над ним нет.
	side := gap(tab.connBtn.MinSize().Width)
	top := container.NewBorder(nil, nil, side, container.NewVBox(corner),
		container.NewVBox(gap(theme.Padding()), container.NewCenter(tab.power)))
	return container.NewVBox(
		top,
		container.New(tightVBoxLayout{gap: -theme.InnerPadding()}, tab.stateLabel, tab.summaryLabel),
		container.NewCenter(tab.serviceBtn),
		container.New(&centerFlow{}, tab.startButton, tab.stopButton, tab.restartButton),
	)
}

func (tab *CoreDashboardTab) start() { core.StartSingBoxProcess() }

func (tab *CoreDashboardTab) stop() {
	tab.beginStopping()
	core.StopSingBoxProcess()
}

// restart — пересобрать конфиг и перезапустить ядро, как Cmd/Ctrl+R. Ядро
// стоит — это запуск.
func (tab *CoreDashboardTab) restart() {
	if !tab.controller.RunningState.IsRunning() {
		tab.start()
		return
	}
	// Дальше UpdateCoreStatusFunc: слежение за процессом поднимет ядро снова.
	tab.showCoreBusy(locale.T("Restarting..."), theme.ColorNamePrimary, nil)
	core.KillSingBoxForRestart()
}

// rebuildConfig — собрать config.json, не трогая работающее ядро.
func (tab *CoreDashboardTab) rebuildConfig() {
	ac := tab.controller
	if tab.rebuildInProgress {
		return
	}
	tab.rebuildInProgress = true
	// forced=true: нажали явно — пересобираем, даже если отметки изменений
	// чистые: сборка прогонит проверку ядром и покажет её ошибки.
	//
	// В фоне: сборка ждёт сеть и ядро, а на пределе страховки — ответа
	// в диалоге, который рисует UI-поток.
	go func() {
		err := ac.RebuildConfigIfDirty(true)
		fyne.Do(func() {
			tab.rebuildInProgress = false
			if err != nil {
				debuglog.WarnLog("CoreDashboard: RebuildConfigIfDirty failed: %v", err)
				// Отказ ядра сборка уже показала своим диалогом.
				if !core.IsConfigRejected(err) {
					dialogs.ShowError(ac.UIService.MainWindow, err)
					return
				}
			}
			tab.updateConfigInfo()
			if ac.UIService.UpdateCoreStatusFunc != nil {
				ac.UIService.UpdateCoreStatusFunc()
			}
		})
	}()
}

// showConfigMenu — редкие действия с конфигом.
func (tab *CoreDashboardTab) showConfigMenu() {
	state := tab.controller.GetVPNButtonState()
	ready := state.BinaryExists && tab.hasState()
	rebuild := fyne.NewMenuItem(locale.T("Rebuild config only"), tab.rebuildConfig)
	rebuild.Disabled = !ready || tab.rebuildInProgress
	restart := fyne.NewMenuItem(locale.T("Rebuild & restart sing-box"), tab.restart)
	restart.Disabled = !ready || !state.IsRunning
	showMenuUnder(tab.moreConfigButton, fyne.NewMenu("", rebuild, restart))
}

// hasState — есть ли state.json: из него собирается конфиг.
func (tab *CoreDashboardTab) hasState() bool {
	if tab.controller == nil || tab.controller.FileService == nil {
		return false
	}
	_, err := os.Stat(platform.GetWizardStatePath(tab.controller.FileService.Layout.Data))
	return err == nil
}

// createConfigBlock — строка Configurator: состояние конфига, обновление
// подписок с ходом и итогом, пересборка, вход в Конфигуратор.
func (tab *CoreDashboardTab) createConfigBlock() fyne.CanvasObject {
	tab.parserProgressBar = widget.NewProgressBar()

	// SPEC 045 invariant: Update сам config.json НЕ пишет; rebuild делает
	// `RebuildConfigIfDirty` — единственный writer config'а.
	tab.updateConfigButton = fynewidget.NewIconButton(icons.Refresh,
		locale.Tf("Update subscriptions (%s+U)", platform.ShortcutModifierLabel()), func() {
			// Сразу, не дожидаясь первого ответа: до него проходят секунды.
			tab.setSubsToastInProgress(locale.T("Starting..."), 0)
			go core.RunParserProcess()
		})
	tab.updateConfigButton.Importance = widget.LowImportance

	tab.moreConfigButton = fynewidget.NewIconButton(theme.MoreVerticalIcon(), locale.T("More actions"), tab.showConfigMenu)
	tab.moreConfigButton.Importance = widget.LowImportance

	tab.wizardButton = widget.NewButtonWithIcon(locale.T("Open"), icons.Configurator, func() {
		configurator.ShowConfigWizard(core.GetController().GetMainWindow())
	})
	tab.templateButton = widget.NewButtonWithIcon(locale.T("Download template"), icons.Download, tab.downloadConfigTemplate)
	tab.templateButton.Hide()

	tab.configRow = fynewidget.NewSettingsRow(locale.T("Configurator"), locale.T("Checking config..."),
		container.NewHBox(tab.updateConfigButton, tab.moreConfigButton, tab.wizardButton, tab.templateButton))
	tab.configRow.OnTapped = tab.readConfigOnDemand
	return container.New(tightVBoxLayout{gap: -theme.InnerPadding()}, tab.configRow, tab.createSubsStatusBlock())
}

// createVersionBlock — строка Core: версия и установка закреплённой.
func (tab *CoreDashboardTab) createVersionBlock() fyne.CanvasObject {
	help := func() {
		msg := locale.T(singboxHelpMsgText)
		if suffix := core.SingboxAssetSuffix(); suffix != "" {
			// Use the pinned RequiredCoreVersion in the filename hint — this
			// is exactly what the Download button installs.
			fileName := fmt.Sprintf("sing-box-%s-%s", constants.RequiredCoreVersion, suffix)
			msg += locale.Tf(singboxHelpLookForText, fileName)
		}
		if core.LegacyMacOSCore() {
			msg += locale.T("On an Intel Mac with macOS older than 13 the launcher installs the legacy core build: the naive protocol is not available on this macOS, and naive nodes are left out of the config.") + "\n"
		}
		msg += locale.T(singboxHelpExtractText) +
			locale.T("The button in the Core row downloads it. To do it by hand, take it from:")
		binDir := tab.controller.FileService.Layout.Data.Bin()
		urlLink := widget.NewHyperlink(constants.SingboxReleasesURL, nil)
		_ = urlLink.SetURLFromString(constants.SingboxReleasesURL)
		urlLink.OnTapped = func() {
			if err := platform.OpenURL(constants.SingboxReleasesURL); err != nil {
				dialogs.ShowError(tab.controller.GetMainWindow(), err)
			}
		}
		openBinBtn := widget.NewButtonWithIcon(locale.T("Open bin folder"), theme.FolderOpenIcon(), func() {
			if err := platform.OpenFolder(binDir); err != nil {
				dialogs.ShowError(tab.controller.GetMainWindow(), err)
			}
		})
		content := container.NewVBox(widget.NewLabel(msg), urlLink, openBinBtn)
		dialogs.ShowCustom(tab.controller.GetMainWindow(), locale.T("Sing-box"), locale.T("Close"), content)
	}
	tab.coreDownload = newDownloadControl(help, tab.handleDownload)
	tab.coreRow = fynewidget.NewSettingsRow(locale.T("Core"), locale.T("Checking..."), tab.coreDownload.box)
	return tab.coreRow
}

// readConfigOnDemand triggers a UI status refresh and logs the canonical
// state.json snapshot when the user clicks the config label. Pure
// informational — does not mutate anything. Reads from state.json (SPEC 045
// canonical source); legacy `@ParserConfig` reading из config.json удалено.
func (tab *CoreDashboardTab) readConfigOnDemand() {
	if tab.controller.UIService != nil && tab.controller.UIService.UpdateConfigStatusFunc != nil {
		tab.controller.UIService.UpdateConfigStatusFunc()
	}

	if tab.controller.FileService == nil {
		return
	}
	statePath := platform.GetWizardStatePath(tab.controller.FileService.Layout.Data)
	s, err := state.Load(statePath)
	if err != nil {
		debuglog.WarnLog("CoreDashboard: state.json not loaded on demand: %v", err)
		return
	}
	// Счётчики — из canonical s.Connections (SPEC 117): Load-проекция
	// s.ParserConfig — только для build-путей, читать её здесь незачем.
	debuglog.InfoLog("CoreDashboard: state.json snapshot (schema v%d, %d sources, %d outbounds, %d custom rules)",
		s.Version,
		len(s.Sources),
		len(s.Directions),
		len(s.CustomRules))
}

// downloadConfigTemplate — кнопка [Download template] вкладки Local.
//
// Само скачивание живёт в wizardtemplate.DownloadTemplate: тот же механизм
// зовёт Мастер и сборка config.json, когда обнаруживают, что файла нет.
// Здесь остаётся только UI:
// блокировка кнопки, диалоги и обновление статуса.
func (tab *CoreDashboardTab) downloadConfigTemplate() {
	configTemplateURL := wizardtemplate.GetTemplateURL()
	tab.templateButton.Disable()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wizardtemplate.DownloadTimeout)
		defer cancel()

		target, err := wizardtemplate.DownloadTemplate(ctx, tab.controller.FileService.Layout.Data, tab.controller.GetURLBytes)
		if err != nil {
			fyne.Do(func() {
				tab.templateButton.Enable()
				binDir := tab.controller.FileService.Layout.Data.Bin()
				debuglog.DebugLog("core_dashboard: showing download failed manual (template: %v)", err)
				// С причиной, а не «см. лог»: диалог без неё был тупиком.
				dialogs.ShowDownloadFailedManualWithReason(tab.controller.GetMainWindow(),
					locale.T("Config template download failed"), err.Error(), configTemplateURL, binDir)
			})
			return
		}
		fyne.Do(func() {
			dialog.ShowInformation(locale.T("Config Template"), locale.Tf("Template saved to %s", target), tab.controller.GetMainWindow())
			tab.updateConfigInfo()
		})
	}()
}

// handleDownload обрабатывает нажатие на кнопку Download/Reinstall.
// Версия не выбирается пользователем — DownloadCore сам подставит pinned
// `constants.RequiredCoreVersion` (форк-тег для всех платформ, вкл. windows/386), см. SPEC 046.
func (tab *CoreDashboardTab) handleDownload() {
	if tab.downloadInProgress {
		return
	}
	tab.downloadInProgress = true
	tab.coreDownload.progress(0)

	progressChan := make(chan core.DownloadProgress, 10)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		// Empty version → DownloadCore uses constants.RequiredCoreVersion.
		tab.controller.DownloadCore(ctx, "", progressChan)
	}()

	go func() {
		for progress := range progressChan {
			fyne.Do(func() {
				tab.coreDownload.progress(float64(progress.Progress) / 100.0)

				switch progress.Status {
				case "done":
					tab.downloadInProgress = false
					// Refresh: clears binary-not-found state + button label.
					_ = tab.updateVersionInfo()
					tab.updateRunningStatus()
					dialogs.ShowInfo(tab.controller.GetMainWindow(), locale.T("Download Complete"), progress.Message)
				case "error":
					tab.downloadInProgress = false
					tab.coreDownload.offer(locale.Tf("Download v%s", constants.RequiredCoreVersion))
					binDir := tab.controller.FileService.Layout.Data.Bin()
					// Log the real cause: the dialog only ever said "see the log",
					// while nothing actually wrote the failure to the log.
					debuglog.ErrorLog("core_dashboard: sing-box download failed: %s (err=%v)", progress.Message, progress.Error)
					dialogs.ShowDownloadFailedManualWithReason(
						tab.controller.GetMainWindow(),
						locale.T("sing-box download failed"),
						downloadFailureReason(progress.Error),
						constants.SingboxReleasesURL,
						binDir,
					)
				}
			})
		}
	}()
}

// downloadFailureReason turns a download error into a sentence the user can act
// on. The generic "see the log" text is a dead end — especially for the rate
// limit, which is not the user's fault, is not permanent, and has two concrete
// workarounds (wait, or switch exit node) that the old message never mentioned.
func downloadFailureReason(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, core.ErrGitHubRateLimited) {
		return locale.T("GitHub limits anonymous requests per IP address, and this limit has been reached — often because the current VPN node's address is shared with other users. Wait about an hour, switch to another node, or download the file manually.")
	}
	return err.Error()
}

// createWintunBlock — строка Wintun (только Windows).
func (tab *CoreDashboardTab) createWintunBlock() *fynewidget.SettingsRow {
	help := func() {
		archDir := "amd64"
		if runtime.GOARCH == "arm64" {
			archDir = "arm64"
		}
		msg := locale.T(wintunHelpMsgText) +
			locale.Tf(wintunHelpInArchiveText, archDir) +
			locale.T(wintunHelpPlaceText) +
			locale.T("The button in the Wintun row downloads it. To do it by hand, take it from:")
		binDir := tab.controller.FileService.Layout.Data.Bin()
		urlLink := widget.NewHyperlink(constants.WintunHomeURL, nil)
		_ = urlLink.SetURLFromString(constants.WintunHomeURL)
		urlLink.OnTapped = func() {
			if err := platform.OpenURL(constants.WintunHomeURL); err != nil {
				dialogs.ShowError(tab.controller.GetMainWindow(), err)
			}
		}
		openBinBtn := widget.NewButtonWithIcon(locale.T("Open bin folder"), theme.FolderOpenIcon(), func() {
			if err := platform.OpenFolder(binDir); err != nil {
				dialogs.ShowError(tab.controller.GetMainWindow(), err)
			}
		})
		content := container.NewVBox(widget.NewLabel(msg), urlLink, openBinBtn)
		dialogs.ShowCustom(tab.controller.GetMainWindow(), locale.T("Wintun"), locale.T("Close"), content)
	}
	tab.wintunDownload = newDownloadControl(help, tab.handleWintunDownload)
	return fynewidget.NewSettingsRow(locale.T("Wintun"), locale.T("Checking..."), tab.wintunDownload.box)
}

// handleWintunDownload обрабатывает нажатие на кнопку Download wintun.dll
func (tab *CoreDashboardTab) handleWintunDownload() {
	if tab.wintunDownloadInProgress {
		return // Уже идет скачивание
	}

	tab.wintunDownloadInProgress = true
	tab.wintunDownload.progress(0)

	go func() {
		progressChan := make(chan core.DownloadProgress, 10)

		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			tab.controller.DownloadWintunDLL(ctx, progressChan)
		}()

		for progress := range progressChan {
			fyne.Do(func() {
				tab.wintunDownload.progress(float64(progress.Progress) / 100.0)

				if progress.Status == "done" {
					tab.wintunDownloadInProgress = false
					tab.updateWintunStatus() // Обновляет статус и управляет кнопкой
					dialogs.ShowInfo(tab.controller.GetMainWindow(), locale.T("Download Complete"), progress.Message)
				} else if progress.Status == "error" {
					tab.wintunDownloadInProgress = false
					tab.wintunDownload.offer(locale.T("Download"))
					// wintun.dll ищется рядом с выбранным ядром (SPEC 135 §3.3) —
					// туда же её и класть руками.
					coreDir := filepath.Dir(tab.controller.FileService.WintunPath)
					reason := ""
					if errors.Is(progress.Error, core.ErrCoreDirReadOnly) {
						reason = progress.Message
					}
					debuglog.DebugLog("core_dashboard: showing download failed manual (wintun)")
					dialogs.ShowDownloadFailedManualWithReason(tab.controller.GetMainWindow(), locale.T("wintun.dll download failed"), reason, constants.WintunHomeURL, coreDir)
				}
			})
		}
	}()
}

// showUpdatePopup показывает попап с информацией об обновлении
func (tab *CoreDashboardTab) showUpdatePopup(currentVersion, latestVersion string) {
	if tab.controller == nil || tab.controller.UIService == nil || tab.controller.UIService.MainWindow == nil {
		debuglog.WarnLog("showUpdatePopup: UIService or MainWindow not available")
		return
	}

	// Устанавливаем флаг, что попап был показан
	tab.controller.SetUpdatePopupShown(true)

	// Создаем содержимое попапа
	fyne.Do(func() {
		downloadURL := "https://github.com/Leadaxe/singbox-launcher/releases/latest"

		// Создаем ссылку на скачивание
		downloadLink := widget.NewHyperlink(locale.T("Download from GitHub"), nil)
		if err := downloadLink.SetURLFromString(downloadURL); err != nil {
			debuglog.ErrorLog("showUpdatePopup: Failed to set URL: %v", err)
		}
		downloadLink.OnTapped = func() {
			if err := platform.OpenURL(downloadURL); err != nil {
				debuglog.ErrorLog("showUpdatePopup: Failed to open download URL: %v", err)
				dialogs.ShowError(tab.controller.UIService.MainWindow, fmt.Errorf("failed to open link: %w", err))
			}
		}

		// Создаем контейнер с информацией
		mainContent := container.NewVBox(
			widget.NewLabel(locale.T("A new version of the application is available")),
			widget.NewLabel(""),
			widget.NewLabel(locale.Tf("Current version: %s", currentVersion)),
			widget.NewLabel(locale.Tf("New version: %s", latestVersion)),
			widget.NewLabel(""),
			downloadLink,
		)

		d := dialogs.NewCustom(locale.T("Update Available"), mainContent, nil, locale.T("Close"), tab.controller.UIService.MainWindow)

		// Показываем диалог
		d.Show()
	})
}

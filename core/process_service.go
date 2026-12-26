package core

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/ctxutil"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/process"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	stopPrivilegedFailedText = "Could not stop sing-box with administrator rights (dialog cancelled or error). The core may still be running — try Stop again or quit sing-box in Activity Monitor."
)

const (
	// restartAttempts — сколько раз подряд перезапускать ядро, упавшее во
	// время работы (SPEC 218: одна тихая попытка; ошибка запуска не
	// перезапускается вовсе).
	restartAttempts = 1

	// crashRestartDelay — пауза перед автоперезапуском упавшего ядра.
	crashRestartDelay = 2 * time.Second

	// stabilityThreshold is the duration a process must run without crashing
	// before the crash counter is reset
	stabilityThreshold = 180 * time.Second

	// gracefulShutdownTimeout is the maximum time to wait for graceful shutdown
	// before forcing kill
	gracefulShutdownTimeout = 2 * time.Second

	// ghostTunCleanupDelay — пауза после exit sing-box перед SetupAPI cleanup.
	// На Win7 после taskkill драйверу / PnP нужен короткий момент, чтобы
	// отпустить device node. На non-Win7 — no-op внутри cleanup.
	ghostTunCleanupDelay = 500 * time.Millisecond
)

// runGhostTunCleanup выполняет SPEC 065 cleanup (Win7, aggressive mode).
// Вызывать только когда sing-box подтверждённо не работает.
//
// sync=false — фоновая goroutine (Stop, не блокирует UI).
// sync=true  — inline (Restart: cleanup до Start, чтобы не снести новый адаптер).
func runGhostTunCleanup(sync bool) {
	// SPEC 139 §6 п. 4: без прав ядро TUN не поднимало (гейт в Start), а
	// очистка пишет в HKLM и SetupAPI — пропуск молча.
	if windowsNotElevated() {
		debuglog.DebugLog("runGhostTunCleanup: skipped, not elevated")
		return
	}
	run := func() {
		defer func() {
			if r := recover(); r != nil {
				debuglog.WarnLog("runGhostTunCleanup: recovered from panic: %v", r)
			}
		}()
		time.Sleep(ghostTunCleanupDelay)
		removed, err := platform.CleanupGhostSingboxTunAdapters(platform.GhostTunCleanupAggressive)
		if err != nil {
			debuglog.WarnLog("runGhostTunCleanup: cleanup returned error: %v", err)
			return
		}
		if removed > 0 {
			debuglog.WarnLog("runGhostTunCleanup: removed %d stale adapter(s)", removed)
		}
	}
	if sync {
		run()
		return
	}
	go run()
}

// triggerGhostTunCleanup — async runGhostTunCleanup (не блокирует caller).
func triggerGhostTunCleanup() {
	runGhostTunCleanup(false)
}

// CleanupStaleTunAtStart удаляет накопившиеся singbox-tun WinTun-адаптеры при
// старте лаунчера (Win7, aggressive). Нужно после обновления с версии без
// auto-cleanup или если остались ghost'ы с прошлых сессий / reboot.
//
// Пропускаем, если sing-box уже запущен — иначе снесём активный адаптер.
// Не блокирует UI (фоновая goroutine, без задержки — stale уже давно мёртвые).
func (svc *ProcessService) CleanupStaleTunAtStart() {
	if isolatedCoreSession() {
		return
	}
	if found, pid := svc.isSingBoxProcessRunning(); found {
		debuglog.WarnLog("CleanupStaleTunAtStart: skipped (sing-box already running PID=%d)", pid)
		return
	}
	if svc.ac.RunningState.IsRunning() {
		debuglog.WarnLog("CleanupStaleTunAtStart: skipped (launcher thinks VPN is running)")
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				debuglog.WarnLog("CleanupStaleTunAtStart: recovered from panic: %v", r)
			}
		}()
		debuglog.WarnLog("CleanupStaleTunAtStart: scanning for stale singbox-tun adapters")
		removed, err := platform.CleanupGhostSingboxTunAdapters(platform.GhostTunCleanupAggressive)
		if err != nil {
			debuglog.WarnLog("CleanupStaleTunAtStart: cleanup returned error: %v", err)
			return
		}
		if removed > 0 {
			debuglog.WarnLog("CleanupStaleTunAtStart: removed %d stale adapter(s) from previous sessions", removed)
		}
	}()
}

// ProcessService encapsulates sing-box process lifecycle management.
// It handles starting, stopping, monitoring, and auto-restarting the sing-box process.
// The service ensures proper cleanup of TUN interfaces, log rotation, and process state management.
type ProcessService struct {
	ac *AppController
	// coreLog — куда пишет вывод последнее запущенное ядро (SPEC 137.1):
	// coreLogUnknown до первого старта в сессии, coreLogUser — лог в
	// каталоге пользователя, coreLogPrivileged — лог старта с TUN в root-owned каталоге.
	coreLog atomic.Int32
	// runAnywayCopy / runAnywayLog — «Run anyway» в диалоге отказа
	// повышенного старта на Windows (SPEC 150): до закрытия лаунчера ядро
	// берётся из bin\ (копия не прошла проверку) и/или пишет в лог
	// лаунчера (каталог classic.log не прошёл проверку). Не сохраняются.
	runAnywayCopy atomic.Bool //nolint:unused // читается только в classic_privileged_windows.go (//go:build windows)
	runAnywayLog  atomic.Bool //nolint:unused // читается только в classic_privileged_windows.go (//go:build windows)
	// run — отметка журнала и время текущего запуска ядра (SPEC 218).
	runMu sync.Mutex
	run   coreRunMark
	// startMark — идёт запуск: stopGen его начала + 1, 0 — не идёт. Запуск
	// длится минутами (сборка, пароль), и второй вызов за это время не
	// поднимает второе ядро и не спрашивает пароль ещё раз.
	startMark atomic.Uint64
	// launching — ядро прямо сейчас стартует под root (commitPrivilegedLaunch).
	launching atomic.Bool
	// stopGen растёт под CmdMutex на каждом Stop и при смене движка. Start
	// запоминает его в начале: изменился — запуск отменён, хотя
	// останавливать тогда было ещё нечего.
	stopGen atomic.Uint64
}

// Куда пишет вывод classic-ядро (ProcessService.coreLog).
const (
	coreLogUnknown int32 = iota
	coreLogUser
	coreLogPrivileged
)

// CoreLogPath — файл вывода текущего (или последнего) classic-ядра: лог в
// каталоге пользователя (<Logs>/sing-box.log), а после старта с TUN на
// macOS — platform.PrivilegedCoreLogPath в root-owned каталоге (SPEC 137.1): root в
// каталог пользователя не пишет. До первого старта в сессии — по конфигу
// (TUN на macOS → лог под root). Его читают Core-вкладка логов и тейлер
// профайлера трафика; дёшево после первого вызова.
func (ac *AppController) CoreLogPath() string {
	privileged := platform.PrivilegedCoreLogPath()
	if privileged == "" || ac.ProcessService == nil {
		return ac.FileService.ChildLogPath
	}
	state := ac.ProcessService.coreLog.Load()
	if state == coreLogUnknown {
		state = coreLogUser
		if classicElevatedUsesCopy() {
			// Windows: повышенный classic пишет в classic.log при любом конфиге.
			state = coreLogPrivileged
		} else if hasTun, err := config.ConfigHasTun(ac.FileService.ConfigPath); err == nil && hasTun {
			state = coreLogPrivileged
		}
		ac.ProcessService.coreLog.CompareAndSwap(coreLogUnknown, state)
		state = ac.ProcessService.coreLog.Load()
	}
	if state == coreLogPrivileged {
		return privileged
	}
	return ac.FileService.ChildLogPath
}

// NewProcessService constructs a ProcessService bound to the controller.
func NewProcessService(ac *AppController) *ProcessService {
	return &ProcessService{ac: ac}
}

// Почему запуск не состоялся. Человеку причину показывает диалог, эти тексты —
// лог и ответ Debug API.
var (
	errStartInProgress  = errors.New("a start is already in progress")
	errStartCancelled   = errors.New("the start was cancelled")
	errCoreRunning      = errors.New("sing-box is already running")
	errForeignCoreAlive = errors.New("another sing-box process is already running on this computer")
	errTunNeedsAdmin    = errors.New("TUN needs administrator rights")
	errNoCapabilities   = errors.New("sing-box has no Linux capabilities for TUN")
)

// Start launches the sing-box process.
// skipRunningCheck: если true, пропускает проверку на уже запущенный процесс (для автоперезапуска).
//
// Блокирует до запуска ядра или отказа: сеть, `sing-box check`, пароль
// администратора, вопрос страховки. Из UI-потока не звать — кнопки идут через
// LegacyBackend.StartVPN.
func (svc *ProcessService) Start(skipRunningCheck ...bool) error {
	gen, ok := svc.beginStart()
	if !ok {
		return errStartInProgress
	}
	return svc.runStart(gen, skipRunningCheck...)
}

// beginStart занимает запуск; не блокирует. false — другой уже идёт. gen —
// stopGen на этот момент: Stop, пришедший позже, запуск отменяет.
func (svc *ProcessService) beginStart() (gen uint64, ok bool) {
	gen = svc.stopGen.Load()
	if !svc.startMark.CompareAndSwap(0, gen+1) {
		debuglog.WarnLog("startSingBox: a start is already in progress, skipping")
		return 0, false
	}
	return gen, true
}

// runStart выполняет запуск, занятый beginStart.
func (svc *ProcessService) runStart(gen uint64, skipRunningCheck ...bool) error {
	svc.ac.notifyStartPhase()
	defer func() {
		svc.startMark.Store(0)
		svc.ac.notifyStartPhase()
	}()
	err := svc.startOnce(gen, skipRunningCheck...)
	if err != nil {
		debuglog.InfoLog("startSingBox: not started: %v", err)
	}
	return err
}

func (svc *ProcessService) startPhase() StartPhase {
	switch mark := svc.startMark.Load(); {
	case mark == 0:
		return StartIdle
	case mark-1 == svc.stopGen.Load():
		return StartPending
	default:
		return StartCancelling
	}
}

// cancelPendingStart отменяет запуск, который ещё готовится (см. stopGen).
func (svc *ProcessService) cancelPendingStart() {
	svc.ac.CmdMutex.Lock()
	svc.stopGen.Add(1)
	svc.ac.CmdMutex.Unlock()
	svc.startWasCancelled()
}

// startWasCancelled — после смены stopGen: идущий запуск мог стоять на вопросе
// страховки, и ждать ответа ему незачем.
func (svc *ProcessService) startWasCancelled() {
	if svc.startPhase() == StartCancelling {
		svc.ac.rebuildGate.startAbandoned()
		svc.ac.notifyStartPhase()
	}
}

// commitPrivilegedLaunch — последняя проверка перед стартом ядра под root:
// пароль уже введён, дальше запуск не отменить, только остановить ядро.
// Выход, пришедший после неё, ждёт launching (waitPrivilegedLaunch).
func (svc *ProcessService) commitPrivilegedLaunch(gen uint64) bool {
	svc.ac.CmdMutex.Lock()
	defer svc.ac.CmdMutex.Unlock()
	if svc.startCancelled(gen) {
		return false
	}
	svc.launching.Store(true)
	return true
}

// waitPrivilegedLaunch — выход из программы: ядро, которое прямо сейчас
// стартует под root, запуск сам и остановит (stopGen сменился), но на это
// нужны доли секунды. Окно пароля сюда не входит — его не ждут.
func (svc *ProcessService) waitPrivilegedLaunch(limit time.Duration) {
	for deadline := time.Now().Add(limit); svc.launching.Load() && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
}

// startCancelled — запуск, начатый при stopGen == gen, больше не нужен: с тех
// пор нажали Stop, сменили движок, начали переезд данных или выходят.
func (svc *ProcessService) startCancelled(gen uint64) bool {
	return svc.stopGen.Load() != gen || svc.ac.IsExiting() || svc.ac.IsStorageSwitching() ||
		svc.ac.BackendMode() != BackendClassic
}

// startOnce — тело запуска. nil — ядро запущено; отказ человеку уже показан.
//
// CmdMutex берётся только на сам запуск процесса: сборка и пароль под ним
// останавливали бы Stop и выход из программы, а выход идёт в UI-потоке.
func (svc *ProcessService) startOnce(gen uint64, skipRunningCheck ...bool) error {
	ac := svc.ac
	if svc.startCancelled(gen) {
		return errStartCancelled
	}
	if ac.RunningState.IsRunning() {
		if ac.UIService != nil && ac.UIService.Application != nil && ac.UIService.MainWindow != nil {
			dialogs.ShowAutoHideInfo(ac.UIService.Application, ac.UIService.MainWindow, locale.TN(1, "Info"), locale.T("Sing-Box already running (according to internal state)."))
		}
		return errCoreRunning
	}

	// Проверяем, не запущен ли уже процесс на уровне ОС (пропускаем при автоперезапуске)
	skipCheck := len(skipRunningCheck) > 0 && skipRunningCheck[0]
	if !skipCheck {
		if svc.checkAndShowSingBoxRunningWarning("startSingBox") {
			return errForeignCoreAlive
		}
	}

	// SPEC 045 phase 5.C — pre-start config rebuild:
	// если Wizard Save поднял dirty-маркеры (CacheStale / ConfigStale),
	// перед запуском sing-box пересобираем config.json из state + cache.
	// Это компенсирует UX-регрессию фазы 5.B: Wizard Save больше не пишет
	// config.json, и без этого хука sing-box стартовал бы со старым.
	//
	// Ошибка пересборки ОСТАНАВЛИВАЕТ запуск и показывается пользователю.
	// Прежнее «логируем и стартуем со старым config.json» прятало провал:
	// ядро работало, а настройки не применялись, и узнать об этом было
	// неоткуда.
	err := ac.rebuildConfigBeforeStart(false, func() bool { return svc.startCancelled(gen) })
	if svc.startCancelled(gen) {
		return errStartCancelled
	}
	if err != nil {
		debuglog.ErrorLog("startSingBox: config rebuild failed, sing-box not started: %v", err)
		ac.ShowRebuildError(err)
		return fmt.Errorf("config rebuild: %w", err)
	}

	// SPEC 139 §4: на Windows TUN без прав администратора не стартует —
	// вместо ядра диалог (перезапуск с правами или режим прокси). Сюда
	// приходят все входы: кнопка, трей, -start, Debug API, авто-рестарт.
	if ac.tunNeedsElevation() {
		ac.showTunElevationDialog()
		return errTunNeedsAdmin
	}

	// Check capabilities on Linux before starting
	if suggestion := platform.CheckAndSuggestCapabilities(ac.FileService.SingboxPath); suggestion != "" {
		debuglog.WarnLog("startSingBox: Capabilities check failed: %s", suggestion)
		if ac.UIService != nil && ac.UIService.MainWindow != nil {
			cmd := platform.GetSetCapCommand(ac.FileService.SingboxPath)
			dialogs.ShowLinuxCapabilitiesRequired(ac.UIService.MainWindow, locale.T("Linux capabilities required"), locale.T("Linux capabilities required")+"\n\n"+suggestion, cmd)
		}
		return errNoCapabilities
	}

	// Reload Clash API configuration from config.json before starting
	// This ensures we pick up any changes made via wizard or manual config edits
	if ac.APIService != nil {
		debuglog.InfoLog("startSingBox: Reloading Clash API configuration...")
		if err := ac.APIService.ReloadClashAPIConfig(); err != nil {
			debuglog.WarnLog("startSingBox: Warning: Failed to reload Clash API config: %v", err)
			// Continue anyway - API might not be configured or config might be invalid
		}
	}

	// Reset API cache before starting
	if ac.UIService != nil && ac.UIService.ResetAPIStateFunc != nil {
		debuglog.InfoLog("startSingBox: Resetting API state cache...")
		ac.UIService.ResetAPIStateFunc()
	}

	// On macOS, use privileged start only when config has TUN (so password is asked only when needed)
	if runtime.GOOS == "darwin" {
		hasTun, err := config.ConfigHasTun(ac.FileService.ConfigPath)
		if err != nil {
			debuglog.WarnLog("startSingBox: Could not check TUN in config: %v; assuming no TUN (no password).", err)
			hasTun = false
		}
		if hasTun {
			err := svc.startSingBoxPrivileged(gen)
			if err == nil {
				return nil
			}
			if svc.startCancelled(gen) {
				return errStartCancelled // окно ошибки после Stop ни к чему
			}
			// Отказ гейта копии уже показан своим диалогом с командой.
			if !errors.Is(err, errPrivilegedCopyNotReady) {
				ac.ShowStartupError(err)
			}
			return err
		}
	}

	ac.CmdMutex.Lock()
	defer ac.CmdMutex.Unlock()
	// Под мьютексом: Stop, прошедший раньше, поднял stopGen, а пришедший
	// позже дождётся запуска и остановит ядро.
	if svc.startCancelled(gen) {
		return errStartCancelled
	}

	// SPEC 141 §8: повышенный лаунчер на Windows исполняет только
	// защищённую копию ядра (гейт по токену при любом конфиге), вывод — в
	// classic.log с явным DACL.
	corePath := ac.FileService.SingboxPath
	var privilegedLog *os.File
	if classicElevatedUsesCopy() {
		path, logFile, err := ac.elevatedClassicStart()
		if err != nil {
			// Отказ гейта копии уже показан своим диалогом с командой.
			if !errors.Is(err, errPrivilegedCopyNotReady) {
				ac.ShowStartupError(err)
			}
			return err
		}
		corePath, privilegedLog = path, logFile
	}

	debuglog.WarnLog("startSingBox: Starting Sing-Box...")
	ac.SingboxCmd = exec.Command(corePath, "run", "-c", filepath.Base(ac.FileService.ConfigPath))
	platform.PrepareCommand(ac.SingboxCmd)
	ac.SingboxCmd.Dir = ac.FileService.Layout.Data.Bin()
	if privilegedLog != nil {
		ac.SingboxCmd.Stdout = privilegedLog
		ac.SingboxCmd.Stderr = privilegedLog
	} else if ac.FileService.ChildLogFile != nil {
		// Check and rotate log file before starting new process to prevent unbounded growth
		ac.FileService.CheckAndRotateLogFile(ac.FileService.ChildLogPath)

		// Write directly to file - no buffering in memory
		// This prevents memory leaks from accumulating log output
		// Logs are written immediately to disk, not stored in memory
		ac.SingboxCmd.Stdout = ac.FileService.ChildLogFile
		ac.SingboxCmd.Stderr = ac.FileService.ChildLogFile
	} else {
		debuglog.WarnLog("startSingBox: Warning: sing-box log file not available, output will not be logged.")
	}
	logPath := ac.FileService.ChildLogPath
	if privilegedLog != nil {
		logPath = privilegedLog.Name()
	} else if ac.FileService.ChildLogFile == nil {
		logPath = ""
	}
	svc.markCoreRun(logPath)
	startErr := ac.SingboxCmd.Start()
	if privilegedLog != nil {
		// У ядра свой дескриптор classic.log; наш больше не нужен.
		_ = privilegedLog.Close()
	}
	if err := startErr; err != nil {
		ac.ShowStartupError(fmt.Errorf("failed to start Sing-Box process: %w", err))
		debuglog.ErrorLog("startSingBox: Failed to start Sing-Box: %v", err)
		return fmt.Errorf("failed to start the sing-box process: %w", err)
	}
	if privilegedLog != nil {
		svc.coreLog.Store(coreLogPrivileged)
	} else {
		svc.coreLog.Store(coreLogUser)
	}
	ac.RunningState.Set(true)
	ac.StoppedByUser = false
	ac.RestartRequestedByUser = false
	// Add log with PID
	debuglog.DebugLog("startSingBox: Sing-Box started. PID=%d", ac.SingboxCmd.Process.Pid)

	// Start auto-loading proxies after sing-box is running
	go func() {
		// Small delay to ensure API is ready
		<-time.After(2 * time.Second)
		ac.AutoLoadProxies()
	}()

	go svc.Monitor(ac.SingboxCmd)
	return nil
}

// errPrivilegedCopyNotReady — гейт привилегированного старта отказал по
// root-owned копии ядра и сам показал диалог с командой (SPEC 137).
var errPrivilegedCopyNotReady = errors.New("the root-owned core copy for the privileged start is not ready")

// startSingBoxPrivileged starts sing-box with elevated privileges on macOS (for TUN).
// Команда root-шелла собирается в platform; оркестрация и состояние — здесь.
//
// SPEC 137: root исполняет только root-owned копию ядра и системные
// утилиты. Гейт проверяет копию до AEWP; не прошла — старта с привилегиями
// нет. Скрипт в каталоге данных больше не пишется. SPEC 137.1: вывод ядра
// root пишет в свой каталог (platform.PrivilegedCoreLogPath) и там же
// ротирует его; каталог пользователя root не трогает.
//
// CmdMutex на время пароля не берётся (см. startOnce); второй запуск не
// пускает startMark. gen — stopGen начала запуска: Stop или выход во время
// пароля — и ядро не стартует; после пароля — запуск сам его останавливает.
func (svc *ProcessService) startSingBoxPrivileged(gen uint64) error {
	ac := svc.ac
	corePath, err := ac.privilegedCoreCopyGate()
	if err != nil {
		return err
	}
	binDir := ac.FileService.Layout.Data.Bin()
	configName := filepath.Base(ac.FileService.ConfigPath)

	pidFilePath := filepath.Join(binDir, platform.PrivilegedPidFileName)
	// Скрипт старта до SPEC 137 больше ничто не исполняет — убираем, чтобы
	// он не выглядел действующим.
	legacyScript := filepath.Join(binDir, platform.PrivilegedLegacyScriptName)
	if err := os.Remove(legacyScript); err == nil {
		debuglog.InfoLog("startSingBox: removed the pre-SPEC 137 start script %s", legacyScript)
	} else if !os.IsNotExist(err) {
		debuglog.WarnLog("startSingBox: cannot remove the old start script %s: %v", legacyScript, err)
	}

	debuglog.WarnLog("startSingBox: Starting Sing-Box with elevated privileges (TUN) from %s...", corePath)
	svc.markCoreRun(platform.PrivilegedCoreLogPath())
	defer svc.launching.Store(false)
	scriptPID, singboxPID, err := platform.StartPrivilegedCore(corePath, binDir, configName,
		func() bool { return svc.commitPrivilegedLaunch(gen) })
	if err != nil {
		debuglog.WarnLog("startSingBox: privileged run failed: %v", err)
		return fmt.Errorf("privileged start failed: %w", err)
	}
	if scriptPID <= 0 {
		return fmt.Errorf("privileged start failed or cancelled (no PID)")
	}
	svc.coreLog.Store(coreLogPrivileged)
	svc.coreRunStarted()

	ac.CmdMutex.Lock()
	ac.SingboxCmd = nil
	ac.SingboxPrivilegedMode = true
	ac.SingboxPrivilegedPID = scriptPID
	ac.SingboxPrivilegedSingboxPID = singboxPID
	ac.SingboxPrivilegedPIDFile = pidFilePath
	ac.RunningState.Set(true)
	ac.StoppedByUser = false
	ac.RestartRequestedByUser = false
	// Сравнение под мьютексом: Stop, пришедший позже, сам увидит ядро.
	stopRequested := svc.stopGen.Load() != gen
	ac.CmdMutex.Unlock()

	if err := os.WriteFile(pidFilePath, []byte(fmt.Sprintf("%d\n%d", scriptPID, singboxPID)), platform.DefaultFileMode); err != nil {
		debuglog.WarnLog("startSingBox: cannot write %s: %v", pidFilePath, err)
	}
	debuglog.DebugLog("startSingBox: Sing-Box started with privileges (script PID=%d, sing-box PID=%d).", scriptPID, singboxPID)

	// Ожидание — только после записи состояния: процесс, умерший сразу,
	// иначе снял бы «работает» раньше, чем оно выставлено.
	go func() {
		platform.WaitForPrivilegedExit(scriptPID)
		svc.onPrivilegedScriptExited(scriptPID)
	}()

	if stopRequested {
		svc.Stop()
		return errStartCancelled
	}

	go func() {
		<-time.After(2 * time.Second)
		ac.AutoLoadProxies()
	}()
	return nil
}

// onPrivilegedScriptExited is called when the privileged script process exits (Wait4 returned).
// The script waits on sing-box, so when the script exits, sing-box has exited too.
func (svc *ProcessService) onPrivilegedScriptExited(scriptPID int) {
	ac := svc.ac
	ac.CmdMutex.Lock()
	defer ac.CmdMutex.Unlock()
	// Чужой PID: Stop уже снял состояние, и успел стартовать следующий запуск.
	if !ac.SingboxPrivilegedMode || ac.SingboxPrivilegedPID != scriptPID {
		return
	}
	ac.SingboxPrivilegedMode = false
	ac.SingboxPrivilegedPID = 0
	ac.SingboxPrivilegedSingboxPID = 0
	ac.SingboxPrivilegedPIDFile = ""
	ac.RunningState.Set(false)

	// SPEC 070: shared crash/restart decision. Privileged путь не имеет err
	// (скрипт ждёт sing-box; cmd.Wait отсутствует) → cleanExit=false, поэтому
	// actionClean здесь не возникает.
	outcome := svc.coreRunExited()
	action, newAttempts := decideCrashAction(ac.StoppedByUser, ac.RestartRequestedByUser, false, outcome.startFailed, ac.ConsecutiveCrashAttempts, restartAttempts)
	ac.ConsecutiveCrashAttempts = newAttempts
	switch action {
	case actionStoppedByUser:
		ac.StoppedByUser = false
		ac.RestartRequestedByUser = false
		debuglog.InfoLog("onPrivilegedScriptExited: Stopped by user.")
		return
	case actionUserRestart:
		ac.RestartRequestedByUser = false
		debuglog.InfoLog("onPrivilegedScriptExited: Restart requested by user, starting sing-box...")
		ac.CmdMutex.Unlock()
		runGhostTunCleanup(true)
		_ = svc.Start(true) // причина отказа уже в логе и в диалоге
		if ac.UIService != nil && ac.UIService.UpdateCoreStatusFunc != nil {
			ac.UIService.UpdateCoreStatusFunc()
		}
		ac.CmdMutex.Lock()
		return
	case actionStartFailed:
		debuglog.WarnLog("onPrivilegedScriptExited: the core did not start, no restart: %s", outcome.fatal)
		ac.showCoreStopped(outcome, false)
		return
	case actionMaxAttempts:
		debuglog.WarnLog("onPrivilegedScriptExited: the core stopped again after a restart: %s", outcome.fatal)
		ac.showCoreStopped(outcome, true)
		return
	}
	// action == actionCrashRestart — одна тихая попытка (SPEC 218).
	debuglog.WarnLog("onPrivilegedScriptExited: Sing-Box exited, auto-restart (attempt %d/%d)", ac.ConsecutiveCrashAttempts, restartAttempts)
	ac.CmdMutex.Unlock()
	if ctxutil.SleepWithContext(ac.ctx, crashRestartDelay) == nil {
		_ = svc.Start(true)
	}
	ac.CmdMutex.Lock()
	if ac.RunningState.IsRunning() {
		currentAttemptCount := ac.ConsecutiveCrashAttempts
		go func() {
			if ctxutil.SleepWithContext(ac.ctx, stabilityThreshold) != nil {
				return
			}
			ac.CmdMutex.Lock()
			defer ac.CmdMutex.Unlock()
			if ac.RunningState.IsRunning() && ac.ConsecutiveCrashAttempts == currentAttemptCount {
				ac.ConsecutiveCrashAttempts = 0
				if ac.UIService != nil && ac.UIService.UpdateCoreStatusFunc != nil {
					ac.UIService.UpdateCoreStatusFunc()
				}
			}
		}()
	}
}

// Monitor tracks the sing-box process and auto-restarts on crash (same logic as before).
func (svc *ProcessService) Monitor(cmdToMonitor *exec.Cmd) {
	ac := svc.ac
	// Store the PID we're monitoring to avoid conflicts with restarted processes
	monitoredPID := cmdToMonitor.Process.Pid

	// Wait for process completion - no timeout for long-running processes
	// The process should run until it exits or is stopped by user
	err := cmdToMonitor.Wait()

	ac.CmdMutex.Lock()
	defer ac.CmdMutex.Unlock()

	// GOLDEN STANDARD: Check order to prevent all race conditions
	// 1. First PID (is this my process?)
	if ac.SingboxCmd == nil || ac.SingboxCmd.Process == nil || ac.SingboxCmd.Process.Pid != monitoredPID {
		debuglog.DebugLog("monitorSingBox: Process was restarted (PID changed from %d). This monitor is obsolete. Exiting.", monitoredPID)
		return
	}

	// SPEC 070: shared crash/restart decision (steps 2-5). PID-check (step 1)
	// stays above; err==nil graceful-exit is fed via cleanExit so the decision
	// lives in one place but Monitor keeps its per-branch RunningState placement.
	outcome := svc.coreRunExited()
	action, newAttempts := decideCrashAction(ac.StoppedByUser, ac.RestartRequestedByUser, err == nil, outcome.startFailed, ac.ConsecutiveCrashAttempts, restartAttempts)

	// 2. Then StoppedByUser (did user stop it?)
	if action == actionStoppedByUser {
		debuglog.InfoLog("monitorSingBox: Sing-Box exited as requested by user.")
		ac.ConsecutiveCrashAttempts = newAttempts
		ac.RunningState.Set(false)
		ac.StoppedByUser = false // Reset flag for next start
		ac.RestartRequestedByUser = false
		// SPEC 065: cleanup phantom TUN-адаптеров на Win7 после exit sing-box.
		triggerGhostTunCleanup()
		return
	}

	// 3. Restart by user (Restart button): bring process back up immediately
	if action == actionUserRestart {
		ac.RestartRequestedByUser = false
		ac.RunningState.Set(false)
		ac.ConsecutiveCrashAttempts = newAttempts
		debuglog.InfoLog("monitorSingBox: Restart requested by user, starting sing-box...")
		// SPEC 065: sync cleanup до Start — sing-box мёртв, нового адаптера ещё нет.
		ac.CmdMutex.Unlock()
		runGhostTunCleanup(true)
		_ = svc.Start(true)
		if ac.UIService != nil && ac.UIService.UpdateCoreStatusFunc != nil {
			ac.UIService.UpdateCoreStatusFunc() // refresh "Restarting..." → "Running" or "Stopped" if start failed
		}
		ac.CmdMutex.Lock()
		return
	}

	// 4. Then err == nil (exited normally, not restart) — do not restart
	if action == actionClean {
		debuglog.WarnLog("monitorSingBox: Sing-Box exited gracefully (exit code 0).")
		ac.ConsecutiveCrashAttempts = newAttempts
		ac.RunningState.Set(false)
		return
	}

	// 5. Crash → restart with delay and attempt limit
	ac.RunningState.Set(false)
	ac.ConsecutiveCrashAttempts = newAttempts

	if action == actionStartFailed {
		debuglog.WarnLog("monitorSingBox: the core did not start (%v), no restart: %s", err, outcome.fatal)
		triggerGhostTunCleanup()
		ac.showCoreStopped(outcome, false)
		return
	}

	if action == actionMaxAttempts {
		debuglog.WarnLog("monitorSingBox: the core stopped again after a restart (%v): %s", err, outcome.fatal)
		triggerGhostTunCleanup()
		ac.showCoreStopped(outcome, true)
		return
	}

	// action == actionCrashRestart — одна тихая попытка (SPEC 218).
	debuglog.WarnLog("monitorSingBox: Sing-Box crashed: %v, attempting auto-restart (attempt %d/%d)", err, ac.ConsecutiveCrashAttempts, restartAttempts)

	ac.CmdMutex.Unlock()
	if ctxutil.SleepWithContext(ac.ctx, crashRestartDelay) != nil {
		ac.CmdMutex.Lock()
		debuglog.InfoLog("monitorSingBox: auto-restart cancelled, the launcher is exiting")
		return
	}
	// SPEC 065 hotfix (v0.9.9.1): cleanup phantom singbox-tun adapter from
	// the just-crashed sing-box BEFORE auto-restart. Без этого хука каждый
	// retry создаёт новый адаптер (singbox-tun0 → tun1 → tun2) потому что
	// старое имя ещё занято dead-but-not-cleaned-up phantom'ом. На 3
	// попытки = 3 phantom-адаптера, даже если юзер вообще не нажимал Stop.
	// Sync mode: cleanup точно завершится ДО Start.
	runGhostTunCleanup(true)
	_ = svc.Start(true)
	ac.CmdMutex.Lock()

	if ac.RunningState.IsRunning() {
		debuglog.InfoLog("monitorSingBox: Sing-Box restarted successfully.")
		currentAttemptCount := ac.ConsecutiveCrashAttempts
		go func() {
			if ctxutil.SleepWithContext(ac.ctx, stabilityThreshold) != nil {
				debuglog.InfoLog("monitorSingBox: Stability check cancelled (context cancelled)")
				return
			}
			ac.CmdMutex.Lock()
			defer ac.CmdMutex.Unlock()
			if ac.RunningState.IsRunning() && ac.ConsecutiveCrashAttempts == currentAttemptCount {
				debuglog.DebugLog("monitorSingBox: Process has been stable for %v. Resetting crash counter from %d to 0.", stabilityThreshold, ac.ConsecutiveCrashAttempts)
				ac.ConsecutiveCrashAttempts = 0
				if ac.UIService != nil && ac.UIService.UpdateCoreStatusFunc != nil {
					ac.UIService.UpdateCoreStatusFunc()
				}
			}
		}()
	} else {
		debuglog.DebugLog("monitorSingBox: Restart attempt %d failed.", ac.ConsecutiveCrashAttempts)
	}
}

// Stop attempts graceful shutdown, mirroring previous StopSingBoxProcess.
func (svc *ProcessService) Stop() {
	ac := svc.ac
	ac.CmdMutex.Lock()
	svc.stopGen.Add(1)
	ac.RestartRequestedByUser = false

	// CRITICAL: Set flag BEFORE sending signal
	// This ensures the monitor sees the flag even if the process exits very quickly
	ac.StoppedByUser = true
	ac.ConsecutiveCrashAttempts = 0

	if !ac.RunningState.IsRunning() {
		ac.StoppedByUser = false
		ac.CmdMutex.Unlock()
		svc.startWasCancelled()
		return
	}

	if ac.SingboxPrivilegedMode && ac.SingboxPrivilegedPID != 0 && ac.SingboxPrivilegedPIDFile != "" {
		pidFile := ac.SingboxPrivilegedPIDFile
		scriptPID := ac.SingboxPrivilegedPID
		singboxPID := ac.SingboxPrivilegedSingboxPID
		ac.CmdMutex.Unlock()
		debuglog.InfoLog("stopSingBox: Killing privileged Sing-Box (script PID %d, sing-box PID %d)...", scriptPID, singboxPID)
		if err := platform.KillPrivilegedProcess(scriptPID, singboxPID, pidFile); err != nil {
			debuglog.WarnLog("stopSingBox: Privileged kill failed: %v", err)
			ac.CmdMutex.Lock()
			ac.StoppedByUser = false
			ac.CmdMutex.Unlock()
			// На пути выхода диалог бессмысленен: GracefulExit идёт на
			// main-потоке Fyne, окно закрывается — ошибка остаётся в логе.
			if ac.hasUI() && !ac.IsExiting() {
				dialogs.ShowError(ac.UIService.MainWindow, fmt.Errorf("%s: %w", locale.T(stopPrivilegedFailedText), err))
			}
			return
		}
		ac.CmdMutex.Lock()
		// PID другой — выход скрипта уже обработан (onPrivilegedScriptExited),
		// а состояние принадлежит следующему запуску.
		if ac.SingboxPrivilegedPID == scriptPID {
			ac.SingboxPrivilegedMode = false
			ac.SingboxPrivilegedPID = 0
			ac.SingboxPrivilegedSingboxPID = 0
			ac.SingboxPrivilegedPIDFile = ""
			ac.RunningState.Set(false)
		}
		ac.StoppedByUser = false
		ac.CmdMutex.Unlock()
		// SPEC 065: privileged path не идёт через Monitor (нет cmd.Wait),
		// поэтому хук дублируется здесь. KillPrivilegedProcess вернулся
		// успешно ⇒ sing-box процесс подтверждённо завершён.
		triggerGhostTunCleanup()
		return
	}

	if ac.SingboxCmd == nil || ac.SingboxCmd.Process == nil {
		debuglog.InfoLog("StopSingBoxProcess: Inconsistent state detected. Correcting state.")
		ac.RunningState.Set(false)
		ac.StoppedByUser = false
		ac.CmdMutex.Unlock()
		return
	}

	debuglog.InfoLog("stopSingBox: Attempting graceful shutdown...")
	processToStop := ac.SingboxCmd.Process

	// Разблокируем мьютекс перед отправкой сигнала, чтобы не блокировать
	ac.CmdMutex.Unlock()

	var err error
	if runtime.GOOS == "windows" {
		debuglog.InfoLog("stopSingBox: Stopping Sing-Box PID %d...", processToStop.Pid)
		err = platform.KillProcessByPID(processToStop.Pid)
	} else {
		err = processToStop.Signal(os.Interrupt)
	}

	if err != nil {
		debuglog.WarnLog("stopSingBox: Graceful signal failed: %v. Forcing kill.", err)
		if killErr := processToStop.Kill(); killErr != nil {
			debuglog.ErrorLog("stopSingBox: Failed to kill Sing-Box process: %v", killErr)
		}
	} else {
		// Start watchdog timer that will kill the process if it doesn't close itself
		go func(pid int) {
			<-time.After(gracefulShutdownTimeout)
			pInfo, found, err := process.FindProcess(pid)
			if err == nil && found {
				_ = pInfo // pInfo is the process info; we only need to know it exists
				debuglog.DebugLog("stopSingBox watchdog: Process %d still running after timeout. Forcing kill.", pid)
				// Reliably kill the process and its child processes
				_ = platform.KillProcessByPID(pid)
			} else if err != nil {
				debuglog.DebugLog("stopSingBox watchdog: error checking process %d: %v", pid, err)
			}
		}(processToStop.Pid)
	}
}

// KillForRestart kills the sing-box process and asks the watcher to restart it (RestartRequestedByUser).
func (svc *ProcessService) KillForRestart() {
	ac := svc.ac
	ac.CmdMutex.Lock()

	if !ac.RunningState.IsRunning() {
		ac.CmdMutex.Unlock()
		svc.refreshCoreStatus()
		return
	}

	if ac.SingboxPrivilegedMode && ac.SingboxPrivilegedPID != 0 && ac.SingboxPrivilegedPIDFile != "" {
		pidFile := ac.SingboxPrivilegedPIDFile
		scriptPID := ac.SingboxPrivilegedPID
		singboxPID := ac.SingboxPrivilegedSingboxPID
		ac.RestartRequestedByUser = true // watcher will see exit and call Start(true)
		ac.CmdMutex.Unlock()
		debuglog.InfoLog("KillForRestart: Killing privileged Sing-Box (script PID %d, sing-box PID %d)...", scriptPID, singboxPID)
		if err := platform.KillPrivilegedProcess(scriptPID, singboxPID, pidFile); err != nil {
			debuglog.WarnLog("KillForRestart: Privileged kill failed: %v", err)
			svc.dropRestartRequest()
		}
		return
	}

	if ac.SingboxCmd == nil || ac.SingboxCmd.Process == nil {
		ac.CmdMutex.Unlock()
		svc.refreshCoreStatus()
		return
	}

	processToStop := ac.SingboxCmd.Process
	ac.RestartRequestedByUser = true // watcher will see exit and call Start(true)
	ac.CmdMutex.Unlock()

	debuglog.InfoLog("KillForRestart: Sending signal to PID %d...", processToStop.Pid)
	var err error
	if runtime.GOOS == "windows" {
		err = platform.KillProcessByPID(processToStop.Pid)
	} else if err = processToStop.Signal(os.Interrupt); err != nil {
		err = processToStop.Kill()
	}
	if err == nil {
		return
	}
	// Процесса уже нет — перезапуск сделает Monitor, запрос ещё нужен.
	if _, found, findErr := process.FindProcess(processToStop.Pid); findErr == nil && !found {
		return
	}
	debuglog.WarnLog("KillForRestart: PID %d was not stopped: %v", processToStop.Pid, err)
	svc.dropRestartRequest()
}

// dropRestartRequest — ядро не остановлено, перезапуска не будет. Оставшийся
// флаг выдал бы следующее падение ядра за нажатый Restart.
func (svc *ProcessService) dropRestartRequest() {
	svc.ac.CmdMutex.Lock()
	svc.ac.RestartRequestedByUser = false
	svc.ac.CmdMutex.Unlock()
	svc.refreshCoreStatus()
}

// refreshCoreStatus возвращает на дашборд настоящее состояние вместо
// «Restarting…», когда RunningState не менялся.
func (svc *ProcessService) refreshCoreStatus() {
	if ui := svc.ac.UIService; ui != nil && ui.UpdateCoreStatusFunc != nil {
		ui.UpdateCoreStatusFunc()
	}
}

// CheckIfRunningAtStart checks if sing-box is already running at application start.
// Shows a warning dialog if a running instance is detected.
func (svc *ProcessService) CheckIfRunningAtStart() {
	svc.checkAndShowSingBoxRunningWarning("CheckIfSingBoxRunningAtStart")
}

// checkAndShowSingBoxRunningWarning checks if sing-box is running and shows warning dialog if found.
// Returns true if process was found and warning was shown, false otherwise.
func (svc *ProcessService) checkAndShowSingBoxRunningWarning(ctx string) bool {
	if isolatedCoreSession() {
		return false
	}
	found, foundPID := svc.isSingBoxProcessRunning()
	if found {
		debuglog.DebugLog("%s: Found sing-box process already running (PID=%d). Showing warning dialog.", ctx, foundPID)
		if svc.ac.hasUI() {
			dialogs.ShowProcessKillConfirmation(svc.ac.UIService.MainWindow, func() {
				if runtime.GOOS == "darwin" {
					// On macOS the process may have been started with privileges (root); kill with elevated rights
					if err := platform.KillPrivilegedByPattern(); err != nil {
						debuglog.WarnLog("%s: Privileged kill failed (user may have cancelled): %v", ctx, err)
					}
				} else {
					processName := platform.GetProcessNameForCheck()
					var err error
					if runtime.GOOS == "windows" && foundPID > 0 && foundPID == findPrivilegedCopyInUserSession() {
						// SPEC 141 §8: копия ядра повышенного classic — только
						// по PID: sing-box-lxd.exe так же зовётся служба.
						err = platform.KillProcessByPID(foundPID)
					} else {
						err = platform.KillProcess(processName)
					}
					// SPEC 139 §6 п. 7: ядро повышенного экземпляра без прав не
					// снять — сообщение с перезапуском, RunningState не трогаем.
					if svc.ac.KillNeedsElevation(err) {
						svc.ac.ShowKillNeedsElevation()
						return
					}
				}
				// В daemon-режиме RunningState отражает ядро ДЕМОНА, а убили
				// мы осиротевший classic-процесс — состояние демона не
				// менялось, и Set(false) показал бы ложный «остановлен» до
				// следующего статус-кадра supervisor'а.
				if svc.ac.BackendMode() != BackendDaemon {
					svc.ac.RunningState.Set(false)
				}
			})
		}
		return true
	}
	debuglog.DebugLog("%s: No sing-box process found", ctx)
	return false
}

// getTrackedPID safely gets the PID of the tracked sing-box process.
func (svc *ProcessService) getTrackedPID() int {
	svc.ac.CmdMutex.Lock()
	defer svc.ac.CmdMutex.Unlock()
	if svc.ac.SingboxPrivilegedMode && svc.ac.SingboxPrivilegedPID != 0 {
		return svc.ac.SingboxPrivilegedPID
	}
	if svc.ac.SingboxCmd != nil && svc.ac.SingboxCmd.Process != nil {
		return svc.ac.SingboxCmd.Process.Pid
	}
	return -1
}

// parseCSVLine parses a CSV line, handling quoted fields.
func parseCSVLine(line string) []string {
	var parts []string
	var current strings.Builder
	inQuotes := false

	for _, r := range line {
		switch r {
		case '"':
			inQuotes = !inQuotes
		case ',':
			if !inQuotes {
				parts = append(parts, current.String())
				current.Reset()
			} else {
				current.WriteRune(r)
			}
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 || len(parts) > 0 {
		parts = append(parts, current.String())
	}
	return parts
}

// IsSingBoxProcessRunningOnSystem returns true if a sing-box process matching the launcher
// heuristic is running (any PID). Used when internal RunningState may be out of sync (e.g. failed privileged Stop).
func (svc *ProcessService) IsSingBoxProcessRunningOnSystem() (bool, int) {
	return svc.isSingBoxProcessRunning()
}

// isSingBoxProcessRunning checks if sing-box process is running on the system.
// Returns (isRunning, pid) tuple.
func (svc *ProcessService) isSingBoxProcessRunning() (bool, int) {
	ourPID := svc.getTrackedPID()
	if isolatedCoreSession() {
		if ourPID > 0 {
			_, found, err := process.FindProcess(ourPID)
			if err == nil && found {
				return true, ourPID
			}
		}
		return false, -1
	}

	if runtime.GOOS == "darwin" {
		// Аргумент-чувствительная проверка (pgrep -f по тому же паттерну,
		// что и privileged pkill): установленный демон `sing-box lxd` — это
		// процесс с тем же именем бинаря, но НЕ «чужой запущенный sing-box».
		// Имя-ориентированный скан (go-ps) ловил бы демона и предлагал его
		// убить — что противоречит всему daemon-режиму.
		if found, pid, err := findSingboxRunProcessDarwin(); err == nil {
			return found, pid
		}
		// pgrep недоступен/сломан. В daemon-режиме имя-ориентированный
		// fallback поймал бы демона `sing-box lxd` и предложил его убить —
		// тогда честнее пропустить проверку, чем стрелять по демону.
		if svc.ac.BackendMode() == BackendDaemon {
			return false, -1
		}
		// classic: fallback на старый скан по имени.
		return svc.isSingBoxProcessRunningWithPS(ourPID)
	}

	if runtime.GOOS == "windows" {
		// Use tasklist on Windows for better reliability
		processName := platform.GetProcessNameForCheck()
		cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("IMAGENAME eq %s", processName), "/FO", "CSV", "/NH")
		platform.PrepareCommand(cmd)
		output, err := cmd.Output()
		if err != nil {
			debuglog.WarnLog("isSingBoxProcessRunning: tasklist failed: %v", err)
			// Fallback to ps library
			return svc.isSingBoxProcessRunningWithPS(ourPID)
		}

		lines := strings.Split(string(output), "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := parseCSVLine(line)
			if len(parts) >= 2 {
				name := strings.Trim(parts[0], "\"")
				pidStr := strings.Trim(parts[1], "\"")
				// CRITICAL: Check that the process name matches sing-box.exe
				if strings.EqualFold(name, processName) {
					if pid, err := strconv.Atoi(pidStr); err == nil {
						if isWARPProbePID(pid) {
							continue
						}
						isOurProcess := (ourPID != -1 && pid == ourPID)
						debuglog.DebugLog("isSingBoxProcessRunning: Found process: PID=%d, name='%s' (our tracked PID=%d, isOurProcess=%v)",
							pid, name, ourPID, isOurProcess)
						return true, pid
					} else {
						debuglog.DebugLog("isSingBoxProcessRunning: Failed to parse PID '%s': %v", pidStr, err)
					}
				}
			}
		}
		debuglog.DebugLog("isSingBoxProcessRunning: tasklist found processes but none matched '%s'", processName)
		// SPEC 141 §8: копия ядра повышенного classic в сессии пользователя;
		// служба (сессия 0) к завершению не предлагается.
		if pid := findPrivilegedCopyInUserSession(); pid > 0 {
			debuglog.DebugLog("isSingBoxProcessRunning: found the protected core copy in a user session: PID=%d", pid)
			return true, pid
		}
		return false, -1
	}

	// For other OS use ps library
	return svc.isSingBoxProcessRunningWithPS(ourPID)
}

// isSingBoxProcessRunningWithPS uses ps library to check for running process
func (svc *ProcessService) isSingBoxProcessRunningWithPS(ourPID int) (bool, int) {
	processes, err := process.GetProcesses()
	if err != nil {
		debuglog.WarnLog("isSingBoxProcessRunningWithPS: error listing processes: %v", err)
		return false, -1
	}
	processName := platform.GetProcessNameForCheck()

	for _, p := range processes {
		execName := p.Name
		if strings.EqualFold(execName, processName) && !isWARPProbePID(p.PID) {
			foundPID := p.PID
			isOurProcess := (ourPID != -1 && foundPID == ourPID)
			debuglog.DebugLog("isSingBoxProcessRunningWithPS: Found process: PID=%d, name='%s' (our tracked PID=%d, isOurProcess=%v)", foundPID, execName, ourPID, isOurProcess)
			return true, foundPID
		}
	}
	debuglog.DebugLog("isSingBoxProcessRunningWithPS: No sing-box process found (checked %d processes)", len(processes))
	return false, -1
}

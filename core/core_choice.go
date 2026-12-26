package core

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// Выбор ядра этого компьютера: 1.14 — основное, его несут сборки, 1.15 —
// предварительное, на риск человека. Что выбрано, видно по самому ядру:
// поставленное руками 1.15 — тоже выбор. Сам лаунчер линию не меняет.

// CoreLine — линия ядра, которую можно выбрать.
type CoreLine string

const (
	CoreLineBase    CoreLine = "1.14"
	CoreLinePreview CoreLine = "1.15"
)

// coreInstallTimeout — срок скачивания и установки ядра.
const coreInstallTimeout = 10 * time.Minute

var (
	// ErrCoreInstallRunning — ядро уже скачивается.
	ErrCoreInstallRunning = errors.New("a core is being downloaded already")
	// ErrCoreLineUnknown — такой линии в выборе нет.
	ErrCoreLineUnknown = errors.New(`unknown core version: "1.14" or "1.15" is expected`)
)

// CoreVersionOf — закреплённая версия линии; "" — линии нет в выборе.
func CoreVersionOf(line CoreLine) string {
	switch line {
	case CoreLineBase:
		return constants.RequiredCoreVersion
	case CoreLinePreview:
		return constants.PreviewCoreVersion
	}
	return ""
}

// CoreLineOf — линия ядра версии version: всё новее 1.14 — предварительная.
// "" — версии нет или она не читается.
func CoreLineOf(version string) CoreLine {
	parts := strings.SplitN(strings.TrimPrefix(strings.TrimSpace(version), "v"), ".", 3)
	if len(parts) < 3 {
		return ""
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	switch {
	case err1 != nil || err2 != nil:
		return ""
	case major > 1 || minor > 14:
		return CoreLinePreview
	}
	return CoreLineBase
}

// CoreInstall — ход установки ядра. Err — почему сорвалась последняя.
type CoreInstall struct {
	Running  bool
	Version  string
	Progress int // 0–100
	Message  string
	Err      error
}

type coreInstaller struct {
	mu    sync.Mutex
	state CoreInstall
}

// returnedToBase — человек сам вернулся на 1.14: копия службы с ядром новее
// больше не «поставлена руками», её заменяет ядро лаунчера.
var returnedToBase atomic.Bool

func (ac *AppController) loadCoreChoice() {
	returnedToBase.Store(locale.LoadSettings(ac.FileService.Layout.Data.Bin()).CoreChoice == string(CoreLineBase))
}

// CoreChoice — выбранная линия: линия установленного ядра, а без него — та, что
// выбирали последней, иначе основная.
func (ac *AppController) CoreChoice() CoreLine {
	version, err := ac.GetInstalledCoreVersion()
	if line := CoreLineOf(version); err == nil && line != "" {
		return line
	}
	if ac.FileService != nil && locale.LoadSettings(ac.FileService.Layout.Data.Bin()).CoreChoice == string(CoreLinePreview) {
		return CoreLinePreview
	}
	return CoreLineBase
}

// ChosenCoreVersion — закреплённая версия выбранной линии: её ставит DownloadCore
// с пустой версией и с ней сравниваются ядро и служба этого компьютера. Может
// запустить `sing-box version` — не для UI-потока, пока версия не прочитана.
func (ac *AppController) ChosenCoreVersion() string { return CoreVersionOf(ac.CoreChoice()) }

// ServiceCoreDiffers — служба этого компьютера с ядром version отстала от выбора:
// ядро старее закреплённого, либо человек вернулся на 1.14, а у службы ещё 1.15.
func (ac *AppController) ServiceCoreDiffers(version string) bool {
	chosen := ac.ChosenCoreVersion()
	return CompareCoreVersion(version, chosen) == CoreVersionOlder ||
		returnedToBase.Load() && CoreLineOf(version) == CoreLinePreview && CoreLineOf(chosen) == CoreLineBase
}

// CoreInstallState — идёт ли установка ядра и чем кончилась последняя.
func (ac *AppController) CoreInstallState() CoreInstall {
	ac.coreInstall.mu.Lock()
	defer ac.coreInstall.mu.Unlock()
	return ac.coreInstall.state
}

func (ac *AppController) setCoreInstall(s CoreInstall) {
	ac.coreInstall.mu.Lock()
	ac.coreInstall.state = s
	ac.coreInstall.mu.Unlock()
	if ac.OnCoreInstall != nil {
		ac.OnCoreInstall(s)
	}
}

// InstallCore скачивает закреплённое ядро линии и ставит его вместо нынешнего; ход —
// в CoreInstallState и OnCoreInstall. Возвращается сразу. Сорвалось — остаётся
// прежнее ядро и прежний выбор. Работающий VPN не трогает: новое ядро — со
// следующего запуска, и конфиг для него пишется перед ним.
func (ac *AppController) InstallCore(line CoreLine) error {
	version := CoreVersionOf(line)
	if version == "" {
		return ErrCoreLineUnknown
	}
	ac.coreInstall.mu.Lock()
	if ac.coreInstall.state.Running {
		ac.coreInstall.mu.Unlock()
		return ErrCoreInstallRunning
	}
	ac.coreInstall.state = CoreInstall{Running: true, Version: version}
	ac.coreInstall.mu.Unlock()
	go ac.runCoreInstall(line, version)
	return nil
}

func (ac *AppController) runCoreInstall(line CoreLine, version string) {
	ac.setCoreInstall(CoreInstall{Running: true, Version: version})
	// До скачивания: сразу после замены файла решается, предлагать ли обновить
	// копию службы.
	previous := ac.storeCoreChoice(string(line))
	ctx, cancel := context.WithTimeout(context.Background(), coreInstallTimeout)
	defer cancel()
	progress := make(chan DownloadProgress, 10)
	go ac.DownloadCore(ctx, version, progress)
	var last DownloadProgress
	for p := range progress {
		last = p
		if p.Status != "done" && p.Status != "error" {
			ac.setCoreInstall(CoreInstall{Running: true, Version: version, Progress: p.Progress, Message: p.Message})
		}
	}
	out := CoreInstall{Version: version, Progress: last.Progress, Message: last.Message}
	if last.Status != "done" {
		ac.storeCoreChoice(previous)
		out.Err = last.Error
		if out.Err == nil {
			out.Err = errors.New(last.Message)
		}
		debuglog.ErrorLog("core %s: not installed, the previous one stays: %s (%v)", version, last.Message, out.Err)
	}
	ac.setCoreInstall(out)
}

func (ac *AppController) storeCoreChoice(choice string) (previous string) {
	if err := locale.UpdateSettings(ac.FileService.Layout.Data.Bin(), func(s *locale.Settings) {
		previous, s.CoreChoice = s.CoreChoice, choice
	}); err != nil {
		debuglog.WarnLog("core choice: not saved: %v", err)
	}
	returnedToBase.Store(choice == string(CoreLineBase))
	return previous
}

const serviceStartAfterMoveText = "Then press Start: the config will be written for the new core, until then the VPN is off."

// serviceStartNote — служба с ядром другой линии не поднимет VPN на прежнем конфиге.
func serviceStartNote(otherLine bool) string {
	if !otherLine {
		return ""
	}
	return "\n\n" + locale.T(serviceStartAfterMoveText)
}

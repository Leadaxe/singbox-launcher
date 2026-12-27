//go:build darwin

package core

// Выключение TUN на этом Mac: когда его не дают выключить и что убирают после.
// Общее у переключателя Конфигуратора и Debug API.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	tunOffCoreRunningText     = "Stop the sing-box core first (Core tab -> Stop), then turn off TUN.\n\nAfter TUN ran with administrator rights, the experimental cache under bin/ and core log files (logs/sing-box.log) may be owned by root. They are removed automatically when you turn TUN off, but only while the core is stopped."
	tunOffSingboxOnSystemText = "sing-box is still running on the system (detected PID %d). Use Core -> Stop (enter your password if asked) until the process exits, or end it in Activity Monitor, then turn off TUN.\n\nIf Stop was cancelled earlier, the launcher could think the core was stopped while sing-box was still running — that leaves the TUN interface and ports (e.g. mixed proxy) busy."
)

// TunOffRefusal — почему TUN сейчас не выключить, на языке окна (localized) или
// по-английски; пусто — можно.
func (ac *AppController) TunOffRefusal(localized bool) string {
	if ac == nil || ac.RunningState == nil {
		return ""
	}
	if ac.RunningState.IsRunning() {
		if localized {
			return locale.T(tunOffCoreRunningText)
		}
		return tunOffCoreRunningText
	}
	// RunningState may be false while sing-box still runs (e.g. privileged Stop failed or was cancelled).
	if ac.ProcessService != nil {
		if alive, pid := ac.ProcessService.IsSingBoxProcessRunningOnSystem(); alive {
			if localized {
				return locale.Tf(tunOffSingboxOnSystemText, pid)
			}
			return fmt.Sprintf(tunOffSingboxOnSystemText, pid)
		}
	}
	return ""
}

// pathUnderRoot returns true if target is inside root (after Clean), not escaping with "..".
func pathUnderRoot(root, target string) bool {
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// removeTunLeftover удаляет target своим uid (SPEC 137.1): target лежит под
// root лексически и после разрешения симлинков родителя, сам не симлинк.
func removeTunLeftover(root, target string) error {
	if !pathUnderRoot(root, target) {
		return fmt.Errorf("%s is outside %s, left in place", target, root)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("%s: %v", root, err)
	}
	realParent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return fmt.Errorf("%s: %v", filepath.Dir(target), err)
	}
	if !pathUnderRoot(realRoot, realParent) {
		return fmt.Errorf("%s resolves outside %s, left in place", target, root)
	}
	fi, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("%s: %v", target, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link, left in place", target)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("cannot remove %s: %v", target, err)
	}
	return nil
}

// RemoveTunLeftovers удаляет то, что ядро под root могло оставить root-owned:
// experimental.cache_file.path под bin/ (если есть) и логи ядра
// logs/sing-box.log и logs/sing-box.log.old. experimental — секция конфига, с
// которой ядро работало; пусто — кэш не трогается.
//
// SPEC 137.1: без root. Файлы лежат в каталогах пользователя, а право удаления
// даёт каталог, а не владелец файла — root-owned остатки лаунчер удаляет своим
// uid (removeTunLeftover). Интерфейс и маршруты ядро снимает само при выходе:
// привилегированных вызовов здесь нет.
func (ac *AppController) RemoveTunLeftovers(experimental json.RawMessage) error {
	if ac == nil || ac.FileService == nil {
		return nil
	}
	var targets []string
	binDir := filepath.Clean(ac.FileService.Layout.Data.Bin())
	logsDir := filepath.Clean(string(ac.FileService.Layout.Logs))

	if len(experimental) > 0 {
		if shouldRm, relPath := config.ExperimentalCacheFileFromSection(experimental); shouldRm && relPath != "" {
			var cacheAbs string
			if filepath.IsAbs(relPath) {
				cacheAbs = filepath.Clean(relPath)
			} else {
				cacheAbs = filepath.Join(binDir, filepath.Clean(relPath))
			}
			if pathUnderRoot(binDir, cacheAbs) {
				if _, err := os.Lstat(cacheAbs); err == nil {
					targets = append(targets, cacheAbs)
				}
			} else {
				debuglog.WarnLog("tun off: cache path outside bin, skip: %q", cacheAbs)
			}
		}
	}

	logPath := ac.FileService.ChildLogPath
	var removedCoreLogs bool
	for _, p := range []string{logPath, logPath + ".old"} {
		if !pathUnderRoot(logsDir, p) {
			continue
		}
		if _, err := os.Lstat(p); err == nil {
			targets = append(targets, p)
			removedCoreLogs = true
		}
	}

	if len(targets) == 0 {
		return nil
	}

	var failed []string
	for _, p := range targets {
		root := binDir
		if pathUnderRoot(logsDir, p) {
			root = logsDir
		}
		if err := removeTunLeftover(root, p); err != nil {
			debuglog.WarnLog("tun off: %v", err)
			failed = append(failed, err.Error())
			continue
		}
		debuglog.InfoLog("tun off: removed %s", p)
	}
	if len(failed) > 0 {
		return errors.New(strings.Join(failed, "\n"))
	}
	if removedCoreLogs {
		if rerr := ac.FileService.ReopenChildLogFile(); rerr != nil {
			debuglog.WarnLog("tun off: ReopenChildLogFile: %v", rerr)
		}
	}
	return nil
}

//go:build darwin || (windows && !386)

package core

import (
	"os"
	"runtime"
)

// daemonUninstallHint — команда удаления службы, если она установлена;
// иначе "". survivesPurge — команда идёт через root-owned копию службы
// (SPEC 136), которая лежит вне DataDir и переживает удаление данных.
func (ac *AppController) daemonUninstallHint() (command string, survivesPurge bool) {
	return daemonUninstallHintFor(ac.FileService.SingboxPath)
}

// daemonUninstallHintFor — то же без контроллера (флаг -purge-data): путь
// ядра считается цепочкой SPEC 135 §3.3 заново. Бинарь — по тому же
// правилу, что DaemonUninstallCommand: копия службы, если она безопасна,
// иначе ядро лаунчера (его удаление данных уносит — отсюда «сначала»).
// Без `--keep-copy`: копия уходит вместе со службой и данными.
func daemonUninstallHintFor(corePath string) (command string, survivesPurge bool) {
	l := systemDaemonServiceLayout()
	check := inspectDaemonServiceDefinition(l)
	switch {
	case check.State == DaemonServiceNotInstalled:
		return "", false
	case check.CopyUsable() && !copyCannotRemoveItself(corePath):
		return daemonUninstallCommandFor(l.CorePath, true, false), true
	}
	if corePath == "" {
		corePath = "sing-box"
	}
	return daemonUninstallCommandFor(corePath, true, false), false
}

// copyCannotRemoveItself — полное удаление идёт ядром лаунчера, а не копией:
// Windows не даёт запущенной программе удалить свой файл, и команда копии
// снимала бы службу, но оставляла копию и папку с ключами. Ядра лаунчера нет —
// остаётся копия.
func copyCannotRemoveItself(launcherCore string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	info, err := os.Stat(launcherCore)
	return err == nil && !info.IsDir()
}

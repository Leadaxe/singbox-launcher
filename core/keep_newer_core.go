//go:build darwin || (windows && !386)

package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/locale"
)

// Ядро новее ядра лаунчера не понижается: защищённая копия, которую поставили
// руками или обновила сама служба, остаётся. Команды install и copy копируют
// тот бинарь, которым запущены, поэтому при такой копии их запускает она сама:
// определение службы чинится, а ядро прежнее.

// newerCopyVersion — версия защищённой копии, если она цела (цепочка владения
// и sha256 из сайдкара) и новее ядра лаунчера версии launcherVersion; иначе "".
// Версии не сравнить или копия повреждена — "", её обновляют как обычно.
func newerCopyVersion(l daemonServiceLayout, launcherVersion string, hashes *fileHashCache) string {
	version := readDaemonServiceSidecarVersion(l.CorePath)
	if CompareCoreVersion(version, launcherVersion) != CoreVersionNewer {
		return ""
	}
	if returnedToBase.Load() && CoreLineOf(version) != CoreLineOf(launcherVersion) {
		return "" // 1.14 выбрали в лаунчере: копия с 1.15 ему уступает
	}
	if checkDaemonCopyChain(l) != nil || !copyMatchesSidecar(l.CorePath, hashes) {
		return ""
	}
	return version
}

// copyMatchesSidecar — файлы копии те, что записал install: macOS — один
// `sha256`, Windows — набор `files`. Сайдкар без хэшей — не подтверждено.
func copyMatchesSidecar(corePath string, hashes *fileHashCache) bool {
	data, err := os.ReadFile(daemonServiceSidecarPath(corePath))
	if err != nil {
		return false
	}
	var sidecar struct {
		SHA256 string `json:"sha256"`
		Files  []struct {
			Name   string `json:"name"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if json.Unmarshal(data, &sidecar) != nil {
		return false
	}
	same := func(path, want string) bool {
		sum, err := hashes.sum(path)
		return err == nil && want != "" && strings.EqualFold(sum, want)
	}
	if len(sidecar.Files) == 0 {
		return same(corePath, sidecar.SHA256)
	}
	core := false
	for _, f := range sidecar.Files {
		if f.Name != filepath.Base(f.Name) || !same(filepath.Join(filepath.Dir(corePath), f.Name), f.SHA256) {
			return false
		}
		core = core || strings.EqualFold(f.Name, filepath.Base(corePath))
	}
	return core
}

// serviceInstallSource — чем запускать install и copy: ядро лаунчера либо
// копия, если она новее. Второе значение — версия этого бинаря.
func serviceInstallSource(l daemonServiceLayout, launcherCore, launcherVersion string, hashes *fileHashCache) (binary, version string) {
	if kept := newerCopyVersion(l, launcherVersion, hashes); kept != "" {
		return l.CorePath, kept
	}
	return launcherCore, launcherVersion
}

// serviceInstallSource — то же для системной раскладки и ядра лаунчера.
func (ac *AppController) serviceInstallSource() (binary, version string) {
	return serviceInstallSource(systemDaemonServiceLayout(), ac.FileService.SingboxPath, ac.launcherCoreVersion(), &daemonServiceHashes)
}

// classicNewerCopyVersion — версия защищённой копии, если classic с этим
// config.json запустит её, а не ядро лаунчера (TUN на macOS, повышенный старт
// на Windows), и она новее; иначе "".
func (ac *AppController) classicNewerCopyVersion() string {
	if ac.FileService == nil {
		return ""
	}
	if !classicElevatedUsesCopy() {
		if tun, err := config.ConfigHasTun(ac.FileService.ConfigPath); !classicTunUsesCopy || err != nil || !tun {
			return ""
		}
	}
	return newerCopyVersion(systemDaemonServiceLayout(), ac.launcherCoreVersion(), &daemonServiceHashes)
}

const serviceStartAfterMoveText = "Then press Start: the config will be written for the new core, until then the VPN is off."

// serviceStartNote — служба с ядром другой линии не поднимет VPN на прежнем конфиге.
func serviceStartNote(otherLine bool) string {
	if !otherLine {
		return ""
	}
	return "\n\n" + locale.T(serviceStartAfterMoveText)
}

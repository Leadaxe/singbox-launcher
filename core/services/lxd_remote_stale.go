package services

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"time"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// builtWithState — настройки, записанные вместе с конфигом, не новее его:
// выключенный ядром узел сборка сохраняет сразу после записи файла.
const builtWithState = 2 * time.Second

// ConfigStale — новее ли настройки машины st её собранного конфига. known
// false — конфига нет. Записи о сборке нет — конфиг собран лаунчером до v2.5.1,
// он устарел. Запись о другом файле (его сменили) — решает время файлов.
func (r *RemoteRegistry) ConfigStale(id string, st *state.State) (stale, known bool) {
	configPath := platform.GetRemoteConfigPathFor(r.dataDir, id)
	raw, err := os.ReadFile(configPath)
	if err != nil || st == nil {
		return false, false
	}
	d, ok, err := r.Get(id)
	if err == nil && ok && d.Built == nil {
		return true, true
	}
	if err == nil && ok && d.Built.ConfigSHA == sumHex(raw) {
		return state.BuiltFromOther(state.SettingsPrint(st), d.Built.StatePrint), true
	}
	built, err := os.Stat(configPath)
	if err != nil {
		return false, false
	}
	saved, err := os.Stat(platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, id))
	if err != nil {
		return false, false
	}
	return saved.ModTime().After(built.ModTime().Add(builtWithState)), true
}

// SavedConfigStale — ConfigStale для настроек, лежащих на диске. Читает и
// разбирает файл состояния: не для UI-потока.
func (r *RemoteRegistry) SavedConfigStale(id string) bool {
	path := platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, id)
	if _, err := os.Stat(path); err != nil {
		return false
	}
	st, err := state.Load(path)
	if err != nil {
		debuglog.WarnLog("remote registry: %q: cannot tell whether the config is up to date: %v", id, err)
		return false
	}
	stale, _ := r.ConfigStale(id, st)
	return stale
}

func sumHex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

package core

import (
	"errors"
	"os"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// «Конфиг устарел» после перезапуска лаунчера.
//
// Отметка StateService живёт в памяти. На диске лежит отпечаток настроек, из
// которых собран config.json (settings.json, config_state_print): сборка сверяет
// его сама перед каждым запуском ядра, а restoreConfigStale — при старте
// лаунчера, чтобы кнопка Restart загорелась сразу.

// restoreConfigStale поднимает отметку, если настройки на диске — не те, из
// которых собран config.json. Записи о сборке нет или она испорчена — тоже:
// одна лишняя сборка дешевле старого конфига. Нет конфига или настроек —
// сверять нечего.
func (ac *AppController) restoreConfigStale(l paths.Layout) {
	if ac.StateService == nil {
		return
	}
	if _, err := os.Stat(ac.FileService.ConfigPath); err != nil {
		return
	}
	s, err := state.Load(platform.GetWizardStatePath(l.Data))
	if err != nil {
		if !errors.Is(err, state.ErrNotFound) {
			debuglog.WarnLog("config: cannot tell whether config.json is up to date: %v", err)
		}
		return
	}
	if state.BuiltFromOther(state.SettingsPrint(s), locale.LoadSettings(l.Data.Bin()).ConfigStatePrint) {
		debuglog.InfoLog("config: the settings are newer than config.json, it will be rebuilt before the next start")
		ac.StateService.MarkConfigStale()
	}
}

// markConfigOutdated — config.json устарел не из-за правки настроек (сменился
// шаблон, появился набор правил): по настройкам этого не видно, поэтому запись
// о сборке стирается.
func (ac *AppController) markConfigOutdated() {
	if ac.StateService == nil {
		return
	}
	ac.StateService.MarkConfigStale()
	if err := locale.UpdateSettings(ac.FileService.Layout.Data.Bin(), func(s *locale.Settings) { s.ConfigStatePrint = "" }); err != nil {
		debuglog.WarnLog("config: the build record is not cleared: %v", err)
	}
}

// stampConfigStatePrint записывает, из каких настроек собран config.json.
// Отметку «устарел» подняли после staleGen — запись пуста: причиной могли быть
// и не настройки. Сверка идёт под замком настроек: markConfigOutdated ставит
// отметку раньше, чем стирает запись, и потеряться не может.
func (ac *AppController) stampConfigStatePrint(l paths.Layout, builtFrom string, staleGen uint64) {
	err := locale.UpdateSettings(l.Data.Bin(), func(s *locale.Settings) {
		if ac.StateService.ConfigStaleGen() != staleGen {
			builtFrom = ""
		}
		s.ConfigStatePrint = builtFrom
	})
	if err != nil {
		debuglog.WarnLog("config: the build record is not saved: %v", err)
	}
}

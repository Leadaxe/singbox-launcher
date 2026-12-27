package core

import (
	"time"

	"singbox-launcher/core/debugapi"
	"singbox-launcher/internal/debuglog"
)

// portableAnswerPause — сколько ждать после команды Debug API: ответ уходит до
// переезда данных и перезапуска, а запись AI-чата об этом ответе — до переезда.
const portableAnswerPause = 1500 * time.Millisecond

// storageForAPI — раздел Storage для Debug API.
func (ac *AppController) storageForAPI() debugapi.Storage {
	on, can, reason := ac.PortableToggleState()
	out := debugapi.Storage{
		Portable: on, CanChange: can, Reason: reason,
		Data: ac.FileService.Layout.Data.Bin(), Leftover: ac.StorageLeftover(),
	}
	if can {
		to, err := ac.PortableSwitchTarget(!on)
		if err != nil {
			out.CanChange, out.Reason = false, err.Error()
		} else {
			out.MoveTo = to
		}
	}
	if text, ok := ac.portableSwitchFailure.Load().(string); ok {
		out.LastError = text
	}
	return out
}

// switchPortableSoon переключает режим после ответа; условия SwitchPortable
// проверяет заново. Удача перезапускает лаунчер.
func (ac *AppController) switchPortableSoon(on bool) {
	ac.portableSwitchFailure.Store("")
	time.AfterFunc(portableAnswerPause, func() {
		if _, err := ac.SwitchPortable(on); err != nil {
			debuglog.WarnLog("storage: portable switch asked through the API failed: %v", err)
			ac.portableSwitchFailure.Store(err.Error())
		}
	})
}

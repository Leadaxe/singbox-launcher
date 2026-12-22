// File default_direction.go — сборка остановлена: не годятся ни выбранное
// Default direction, ни основное Направление (build.RouteFinalUnavailableError).
package core

import (
	"errors"
	"os"

	"singbox-launcher/core/build"
	"singbox-launcher/core/events"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
)

// shownError — ошибка с текстом для человека; причина остаётся внутри.
type shownError struct {
	text  string
	cause error
}

func (e *shownError) Error() string { return e.text }
func (e *shownError) Unwrap() error { return e.cause }

// UserError — err для показа человеку: у остановленной из-за Default direction
// сборки текст переведён, остальное как есть. В журнал пишется сам err, он от
// языка интерфейса не зависит.
func UserError(err error) error {
	var e *build.RouteFinalUnavailableError
	if !errors.As(err, &e) {
		return err
	}
	text := ""
	switch e.Fallback {
	case "":
		text = locale.Tf("Default direction \"%s\" is not available. Choose another Default direction on the Rules tab.", e.Final)
	case e.Final:
		text = locale.Tf("Default direction \"%s\" is switched off or missing. Switch it on on the Directions tab or choose another Default direction on the Rules tab.", e.Final)
	default:
		text = locale.Tf("Default direction \"%s\" is not available, and \"%s\" is switched off or missing. Choose another Default direction on the Rules tab.", e.Final, e.Fallback)
	}
	return &shownError{text: text, cause: err}
}

// stoppedByDefaultDirection — сборка config.json остановлена из-за Default
// direction: файл не тронут, причина показана диалогом, как отказ ядра. nil —
// ошибка другая.
func (ac *AppController) stoppedByDefaultDirection(err error) error {
	var e *build.RouteFinalUnavailableError
	if !errors.As(err, &e) {
		return nil
	}
	_, statErr := os.Stat(ac.FileService.ConfigPath)
	rejected := &ConfigRejectedError{Err: e, NoPrevious: errors.Is(statErr, os.ErrNotExist)}
	debuglog.ErrorLog("RebuildConfigIfDirty: config not built: %v", rejected)
	if ac.UIService != nil && ac.UIService.MainWindow != nil {
		dialogs.ShowErrorText(ac.UIService.MainWindow, locale.T("The config was not built"),
			UserError(e).Error()+"\n\n"+rejected.previousText())
	}
	if ac.EventBus != nil {
		ac.EventBus.Publish(events.Event{Kind: events.ConfigBuilt,
			Payload: events.ConfigBuiltPayload{OK: false, Warnings: []string{rejected.Error()}}})
	}
	return rejected
}

// previousText — что осталось в работе, когда сборку остановило Default
// direction.
func (e *ConfigRejectedError) previousText() string {
	if e.NoPrevious {
		return locale.T("There is no config.json yet: the VPN will not start until you fix this.")
	}
	return locale.T("config.json was not replaced: the previous one is still in use.")
}

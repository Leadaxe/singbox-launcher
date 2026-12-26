package core

import (
	"errors"
	"fmt"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	parserText  = "Parser failed:\n\n%s\n\nPlease check:\n1. Subscription URL is valid\n2. Network connection\n3. Check parser.log for details"
	startupText = "Failed to start sing-box:\n\n%s\n\nPlease check:\n1. config.json is valid\n2. sing-box executable exists\n3. Check logs for details"
	rebuildText = "Failed to rebuild config.json:\n\n%s\n\nsing-box was not started with the previous config.json: it may not match your current settings. Fix the cause and try again."
)

// showErrorUI logs the error and shows it in the UI if available.
// category is used as a log prefix (e.g. "StartupError", "ParserError").
func (ac *AppController) showErrorUI(category string, err error) {
	debuglog.ErrorLog("%s: %v", category, err)
	if ac.hasUI() {
		dialogs.ShowError(ac.UIService.MainWindow, err)
	}
}

// ShowStartupError shows an error when sing-box fails to start.
func (ac *AppController) ShowStartupError(err error) {
	ac.noteStartProblem(err)
	ac.showErrorUI("StartupError", fmt.Errorf("%s", locale.Tf(startupText, err.Error())))
}

// ShowRebuildError shows why config.json could not be rebuilt before a core
// start. The start is abandoned rather than carried out on the previous
// config.json (rebuildConfigBeforeStart).
//
// Сборка ждёт ответа человека — вместо ошибки поднимается окно с вопросом.
func (ac *AppController) ShowRebuildError(err error) {
	ac.noteStartProblem(err)
	if errors.Is(err, ErrRebuildAwaitingAnswer) {
		ac.showPendingQuestion()
		return
	}
	ac.raiseMainWindow() // запуск мог прийти из трея или при входе в систему
	ac.showErrorUI("RebuildError", fmt.Errorf("%s", locale.Tf(rebuildText, err.Error())))
}

// ShowParserError shows an error when parser fails.
func (ac *AppController) ShowParserError(err error) {
	ac.showErrorUI("ParserError", fmt.Errorf("%s", locale.Tf(parserText, err.Error())))
}

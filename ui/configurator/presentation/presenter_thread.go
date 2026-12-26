// File presenter_thread.go — модель окна принадлежит UI-потоку.
//
// Модель правят и читают только в нём. Фоновая работа (разбор узлов, сборка
// конфига, запись на диск) снимает вход через InUI, считает по снимку и через
// InUI же применяет результат.
package presentation

import (
	"errors"
	"time"

	"singbox-launcher/core"
	corestate "singbox-launcher/core/state"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// InUI выполняет fn в UI-потоке и ждёт её конца. Звать только из фоновой
// горутины: из UI-потока это взаимная блокировка. Окна нет (сборка конфига
// машины без Конфигуратора) — модель целиком у вызывающего, fn идёт на месте.
func (p *WizardPresenter) InUI(fn func()) {
	if p.guiState == nil || p.guiState.Window == nil {
		fn()
		return
	}
	done := make(chan struct{})
	p.UpdateUI(func() {
		defer close(done)
		fn()
	})
	<-done
}

// machineBuilder — сборщик конфига машины по записанному состоянию save: свой
// презентер без окна над моделью, снятой вместе с ним. Источники — из файла:
// Save мог принести в него узлы, которых в окне не было. Правки, сделанные в
// окне позже, в сборку не попадают; в окно из неё возвращаются только
// выключения узлов, отвергнутых ядром.
func (p *WizardPresenter) machineBuilder(save *pendingSave) *WizardPresenter {
	m := save.machine
	if sources, changed := corestate.MergeSaved(m.Sources, save.sent, save.state.Sources); changed {
		m.Sources = sources
		m.PreviewNeedsParse = true
		m.BumpRevision()
	}
	m.AutoParseInProgress = false // разбор окна идёт по модели окна
	b := NewWizardPresenter(m, &GUIState{}, p.templateLoader)
	b.draftOwner = p
	b.builtFrom = save.written
	return b
}

// parseAttempts — сколько раз подряд начинать разбор заново, если модель
// правят быстрее, чем он идёт.
const parseAttempts = 5

// parseNodes — разбор узлов модели; из фоновой горутины. Модель сменилась по
// ходу — разбирает заново: выброшенный результат иначе ждал бы смены вкладки.
func (p *WizardPresenter) parseNodes(ac *core.AppController) error {
	return p.parseNodesWith(&wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService})
}

// Попытки кончились — ErrParseOutdated: узлов нет, PreviewNeedsParse стоит.
func (p *WizardPresenter) parseNodesWith(cs wizardbusiness.ConfigService) error {
	for i := 1; ; i++ {
		err := wizardbusiness.ParseAndPreviewOn(p, cs, p.InUI)
		if i == parseAttempts || !errors.Is(err, wizardbusiness.ErrParseOutdated) {
			return err
		}
		p.InUI(func() { p.model.AutoParseInProgress = true })
	}
}

// quietParseDelay — пауза в правках, после которой выброшенный разбор идёт снова.
const quietParseDelay = time.Second

// parseWhenQuiet зовёт start, когда модель не меняется целую паузу delay.
// Только UI-поток.
func (p *WizardPresenter) parseWhenQuiet(delay time.Duration, start func()) {
	p.quietParse++
	turn, rev := p.quietParse, p.model.Revision
	time.AfterFunc(delay, func() {
		p.InUI(func() {
			switch {
			case p.quietParse != turn: // отменён или заменён новым
			case p.model.Revision != rev:
				p.parseWhenQuiet(delay, start)
			default:
				start()
			}
		})
	})
}

func (p *WizardPresenter) stopQuietParse() { p.quietParse++ }

// Edits — счётчик правок окна; из фоновой горутины.
func (p *WizardPresenter) Edits() (n uint64) {
	p.InUI(func() { n = p.edits })
	return n
}

// buildSnapshot — снимок модели для сборки конфига; из фоновой горутины.
func (p *WizardPresenter) buildSnapshot() *wizardmodels.WizardModel {
	var snap *wizardmodels.WizardModel
	p.InUI(func() { snap = wizardbusiness.SnapshotForBuild(p.model) })
	return snap
}

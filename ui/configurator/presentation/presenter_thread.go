// File presenter_thread.go — модель окна принадлежит UI-потоку.
//
// Модель правят и читают только в нём. Фоновая работа (разбор узлов, сборка
// конфига, запись на диск) снимает вход через InUI, считает по снимку и через
// InUI же применяет результат.
package presentation

import (
	"singbox-launcher/core"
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

// machineBuilder — сборщик конфига машины по снимку окна; из фоновой горутины.
//
// Свой презентер без окна над копией модели: разбор и сборка идут по тому, что
// сохранили, и правка в окне посреди сборки их не сбивает. В окно возвращаются
// только выключения узлов, отвергнутых ядром. Окна нет — собирает он сам.
func (p *WizardPresenter) machineBuilder() *WizardPresenter {
	if p.guiState == nil || p.guiState.Window == nil {
		return p
	}
	b := NewWizardPresenter(p.buildSnapshot(), &GUIState{}, p.templateLoader)
	b.model.AutoParseInProgress = false // разбор окна идёт по модели окна
	b.draftOwner = p
	return b
}

// parseNodes — разбор узлов модели; из фоновой горутины.
func (p *WizardPresenter) parseNodes(ac *core.AppController) error {
	return wizardbusiness.ParseAndPreviewOn(p,
		&wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService}, p.InUI)
}

// buildSnapshot — снимок модели для сборки конфига; из фоновой горутины.
func (p *WizardPresenter) buildSnapshot() *wizardmodels.WizardModel {
	var snap *wizardmodels.WizardModel
	p.InUI(func() { snap = wizardbusiness.SnapshotForBuild(p.model) })
	return snap
}

// Package presentation содержит слой представления визарда конфигурации.
//
// Файл presenter_methods.go содержит методы управления UI и инициализации:
//   - SetSaveState - управление состоянием кнопки Save и прогресс-бара сохранения
//   - RefreshOutboundOptions - обновление опций outbound для всех правил маршрутизации
//   - InitializeTemplateState - инициализация состояния шаблона (секции, правила, outbounds)
//
// Эти методы инкапсулируют логику управления виджетами и синхронизации с моделью.
// Методы управления UI и инициализации, отдельные от асинхронных операций.
// Содержат вспомогательные методы, используемые в разных частях презентера.
//
// Используется в:
//   - wizard.go - InitializeTemplateState вызывается при инициализации визарда
//   - tabs/rules_tab.go - RefreshOutboundOptions вызывается при обновлении правил
//   - presenter_save.go - SetSaveState вызывается для управления прогресс-баром сохранения
package presentation

import (
	"time"

	"singbox-launcher/internal/debuglog"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// SetSaveState управляет состоянием кнопки Save и прогресс-бара.
func (p *WizardPresenter) SetSaveState(buttonText string, progress float64) {
	p.UpdateUI(func() {
		progressVisible := false
		if progress < 0 {
			if p.guiState.SaveProgress != nil {
				p.guiState.SaveProgress.Hide()
				p.guiState.SaveProgress.SetValue(0)
			}
			p.guiState.SaveInProgress = false
		} else {
			if p.guiState.SaveProgress != nil {
				p.guiState.SaveProgress.SetValue(progress)
				p.guiState.SaveProgress.Show()
			}
			progressVisible = true
			p.guiState.SaveInProgress = true
		}

		buttonVisible := false
		if progressVisible {
			if p.guiState.SaveButton != nil {
				p.guiState.SaveButton.Hide()
				p.guiState.SaveButton.Disable()
			}
		} else if buttonText == "" {
			if p.guiState.SaveButton != nil {
				p.guiState.SaveButton.Hide()
				p.guiState.SaveButton.Disable()
			}
		} else {
			if p.guiState.SaveButton != nil {
				p.guiState.SaveButton.SetText(buttonText)
				p.guiState.SaveButton.Show()
				p.guiState.SaveButton.Enable()
			}
			buttonVisible = true
		}

		if p.guiState.SavePlaceholder != nil {
			if buttonVisible || progressVisible {
				p.guiState.SavePlaceholder.Show()
			} else {
				p.guiState.SavePlaceholder.Hide()
			}
		}
	})
}

// CancelSaveOperation отменяет текущую операцию сохранения.
// Устанавливает SaveInProgress в false, что позволяет горутине сохранения завершиться.
func (p *WizardPresenter) CancelSaveOperation() {
	p.UpdateUI(func() {
		p.guiState.SaveInProgress = false
	})
}

const outboundOptionsRefreshDebounce = 300 * time.Millisecond

func (p *WizardPresenter) cancelOutboundOptionsDebounce() {
	p.outboundOptionsDebounceMu.Lock()
	defer p.outboundOptionsDebounceMu.Unlock()
	if p.outboundOptionsDebounceTimer != nil {
		p.outboundOptionsDebounceTimer.Stop()
		p.outboundOptionsDebounceTimer = nil
	}
}

// CancelDebouncedOutboundRefresh отменяет отложенное обновление outbound-селектов (например при закрытии визарда).
// С ним — и отложенный разбор узлов.
func (p *WizardPresenter) CancelDebouncedOutboundRefresh() {
	p.stopQuietParse()
	p.cancelOutboundOptionsDebounce()
}

// ScheduleRefreshOutboundOptionsDebounced планирует RefreshOutboundOptions после паузы ввода.
// При наборе ParserConfig или tag prefix на каждый символ иначе вызываются json.Unmarshal (в GetAvailableOutbounds) и обход всех RuleOutboundSelect — сильно тормозит UI.
//
// Контракт вызовов RefreshOutboundOptions (немедленно):
//   - смена вкладки на Rules (wizard.go), завершение ParseAndPreview, Save после парсинга, LoadState;
//   - Apply конфигуратора, Del источника, правки prefix (после debounce — через таймер);
//   - presenter_sync после успешного применения ParserConfig из Entry.
//
// Debounce только для потокового ввода в multi-line JSON и prefix Entry (source_tab).
func (p *WizardPresenter) ScheduleRefreshOutboundOptionsDebounced() {
	p.outboundOptionsDebounceMu.Lock()
	if p.outboundOptionsDebounceTimer != nil {
		p.outboundOptionsDebounceTimer.Stop()
	}
	p.outboundOptionsDebounceTimer = time.AfterFunc(outboundOptionsRefreshDebounce, func() {
		p.outboundOptionsDebounceMu.Lock()
		p.outboundOptionsDebounceTimer = nil
		p.outboundOptionsDebounceMu.Unlock()
		p.UpdateUI(p.RefreshOutboundOptions)
	})
	p.outboundOptionsDebounceMu.Unlock()
}

// RefreshOutboundOptions обновляет опции outbound для всех правил. Только
// UI-поток: доводит route.final в модели.
func (p *WizardPresenter) RefreshOutboundOptions() {
	p.cancelOutboundOptionsDebounce()

	options := wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetAvailableOutbounds(p.model))
	// Цели правил шире списка route.final: корневые узлы (SPEC 205).
	ruleOptions := wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetRuleTargetOptions(p.model))
	ruleChoices := wizardbusiness.RuleTargetChoices(p.model)
	optionsMap := make(map[string]bool, len(ruleOptions))
	for _, opt := range ruleOptions {
		optionsMap[opt] = true
	}

	wizardbusiness.EnsureFinalSelected(p.model, options)

	p.UpdateUI(func() {
		// Флаг только здесь, не до UpdateUI: иначе applyWizardWidgetsFromModel() (SyncModelToGUI
		// сразу после создания табов) успевает выставить false до этого колбэка — SetSelected вызовет
		// OnChanged и ложный MarkAsChanged при закрытии визарда без правок.
		p.guiState.UpdatingOutboundOptions = true
		debuglog.DebugLog("RefreshOutboundOptions: UpdatingOutboundOptions set to true")

		for _, ruleWidget := range p.guiState.RuleOutboundSelects {
			if ruleWidget.RuleState == nil {
				continue
			}
			ruleState, ok := ruleWidget.RuleState.(*wizardmodels.RuleState)
			if !ok || !ruleState.Rule.HasOutbound {
				continue
			}
			if ruleWidget.Picker != nil {
				p.replaceLostTarget(ruleState, ruleOptions, optionsMap)
				ruleWidget.Picker.SetOptions(ruleOptions, ruleState.SelectedOutbound, ruleChoices)
				continue
			}
			if ruleWidget.Select == nil {
				continue
			}
			p.replaceLostTarget(ruleState, ruleOptions, optionsMap)
			ruleWidget.Select.Options = ruleOptions
			ruleWidget.Select.SetSelected(ruleState.SelectedOutbound)
			ruleWidget.Select.Refresh()
		}

		if p.guiState.FinalOutboundSelect != nil {
			p.guiState.FinalOutboundSelect.Options = options
			p.guiState.FinalOutboundSelect.SetSelected(p.model.SelectedFinalOutbound)
			p.guiState.FinalOutboundSelect.Refresh()
		}

		// Reset flag AFTER all SetSelected() calls to prevent callbacks from firing
		// This must be done inside UpdateUI() because UpdateUI() executes asynchronously via fyne.Do
		p.guiState.UpdatingOutboundOptions = false
		debuglog.DebugLog("RefreshOutboundOptions: UpdatingOutboundOptions reset to false")
	})
}

// replaceLostTarget ставит правилу другую цель, если его прежней больше нет
// среди options (known — они же множеством), и запоминает замену: о ней говорят
// вкладка Final и список после Save машины.
func (p *WizardPresenter) replaceLostTarget(ruleState *wizardmodels.RuleState, options []string, known map[string]bool) {
	lost := ruleState.SelectedOutbound
	if !ruleState.Rule.HasOutbound || lost != "" && known[lost] {
		return
	}
	// Выключенный корневой узел целью не предлагается, но уже выбранный
	// остаётся и показывается тегом (SPEC 205, паритет с L×Box).
	if wizardbusiness.RuleTargetTag(p.model, lost) {
		return
	}
	candidate := ruleState.Rule.DefaultOutbound
	if candidate == "" || !known[candidate] {
		candidate = options[0]
	}
	ruleState.SelectedOutbound = candidate
	if lost != "" {
		debuglog.WarnLog("rule %q targeted %q — no such target, now %q", ruleState.Rule.Label, lost, candidate)
		p.model.NoteRuleTargetReset(ruleState, lost, candidate)
	}
}

// InitializeTemplateState — выставляет дефолтные outbound'ы для CustomRules
// и final-outbound. SPEC 053 убрал template.selectable_rules[] (clone-from-library
// механизм); rules теперь только через state.rules[] (preset/inline/srs), а на
// чистом старте CustomRules пуст — пользователь сам добавляет через +Add Rule.
func (p *WizardPresenter) InitializeTemplateState() {
	if p.model.TemplateData == nil {
		return
	}
	p.model.SelectableRuleStates = nil
	p.model.RulesLibraryMerged = true
	options := wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetAvailableOutbounds(p.model))
	ruleOptions := wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetRuleTargetOptions(p.model))
	for _, ruleState := range p.model.CustomRules {
		wizardmodels.EnsureDefaultOutbound(ruleState, ruleOptions)
	}
	wizardbusiness.EnsureFinalSelected(p.model, options)
	wizardbusiness.MaterializeSecretsIfNeeded(p.model)
}

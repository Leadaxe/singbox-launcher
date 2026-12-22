// Package presentation содержит слой представления визарда конфигурации.
//
// Файл presenter_async.go содержит методы для асинхронных операций презентера:
//   - TriggerParseForPreview - запускает парсинг конфигурации для preview в отдельной горутине
//   - UpdateTemplatePreviewAsync - обновляет preview шаблона асинхронно в отдельной горутине
//
// Эти методы координируют вызовы бизнес-логики (parser.go, create_config.go) и обновление GUI
// через UIUpdater, обеспечивая безопасное обновление GUI из других горутин через SafeFyneDo.
//
// Асинхронные операции имеют отдельную ответственность от синхронных методов.
// Содержат сложную логику управления состоянием прогресса и блокировками.
// Ошибки парсинга в TriggerParseForPreview пишутся в лог; UpdateTemplatePreviewAsync может отразить ошибку в тексте preview.
//
// Используется в:
//   - wizard.go — TriggerParseForPreview при смене вкладок; UpdateTemplatePreviewAsync при необходимости обновить preview
//   - tabs/source_tab.go — UpdateTemplatePreviewAsync после успешного парсинга
//
// Сохранение конфига ждёт/запускает парсинг через presenter_save.ensureOutboundsParsed, не через TriggerParseForPreview.
package presentation

import (
	"errors"

	"singbox-launcher/core"
	"singbox-launcher/internal/debuglog"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// TriggerParseForPreview запускает парсинг конфигурации для preview.
func (p *WizardPresenter) TriggerParseForPreview() {
	if p.model.AutoParseInProgress {
		return
	}
	if !p.model.PreviewNeedsParse && len(p.model.GeneratedOutbounds) > 0 {
		return
	}
	// SPEC 104: прежнее условие требовало ещё и редактор ParserConfig JSON;
	// после его удаления с вкладки Направлений оно молча отключило бы
	// превью целиком.
	if p.guiState.SourceURLEntry == nil {
		return
	}
	p.MergeGUIToModel()
	// Гейт «нечего собирать» — по canonical-модели (SPEC 117 C6); SourceURLs
	// не участвует (источники живут в model.Sources).
	if len(p.model.Sources) == 0 {
		return
	}

	p.model.AutoParseInProgress = true
	// Save остаётся доступной; при нажатии Save ensureOutboundsParsed ждёт окончания AutoParseInProgress.

	go func() {
		// Флаг снимает сам разбор, на любом исходе.
		err := p.parseNodes(core.GetController())
		if errors.Is(err, wizardbusiness.ErrParseOutdated) {
			// Модель правят быстрее разбора: ждём паузы, иначе цели правил
			// остались бы без узлов до смены вкладки.
			p.UpdateUI(func() { p.parseWhenQuiet(quietParseDelay, p.TriggerParseForPreview) })
			return
		}
		if err != nil {
			debuglog.ErrorLog("TriggerParseForPreview: ParseAndPreview failed: %v", err)
			return
		}
		// Ради этого вызов и остаётся после удаления вкладки Preview:
		// разбор подписок обновляет список outbound'ов, на который
		// опираются Rules и Направления.
		p.UpdateUI(func() {
			p.RefreshOutboundOptions()
			// LxBox §578: строки пресетов с обходом узлов и их DNS-серверы строятся по
			// узлам последней эмиссии — после разбора их надо перерисовать.
			if p.templateHasForEachPreset() {
				p.RefreshRulesTabAfterLoadState()
				p.RefreshDNSListAndSelects()
			}
		})
	}()
}

// templateHasForEachPreset — в шаблоне есть пресет с обходом узлов:
// `for_each_node` или `for_each_node_do` (LxBox §578, SPEC 166).
func (p *WizardPresenter) templateHasForEachPreset() bool {
	if p.model == nil || p.model.TemplateData == nil {
		return false
	}
	for i := range p.model.TemplateData.Presets {
		if p.model.TemplateData.Presets[i].IsNodeLoop() {
			return true
		}
	}
	return false
}

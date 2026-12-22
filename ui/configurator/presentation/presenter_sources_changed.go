package presentation

import (
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// SourcesChange — чем одна правка источников отличается от другой.
type SourcesChange struct {
	// LaterOptions — выпадашки целей обновить с паузой, а не сразу: правка
	// идёт сериями (Save окна источника).
	LaterOptions bool
	// DNS — перерисовать список DNS-серверов и их выборы: правка переписала
	// ссылки, которые там видны.
	DNS bool
}

// SourcesChanged — единственная цепочка обновлений после правки источников или
// Направлений модели: «не сохранено», ревизия, разбор и пул узлов заново,
// счётчики, списки, цели правил. Новая правка источников зовёт её, а не
// собирает свою копию: копии расходились, и цели на Rules оставались старыми.
// Только UI-поток.
func (p *WizardPresenter) SourcesChanged(c SourcesChange) {
	m := p.model
	if m == nil {
		return
	}
	// Явно: обновления ниже не трогают виджеты, чей OnChanged отмечает правку.
	p.MarkAsChanged()
	m.BumpRevision()
	m.PreviewNeedsParse = true
	wizardbusiness.InvalidateNodePool(m) // снимает и счётчики
	// Пользователь смотрит на список — числа узлов нужны сразу, а не при
	// следующем заходе на вкладку.
	wizardbusiness.EnsureSourceNodeCounts(m)
	p.RefreshOutboundsConfiguratorList()
	if c.LaterOptions {
		p.ScheduleRefreshOutboundOptionsDebounced()
	} else {
		p.RefreshOutboundOptions()
	}
	if c.DNS {
		p.RefreshDNSListAndSelects()
	}
	if p.guiState != nil && p.guiState.RefreshSourcesList != nil {
		p.guiState.RefreshSourcesList()
	}
}

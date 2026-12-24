//go:build cgo

// Package business содержит бизнес-логику визарда конфигурации.
//
// Файл config_service.go содержит адаптер ConfigServiceAdapter для генерации outbounds:
//   - ConfigServiceAdapter - адаптер, который адаптирует core.ConfigService для использования в бизнес-логике
//
// ConfigService интерфейс определен в interfaces.go для использования в тестах без зависимости от core.
//
// Определение интерфейсов и адаптеров - это отдельная ответственность.
// Используется паттерн Adapter для инверсии зависимостей (Dependency Inversion Principle).
// Упрощает тестирование бизнес-логики путем подмены реализации ConfigService.
//
// Используется в:
//   - business/parser.go - GenerateOutboundsFromParserConfig вызывается для генерации outbounds
//   - presentation/presenter.go - ConfigServiceAdapter создается в презентере и передается в бизнес-логику
package business

import (
	"singbox-launcher/core"
	"singbox-launcher/core/config"
	corestate "singbox-launcher/core/state"
)

// ConfigServiceAdapter адаптирует core.ConfigService для использования в бизнес-логике.
type ConfigServiceAdapter struct {
	CoreConfigService *core.ConfigService
	// Target / MachineID — чей Конфигуратор держит адаптер (SPEC 165):
	// результат Refresh закрепляется в файле состояния этой цели. Пусто —
	// Local.
	Target    string
	MachineID string
}

// GenerateOutboundsFromParserConfig вызывает соответствующий метод core.ConfigService.
func (a *ConfigServiceAdapter) GenerateOutboundsFromParserConfig(parserConfig *config.ParserConfig, tagCounts map[string]int, progressCallback func(float64, string), opts config.DirectionBuildOptions) (*config.OutboundGenerationResult, error) {
	return config.GenerateOutboundsFromParserConfig(parserConfig, tagCounts, progressCallback, opts)
}

// RefreshSingleSubscription — proxy в core.ConfigService. SPEC 052 phase 7.
func (a *ConfigServiceAdapter) RefreshSingleSubscription(sourceID string) (*corestate.Source, error) {
	return a.CoreConfigService.RefreshSingleSubscription(sourceID)
}

// RefreshSourceInPlace — proxy в core.ConfigService. Cold-start path для
// UI Refresh button'а; не требует state.json на диске.
func (a *ConfigServiceAdapter) RefreshSourceInPlace(src *corestate.Source) (bool, error) {
	return a.CoreConfigService.RefreshSourceInPlaceFor(src, a.Target, a.MachineID)
}

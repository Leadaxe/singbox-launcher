// File directions_tab.go — вкладка Directions.
package tabs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/ui/configurator/outbounds_configurator"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// CreateDirectionsTab — вкладка «Направления» (SPEC 104).
//
// Направление — именованная точка выбора, на которую ссылаются правила.
// Прежний редактор ParserConfig JSON отсюда убран: подписки правятся на
// вкладке Sources, интервал обновления — в defaults, а сырой JSON остался
// там, где он и нужен, — внутри окна одного направления.
func CreateDirectionsTab(presenter *wizardpresentation.WizardPresenter) fyne.CanvasObject {
	guiState := presenter.GUIState()

	onConfiguratorApply := func() {
		// SPEC 117: конфигуратор мутирует canonical (model.GlobalOutbounds)
		// напрямую — здесь только производные правки.
		presenter.SourcesChanged(wizardpresentation.SourcesChange{})
	}

	configuratorContent, refreshOutboundsConfigurator := outbounds_configurator.NewConfiguratorContent(guiState.Window, presenter, onConfiguratorApply)
	guiState.RefreshOutboundsConfiguratorList = refreshOutboundsConfigurator

	// Ведущий разделитель убран — см. topBlock выше: строку под вкладками
	// рисует сам AppTabs. Замыкающий оставлен: он отбивает список от низа
	// окна.
	content := container.NewVBox(
		configuratorContent,
		widget.NewSeparator(),
	)

	scrollContainer := container.NewScroll(content)
	// Нижняя граница, а не высота: скролл — корень вкладки, и AppTabs отдаёт
	// ему всю площадь. Прежний минимум «62 % высоты окна на момент создания»
	// становился минимумом всего Мастера (AppTabs считает его по всем
	// вкладкам), и окно нельзя было сжать ниже размера, с которым открылось.
	scrollContainer.SetMinSize(fyne.NewSize(0, wizardTabScrollMinHeight))

	return scrollContainer
}

// File source_mutation.go — обновление одного источника кнопкой строки: запись в
// модель и пересчёт списков.
package tabs

import (
	"fyne.io/fyne/v2"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// refreshOneSourceFromUI — SPEC 052 phase 7: per-source Refresh button click handler.
//
// Использует RefreshSourceInPlace (in-memory path) вместо
// RefreshSingleSubscription (state.json path), чтобы Refresh работал на cold
// start — когда state.json ещё нет, потому что пользователь не нажимал Save.
// Каноничный Source хранится в model; refresh fetch'ит, пишет .raw на диск,
// и обновляет Meta в нашей snapshot-копии. На UI thread snapshot ассайнится
// обратно в model. State.json не трогается — он запишется при следующем Save
// пользователем (теперь уже со свежей Meta).
//
// Race protection: snapshot источника берётся на UI thread (включая deep-copy
// Meta), goroutine мутирует свою копию, на UI thread snapshot переезжает в
// model. Параллельный Add нового source не разваливается — slice может
// reallocate'нуться, мы по ID находим место заново.
func refreshOneSourceFromUI(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	sourceID string,
) {
	// UI thread: snapshot Source из model. Deep-copy Meta — иначе goroutine
	// мутирует общий объект (refreshOneSubscriptionSource на failure-path
	// дёргает src.Meta.X = ... через pointer).
	m := presenter.Model()
	var snapshot corestate.Source
	found := false
	for i := range m.Sources {
		if m.Sources[i].ID == sourceID {
			// Полная копия: горутина правит снимок, а UI-поток в это же время
			// рисует список по модели.
			snapshot = m.Sources[i].Clone()
			found = true
			break
		}
	}
	if !found {
		return
	}
	// SPEC 118 W6 (хвост ревью W3): ревизия модели на момент снятия снимка.
	// Пока горутина качает, пользователь вправе править ту же запись —
	// запись снимка целиком откатила бы его правки (см. ApplyFetchSnapshot).
	revAtStart := m.Revision

	configService := presenter.ConfigServiceAdapter()
	go func() {
		_, err := configService.RefreshSourceInPlace(&snapshot)
		presenter.UpdateUI(func() {
			if err != nil {
				if guiState != nil && guiState.Window != nil && fyne.CurrentApp() != nil {
					dialogs.ShowAutoHideInfo(fyne.CurrentApp(), guiState.Window,
						locale.T("Refresh"),
						locale.Tf("Refresh failed: %s", err.Error()))
				}
				return
			}
			// Snapshot обратно в model. Slice мог reallocate'нуться (Add /
			// Del между snapshot-таймом и сейчас) — поиск по ID; а если
			// модель успели ПРАВИТЬ, заносятся только поля результата
			// fetch'а, а не снимок целиком (SPEC 118 W6, хвост ревью W3).
			m := presenter.Model()
			if !wizardbusiness.ApplyFetchSnapshot(m, &snapshot, revAtStart) {
				return
			}
			// Обновление меняет СОСТАВ узлов — кэш превью и счётчики на
			// строках обязаны пересчитаться, иначе кандидаты позиций
			// цепочки и «50 nodes» живут телом до обновления.
			//
			// Модель разошлась с файлом: Save обязан светиться.
			presenter.SourcesChanged(wizardpresentation.SourcesChange{})
			if guiState != nil && guiState.Window != nil && fyne.CurrentApp() != nil {
				dialogs.ShowAutoHideInfo(fyne.CurrentApp(), guiState.Window,
					locale.T("Refresh"),
					locale.T("Refreshed successfully"))
			}
		})
	}()
}

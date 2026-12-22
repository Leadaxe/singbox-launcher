package presentation

import (
	"reflect"

	corestate "singbox-launcher/core/state"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// windowOrigin — из какого файла собрана модель окна. По нему Save отличает
// правку пользователя от записи, прошедшей мимо окна (corestate.SaveOver).
type windowOrigin struct {
	// onDisk — состояние, последним прочитанное из state.json цели или
	// записанное в него.
	onDisk *wizardmodels.WizardStateFile
	// savedSources — источники этого файла, какими их увидело окно. nil —
	// модель собрана не из него, и Save пишет её как есть.
	savedSources corestate.SourcesBase
}

// KeepWindowSources — файл заменили целиком (другое сохранённое состояние,
// копия с другой машины), а пользователь выбрал «Keep mine»: ближайший Save
// пишет окно как есть, ничего не перенося из чужих записей.
func (p *WizardPresenter) KeepWindowSources() { p.savedSources = nil }

// adoptSavedSources приводит модель к записанному: Save мог принести из файла
// новые узлы подписок и вердикты ядра. rev — ревизия модели до записи.
func (p *WizardPresenter) adoptSavedSources(saved []wizardmodels.Source, rev uint64) {
	p.savedSources = corestate.NewSourcesBase(saved)
	changed := false
	for i := range saved {
		for j := range p.model.Sources {
			if saved[i].ID != "" && p.model.Sources[j].ID == saved[i].ID && !reflect.DeepEqual(p.model.Sources[j], saved[i]) {
				wizardbusiness.ApplyFetchSnapshot(p.model, &saved[i], rev)
				changed = true
				break
			}
		}
	}
	if !changed {
		return
	}
	p.model.BumpRevision()
	wizardbusiness.InvalidateNodePool(p.model)
	wizardbusiness.InvalidateSourceNodeCounts(p.model)
	p.UpdateUI(func() {
		if p.guiState != nil && p.guiState.RefreshSourcesList != nil {
			p.guiState.RefreshSourcesList()
		}
	})
}

package presentation

import (
	"fmt"
	"reflect"

	"singbox-launcher/core"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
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

// pendingSave — состояние, собранное из модели и ещё не записанное. Собирает и
// заканчивает его UI-поток, запись — в любом.
type pendingSave struct {
	state *wizardmodels.WizardStateFile
	base  corestate.SourcesBase
	store *wizardbusiness.StateStore
	path  string // только для журнала и сообщения
	rev   uint64
	edits uint64
	// sent — источники окна; state.Sources после записи — то, что в файле.
	sent []wizardmodels.Source
}

// prepareSave собирает состояние из модели. Только UI-поток.
func (p *WizardPresenter) prepareSave() *pendingSave {
	state := p.CreateStateFromModel("", "")
	store := p.GetStateStore()
	// Точку отсчёта ставит finishSave: запись идёт и из фона.
	store.OnCurrentState(nil)
	return &pendingSave{
		state: state,
		base:  p.savedSources,
		store: store,
		// Путь честный, по цели и машине: лог с локальным путём при записи в
		// папку удалённой машины врал при разборе инцидентов.
		path:  platform.GetWizardStatePathFor(core.GetController().FileService.Layout.Data, p.ConfigTarget(), p.ConfigMachineID()),
		rev:   p.model.Revision,
		edits: p.edits,
		sent:  state.Sources,
	}
}

// write пишет состояние поверх файла (corestate.SaveOver: слияние с тем, что
// появилось на диске, — под блокировкой файла). Модель не трогает.
func (s *pendingSave) write() error {
	debuglog.InfoLog("Save: writing state.json to %s", s.path)
	if err := s.store.SaveCurrentStateOver(s.state, s.base); err != nil {
		debuglog.ErrorLog("Save: failed to save state.json: %v", err)
		return fmt.Errorf("failed to save current state: %w", err)
	}
	debuglog.InfoLog("Save: state.json saved to %s", s.path)
	return nil
}

// finishSave возвращает записанное в модель. Только UI-поток. Правка,
// сделанная во время записи, в файл не попала — окно остаётся изменённым.
func (p *WizardPresenter) finishSave(s *pendingSave) {
	p.onDisk = s.state
	p.adoptSavedSources(s)
	if p.edits == s.edits {
		p.MarkAsSaved()
	}
}

// adoptSavedSources приводит модель к записанному: Save мог принести из файла
// новые узлы подписок и вердикты ядра.
func (p *WizardPresenter) adoptSavedSources(s *pendingSave) {
	saved := s.state.Sources
	p.savedSources = corestate.NewSourcesBase(saved)
	changed := false
	for i := range saved {
		// Слияние меняет записи на месте: порядок и состав те же, что у sent.
		if !reflect.DeepEqual(saved[i], s.sent[i]) && wizardbusiness.ApplyFetchSnapshot(p.model, &saved[i], s.rev) {
			changed = true
		}
	}
	if !changed {
		return
	}
	p.model.BumpRevision()
	p.model.PreviewNeedsParse = true
	wizardbusiness.InvalidateNodePool(p.model)
	wizardbusiness.InvalidateSourceNodeCounts(p.model)
	p.UpdateUI(func() {
		if p.guiState != nil && p.guiState.RefreshSourcesList != nil {
			p.guiState.RefreshSourcesList()
		}
	})
}

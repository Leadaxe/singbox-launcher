// File draft_disabler.go — адаптер выключателя страховки поверх ЧЕРНОВИКА
// Конфигуратора (SPEC 132 волна 6, хвост 1.1).
//
// Save кладёт в state поверхностную копию слайса источников
// (presenter_state.go). Выключение в сохранённом состоянии затрётся;
// поэтому цикл на Final и remote-Save пишет в model.Sources.
// Commit — no-op: черновик закрепит Save.
package presentation

import (
	"singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Цикл идёт в фоне, черновик принадлежит UI-потоку: onModel — вход в него.
type draftDisabler struct {
	model   *wizardmodels.WizardModel
	onModel func(func())
}

func newDraftDisabler(m *wizardmodels.WizardModel, onModel func(func())) *draftDisabler {
	return &draftDisabler{model: m, onModel: onModel}
}

func (d *draftDisabler) Disable(link state.NodeLink, reason string) (done bool) {
	if d == nil || d.model == nil {
		return false
	}
	d.onModel(func() {
		if _, node := state.FindNodeByLink(d.model.Sources, link); node != nil {
			done = node.SetCoreRejected(reason)
		}
	})
	return done
}

func (d *draftDisabler) Commit() error { return nil }

func (d *draftDisabler) Label(link state.NodeLink) (label string) {
	if d == nil || d.model == nil {
		return ""
	}
	d.onModel(func() {
		src, _ := state.FindNodeByLink(d.model.Sources, link)
		label = state.SourceLabel(src)
	})
	return label
}

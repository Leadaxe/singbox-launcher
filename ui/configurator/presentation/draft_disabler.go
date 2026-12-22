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
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Цикл идёт в фоне, черновик принадлежит UI-потоку: onModel — вход в него.
type draftDisabler struct {
	model   *wizardmodels.WizardModel
	onModel func(func())
	// owner — окно, чей снимок проверяют: выключение повторяется в нём.
	owner *WizardPresenter
}

func (p *WizardPresenter) draftDisabler() *draftDisabler {
	return &draftDisabler{model: p.model, onModel: p.InUI, owner: p.draftOwner}
}

func (d *draftDisabler) Disable(link state.NodeLink, reason string) (done bool) {
	if d == nil || d.model == nil {
		return false
	}
	var body []byte
	d.onModel(func() {
		if _, node := state.FindNodeByLink(d.model.Sources, link); node != nil {
			done = node.SetCoreRejected(reason)
			body = node.Body
		}
	})
	if done && d.owner != nil {
		d.owner.InUI(func() { d.owner.adoptCoreRejection(link, body, reason) })
	}
	return done
}

// adoptCoreRejection — вердикт ядра о теле body для узла окна. Только UI-поток.
// Тело узла с тех пор сменили — вердикт не о нём.
func (p *WizardPresenter) adoptCoreRejection(link state.NodeLink, body []byte, reason string) {
	_, node := state.FindNodeByLink(p.model.Sources, link)
	if node == nil || !state.BodiesEquivalent(node.Body, body) || !node.SetCoreRejected(reason) {
		return
	}
	p.model.BumpRevision()
	p.model.PreviewNeedsParse = true
	wizardbusiness.InvalidateNodePool(p.model)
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

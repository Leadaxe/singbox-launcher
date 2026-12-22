// File draft_disabler.go — адаптер выключателя страховки поверх ЧЕРНОВИКА
// Конфигуратора (SPEC 132 волна 6, хвост 1.1).
//
// Цикл на Final пишет только в черновик: закрепит его Save. Сборка конфига
// машины идёт уже после Save, поэтому её выключения Commit пишет и в state.json
// машины — иначе закрытое окно унесло бы вердикт с собой.
package presentation

import (
	"singbox-launcher/core"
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
	// statePath — state.json, куда Commit пишет выключения; пусто — никуда.
	statePath string
	rejected  []core.CoreRejection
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
	if !done {
		return false
	}
	d.rejected = append(d.rejected, core.CoreRejection{Link: link, Reason: reason, Body: body})
	if d.owner != nil {
		d.owner.InUI(func() { d.owner.adoptCoreRejection(link, body, reason) })
	}
	return true
}

// adoptCoreRejection — вердикт ядра о теле body для узла окна. Только UI-поток.
// Тело узла с тех пор сменили — вердикт не о нём.
func (p *WizardPresenter) adoptCoreRejection(link state.NodeLink, body []byte, reason string) {
	p.savedSources.SetCoreRejected(link, body, reason)
	_, node := state.FindNodeByLink(p.model.Sources, link)
	if node == nil || !state.BodiesEquivalent(node.Body, body) || !node.SetCoreRejected(reason) {
		return
	}
	p.model.BumpRevision()
	p.model.PreviewNeedsParse = true
	wizardbusiness.InvalidateNodePool(p.model)
}

func (d *draftDisabler) Commit() error {
	if d == nil || d.statePath == "" {
		return nil
	}
	return core.SaveCoreRejections(d.statePath, d.rejected)
}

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

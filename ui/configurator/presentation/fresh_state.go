package presentation

import (
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// FreshState — настройки, которые записал бы Конфигуратор цели без единого
// сохранённого: Направления, правила и DNS шаблона, без серверов. Для Debug API;
// окна нет, empty — пустой профиль, помеченный своей целью.
func FreshState(td *wizardtemplate.TemplateData, dataDir paths.DataDir, machineID string, empty *corestate.State) (*corestate.State, error) {
	model := wizardmodels.NewWizardModel()
	model.TemplateData = td
	model.DataDir = dataDir
	model.MachineID = machineID
	model.Target = wizardtemplate.TargetSpec{
		Target: empty.Target, GOOS: empty.TargetPlatform, GOARCH: empty.TargetArch, MachineID: machineID,
	}.Normalized()
	p := NewWizardPresenter(model, &GUIState{}, nil)
	if err := p.LoadState(empty); err != nil {
		return nil, err
	}
	p.InitializeTemplateState()
	if len(model.DNSServers) == 0 {
		wizardbusiness.ApplyWizardDNSTemplate(model)
	}
	wizardbusiness.ApplyDNSVarsFromSettingsToModel(model)
	return p.CreateStateFromModel("", ""), nil
}

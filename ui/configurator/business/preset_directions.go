// File preset_directions.go — Направления пресетов в модели окна.
package business

import (
	"encoding/json"

	"singbox-launcher/core/build"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// SyncPresetDirections приводит Направления модели к включённым пресетам:
// группы пресетов появляются и уходят, их патчи — тоже. Группа, на которую ещё
// ссылаются, не уходит, а становится собственным Направлением
// (build.SyncPresetGroups — та же функция, что у Debug API).
func SyncPresetDirections(model *wizardmodels.WizardModel) {
	if model == nil || model.TemplateData == nil {
		return
	}
	view := rootRefsView(model)
	build.SyncPresetGroups(view, model.TemplateData, model.Target)
	model.GlobalOutbounds = view.Directions
}

// rootRefsView — модель окна формой состояния, но только места, где живут
// ссылки на корневые имена (corestate.RootNameRefs). На диск не идёт.
func rootRefsView(model *wizardmodels.WizardModel) *corestate.State {
	view := &corestate.State{
		Sources:    model.Sources,
		Directions: model.GlobalOutbounds,
		Rules:      wizardmodels.EmitStateRulesInAxisOrder(model.RuleOrder, model.PresetRefs, model.CustomRules),
		Vars:       []corestate.SettingVar{{Name: "route_final", Value: model.SelectedFinalOutbound}},
	}
	for name, value := range model.SettingsVars {
		view.Vars = append(view.Vars, corestate.SettingVar{Name: name, Value: value})
	}
	for _, raw := range model.DNSServers {
		var body map[string]interface{}
		if json.Unmarshal(raw, &body) == nil {
			view.DNS.Servers = append(view.DNS.Servers, corestate.DNSServer{Body: body})
		}
	}
	for tag, vars := range model.DNSTemplateVars {
		view.DNS.Servers = append(view.DNS.Servers, corestate.DNSServer{Tag: tag, Vars: vars})
	}
	return view
}

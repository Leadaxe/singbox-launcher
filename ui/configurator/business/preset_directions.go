// File preset_directions.go — Направления пресетов в модели окна.
package business

import (
	"singbox-launcher/core/build"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// SyncPresetDirections приводит Направления модели к включённым пресетам:
// группы пресетов появляются и уходят, их патчи — тоже. Группа, на которую ещё
// ведёт правило, DNS-сервер или route.final, не уходит, а становится
// собственным Направлением (build.SyncOutboundsKeepingTargets).
func SyncPresetDirections(model *wizardmodels.WizardModel) {
	if model == nil || model.TemplateData == nil {
		return
	}
	rules := wizardmodels.EmitStateRulesInAxisOrder(model.RuleOrder, model.PresetRefs, model.CustomRules)
	build.SyncOutboundsKeepingTargets(rules, &model.GlobalOutbounds, model.TemplateData, model.Target, usedTargets(model))
}

// usedTargets — на что ведут свои правила (выключенные тоже: включат обратно),
// включённые пресеты, DNS-серверы и route.final. Выключенный пресет цель не
// держит: включённый, он вернёт свою группу сам.
func usedTargets(model *wizardmodels.WizardModel) map[string]bool {
	used := map[string]bool{model.SelectedFinalOutbound: true}
	for _, rs := range model.CustomRules {
		if rs == nil {
			continue
		}
		if !wizardmodels.IsMultiPartRule(rs) || wizardmodels.RulePartsUseOut(rs) {
			used[rs.SelectedOutbound] = true
		}
		wizardmodels.EditPartOutbounds(rs, func(target *string) bool {
			used[*target] = true
			return false
		})
	}
	for _, ref := range model.PresetRefs {
		if ref == nil || !ref.Enabled {
			continue
		}
		for _, v := range ref.Vars {
			used[v] = true
		}
	}
	look := func(name string) (string, rootRefAction) {
		used[name] = true
		return name, rootRefMiss
	}
	editDNSDetours(model, look, func(string) {})
	editDNSTemplateVarRefs(model, look, func(string) {})
	return used
}

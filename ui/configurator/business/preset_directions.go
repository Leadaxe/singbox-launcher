// File preset_directions.go — Направления пресетов в модели окна.
package business

import (
	"singbox-launcher/core/build"
	wizardtemplate "singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// SyncPresetDirections приводит Направления модели к включённым пресетам:
// группы пресетов появляются и уходят, их патчи — тоже. Группа, на которую ещё
// ссылаются (usedTargets), не уходит, а становится собственным Направлением
// (build.SyncOutboundsKeepingTargets).
func SyncPresetDirections(model *wizardmodels.WizardModel) {
	if model == nil || model.TemplateData == nil {
		return
	}
	rules := wizardmodels.EmitStateRulesInAxisOrder(model.RuleOrder, model.PresetRefs, model.CustomRules)
	build.SyncOutboundsKeepingTargets(rules, &model.GlobalOutbounds, model.TemplateData, model.Target, usedTargets(model))
}

// usedTargets — имена, на которые в модели кто-то ведёт: единый обход ссылок на
// корневые имена (editRootNameRefs), тот же, что у переименования и удаления.
// Выключенные правила и пресеты считаются тоже: включённые обратно, они ведут
// туда же. Не считается одно — ссылка пресета на группу, которую даёт он сам:
// с ним она и уходит, и возвращается.
func usedTargets(model *wizardmodels.WizardModel) map[string]bool {
	view := *model
	view.PresetRefs = make([]*wizardmodels.PresetRefState, 0, len(model.PresetRefs))
	for _, ref := range model.PresetRefs {
		if ref == nil {
			continue
		}
		cp := ref.Clone()
		for name, v := range cp.Vars {
			if presetAddsGroup(model.TemplateData, cp.Ref, v) {
				delete(cp.Vars, name)
			}
		}
		view.PresetRefs = append(view.PresetRefs, cp)
	}
	used := map[string]bool{}
	editRootNameRefs(&view, func(name string) (string, rootRefAction) {
		used[name] = true
		return name, rootRefMiss
	})
	return used
}

// presetAddsGroup — пресет id сам добавляет Направление tag.
func presetAddsGroup(td *wizardtemplate.TemplateData, id, tag string) bool {
	for i := range td.Presets {
		if td.Presets[i].ID != id {
			continue
		}
		for _, ob := range td.Presets[i].Outbounds {
			if ob.Mode != "update" && ob.Tag == tag {
				return true
			}
		}
	}
	return false
}

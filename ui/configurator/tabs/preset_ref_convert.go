// File preset_ref_convert.go (SPEC 053) — одностороннее превращение preset-ref в
// обычные правила: окно вокруг stateedit.PresetUserRules.
//
// После превращения правило теряет связь с шаблоном: обновления шаблона до него
// не доходят. Об этом предупреждает вопрос перед превращением.
package tabs

import (
	"strings"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

func presetInput(model *wizardmodels.WizardModel, tpl *wizardtemplate.Preset, vars map[string]string) stateedit.PresetInput {
	return stateedit.PresetInput{Preset: tpl, Vars: vars,
		Globals: wizardbusiness.PresetGlobalVars(model), Decls: wizardbusiness.PresetGlobalDecls(model), Target: model.Target}
}

// convertPresetRefToUserRules дописывает в model.CustomRules правила пресета pr
// со значениями переменных vars и возвращает их число. Сам пресет убирает
// вызывающий и зовёт RefreshAfterPresetToggle: группа пресета, в которую ведёт
// хоть одно правило, тогда останется собственным Направлением.
func convertPresetRefToUserRules(
	model *wizardmodels.WizardModel,
	tplPreset *wizardtemplate.Preset,
	pr *wizardmodels.PresetRefState,
	vars map[string]string,
) int {
	if model == nil || pr == nil {
		return 0
	}
	var taken []string
	for _, cr := range model.CustomRules {
		if cr != nil {
			taken = append(taken, cr.Rule.Label)
		}
	}
	rules, groups := stateedit.PresetUserRules(presetInput(model, tplPreset, vars), taken)
	if len(rules) == 0 {
		return 0
	}
	// SPEC 106: правила занимают место пресета на оси — иначе порядок
	// маршрутизации сменился бы молча. Указатель у каждого свой: общий *int
	// двигал бы все правила перетаскиванием одного.
	num := pr.Num
	if num == nil {
		num = wizardmodels.PresetRuleNum(model, tplPreset.ID)
	}
	for _, r := range rules {
		ruleSets := wizardmodels.RuleSetsFromBody(r.Body)
		cr := &wizardmodels.RuleState{
			Rule: wizardtemplate.TemplateSelectableRule{
				Label:           r.Name,
				Rule:            r.Body,
				RuleSets:        ruleSets,
				HasOutbound:     corestate.RuleOwnAction(r.Body) == "",
				DefaultOutbound: r.Target,
			},
			Enabled:          pr.Enabled,
			SelectedOutbound: r.Target,
		}
		if num != nil {
			n := *num
			cr.Num = &n
		}
		if len(ruleSets) > 0 {
			cr.SrsOptions = pr.SrsOptions.Clone()
		}
		model.CustomRules = append(model.CustomRules, cr)
	}
	// Пресет был выключен — его групп в Направлениях нет. Записи — ссылкой на
	// пресет; собственными их делает SyncPresetDirections, когда пресет ушёл.
	for _, g := range groups {
		present := false
		for i := range model.GlobalOutbounds {
			present = present || model.GlobalOutbounds[i].Tag == g.Tag
		}
		if !present {
			model.GlobalOutbounds = append(model.GlobalOutbounds, g)
		}
	}
	return len(rules)
}

// presetConvertLosses — что пресет со значениями vars даёт кроме правил
// маршрута, словами окна.
func presetConvertLosses(model *wizardmodels.WizardModel, tpl *wizardtemplate.Preset, vars map[string]string) []string {
	var lost []string
	losses := stateedit.PresetConvertLosses(presetInput(model, tpl, vars))
	if losses.DNSServers {
		lost = append(lost, locale.T("DNS servers of this preset"))
	}
	if losses.DNSRules {
		lost = append(lost, locale.T("DNS rules of this preset"))
	}
	for _, tag := range losses.Filters {
		lost = append(lost, locale.Tf("the node filter this preset adds to %s", tag))
	}
	return lost
}

// presetConvertQuestion — вопрос перед превращением.
func presetConvertQuestion(model *wizardmodels.WizardModel, tpl *wizardtemplate.Preset, vars map[string]string) string {
	text := locale.Tf("Convert '%s' to user-defined rule(s)? You will lose the link to the template — future template updates won't apply.", tpl.Label)
	if lost := presetConvertLosses(model, tpl, vars); len(lost) > 0 {
		text += "\n\n" + locale.T("Not carried over to the rules:") + "\n• " + strings.Join(lost, "\n• ")
	}
	return text
}

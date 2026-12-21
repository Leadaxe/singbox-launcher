// edit_dialog_helpers.go holds standalone helpers for the Add/Edit outbound
// dialog: template-var dropdown construction, value/label lookup, and USER-patch
// / referenced-entry body manipulation. These are pure top-level helpers split
// out of edit_dialog.go; the dialog builder itself stays in edit_dialog.go.
package outbounds_configurator

import (
	"singbox-launcher/core/config"
	"singbox-launcher/core/template"
)

// templateVarChoices строит (labels, labelToValue) для dropdown'а на основе
// template var. Семантика:
//   - labels[0] = "@varname" placeholder — позволяет выбрать «inherit from
//     Settings» (substituter резолвит в текущее значение state.vars[var]).
//   - labels[1..] = OptionTitles если есть, иначе raw values (mirror того что
//     Settings tab показывает).
//   - currentValue добавляется в конец списка если не matchится ни с placeholder
//     ни с template options — preserve юзерское custom value (например, юзер
//     раньше ввёл нестандартное "7m" — не теряем).
//   - labelToValue: label → raw value (для save mapping).
func templateVarChoices(editPresenter OutboundEditPresenter, varName, currentValue string) ([]string, map[string]string) {
	placeholder := "@" + varName
	labels := []string{placeholder}
	labelToValue := map[string]string{placeholder: placeholder}

	if editPresenter != nil {
		if m := editPresenter.Model(); m != nil && m.TemplateData != nil {
			for _, v := range m.TemplateData.Vars {
				if v.Name != varName {
					continue
				}
				for i, opt := range v.Options {
					label := opt
					if i < len(v.OptionTitles) && v.OptionTitles[i] != "" {
						label = v.OptionTitles[i]
					}
					labels = append(labels, label)
					labelToValue[label] = opt
				}
				break
			}
		}
	}

	// Preserve custom currentValue если не среди известных options/placeholder.
	if currentValue != "" {
		found := false
		for _, val := range labelToValue {
			if val == currentValue {
				found = true
				break
			}
		}
		if !found {
			labels = append(labels, currentValue)
			labelToValue[currentValue] = currentValue
		}
	}
	return labels, labelToValue
}

// filterOutUserPatch returns Updates with USER patch entry removed (preset
// patches kept). Используется в diff computation: merged_base = template body +
// active preset patches (БЕЗ USER patch — он и есть результат текущего edit).
func filterOutUserPatch(updates []config.OutboundUpdate) []config.OutboundUpdate {
	if len(updates) == 0 {
		return nil
	}
	out := make([]config.OutboundUpdate, 0, len(updates))
	for _, u := range updates {
		if u.Ref == config.RefUser {
			continue
		}
		out = append(out, u)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// stripDirectBodyForReferenced — referenced entries (ref != "") хранят thin
// shape: только tag + ref + updates. Body fields обнуляются (live из template/preset).
func stripDirectBodyForReferenced(cfg *config.Direction) {
	if cfg == nil || cfg.Ref == "" {
		return
	}
	cfg.Type = ""
	cfg.Options = nil
	cfg.Filters = nil
	cfg.AddOutbounds = nil
	cfg.PreferredDefault = nil
	cfg.Comment = ""
	// SPEC 104: см. stripReferencedBody — двойник живёт в шаблоне/пресете,
	// в state попадает только через USER-патч.
	cfg.Auto = nil
}

// directionBlockTag — тег блокирующего outbound'а из шаблона
// (`group_templates.magic_nodes.block`), SPEC 104.
//
// Имя не универсально: в шаблоне лаунчера это `block-out`, в чужом может
// быть другим. Фолбэк на `block-out` нужен для случая, когда шаблон ещё не
// загружен (первый запуск, тесты) — иначе чекбокс остался бы безымянным.
//
// Ответ даёт TemplateData.DirectionBlockTag — тот же, по которому экспорт
// бэкапа ставит `include_block`: галка формы и признак в файле не вправе
// разойтись.
func directionBlockTag(editPresenter OutboundEditPresenter) string {
	if editPresenter == nil {
		return template.DefaultDirectionBlockTag
	}
	m := editPresenter.Model()
	if m == nil {
		return template.DefaultDirectionBlockTag
	}
	return m.TemplateData.DirectionBlockTag()
}

// directionFilterDocURL — справка по отбору узлов Направления (SPEC 104).
//
// Форма принимает ТЕЛО регулярки, и без ссылки пользователю негде узнать
// синтаксис: `^`, `|`, флаги-эмодзи и то, что регистр не учитывается.
const directionFilterDocURL = "https://github.com/Leadaxe/singbox-launcher/blob/main/docs/DIRECTION_FILTERS.md"

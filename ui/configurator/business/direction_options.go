// File direction_options.go — опции Направления: только объявленные корневые
// имена (NODE_LINK.md §8, решение владельца 15.09.2026).
//
// Направление на узлы не ссылается. Узлы в него набирает фильтр, а опции
// (addOutbounds) — это имена корня без узла за ними:
//
//   - теги Направлений и их парные `-auto`;
//   - теги свёрток (replace) и их `-auto`;
//   - системные и шаблонные теги: `direct-out`, тег блокировки шаблона,
//     outbound'ы и endpoint'ы самого шаблона, теги активных пресетов.
//
// Узел в опциях протухал бы от правки tag_policy и переноса, а перепись
// ссылок узла за ним не ходит. Форма Направления другого и не предлагает;
// здесь закрыт второй вход — сырой JSON.
package business

import (
	"errors"

	"singbox-launcher/core/build"
	"singbox-launcher/core/stateedit"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Отказы сохранения опций: ключ локали — английский текст.
const (
	directionOptionNodeText    = stateedit.DirectionOptionNodeText
	directionOptionUnknownText = stateedit.DirectionOptionUnknownText
)

// rootNames — корневые имена модели; проверки по ним — те же, что у Debug API.
func rootNames(model *wizardmodels.WizardModel) stateedit.RootNames {
	if model == nil {
		return stateedit.RootNames{}
	}
	return stateedit.RootNames{
		Sources:    model.Sources,
		Directions: build.ResolveDirections(model.GlobalOutbounds, model.TemplateData, model.Target),
		Presets:    collectActivePresetOutboundTags(model),
		Template:   model.TemplateData,
	}
}

// DeclaredRootNames — объявленные корневые имена модели (состав — в шапке
// файла). Выключенные Направления входят: это временно снятое своё имя.
//
// Не зовёт GetAvailableOutbounds: тот сам фильтрует опции по этому множеству.
func DeclaredRootNames(model *wizardmodels.WizardModel) map[string]bool {
	return rootNames(model).Declared()
}

// ValidateDirectionOptions — опции, которые Направление вправе сохранить
// (stateedit.RootNames.OptionRefusal).
//
// dirTag и hasAuto — тег и автовыбор САМОЙ сохраняемой записи: сырой JSON
// может переименовать Направление или включить ему `-auto` той же правкой, и
// модель об этом ещё не знает. Первая непринятая опция возвращается ошибкой
// на языке пользователя: узел — «используйте фильтр», прочее — «не найден».
func ValidateDirectionOptions(model *wizardmodels.WizardModel, dirTag string, hasAuto bool, options []string) error {
	refusal := rootNames(model).OptionRefusal(dirTag, hasAuto, options)
	if refusal == nil {
		return nil
	}
	if model != nil {
		// Имя из собранного пула знает только окно.
		for _, n := range model.NodePool {
			if n != nil && n.Tag == refusal.Option {
				refusal.Node = true
			}
		}
	}
	return errors.New(refusal.Text(true))
}

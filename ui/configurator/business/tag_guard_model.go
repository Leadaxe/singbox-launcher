// File tag_guard_model.go — единый гард занятости тегов на стороне модели
// (SPEC 118 W4, §4.B.10; features/directions.md §8-9).
//
// Гард сборки (core/config/tag_guard.go) работает по СБОРОЧНОЙ форме и знает
// её теги. Операциям именования и сбросу осиротевших целей правил нужен тот
// же ответ, но по МОДЕЛИ визарда — и это ровно те же виды тегов:
//
//   - Направления и их твины `<tag>-auto`;
//   - replace-теги свёрнутых папок и их `-auto`-двойники (режим both);
//   - теги верхних узлов (server / chain / auto вне папок);
//   - системные теги шаблона и активных пресетов.
//
// Почему это важно: по этому списку окно заменяет на direct route.final и
// помечает цель правила пропавшей. Не знай список про replace-теги — живая цель
// `[P]select` считалась бы осиротевшей (deps-К2). Правило блока: новый вид тега
// — сначала сюда, потом в модель.
package business

import (
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// ModelTagOwners — все занятые теги модели с указанием вида владельца.
//
// Ключ — тег, значение — человекочитаемый вид (для сообщения об отказе).
func ModelTagOwners(model *wizardmodels.WizardModel) map[string]string {
	owners := make(map[string]string, 32)
	if model == nil {
		return owners
	}
	claim := func(tag, kind string) {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			return
		}
		if _, taken := owners[tag]; taken {
			return // первый владелец побеждает: ответ обязан быть детерминированным
		}
		owners[tag] = kind
	}

	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		claim(d.Tag, "Direction")
		if d.Auto != nil && d.Tag != "" {
			claim(d.AutoTag(), "Direction auto group")
		}
	}
	for _, tag := range ModelReplaceTags(model) {
		claim(tag, "folder replacement")
	}
	for _, tag := range ModelRootNodeTags(model) {
		claim(tag, "node")
	}
	for _, tag := range GetAvailableOutbounds(model) {
		claim(tag, "template system tag")
	}
	return owners
}

// ModelReplaceTags — теги замен всех свёрнутых папок модели, включая
// `-auto`-двойники режима both.
//
// Формула двойника здесь та же, что у сборки и у твинов Направлений: на её
// совпадении держится узнавание пар по тегу.
func ModelReplaceTags(model *wizardmodels.WizardModel) []string {
	if model == nil {
		return nil
	}
	var out []string
	for i := range model.Sources {
		out = append(out, replaceTagsOf(&model.Sources[i])...)
	}
	return out
}

// replaceTagsOf — теги свёртки одного источника; nil — не свёрнут.
func replaceTagsOf(s *wizardmodels.Source) []string {
	r := s.Replace
	if r == nil || strings.TrimSpace(r.Tag) == "" {
		return nil
	}
	if r.Mode == corestate.FolderReplaceBoth {
		return []string{r.Tag, r.Tag + "-auto"}
	}
	return []string{r.Tag}
}

// ModelRootNodeTags — теги ВЕРХНИХ узлов (вне папок): server, chain, auto в
// корне `sources[]`.
//
// Узлы папок сюда НЕ входят: их финальный тег — производная тег-политики
// папки, он вычисляется на сборке и целью правила не предлагается (путь
// трафика к узлу всегда лежит через выбор — features/directions.md §1).
func ModelRootNodeTags(model *wizardmodels.WizardModel) []string {
	if model == nil {
		return nil
	}
	var out []string
	for i := range model.Sources {
		s := &model.Sources[i]
		switch s.Kind {
		case corestate.SourceKindServer, corestate.SourceKindChain, corestate.SourceKindAuto:
			if tag := strings.TrimSpace(s.NodeTagOrLabel()); tag != "" {
				out = append(out, tag)
			}
		}
	}
	return out
}

// KnownRuleTargetTags — множество известных целей (§4.B.10): всё из гарда
// плюс выключенные Направления.
//
// Выключенное Направление — не «чужая цель», а временно снятая своя: замена
// route.final необратима, а ссылку на отсутствующий в конфиге тег и так чистит
// сборка.
func KnownRuleTargetTags(model *wizardmodels.WizardModel) map[string]bool {
	known := make(map[string]bool, 48)
	for tag := range ModelTagOwners(model) {
		known[tag] = true
	}
	for _, tag := range AllDirectionTags(model) {
		known[tag] = true
	}
	// Объявленные корневые имена — тот же источник, что у импорта бэкапа
	// (core/backup importRootNames) и у опций Направлений: системные теги
	// шаблона (`block-out` и outbound'ы/endpoint'ы `config`), тег блокировки.
	// Без них правило на системный тег, приехавшее импортом, первая же
	// загрузка молча переводила на direct — блокировка превращалась в прямой
	// выход.
	for tag := range DeclaredRootNames(model) {
		known[tag] = true
	}
	// Опции Направлений — как есть, включая необъявленные. Предлагать их
	// целью больше нельзя (GetAvailableOutbounds их отсеивает), но правило,
	// уже нацеленное на такую строку, при загрузке молча на direct не
	// сбрасывается: маршрут пользователя меняет он сам, а висячую цель
	// чистит сборка.
	if model != nil {
		for i := range model.GlobalOutbounds {
			for _, opt := range model.GlobalOutbounds[i].AddOutbounds {
				if opt = strings.TrimSpace(opt); opt != "" {
					known[opt] = true
				}
			}
		}
	}
	return known
}

// ReplaceTagOwner — кто, КРОМЕ свёртки самого источника sourceIndex, уже
// носит тег tag: вид владельца той же формулой, что у ModelTagOwners; ""
// — тег свободен.
//
// Нужен редактору свёртки (контракт 1.1.80): занятый тег при вводе —
// предупреждение, а не запрет. Сборка решает сама: Направление, свёртка
// выше по списку или тег шаблона — свёртка не соберётся (replace_tag_conflict),
// узел-тёзка получит суффикс.
func ReplaceTagOwner(model *wizardmodels.WizardModel, sourceIndex int, tag string) string {
	tag = strings.TrimSpace(tag)
	if model == nil || tag == "" {
		return ""
	}
	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		if strings.TrimSpace(d.Tag) == tag {
			return "Direction"
		}
		if d.Auto != nil && d.Tag != "" && d.AutoTag() == tag {
			return "Direction auto group"
		}
	}
	for i := range model.Sources {
		if i == sourceIndex {
			continue
		}
		r := model.Sources[i].Replace
		if r == nil || strings.TrimSpace(r.Tag) == "" {
			continue
		}
		if r.Tag == tag || (r.Mode == corestate.FolderReplaceBoth && r.Tag+"-auto" == tag) {
			return "folder replacement"
		}
	}
	for _, t := range ModelRootNodeTags(model) {
		if t == tag {
			return "node"
		}
	}
	for _, t := range GetAvailableOutbounds(model) {
		if t == tag {
			return "template system tag"
		}
	}
	return ""
}

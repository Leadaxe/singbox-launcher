// File direction_rename.go — переименование Направления вместе со всеми
// ссылками на его тег.
//
// У Направления ровно одно имя — тег (контракт 0.9.0), поэтому «переименовать»
// значит сменить тег. А тег это ССЫЛОЧНОЕ имя: на него смотрят правила,
// route.final, опции других Направлений, detour DNS-серверов, позиции цепочек
// и outbound-переменные пресетов. Сменить его в одном месте и не тронуть
// остальные — значит оставить ссылки в никуда: правило молча уедет на
// умолчание, цепочка не соберётся, DNS-сервер потеряет маршрут.
//
// Поэтому переименование — ОДНА операция над всей моделью, а не правка поля
// в форме. Список мест один на все корневые имена (root_name_refs.go):
// появилась новая ссылка на корневое имя — её место там, а не отдельной
// правкой здесь или в вызывающем коде.
package business

import (
	"strings"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// DirectionTagTaken — занят ли тег кем-то, кроме владельца exceptTag
// (передайте "" при создании нового Направления). Проверка — та же, что у Debug
// API: stateedit.RootNames.DirectionTagTaken.
func DirectionTagTaken(model *wizardmodels.WizardModel, tag, exceptTag string) bool {
	return model != nil && rootNames(model).DirectionTagTaken(tag, exceptTag)
}

// AutoNameText — почему имя name занять нельзя: оно принадлежит автовыбору
// Направления, включённому или нет (stateedit.AutoNameText). Пусто — можно.
func AutoNameText(model *wizardmodels.WizardModel, name, except string) string {
	if model == nil {
		return ""
	}
	return stateedit.AutoNameText(model.GlobalOutbounds, name, strings.TrimSpace(except), true)
}

// AutoTakenText — почему Направлению tag нельзя включить автовыбор: его имя занято
// (stateedit.RootNames.AutoTakenText). was — прежний тег; пусто — новое.
func AutoTakenText(model *wizardmodels.WizardModel, tag, was string) string {
	if model == nil {
		return ""
	}
	return rootNames(model).AutoTakenText(tag, strings.TrimSpace(was), true)
}

// FoldNameText — почему свёртку источника нельзя сохранить под этими именами: новое
// имя принадлежит автовыбору Направления. Пусто — можно.
func FoldNameText(model *wizardmodels.WizardModel, before, after *corestate.FolderReplace) string {
	had := map[string]bool{}
	for _, tag := range replaceTagsOf(&corestate.Source{Replace: before}) {
		had[tag] = true
	}
	for _, tag := range replaceTagsOf(&corestate.Source{Replace: after}) {
		if text := AutoNameText(model, tag, ""); text != "" && !had[tag] {
			return text
		}
	}
	return ""
}

// RenameDirection меняет тег Направления с oldTag на newTag и переписывает
// все ссылки на него. Возвращает число переписанных ссылок (сам тег
// Направления не считается).
//
// No-op при пустых аргументах или oldTag == newTag. Вызывающий обязан
// заранее проверить newTag через DirectionTagTaken: молча слить два
// Направления в одно здесь было бы хуже, чем отказать в форме.
//
// Ссылки переписывает общий обход корневых имён (root_name_refs.go): цели
// правил, route.final, опции (addOutbounds), options.default и литеральный
// preferredDefault Направлений — в теле собственной записи и в USER-патче,
// переменные пресетов, detour DNS и NodeLink — detour корневых записей И
// членов папок, позиции цепочек в корне И в папках, члены корневых групп.
// Прежний частный список видел только addOutbounds собственных записей и
// корневые записи, и хоп цепочки в папке, detour члена папки, опция в
// USER-патче или умолчание селектора повисали на старом имени (NODE_LINK.md
// §9.3 п. 7).
func RenameDirection(model *wizardmodels.WizardModel, oldTag, newTag string) int {
	oldTag = strings.TrimSpace(oldTag)
	newTag = strings.TrimSpace(newTag)
	if model == nil || oldTag == "" || newTag == "" || oldTag == newTag {
		return 0
	}

	// Сам тег. Правка canonical (SPEC 117): GlobalOutbounds; legacy-вид
	// model.ParserConfig — одноразовая проекция и здесь не трогается.
	for i := range model.GlobalOutbounds {
		if model.GlobalOutbounds[i].Tag == oldTag {
			model.GlobalOutbounds[i].Tag = newTag
		}
	}

	// Двойник переименовывается вместе с родителем.
	_, renamed := editRootNameRefs(model, rootRenames(
		stateedit.DirectionRenames(model.Sources, model.GlobalOutbounds, oldTag, newTag)))
	return renamed
}

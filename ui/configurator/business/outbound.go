// Package business содержит бизнес-логику визарда конфигурации.
//
// Файл outbound.go содержит функции для работы с outbounds:
//   - GetAvailableOutbounds - список доступных outbound тегов из canonical (GlobalOutbounds); мемо по ревизии модели
//   - EnsureDefaultAvailableOutbounds - обеспечивает наличие обязательных outbounds (direct-out, reject, drop)
//   - EnsureFinalSelected - обеспечивает выбранный final outbound в модели
//
// Эти функции работают с WizardModel (чистыми данными), без зависимостей от GUI.
// Используются в презентере при обновлении опций outbound для правил маршрутизации.
//
// Используется в:
//   - presentation/presenter_methods.go - RefreshOutboundOptions вызывает GetAvailableOutbounds и EnsureFinalSelected
//   - business/create_config.go - GetAvailableOutbounds используется при генерации конфигурации
package business

import (
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// ResolveMergedOutbound — возвращает merged view одного global outbound по tag.
// Для referenced entries (ref != "") выполняет тот же pipeline что parseAndPreview
// делает для emit: deep-copy outbounds slice → MergeOutboundUpdatesInPlace
// (резолвит base из template/preset + flatten Updates). Returns копию body
// готовую для display в Edit dialog.
//
// SPEC 058-R-N: единая точка merge — не дублируем resolve логику в UI.
//
// Returns nil если model/template отсутствуют или entry с таким tag не найден.
func ResolveMergedOutbound(model *wizardmodels.WizardModel, tag string) *config.Direction {
	if model == nil || model.TemplateData == nil {
		return nil
	}
	// Найдём индекс в model.GlobalOutbounds (canonical view).
	idx := -1
	for i := range model.GlobalOutbounds {
		if model.GlobalOutbounds[i].Tag == tag {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	// Deep-copy entry чтобы Merge не мутировал state. Wrap в minimal ParserConfig
	// чтобы переиспользовать MergeOutboundUpdatesInPlace.
	entry := model.GlobalOutbounds[idx]
	if len(entry.Updates) > 0 {
		entry.Updates = append([]config.OutboundUpdate(nil), entry.Updates...)
	}
	pc := &config.ParserConfig{}
	pc.ParserConfig.Outbounds = []config.Direction{entry}
	build.MergeOutboundUpdatesInPlace(pc, model.TemplateData, model.Target)
	if len(pc.ParserConfig.Outbounds) == 0 {
		return nil
	}
	merged := pc.ParserConfig.Outbounds[0]
	return &merged
}

// GetAvailableOutbounds возвращает список доступных outbound тегов из модели.
// Читает canonical `model.GlobalOutbounds` (SPEC 117); результат кэшируется
// по ревизии модели (сброс — InvalidateNodePool / любая мутация).
//
// Порядок: direct-out, reject, drop; затем Направления в порядке вкладки
// Directions (порядок состояния, с ручной перестановкой); затем их опции из
// addOutbounds, теги пресетов и системные outbound'ы шаблона. Не по
// алфавиту: пикер целей показывает ветку Directions в порядке опций, и она
// обязана совпадать с вкладкой.
func GetAvailableOutbounds(model *wizardmodels.WizardModel) []string {
	tags := newOrderedOutboundTags()
	tags.add(wizardmodels.DefaultOutboundTag)
	tags.add(wizardmodels.RejectActionName)
	tags.add("drop") // Always include "drop" in available options

	if model == nil {
		return tags.list
	}

	// Мемо валидно, пока ревизия модели не ушла вперёд (0 = пусто): любая
	// правка Направлений и preset-ref'ов поднимает ревизию, поэтому один
	// ключ покрывает все входы.
	if model.AvailableOutboundsMemoRev != 0 && model.AvailableOutboundsMemoRev == model.Revision && len(model.AvailableOutboundsMemoTags) > 0 {
		out := make([]string, len(model.AvailableOutboundsMemoTags))
		copy(out, model.AvailableOutboundsMemoTags)
		return out
	}

	// Направления (SPEC 104). Выключенные пропускаем: список целей обязан
	// совпадать с тем, что реально попадёт в config.json, иначе правило
	// укажет в никуда.
	//
	// Парные auto-группы (`<tag>-auto`) в список НЕ идут: двойник —
	// опция внутри своего направления, а не самостоятельная цель
	// (решение D-9А). В addOutbounds его тоже нет — он разворачивается
	// только на сборке.
	//
	// Опции Направлений предлагаются, только если это ОБЪЯВЛЕННЫЕ корневые
	// имена (DeclaredRootNames, NODE_LINK.md §8): узел или чужая строка,
	// вписанные в опции сырым JSON или чужим файлом, целью detour, позиции и
	// правила не становятся — такая цель протухает от правки tag_policy.
	declared := DeclaredRootNames(model)
	// Выключенное Направление остаётся объявленным именем (опцию у соседа
	// сбрасывать нельзя — включат обратно), но целью правила оно не
	// становится и через чужие опции: в config.json его нет.
	disabled := map[string]bool{}
	for i := range model.GlobalOutbounds {
		if d := &model.GlobalOutbounds[i]; d.Disabled {
			disabled[strings.TrimSpace(d.Tag)] = true
			if d.Auto != nil {
				disabled[d.AutoTag()] = true
			}
		}
	}
	for i := range model.GlobalOutbounds {
		if outbound := &model.GlobalOutbounds[i]; !outbound.Disabled {
			tags.add(outbound.Tag)
		}
	}
	for i := range model.GlobalOutbounds {
		outbound := &model.GlobalOutbounds[i]
		if outbound.Disabled {
			continue
		}
		for _, extra := range outbound.AddOutbounds {
			if name := strings.TrimSpace(extra); declared[name] && !disabled[name] {
				tags.add(extra)
			}
		}
	}
	// Теги ЗАМЕН свёрнутых папок целями правил не предлагаются: такая цель
	// живёт по чужим правилам жизненного цикла — исчезает вместе с папкой, а
	// правило молча указывает в никуда. Замена это группировка и сахар к
	// Направлению, а не самостоятельная цель (SPEC 108 S3). Правило с
	// такой осиротевшей ссылкой снимает сборка.

	// SPEC 056: добавляем теги от preset.outbounds[] mode=add активных
	// preset-ref'ов (mode=update не вводит новых тегов, только патчит
	// существующие). Без этого UI Rules tab не предложит "ru VPN 🇷🇺" из
	// ru-inside, и пользователь не сможет выбрать его в своих правилах.
	for _, tag := range collectActivePresetOutboundTags(model) {
		tags.add(tag)
	}

	// Системные outbound'ы ШАБЛОНА (`config.outbounds` / `config.endpoints`
	// и magic_nodes direct/block).
	//
	// Без этого в списке не было `block-out` — единственной цели «заблокировать
	// соединение», которую шаблон объявляет: пользователь физически не мог
	// выбрать блокировку, хотя outbound в конфиг уезжал и работал.
	//
	// `parser_config.outbounds[]` сюда НЕ идёт: это заготовки Направлений
	// (`vpn ①`, `vpn ②`), в конфиг они попадают только записью состояния.
	// Удалённая пользователем заготовка — не цель: выбор указал бы в
	// пустоту, а сборка уронила бы носителя fail-closed. Живые заготовки
	// уже пришли выше как Направления.
	//
	// `direct-out` тоже объявлен здесь, но он уже добавлен как умолчание —
	// map сам снимет дубль.
	if model.TemplateData != nil {
		for _, tag := range model.TemplateData.SystemOutboundTags() {
			tags.add(tag)
		}
	}

	result := tags.list
	model.AvailableOutboundsMemoRev = model.Revision
	model.AvailableOutboundsMemoTags = append([]string(nil), result...)
	return result
}

// collectActivePresetOutboundTags возвращает outbound-теги от mode="add"
// entries активных (Enabled) preset-ref'ов в model.PresetRefs.
//
// Семантика (SPEC 056):
//   - Только mode="" (default add) и mode="add" вводят новые tag'и;
//     mode="update" патчит existing — не возвращает.
//   - Per-entry if/if_or фильтруется по varsMap (user override + preset.vars[].Default).
//   - @var в Tag-поле резолвится (rare, обычно tag — литерал).
//
// Дедуп делает caller (orderedOutboundTags). Возвращает nil если нет
// active preset-refs или ни один не имеет preset.outbounds[].
func collectActivePresetOutboundTags(model *wizardmodels.WizardModel) []string {
	if model == nil || model.TemplateData == nil || len(model.PresetRefs) == 0 {
		return nil
	}
	presetByID := make(map[string]*wizardtemplate.Preset, len(model.TemplateData.Presets))
	for i := range model.TemplateData.Presets {
		presetByID[model.TemplateData.Presets[i].ID] = &model.TemplateData.Presets[i]
	}

	var out []string
	for _, ref := range model.PresetRefs {
		if ref == nil || !ref.Enabled {
			continue
		}
		preset, ok := presetByID[ref.Ref]
		if !ok || len(preset.Outbounds) == 0 {
			continue
		}

		// Build varsMap: user override или preset.vars[].Default.
		varsMap := make(map[string]string, len(preset.Vars))
		for _, v := range preset.Vars {
			if val, has := ref.Vars[v.Name]; has && val != "" {
				varsMap[v.Name] = val
			} else {
				varsMap[v.Name] = v.Default
			}
		}

		for _, ob := range preset.Outbounds {
			mode := ob.Mode
			if mode == "" {
				mode = "add"
			}
			if mode != "add" {
				continue
			}
			if !evalPresetOutboundIf(ob.If, ob.IfOr, varsMap) {
				continue
			}
			tag := ob.Tag
			if strings.HasPrefix(tag, "@") {
				if val, has := varsMap[tag[1:]]; has {
					tag = val
				}
			}
			if tag != "" {
				out = append(out, tag)
			}
		}
	}
	return out
}

// evalPresetOutboundIf — preset outbound if/if_or activation. Delegates to the
// shared template.EvalIf (single source of truth with the build pipeline) so UI
// preview and server-side emit never diverge.
func evalPresetOutboundIf(ifList, ifOrList []string, varsMap map[string]string) bool {
	return wizardtemplate.EvalIf(ifList, ifOrList, varsMap)
}

type orderedOutboundTags struct {
	list []string
	seen map[string]struct{}
}

func newOrderedOutboundTags() *orderedOutboundTags {
	return &orderedOutboundTags{seen: map[string]struct{}{}}
}

// add — тег в конец списка, если его ещё нет; пустой пропускается.
func (o *orderedOutboundTags) add(tag string) {
	if tag == "" {
		return
	}
	if _, dup := o.seen[tag]; dup {
		return
	}
	// SPEC 110 T6: `<chain>#<i>` — рантайм-звенья цепочки. В конфиге их
	// нет, и правило на такой тег не даст ядру стартовать. Прийти сюда
	// они могут из импортированного конфига или чужого шаблона.
	if config.ChainInternalTag(tag) {
		return
	}
	o.seen[tag] = struct{}{}
	o.list = append(o.list, tag)
}

// AllDirectionTags — теги ВСЕХ Направлений, включая выключенные.
//
// Отдельно от GetAvailableOutbounds намеренно: тот отдаёт цели, которые
// реально попадут в config.json (выключенные пропущены), а занятым имя
// выключенного Направления остаётся: его включат обратно.
func AllDirectionTags(model *wizardmodels.WizardModel) []string {
	if model == nil {
		return nil
	}
	var out []string
	for i := range model.GlobalOutbounds {
		if tag := model.GlobalOutbounds[i].Tag; tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

// EnsureDefaultAvailableOutbounds обеспечивает наличие дефолтных outbounds в списке.
func EnsureDefaultAvailableOutbounds(outbounds []string) []string {
	if len(outbounds) == 0 {
		return []string{wizardmodels.DefaultOutboundTag, wizardmodels.RejectActionName}
	}
	return outbounds
}

// EnsureFinalSelected заполняет пустой route.final умолчанием шаблона (нет его —
// direct-out). Выбранное значение не меняется никогда: негодную цель переводит
// сборка, одинаково с окном и без окна (контракт 1.1.255), а человек видит
// пометку.
func EnsureFinalSelected(model *wizardmodels.WizardModel) {
	if model.SelectedFinalOutbound != "" {
		return
	}
	model.SelectedFinalOutbound = wizardmodels.DefaultOutboundTag
	if model.TemplateData != nil && model.TemplateData.DefaultFinal != "" {
		model.SelectedFinalOutbound = model.TemplateData.DefaultFinal
	}
}

// directionHasAuto — есть ли у Направления автовыбор. Запись со ссылкой на
// шаблон или пресет тела не несёт: оно — в них.
func directionHasAuto(model *wizardmodels.WizardModel, d *config.Direction) bool {
	if merged := ResolveMergedOutbound(model, d.Tag); merged != nil {
		d = merged
	}
	return d.Auto != nil
}

// FinalTargetOptions — цели, которые предлагает список Default direction:
// Направления и системные outbound'ы, без узлов. Без reject и drop: это действия
// правила, конечным направлением ядро их не принимает.
func FinalTargetOptions(model *wizardmodels.WizardModel) []string {
	var out []string
	for _, tag := range GetAvailableOutbounds(model) {
		if !build.RuleTargetLiteral(tag) || templateOutboundTag(model, tag) {
			out = append(out, tag)
		}
	}
	return out
}

// templateOutboundTag — tag носит системный outbound шаблона.
func templateOutboundTag(model *wizardmodels.WizardModel, tag string) bool {
	return model != nil && model.TemplateData != nil && containsString(model.TemplateData.SystemOutboundTags(), tag)
}

// lostFinalTarget — сборка не примет target конечным направлением. Условие одно
// с ней (build.FinalTargetLost), и отвечает, пока разбор узлов свеж, она сама;
// иначе теги конфига оцениваются по модели (modelOutboundTag).
func lostFinalTarget(model *wizardmodels.WizardModel, options []string, target string) bool {
	if last := freshRuleTargets(model); last != nil {
		return last.FinalLost(target)
	}
	if isNode, good := nodeTarget(model, target); isNode {
		return !good
	}
	if build.FinalTargetLost(target, map[string]bool{target: modelOutboundTag(model, options, target)}, nil) {
		return true
	}
	return model.GeneratedGroupNames[target] && model.GeneratedRuleTargets.FinalLost(target)
}

// modelOutboundTag — будет ли в конфиге outbound с тегом tag, по модели. options
// (GetRuleTargetOptions) несут и литералы, и прямой выход, даже когда outbound'а с
// таким тегом нет: им нужен свой владелец — шаблон, группа или сервер.
func modelOutboundTag(model *wizardmodels.WizardModel, options []string, tag string) bool {
	if modelGroupName(model, tag) || templateOutboundTag(model, tag) {
		return true
	}
	if !build.RuleTargetLiteral(tag) && tag != wizardmodels.DefaultOutboundTag {
		return containsString(options, tag)
	}
	for _, t := range RuleTargetServers(model) {
		if t.Tag == tag {
			return true
		}
	}
	for _, t := range FolderRuleTargets(model) {
		if t.Tag == tag {
			return true
		}
	}
	return false
}

// FinalTargetChoices — смысл опций этого списка; у выбранной цели, которую
// сборка не примет, — пометка, куда трафик идёт вместо неё.
func FinalTargetChoices(model *wizardmodels.WizardModel) map[string]DetourChoice {
	// Принимаемое сборкой шире предложенного: выбранный раньше свой сервер
	// остаётся в конфиге, поэтому опции — цели правил, а не FinalTargetOptions.
	options, choices, selected := GetRuleTargetOptions(model), RuleTargetChoices(model), model.SelectedFinalOutbound
	if !lostFinalTarget(model, options, selected) {
		return choices
	}
	note := locale.T("not available, choose another")
	fallback, reason := build.RouteFinalFallback(model.TemplateData, selected)
	if fallback != "" && fallback != selected && !lostFinalTarget(model, options, fallback) {
		switch reason {
		case build.RouteFinalBlocks:
			note = locale.T("not used, traffic is blocked")
		case build.RouteFinalDirect:
			note = locale.T("not used, traffic goes directly")
		default:
			note = locale.Tf("not used, traffic goes to %s", fallback)
		}
	}
	return withMissing(choices, selected, note)
}

// containsString проверяет, содержит ли слайс строк целевую строку.
func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

package backup

// Вход формата 1.0: файл → записи состояния (SPEC 127 §6.2, W2.4).
//
// Работы здесь почти нет — и это ровно то, ради чего затевался контракт 1.0:
// записи файла УЖЕ типы состояния (state.Rule, state.DNSOptions, поля
// state.Source), и «перевод» сводится к копированию плюс к трём полям, у
// которых в контракте своё имя (fold, disabled, directions).
//
// Копии, а не общие указатели: разобранный файл переживает импорт (UI
// показывает сводку до применения), и общий с состоянием срез сделал бы
// правку состояния правкой уже прочитанного файла.
//
// Ссылки на папки. `detour.folder_id` и `hops[].folder_id` несут ULID папки
// МАШИНЫ-ЭКСПОРТЁРА. На приёмнике совпавшая по имени папка держит СВОЙ id,
// поэтому ссылки переписываются по карте «id из файла → локальный id» — карту
// строит слияние (оно и решает, совпала папка или заведена новая), а здесь
// только запоминается, какой id у папки был в файле. Ссылку на член папки,
// записанную БЕЗ folder_id одним финальным тегом, после слияния поднимает
// normalizeMemberLinks10.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/importrules"
	"singbox-launcher/core/state"
)

// decode10 переводит файл 1.0 в записи состояния.
func decode10(b *Backup10, opts ImportOptions) (*decodedFile, error) {
	out := &decodedFile{Format: FileFormat10}

	for _, in := range b.Directions {
		if in.Tag == "" {
			continue
		}
		out.Directions = append(out.Directions, importDirection(in, opts.BlockTag))
	}

	for i, src := range b.Sources {
		item, warns, ok := decode10Source(src, func(node int) bool {
			return b.ruleGroups[[2]int{i, node}]
		})
		out.Warnings = append(out.Warnings, warns...)
		if !ok {
			continue
		}
		out.Sources = append(out.Sources, item)
	}

	// Цели правил здесь НЕ проверяются: список известных целей один на весь
	// импорт и считается после слияния по живому состоянию
	// (importKnownTags, checkImportedRuleTargets в applyDecoded). Прежний
	// второй список декодера не видел системных тегов шаблона приёмника, и
	// импорт в пустое состояние выключал каждое правило на direct-out.
	presets := newTagSet(opts.KnownPresets)

	for i, r := range b.Rules {
		// Тело — объект или массив частей (правило из нескольких частей,
		// контракт 1.1.215, readRuleBody); запись без тела нормой не
		// затронута и едет как раньше.
		if ruleBodyPresent(r) {
			read, ok, sw := readRuleBody(r, "rules["+ruleEntryLabel(r.Name, i)+"].body")
			out.Warnings = append(out.Warnings, sw...)
			if !ok {
				continue
			}
			r = read
		}
		rule, warns := decode10Rule(r, presets, opts.RecordVars)
		out.Warnings = append(out.Warnings, warns...)
		out.Rules = append(out.Rules, rule)
	}
	out.RulesPresent = b.rulesPresent || len(b.Rules) > 0

	out.DNS = decode10DNS(b.DNS)
	out.Vars = b.Vars
	// SPEC 129 Н8: корневые `dns_<tag>_<var>` (форма D-117) — в записи
	// серверов ФАЙЛА, до слияния: importVars идёт раньше importDNS и назвал
	// бы имя непереносимым прежде, чем оно нашло свою запись.
	moveFileRootDNSVars(out, opts.RecordVars)
	if b.Route != nil {
		out.RouteFinal = b.Route.Final
	}
	out.Warp = b.Warp
	out.Mixins = b.Mixins
	return out, nil
}

// decode10Source — запись sources[] 1.0 в элемент слияния.
//
// Третий возврат — едет ли запись дальше: вид, которого union не знает,
// пропускается (это чужая сторона, ушедшая вперёд по схеме).
//
// ruleGroup(j) — член nodes[j] несёт группу по правилу без явного состава
// (Backup10.ruleGroups); nil — таких нет.
func decode10Source(in Source10, ruleGroup func(node int) bool) (decodedSource, []Warning, bool) {
	var warns []Warning
	node := state.Node{
		Kind:    in.Kind,
		Tag:     in.Tag,
		Enabled: in.Enabled,
		Origin:  in.Origin,
		Body:    in.Body,
		Detour:  in.Detour,

		HandshakeDetour: in.HandshakeDetour,

		Hops:    in.Hops,
		Group:   in.Group,
		Service: in.Service,
		Reason:  in.Reason,

		NodeRecordFlags:    in.NodeRecordFlags,
		StateDirID:         in.StateDirID,
		TaildropDoubleCopy: in.TaildropDoubleCopy,
		LegacySkipPresets:  in.LegacySkipPresets,
		// in.Warnings НЕ переносится намеренно (PARSING_PRINCIPLES §6): коды —
		// производная тела, и чужой набор, посчитанный другой версией
		// реестра, врал бы про наш узел. Поле прочитано (значит не
		// «неизвестный ключ») и отброшено молча; пересчёт делает
		// материализация/разовая миграция при загрузке.
	}
	// Контракт 1.1.126: ключ skip_presets старых файлов читается как
	// skip_tailscale_presets.
	node.LiftLegacyRecordFlags()
	identity, iw := importIdentity10(in)
	warns = append(warns, iw...)
	src := state.Source{
		Node:               node.Clone(),
		ID:                 ensureSourceID(in.ID),
		Name:               in.Name,
		TagPolicy:          cloneTagPolicy(in.TagPolicy),
		URL:                in.URL,
		Identity:           identity,
		RelaysInDirections: in.RelaysInDirections,
		Skip:               cloneSkip(in.Skip),
		MaxNodes:           in.MaxNodes,
		ImportRules:        in.ImportRules,
		ImportRulesEnabled: in.ImportRulesEnabled,
		Update:             cloneUpdateSpec(in.Update),
		// Свёртка: только `replace` формы состояния. Прежняя пара `fold` +
		// `fold_tag` не читается (контракт 1.1.79): это неизвестные ключи.
		Replace: import10Replace(in),
	}
	// tag_policy — поле КОНТЕЙНЕРА. У корневого узла политики нет: финальный
	// тег = его тег. В файле LxBox она у сервера бывает (поле стороны, BACKUP.md
	// §2) — лаунчер её молча отбрасывает: сборка её и так не применила бы, а
	// в состоянии она жила бы полем-призраком до следующей загрузки и уезжала
	// бы обратно следующим экспортом.
	if in.Kind == state.SourceKindServer || in.Kind == state.SourceKindChain || in.Kind == state.SourceKindAuto {
		src.TagPolicy = nil
	}

	switch in.Kind {
	case state.SourceKindSubscription:
		// Отметки выключенных узлов: у только что импортированной подписки
		// nodes[] пусты (кэш в файл не едет), поэтому отметки ждут первого
		// достоверного fetch в PendingDisabled — тот же вердикт O2, что у
		// 0.x. Слияние доливает их к своим (§9 п. 1).
		src.PendingDisabled = disabledTags10(in.Disabled)
		for i, r := range in.ImportRules {
			if p := r.Problem(); r.Enabled && p != importrules.ProblemNone {
				name := in.Name
				if name == "" {
					name = in.URL
				}
				warns = append(warns, Warning{
					Code:   WarnBackupImportRuleInvalid,
					Detail: fmt.Sprintf("%s: %d", name, i+1),
					Reason: string(p),
				})
			}
		}
		return decodedSource{Kind: decodedSubscription, Src: src, FullSettings: true}, warns, true
	case state.SourceKindFolder:
		for j, n := range in.Nodes {
			if n.Kind == state.SourceKindAuto && ruleGroup != nil && ruleGroup(j) &&
				(n.Group == nil || len(n.Group.Members) == 0) {
				// Группа по правилу отбора (поле LxBox) без явного состава:
				// лаунчер таких групп не держит, и пустую группу сборка
				// выбрасывала бы на каждой сборке. Не ввозится; ссылки файла на
				// неё остаются висеть и разбираются сборкой fail-closed.
				warns = append(warns, Warning{
					Code:   WarnBackupGroupDegraded,
					Detail: n.Tag,
					Kind:   string(n.Kind),
					Reason: GroupDegradedMembersRule,
				})
				continue
			}
			member := n.Clone()
			member.LiftLegacyRecordFlags()
			// Коды деградации при импорте не переносятся — по той же причине,
			// что и у корневого узла (PARSING_PRINCIPLES §6): они производная тела и
			// посчитаны чужим реестром. Читаются и отбрасываются молча.
			//
			// Исключение — провайдерская группа (kind=auto, контракт 1.1.66):
			// тела у неё нет, пересчитать коды нечем, а group_member_missing
			// описывает разбор, которого у приёмника не было. Записи файла
			// едут как есть — иначе ⚠ группы терялся бы на round-trip.
			if member.Kind != state.SourceKindAuto {
				member.Warnings = nil
			}
			src.Nodes = append(src.Nodes, member)
		}
		return decodedSource{
			Kind: decodedFolder, Src: src, FileFolderID: in.ID, FullSettings: true,
		}, warns, true
	case state.SourceKindServer:
		return decodedSource{Kind: decodedServer, Src: src, FullSettings: true}, warns, true
	case state.SourceKindChain:
		return decodedSource{Kind: decodedChain, Src: src, FullSettings: true}, warns, true
	case state.SourceKindAuto:
		// Корневая группа (контракт 1.1.191): ссылочная запись, как цепочка, —
		// сливается по тегу тем же правилом. Без состава применять нечего.
		if in.Group != nil {
			return decodedSource{Kind: decodedChain, Src: src, FullSettings: true}, warns, true
		}
		return decodedSource{}, append(warns, Warning{
			Code:   WarnBackupSourceKindUnsupported,
			Detail: sourceExportName(src),
			Kind:   string(in.Kind),
		}), false
	default:
		// Вид, которого union не знает: применить его нечем, но и ронять
		// файл из-за одной записи нельзя (П3 — непонятое отбрасывается с
		// предупреждением).
		return decodedSource{}, append(warns, Warning{
			Code:   WarnBackupSourceKindUnsupported,
			Detail: sourceExportName(src),
			Kind:   string(in.Kind),
			Nodes:  len(in.Nodes),
		}), false
	}
}

// importIdentity10 — слепок identity записи 1.0: применяемая ЧЕТВЁРКА плюс
// перечень ключей, которые лаунчер не применяет.
//
// Та же дисциплина, что у входа 0.x (importSourceIdentity): объект состояния
// собирается из применённых ключей ЗАНОВО, а не копируется целиком. Форма
// файла у 1.0 другая, а вопрос «что эта сторона умеет» — тот же, и ответ на
// него не может зависеть от формата: иначе одна и та же подписка, записанная
// двумя писателями, давала бы на приёмнике два разных состояния и два разных
// разговора с пользователем.
//
// Mobile-only тройка device_os/ver_os/device_model объявлена в контракте ради
// LxBox-стороны; лаунчер её не применяет (per-source их у него нет). Сложить
// её в состояние значило бы завести состояние-призрак, которое ничего не
// делает, но переопубликовывается каждым следующим экспортом (П1/П3), —
// ровно тот тайный груз, ради сноса которого убран механизм extensions.
func importIdentity10(in Source10) (*state.SubscriptionIdentity, []Warning) {
	id := in.Identity
	if id == nil {
		return nil, nil
	}
	var out state.Source
	ua, hwid := "", ""
	if id.UserAgent != nil {
		ua = *id.UserAgent
	}
	if id.HWID != nil {
		hwid = *id.HWID
	}
	out.SetIdentity(ua, hwid, id.SendHWID, id.HashDeviceModel)

	dropped := id.UnappliedKeys()
	if len(dropped) == 0 {
		return out.Identity, nil
	}
	return out.Identity, []Warning{{
		Code:   WarnBackupSourceIdentityDropped,
		Detail: source10Label(in) + ": " + strings.Join(dropped, ", "),
	}}
}

// source10Label — как назвать запись 1.0 пользователю: адрес подписки, а при
// его отсутствии — имя либо тег.
func source10Label(in Source10) string {
	if s := strings.TrimSpace(in.URL); s != "" {
		return s
	}
	if s := strings.TrimSpace(in.Name); s != "" {
		return s
	}
	return strings.TrimSpace(in.Tag)
}

// import10Replace — свёртка записи 1.0.
//
// `replace` — единственная форма (контракт 1.1.78), та же, что в состоянии:
// едет копией. Режим вне manual|auto|both читается как manual: свёрнутый
// источник обязан дать хоть какую-то группу, иначе его узлы ушли бы из пула
// Направлений, не оставив замены. Тег не выдумывается: пустой тег — такая
// же свёртка без имени, как в состоянии, и сборка её не разворачивает
// (buildReplaceGroups).
//
// Прежняя пара `fold` + `fold_tag` (1.0 до 1.1.78) НЕ читается и не
// мигрирует (решение владельца 26.09.2026, контракт 1.1.79): в типе записи
// этих ключей нет, общий обход называет их backup_unknown_field (П3), и
// свёртку человек настраивает заново.
func import10Replace(in Source10) *state.FolderReplace {
	if in.Replace == nil {
		return nil
	}
	out := cloneFolderReplace(in.Replace)
	switch out.Mode {
	case state.FolderReplaceManual, state.FolderReplaceAuto, state.FolderReplaceBoth:
	default:
		out.Mode = state.FolderReplaceManual
	}
	out.Tag = strings.TrimSpace(out.Tag)
	return out
}

// disabledTags10 — ключи карты disabled{} отсортированным списком.
//
// Значение (unix seconds) у лаунчера смысла не несёт — TTL-очистки здесь нет,
// и карта времён умерла вместе с ней (см. exportDisabledMap). Сортировка
// нужна ради воспроизводимости: обход карты в Go случаен, а PendingDisabled
// уезжает на диск.
func disabledTags10(in map[string]int64) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for tag := range in {
		if strings.TrimSpace(tag) != "" {
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out
}

// decode10Rule — запись правила 1.0/1.1: копия плюс проверка пресета.
//
// Форма записи не трогается (в этом и смысл 1.0), кроме одного: запись
// старой формы (`refs` на записи, lx_backup 2) приводится к норме 1.1.179 —
// ссылки в тело корня, `kind` из дерева; `refs` и на записи, и в дереве —
// главнее дерево (state.NormalizeRuleRecord, та же функция, что у загрузки
// состояния). Семантика импорта та же, что у 0.x: preset вне шаблона
// приезжает ВЫКЛЮЧЕННЫМ. Цель правила проверяется позже, после слияния
// (checkImportedRuleTargets): известные цели зависят от того, что слияние
// положило в состояние.
func decode10Rule(r state.Rule, presets tagSet, decls *state.RecordVarDecls) (state.Rule, []Warning) {
	var warns []Warning
	out := state.CloneRule(r)
	// Пара пресетов с разными id у сторон (registry/presets.json read_as) —
	// до проверки пресета и до норм записи: переменные нормируются уже по
	// своим именам.
	applyPresetReadAs(&out, presets, decls)
	state.NormalizeRuleRecord(&out)

	if out.Kind == state.RuleKindPreset && !presets.empty() && !presets.has(out.Ref) {
		out.Enabled = false
		warns = append(warns, Warning{Code: WarnBackupUnknownPreset, Detail: out.Ref})
	}
	return out, warns
}

// checkImportedRuleTargets ставит правилам файла цели этой машины и выключает
// правила, чья цель здесь не существует.
//
// Правило с целью, которой нет, приезжает ВЫКЛЮЧЕННЫМ с
// backup_unknown_outbound, а не роняет конфиг ядра (BACKUP.md §3, §9 п. 7).
// Один проход на оба формата файла и на один список известных целей
// (importKnownTags) — тот же, что у route.final: у двух списков правила и
// маршрут по умолчанию расходились. Пустой список — «проверять нечем», цели
// не режутся. Предупреждения — в порядке правил.
//
// Цель на сервер файла становится его здешним именем (importTargets).
// У частей правила и у переменных пресета проверяется только она: неизвестную
// цель там разбирает сборка.
func checkImportedRuleTargets(rules []state.Rule, decls *state.RecordVarDecls, targets *importTargets) []Warning {
	var warns []Warning
	for i := range rules {
		r := &rules[i]
		bad, why := "", targetFound
		names := []string{"outbound"}
		if r.Kind == state.RuleKindPreset {
			names = presetOutboundVars(decls, r.Ref)
		}
		for _, name := range names {
			v := strings.TrimSpace(r.Vars[name])
			if v == "" {
				continue
			}
			switch now, found := targets.resolve(v); {
			case found == targetFound && now != v:
				r.Vars[name] = now
			case found == targetAmbiguous && bad == "":
				bad, why = v, found
			}
		}
		if r.Kind == state.RuleKindInline || r.Kind == state.RuleKindSrs {
			if target := ruleTarget10(*r); target != "" {
				if _, found := targets.resolve(target); found != targetFound {
					bad, why = target, found
				}
			}
			body, ambiguous := retargetRuleBody(r.Body, targets)
			r.Body = body
			if bad == "" && ambiguous != "" {
				bad, why = ambiguous, targetAmbiguous
			}
		}
		if bad == "" {
			continue
		}
		r.Enabled = false
		warns = append(warns, Warning{Code: WarnBackupUnknownOutbound, Detail: rule10Label(*r) + " → " + bad, Reason: why.reason()})
	}
	return warns
}

// presetOutboundVars — имена переменных типа `outbound` у пресета; объявлений
// нет — вида переменной не узнать, и её значение не трогается.
func presetOutboundVars(decls *state.RecordVarDecls, ref string) []string {
	if decls == nil {
		return nil
	}
	var out []string
	for _, d := range decls.Presets[ref] {
		if d.Type == "outbound" {
			out = append(out, d.Name)
		}
	}
	return out
}

// ruleTarget10 — символическая цель правила, какой её видит проверка.
//
// Читается ВИДОМ записи (DecodeBody), а не сырым телом: вид уже знает, что
// `action: reject` — это цель `reject`, а не отсутствие цели, и второй
// разбор тела здесь завёл бы вторую правду о том, куда правило метит.
// Запись, которую вид разобрать не смог, целей не имеет: ронять из-за неё
// импорт нельзя, а сборка скажет о ней сама.
//
// Ветви — по УКАЗАТЕЛЯМ: DecodeBody возвращает один из {*PresetBody,
// *InlineBody, *SrsBody} (rule_types.go:383). Разбор по значениям молча
// проваливался в default и отдавал «цели нет» ДЛЯ ЛЮБОГО правила, то есть
// проверка §9 п. 7 в пути 1.0 не работала вовсе: правило с несуществующей
// целью приезжало включённым и роняло config.json целиком.
func ruleTarget10(r state.Rule) string {
	body, err := r.DecodeBody()
	if err != nil {
		return ""
	}
	switch v := body.(type) {
	case *state.InlineBody:
		return v.Outbound
	case *state.SrsBody:
		return v.Outbound
	}
	return ""
}

func rule10Label(r state.Rule) string {
	if r.Name != "" {
		return r.Name
	}
	if r.Ref != "" {
		return r.Ref
	}
	return string(r.Kind)
}

// readRuleBody — тело записи правила на входе: объект либо, с контракта
// 1.1.215, массив частей (норма «Правило из нескольких частей», D-159,
// BACKUP.md §2). ОДНА функция на оба входа: запись 1.0 (decode10) и `kind:
// json` файла 0.x (importJSONRule) — один и тот же массив даёт у
// пользователя одно и то же правило, каким бы писателем ни снят файл.
//
// Запись остаётся ОДНА (до 1.1.215 массив раскладывался на «name», «name
// #2»… — D-111, снято): одно имя, `enabled`, `num`, `id`.
//
//   - объект — запись как есть;
//   - массив: элемент, который не объект, отбрасывается кодом непонятого
//     правила (backup_unknown_field), остальные части живут; массив из одного
//     объекта читается объектом; поля `dns` и настройки наборов у правила из
//     частей не действуют и снимаются молча (state.NormalizeRuleParts);
//   - тело не объект и не массив (строка, число, битый JSON), пустой массив и
//     массив без объектов — запись отбрасывается тем же кодом: применять
//     нечего, а терять запись молча нельзя (П6). Новых кодов норма не
//     заводит.
//
// where — путь тела в предупреждении: `rules[<имя>].body` у 1.0,
// `rules[<имя>].match` у json-правила 0.x. ok=false — запись отброшена.
func readRuleBody(r state.Rule, where string) (state.Rule, bool, []Warning) {
	raw := bytes.TrimSpace(r.Body)
	if !json.Valid(raw) {
		return r, false, []Warning{{Code: WarnBackupUnknownField, Detail: where}}
	}
	switch raw[0] {
	case '{':
		return r, true, nil
	case '[':
		var elems []json.RawMessage
		if err := json.Unmarshal(raw, &elems); err != nil {
			return r, false, []Warning{{Code: WarnBackupUnknownField, Detail: where}}
		}
		var warns []Warning
		for i, el := range elems {
			if el = bytes.TrimSpace(el); len(el) == 0 || el[0] != '{' {
				warns = append(warns, Warning{
					Code:   WarnBackupUnknownField,
					Detail: where + "[#" + strconv.Itoa(i+1) + "]",
				})
			}
		}
		out := state.CloneRule(r)
		out.Kind = state.RuleKindInline
		if _, _, empty := state.NormalizeRuleParts(&out); empty {
			return r, false, append(warns, Warning{Code: WarnBackupUnknownField, Detail: where})
		}
		return out, true, warns
	default:
		return r, false, []Warning{{Code: WarnBackupUnknownField, Detail: where}}
	}
}

// ruleBodyPresent — у записи 1.0 есть тело, которое readRuleBody обязана
// посмотреть.
//
// Только у видов с телом (inline, srs): у preset тела нет по форме записи.
// Отсутствующее тело и `null` нормой не затронуты — это не «массив вместо
// объекта», а пустое тело, и читатель состояния (DecodeBody) понимает его как
// пустой объект; такая запись едет как ехала.
func ruleBodyPresent(r state.Rule) bool {
	if r.Kind != state.RuleKindInline && r.Kind != state.RuleKindSrs {
		return false
	}
	raw := bytes.TrimSpace(r.Body)
	return len(raw) > 0 && !bytes.Equal(raw, []byte("null"))
}

// ruleEntryLabel — как назвать запись rules[] в пути предупреждения: имя, а
// у безымянной — номер записи в файле (та же форма `#N`, что у общего обхода
// неизвестных ключей, entryLabel).
func ruleEntryLabel(name string, index int) string {
	if name != "" {
		return name
	}
	return "#" + strconv.Itoa(index+1)
}

// normalizeMemberLinks10 — терпимость читателя 1.0 к ссылке без folder_id на
// член папки (BACKUP.md §4, §6).
//
// Форма ссылки — NodeLink `{folder_id, tag}`: у ссылки на член папки
// `folder_id` обязателен, `tag` — СЫРОЙ тег узла внутри неё; у корневого узла
// `folder_id` пуст. Старые и чужие файлы пишут ссылку на член папки одним
// финальным тегом конфига, без folder_id. Сборка ищет такую ссылку только в
// корневом пространстве (config.NodeLinkTargets.Resolve), и узел,
// дозванивающийся через член папки, и цепочка с таким хопом уходили
// fail-closed на каждой сборке. Это терпимость ЧИТАТЕЛЯ, а не форма записи:
// писатель лаунчера folder_id у такой ссылки ставит всегда.
//
// Переписывается ссылка, у которой:
//
//   - folder_id пуст;
//   - тег не занят корневым пространством результата — корневой узел,
//     Направление, тег замены, известная цель приёмника, зарезервированный
//     литерал (importKnownTags, reservedTargetLiteral). Корень сильнее члена
//     папки — ровно как у Resolve, который туда смотрит первым;
//   - тег совпал с финальным тегом (state.NodeLinkFinalTag) РОВНО ОДНОГО члена
//     папки или подписки,
//
// — в `{folder_id: <id контейнера здесь>, tag: <сырой тег члена здесь>}`.
//
// Финальный тег сверяется в два яруса. Сперва — пространство ФАЙЛА: члены
// папок файла под теми именами, которые они носили в файле
// (mergedInfo.landed.fileFinals), и узлы подписок, приехавших файлом (их
// узлы в файл не едут, но сырые теги у сторон одни и те же, а политика тегов
// после слияния — файловая). Ссылка файла называет узел файла, и член,
// которого слияние уникализировало или узнало по телу под другим тегом,
// находится по прежнему имени, а не уводит ссылку на здешнего тёзку
// (NODE_LINK.md §7.2). Не нашлось в файле — члены результата (член может
// лежать в локальной папке, которой в файле нет), кроме добавленных файлом под
// другим тегом: их здешнее имя файлу не принадлежит.
//
// Совпало несколько — ссылка остаётся как есть: выбирать за пользователя
// нечем, а своего кода висячей ссылки у импорта нет — недостижимая цель
// вопрос сборки, где она уходит fail-closed с названной причиной (§4, §6).
// Трогаются только ссылки, приехавшие ЭТИМ файлом (linked).
//
// Проход идёт после слияния и переписи адресов: сопоставлять надо с составом
// РЕЗУЛЬТАТА — член может лежать в локальной папке, которой в файле нет, или
// в папке файла, объявленной ниже ссылки.
func normalizeMemberLinks10(s *state.State, merged *mergedInfo, rootNames []string) {
	// Индекс финальных тегов — общий с нормализацией ссылок состояния
	// (state.NodeLinkFinalIndex): те же кандидаты (неразобранная запись целью
	// не бывает, контейнер с переменными в политике кандидатов не даёт) и та
	// же нормализация имени, что у сборки. Член, которого файл добавил под
	// другим тегом, отсеивается: здешнее имя ему дало слияние.
	byFinal := state.NodeLinkFinalIndex(s.Sources, func(here state.NodeLink) bool {
		return merged.landed.renamed[here]
	})
	fileTier := make(map[string][]state.NodeLink, len(merged.landed.fileFinals))
	for final, hits := range merged.landed.fileFinals {
		fileTier[final] = append([]state.NodeLink(nil), hits...)
	}
	for _, sub := range linkedSubscriptions(s, merged) {
		for j := range sub.Nodes {
			n := &sub.Nodes[j]
			if n.IsUnsupported() {
				continue
			}
			final, ok := state.NodeLinkFinalTag(sub.TagPolicy, sub.NodeEmitTag(n))
			if !ok {
				continue
			}
			fileTier[final] = append(fileTier[final], state.NodeLink{FolderID: sub.ID, Tag: n.Tag})
		}
	}
	if len(byFinal) == 0 && len(fileTier) == 0 {
		return
	}
	root := make(map[string]bool, len(rootNames))
	for _, t := range rootNames {
		if t = strings.TrimSpace(t); t != "" {
			root[t] = true
		}
	}
	fix := func(link *state.NodeLink) {
		if link == nil || link.FolderID != "" {
			return
		}
		tag := strings.TrimSpace(link.Tag)
		if tag == "" || root[tag] || reservedTargetLiteral(tag) {
			return
		}
		hits, inFile := fileTier[tag]
		if !inFile {
			hits = byFinal[tag]
		}
		if len(hits) == 1 {
			*link = hits[0]
		}
	}
	for _, ln := range merged.linked {
		n := ln.at.resolve(s)
		if n == nil {
			continue
		}
		fix(n.Detour)
		fix(n.HandshakeDetour)
		for i := range n.Hops {
			fix(&n.Hops[i])
		}
	}
}

// linkedSubscriptions — подписки результата, приехавшие этим файлом (новые и
// узнанные по URL).
func linkedSubscriptions(s *state.State, merged *mergedInfo) []*state.Source {
	var out []*state.Source
	for _, ln := range merged.linked {
		if ln.at.node >= 0 || ln.at.src < 0 || ln.at.src >= len(s.Sources) {
			continue
		}
		if src := &s.Sources[ln.at.src]; src.Kind == state.SourceKindSubscription && src.ID != "" {
			out = append(out, src)
		}
	}
	return out
}

// decode10DNS — секция dns 1.0: записи состояния копиями.
func decode10DNS(in *state.DNSOptions) *decodedDNS {
	if in == nil {
		return nil
	}
	out := &decodedDNS{
		Final:                 in.Final,
		Strategy:              in.Strategy,
		DefaultDomainResolver: in.DefaultDomainResolver,
	}
	if in.TemplateCatalog != nil {
		out.TemplateCatalog = append([]string{}, in.TemplateCatalog...)
	}
	for _, srv := range in.Servers {
		cp := state.CloneDNSServer(srv)
		if cp.Kind != state.DNSServerKindTemplate {
			// `vars` бывают только у записи шаблонного сервера (SPEC 129 Н1):
			// у другого вида ключ назван backup_unknown_field разбором, в
			// состояние он не едет (Л5 — рефлексия ключей видов не различает).
			cp.Vars = nil
		}
		out.Servers = append(out.Servers, cp)
	}
	for _, r := range in.Rules {
		out.Rules = append(out.Rules, state.CloneDNSRule(r))
	}
	return out
}

// ruleOnlyGroups10 — члены папок, у которых группа задана правилом отбора
// (`group.members_rule`, поле стороны LxBox) и явного состава нет: адрес —
// (индекс записи sources[], индекс члена nodes[]).
//
// Читается по сырому файлу: в типах лаунчера поля нет, и после разбора его
// следа не остаётся. Индексы совпадают с разобранным файлом — терпимый разбор
// снимает поля, а не элементы списков.
func ruleOnlyGroups10(data []byte) map[[2]int]bool {
	var root struct {
		Sources []struct {
			Nodes []struct {
				Kind  string `json:"kind"`
				Group *struct {
					MembersRule json.RawMessage   `json:"members_rule"`
					Members     []json.RawMessage `json:"members"`
				} `json:"group"`
			} `json:"nodes"`
		} `json:"sources"`
	}
	// Ошибку типа в чужом месте файла не считаем поводом молчать: декодер
	// дочитывает документ и после неё, а синтаксически битый файл сюда не
	// доходит (Parse отказал бы раньше).
	_ = json.Unmarshal(data, &root)
	var out map[[2]int]bool
	for i := range root.Sources {
		for j, n := range root.Sources[i].Nodes {
			g := n.Group
			if n.Kind != string(state.SourceKindAuto) || g == nil || len(g.MembersRule) == 0 ||
				strings.TrimSpace(string(g.MembersRule)) == "null" || len(g.Members) > 0 {
				continue
			}
			if out == nil {
				out = map[[2]int]bool{}
			}
			out[[2]int{i, j}] = true
		}
	}
	return out
}

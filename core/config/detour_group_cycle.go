// File detour_group_cycle.go — цикл «узел ходит через группу, в которую сам
// входит» (SPEC 077 follow-up).
//
// sanitizeNodeDetours ловит циклы ТОЛЬКО между узлами: там видна вся
// картина сразу — у каждого узла ровно одно ребро detour, и обход даёт
// ответ. Цикл через группу так не увидеть: состав группы считается позже,
// на проходе 2, когда фильтры уже применены.
//
// Между тем это ровно тот же класс ошибки, и он не гипотетический:
//
//	Proton.detour = "vpn ②"        — узел ходит через группу
//	"vpn ②".outbounds ∋ Proton     — и сам входит в её состав
//
// Ядро при старте разворачивает зависимости, упирается в кольцо и
// отвергает конфиг ЦЕЛИКОМ:
//
//	dependency[Proton] not found for outbound[proxy-out-auto]
//
// То есть пользователь остаётся без VPN, а сообщение показывает не на тот
// узел, который он трогал, а на группу, куда цикл дотянулся транзитивно, —
// найти причину по нему почти невозможно.
//
// Лечение: узел выпадает из СОСТАВА группы, но остаётся в конфиге и
// продолжает ходить своим переходом. Снять detour было бы хуже:
// пользователь задал его осознанно, и тихо отправить трафик напрямую
// значит нарушить ровно то, о чём он просил — SPEC 113-B запрещает это на
// всех уровнях. Кольцо рвётся по членству, а не по переходу; сам переход
// тут остаётся рабочим, поэтому носитель не выбрасывается (недоступная
// цель detour — другой случай, он разбирается fail-closed отдельно).
package config

import (
	"encoding/json"
	"strconv"
	"strings"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// emitDetourThroughGroupText — запасной текст записи, когда реестр не
// прочитался. Здесь, а не в emission_warning.go: чекер локали резолвит
// константы в пределах файла использования.
const emitDetourThroughGroupText = "%d node(s) left out of group %q: they dial through this very group (%s)"

// Запасные тексты двух уточнений node_detour_through_group (контракт
// 1.1.221): Направление, через которое ходят узлы, осталось без серверов.
const (
	emitDetourThroughBlockedText = "\"%s\" still goes through direction \"%s\", which is now blocked — its traffic is blocked too."
	emitDetourNowDirectText      = "\"%s\" now goes directly: direction \"%s\" has no servers left."
)

// Состояние Направления, которое осталось без серверов (контракт 1.1.221).
const (
	directionStateBlocked = "blocked"
	directionStateDirect  = "direct"
)

// emptiedDirectionStates — Направления из колец detour→группа, у которых в
// собранном составе не осталось ни одного сервера.
//
//   - blocked: сборка поставила запасной состав [block, direct] с
//     default=block (emptyDirectionFallbackJSON) — трафик блокируется;
//   - direct: в составе только direct (у proxy-out шаблона он стоит в
//     addOutbounds) — трафик идёт напрямую.
//
// Судится по выпущенному JSON селектора, а не по счётчикам прохода 2:
// состав там уже окончательный, со всеми исключениями. Только глобальные
// Направления без двойников: группа свёртки папки и `-auto` остаются на
// node_detour_through_group.
func emptiedDirectionStates(cycles []DetourCycle, parserConfig *ParserConfig, selectorJSONs []string, opts DirectionBuildOptions) map[string]string {
	if len(cycles) == 0 || parserConfig == nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, c := range cycles {
		wanted[c.Group] = true
	}
	directions := map[string]bool{}
	for _, d := range parserConfig.ParserConfig.Outbounds {
		if d.TwinOf == "" && wanted[d.Tag] {
			directions[d.Tag] = true
		}
	}
	if len(directions) == 0 {
		return nil
	}
	states := map[string]string{}
	for _, raw := range selectorJSONs {
		sel, ok := parseEmittedSelector(raw)
		if !ok || !directions[sel.Tag] {
			continue
		}
		if st := selectorEmptyState(sel, opts); st != "" {
			states[sel.Tag] = st
		}
	}
	return states
}

type emittedSelector struct {
	Tag       string   `json:"tag"`
	Default   string   `json:"default"`
	Outbounds []string `json:"outbounds"`
}

// parseEmittedSelector разбирает строку прохода 3: необязательная строка
// комментария, тело, запятая в конце.
func parseEmittedSelector(raw string) (emittedSelector, bool) {
	var sel emittedSelector
	body := strings.TrimSpace(raw)
	if strings.HasPrefix(body, "//") {
		nl := strings.IndexByte(body, '\n')
		if nl < 0 {
			return sel, false
		}
		body = strings.TrimSpace(body[nl+1:])
	}
	body = strings.TrimSuffix(body, ",")
	if err := json.Unmarshal([]byte(body), &sel); err != nil {
		return sel, false
	}
	return sel, true
}

func selectorEmptyState(sel emittedSelector, opts DirectionBuildOptions) string {
	if len(sel.Outbounds) == 0 {
		return ""
	}
	onlyStubs, onlyDirect := true, true
	for _, t := range sel.Outbounds {
		isBlock := opts.BlockTag != "" && t == opts.BlockTag
		isDirect := opts.DirectTag != "" && t == opts.DirectTag
		if !isBlock && !isDirect {
			onlyStubs = false
		}
		if !isDirect {
			onlyDirect = false
		}
	}
	switch {
	case onlyStubs && opts.BlockTag != "" && sel.Default == opts.BlockTag:
		return directionStateBlocked
	case onlyDirect:
		return directionStateDirect
	}
	return ""
}

// nodeDetourTarget — цель detour узла. Пусто, если её нет.
func nodeDetourTarget(n *ParsedNode) string {
	if n == nil || n.Outbound == nil {
		return ""
	}
	d, _ := n.Outbound["detour"].(string)
	return strings.TrimSpace(d)
}

// dropNodesDetouringThroughGroup убирает из отобранного состава узлы,
// которые ходят через эту же группу.
//
// Вторым значением возвращает выброшенные узлы: пользователь задал detour и
// вправе знать, почему узел не появился в группе, — а чтобы сказать ему это
// в отчёте с адресом, нужен не только тег, но и источник узла.
func dropNodesDetouringThroughGroup(nodes []*ParsedNode, groupTag string) ([]*ParsedNode, []*ParsedNode) {
	if groupTag == "" {
		return nodes, nil
	}
	// Сначала считаем, есть ли что выбрасывать: у подавляющего большинства
	// групп таких узлов нет, и вход возвращается как есть.
	cyclic := 0
	for _, n := range nodes {
		if nodeDetourTarget(n) == groupTag {
			cyclic++
		}
	}
	if cyclic == 0 {
		return nodes, nil
	}
	out := make([]*ParsedNode, 0, len(nodes))
	dropped := make([]*ParsedNode, 0, cyclic)
	for _, n := range nodes {
		if nodeDetourTarget(n) == groupTag {
			debuglog.WarnLog("detour: node %q dials through %q and therefore is not among its members "+
				"(otherwise the core will not start: dependency ring)", n.Tag, groupTag)
			dropped = append(dropped, n)
			continue
		}
		out = append(out, n)
	}
	return out, dropped
}

// detourCycleWarnings — узлы, не взятые в состав группы, через которую ходят,
// в форме предупреждения эмиссии с кодом node_detour_through_group.
//
// До этой записи выброс жил одним WARN в логе, а в Мастере выглядел как
// «фильтр не сработал»: пользователь ставит у Направления фильтр, видит в
// нём половину узлов и идёт чинить регулярку — притом что регулярка цела, а
// узлы ходят через само Направление (detour подписки). Адресат — источник
// узла: чинить это у источника (снять его detour на эту группу) или у
// Направления (не брать такие узлы), и строка Sources встаёт с пометкой у
// виновника, как у остальных деградаций эмиссии.
//
// Одна запись на пару (источник, группа), а не на узел: detour чаще всего
// задан у источника целиком, и подписка на полсотни узлов дала бы полсотни
// одинаковых строк — шум, а не сообщение. Узлы без источника (ручной
// outbound шаблона) собираются в свою запись без адреса.
//
// Направление, оставшееся без серверов (states), получает вместо
// node_detour_through_group правдивый код (контракт 1.1.221): прежний пункт
// fix «делать ничего не нужно, узлы работают» там ложен — трафик узлов
// заблокирован или идёт напрямую.
func detourCycleWarnings(cycles []DetourCycle, proxies []ProxySource, states map[string]string) []EmissionWarning {
	if len(cycles) == 0 {
		return nil
	}
	type key struct {
		source int
		group  string
	}
	order := make([]key, 0, 4)
	tags := make(map[key][]string, 4)
	for _, c := range cycles {
		k := key{source: c.SourceIndex, group: c.Group}
		if _, seen := tags[k]; !seen {
			order = append(order, k)
		}
		tags[k] = append(tags[k], c.Node)
	}
	out := make([]EmissionWarning, 0, len(order))
	for _, k := range order {
		list := tags[k]
		var w EmissionWarning
		switch states[k.group] {
		case directionStateBlocked, directionStateDirect:
			names := detourMissingNodeList(list)
			code, fallback := codeNodeDetourThroughBlockedDirection, locale.Tf(emitDetourThroughBlockedText, names, k.group)
			if states[k.group] == directionStateDirect {
				code, fallback = codeNodeDetourDirectionNowDirect, locale.Tf(emitDetourNowDirectText, names, k.group)
			}
			params := map[string]string{
				"direction": k.group,
				"count":     strconv.Itoa(len(list)),
				"tags":      names,
			}
			w = EmissionWarning{
				Text:         registryWarningText(code, params, fallback),
				DirectionTag: k.group,
				Code:         code,
				Params:       params,
			}
		default:
			params := map[string]string{
				"group": k.group,
				"count": strconv.Itoa(len(list)),
				"tags":  detourMissingNodeList(list),
			}
			w = EmissionWarning{
				Text: registryWarningText(codeNodeDetourThroughGroup, params,
					locale.Tf(emitDetourThroughGroupText, len(list), k.group, detourMissingNodeList(list))),
				DirectionTag: k.group,
				Code:         codeNodeDetourThroughGroup,
				Params:       params,
			}
		}
		if k.source != UnsetSourceIndex && k.source >= 0 && k.source < len(proxies) {
			ps := proxies[k.source]
			w.SourceID = strings.TrimSpace(ps.ID)
			w.SourceLabel = sourceDisplayName(ps, k.source)
		}
		out = append(out, w)
	}
	return out
}

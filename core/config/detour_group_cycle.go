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
	emitDetourThroughBlockedText = "%s: through direction \"%s\", which is now blocked — the traffic is blocked too."
	emitDetourNowDirectText      = "%s: now directly — direction \"%s\" has no servers left."
)

// Состояние Направления, которое осталось без серверов (контракт 1.1.221).
const (
	directionStateBlocked = "blocked"
	directionStateDirect  = "direct"
)

// emptiedDirectionStates — Направления, у которых в собранном составе не
// осталось ни одного сервера, по любой причине (контракт 1.1.224): фильтр
// никого не отобрал, отобранные вынуты из состава (ходят через само
// Направление), или то и другое.
//
//   - blocked: трафик идёт в block — запасной состав [block, direct] с
//     default=block (emptyDirectionFallbackJSON) или block первой опцией;
//   - direct: трафик идёт в direct (у proxy-out шаблона он стоит в
//     addOutbounds).
//
// Судится по выпущенному JSON селектора, а не по счётчикам прохода 2:
// состав там уже окончательный, со всеми исключениями. Только глобальные
// Направления без двойников: группа свёртки папки и `-auto` остаются на
// node_detour_through_group. Записи о Направлении появляются, только если
// через него кто-то ходит (emptiedDirectionRiders) или из него вынуты узлы;
// пустое Направление без таких узлов остаётся на строке про фильтр.
func emptiedDirectionStates(parserConfig *ParserConfig, selectorJSONs []string, opts DirectionBuildOptions) map[string]string {
	if parserConfig == nil {
		return nil
	}
	directions := map[string]bool{}
	for _, d := range parserConfig.ParserConfig.Outbounds {
		if d.TwinOf == "" {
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

// leadsOnlyIntoEmptied — опустевшие Направления, в которые ведёт тег t, и
// true, если других путей нет: t — само такое Направление либо группа, в
// составе которой (вглубь) только они. Группа, где есть хоть что-то живое
// (сервер, заглушка, другое Направление), — false: трафик узла может идти
// туда, и «blocked too» / «goes directly» про него было бы ложью.
func leadsOnlyIntoEmptied(t string, states map[string]string, members map[string][]string, visiting map[string]bool) ([]string, bool) {
	if states[t] != "" {
		return []string{t}, true
	}
	list, isGroup := members[t]
	if !isGroup || len(list) == 0 || visiting[t] {
		return nil, false
	}
	visiting[t] = true
	defer delete(visiting, t)
	var out []string
	for _, m := range list {
		r, ok := leadsOnlyIntoEmptied(m, states, members, visiting)
		if !ok {
			return nil, false
		}
		for _, dir := range r {
			dup := false
			for _, x := range out {
				if x == dir {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, dir)
			}
		}
	}
	return out, true
}

type emittedSelector struct {
	Tag       string   `json:"tag"`
	Type      string   `json:"type"`
	Default   string   `json:"default"`
	Detour    string   `json:"detour"`
	Outbounds []string `json:"outbounds"`
}

// emptiedDirectionRiders — все узлы, чей detour в собранных записях ведёт в
// Направление из states (контракт 1.1.222): сама цель, либо группа, в
// составе которой (вглубь) нет ничего живого, кроме таких Направлений. Не только вынутые из состава:
// трафик узла, который в Направление и не входил, блокируется или идёт
// напрямую точно так же. Узел без detour (снят резолвом ссылок) сюда не
// попадает — он назван в detour_unavailable. Двойник `-auto` опустевшего
// Направления не выпускается, поэтому через него не ведёт ничто.
//
// emitted — строки outbounds и endpoints прохода 3 (узлы, группы узлов,
// селекторы); источник узла — по тегу в nodes. Group в ответе — тег
// Направления; узел, ведущий в два таких Направления, даёт две записи.
func emptiedDirectionRiders(states map[string]string, emitted []string, nodes []*ParsedNode) []DetourCycle {
	if len(states) == 0 {
		return nil
	}
	entries := make([]emittedSelector, 0, len(emitted))
	members := make(map[string][]string, len(emitted))
	for _, raw := range emitted {
		e, ok := parseEmittedSelector(raw)
		if !ok || e.Tag == "" {
			continue
		}
		entries = append(entries, e)
		if e.Type == "selector" || e.Type == "urltest" {
			members[e.Tag] = e.Outbounds
		}
	}
	sourceOf := make(map[string]int, len(nodes))
	for _, n := range nodes {
		if n != nil && n.Tag != "" {
			if _, seen := sourceOf[n.Tag]; !seen {
				sourceOf[n.Tag] = n.SourceIndex
			}
		}
	}
	var out []DetourCycle
	for _, e := range entries {
		d := strings.TrimSpace(e.Detour)
		if d == "" {
			continue
		}
		reached, ok := leadsOnlyIntoEmptied(d, states, members, map[string]bool{})
		if !ok {
			continue
		}
		src, known := sourceOf[e.Tag]
		if !known {
			src = UnsetSourceIndex
		}
		for _, dir := range reached {
			out = append(out, DetourCycle{Node: e.Tag, Group: dir, SourceIndex: src})
		}
	}
	return out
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

// selectorEmptyState — куда идёт трафик Направления, в котором из
// выбираемого остались одни заглушки (block / direct): по default, а без
// него (или вне состава) — по первой опции, как у ядра. Направление с
// любым другим участником — "".
func selectorEmptyState(sel emittedSelector, opts DirectionBuildOptions) string {
	if len(sel.Outbounds) == 0 {
		return ""
	}
	isBlock := func(t string) bool { return opts.BlockTag != "" && t == opts.BlockTag }
	isDirect := func(t string) bool { return opts.DirectTag != "" && t == opts.DirectTag }
	effective := sel.Outbounds[0]
	for _, t := range sel.Outbounds {
		if !isBlock(t) && !isDirect(t) {
			return ""
		}
		if t == sel.Default {
			effective = t
		}
	}
	if isBlock(effective) {
		return directionStateBlocked
	}
	return directionStateDirect
}

// nodeDetourTarget — узел, через который ходит или открывается n: цель detour,
// а без него — handshake_detour (вместе они не бывают, пара снимает узел).
// Пусто, если её нет. Для колец оба ребра одинаковы: ядро отвергает и то, и
// другое.
func nodeDetourTarget(n *ParsedNode) string {
	if n == nil || n.Outbound == nil {
		return ""
	}
	for _, key := range []string{buildDetourField, buildHandshakeDetourField} {
		if d, _ := n.Outbound[key].(string); strings.TrimSpace(d) != "" {
			return strings.TrimSpace(d)
		}
	}
	return ""
}

// dialsThroughGroup — ходит ли узел через группу или открывается через неё, в том
// числе через помощника, который сам ходит через эту группу.
func dialsThroughGroup(n *ParsedNode, groupTag string) bool {
	if nodeDetourTarget(n) == groupTag {
		return true
	}
	if n != nil {
		for _, t := range n.HandshakePath {
			if t == groupTag {
				return true
			}
		}
	}
	return false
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
		if dialsThroughGroup(n, groupTag) {
			cyclic++
		}
	}
	if cyclic == 0 {
		return nodes, nil
	}
	out := make([]*ParsedNode, 0, len(nodes))
	dropped := make([]*ParsedNode, 0, cyclic)
	for _, n := range nodes {
		if dialsThroughGroup(n, groupTag) {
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
// заблокирован или идёт напрямую. Запись такого Направления называет ВСЕ
// узлы источника, что через него ходят (riders, контракт 1.1.222), а не
// только вынутые из состава; источник, у которого вынутых нет, получает
// свою запись. Порядок — сперва пары из cycles, как раньше.
func detourCycleWarnings(cycles []DetourCycle, proxies []ProxySource, states map[string]string, riders []DetourCycle) []EmissionWarning {
	if len(cycles) == 0 {
		return nil
	}
	type key struct {
		source int
		group  string
		// opens — узлы, которые через группу только открываются
		// (handshake_detour): их трафик опустевшее Направление не ведёт.
		opens bool
	}
	order := make([]key, 0, 4)
	tags := make(map[key][]string, 4)
	for _, c := range cycles {
		k := key{source: c.SourceIndex, group: c.Group, opens: c.Opens && states[c.Group] != ""}
		if _, seen := tags[k]; !seen {
			order = append(order, k)
		}
		tags[k] = append(tags[k], c.Node)
	}
	for _, r := range riders {
		if states[r.Group] == "" {
			continue
		}
		k := key{source: r.SourceIndex, group: r.Group}
		list, seen := tags[k]
		if !seen {
			order = append(order, k)
		}
		dup := false
		for _, t := range list {
			if t == r.Node {
				dup = true
				break
			}
		}
		if !dup {
			tags[k] = append(list, r.Node)
		}
	}
	out := make([]EmissionWarning, 0, len(order))
	for _, k := range order {
		list := tags[k]
		var w EmissionWarning
		state := states[k.group]
		if k.opens {
			state = ""
		}
		switch state {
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

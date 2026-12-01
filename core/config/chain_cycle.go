// File chain_cycle.go — цикл «группа содержит цепочку, которая через эту
// группу идёт» (SPEC 110, T9).
//
// В первой редакции ТЗ цепочка была Направлением, и циклы были невозможны
// по построению: `include` разрешён только на записи, стоящие ВЫШЕ по
// списку. Когда цепочка стала источником, то есть узлом, это свойство
// исчезло — а сценарий, который его ломает, самый частый из всех:
//
//	цепочка «через Германию наружу» = [proxy-out, exit-node]
//	proxy-out — Направление с фильтром «все узлы» → ловит и саму цепочку
//	⇒ proxy-out содержит цепочку, которая идёт через proxy-out
//
// Ядро на таком не падает — оно разворачивает позицию в тот outbound,
// который группа выбрала в данный момент, — но пользователь получает
// маршрут, которого не задумывал: выбрав цепочку внутри proxy-out, он
// замыкает трафик на неё же. Плюс подменяет смысл самой цепочки: «через
// Германию» превращается в «через то, что сейчас выбрано, а выбрано может
// быть это же».
//
// Поэтому цепочка не попадает в состав Направления, через которое проходит.
// Транзитивно: цепочка → цепочка → Направление считается тем же случаем.
package config

import (
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// emitGroupThroughDirText — запасной текст записи group_cycle_through_direction
// (SPEC 198), когда реестр не дал своего.
const emitGroupThroughDirText = "group %q is not offered in Direction %q: it links to this Direction"

// chainHopsByTag — карта «тег цепочки → её позиции», по узлам пула.
//
// Строится по узлам, а не по источникам: к этому моменту цепочки уже
// разрешены в узлы, и только у узла тег окончателен.
func chainHopsByTag(allNodes []*ParsedNode) map[string][]string {
	var out map[string][]string
	for _, n := range allNodes {
		if n == nil || n.Scheme != "chain" || n.Outbound == nil {
			continue
		}
		raw, ok := n.Outbound["outbounds"].([]interface{})
		if !ok {
			continue
		}
		hops := make([]string, 0, len(raw))
		for _, h := range raw {
			if s, ok := h.(string); ok {
				hops = append(hops, s)
			}
		}
		if out == nil {
			out = make(map[string][]string, 4)
		}
		out[n.Tag] = hops
	}
	return out
}

// passEdgesByTag — карта «тег → куда через него уходит трафик» для проверки
// колец (SPEC 198): позиции цепочек, члены узлов-групп и detour узлов.
//
// Обобщение chainHopsByTag: с ручными группами кольцо замыкается не только
// цепочкой. extra — рёбра, которых у узлов нет: состав Направлений (их опции
// и отобранные фильтром группы и цепочки); может быть nil.
func passEdgesByTag(allNodes []*ParsedNode, extra ...map[string][]string) map[string][]string {
	out := chainHopsByTag(allNodes)
	if out == nil {
		out = make(map[string][]string, 4)
	}
	for _, n := range allNodes {
		if n == nil || n.Tag == "" || n.Outbound == nil {
			continue
		}
		if n.Scheme == configtypes.SchemeGroup {
			if members := groupMemberTags(n); len(members) > 0 {
				out[n.Tag] = members
			}
			continue
		}
		if n.Scheme == "chain" {
			continue
		}
		if target, _ := n.Outbound[buildDetourField].(string); target != "" {
			out[n.Tag] = []string{target}
		}
	}
	for _, m := range extra {
		for tag, to := range m {
			out[tag] = append(out[tag], to...)
		}
	}
	return out
}

// chainPassesThrough — проходит ли цепочка chainTag через тег target.
//
// Транзитивно через вложенные цепочки. seen защищает от зацикливания на
// испорченных данных: ResolveChainSources циклов не создаёт, но эта функция
// не должна зависеть от чужих инвариантов, чтобы не подвесить сборку.
func chainPassesThrough(chainTag, target string, hopsByTag map[string][]string, seen map[string]bool) bool {
	if seen[chainTag] {
		return false
	}
	seen[chainTag] = true
	for _, hop := range hopsByTag[chainTag] {
		if hop == target {
			return true
		}
		if _, nested := hopsByTag[hop]; nested {
			if chainPassesThrough(hop, target, hopsByTag, seen) {
				return true
			}
		}
	}
	return false
}

// dropChainsThroughDirection убирает из отобранного состава цепочки,
// проходящие через это же Направление (T9).
//
// Вызывается после фильтра: фильтр Направления не знает, что такое цепочка,
// и знать не должен — «все узлы» обязано означать все узлы.
//
// Вторым значением возвращает теги выброшенных цепочек: это предупреждение
// пользователю (`chain_cycle_through_direction`), а не внутренняя деталь —
// он собрал маршрут и вправе знать, почему тот не появился в группе.
func dropChainsThroughDirection(nodes []*ParsedNode, directionTag string, hopsByTag map[string][]string) ([]*ParsedNode, []string) {
	if directionTag == "" || len(hopsByTag) == 0 {
		return nodes, nil
	}
	// Сначала считаем, есть ли что выбрасывать: без цепочек в составе (а
	// это подавляющее большинство Направлений) вход возвращается как есть,
	// и конфиги без цепочек собираются байт-в-байт как раньше.
	cyclic := make(map[string]bool, 2)
	for _, n := range nodes {
		// SPEC 198: узел-группа — тот же случай: её член может вести обратно
		// в это Направление.
		if n == nil || (n.Scheme != "chain" && n.Scheme != configtypes.SchemeGroup) || cyclic[n.Tag] {
			continue
		}
		if chainPassesThrough(n.Tag, directionTag, hopsByTag, make(map[string]bool, 4)) {
			cyclic[n.Tag] = true
		}
	}
	if len(cyclic) == 0 {
		return nodes, nil
	}
	out := make([]*ParsedNode, 0, len(nodes))
	var dropped []string
	for _, n := range nodes {
		if n != nil && cyclic[n.Tag] {
			debuglog.WarnLog("chain: %s %q is not among %q members — it passes through it",
				n.Scheme, n.Tag, directionTag)
			dropped = append(dropped, n.Tag)
			continue
		}
		out = append(out, n)
	}
	return out, dropped
}

// chainCycleWarnings — цепочки, не взятые в состав Направления (T9), в форме
// предупреждения эмиссии с кодом chain_cycle_through_direction: адресат —
// Направление, в отчёт сборки они едут вместе с прочими деградациями.
func chainCycleWarnings(cycles []ChainCycle) []EmissionWarning {
	if len(cycles) == 0 {
		return nil
	}
	out := make([]EmissionWarning, 0, len(cycles))
	for _, c := range cycles {
		if c.Group {
			// SPEC 198: группа со ссылкой на это Направление в его состав не
			// идёт — и об этом говорится, а не молчится.
			params := map[string]string{"group": c.Chain, "direction": c.Direction}
			out = append(out, EmissionWarning{
				Text: registryWarningText(codeGroupCycleThroughDirection, params,
					locale.Tf(emitGroupThroughDirText, c.Chain, c.Direction)),
				DirectionTag: c.Direction,
				Code:         codeGroupCycleThroughDirection,
				Params:       params,
			})
			continue
		}
		params := map[string]string{"chain": c.Chain, "direction": c.Direction}
		out = append(out, EmissionWarning{
			Text: registryWarningText(codeChainCycleThroughDirection, params,
				codeChainCycleThroughDirection+": "+c.Chain+" → "+c.Direction),
			DirectionTag: c.Direction,
			Code:         codeChainCycleThroughDirection,
			Params:       params,
		})
	}
	return out
}

// File target_not_root.go — цель правила или detour DNS-сервера, которая в
// собранном конфиге оказалась узлом подписки (SPEC 205, паритет с L×Box 790;
// решение ai PM 03.12.2026).
//
// Пикер целей предлагает Направления, литералы, корневые узлы и серверы папок
// (§13). Если цель всё же совпала с тегом другого узла контейнера, это
// перехват: источник выше выпустил узел с тем же тегом, и сервер получил
// суффикс коллизии («NL» → «NL-2»), — либо такая цель пришла импортом. Сервер
// папки, чей тег носит ещё один свой сервер, снимается так же: по тегу не
// понять, который из двух выбран. Решение владельца 03.12.2026: «вообще узлы подписки
// под запретом» — правило снимается из конфига, DNS-сервер с таким detour
// выпадает (как при пропавшей цели), запись rule_target_not_root; в
// настройках правило остаётся. Резервирования тегов нет.
package build

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/internal/debuglog"
)

// TargetNotRoot — правило (Rule — его имя) или DNS-сервер (Rule — его тег),
// чья цель Target — узел подписки или сервер
// папки с тёзкой.
type TargetNotRoot struct {
	Rule   string
	Target string
	// DNS — запись о DNS-сервере (detour), а не о правиле маршрута.
	DNS bool
}

// containerNodeTags — финальные теги узлов подписок и папок по кэшу, целью
// правила не годные.
func containerNodeTags(cache *ParsedCache) map[string]bool {
	if cache == nil || len(cache.NodeOrigins) == 0 {
		return nil
	}
	out := map[string]bool{}
	for tag, o := range cache.NodeOrigins {
		if o.Container && !o.RuleTarget {
			out[tag] = true
		}
	}
	return out
}

// dropRouteTargetsNotRoot снимает правила маршрута, чья цель — узел
// контейнера, и возвращает маршрут, имена и группы оставшихся правил (по
// индексу, как у CleanDanglingOutboundsInRouteRules) и записи о снятых.
// Часть правила из нескольких частей (groups[i] != 0, контракт 1.1.215)
// снимает всю группу одной записью. Маршрут не разбирается — возвращается
// как есть.
func dropRouteTargetsNotRoot(routeRaw json.RawMessage, names []string, groups []int, container map[string]bool) (json.RawMessage, []string, []int, []TargetNotRoot) {
	if len(container) == 0 || len(routeRaw) == 0 {
		return routeRaw, names, groups, nil
	}
	var route map[string]interface{}
	if json.Unmarshal(routeRaw, &route) != nil {
		return routeRaw, names, groups, nil
	}
	rules, _ := route["rules"].([]interface{})
	target := func(item interface{}) string {
		m, _ := item.(map[string]interface{})
		ob, _ := m["outbound"].(string)
		if ob == "" || !container[ob] {
			return ""
		}
		return ob
	}
	badGroup := map[int]string{}
	for i, item := range rules {
		if g := groupAt(groups, i); g != 0 {
			if ob := target(item); ob != "" {
				if _, seen := badGroup[g]; !seen {
					badGroup[g] = ob
				}
			}
		}
	}
	var out []TargetNotRoot
	kept := make([]interface{}, 0, len(rules))
	keptNames := make([]string, 0, len(names))
	keptGroups := make([]int, 0, len(groups))
	reported := map[int]bool{}
	for i, item := range rules {
		name := ""
		if i < len(names) {
			name = names[i]
		}
		g := groupAt(groups, i)
		ob := target(item)
		if g != 0 {
			if gob, bad := badGroup[g]; bad {
				if !reported[g] {
					reported[g] = true
					label := routeRuleLabel(name, i)
					debuglog.WarnLog("build: route.rules: %s: target %q is a subscription node or an ambiguous folder node → rule dropped (rule_target_not_root)", label, gob)
					out = append(out, TargetNotRoot{Rule: label, Target: gob})
				}
				continue
			}
		}
		if ob == "" {
			kept = append(kept, item)
			keptNames = append(keptNames, name)
			keptGroups = append(keptGroups, g)
			continue
		}
		label := routeRuleLabel(name, i)
		debuglog.WarnLog("build: route.rules: %s: target %q is a subscription node or an ambiguous folder node → rule dropped (rule_target_not_root)", label, ob)
		out = append(out, TargetNotRoot{Rule: label, Target: ob})
	}
	if len(out) == 0 {
		return routeRaw, names, groups, nil
	}
	if len(kept) > 0 {
		route["rules"] = kept
	} else {
		delete(route, "rules")
	}
	res, err := json.MarshalIndent(route, "", "  ")
	if err != nil {
		return routeRaw, names, groups, nil
	}
	return res, keptNames, keptGroups, out
}

// groupAt — группа правила по позиции; за концом списка — 0.
func groupAt(groups []int, i int) int {
	if i < len(groups) {
		return groups[i]
	}
	return 0
}

// routeRuleLabel — имя правила для записи о снятом; безымянное — по позиции.
func routeRuleLabel(name string, i int) string {
	if label := strings.TrimSpace(name); label != "" {
		return label
	}
	return fmt.Sprintf("Route rule #%d", i)
}

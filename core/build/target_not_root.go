// File target_not_root.go — цель правила или detour DNS-сервера, которая в
// собранном конфиге оказалась узлом подписки или папки (SPEC 205, паритет с
// L×Box 790; решение ai PM 03.12.2026).
//
// Пикер целей предлагает только Направления, литералы и корневые узлы
// (их финальный тег равен сырому). Если цель всё же совпала с тегом узла
// контейнера, это перехват: источник выше выпустил узел с тем же тегом, и
// корневой сервер получил суффикс коллизии («NL» → «NL-2»), — либо такая
// цель пришла импортом. Решение владельца 03.12.2026: «вообще узлы подписки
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
// чья цель Target — узел подписки или папки.
type TargetNotRoot struct {
	Rule   string
	Target string
	// DNS — запись о DNS-сервере (detour), а не о правиле маршрута.
	DNS bool
}

// containerNodeTags — финальные теги узлов подписок и папок по кэшу.
func containerNodeTags(cache *ParsedCache) map[string]bool {
	if cache == nil || len(cache.NodeOrigins) == 0 {
		return nil
	}
	out := map[string]bool{}
	for tag, o := range cache.NodeOrigins {
		if o.Container {
			out[tag] = true
		}
	}
	return out
}

// dropRouteTargetsNotRoot снимает правила маршрута, чья цель — узел
// контейнера, и возвращает маршрут, имена оставшихся правил (по индексу, как
// у CleanDanglingOutboundsInRouteRules) и записи о снятых. Маршрут не
// разбирается — возвращается как есть.
func dropRouteTargetsNotRoot(routeRaw json.RawMessage, names []string, container map[string]bool) (json.RawMessage, []string, []TargetNotRoot) {
	if len(container) == 0 || len(routeRaw) == 0 {
		return routeRaw, names, nil
	}
	var route map[string]interface{}
	if json.Unmarshal(routeRaw, &route) != nil {
		return routeRaw, names, nil
	}
	rules, _ := route["rules"].([]interface{})
	var out []TargetNotRoot
	kept := make([]interface{}, 0, len(rules))
	keptNames := make([]string, 0, len(names))
	for i, item := range rules {
		name := ""
		if i < len(names) {
			name = names[i]
		}
		m, _ := item.(map[string]interface{})
		ob, _ := m["outbound"].(string)
		if ob == "" || !container[ob] {
			kept = append(kept, item)
			keptNames = append(keptNames, name)
			continue
		}
		label := strings.TrimSpace(name)
		if label == "" {
			label = fmt.Sprintf("Route rule #%d", i)
		}
		debuglog.WarnLog("build: route.rules: %s: target %q is a subscription or folder node → rule dropped (rule_target_not_root)", label, ob)
		out = append(out, TargetNotRoot{Rule: label, Target: ob})
	}
	if len(out) == 0 {
		return routeRaw, names, nil
	}
	if len(kept) > 0 {
		route["rules"] = kept
	} else {
		delete(route, "rules")
	}
	res, err := json.MarshalIndent(route, "", "  ")
	if err != nil {
		return routeRaw, names, nil
	}
	return res, keptNames, out
}

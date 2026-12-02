// File target_not_root.go — цель правила или detour DNS-сервера, которая в
// собранном конфиге оказалась узлом подписки или папки (SPEC 205, паритет с
// L×Box 790; решение ai PM 03.12.2026).
//
// Пикер целей предлагает только Направления, литералы и корневые узлы
// (их финальный тег равен сырому). Если цель всё же совпала с тегом узла
// контейнера, это перехват: источник выше выпустил узел с тем же тегом, и
// корневой сервер получил суффикс коллизии («NL» → «NL-2»), — либо такая
// цель пришла импортом. Правило и сервер не снимаются (тег в конфиге есть,
// ядро стартует), сборка только предупреждает: трафик молча ушёл бы на
// чужой узел. Резервирования тегов нет — решение PM.
package build

import (
	"encoding/json"
	"fmt"
	"strings"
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

// routeTargetsNotRoot — правила маршрута с целью-узлом контейнера. names — по
// индексу правила (как у CleanDanglingOutboundsInRouteRules).
func routeTargetsNotRoot(routeRaw json.RawMessage, names []string, container map[string]bool) []TargetNotRoot {
	if len(container) == 0 || len(routeRaw) == 0 {
		return nil
	}
	var route struct {
		Rules []map[string]interface{} `json:"rules"`
	}
	if json.Unmarshal(routeRaw, &route) != nil {
		return nil
	}
	var out []TargetNotRoot
	for i, r := range route.Rules {
		ob, _ := r["outbound"].(string)
		if ob == "" || !container[ob] {
			continue
		}
		name := ""
		if i < len(names) {
			name = strings.TrimSpace(names[i])
		}
		if name == "" {
			name = fmt.Sprintf("Route rule #%d", i)
		}
		out = append(out, TargetNotRoot{Rule: name, Target: ob})
	}
	return out
}

// dnsTargetsNotRoot — DNS-серверы собранного конфига с detour на узел
// контейнера.
func dnsTargetsNotRoot(configJSON []byte, container map[string]bool) []TargetNotRoot {
	if len(container) == 0 {
		return nil
	}
	var cfg struct {
		DNS struct {
			Servers []map[string]interface{} `json:"servers"`
		} `json:"dns"`
	}
	if json.Unmarshal(configJSON, &cfg) != nil {
		return nil
	}
	var out []TargetNotRoot
	for _, s := range cfg.DNS.Servers {
		d, _ := s["detour"].(string)
		if d == "" || !container[d] {
			continue
		}
		tag, _ := s["tag"].(string)
		out = append(out, TargetNotRoot{Rule: tag, Target: d, DNS: true})
	}
	return out
}

// File route_losses.go — ссылки маршрута и DNS на тег, которого нет в
// собранном конфиге (SPEC 204; как в L×Box, задача 784).
//
// Решение владельца 02.12.2026 («как в lxbox, сделать до паритета»):
//
//   - правило маршрута с такой целью снимается и получает запись
//     `rule_target_missing` (контракт 1.1.194) — прежний увод на route.final
//     молча менял маршрут трафика. Исключение — группа, которую сборка
//     собиралась выпустить, но не написала: правило уводится на route.final
//     (CleanDanglingOutboundsInRouteRules);
//   - route.final на такой тег или на узел подписки (как цель правила,
//     target_not_root.go) переводится на vpn-1, если vpn-1 в конфиге есть
//     (healRouteFinal); без vpn-1 остаётся как есть;
//   - DNS-сервер с таким detour выпадает (вторая линия fail-closed, SPEC 129
//     Н10) — здесь только итог для отчёта.
//
// Итог уходит в build.Result, вызывающий кладёт его в отчёт сборки («Итог»).
package build

import (
	"encoding/json"

	"singbox-launcher/internal/debuglog"
)

// RouteFinalFallbackTag — куда уходит route.final на тег, которого нет в
// конфиге (как в L×Box).
const RouteFinalFallbackTag = "vpn-1"

// DNSDetourMissing — DNS-сервер, выпавший из-за detour на тег, которого нет
// в собранном конфиге.
type DNSDetourMissing struct {
	Server string
	Detour string
}

// routeLosses — накопитель одной сборки. Методы безопасны на nil: сборка,
// собранная не через buildOrderedSections (тесты секций), накопителя не
// заводит.
type routeLosses struct {
	rules        []RuleTargetMissing
	finalMissing string
	// finalNotRoot — finalMissing в конфиге есть, но это узел подписки или
	// сервер папки с тёзкой.
	finalNotRoot  bool
	dnsDetours    []DNSDetourMissing
	droppedGroups []string
	// notRoot — правила с целью-узлом подписки или папки (SPEC 205).
	notRoot []TargetNotRoot
}

func (r *routeLosses) noteRules(list []RuleTargetMissing) {
	if r != nil {
		r.rules = append(r.rules, list...)
	}
}

func (r *routeLosses) droppedGroupSet() map[string]bool {
	if r == nil || len(r.droppedGroups) == 0 {
		return nil
	}
	set := make(map[string]bool, len(r.droppedGroups))
	for _, t := range r.droppedGroups {
		set[t] = true
	}
	return set
}

// finalTargetLost — route.final не ведёт на годную цель: тега нет в finalTags
// или это узел контейнера (containerNodeTags). Sentinel-литералы годны.
func finalTargetLost(final string, finalTags, container map[string]bool) bool {
	if final == "" || outboundSentinelLiterals[final] {
		return false
	}
	return !finalTags[final] || container[final]
}

// healedFinal — чем станет route.final в конфиге с finalTags: он сам, vpn-1
// вместо пропавшего или он же, если и vpn-1 нет.
func healedFinal(final string, finalTags, container map[string]bool) string {
	if !finalTargetLost(final, finalTags, container) || finalTargetLost(RouteFinalFallbackTag, finalTags, container) {
		return final
	}
	return RouteFinalFallbackTag
}

// healRouteFinal переводит route.final на vpn-1, если final указывает на тег,
// которого нет в finalTags, или на узел контейнера, а vpn-1 есть. Без vpn-1
// ссылка остаётся: несуществующий тег отвергнет проверка конфига ядром, как у
// L×Box валидатор; на узел подписки трафик пойдёт, как выбрано.
func healRouteFinal(routeRaw json.RawMessage, finalTags, container map[string]bool, losses *routeLosses) json.RawMessage {
	final := extractRouteFinal(routeRaw)
	if !finalTargetLost(final, finalTags, container) {
		return routeRaw
	}
	healed := healedFinal(final, finalTags, container)
	if healed == final {
		debuglog.WarnLog("build: route.final %q is not a usable target and %s is not in the config either — left as is",
			final, RouteFinalFallbackTag)
		return routeRaw
	}
	var route map[string]interface{}
	if err := json.Unmarshal(routeRaw, &route); err != nil {
		return routeRaw
	}
	route["final"] = healed
	out, err := json.MarshalIndent(route, "", "  ")
	if err != nil {
		return routeRaw
	}
	debuglog.WarnLog("build: route.final %q is not a usable target → switched to %s", final, RouteFinalFallbackTag)
	if losses != nil {
		losses.finalMissing, losses.finalNotRoot = final, finalTags[final]
	}
	return out
}

// groupOutboundTags — теги групп (selector, urltest), которые конфиг
// собирается выпустить: из шаблона и из кэша узлов. Сравнение с множеством
// финальных тегов после граф-санитайзера даёт группы, которые сборка не
// написала.
func groupOutboundTags(cache *ParsedCache, cfg map[string]json.RawMessage) map[string]bool {
	out := make(map[string]bool)
	add := func(ob map[string]interface{}) {
		tag, _ := ob["tag"].(string)
		typ, _ := ob["type"].(string)
		if tag != "" && (typ == "selector" || typ == "urltest") {
			out[tag] = true
		}
	}
	if raw, ok := cfg["outbounds"]; ok && len(raw) > 0 {
		var arr []map[string]interface{}
		if json.Unmarshal(raw, &arr) == nil {
			for _, ob := range arr {
				add(ob)
			}
		}
	}
	if cache != nil {
		for _, raw := range cache.Outbounds {
			_, jsonPart := splitEntryComment(string(raw))
			var ob map[string]interface{}
			if json.Unmarshal([]byte(jsonPart), &ob) == nil {
				add(ob)
			}
		}
	}
	return out
}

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
//   - route.final на reject, drop и block переводится на блокировку шаблона, на
//     direct — на его прямой выход; на такой тег, на выключенное Направление или на узел
//     подписки (как цель правила, target_not_root.go) переводится на основное
//     Направление шаблона (контракт 1.1.255, 1.1.256); не годится и замена — сборка
//     останавливается с RouteFinalUnavailableError (healRouteFinal);
//   - DNS-сервер с таким detour выпадает (вторая линия fail-closed, SPEC 129
//     Н10) — здесь только итог для отчёта.
//
// Итог уходит в build.Result, вызывающий кладёт его в отчёт сборки («Итог»).
package build

import (
	"encoding/json"
	"fmt"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
)

// RouteFinalReason — чем не годится цель route.final.
type RouteFinalReason string

const (
	// RouteFinalGone — такого тега в конфиге нет.
	RouteFinalGone RouteFinalReason = "does not exist"
	// RouteFinalSwitchedOff — Направление (или его автовыбор) выключено.
	RouteFinalSwitchedOff RouteFinalReason = "is switched off"
	// RouteFinalNotRoot — тег в конфиге есть, но это узел подписки или сервер
	// папки с тёзкой.
	RouteFinalNotRoot RouteFinalReason = "is a node that cannot be a target"
	// RouteFinalBlocks — действие правила, которое блокирует (reject, drop,
	// block): замена — блокировка шаблона, а не VPN.
	RouteFinalBlocks RouteFinalReason = "is a rule action, not an outbound"
	// RouteFinalDirect — `direct`, короткое имя прямого выхода: замена — он.
	RouteFinalDirect RouteFinalReason = "is a short name, not an outbound"
	// RouteFinalNotOutbound — прочий литерал цели правила (dns-out):
	// outbound с таким тегом нет, и ядро конфиг отвергает.
	RouteFinalNotOutbound RouteFinalReason = "is not an outbound the core accepts as default"
)

// RouteFinalLoss — выбранная цель route.final, которая в конфиг не пошла.
type RouteFinalLoss struct {
	Final  string
	Reason RouteFinalReason
	// Fallback — замена (RouteFinalFallback); пусто — шаблон её не объявляет.
	Fallback string
}

// RouteFinalUnavailableError — не годится ни выбранная цель route.final, ни её
// замена: конфига нет. На direct-out сборка трафик не ведёт.
type RouteFinalUnavailableError struct{ RouteFinalLoss }

func (e *RouteFinalUnavailableError) Error() string {
	text := fmt.Sprintf("default direction %q %s", e.Final, e.Reason)
	if e.Fallback != "" && e.Fallback != e.Final {
		text += fmt.Sprintf(" and %q is not available either", e.Fallback)
	}
	return text + ": choose a Default direction on the Rules tab"
}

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
	rules []RuleTargetMissing
	// final — переведённая цель route.final; nil — замены не было.
	final         *RouteFinalLoss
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

// FinalTargetLost — route.final не ведёт на годную цель: тега нет в finalTags
// или это узел контейнера (containerNodeTags). Литералы цели правила (reject,
// drop, direct) сами по себе не годны: это не теги конфига. Одно условие для
// сборки и для пометки в окне.
func FinalTargetLost(final string, finalTags, container map[string]bool) bool {
	return final != "" && (!finalTags[final] || container[final])
}

// SwitchedOffDirections — теги выключенных Направлений и их автовыбора.
func SwitchedOffDirections(dirs []configtypes.Direction) map[string]bool {
	out := map[string]bool{}
	for i := range dirs {
		if d := &dirs[i]; d.Disabled {
			out[d.Tag], out[d.AutoTag()] = true, true
		}
	}
	return out
}

// RouteFinalFallback — чем заменить негодную цель final. Блокирующее действие
// правила — блокировкой шаблона (RouteFinalBlocks), `direct` — его прямым выходом
// (RouteFinalDirect): выбор человека сохраняется. Остальное — основным
// Направлением, причину тогда определяет сборка (пусто).
func RouteFinalFallback(td *template.TemplateData, final string) (tag string, reason RouteFinalReason) {
	switch final {
	case "reject", "drop", "block":
		return td.DirectionBlockTag(), RouteFinalBlocks
	case "direct":
		return td.DirectionDirectTag(), RouteFinalDirect
	}
	return td.MainDirectionTag(), ""
}

// resolveRouteFinal — чем станет route.final в конфиге с finalTags: он сам или
// замена (тогда второй возврат — что переведено). Ошибка — не годятся оба.
func resolveRouteFinal(ctx *BuildContext, final string, finalTags, container map[string]bool) (string, *RouteFinalLoss, error) {
	if !FinalTargetLost(final, finalTags, container) {
		return final, nil, nil
	}
	fallback, reason := RouteFinalFallback(ctx.Template, final)
	loss := RouteFinalLoss{Final: final, Reason: reason, Fallback: fallback}
	switch {
	case reason != "":
	case finalTags[final]:
		loss.Reason = RouteFinalNotRoot
	case ctx.Route.SwitchedOff[final]:
		loss.Reason = RouteFinalSwitchedOff
	case outboundSentinelLiterals[final]:
		loss.Reason = RouteFinalNotOutbound
	default:
		loss.Reason = RouteFinalGone
	}
	if loss.Fallback == "" || FinalTargetLost(loss.Fallback, finalTags, container) {
		return "", nil, &RouteFinalUnavailableError{loss}
	}
	return loss.Fallback, &loss, nil
}

// healRouteFinal ставит в секцию route итог resolveRouteFinal.
func healRouteFinal(ctx *BuildContext, routeRaw json.RawMessage, finalTags map[string]bool) (json.RawMessage, error) {
	final, loss, err := resolveRouteFinal(ctx, extractRouteFinal(routeRaw), finalTags, containerNodeTags(ctx.Cache))
	if err != nil || loss == nil {
		return routeRaw, err
	}
	var route map[string]interface{}
	if err := json.Unmarshal(routeRaw, &route); err != nil {
		return nil, err
	}
	route["final"] = final
	out, err := json.MarshalIndent(route, "", "  ")
	if err != nil {
		return nil, err
	}
	debuglog.WarnLog("build: route.final %q %s → switched to %s", loss.Final, loss.Reason, final)
	if ctx.routeLosses != nil {
		ctx.routeLosses.final = loss
	}
	return out, nil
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

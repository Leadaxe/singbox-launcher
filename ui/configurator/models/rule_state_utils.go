// Package models содержит модели данных визарда конфигурации.
//
// Файл rule_state_utils.go содержит утилиты для работы с RuleState:
//   - GetEffectiveOutbound - возвращает эффективный outbound для правила (SelectedOutbound или DefaultOutbound из Rule)
//   - EnsureDefaultOutbound - обеспечивает, что правило имеет выбранный outbound (использует DefaultOutbound или первый доступный)
//
// Эти функции работают только с данными RuleState, без зависимостей от GUI,
// что делает их переиспользуемыми в бизнес-логике и тестах.
//
// Утилиты для работы с RuleState - это вспомогательные функции, отдельные от структуры данных.
//
// Используется в:
//   - business/create_config.go - GetEffectiveOutbound вызывается при слиянии правил маршрутизации
//   - presentation/presenter_methods.go - EnsureDefaultOutbound вызывается при инициализации правил
package models

import (
	"strconv"

	"singbox-launcher/core/state"
)

// GetEffectiveOutbound возвращает эффективный outbound для правила (SelectedOutbound или DefaultOutbound).
func GetEffectiveOutbound(ruleState *RuleState) string {
	if ruleState.SelectedOutbound != "" {
		return ruleState.SelectedOutbound
	}
	return ruleState.Rule.DefaultOutbound
}

// EnsureDefaultOutbound обеспечивает, что правило имеет выбранный outbound.
func EnsureDefaultOutbound(ruleState *RuleState, availableOutbounds []string) {
	// Правилу со своим действием выход не нужен: подставленный, он заменил
	// бы действие маршрутом при сохранении.
	// Правилу из частей выбор не подставляется и при `@outbound`: без выбора
	// оно помечено в списке и не сохраняется окном (как у L×Box), а не
	// молча берёт первый вариант.
	if state.RuleOwnAction(ruleState.Rule.Rule) != "" || IsMultiPartRule(ruleState) {
		return
	}
	if ruleState.SelectedOutbound == "" {
		if ruleState.Rule.DefaultOutbound != "" {
			ruleState.SelectedOutbound = ruleState.Rule.DefaultOutbound
		} else if len(availableOutbounds) > 0 {
			ruleState.SelectedOutbound = availableOutbounds[0]
		}
	}
}

// EditPartOutbounds — цель `outbound` каждой части правила из нескольких
// частей (контракт 1.1.215) через edit: edit получает цель части и правит её
// на месте; true — ссылка задета (переименована или только названа).
// Возвращает true, если задета хоть одна часть. Правило не из частей — false.
func EditPartOutbounds(rs *RuleState, edit func(target *string) bool) bool {
	if !IsMultiPartRule(rs) {
		return false
	}
	hit := false
	for _, part := range rs.Rule.Rules {
		ob, ok := part["outbound"].(string)
		if !ok || ob == "" || ob == state.RulePartOutRef {
			// `@outbound` — не тег: его значение — SelectedOutbound правила.
			continue
		}
		v := ob
		if edit(&v) {
			hit = true
			if v != ob {
				part["outbound"] = v
			}
		}
	}
	return hit
}

// RulePartsSummary — подпись правила из нескольких частей: действия частей по
// порядку, одинаковые подряд свёрнуты («route-options ×6»), у маршрута — цель
// («route → warp-v6»). Действие части без `action` — `route`.
func RulePartsSummary(parts []map[string]interface{}) string {
	return RulePartsSummaryOut(parts, "")
}

// RulePartsSummaryOut — как RulePartsSummary; цель `@outbound` подписана
// выбранным Направлением out (пустое — как есть).
func RulePartsSummaryOut(parts []map[string]interface{}, out string) string {
	type run struct {
		label string
		n     int
	}
	var runs []run
	for _, p := range parts {
		a, _ := p["action"].(string)
		if a == "" {
			a = "route"
		}
		label := a
		if a == "route" {
			if ob, _ := p["outbound"].(string); ob != "" {
				if ob == state.RulePartOutRef && out != "" {
					ob = out
				}
				label = a + " → " + ob
			}
		}
		if len(runs) > 0 && runs[len(runs)-1].label == label {
			runs[len(runs)-1].n++
			continue
		}
		runs = append(runs, run{label: label, n: 1})
	}
	res := ""
	for i, r := range runs {
		if i > 0 {
			res += ", "
		}
		res += r.label
		if r.n > 1 {
			res += " ×" + strconv.Itoa(r.n)
		}
	}
	return res
}

package models

import "testing"

// Подпись правила из частей в списке Rules: одинаковые действия подряд
// свёрнуты, у маршрута — цель.
func TestRulePartsSummary(t *testing.T) {
	var parts []map[string]interface{}
	for i := 0; i < 6; i++ {
		parts = append(parts, map[string]interface{}{"action": "route-options"})
	}
	parts = append(parts, map[string]interface{}{"action": "route", "outbound": "warp-v6"})
	if got, want := RulePartsSummary(parts), "route-options ×6, route → warp-v6"; got != want {
		t.Errorf("%q, ожидалось %q", got, want)
	}
	if got, want := RulePartsSummary([]map[string]interface{}{{"outbound": "a"}, {"action": "sniff"}, {"outbound": "a"}}), "route → a, sniff, route → a"; got != want {
		t.Errorf("%q, ожидалось %q", got, want)
	}
}

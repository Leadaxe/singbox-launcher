// File import_rules.go — правила импорта подписки поверх свежеразобранных
// узлов (SPEC 213). Движок — core/config/importrules.
package config

import (
	"encoding/json"
	"fmt"

	"singbox-launcher/core/config/importrules"
	"singbox-launcher/core/state"
)

// ApplyImportRules правит узлы материала на месте и возвращает итог
// enable/disable по сырым тегам — его ставит MergeSubscriptionNodes.
//
// Касаются правила только серверов. Группа провайдера — не узел с телом, а
// служебный узел (релей чужого маршрута) собственной строкой не является:
// «выключить всё» вместе с релеем порвало бы маршрут узла, который правило
// оставило включённым. В L×Box границы те же.
//
// Исправленное тело проходит правила реестра, как всякое тело: опечатка в
// пути даёт предупреждение на узле, а не ключ, на котором ядро отвергнет весь
// конфиг. Тело, из которого узел не собирается, не принимается — узел
// остаётся как прислал провайдер, причина уходит в предупреждения обновления.
func ApplyImportRules(nodes []state.Node, rules []importrules.Rule) (map[string]bool, []string) {
	set := importrules.Compile(rules)
	if set.Empty() {
		return nil, nil
	}
	marks := map[string]bool{}
	var warns []string
	for i := range nodes {
		n := &nodes[i]
		if n.Kind != state.SourceKindServer || n.Service || len(n.Body) == 0 {
			continue
		}
		out, err := set.Apply(importrules.NodeInput{Tag: n.Tag, Body: n.Body})
		if err != nil {
			warns = append(warns, fmt.Sprintf("node %q: import rules not applied: %v", n.Tag, err))
			continue
		}
		if out.Disabled != nil {
			marks[n.Tag] = *out.Disabled
		}
		if out.Body == nil {
			continue
		}
		mat, err := MaterializeEditedBody(json.RawMessage(out.Body))
		if err != nil {
			warns = append(warns, fmt.Sprintf("node %q: import rules give an unusable node, kept as is: %v", n.Tag, err))
			continue
		}
		n.Body = mat.Body
		n.ReplaceDerivedWarnings(mat.Warnings)
		n.RuleTag = out.Tag
		n.RuleChanges = out.Trail
	}
	return marks, warns
}

// File dropped_fields.go — отчёт о поле, которое ядро цели не знает, а человек его
// задал: `on_core_unsupported` с `action: drop` (контракт 1.1.308). Снимает ключ
// полевой гейт (gateBodyForCore), здесь — только запись для человека.
package config

import (
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/internal/debuglog"
)

// droppedFieldWarnings — по записи на узел и снятое поле; nodes — узлы, которые
// остались в конфиге, ссылки у них уже разрешены.
func droppedFieldWarnings(nodes []*ParsedNode, proxies []ProxySource) []EmissionWarning {
	var out []EmissionWarning
	for _, n := range nodes {
		if n == nil {
			continue
		}
		for _, d := range nodeflow.ReportedDrops(n.Scheme, n.Outbound, coreInfoFor(n.BuildTarget)) {
			params := map[string]string{"tag": n.Tag, "target": d.Target}
			w := EmissionWarning{Code: d.Code, Params: params, Text: registryWarningText(d.Code, params, n.Tag+": "+d.Path)}
			if n.SourceIndex >= 0 && n.SourceIndex < len(proxies) {
				w.SourceID = strings.TrimSpace(proxies[n.SourceIndex].ID)
				w.SourceLabel = sourceDisplayName(proxies[n.SourceIndex], n.SourceIndex)
			}
			debuglog.WarnLog("Build: %s", w.Text)
			out = append(out, w)
		}
	}
	return out
}

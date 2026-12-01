package build

import (
	"encoding/json"
	"fmt"
	"strings"
)

// maxNodesForFullPreview — порог, выше которого preview не выводит узлы
// поэлементно, а заменяет их на сводный комментарий. Большие подписки
// (4000 нод) дают неюзабельный preview-блок, и комментарий читается лучше.
//
// Ссылка: ui/wizard/utils/constants.go::MaxNodesForFullPreview (константа
// продолжает существовать там для wizard-side UI; копия здесь — чтобы
// core/build не импортировал ui/).
const maxNodesForFullPreview = 30

// PreviewStats — счётчики, нужные для рендера preview-сводки. Source-of-truth
// для них — `core/config.OutboundGenerationResult`; в wizard это `OutboundStats`.
// При forPreview=false не используется.
type PreviewStats struct {
	NodesCount           int
	LocalSelectorsCount  int
	GlobalSelectorsCount int
	EndpointsCount       int
}

// BuildOutboundsSection — JSON-секция `outbounds`: сгенерированные узлы и
// группы, затем статические элементы из шаблона.
//
// Поведение определяется тройкой (generatedOutbounds, forPreview, stats):
//
//   - forPreview=false или stats.NodesCount ≤ maxNodesForFullPreview → все
//     элементы поэлементно (одна строка на элемент);
//   - forPreview=true и stats.NodesCount > maxNodesForFullPreview → текстовая
//     сводка вместо узлов (только для окна предпросмотра визарда).
//
// Конфиг, который уходит ядру, — обычный JSON без комментариев: ядро и его
// RPC (GetOutboundConfig) читают записанный конфиг как есть. Маркеры
// `/** @ParserSTART */` старого визарда убраны 30.11.2026 — их никто не читал
// со времён SPEC 045.
//
// Pure: без I/O, без shared state.
func BuildOutboundsSection(
	templateOutbounds json.RawMessage,
	generatedOutbounds []string,
	forPreview bool,
	stats PreviewStats,
) (string, error) {
	var summary []string
	if len(generatedOutbounds) > 0 && forPreview && stats.NodesCount > maxNodesForFullPreview {
		summary = []string{
			fmt.Sprintf("// Generated: %d nodes, %d local selectors, %d global selectors",
				stats.NodesCount, stats.LocalSelectorsCount, stats.GlobalSelectorsCount),
			fmt.Sprintf("// Total outbounds: %d", len(generatedOutbounds)),
		}
		generatedOutbounds = nil
	}
	// Элементы outbounds — одной строкой каждый.
	return buildArraySection(templateOutbounds, generatedOutbounds, summary, func(entry, indent string) string {
		return indent + entry
	}), nil
}

// BuildEndpointsSection — то же для секции `endpoints` (WireGuard и другие
// endpoint-узлы); элементы — многострочные, сводка предпросмотра короче.
func BuildEndpointsSection(
	templateEndpoints json.RawMessage,
	generatedEndpoints []string,
	forPreview bool,
	stats PreviewStats,
) (string, error) {
	var summary []string
	if len(generatedEndpoints) > 0 && forPreview && stats.EndpointsCount > maxNodesForFullPreview {
		summary = []string{fmt.Sprintf("// Generated: %d endpoints (WireGuard)", stats.EndpointsCount)}
		generatedEndpoints = nil
	}
	return buildArraySection(templateEndpoints, generatedEndpoints, summary, func(entry, indent string) string {
		return IndentMultiline(entry, indent)
	}), nil
}

// buildArraySection — «[», сгенерированные элементы (или строки сводки
// предпросмотра), статические элементы шаблона, «]» с отступом секции.
func buildArraySection(template json.RawMessage, generated, summary []string, render func(entry, indent string) string) string {
	var static []json.RawMessage
	_ = json.Unmarshal(template, &static)

	indent := Indent(2)
	items := make([]string, 0, len(generated)+len(static))
	for _, entry := range generated {
		items = append(items, render(strings.TrimRight(entry, ",\n\r\t "), indent))
	}
	for _, item := range static {
		formatted, err := FormatCompactJSON(item)
		if err != nil {
			formatted = string(item)
		}
		items = append(items, indent+formatted)
	}

	var b strings.Builder
	b.WriteString("[")
	for _, line := range summary {
		b.WriteString("\n" + indent + line)
	}
	for i, item := range items {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n" + item)
	}
	b.WriteString("\n  ]")
	return b.String()
}

// File removed_lines.go — отчёт о строках, с которыми ядро конфиг не запустит
// (`line_tags` реестра, контракт 1.1.271). Снимает их полевой гейт
// (gateBodyForCore), здесь — только запись для человека: одна на строку и тег у
// источника, иначе подписка на сотню таких узлов дала бы сотню записей.
package config

import (
	"strconv"
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/debuglog"
)

const removedLineTagsShown = 5

type removedLine struct {
	code, path, tag string
	nodes           []string
}

type removedLineTally struct{ list []removedLine }

func (t *removedLineTally) add(n *ParsedNode, core nodeflow.CoreInfo) {
	lines := nodeflow.LinesToRemove(n.Scheme, n.Outbound, core)
	if len(lines) == 0 {
		return
	}
	reg, err := registry.Get()
	if err != nil {
		return
	}
next:
	for _, l := range lines {
		for i := range t.list {
			if t.list[i].path == l.Path && t.list[i].tag == l.Tag {
				t.list[i].nodes = append(t.list[i].nodes, n.Tag)
				continue next
			}
		}
		if f, ok := reg.Field(n.Scheme, l.Path); ok && f.LineTags != nil {
			t.list = append(t.list, removedLine{f.LineTags.RemovedCode, l.Path, l.Tag, []string{n.Tag}})
		}
	}
}

// take — записи источника; накопленное сбрасывается.
func (t *removedLineTally) take(ps ProxySource, index int) []EmissionWarning {
	out := make([]EmissionWarning, 0, len(t.list))
	for _, l := range t.list {
		tags := l.nodes
		if len(tags) > removedLineTagsShown {
			tags = append(append([]string{}, tags[:removedLineTagsShown]...), "…")
		}
		params := map[string]string{"path": l.path, "value": l.tag, "count": strconv.Itoa(len(l.nodes)), "tags": strings.Join(tags, ", ")}
		w := EmissionWarning{Code: l.code, Params: params, Text: registryWarningText(l.code, params, l.path+" "+l.tag),
			SourceID: strings.TrimSpace(ps.ID), SourceLabel: sourceDisplayName(ps, index)}
		debuglog.WarnLog("Build: %s", w.Text)
		out = append(out, w)
	}
	t.list = nil
	return out
}

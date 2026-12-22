// File node_by_final_tag.go — чей это узел: от тега работающего ядра к записи
// состояния.
package core

import (
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
)

// findNodeByFinalTag — узел, которому сборка дала тег finalTag, и его запись
// sources[]; nil — такого нет.
//
// Теги раздаёт сама эмиссия сборки, а не повтор её правил: «X #2» бывает и
// собственным именем узла, и суффиксом второго «X», и отличить одно от другого
// можно, только пройдя источники тем же порядком. Среди включённых источников
// тега нет — проход повторяется по всем: источник могли выключить уже после
// запуска ядра.
func findNodeByFinalTag(s *state.State, finalTag string) (*state.Source, *state.Node) {
	if s == nil || finalTag == "" {
		return nil, nil
	}
	if src, node := emittedNode(s, finalTag, false); node != nil {
		return src, node
	}
	return emittedNode(s, finalTag, true)
}

func emittedNode(s *state.State, finalTag string, allSources bool) (*state.Source, *state.Node) {
	pc := &config.ParserConfig{}
	pc.ParserConfig.Outbounds = append([]configtypes.Direction(nil), s.Directions...)
	for i := range s.Sources {
		ps := s.Sources[i].ToProxySourceV4()
		if allSources && ps.Canonical != nil {
			ps.Disabled = false
		}
		pc.ParserConfig.Proxies = append(pc.ParserConfig.Proxies, ps)
	}
	// Теги свёрток занимают имена раньше узлов — как в
	// GenerateOutboundsFromParserConfig.
	tagCounts := map[string]int{}
	_, replaceTags := config.PrepareFolderReplaces(pc, nil, nil)
	for _, tag := range replaceTags {
		tagCounts[tag] = 1
	}
	for i, ps := range pc.ParserConfig.Proxies {
		if ps.Disabled || ps.Canonical == nil {
			continue
		}
		// Выключенный узел имя занимает, но в ответ эмиссии не попадает; здесь
		// он нужен — его тоже могли выключить после запуска. Nodes — срез
		// проекции, состояние не задето.
		for j := range ps.Canonical.Nodes {
			ps.Canonical.Nodes[j].Enabled = true
		}
		for _, n := range config.EmitCanonicalSource(ps, i, tagCounts).Nodes {
			if n.Tag != finalTag {
				continue
			}
			src := &s.Sources[i]
			if src.Kind != state.SourceKindFolder && src.Kind != state.SourceKindSubscription {
				return src, &src.Node
			}
			for j := range src.Nodes {
				if src.Nodes[j].Tag == n.CanonicalLink.Tag {
					return src, &src.Nodes[j]
				}
			}
		}
	}
	return nil, nil
}

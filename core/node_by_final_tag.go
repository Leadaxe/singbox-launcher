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
	for _, t := range finalNodeTags(s, allSources) {
		if t.Tag == finalTag {
			return nodeAt(s, t)
		}
	}
	return nil, nil
}

// finalNodeTags — финальные теги узлов состояния; allSources — как если бы
// выключенные источники были включены. Системных тегов шаблона здесь нет.
func finalNodeTags(s *state.State, allSources bool) []config.FinalNodeTag {
	pc := &config.ParserConfig{}
	pc.ParserConfig.Outbounds = append([]configtypes.Direction(nil), s.Directions...)
	for i := range s.Sources {
		ps := s.Sources[i].ToProxySourceV4()
		if allSources && ps.Canonical != nil {
			ps.Disabled = false
		}
		pc.ParserConfig.Proxies = append(pc.ParserConfig.Proxies, ps)
	}
	nodes, _ := config.FinalNodeTags(pc, nil)
	return nodes
}

// nodeAt — запись узла по его месту.
func nodeAt(s *state.State, t config.FinalNodeTag) (*state.Source, *state.Node) {
	src := &s.Sources[t.Source]
	if src.Kind != state.SourceKindFolder && src.Kind != state.SourceKindSubscription {
		return src, &src.Node
	}
	for j := range src.Nodes {
		if src.Nodes[j].Tag == t.Raw {
			return src, &src.Nodes[j]
		}
	}
	return nil, nil
}

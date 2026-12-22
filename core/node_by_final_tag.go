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

// TaggedNode — узел состояния под тегом, который дала ему сборка.
type TaggedNode struct {
	Tag    string
	Source *state.Source
	Node   *state.Node
}

// TaggedNodes — узлы состояния под тегами сборки. Узел выключенного источника
// тоже входит (источник могли выключить после запуска ядра), если его тег не
// достался другому. Тег цепочки не уникализируется и политику папки не
// проходит: в конфиге она зовётся своим именем.
func TaggedNodes(s *state.State) []TaggedNode {
	if s == nil {
		return nil
	}
	var out []TaggedNode
	taken := map[string]bool{}
	// Поиск записи по сырому тегу: у подписки тысячи узлов, и проход по ним
	// на каждый тег был бы квадратичным.
	members := map[int]map[string]*state.Node{}
	for i := range s.Sources {
		byTag := make(map[string]*state.Node, len(s.Sources[i].Nodes))
		for j := range s.Sources[i].Nodes {
			n := &s.Sources[i].Nodes[j]
			if _, dup := byTag[n.Tag]; !dup {
				byTag[n.Tag] = n
			}
		}
		members[i] = byTag
	}
	add := func(tag string, at int, node *state.Node) {
		if node != nil && tag != "" && !taken[tag] {
			taken[tag] = true
			out = append(out, TaggedNode{Tag: tag, Source: &s.Sources[at], Node: node})
		}
	}
	addAll := func(on bool) {
		for _, t := range finalNodeTags(s, !on) {
			src := &s.Sources[t.Source]
			if src.Enabled != on {
				continue
			}
			if isContainer(src) {
				add(t.Tag, t.Source, members[t.Source][t.Raw])
			} else {
				add(t.Tag, t.Source, &src.Node)
			}
		}
		for i := range s.Sources {
			src := &s.Sources[i]
			if src.Enabled != on {
				continue
			}
			if src.Kind == state.SourceKindChain {
				add(src.Tag, i, &src.Node)
			}
			for j := range src.Nodes {
				if src.Nodes[j].Kind == state.SourceKindChain {
					add(src.Nodes[j].Tag, i, &src.Nodes[j])
				}
			}
		}
	}
	addAll(true)
	for i := range s.Sources {
		if !s.Sources[i].Enabled {
			addAll(false)
			break
		}
	}
	return out
}

func isContainer(src *state.Source) bool {
	return src.Kind == state.SourceKindFolder || src.Kind == state.SourceKindSubscription
}

// nodeAt — запись узла по его месту.
func nodeAt(s *state.State, t config.FinalNodeTag) (*state.Source, *state.Node) {
	src := &s.Sources[t.Source]
	if !isContainer(src) {
		return src, &src.Node
	}
	for j := range src.Nodes {
		if src.Nodes[j].Tag == t.Raw {
			return src, &src.Nodes[j]
		}
	}
	return nil, nil
}

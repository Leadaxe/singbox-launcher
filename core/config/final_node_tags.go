// File final_node_tags.go — какие имена сборка раздаст узлам.
package config

// FinalNodeTag — финальный тег узла и его место: индекс источника и сырой тег
// внутри него.
type FinalNodeTag struct {
	Tag    string
	Source int
	Raw    string
}

// FinalNodeTags — финальные теги узлов в порядке раздачи и теги построенных
// свёрток, занимающие имена раньше узлов. Проходит те же шаги, что
// GenerateOutboundsFromParserConfig: Направления, свёртки, эмиссия источников
// с общим счётчиком. Поэтому «X #2» — здесь то же, что в конфиге.
//
// Выключенный узел имя занимает и потому перечислен; узлы выключенных
// источников — нет. Цепочек нет: их тег не уникализируется. systemTags — теги
// шаблона и пресетов, с которыми свёртка проигрывает спор за имя.
//
// Мутирует pc: передавать проекцию, собранную для этого вызова.
func FinalNodeTags(pc *ParserConfig, systemTags []string) (nodes []FinalNodeTag, replaceTags []string) {
	if pc == nil {
		return nil, nil
	}
	PrepareDirections(pc, nil)
	_, replaceTags = PrepareFolderReplaces(pc, nil, systemTags)
	tagCounts := map[string]int{}
	for _, tag := range replaceTags {
		tagCounts[tag] = 1
	}
	for i, ps := range pc.ParserConfig.Proxies {
		if ps.Disabled || ps.Canonical == nil {
			continue
		}
		// Эмиссия не возвращает выключенные узлы, хотя имя они занимают.
		for j := range ps.Canonical.Nodes {
			ps.Canonical.Nodes[j].Enabled = true
		}
		for _, n := range EmitCanonicalSource(ps, i, tagCounts).Nodes {
			nodes = append(nodes, FinalNodeTag{Tag: n.Tag, Source: i, Raw: n.CanonicalLink.Tag})
		}
	}
	return nodes, replaceTags
}

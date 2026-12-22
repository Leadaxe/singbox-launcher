// File final_node_tags.go — какие имена сборка раздаст узлам.
package config

// FinalNodeTag — финальный тег узла и его место: индекс источника и сырой тег
// внутри него.
type FinalNodeTag struct {
	Tag    string
	Source int
	Raw    string
}

// ClaimRootNames — проход 0 раздачи имён: Направления с двойниками, затем
// свёртки. Тег построенной свёртки — объявленное корневое имя: он занимает
// место в счётчике финальных тегов РАНЬШЕ узлов, и узел-тёзка получает суффикс
// («X #2») той же машиной, что любая коллизия (контракт 1.1.80). Без этого узел
// и группа ушли бы в конфиг с одним тегом, и ядро отвергло бы его целиком.
//
// Одна на всех, кто раздаёт финальные теги: сборка, пул и списки узлов
// Конфигуратора (EmitSources), поиск узла по тегу (FinalNodeTags).
//
// Мутирует pc: передавать копию, собранную для этого вызова. Возвращает
// предупреждения о непостроенных свёртках и теги построенных.
func ClaimRootNames(pc *ParserConfig, twinOptions map[string]interface{}, systemTags []string, tagCounts map[string]int) ([]EmissionWarning, []string) {
	PrepareDirections(pc, twinOptions)
	warnings, replaceTags := PrepareFolderReplaces(pc, twinOptions, systemTags)
	if tagCounts != nil {
		for _, tag := range replaceTags {
			if tagCounts[tag] == 0 {
				tagCounts[tag] = 1
			}
		}
	}
	return warnings, replaceTags
}

// EmitSources — узлы включённых источников под тегами, которые им даст сборка:
// ClaimRootNames и эмиссия по порядку с общим счётчиком. visit получает индекс
// источника и его узлы; false — дальше не идти. Возвращает теги построенных
// свёрток. systemTags — теги шаблона и пресетов, с которыми свёртка проигрывает
// спор за имя.
//
// Мутирует pc, как ClaimRootNames.
func EmitSources(pc *ParserConfig, systemTags []string, visit func(i int, emitted *CanonicalEmitResult) bool) []string {
	if pc == nil {
		return nil
	}
	tagCounts := map[string]int{}
	_, replaceTags := ClaimRootNames(pc, nil, systemTags, tagCounts)
	for i, ps := range pc.ParserConfig.Proxies {
		if ps.Disabled {
			continue
		}
		if !visit(i, EmitCanonicalSource(ps, i, tagCounts)) {
			break
		}
	}
	return replaceTags
}

// FinalNodeTags — финальные теги узлов в порядке раздачи и теги построенных
// свёрток, занимающие имена раньше узлов. Раздаёт их EmitSources, поэтому
// «X #2» — здесь то же, что в конфиге.
//
// Выключенный узел имя занимает и потому перечислен; узлы выключенных
// источников — нет. Цепочек нет: их тег не уникализируется.
//
// Мутирует pc, как ClaimRootNames.
func FinalNodeTags(pc *ParserConfig, systemTags []string) (nodes []FinalNodeTag, replaceTags []string) {
	if pc == nil {
		return nil, nil
	}
	// Эмиссия не возвращает выключенные узлы, хотя имя они занимают.
	for _, ps := range pc.ParserConfig.Proxies {
		if ps.Disabled || ps.Canonical == nil {
			continue
		}
		for j := range ps.Canonical.Nodes {
			ps.Canonical.Nodes[j].Enabled = true
		}
	}
	replaceTags = EmitSources(pc, systemTags, func(i int, emitted *CanonicalEmitResult) bool {
		for _, n := range emitted.Nodes {
			nodes = append(nodes, FinalNodeTag{Tag: n.Tag, Source: i, Raw: n.CanonicalLink.Tag})
		}
		return true
	})
	return nodes, replaceTags
}

// File final_node_tags.go — какие имена сборка раздаст узлам.
package config

import "singbox-launcher/internal/debuglog"

// FinalNodeTag — финальный тег узла и его место: индекс источника и сырой тег
// внутри него.
type FinalNodeTag struct {
	Tag    string
	Source int
	Raw    string
}

// EmitSourcesOptions — вход EmitSources. Нулевое значение рабочее.
type EmitSourcesOptions struct {
	// TwinOptions — опции авто-групп из шаблона (DirectionBuildOptions); на
	// имена не влияют.
	TwinOptions map[string]interface{}
	// SystemTags — теги шаблона, с которыми свёртка проигрывает спор за имя.
	SystemTags []string
	// TagCounts — счётчик финальных тегов вызывающего; nil — свой.
	TagCounts map[string]int
	// Log — писать в журнал о суффиксах, битых узлах и непостроенных свёртках.
	// Включает только сборка: окно зовёт проход на каждую перерисовку.
	Log bool
	// Prepared — Направления и свёртки развёрнуты, узлов ещё нет: место
	// подстановки `@vars` в опции двойников и групп. nil — не нужен.
	Prepared func()
	// Before — перед эмиссией источника i; nil — не нужен.
	Before func(i int)
}

// EmitSources — единственная раздача финальных тегов: Направления с
// двойниками, свёртки, затем узлы включённых источников по порядку с общим
// счётчиком. Её зовут сборка, пул и списки узлов Конфигуратора, поиск узла по
// тегу (FinalNodeTags).
//
// Тег построенной свёртки — объявленное корневое имя: он занимает место в
// счётчике РАНЬШЕ узлов, и узел-тёзка получает суффикс («X #2») той же машиной,
// что любая коллизия (контракт 1.1.80). Без этого узел и группа ушли бы в
// конфиг с одним тегом, и ядро отвергло бы его целиком.
//
// visit получает индекс источника и его узлы; false — дальше не идти.
// Возвращает предупреждения о непостроенных свёртках и теги построенных.
//
// Мутирует pc: передавать копию, собранную для этого вызова.
func EmitSources(pc *ParserConfig, opts EmitSourcesOptions, visit func(i int, emitted *CanonicalEmitResult) bool) ([]EmissionWarning, []string) {
	if pc == nil {
		return nil, nil
	}
	PrepareDirections(pc, opts.TwinOptions)
	warnings, replaceTags := PrepareFolderReplaces(pc, opts.TwinOptions, opts.SystemTags)
	if opts.Log {
		for _, w := range warnings {
			debuglog.WarnLog("replace: source %q: %s", w.SourceLabel, w.Text)
		}
	}
	slots := tagSlots{counts: opts.TagCounts, log: opts.Log}
	if slots.counts == nil {
		slots.counts = map[string]int{}
	}
	for _, tag := range replaceTags {
		if slots.counts[tag] == 0 {
			slots.counts[tag] = 1
		}
	}
	if opts.Prepared != nil {
		opts.Prepared()
	}
	for i, ps := range pc.ParserConfig.Proxies {
		if ps.Disabled {
			continue
		}
		if opts.Before != nil {
			opts.Before(i)
		}
		if !visit(i, emitCanonicalSource(ps, i, slots)) {
			break
		}
	}
	return warnings, replaceTags
}

// FinalNodeTags — финальные теги узлов в порядке раздачи и теги построенных
// свёрток, занимающие имена раньше узлов. Раздаёт их EmitSources, поэтому
// «X #2» — здесь то же, что в конфиге.
//
// Выключенный узел имя занимает и потому перечислен; узлы выключенных
// источников — нет. Цепочек нет: их тег не уникализируется.
//
// Мутирует pc, как EmitSources.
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
	_, replaceTags = EmitSources(pc, EmitSourcesOptions{SystemTags: systemTags}, func(i int, emitted *CanonicalEmitResult) bool {
		for _, n := range emitted.Nodes {
			nodes = append(nodes, FinalNodeTag{Tag: n.Tag, Source: i, Raw: n.CanonicalLink.Tag})
		}
		return true
	})
	return nodes, replaceTags
}

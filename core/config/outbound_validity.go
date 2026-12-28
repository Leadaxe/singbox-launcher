// Package config: outbound_validity.go — the three-pass validity/topology analysis over selectors.
//
// Pass 1 (buildOutboundsInfo) builds map[tag]*outboundInfo for every selector (local and global) with
// filtered nodes and an initial outboundCount. Pass 2 (computeOutboundValidity) topologically sorts by
// addOutbounds dependencies and computes the full outboundCount + isValid for each selector. Pass 3
// (generateSelectorJSONs) emits JSON only for valid selectors. SPEC 026 expose-tag merge into global
// selectors is handled by collectExposeTagCandidates / augmentGlobalOutboundDependenciesForExpose /
// globalOutboundExposeCredit.
package config

import (
	"fmt"
	"strings"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// outboundInfo stores information about a dynamically created outbound selector.
// This structure is used during the three-pass generation process to:
// - Pass 1: Store filtered nodes and initial node count
// - Pass 2: Calculate total outboundCount (nodes + valid addOutbounds) and validity
// - Pass 3: Generate JSON only for valid selectors with filtered addOutbounds
type outboundInfo struct {
	config        Direction     // Original outbound configuration
	filteredNodes []*ParsedNode // Nodes that match this selector's filters
	outboundCount int           // Total count: filteredNodes + valid addOutbounds (calculated in pass 2)
	isValid       bool          // true if outboundCount > 0 (set in pass 2)
	isLocal       bool          // true if it's a local selector (from proxySource.LocalGroups), false if global
	// passEdges — карта колец прохода 1 (passEdgesByTag), общая на все
	// записи: проход 3 считает состав заново и обязан судить теми же рёбрами.
	passEdges map[string][]string
}

// directionPassEdges — рёбра Направлений для проверки колец (SPEC 201):
// тег записи → её опции и те группы и цепочки пула, что проходят её фильтр.
// Узлы-серверы не входят: дальше них путь идёт только через detour, а он уже
// есть в карте узлов. nil, когда в пуле нет ни одной группы — тогда кольцо
// через Направление замкнуть нечем, и сборка идёт прежним путём.
func directionPassEdges(parserConfig *ParserConfig, nodesBySource map[int][]*ParsedNode, pool []*ParsedNode) map[string][]string {
	var structural []*ParsedNode
	hasGroup := false
	for _, n := range pool {
		if n == nil {
			continue
		}
		if n.Scheme == SchemeGroup {
			hasGroup = true
			structural = append(structural, n)
		} else if n.Scheme == "chain" {
			structural = append(structural, n)
		}
	}
	if !hasGroup || parserConfig == nil {
		return nil
	}
	out := make(map[string][]string, len(parserConfig.ParserConfig.Outbounds))
	add := func(d Direction, candidates []*ParsedNode, noGroups bool) {
		if d.Tag == "" {
			return
		}
		if noGroups {
			candidates = dropGroupNodes(candidates)
		}
		to := append([]string(nil), d.AddOutbounds...)
		for _, n := range filterNodesForSelector(candidates, d.Filters) {
			to = append(to, n.Tag)
		}
		out[d.Tag] = append(out[d.Tag], to...)
	}
	for i, ps := range parserConfig.ParserConfig.Proxies {
		if len(ps.LocalGroups) == 0 {
			continue
		}
		var local []*ParsedNode
		for _, n := range nodesBySource[i] {
			if n != nil && (n.Scheme == SchemeGroup || n.Scheme == "chain") {
				local = append(local, n)
			}
		}
		for _, d := range ps.LocalGroups {
			add(d, local, d.NoGroupMembers)
		}
	}
	for _, d := range parserConfig.ParserConfig.Outbounds {
		add(d, structural, d.TwinOf != "")
	}
	return out
}

// exposeTagCandidate — тег ЗАМЕНЫ свёрнутой папки, который пул кандидатов
// Направлений видит вместо её узлов (SPEC 118, features/directions.md §5).
type exposeTagCandidate struct {
	Tag     string
	Comment string
}

// collectExposeTagCandidates — теги, которые пул кандидатов Направлений
// видит ВМЕСТО узлов свёрнутой папки.
//
// SPEC 118 W4: у канонического источника решает ПРАВИЛО — есть replace,
// значит его теги (селектор и/или `-auto`-двойник) попадают в пул, а узлы
// из него ушли (FilterDirectionCandidatePool). Маркеров `WIZARD:*` в comment
// для этого не нужно и они не пишутся: метка в тексте была механизмом, а не
// правилом, и переживала переименования хуже самого правила.
func collectExposeTagCandidates(parserConfig *ParserConfig) []exposeTagCandidate {
	if parserConfig == nil {
		return nil
	}
	var out []exposeTagCandidate
	for _, ps := range parserConfig.ParserConfig.Proxies {
		if ps.Disabled {
			continue
		}
		cs := ps.Canonical
		if cs == nil || cs.Replace == nil {
			continue
		}
		// Кандидатом становится ИТОГ свёртки, а не её внутренность: при
		// both авто-двойник — опция селектора, и предлагать его вторым
		// кандидатом значило бы показать пользователю в списке и папку,
		// и её же автовыбор — выбор, которого он не просил.
		if tag := FolderReplacePoolTag(cs.Replace); tag != "" {
			out = append(out, exposeTagCandidate{Tag: tag})
		}
	}
	return out
}

func augmentGlobalOutboundDependenciesForExpose(
	outboundsInfo map[string]*outboundInfo,
	parserConfig *ParserConfig,
	exposeCandidates []exposeTagCandidate,
	dependents map[string][]string,
	inDegree map[string]int,
) {
	if parserConfig == nil || len(exposeCandidates) == 0 {
		return
	}
	edgeSeen := make(map[string]map[string]struct{})
	for _, gCfg := range parserConfig.ParserConfig.Outbounds {
		info, ok := outboundsInfo[gCfg.Tag]
		if !ok || info == nil || info.isLocal {
			continue
		}
		// SPEC 104: в auto-группу Направления группы подписок не входят —
		// urltest внутри urltest померил бы узел, уже выбранный внутренней
		// группой, а не сервер.
		if gCfg.TwinOf != "" {
			continue
		}
		for _, c := range exposeCandidates {
			if !SelectorFiltersAcceptNode(gCfg.Filters, ExposeTagSyntheticNode(c.Tag, c.Comment)) {
				continue
			}
			if _, exists := outboundsInfo[c.Tag]; !exists {
				continue
			}
			if edgeSeen[c.Tag] == nil {
				edgeSeen[c.Tag] = make(map[string]struct{})
			}
			if _, dup := edgeSeen[c.Tag][gCfg.Tag]; dup {
				continue
			}
			edgeSeen[c.Tag][gCfg.Tag] = struct{}{}
			dependents[c.Tag] = append(dependents[c.Tag], gCfg.Tag)
			inDegree[gCfg.Tag]++
		}
	}
}

// globalOutboundExposeCredit counts unique expose tags that pass filters and reference a valid dynamic outbound (or unknown tag).
func globalOutboundExposeCredit(info *outboundInfo, outboundsInfo map[string]*outboundInfo, exposeCandidates []exposeTagCandidate) int {
	if info == nil || info.isLocal || len(exposeCandidates) == 0 {
		return 0
	}
	// SPEC 104: см. addExposeTagEdges — auto-группа Направления не получает
	// кредита от групп подписок, потому что и не принимает их в состав.
	if info.config.TwinOf != "" {
		return 0
	}
	seen := make(map[string]struct{})
	credit := 0
	for _, c := range exposeCandidates {
		if _, dup := seen[c.Tag]; dup {
			continue
		}
		if !SelectorFiltersAcceptNode(info.config.Filters, ExposeTagSyntheticNode(c.Tag, c.Comment)) {
			continue
		}
		seen[c.Tag] = struct{}{}
		if ref, ok := outboundsInfo[c.Tag]; ok {
			if !ref.isValid {
				continue
			}
		}
		credit++
	}
	return credit
}

// buildOutboundsInfo implements pass 1: builds the outboundsInfo map for every selector (local and global).
// For each selector we store config, filtered nodes (from Filters), and outboundCount = len(filteredNodes).
// isValid is left false; it is set in pass 2. Duplicate tags are logged via logDuplicateTagIfExists.
func buildOutboundsInfo(
	parserConfig *ParserConfig,
	nodesBySource map[int][]*ParsedNode,
	globalNodePool []*ParsedNode,
	progressCallback func(float64, string),
) (map[string]*outboundInfo, []ChainCycle, []DetourCycle) {
	if progressCallback != nil {
		progressCallback(60, locale.T("Analyzing outbounds (pass 1)..."))
	}
	outboundsInfo := make(map[string]*outboundInfo)
	// Позиции цепочек, лежащих в пуле (SPEC 110 T9). Пусто, если цепочек
	// нет, — тогда все проверки ниже схлопываются в no-op.
	// SPEC 201: к цепочкам добавились узлы-группы и detour — кольцо через
	// Направление замыкается и ими.
	chainHops := passEdgesByTag(globalNodePool, directionPassEdges(parserConfig, nodesBySource, globalNodePool))
	// Циклы группа↔цепочка (T9): собираются здесь, где видна полная
	// картина, и уезжают в результат предупреждением.
	var chainCycles []ChainCycle
	// Узлы, ходящие через группу, в состав которой сами попали
	// (SPEC 077 follow-up): то же кольцо зависимостей, только через detour.
	var detourCycles []DetourCycle

	for i, proxySource := range parserConfig.ParserConfig.Proxies {
		if len(proxySource.LocalGroups) == 0 {
			continue
		}
		sourceNodes, ok := nodesBySource[i]
		if !ok {
			sourceNodes = []*ParsedNode{}
		}
		for _, outboundConfig := range proxySource.LocalGroups {
			// SPEC 118 W4: авто-половина свёртки папки не принимает
			// Auto-узлы своей папки — по той же причине, что твины
			// Направлений исключают группы (features/directions.md §5).
			localPool := sourceNodes
			if outboundConfig.NoGroupMembers {
				localPool = dropGroupNodes(localPool)
			}
			filteredNodes := filterNodesForSelector(localPool, outboundConfig.Filters)
			filteredNodes, chainCycles = appendChainCycles(chainCycles,
				filteredNodes, outboundConfig.Tag, chainHops)
			filteredNodes, detourCycles = appendDetourCycles(detourCycles,
				filteredNodes, outboundConfig.Tag)
			logDuplicateTagIfExists(outboundsInfo, outboundConfig.Tag, "local", i+1)
			outboundsInfo[outboundConfig.Tag] = &outboundInfo{
				config:        outboundConfig,
				filteredNodes: filteredNodes,
				outboundCount: len(filteredNodes),
				isValid:       false,
				isLocal:       true,
			}
		}
	}

	for _, outboundConfig := range parserConfig.ParserConfig.Outbounds {
		pool := globalNodePool
		if outboundConfig.TwinOf != "" {
			// SPEC 104: в auto-группу Направления не входят ГРУППЫ выбора —
			// ни экспортированные подпиской (см. addExposeTagEdges), ни
			// пришедшие узлами из импортированного конфига (SPEC 094 A5).
			// urltest внутри urltest померил бы узел, уже выбранный
			// внутренней группой, а не сервер (частность LxBox §322).
			pool = dropGroupNodes(pool)
		}
		filteredNodes := filterNodesForSelector(pool, outboundConfig.Filters)
		// SPEC 110 T9: Направление не берёт цепочку, которая через него же
		// проходит. Фильтр этого не знает и знать не должен — «все узлы»
		// обязано означать все узлы.
		filteredNodes, chainCycles = appendChainCycles(chainCycles,
			filteredNodes, outboundConfig.Tag, chainHops)
		filteredNodes, detourCycles = appendDetourCycles(detourCycles,
			filteredNodes, outboundConfig.Tag)
		// Двойник входит в состав родителя: узел, который ходит через
		// родителя, в двойнике — то же кольцо (контракт 1.1.221). Запись
		// в отчёт уже есть у родителя.
		filteredNodes, _ = dropNodesDetouringThroughGroup(filteredNodes, outboundConfig.TwinOf)
		logDuplicateTagIfExists(outboundsInfo, outboundConfig.Tag, "global", 0)
		outboundsInfo[outboundConfig.Tag] = &outboundInfo{
			config:        outboundConfig,
			filteredNodes: filteredNodes,
			outboundCount: len(filteredNodes),
			isValid:       false,
			isLocal:       false,
		}
	}
	for _, info := range outboundsInfo {
		info.passEdges = chainHops
	}
	return outboundsInfo, chainCycles, detourCycles
}

// ChainCycle — цепочка, не вошедшая в состав Направления, через которое она
// проходит (SPEC 110 T9).
type ChainCycle struct {
	Chain     string
	Direction string
	// Group — не цепочка, а узел-группа, ссылающаяся на это Направление
	// (SPEC 201); её тег лежит в Chain.
	Group bool
}

// DetourCycle — узел, не вошедший в состав группы, через которую ходит
// своим detour (SPEC 077 follow-up).
//
// SourceIndex — источник узла (UnsetSourceIndex у узла без источника): отчёт
// сборки адресует запись источнику, и строка Sources встаёт с пометкой у
// того, чей detour замкнул кольцо.
type DetourCycle struct {
	Node        string
	Group       string
	SourceIndex int
	// Opens — узел через группу только открывается (handshake_detour).
	Opens bool
}

// appendDetourCycles — фильтр цикла узел→группа плюс накопление
// предупреждений.
func appendDetourCycles(acc []DetourCycle, nodes []*ParsedNode, groupTag string) ([]*ParsedNode, []DetourCycle) {
	kept, dropped := dropNodesDetouringThroughGroup(nodes, groupTag)
	for _, n := range dropped {
		acc = append(acc, DetourCycle{Node: n.Tag, Group: groupTag, SourceIndex: n.SourceIndex, Opens: n.CanonicalHandshakeDetour != nil})
	}
	return kept, acc
}

// appendChainCycles — фильтр T9 плюс накопление предупреждений.
func appendChainCycles(
	acc []ChainCycle,
	nodes []*ParsedNode,
	directionTag string,
	hopsByTag map[string][]string,
) ([]*ParsedNode, []ChainCycle) {
	kept, dropped := dropChainsThroughDirection(nodes, directionTag, hopsByTag)
	if len(dropped) == 0 {
		return kept, acc
	}
	groups := make(map[string]bool, len(dropped))
	for _, n := range nodes {
		if n != nil && n.Scheme == SchemeGroup {
			groups[n.Tag] = true
		}
	}
	for _, tag := range dropped {
		acc = append(acc, ChainCycle{Chain: tag, Direction: directionTag, Group: groups[tag]})
	}
	return kept, acc
}

// logDuplicateTagIfExists logs a warning when a new selector tag already exists in outboundsInfo.
// kind is "local" or "global"; sourceIndex is the 1-based proxy source index (used only when kind == "local").
func logDuplicateTagIfExists(outboundsInfo map[string]*outboundInfo, tag, kind string, sourceIndex int) {
	existingInfo, exists := outboundsInfo[tag]
	if !exists {
		return
	}
	if kind == "local" {
		selectorType := "global"
		if existingInfo.isLocal {
			selectorType = "local"
		}
		debuglog.WarnLog("GenerateOutboundsFromParserConfig: Duplicate tag '%s' detected. "+
			"Local selector from source %d will overwrite %s selector. This may cause unexpected behavior.",
			tag, sourceIndex, selectorType)
	} else {
		if existingInfo.isLocal {
			debuglog.WarnLog("GenerateOutboundsFromParserConfig: Duplicate tag '%s' detected. "+
				"Global selector will overwrite local selector. This may cause unexpected behavior.", tag)
		} else {
			debuglog.WarnLog("GenerateOutboundsFromParserConfig: Duplicate tag '%s' detected. "+
				"Multiple global selectors with same tag. This may cause unexpected behavior.", tag)
		}
	}
}

// computeOutboundValidity implements pass 2: topological sort over selectors by addOutbounds dependencies,
// then for each selector (in that order) sets outboundCount = len(filteredNodes) + count of valid addOutbounds
// (dynamic with outboundCount > 0 plus constants). isValid = (outboundCount > 0). Uses Kahn's algorithm;
// if not all selectors are processed, a cycle is reported in the log.
// Global selectors also gain edges from expose tag targets and count expose credits (SPEC 026).
func computeOutboundValidity(
	outboundsInfo map[string]*outboundInfo,
	parserConfig *ParserConfig,
	exposeCandidates []exposeTagCandidate,
	progressCallback func(float64, string),
) {
	if progressCallback != nil {
		progressCallback(70, locale.T("Calculating outbound dependencies (pass 2)..."))
	}
	dependents := make(map[string][]string, len(outboundsInfo))
	inDegree := make(map[string]int, len(outboundsInfo))
	for tag := range outboundsInfo {
		inDegree[tag] = 0
		dependents[tag] = []string{}
	}
	for tag, info := range outboundsInfo {
		for _, addTag := range info.config.AddOutbounds {
			if _, exists := outboundsInfo[addTag]; exists {
				dependents[addTag] = append(dependents[addTag], tag)
				inDegree[tag]++
			}
		}
	}
	augmentGlobalOutboundDependenciesForExpose(outboundsInfo, parserConfig, exposeCandidates, dependents, inDegree)

	queue := make([]string, 0, len(outboundsInfo))
	for tag, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, tag)
		}
	}
	processedCount := 0
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		info := outboundsInfo[current]
		totalCount := len(info.filteredNodes)
		if !info.isLocal {
			totalCount += globalOutboundExposeCredit(info, outboundsInfo, exposeCandidates)
		}
		for _, addTag := range info.config.AddOutbounds {
			if addInfo, exists := outboundsInfo[addTag]; exists {
				if addInfo.outboundCount > 0 {
					totalCount++
				}
			} else {
				totalCount++
			}
		}
		info.outboundCount = totalCount
		info.isValid = (totalCount > 0)
		processedCount++
		for _, dependent := range dependents[current] {
			inDegree[dependent]--
			if inDegree[dependent] == 0 {
				queue = append(queue, dependent)
			}
		}
	}
	if processedCount != len(outboundsInfo) {
		unprocessed := make([]string, 0)
		for tag := range outboundsInfo {
			if inDegree[tag] > 0 {
				unprocessed = append(unprocessed, tag)
			}
		}
		debuglog.WarnLog("GenerateOutboundsFromParserConfig: Not all outbounds processed (processed: %d, total: %d). "+
			"Possible cycles in dependency graph. Unprocessed outbounds: %v",
			processedCount, len(outboundsInfo), unprocessed)
	}
}

// generateSelectorJSONs implements pass 3: iterates local then global selectors, and for each with isValid == true
// calls GenerateSelectorWithFilteredAddOutbounds and appends the result. Returns the slice of selector JSON strings
// and the local and global counts.
func generateSelectorJSONs(
	parserConfig *ParserConfig,
	nodesBySource map[int][]*ParsedNode,
	globalNodePool []*ParsedNode,
	outboundsInfo map[string]*outboundInfo,
	exposeCandidates []exposeTagCandidate,
	progressCallback func(float64, string),
	directions DirectionBuildOptions,
) ([]string, int, int, []string, []EmissionWarning) {
	if progressCallback != nil {
		progressCallback(80, locale.T("Generating selectors (pass 3)..."))
	}
	var out []string
	var emptyDirections []string
	var replaceWarns []EmissionWarning
	localCount := 0
	globalCount := 0

	for i, proxySource := range parserConfig.ParserConfig.Proxies {
		if len(proxySource.LocalGroups) == 0 {
			continue
		}
		sourceNodes, ok := nodesBySource[i]
		if !ok {
			sourceNodes = []*ParsedNode{}
		}
		emptyReported := false
		for _, outboundConfig := range proxySource.LocalGroups {
			info, exists := outboundsInfo[outboundConfig.Tag]
			if !exists || !info.isValid {
				if exists && !info.isValid {
					debuglog.DebugLog("GenerateOutboundsFromParserConfig: Skipping empty local selector '%s'", outboundConfig.Tag)
					// Группа свёртки без единого включённого узла в конфиг
					// не идёт (пустой selector/urltest ядро отвергло бы
					// целиком), и правила с Направлениями, метившие в неё,
					// молча не сработали бы. Код replace_group_empty — в
					// отчёт сборки, один на свёртку (у both пустеют обе
					// половины сразу).
					if !emptyReported {
						if w, ok := replaceGroupEmptyWarning(proxySource, i); ok {
							replaceWarns = append(replaceWarns, w)
							emptyReported = true
						}
					}
				}
				continue
			}
			// Тот же пул, что на проходе 1: состав считается заново, и без
			// повторного исключения Auto-узел вернулся бы в авто-состав.
			localGenPool := sourceNodes
			if outboundConfig.NoGroupMembers {
				localGenPool = dropGroupNodes(localGenPool)
			}
			selectorJSON, err := GenerateSelectorWithFilteredAddOutbounds(localGenPool, outboundConfig, outboundsInfo, false, nil)
			if err != nil {
				debuglog.WarnLog("GenerateOutboundsFromParserConfig: Failed to generate local selector %s for source %d: %v",
					outboundConfig.Tag, i+1, err)
				continue
			}
			if selectorJSON != "" {
				out = append(out, selectorJSON)
				localCount++
			}
		}
	}

	for _, outboundConfig := range parserConfig.ParserConfig.Outbounds {
		info, exists := outboundsInfo[outboundConfig.Tag]
		if !exists || !info.isValid {
			// SPEC 104: пустое ГЛОБАЛЬНОЕ Направление не выпадает из
			// конфига, а получает запасной состав [block, direct] с
			// default=block. Раньше такая запись просто пропускалась, и
			// трафик правила, на неё ссылавшегося, молча уходил в
			// route.final — то есть чаще всего мимо VPN. Блокировать
			// безопаснее; direct остаётся видимой опцией, если
			// пользователь захочет переключиться руками.
			//
			// Auto-группы (TwinOf != "") исключены: пустой urltest ядро
			// отвергает, а [block, direct] в нём бессмысленны — мерить
			// задержку до заглушек нечего.
			if exists && !info.isValid && outboundConfig.TwinOf == "" && isSelectorType(outboundConfig.Type) {
				fallbackJSON := emptyDirectionFallbackJSON(outboundConfig, directions)
				if fallbackJSON != "" {
					if warnEmptyDirection(outboundConfig, len(globalNodePool)) {
						emptyDirections = append(emptyDirections, outboundConfig.DisplayName())
					}
					out = append(out, fallbackJSON)
					globalCount++
					continue
				}
			}
			if exists && !info.isValid {
				debuglog.DebugLog("GenerateOutboundsFromParserConfig: Skipping empty global selector '%s'", outboundConfig.Tag)
			}
			continue
		}
		// SPEC 104: пул auto-группы Направления — без групп выбора
		// (то же решение, что на проходе 1).
		genPool := globalNodePool
		if outboundConfig.TwinOf != "" {
			genPool = dropGroupNodes(genPool)
		}
		outboundConfig.BlockDefaultTag = blockDefaultTag(outboundConfig, directions)
		selectorJSON, err := GenerateSelectorWithFilteredAddOutbounds(genPool, outboundConfig, outboundsInfo, true, exposeCandidates)
		if err != nil {
			debuglog.WarnLog("GenerateOutboundsFromParserConfig: Failed to generate global selector %s: %v",
				outboundConfig.Tag, err)
			continue
		}
		if selectorJSON != "" {
			out = append(out, selectorJSON)
			globalCount++
		}
	}
	return out, localCount, globalCount, emptyDirections, replaceWarns
}

// replaceGroupEmptyWarning — код replace_group_empty {tag, mode} на свёртку
// источника, чья группа не собралась за пустотой. false — у источника нет
// свёртки (локальная группа другого происхождения).
func replaceGroupEmptyWarning(ps ProxySource, index int) (EmissionWarning, bool) {
	if ps.Canonical == nil || ps.Canonical.Replace == nil {
		return EmissionWarning{}, false
	}
	r := ps.Canonical.Replace
	params := map[string]string{"tag": r.Tag, "mode": r.Mode}
	text := registryWarningText(codeReplaceGroupEmpty, params,
		fmt.Sprintf("swap group %q (%s) is not built: the source has no enabled nodes", r.Tag, r.Mode))
	return EmissionWarning{
		Text:        text,
		SourceID:    strings.TrimSpace(ps.ID),
		SourceLabel: sourceDisplayName(ps, index),
		Code:        codeReplaceGroupEmpty,
		Params:      params,
	}, true
}

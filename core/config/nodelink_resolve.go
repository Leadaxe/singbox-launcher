// File nodelink_resolve.go — ЕДИНЫЙ резолв ссылок NodeLink (SPEC 118 W4,
// Т5; features/directions.md §6).
//
// # Одна ссылка на все виды
//
// В модели v7 все ссылки «через кого» — это `NodeLink{folderId, tag}`:
// detour узла, позиции цепочки, члены Auto-группы. Резолв у них ОДИН и
// выполняется здесь, на проходе 2 сборки, когда финальные теги вычислены у
// всех источников (тот же инвариант двухпроходности, что у node_ref.go).
//
// Словарь целей:
//
//	folderId задан → узел этой папки по СЫРОМУ тегу;
//	folderId пуст  → корневое пространство ФИНАЛЬНЫХ тегов: верхний узел,
//	                 Направление, replace-тег, системный тег шаблона.
//
// # Разная строгость по виду ребра — намеренно
//
//   - detour — СНЯТИЕ С ⚠ (контракт 1.1.171, D-148, решение владельца
//     16.11.2026: «если detour не доступен собираем без него и даем ⚠»):
//     нерезолвящаяся, выключенная или выпавшая цель — хоп снимается, узел
//     остаётся и ходит напрямую, источник получает detour_unavailable. Не
//     молча: предупреждение называет цель и узлы. detour на самого себя и
//     кольца detour — по-прежнему fail-closed (это не недоступная цель).
//   - handshake_detour — FAIL-CLOSED (контракт 1.1.261): без этой цели узел
//     вышел бы со своей страной, поэтому выпадает сам узел
//     (handshake_detour.go);
//   - позиции цепочек — FAIL-CLOSED: маршрут без хопа — другой маршрут,
//     цепочка выпадает целиком.
//   - члены Auto — PRUNE: битый или выключенный член выпадает из состава с
//     предупреждением; группа, потерявшая всех, не эмитится (пустой urltest
//     роняет старт ядра).
//
// Разница не стилистическая: член группы — один из многих равноправных, его
// потеря не меняет маршрут остальных; detour — единственный путь.
//
// Исключений по типу узла здесь нет: WireGuard идёт общим путём резолва
// наравне с остальными (проверено запуском ядра — см. resolveCanonicalDetour).
package config

import (
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// Причины, по которым член группы с видом ссылки не разрешился (SPEC 201).
// Константы живут в файле использования: проверка локализации (tools/l10n)
// резолвит locale.T(const) только по константам того же файла.
const (
	emitLinkNoDirectionText    = "there is no Direction %q"
	emitLinkNoRootNodeText     = "there is no node %q in the root list"
	emitLinkContainerGoneText  = "the folder or subscription is gone or switched off"
	emitLinkContainerKindText  = "the link says %s, but the source is a %s"
	emitLinkContainerEmptyText = "it has no enabled nodes"
	emitLinkTypeUnknownText    = "unknown link type %q"
	emitLinkFilterInvalidText  = "invalid filter"
	emitLinkFilterNoMatchText  = "no nodes match the filter"
	emitMemberRingReasonText   = "it leads back to this group"
	emitMemberGroupGoneText    = "the group it points to is not emitted"
)

// NodeLinkTargets — словарь целей резолва на одну сборку.
type NodeLinkTargets struct {
	// terminals — прямой и блокирующий выходы (SetTerminals).
	// coreVersion — ядро, которое исполнит конфиг: часть пар с handshake_detour
	// зависит от версии.
	coreVersion string
	terminals   map[string]string
	// byFolder — узлы папок: folderId → сырой тег → финальный тег.
	byFolder map[string]map[string]*ParsedNode
	// byRootTag — корневое пространство финальных тегов (верхние узлы).
	byRootTag map[string]*ParsedNode
	// rootNames — прочие законные цели корня без узла за ними: теги
	// Направлений, replace-теги, системные теги шаблона. Ссылка на них
	// легальна (SPEC §4.E.3), но ParsedNode за ними нет.
	rootNames map[string]bool
	// groupFinals — провайдерские группы контейнеров: folderId → ФИНАЛЬНЫЙ
	// тег группы → её сырой тег. Только для подсказки: позиция, записанная
	// финальным тегом группы (так писала форма до 1.6.0), по нему НЕ
	// разрешается — ссылка на финальный тег протухает от правки tag_policy, и
	// принять её значило бы узаконить форму, которую норма запрещает
	// (NODE_LINK.md §2 правило 3).
	groupFinals map[string]map[string]string

	// Ниже — то, что видит только резолв ЧЛЕНОВ группы (SPEC 201).

	// directionNames — теги Направлений и их двойников: ссылка вида
	// direction разрешается только по ним, ссылка вида node — мимо них.
	directionNames map[string]bool
	// containers — состав контейнеров по порядку модели: ссылка на весь
	// контейнер раскрывается в него.
	containers map[string]*linkContainer
	// registered — узлы, уже стоящие в словаре; lateByFolder / lateRoot —
	// узлы, появившиеся после его сборки (цепочки, AddLateNodes). detour и
	// позиции цепочек их не видят: их поведение не меняется.
	registered   map[*ParsedNode]bool
	lateByFolder map[string]map[string]*ParsedNode
	lateRoot     map[string]*ParsedNode
}

// linkContainer — контейнер как цель ссылки члена группы.
type linkContainer struct {
	kind  string // "folder" | "subscription"
	nodes []*ParsedNode
}

// BuildNodeLinkTargets собирает словарь целей.
//
// nodesBySource — узлы по позиции источника (после прохода 1, теги
// финальные); proxies — сборочная форма источников (даёт folderId и признак
// контейнера); extraRootTags — теги Направлений, replace-тегов и системных
// outbound'ов шаблона.
func BuildNodeLinkTargets(
	proxies []ProxySource,
	nodesBySource map[int][]*ParsedNode,
	extraRootTags []string,
) *NodeLinkTargets {
	t := &NodeLinkTargets{
		byFolder:    make(map[string]map[string]*ParsedNode),
		byRootTag:   make(map[string]*ParsedNode),
		rootNames:   make(map[string]bool, len(extraRootTags)),
		groupFinals: make(map[string]map[string]string),

		directionNames: make(map[string]bool),
		containers:     make(map[string]*linkContainer),
		registered:     make(map[*ParsedNode]bool),
		lateByFolder:   make(map[string]map[string]*ParsedNode),
		lateRoot:       make(map[string]*ParsedNode),
	}
	for i := range proxies {
		cs := proxies[i].Canonical
		nodes := nodesBySource[i]
		for _, n := range nodes {
			if n != nil {
				t.registered[n] = true
			}
		}
		if cs != nil && cs.IsContainer && cs.FolderID != "" {
			if _, dup := t.containers[cs.FolderID]; !dup {
				// Копия среза: цепочки контейнера дописываются в nodesBySource
				// позже и в раскрытие «весь контейнер» не входят.
				t.containers[cs.FolderID] = &linkContainer{
					kind:  cs.ContainerKind,
					nodes: append([]*ParsedNode(nil), nodes...),
				}
			}
			byRaw := t.byFolder[cs.FolderID]
			if byRaw == nil {
				byRaw = make(map[string]*ParsedNode, len(nodes))
				t.byFolder[cs.FolderID] = byRaw
			}
			for _, n := range nodes {
				if n == nil {
					continue
				}
				raw := canonicalRawTag(n)
				if raw == "" {
					continue
				}
				if _, dup := byRaw[raw]; !dup {
					byRaw[raw] = n
				}
				if n.Scheme == configtypes.SchemeGroup && n.Tag != "" && n.Tag != raw {
					finals := t.groupFinals[cs.FolderID]
					if finals == nil {
						finals = make(map[string]string)
						t.groupFinals[cs.FolderID] = finals
					}
					if _, dup := finals[n.Tag]; !dup {
						finals[n.Tag] = raw
					}
				}
			}
			continue
		}
		// Верхние узлы: их финальный тег и есть адрес в корне.
		for _, n := range nodes {
			if n == nil || n.Tag == "" {
				continue
			}
			if _, dup := t.byRootTag[n.Tag]; !dup {
				t.byRootTag[n.Tag] = n
			}
		}
	}
	for _, tag := range extraRootTags {
		if tag = strings.TrimSpace(tag); tag != "" {
			t.rootNames[tag] = true
		}
	}
	return t
}

// SetDirectionNames объявляет имена Направлений и их двойников: по ним
// различаются ссылки членов вида direction и node (SPEC 201).
func (t *NodeLinkTargets) SetDirectionNames(names []string) {
	if t == nil {
		return
	}
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			t.directionNames[name] = true
		}
	}
}

// AddLateNodes дописывает узлы, появившиеся после сборки словаря, — цепочки
// (ResolveChainSources). Видит их только резолв членов группы: цепочка
// членом группы законна (SPEC 201), а detour и позиция на цепочку ведут себя
// как раньше.
func (t *NodeLinkTargets) AddLateNodes(proxies []ProxySource, nodesBySource map[int][]*ParsedNode) {
	if t == nil {
		return
	}
	for i := range proxies {
		cs := proxies[i].Canonical
		for _, n := range nodesBySource[i] {
			if n == nil || t.registered[n] {
				continue
			}
			t.registered[n] = true
			if cs != nil && cs.IsContainer && cs.FolderID != "" {
				raw := canonicalRawTag(n)
				if raw == "" {
					continue
				}
				byRaw := t.lateByFolder[cs.FolderID]
				if byRaw == nil {
					byRaw = make(map[string]*ParsedNode, 2)
					t.lateByFolder[cs.FolderID] = byRaw
				}
				if _, dup := byRaw[raw]; !dup {
					byRaw[raw] = n
				}
				continue
			}
			if n.Tag != "" {
				if _, dup := t.lateRoot[n.Tag]; !dup {
					t.lateRoot[n.Tag] = n
				}
			}
		}
	}
}

// directionLinkNames — теги включённых Направлений и их двойников: множество
// для ссылок членов вида direction.
func directionLinkNames(parserConfig *ParserConfig) []string {
	if parserConfig == nil {
		return nil
	}
	var out []string
	for _, d := range parserConfig.ParserConfig.Outbounds {
		if d.Tag == "" || d.Disabled {
			continue
		}
		out = append(out, d.Tag)
		if d.Auto != nil {
			out = append(out, d.Tag+twinSuffix)
		}
	}
	return out
}

// ResolveMember материализует ссылку ЧЛЕНА группы (SPEC 201). Ссылка
// разрешается только среди сущностей своего вида: подмены по совпавшему
// имени нет. Ссылка на весь контейнер даёт его включённые узлы по порядку,
// без групп и цепочек; остальные виды — одну цель.
//
// Ссылка без вида — форма до контракта 1.1.191, не прошедшая нормализацию
// состояния (правка в сессии): разрешается прежним правилом Resolve.
func (t *NodeLinkTargets) ResolveMember(link configtypes.NodeLink) ([]NodeLinkResolution, string) {
	folder := strings.TrimSpace(link.FolderID)
	tag := strings.TrimSpace(link.Tag)
	one := func(res NodeLinkResolution) ([]NodeLinkResolution, string) {
		if res.Problem != "" {
			return nil, res.Problem
		}
		return []NodeLinkResolution{res}, ""
	}
	// late — цепочка по тому же адресу, что дал бы узел.
	late := func() *ParsedNode {
		if folder != "" {
			return t.lateByFolder[folder][tag]
		}
		return t.lateRoot[tag]
	}
	switch strings.TrimSpace(link.Type) {
	case "":
		res := t.Resolve(link)
		if res.Problem != "" {
			if n := late(); n != nil {
				return one(NodeLinkResolution{Node: n, Tag: n.Tag})
			}
		}
		return one(res)
	case configtypes.LinkTypeNode:
		if tag == "" {
			return nil, locale.T(emitLinkEmptyText)
		}
		if folder != "" {
			if n := late(); n != nil && t.byFolder[folder][tag] == nil {
				return one(NodeLinkResolution{Node: n, Tag: n.Tag})
			}
			return one(t.Resolve(configtypes.NodeLink{FolderID: folder, Tag: tag}))
		}
		if n := t.byRootTag[tag]; n != nil {
			return one(NodeLinkResolution{Node: n, Tag: n.Tag})
		}
		if n := late(); n != nil {
			return one(NodeLinkResolution{Node: n, Tag: n.Tag})
		}
		// Корневое имя-группа без узла за ним: тег свёртки, системный тег
		// шаблона. Направление сюда не входит — у него свой вид.
		if t.rootNames[tag] && !t.directionNames[tag] {
			return one(NodeLinkResolution{Tag: tag})
		}
		return nil, locale.Tf(emitLinkNoRootNodeText, tag)
	case configtypes.LinkTypeDirection:
		if tag == "" {
			return nil, locale.T(emitLinkEmptyText)
		}
		if folder == "" && t.directionNames[tag] && t.rootNames[tag] {
			return one(NodeLinkResolution{Tag: tag})
		}
		return nil, locale.Tf(emitLinkNoDirectionText, tag)
	case configtypes.LinkTypeFolder, configtypes.LinkTypeSubscription:
		c := t.containers[folder]
		if folder == "" || c == nil {
			return nil, locale.T(emitLinkContainerGoneText)
		}
		if c.kind != "" && c.kind != link.Type {
			return nil, locale.Tf(emitLinkContainerKindText, link.Type, c.kind)
		}
		// Фильтр по имени (контракт 1.1.201): компиляция — ДО матча, иначе
		// invert с битой регуляркой совпал бы со всеми узлами. Невалидный
		// фильтр выкидывает члена целиком: «все узлы» в failover-список не
		// подставляются.
		pattern := ContainerMemberPattern(link)
		if pattern != "" && !configtypes.PatternCompiles(pattern) {
			return nil, locale.T(emitLinkFilterInvalidText)
		}
		out := make([]NodeLinkResolution, 0, len(c.nodes))
		total := 0
		for _, n := range c.nodes {
			if n == nil || n.Tag == "" || n.Scheme == configtypes.SchemeGroup || n.Scheme == "chain" {
				continue
			}
			total++
			if pattern != "" && !configtypes.MatchesPattern(n.Tag, pattern) {
				continue
			}
			out = append(out, NodeLinkResolution{Node: n, Tag: n.Tag})
		}
		if total == 0 {
			return nil, locale.T(emitLinkContainerEmptyText)
		}
		if len(out) == 0 {
			return nil, locale.T(emitLinkFilterNoMatchText)
		}
		return out, ""
	}
	return nil, locale.Tf(emitLinkTypeUnknownText, link.Type)
}

// ContainerMemberPattern — паттерн matcher'а для фильтра члена folder |
// subscription: тело регулярки → `/тело/i` (с инверсией — `!/тело/i`), как
// у Направления. Пусто — фильтра нет, член берёт весь контейнер. Одно место
// для сборки и для окна члена в форме группы: счётчик окна обязан совпадать
// со сборкой.
func ContainerMemberPattern(link configtypes.NodeLink) string {
	if !configtypes.IsContainerLinkType(link.Type) {
		return ""
	}
	return configtypes.DirectionFilterPattern(link.Filter, link.Invert)
}

// memberLinkName — как член называется в предупреждении: тег, а у ссылки на
// весь контейнер — её вид и id, а при фильтре ещё и фильтр: один контейнер
// бывает членом несколько раз, и ⚠ обязан попасть на свою строку.
func memberLinkName(link configtypes.NodeLink) string {
	if tag := strings.TrimSpace(link.Tag); tag != "" {
		return tag
	}
	if configtypes.IsContainerLinkType(link.Type) {
		name := link.Type + " " + strings.TrimSpace(link.FolderID)
		if body := strings.TrimSpace(link.Filter); body != "" {
			if link.Invert {
				name += " except /" + body + "/"
			} else {
				name += " only /" + body + "/"
			}
		}
		return name
	}
	return link.Type
}

// allRootLinkTargets — законные цели КОРНЕВОГО пространства без узла за
// ними, то есть ОБЪЯВЛЕННЫЕ корневые имена, которые есть в этой сборке: теги
// Направлений (и их твинов), replace-теги папок и системные теги шаблона
// (`ChainBuiltinHopTags`, теги direct/block и прочие объявления шаблона из
// DirectionBuildOptions).
//
// Содержимое addOutbounds Направлений сюда НЕ входит (NODE_LINK.md §8,
// решение владельца 15.09.2026): опция Направления — объявленное имя, а не
// источник имён. Пока оно входило, строка, вписанная в опции руками или чужим
// файлом, делала законной корневой целью что угодно — в том числе финальный
// тег узла папки, который протухает от правки tag_policy. Сохранённые ссылки
// такого вида поднимает до пары нормализация состояния (правило S5′).
//
// Одно место сбора: разойдись оно с гардом занятости — и ссылка на живой
// replace-тег читалась бы висячей (fail-closed на ровном месте).
func allRootLinkTargets(parserConfig *ParserConfig, directionTags map[string]bool, opts DirectionBuildOptions) []string {
	var out []string
	for tag := range directionTags {
		out = append(out, tag)
	}
	if parserConfig != nil {
		for _, d := range parserConfig.ParserConfig.Outbounds {
			if d.Tag == "" || d.Disabled {
				continue
			}
			out = append(out, d.Tag)
			if d.Auto != nil {
				out = append(out, d.Tag+twinSuffix)
			}
		}
		for i := range parserConfig.ParserConfig.Proxies {
			ps := parserConfig.ParserConfig.Proxies[i]
			if ps.Canonical != nil && ps.Canonical.Replace != nil {
				out = append(out, FolderReplaceTags(ps.Canonical.Replace)...)
			}
			// Мостовые локальные группы (Fold) — те же цели до W5.
			for _, ob := range ps.LocalGroups {
				if ob.Tag != "" {
					out = append(out, ob.Tag)
				}
			}
		}
	}
	out = append(out, ChainBuiltinHopTags...)
	for _, tag := range append([]string{opts.BlockTag, opts.DirectTag}, opts.SystemTags...) {
		if tag = strings.TrimSpace(tag); tag != "" {
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out
}

// rootNodeTagsForGuard — финальные теги ВЕРХНИХ узлов (вне папок): вход
// гарда занятости.
func rootNodeTagsForGuard(parserConfig *ParserConfig, nodesBySource map[int][]*ParsedNode) []string {
	if parserConfig == nil {
		return nil
	}
	var out []string
	for i := range parserConfig.ParserConfig.Proxies {
		cs := parserConfig.ParserConfig.Proxies[i].Canonical
		if cs != nil && cs.IsContainer {
			continue // узлы папки живут в её пространстве, не в корневом
		}
		for _, n := range nodesBySource[i] {
			if n != nil && n.Tag != "" {
				out = append(out, n.Tag)
			}
		}
	}
	sort.Strings(out)
	return out
}

// canonicalRawTag — сырой тег узла в его контейнере. У канонических узлов это
// IdentityTag (снят до тег-политики); у мостовых — он же (SPEC 112).
func canonicalRawTag(n *ParsedNode) string {
	if s := strings.TrimSpace(n.IdentityTag); s != "" {
		return s
	}
	return strings.TrimSpace(n.Tag)
}

// NodeLinkResolution — исход резолва одной ссылки.
type NodeLinkResolution struct {
	// Node — найденный узел (nil, если целью был тег без узла за ним).
	Node *ParsedNode
	// Tag — финальный тег цели; пусто = не разрешилось.
	Tag string
	// Problem — человекочитаемая причина, если цель не найдена.
	Problem string
}

// Resolve материализует одну ссылку в финальный тег.
//
// Выключенный узел до этой точки не доезжает вовсе: эмиссия его не создаёт
// (canonical_emit.go), поэтому «выключенная цель» и «отсутствующая цель» —
// один исход: detour снимается (detour_unavailable), цепочка выпадает.
func (t *NodeLinkTargets) Resolve(link configtypes.NodeLink) NodeLinkResolution {
	tag := strings.TrimSpace(link.Tag)
	if tag == "" {
		return NodeLinkResolution{Problem: locale.T(emitLinkEmptyText)}
	}
	if folder := strings.TrimSpace(link.FolderID); folder != "" {
		byRaw, known := t.byFolder[folder]
		if !known {
			return NodeLinkResolution{Problem: locale.T(emitLinkSourceMissingText)}
		}
		if n := byRaw[tag]; n != nil {
			return NodeLinkResolution{Node: n, Tag: n.Tag}
		}
		if raw, ok := t.groupFinals[folder][tag]; ok {
			// Не разрешаем, а подсказываем: пользователь видит, какую группу
			// имела в виду ссылка, и выбирает позицию заново — форма запишет
			// сырой тег.
			return NodeLinkResolution{Problem: locale.Tf(emitLinkGroupFinalTagText, tag, raw)}
		}
		return NodeLinkResolution{Problem: locale.Tf(emitLinkNodeMissingText, tag)}
	}
	if n := t.byRootTag[tag]; n != nil {
		return NodeLinkResolution{Node: n, Tag: n.Tag}
	}
	if t.rootNames[tag] {
		// Направление, replace-тег, системный тег — узла за ними нет, но
		// ссылка законна (§4.E.3).
		return NodeLinkResolution{Tag: tag}
	}
	return NodeLinkResolution{Problem: locale.Tf(emitLinkTargetUnknownText, tag)}
}

// ApplyCanonicalNodeLinks — проход 2 для канонических узлов: detour, позиции
// цепочек, состав Auto-групп.
//
// Возвращает уцелевшие узлы и предупреждения. Порядок обработки —
// топологический по рёбрам detour (цель раньше ссылающегося), поэтому
// выпадение КАСКАДИРУЕТ: выпал узел-хоп — выпадает и тот, кто через него
// ходил. Кольца fail-closed целиком.
func ApplyCanonicalNodeLinks(
	proxies []ProxySource,
	nodesBySource map[int][]*ParsedNode,
	allNodes []*ParsedNode,
	targets *NodeLinkTargets,
) ([]*ParsedNode, []EmissionWarning) {
	if targets == nil {
		return allNodes, nil
	}
	var warnings []EmissionWarning
	// SPEC 116 W12 фикс 3: адресат берётся у САМОГО узла (SourceIndex), а не
	// угадывается по тексту причины. Иначе строка Sources не знает, у кого
	// ставить ⚠, — а именно за этим предупреждение и пишется.
	addr := func(n *ParsedNode, text string) EmissionWarning {
		w := EmissionWarning{Text: text}
		if n != nil && n.SourceIndex != UnsetSourceIndex && n.SourceIndex >= 0 && n.SourceIndex < len(proxies) {
			ps := proxies[n.SourceIndex]
			w.SourceID = strings.TrimSpace(ps.ID)
			w.SourceLabel = sourceDisplayName(ps, n.SourceIndex)
		}
		return w
	}

	// dropped — узлы, выпавшие fail-closed; повторный проход видит их
	// отсутствие и роняет тех, кто на них ссылался (каскад).
	dropped := make(map[*ParsedNode]bool)

	// Отдельной проверки WireGuard здесь БОЛЬШЕ НЕТ: раньше detour у WG
	// снимался молча, и о висячей цели приходилось предупреждать своим
	// проходом. Теперь WG идёт общим путём резолва — непойманная цель даёт
	// ту же ошибку, что у остальных узлов, и второе сообщение о том же было
	// бы дублем.

	// Итерация до фикспойнта: каждое выпадение может открыть следующее.
	// Верхняя граница защитная — каждый содержательный проход что-то
	// удаляет, их конечное число.
	//
	// Недоступная цель detour (detour_unavailable, контракт 1.1.171) пишется
	// ОДНОЙ записью на пару «источник → цель» с числом узлов: у папки на
	// полсотни узлов с общим detour иначе было бы полсотни одинаковых строк
	// отчёта. Узел, потерявший хоп, остаётся — и считается один раз, сколько
	// бы проходов его ни видели.
	var unavailable []detourUnavailableGroup
	stripped := make(map[*ParsedNode]bool)
	// resolveDetours — проход резолва detour по живым узлам. Выпадение
	// (detour на себя, кольцо, пустая группа) может сделать недоступной цель
	// уже разрешённого detour — поэтому проход повторяется после каждого из
	// них, и такой хоп снимается здесь, с кодом, а не доезжает висячим до
	// граф-санитайзера.
	resolveDetours := func() {
		for iter := 0; iter <= len(allNodes)+1; iter++ {
			changed := false
			for _, n := range allNodes {
				if n == nil || dropped[n] || stripped[n] {
					continue
				}
				if w := resolveHandshakeDetour(n, targets, dropped); w != nil {
					dropped[n] = true
					at := addr(n, w.Text)
					at.Code, at.Params = w.Code, w.Params
					warnings = append(warnings, at)
					debuglog.WarnLog("nodelink: %s", w.Text)
					changed = true
					continue
				}
				reason, lostTarget := resolveCanonicalDetour(n, targets, dropped)
				if reason == "" {
					continue
				}
				if lostTarget != "" {
					// Хоп снят, узел живёт: каскада нет — цель тех, кто ходит
					// через этот узел, жива.
					stripped[n] = true
					unavailable = addDetourUnavailable(unavailable, addr(n, ""), lostTarget, n.Tag)
					debuglog.WarnLog("nodelink: %s", reason)
					continue
				}
				// Без потерянной цели resolveCanonicalDetour роняет узел только
				// за detour на самого себя.
				dropped[n] = true
				w := addr(n, "")
				w.Code = codeSourceDetourSelf
				w.Params = map[string]string{"tag": n.Tag}
				w.Text = registryWarningText(w.Code, w.Params, reason)
				warnings = append(warnings, w)
				debuglog.WarnLog("nodelink: %s", reason)
				changed = true
			}
			if !changed {
				return
			}
		}
	}
	for _, n := range allNodes {
		if w := handshakeDetourConflict(n, targets.coreVersion); w != nil {
			dropped[n] = true
			at := addr(n, w.Text)
			at.Code, at.Params = w.Code, w.Params
			warnings = append(warnings, at)
			debuglog.WarnLog("nodelink: %s", w.Text)
		}
	}
	resolveDetours()

	// Кольца detour: то, что осталось после фикспойнта и ходит по кругу.
	if cycled := detectCanonicalDetourCycles(allNodes, dropped); len(cycled) > 0 {
		for _, n := range cycled {
			dropped[n] = true
			reason := locale.Tf(emitDetourCycleText, n.Tag)
			w := addr(n, "")
			w.Code = codeSourceDetourCycle
			w.Params = map[string]string{"tag": n.Tag}
			w.Text = registryWarningText(w.Code, w.Params, reason)
			if u := handshakeDetourUnavailable(n); u != nil {
				w.Code, w.Params, w.Text = u.Code, u.Params, u.Text
			}
			warnings = append(warnings, w)
			debuglog.WarnLog("nodelink: %s", w.Text)
		}
		resolveDetours()
	}

	// Связи тела с detour, который сборка только что проставила: в теле
	// состояния detour нет (managed-поле, санитайзер его снимает), поэтому
	// связь реестра `conflicts {with: detour}` при санитайзе не сработала бы
	// никогда. detour не уступает (fail-closed) — уступает поле, с кодом связи.
	for _, n := range allNodes {
		if n == nil || dropped[n] || stripped[n] || n.CanonicalDetour == nil {
			continue
		}
		target, _ := n.Outbound[buildDetourField].(string)
		if b := directViaDetourBlocked(n, targets.coreVersion); b != nil {
			w := addr(n, b.Text)
			w.Code, w.Params = b.Code, b.Params
			warnings = append(warnings, w)
			debuglog.WarnLog("nodelink: %s: %s", n.Tag, b.Text)
		}
		for _, y := range yieldToBuildDetour(n) {
			w := addr(n, "")
			w.Code = y.Code
			if w.Code == "" {
				w.Code = "field_conflict"
			}
			w.Params = map[string]string{"tag": n.Tag, "path": y.Path, "with": y.With, "target": target}
			fallback := locale.Tf(emitDetourFieldYieldText, n.Tag, y.Path, target)
			w.Text = registryWarningText(w.Code, w.Params, fallback)
			if !y.Applied {
				// Авторское тело, мягкое правило (контракт 1.1.87): поле
				// осталось в теле, строка отчёта помечена.
				w.Text = locale.Tf(emitNotAppliedMarkText, w.Text)
			}
			warnings = append(warnings, w)
			debuglog.WarnLog("nodelink: %s (%s, applied=%t)", fallback, w.Code, y.Applied)
		}
	}

	// Auto-группы — prune: состав фильтруется, пустая группа не эмитится.
	//
	// Три шага (SPEC 201: группа бывает членом группы, и порядок записей
	// больше не гарантирует, что цель разобрана раньше ссылающегося):
	//  1) состав каждой группы сводится в финальные теги;
	//  2) кольца: член, от которого путь возвращается в группу, выпадает;
	//  3) до неподвижной точки — пустая группа выпадает, а с ней и ссылки
	//     на неё из других групп.
	var groups []*ParsedNode
	for _, n := range allNodes {
		if n == nil || dropped[n] || n.Scheme != configtypes.SchemeGroup {
			continue
		}
		if len(n.CanonicalGroupMembers) == 0 && n.CanonicalGroupDefault == nil {
			continue // импортированная группа мостового пути — её состав уже сведён
		}
		for _, gw := range resolveCanonicalGroup(n, targets, dropped) {
			w := addr(n, gw.Text)
			w.Code, w.Params = gw.Code, gw.Params
			warnings = append(warnings, w)
		}
		groups = append(groups, n)
	}
	dropMember := func(g *ParsedNode, member, why string) {
		kept := make([]interface{}, 0, len(groupMemberTags(g)))
		for _, tag := range groupMemberTags(g) {
			if tag != member {
				kept = append(kept, tag)
			}
		}
		g.Outbound[configtypes.GroupMembersKey] = kept
		if def, _ := g.Outbound["default"].(string); def == member {
			delete(g.Outbound, "default")
		}
		gw := groupMemberLostWarning(g.Tag, member, why)
		w := addr(g, gw.Text)
		w.Code, w.Params = gw.Code, gw.Params
		warnings = append(warnings, w)
	}
	if len(groups) > 0 {
		live := make([]*ParsedNode, 0, len(allNodes))
		for _, n := range allNodes {
			if n != nil && !dropped[n] {
				live = append(live, n)
			}
		}
		edges := passEdgesByTag(live)
		detourOf := make(map[string]string, len(live))
		for _, n := range live {
			if d := nodeDetourTarget(n); d != "" {
				detourOf[n.Tag] = d
			}
		}
		for _, g := range groups {
			leftOut := &GroupLeftOut{Group: g.Tag}
			for _, member := range groupMemberTags(g) {
				if !chainPassesThrough(member, g.Tag, edges, make(map[string]bool, 4)) {
					continue
				}
				dropMember(g, member, locale.T(emitMemberRingReasonText))
				if via := detourOf[member]; via != "" {
					// Сервер цел и подключается через эту группу: отчёт сложит такие
					// записи в одну строку на группу.
					leftOut.Add(member, via)
					last := &warnings[len(warnings)-1]
					leftOut.SourceID, last.LeftOut = last.SourceID, leftOut
				}
				edges[g.Tag] = groupMemberTags(g)
			}
		}
	}
	groupsDropped := false
	for pass := 0; pass <= len(groups); pass++ {
		gone := map[string]bool{}
		for _, g := range groups {
			if dropped[g] || len(groupMemberTags(g)) > 0 {
				continue
			}
			dropped[g] = true
			gone[g.Tag] = true
			reason := locale.Tf(emitGroupEmptyText, g.Tag)
			w := addr(g, reason)
			w.Code = codeGroupEmpty
			w.Params = map[string]string{"tag": g.Tag}
			warnings = append(warnings, w)
			debuglog.WarnLog("nodelink: %s", reason)
			groupsDropped = true
		}
		if len(gone) == 0 {
			break
		}
		for _, g := range groups {
			if dropped[g] {
				continue
			}
			for _, member := range groupMemberTags(g) {
				if gone[member] {
					dropMember(g, member, locale.T(emitMemberGroupGoneText))
				}
			}
		}
	}
	if groupsDropped {
		resolveDetours()
	}
	for _, u := range unavailable {
		warnings = append(warnings, u.warning())
	}

	if len(dropped) == 0 {
		return allNodes, warnings
	}
	kept := make([]*ParsedNode, 0, len(allNodes))
	for _, n := range allNodes {
		if n != nil && !dropped[n] {
			kept = append(kept, n)
		}
	}
	pruneNodesBySource(nodesBySource, kept)
	return kept, warnings
}

// resolveCanonicalDetour штампует detour узлу. Непустая причина — detour не
// проставлен. lostTarget непуст, когда цели нет (не разрешилась, выключена
// или сама выпала): ключ detour снят, узел живёт, такие узлы сводятся в одну
// запись detour_unavailable на пару источник→цель. Пустой lostTarget при
// непустой причине — detour на самого себя: носитель выпадает.
func resolveCanonicalDetour(n *ParsedNode, targets *NodeLinkTargets, dropped map[*ParsedNode]bool) (reason, lostTarget string) {
	if n.CanonicalDetour == nil {
		return "", ""
	}
	// Исключения для WireGuard ЗДЕСЬ НЕТ (проверено запуском ядра
	// 1.14.0-lx.28: endpoint/wireguard с `detour` стартует и честно
	// дозванивается через указанный outbound).
	//
	// Раньше detour у WG снимался молча «правилом модели», и настройка,
	// выставленная в форме — хоть личная у узла, хоть общая у папки, —
	// пропадала между состоянием и конфигом без единого слова. Для узлов
	// Proton поверх WARP это означало, что заданный маршрут просто не
	// работал.
	res := targets.Resolve(*n.CanonicalDetour)
	if res.Problem != "" {
		target := strings.TrimSpace(n.CanonicalDetour.Tag)
		if target == "" {
			target = res.Problem
		}
		delete(n.Outbound, buildDetourField)
		return locale.Tf(emitDetourUnresolvedText, n.Tag, res.Problem), target
	}
	if res.Node != nil && dropped[res.Node] {
		delete(n.Outbound, buildDetourField)
		return locale.Tf(emitDetourTargetDroppedText, n.Tag, res.Tag), res.Tag
	}
	if res.Tag == n.Tag {
		return locale.Tf(emitDetourSelfText, n.Tag), ""
	}
	if n.Outbound == nil {
		n.Outbound = map[string]interface{}{}
	}
	n.Outbound["detour"] = res.Tag
	fitWarpInsideDetour(n.Outbound)
	return "", ""
}

// buildDetourField — managed-поле тела, которое проставляет сборка
// (resolveCanonicalDetour).
const buildDetourField = "detour"

// Фразы отчёта сборки о detour. Константы живут в файле использования:
// проверка локализации (tools/l10n) резолвит locale.T(const) только по
// константам того же файла.
const (
	emitDetourUnavailableText = "%d node(s) now connect directly: detour target %q is unavailable"
	emitDetourFieldYieldText  = "node %q: %s removed — it cannot be combined with detour %q"
	// emitNotAppliedMarkText — пометка строки отчёта сборки, чьё правило
	// НЕ применено к авторскому телу (контракт 1.1.87).
	emitNotAppliedMarkText = "%s (not applied)"
)

// detourYield — поле, уступающее detour, и решение точки правки
// (nodeflow.Decide): Applied=false — тело авторское, правило мягкое, поле
// осталось.
type detourYield struct {
	registry.BodyYield
	Applied bool
}

// yieldToBuildDetour снимает с тела узла поля, которые реестр объявил
// несовместимыми с detour (registry.Registry.YieldsTo), и возвращает их.
// Правило — данные реестра; имён схем здесь нет. Снятие идёт через точку
// правки nodeflow.Decide: у авторского тела мягкое правило поле не снимает.
func yieldToBuildDetour(n *ParsedNode) []detourYield {
	if n == nil || n.Outbound == nil {
		return nil
	}
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	var out []detourYield
	for _, y := range reg.YieldsTo(n.Scheme, buildDetourField, n.Outbound) {
		apply, _ := nodeflow.Decide(n.Scheme, n.Authored, nodeflow.Warning{Code: y.Code, Path: y.Path})
		if apply {
			n.Outbound = withoutBodyPath(n.Outbound, strings.Split(y.Path, "."))
		}
		out = append(out, detourYield{BodyYield: y, Applied: apply})
	}
	return out
}

// withoutBodyPath — тело без поля по пути. Вложенные объекты копируются по
// пути к полю: они могут быть общими с состоянием.
func withoutBodyPath(m map[string]interface{}, parts []string) map[string]interface{} {
	if m == nil || len(parts) == 0 {
		return m
	}
	if len(parts) == 1 {
		delete(m, parts[0])
		return m
	}
	inner, ok := m[parts[0]].(map[string]interface{})
	if !ok {
		return m
	}
	cp := make(map[string]interface{}, len(inner))
	for k, v := range inner {
		cp[k] = v
	}
	m[parts[0]] = withoutBodyPath(cp, parts[1:])
	return m
}

// detourUnavailableGroup — узлы одного источника, потерявшие хоп из-за одной
// и той же недоступной цели detour.
type detourUnavailableGroup struct {
	w      EmissionWarning // адресат (источник)
	target string
	nodes  []string
}

func addDetourUnavailable(groups []detourUnavailableGroup, w EmissionWarning, target, node string) []detourUnavailableGroup {
	for i := range groups {
		if groups[i].w.SourceID == w.SourceID && groups[i].w.SourceLabel == w.SourceLabel && groups[i].target == target {
			groups[i].nodes = append(groups[i].nodes, node)
			return groups
		}
	}
	return append(groups, detourUnavailableGroup{w: w, target: target, nodes: []string{node}})
}

// warning — запись detour_unavailable группы: параметры реестра и запасной
// текст для лога и строки Sources.
func (g detourUnavailableGroup) warning() EmissionWarning {
	w := g.w
	w.Code = codeDetourUnavailable
	w.Params = map[string]string{
		"target": g.target,
		"count":  strconv.Itoa(len(g.nodes)),
		"tags":   detourMissingNodeList(g.nodes),
	}
	w.Text = registryWarningText(w.Code, w.Params,
		locale.Tf(emitDetourUnavailableText, len(g.nodes), g.target)+" ("+detourMissingNodeList(g.nodes)+")")
	return w
}

// detourMissingNodeList — имена снятых узлов для запасного текста; длинный
// список обрезается: папка на сотни узлов дала бы строку на экран.
func detourMissingNodeList(nodes []string) string {
	const shown = 5
	if len(nodes) <= shown {
		return strings.Join(nodes, ", ")
	}
	return strings.Join(nodes[:shown], ", ") + ", …"
}

// detectCanonicalDetourCycles — участники колец по рёбрам detour и
// handshake_detour (nodeDetourTarget) среди живых узлов. Граф функциональный (у узла не больше одного detour), поэтому
// обход тривиален: идём по единственному ребру, пока не упрёмся в уже
// посещённое.
func detectCanonicalDetourCycles(allNodes []*ParsedNode, dropped map[*ParsedNode]bool) []*ParsedNode {
	byTag := make(map[string]*ParsedNode, len(allNodes))
	for _, n := range allNodes {
		if n != nil && !dropped[n] && n.Tag != "" {
			if _, dup := byTag[n.Tag]; !dup {
				byTag[n.Tag] = n
			}
		}
	}
	const (
		white = 0
		grey  = 1
		black = 2
	)
	color := make(map[*ParsedNode]int, len(byTag))
	var cycled []*ParsedNode
	seen := make(map[*ParsedNode]bool)

	for _, start := range allNodes {
		if start == nil || dropped[start] || color[start] != white {
			continue
		}
		path := make([]*ParsedNode, 0, 8)
		cur := start
		for {
			if color[cur] == grey {
				at := -1
				for k, v := range path {
					if v == cur {
						at = k
						break
					}
				}
				if at >= 0 {
					for _, v := range path[at:] {
						if !seen[v] {
							seen[v] = true
							cycled = append(cycled, v)
						}
					}
				}
				break
			}
			if color[cur] == black {
				break
			}
			color[cur] = grey
			path = append(path, cur)

			if cur.Outbound == nil {
				break
			}
			next := nodeDetourTarget(cur)
			if next == "" {
				break
			}
			target := byTag[next]
			if target == nil {
				break // цель — группа/Направление, у неё detour'а нет
			}
			cur = target
		}
		for k := len(path) - 1; k >= 0; k-- {
			color[path[k]] = black
		}
	}
	return cycled
}

// Фразы отчёта сборки об Auto-группах. Константы живут в файле
// использования: проверка локализации (tools/l10n) резолвит locale.T(const)
// только по константам того же файла.
const (
	emitGroupMemberLostText     = "group %q: member %q left the group (%s)"
	emitMemberDroppedReasonText = "the node fell out of the config"
	emitGroupEmptyText          = "group %q is not emitted: no members left (an empty group breaks core startup)"
	emitGroupDefaultDroppedText = "group %q: default %q is not among the members — the key was dropped"
)

// groupMemberLostWarning — запись group_member_dropped с причиной: отчёт
// переводит запись по коду, а читающему лог нужно знать, почему член выбыл, —
// причина идёт в скобках к тексту реестра.
func groupMemberLostWarning(groupTag, member, why string) EmissionWarning {
	fallback := locale.Tf(emitGroupMemberLostText, groupTag, member, why)
	w := EmissionWarning{
		Code:   codeGroupMemberDropped,
		Params: map[string]string{"tag": groupTag, "member": member},
	}
	if text := registryWarningText(w.Code, w.Params, ""); text != "" {
		w.Text = text + " (" + why + ")"
	} else {
		w.Text = fallback
	}
	debuglog.WarnLog("nodelink: %s", fallback)
	return w
}

// resolveCanonicalGroup сводит состав Auto-группы: члены → финальные теги,
// битые и выключенные выпадают с предупреждением (prune). Записи без
// адресата — его проставляет вызывающий.
func resolveCanonicalGroup(n *ParsedNode, targets *NodeLinkTargets, dropped map[*ParsedNode]bool) []EmissionWarning {
	var warnings []EmissionWarning
	members := make([]interface{}, 0, len(n.CanonicalGroupMembers))
	seen := make(map[string]struct{}, len(n.CanonicalGroupMembers))
	for _, link := range n.CanonicalGroupMembers {
		resolved, why := targets.ResolveMember(link)
		wholeContainer := configtypes.IsContainerLinkType(link.Type)
		if why == "" && !wholeContainer && len(resolved) == 1 &&
			resolved[0].Node != nil && dropped[resolved[0].Node] {
			why = locale.T(emitMemberDroppedReasonText)
		}
		if why == "" && resolved[0].Tag == n.Tag {
			why = locale.T(emitMemberRingReasonText) // группа сама себе член
		}
		if why != "" {
			warnings = append(warnings, groupMemberLostWarning(n.Tag, memberLinkName(link), why))
			continue
		}
		for _, res := range resolved {
			// Весь контейнер: выпавший узел просто не входит в раскрытие —
			// это состав «на момент сборки», а не потерянная ссылка.
			if res.Node != nil && dropped[res.Node] {
				continue
			}
			if _, dup := seen[res.Tag]; dup || res.Tag == n.Tag {
				continue
			}
			seen[res.Tag] = struct{}{}
			members = append(members, res.Tag)
		}
	}
	if n.Outbound == nil {
		n.Outbound = map[string]interface{}{}
	}
	n.Outbound[configtypes.GroupMembersKey] = members

	// default — только у selector и только из состава: ядро отвергает ВЕСЬ
	// конфиг, если умолчание не входит в группу.
	delete(n.Outbound, "default")
	if def := n.CanonicalGroupDefault; def != nil && strings.TrimSpace(def.Tag) != "" {
		groupType, _ := n.Outbound["type"].(string)
		if groupType != "selector" {
			// urltest со stray default не плодим (форма канона).
			return warnings
		}
		// Умолчание — такая же ссылка, как член: резолв по СВОЕМУ адресу, а
		// не по контейнеру первого члена.
		res := targets.Resolve(*def)
		if res.Problem == "" {
			if _, inList := seen[res.Tag]; inList {
				n.Outbound["default"] = res.Tag
				return warnings
			}
		}
		fallback := locale.Tf(emitGroupDefaultDroppedText, n.Tag, def.Tag)
		w := EmissionWarning{
			Code:   codeGroupDefaultDropped,
			Params: map[string]string{"tag": n.Tag, "default": def.Tag},
		}
		if w.Text = registryWarningText(w.Code, w.Params, ""); w.Text == "" {
			w.Text = fallback
		}
		warnings = append(warnings, w)
		debuglog.WarnLog("nodelink: %s", fallback)
	}
	return warnings
}

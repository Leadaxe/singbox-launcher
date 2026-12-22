// Package config: outbound_generator.go — генерация outbounds для sing-box из ParserConfig и подписок.
//
// # Логика работы
//
// Вход: ParserConfig (источники подписок proxies, глобальные селекторы outbounds) и функция загрузки нод.
// Выход: массив JSON-строк для вставки в config.json (ноды + локальные селекторы + глобальные селекторы).
//
// Зачем три прохода:
//   - Селекторы могут ссылаться друг на друга через addOutbounds (например "proxy-out" включает "auto-proxy-out").
//   - Пустой селектор (0 нод и все динамические addOutbounds тоже пустые) не должен попадать в конфиг и не должен
//     учитываться как валидный addOutbound у других. Поэтому сначала собираем все селекторы и только ноды (pass 1),
//     затем в порядке зависимостей считаем «полный» размер каждого и флаг isValid (pass 2), затем генерируем JSON
//     только для валидных и с отфильтрованным списком addOutbounds (pass 3).
//
// Этапы:
//
//  1. Загрузка нод: для каждого proxy source вызывается loadNodesFunc → allNodes, nodesBySource.
//  2. Генерация JSON нод: каждый ParsedNode → одна или две JSON-строки (GenerateNodeJSON; при Jump — SOCKS затем основной с detour).
//  3. Pass 1 — buildOutboundsInfo: по конфигу строим map[tag]*outboundInfo для всех селекторов (локальных и глобальных),
//     для каждого — отфильтрованные ноды и начальный outboundCount = len(filteredNodes). isValid пока false.
//  4. Pass 2 — computeOutboundValidity: топологическая сортировка по графу зависимостей addOutbounds;
//     в этом порядке для каждого селектора считаем outboundCount = nodes + число валидных addOutbounds (динамические
//     с outboundCount > 0 + константы типа direct-out). isValid = (outboundCount > 0).
//  5. Pass 3 — generateSelectorJSONs: для каждого селектора с isValid == true вызываем GenerateSelectorWithFilteredAddOutbounds
//     (в список addOutbounds попадают только валидные динамические и константы). Итог: срез JSON локальных и глобальных селекторов.
//
// Итоговый порядок в OutboundsJSON: [ ноды..., локальные селекторы..., глобальные селекторы... ].
//
// Фильтрация нод для селекторов задаётся в ParserConfig (filters: literal, /regex/i, !literal, !/regex/i по полям tag, host, scheme и т.д.).
// Реализация фильтров — в outbound_filter.go (filterNodesForSelector, matchesFilter, matchesPattern и др.).
//
// Разбиение по файлам (SPEC 070): этот файл — публичные генераторы
// (GenerateNodeJSON, GenerateSelectorWithFilteredAddOutbounds, GenerateEndpointJSON,
// GenerateOutboundsFromParserConfig); трёхпроходный алгоритм валидности —
// outbound_validity.go; низкоуровневые JSON-хелперы — outbound_jsonbuilder.go;
// фильтры нод — outbound_filter.go.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// OutboundGenerationResult is the return value of GenerateOutboundsFromParserConfig: slice of JSON strings
// (nodes, then local selectors, then global selectors) and counts for each category.
// Endpoint-scheme nodes (wireguard, tailscale — see IsEndpointScheme) go to
// EndpointsJSON (sing-box endpoints), not OutboundsJSON.
type OutboundGenerationResult struct {
	OutboundsJSON        []string // Generated JSON lines for outbounds array (nodes, then local, then global selectors)
	EndpointsJSON        []string // Generated JSON lines for endpoints array (endpoint-scheme nodes only)
	NodesCount           int      // Number of node outbounds (non-endpoint schemes)
	EndpointsCount       int      // Number of endpoint-scheme nodes
	LocalSelectorsCount  int      // Number of local (per-source) selectors
	GlobalSelectorsCount int      // Number of global selectors
	// Per-source outcomes (only enabled sources are counted; disabled sources
	// don't participate). A source counts as failed if loadNodesFunc returned
	// an error OR returned zero nodes — silent-empty is failure from the
	// user's point of view.
	TotalSources     int
	SucceededSources int
	FailedSources    int
	// CoreSkips — узлы, снятые узловым гейтом ядра (SPEC 142 волна 5):
	// ядро не умеет их протокол или поле (требование и код — в реестре,
	// `on_core_unsupported`). Один такой узел завалил бы `sing-box check`
	// для всего конфига, поэтому он снимается, а причина едет в UI. Одна
	// запись на пару (код, схема), в порядке первой встречи.
	CoreSkips []CoreSkip

	// EmptyDirections — Направления, чей фильтр не поймал ни одного узла
	// (SPEC 104). Отображаемые имена, для превью и статуса: в конфиг такое
	// направление уезжает с запасным составом [block, direct], то есть
	// молча блокирует трафик своих правил — пользователь обязан узнать.
	//
	// Заполняется ТОЛЬКО когда виноват фильтр: пустой фильтр при нуле узлов
	// — это «подписка не загрузилась», и чинить надо её.
	EmptyDirections []string

	// BrokenChains — источники-цепочки (SPEC 110), не ставшие узлами: ядро
	// без `with_lx_chain`, недошедшая позиция, нарушенный инвариант.
	// Пользователь обязан узнать, почему настроенный маршрут не работает, —
	// молча выпавшая цепочка выглядит как «лаунчер потерял настройку».
	BrokenChains []ChainDegradation

	// ChainCycles — цепочки, не вошедшие в состав Направления, через
	// которое проходят (SPEC 110 T9). Ядро на таком не падает, но маршрут
	// вышел бы не тот, что задуман, — пользователь должен узнать, почему
	// его цепочки нет в группе.
	ChainCycles []ChainCycle

	// DetourCycles — узлы, не вошедшие в состав группы, через которую ходят
	// своим detour (SPEC 077 follow-up). Ядро на таком кольце отвергает ВЕСЬ
	// конфиг, и сообщение показывает не на тот узел, который пользователь
	// трогал, — он обязан узнать причину отсюда.
	DetourCycles []DetourCycle

	// ExcludedSources — источники, целиком выпавшие из конфига fail-closed:
	// detour-хоп не разрешился (SPEC 112-B часть B). До этого исключение было
	// видно только в логе, а строка источника в Wizard выглядела здоровой
	// («галка + N nodes») — ровно парадокс Proton NL: настройка на месте,
	// трафика нет, и связи между этими фактами пользователю не показывали.
	ExcludedSources []SourceExclusion

	// ParseFailedSources — источники, которые не дали конфигу НИ ОДНОГО узла:
	// не фетчнулись, или фетчнулись и разобрались в ноль (SPEC 115).
	//
	// Отдельно от ExcludedSources, потому что это разные события с разной
	// подсказкой пользователю: исключённый источник узлы дал, но выпал из
	// конфига из-за ссылки; этот не дал ничего, и чинить надо саму подписку.
	// До SPEC 115 второе жило одним WARN «source returned zero nodes (counted
	// as failed)» — в UI не было ничего, и строка Sources выглядела здоровой.
	//
	// Reason у записи — компактная человекочитаемая причина от разбора
	// (первые несколько РАЗНЫХ), а не стенограмма на 500 строк.
	ParseFailedSources []SourceExclusion

	// EmissionWarnings — деградации ЭМИССИИ из материализованных nodes[]
	// (SPEC 118 W4): битое тело узла, выпавший член Auto-группы, снятое
	// умолчание, непойманная позиция цепочки, столкновение тегов в гарде.
	//
	// Отдельно от ParseFailedSources: там причины РАЗБОРА тела (он теперь
	// живёт только в fetch и пишет свои строки в updateStatus), здесь —
	// причины сборки. Оба потока сходятся в отчёте «Итога».
	//
	// SPEC 116 W12 (фикс 3): запись, а не строка — у деградации эмиссии есть
	// адресат (источник или Направление), и отчёт обязан его знать, чтобы ⚠
	// встал у виновной строки, а не под общим субъектом "emission".
	EmissionWarnings []EmissionWarning

	// NodeOrigins — финальный тег узла → источник, из которого он приехал
	// (SPEC 113-B). Нужен последнему рубежу: граф-санитайзер (core/build)
	// видит только теги, а выбросив узел за висячий detour, обязан назвать
	// пользователю ИСТОЧНИК, у которого сломался переход. Селекторы и
	// Направления сюда не попадают — у них источника нет.
	NodeOrigins map[string]NodeOrigin
	// RecordFlags — финальный тег узла → поля его записи (D-134), только у
	// узлов, где поднят хотя бы один флаг.
	RecordFlags map[string]configtypes.NodeRecordFlags

	// NodeLinks — финальный тег узла → его идентичность в состоянии
	// ({FolderID, сырой тег}), SPEC 132.
	//
	// Обратный путь страховки: ядро отвергло конфиг и назвало ТЕГ, а
	// выключать надо запись в state.json. Пересчитать этот путь снаружи
	// нельзя — тег-политика с переменными (`{$num}`) раскрывается только
	// эмиссией, и суффикс глобальной уникализации знает тоже только она.
	// Отсюда решение: карту отдаёт та же сборка, которая теги и выдала
	// (PARSING_PRINCIPLES §9.3).
	//
	// Попадают ТОЛЬКО узлы канона. Селекторы, Направления, группы шаблона,
	// `direct`/`block` и хопы, собранные не из канона, узлами не являются:
	// их тег не сопоставляется, и страховка на них не действует.
	NodeLinks map[string]configtypes.NodeLink
}

// NodeOrigin — чей это узел: ULID источника и его человеческая подпись.
type NodeOrigin struct {
	SourceID    string
	SourceLabel string
	// Container — узел подписки или папки, а не корневой (SPEC 205).
	Container bool
}

// SourceExclusion — один исключённый источник и почему.
//
// SourceID — ULID (ProxySource.ID): по нему строка Wizard → Sources находит
// СВОЮ пометку. Пустой id (конфиг собран не из состояния) оставляет запись
// пригодной только для тоста — привязать её к строке не к чему.
type SourceExclusion struct {
	SourceID    string
	SourceLabel string
	Reason      string
}

// unknownParseFailureReason — что показать, когда источник дал ноль узлов, а
// причин разбор не назвал.
//
// Такое бывает штатно: тело прочиталось, но всё содержимое отсеяли skip-правила
// или отметки выключения узлов. Молчать тут нельзя — пользователь всё равно
// видит источник без узлов, — но и выдумывать причину тоже: формулировка
// говорит ровно то, что известно.
const unknownParseFailureReason = "the source produced no nodes (nothing left after parsing and filters)"

// sourceParseFailure собирает запись о источнике, не давшем ни одного узла.
//
// Причины склеиваются в ОДНУ строку: адресат — строка списка Sources и строка
// отчёта, а там место под одну фразу. Компактность гарантирована выше
// (ParseFailureReasons), поэтому склейка не может разрастись.
func sourceParseFailure(ps ProxySource, reasons []string) SourceExclusion {
	label := strings.TrimSpace(ps.Label)
	if label == "" {
		label = strings.TrimSpace(ps.Source)
	}
	reason := strings.Join(prependProviderAnnounce(ps.ProviderAnnounce, reasons), "; ")
	if strings.TrimSpace(reason) == "" {
		reason = unknownParseFailureReason
	}
	return SourceExclusion{SourceID: ps.ID, SourceLabel: label, Reason: reason}
}

// prependProviderAnnounce ставит сообщение провайдера ПЕРВОЙ причиной.
//
// Когда подписка отдаёт ноль узлов, лучший диагноз обычно уже написан самим
// провайдером («⚠️ Произошла ошибка при получении подписки. Попробуйте позже
// или обратитесь в службу поддержки») — наши синтезированные причины («empty
// user id…») объясняют, ЧТО мы увидели в теле, а провайдер объясняет, ПОЧЕМУ
// тело такое. Второе ближе к корню, поэтому идёт первым.
//
// ГРАНИЦА ДОВЕРИЯ: текст чужой и вставляется как ДАННЫЕ, помеченные
// источником. Он ничего не решает — ни состав узлов, ни достоверность разбора
// (SPEC 113-A), — и только показывается.
func prependProviderAnnounce(announce string, reasons []string) []string {
	announce = strings.TrimSpace(announce)
	if announce == "" {
		return reasons
	}
	head := fmt.Sprintf("provider says: %s", announce)
	return append([]string{head}, reasons...)
}

// appendReason доливает причину к уже собранным, не плодя дублей.
func appendReason(reasons []string, extra string) []string {
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return reasons
	}
	for _, r := range reasons {
		if r == extra {
			return reasons
		}
	}
	return append(append([]string(nil), reasons...), extra)
}

// CoreSkip — узлы одной схемы, снятые узловым гейтом ядра с одним кодом.
type CoreSkip struct {
	// Code — код реестра (`on_core_unsupported.code`).
	Code string
	// Scheme — схема снятых узлов.
	Scheme string
	// Reason — причина словами (первая встреченная для пары код+схема).
	Reason string
	// Nodes — сколько узлов снято.
	Nodes int
}

// Summary — строка для статуса обновления, предупреждений сборки и ошибки
// «узлов не осталось».
func (s CoreSkip) Summary() string {
	return fmt.Sprintf("%d %s node(s) skipped: %s", s.Nodes, s.Scheme, s.Reason)
}

// coreSkipTally копит CoreSkip по паре (код, схема) в порядке встречи.
type coreSkipTally struct {
	list  []CoreSkip
	index map[string]int
}

func (t *coreSkipTally) add(scheme string, r *nodeflow.CoreRefusal) {
	key := r.Code + "|" + scheme
	if t.index == nil {
		t.index = map[string]int{}
	}
	if i, ok := t.index[key]; ok {
		t.list[i].Nodes++
		return
	}
	t.index[key] = len(t.list)
	t.list = append(t.list, CoreSkip{Code: r.Code, Scheme: scheme, Reason: r.Reason, Nodes: 1})
}

// Полевого гейта tls.reality.key_share здесь БОЛЬШЕ НЕТ (SPEC 131 W2c):
// частная проба на одно поле заменена табличной проверкой по реестру
// (`min_core` в registry/tls.json, node_build_gate.go). Узловые гейты тоже
// табличные: nodeflow.NodeCoreRefusal по `on_core_unsupported` реестра.

// GenerateNodeJSON returns a single JSON object string for one proxy node (sing-box outbound).
// Field order and presence follow sing-box expectations. Supports: vless, vmess, trojan, shadowsocks, hysteria, hysteria2, tuic, naive, masque, anytls, ssh, socks.
// Includes optional TLS (including reality), transport (ws/http/grpc), and protocol-specific options.
// Returned string ends with a trailing comma and may include a leading comment line (node label) for readability.
func GenerateNodeJSON(node *ParsedNode) (string, error) {
	body, err := GenerateNodeJSONBare(node)
	if err != nil {
		return "", err
	}
	return wrapOutboundForConfig(body, node.Label, node.Scheme != SchemeGroup && !node.EmitRaw), nil
}

// GenerateNodeJSONBare — тот же outbound, но ГОЛЫМ JSON-объектом: без строки
// комментария с именем узла, без обёрточного таба и без хвостовой запятой.
//
// Нужен всем, кто не собирает config.json, а разбирает результат эмиссии
// обратно (подпись содержимого, миграция legacy-ключей). Раньше они звали
// GenerateNodeJSON и резали обёртку строковым поиском первой `{` — а она
// находилась внутри имени узла («SG {премиум} 1») и разбор молча ломался.
// Формой обёртки владеет ТОЛЬКО config build, потребители подписи её не
// видят.
func GenerateNodeJSONBare(node *ParsedNode) (string, error) {
	// SPEC 094 A5: a group imported from a sing-box config is a node in the
	// subscription's own list, not a separate entry in the wizard's outbound
	// configurator. It carries no server/server_port, so it gets its own
	// emitter rather than threading "skip these fields" through the whole
	// per-scheme switch below.
	// SPEC 118 W4: узел из материализованных nodes[] несёт ГОТОВОЕ тело —
	// ровно то, что эмиттер написал в момент материализации, минус tag и
	// detour. Возвращаем их на прежние места и отдаём как есть: второй
	// проход через per-scheme ветку был бы вторым источником правды о форме
	// outbound'а и разъехался бы при первой правке эмиттера.
	if len(node.EmitBody) > 0 {
		return generateCanonicalBodyJSON(node)
	}

	if node.Scheme == SchemeGroup {
		return generateGroupNodeJSON(node)
	}

	// Manual config_json node: the map is the source of truth — serializing
	// it as-is is the whole point (types and fields the per-scheme switch
	// below does not know about must survive). Only tag/detour are restamped.
	if node.EmitRaw {
		return generateRawNodeJSON(node)
	}

	// Всё остальное — НОВЫЙ КОНВЕЙЕР. Здесь стояла цепочка per-scheme веток
	// на 366 строк: второй экземпляр правил, уже описанных реестром
	// (utls_fp_unknown, reality_key_share_invalid, конфликты и enum flow — их
	// копии жили в outbound_tls_emit.go), и вечный источник расхождения с ним.
	// Решение владельца 19.09.2026: «Никаких копий в старых эмиттерах не должно
	// быть — все проверки должны идти по новой схеме» (контракт 1.1.11).
	//
	// Форма тела при этом та же: конвейер пишет ключи в порядке body.order
	// реестра, то есть в порядке структур ядра, — а именно его прежний switch
	// и воспроизводил руками. Отличия там, где реестр ПРАВИЛЬНЕЕ: мусор
	// снимается, дефолты, без которых ядро не собирает outbound,
	// материализуются, регистр приводится (DRIFT §12).
	body, _, drop := materializeParsedNodeBody(node)
	if drop != nil {
		return "", fmt.Errorf("%s: %s", node.Scheme, dropReason(drop))
	}
	// tag и detour владеет МОДЕЛЬ узла, а не тело (SPEC Т2), и конвейер их
	// снимает. Для config.json они обязаны вернуться на свои места — тем же
	// способом, что у узла с готовым телом (generateCanonicalBodyJSON).
	return stampTagAndDetour(body, node)
}

// wrapOutboundForConfig одевает голый outbound в форму строки config.json:
// таб, необязательная строка-комментарий с именем узла и хвостовая запятая для
// сборки массива.
//
// alwaysComment сохраняет исторический вид per-scheme узлов: у них комментарий
// печатался даже при пустом имени (пустая `// `-строка), а у групп и ручного
// JSON — только когда имя есть. Формат конфига руками правят и глазами читают,
// поэтому расхождение оставлено как было.
func wrapOutboundForConfig(body, label string, alwaysComment bool) string {
	comment := sanitizeOutboundLineComment(label)
	if comment == "" && !alwaysComment {
		return "\t" + body + ","
	}
	return fmt.Sprintf("\t// %s\n\t%s,", comment, body)
}

// GenerateSelectorWithFilteredAddOutbounds builds one selector/urltest outbound as a JSON string.
// Used in pass 3: only valid selectors are generated, and addOutbounds are filtered so that
// dynamic refs point only to selectors with isValid == true; constants (e.g. direct-out, auto-proxy-out) are always included.
// Nodes are filtered by outboundConfig.Filters (tag, host, scheme, etc.; literal and /regex/i). default is set from preferredDefault when specified.
// Returned string is one line (or comment + line), with trailing comma, ready to concatenate into the outbounds array.
func GenerateSelectorWithFilteredAddOutbounds(
	allNodes []*ParsedNode,
	outboundConfig Direction,
	outboundsInfo map[string]*outboundInfo,
	forGlobalOutbound bool,
	exposeCandidates []exposeTagCandidate,
) (string, error) {
	// Filter nodes based on filters (version 3)
	filterMap := outboundConfig.Filters
	debuglog.DebugLog("Parser: GenerateSelectorWithFilteredAddOutbounds for '%s' (type: %s): filters=%v, addOutbounds=%v, allNodes=%d",
		outboundConfig.Tag, outboundConfig.Type, filterMap, outboundConfig.AddOutbounds, len(allNodes))

	filteredNodes := filterNodesForSelector(allNodes, filterMap)
	// SPEC 110 T9: тот же запрет, что на проходе 1 — состав считается здесь
	// заново, и без повторной проверки цепочка вернулась бы в группу,
	// через которую сама и проходит.
	passEdges := chainHopsByTag(allNodes)
	if info := outboundsInfo[outboundConfig.Tag]; info != nil && info.passEdges != nil {
		passEdges = info.passEdges // те же рёбра, что судили состав на проходе 1 (SPEC 201)
	}
	filteredNodes, _ = dropChainsThroughDirection(filteredNodes, outboundConfig.Tag, passEdges)
	// SPEC 077 follow-up: тот же запрет для detour — состав считается здесь
	// заново, и без повторной проверки узел вернулся бы в группу, через
	// которую сам ходит.
	filteredNodes, _ = dropNodesDetouringThroughGroup(filteredNodes, outboundConfig.Tag)
	// Двойник — член родителя: через родителя ходить и входить в двойник
	// нельзя тем же кольцом (контракт 1.1.221).
	filteredNodes, _ = dropNodesDetouringThroughGroup(filteredNodes, outboundConfig.TwinOf)
	debuglog.DebugLog("Parser: filterNodesForSelector returned %d nodes for '%s'", len(filteredNodes), outboundConfig.Tag)

	// Build outbounds list with unique tags
	// Pre-allocate with estimated capacity to reduce allocations
	estimatedSize := len(outboundConfig.AddOutbounds) + len(filteredNodes)
	if forGlobalOutbound {
		estimatedSize += len(exposeCandidates)
	}
	outboundsList := make([]string, 0, estimatedSize)
	seenTags := make(map[string]bool, estimatedSize)
	duplicateCountInSelector := 0

	// Add addOutbounds first (version 3) - only valid dynamic ones + all constants
	addOutboundsList := outboundConfig.AddOutbounds
	if len(addOutboundsList) > 0 {
		debuglog.DebugLog("Parser: Processing %d addOutbounds for selector '%s'", len(addOutboundsList), outboundConfig.Tag)
		for _, tag := range addOutboundsList {
			if seenTags[tag] {
				duplicateCountInSelector++
				debuglog.DebugLog("Parser: Skipping duplicate tag '%s' in addOutbounds for selector '%s'", tag, outboundConfig.Tag)
				continue
			}

			if addInfo, exists := outboundsInfo[tag]; exists {
				// This is a dynamically created outbound - check if it's valid
				if addInfo.isValid {
					outboundsList = append(outboundsList, tag)
					seenTags[tag] = true
					debuglog.DebugLog("Parser: Adding valid dynamic addOutbound '%s' to selector '%s'", tag, outboundConfig.Tag)
				} else {
					debuglog.DebugLog("Parser: Skipping invalid (empty) dynamic addOutbound '%s' for selector '%s'", tag, outboundConfig.Tag)
				}
			} else {
				// This is a constant from template (direct-out, auto-proxy-out, etc.)
				// Constants always exist, always add them
				outboundsList = append(outboundsList, tag)
				seenTags[tag] = true
				debuglog.DebugLog("Parser: Adding constant addOutbound '%s' to selector '%s'", tag, outboundConfig.Tag)
			}
		}
	}

	// Add filtered node tags (without duplicates)
	debuglog.DebugLog("Parser: Processing %d filtered nodes for selector '%s'", len(filteredNodes), outboundConfig.Tag)
	for _, node := range filteredNodes {
		if !seenTags[node.Tag] {
			outboundsList = append(outboundsList, node.Tag)
			seenTags[node.Tag] = true
		} else {
			duplicateCountInSelector++
			debuglog.DebugLog("Parser: Skipping duplicate tag '%s' in filtered nodes for selector '%s'", node.Tag, outboundConfig.Tag)
		}
	}

	// SPEC 104: auto-группа Направления не принимает группы подписок (см.
	// addExposeTagEdges) — иначе urltest мерил бы выбор внутренней группы,
	// а не сервер.
	if forGlobalOutbound && len(exposeCandidates) > 0 && outboundConfig.TwinOf == "" {
		exposeSeen := make(map[string]struct{}, len(exposeCandidates))
		for _, c := range exposeCandidates {
			if _, dup := exposeSeen[c.Tag]; dup {
				continue
			}
			if !SelectorFiltersAcceptNode(outboundConfig.Filters, ExposeTagSyntheticNode(c.Tag, c.Comment)) {
				continue
			}
			if addInfo, exists := outboundsInfo[c.Tag]; exists && !addInfo.isValid {
				continue
			}
			exposeSeen[c.Tag] = struct{}{}
			if seenTags[c.Tag] {
				continue
			}
			outboundsList = append(outboundsList, c.Tag)
			seenTags[c.Tag] = true
			debuglog.DebugLog("Parser: Adding expose tag '%s' to global selector '%s'", c.Tag, outboundConfig.Tag)
		}
	}

	// Check if we have any outbounds at all (addOutbounds + filteredNodes + expose)
	if len(outboundsList) == 0 {
		debuglog.DebugLog("Parser: No outbounds (neither addOutbounds nor filteredNodes) for %s '%s'", outboundConfig.Type, outboundConfig.Tag)
		return "", nil
	}

	if duplicateCountInSelector > 0 {
		debuglog.DebugLog("Parser: Removed %d duplicate tags from selector '%s' outbounds list", duplicateCountInSelector, outboundConfig.Tag)
	}
	debuglog.DebugLog("Parser: Selector '%s' will have %d unique outbounds", outboundConfig.Tag, len(outboundsList))

	// Determine default - only if preferredDefault is specified in config (version 3)
	preferredDefaultMap := outboundConfig.PreferredDefault
	defaultTag := ""
	if len(preferredDefaultMap) > 0 {
		// Find first node matching preferredDefault filter
		preferredFilter := convertFilterToStringMap(preferredDefaultMap)
		for _, node := range filteredNodes {
			if matchesFilter(node, preferredFilter) {
				defaultTag = node.Tag
				break
			}
		}
	}
	// Note: We do NOT automatically set default to first node if preferredDefault is not specified
	// This allows urltest/selector to work without a default value when preferredDefault is not configured

	// SPEC 104: у Направления с автовыбором умолчанием становится его
	// auto-группа — ради неё её и включали. Только если пользовательский
	// preferredDefault ничего не поймал: явный выбор узла важнее.
	//
	// Обязательная проверка вхождения в outboundsList: sing-box отвергает
	// конфиг, где `default` не входит в `outbounds`, а двойник мог
	// отфильтроваться как пустой (проход 2).
	if defaultTag == "" && outboundConfig.TwinTag != "" {
		for _, t := range outboundsList {
			if t == outboundConfig.TwinTag {
				defaultTag = t
				break
			}
		}
	}

	// Последний рубеж: `default` ОБЯЗАН входить в состав — иначе ядро
	// отвергает ВЕСЬ конфиг («default outbound not found»), то есть
	// пользователь остаётся без VPN из-за одной группы.
	//
	// Проверка стоит здесь, а не в каждой ветке выше, потому что источников
	// у `default` несколько (preferredDefault по фильтру, auto-группа,
	// шаблон/пресет), а условие для всех одно. Раньше её делала только
	// ветка auto-группы, и значение, пришедшее из шаблона, уезжало в конфиг
	// непроверенным: `default: "proxy-out"` при снятой галке «proxy-out»
	// в составе не давал ядру стартовать.
	//
	// Выбрасываем ключ, а не подставляем первый попавшийся узел: `default` —
	// это осознанный выбор пользователя, и подмена его чужим узлом молча
	// увела бы трафик не туда. Без ключа селектор берёт первый элемент
	// состава — ровно то же, что делает ядро по умолчанию.
	if defaultTag != "" {
		inList := false
		for _, t := range outboundsList {
			if t == defaultTag {
				inList = true
				break
			}
		}
		if !inList {
			debuglog.WarnLog("Parser: default %q of group %q is not among its members — key removed "+
				"(otherwise the core will not start)", defaultTag, outboundConfig.Tag)
			defaultTag = ""
		}
	}

	// Build selector JSON with correct field order
	var parts []string

	// 1. tag
	parts = append(parts, fmt.Sprintf(`"tag":%s`, marshalJSONString(outboundConfig.Tag)))

	// 2. type
	parts = append(parts, fmt.Sprintf(`"type":%s`, marshalJSONString(outboundConfig.Type)))

	// 3. default (if present) - BEFORE outbounds
	if defaultTag != "" {
		parts = append(parts, fmt.Sprintf(`"default":%s`, marshalJSONString(defaultTag)))
	}

	// 4. outbounds
	outboundsJSON, _ := json.Marshal(outboundsList)
	parts = append(parts, fmt.Sprintf(`"outbounds":%s`, string(outboundsJSON)))

	// 5. interrupt_exist_connections (if present)
	if val, ok := outboundConfig.Options["interrupt_exist_connections"]; ok {
		if boolVal, ok := val.(bool); ok {
			parts = append(parts, fmt.Sprintf(`"interrupt_exist_connections":%v`, boolVal))
		} else {
			valJSON, _ := json.Marshal(val)
			parts = append(parts, fmt.Sprintf(`"interrupt_exist_connections":%s`, string(valJSON)))
		}
	}

	// 6. Other options — emitted in sorted key order for a deterministic config.
	// A map range is unordered, which makes byte-exact golden fixtures flaky
	// (e.g. urltest mode/balancer pair swapping position); sorting fixes that
	// and is harmless for sing-box (object key order is not significant).
	sanitizeBalancerOptions(outboundConfig.Options)
	optKeys := make([]string, 0, len(outboundConfig.Options))
	for key := range outboundConfig.Options {
		if key == "interrupt_exist_connections" {
			continue
		}
		// `default` из options проходит ту же проверку вхождения в состав,
		// что и вычисленный выше, и по той же причине: ядро отвергает ВЕСЬ
		// конфиг, если умолчание не входит в группу.
		//
		// Проверять обязательно и здесь: значение приходит из шаблона, где
		// оно согласовано с шаблонным же составом, а пользователь состав
		// правит (снял галку `proxy-out` — и шаблонный `default:
		// "proxy-out"` повис). Плюс при непустом defaultTag ключ вышел бы
		// вторым в том же объекте.
		if key == "default" {
			if defaultTag != "" {
				continue // уже выпущен выше, дубль не нужен
			}
			val, _ := outboundConfig.Options[key].(string)
			inList := false
			for _, t := range outboundsList {
				if t == val {
					inList = true
					break
				}
			}
			if !inList {
				debuglog.WarnLog("Parser: default %q of group %q is not among its members — key removed "+
					"(otherwise the core will not start)", val, outboundConfig.Tag)
				continue
			}
		}
		optKeys = append(optKeys, key)
	}
	sort.Strings(optKeys)
	for _, key := range optKeys {
		valJSON, _ := json.Marshal(outboundConfig.Options[key])
		parts = append(parts, fmt.Sprintf(`%s:%s`, marshalJSONString(key), string(valJSON)))
	}

	// Build final JSON
	jsonStr := "{" + strings.Join(parts, ",") + "}"

	// Строчная подпись над группой в config.json — для того, кто читает
	// конфиг глазами.
	//
	// Только Comment: отдельного имени у Направления нет (контракт 0.9.0),
	// а его тег стоит строкой ниже в самом JSON — дублировать его
	// комментарием значит писать одно и то же дважды подряд.
	note := outboundConfig.Comment
	result := ""
	if note != "" {
		result = fmt.Sprintf("\t// %s\n", sanitizeOutboundLineComment(note))
	}
	result += fmt.Sprintf("\t%s,", jsonStr)

	return result, nil
}

// sanitizeBalancerOptions enforces the sing-box-lx urltest load-balancing
// sentinel contract before emit (SPEC 088 / core SPEC 019). The core treats a
// balancer.sticky_hash of length 0 as "omitted" → the core's default stickiness
// (["process","domain"] before 1.14.10-lx.58 and 1.15.0-lx.1-rc.7, by site
// since), NOT as "off". Stickiness is disabled only by the
// explicit sentinel ["none"]. So a bare empty sticky_hash ([]) in the options
// is meaningless and misleading: drop it, letting the core apply its default.
// A malformed balancer (not a map) is left untouched — sing-box check will
// reject it before RebuildConfigIfDirty writes the config (fail-closed).
func sanitizeBalancerOptions(opts map[string]interface{}) {
	if opts == nil {
		return
	}
	balancer, ok := opts["balancer"].(map[string]interface{})
	if !ok {
		return
	}
	sh, ok := balancer["sticky_hash"]
	if !ok {
		return
	}
	empty := false
	switch v := sh.(type) {
	case []interface{}:
		empty = len(v) == 0
	case []string:
		empty = len(v) == 0
	case nil:
		empty = true
	}
	if empty {
		delete(balancer, "sticky_hash")
	}
}

// GenerateEndpointJSON returns a single JSON object string for one endpoint-scheme
// node (sing-box endpoints array): wireguard or tailscale, see IsEndpointScheme.
// node.Outbound must contain the full endpoint map built by the parser.
// Uses node.Tag (with tag_prefix applied by source) for the endpoint "tag" so selectors can reference it.
// Returned string is pretty-printed (multi-line); trailing comma is added by the caller when inserting into the array.
//
// SPEC 122: only this (config-bound) form stamps `state_directory` onto a
// tailnet node — the Bare form must not, because its callers write the node's
// canonical BODY (materialisation, identity hash), and a filesystem path of
// THIS machine has no place in a body that travels to backups and to another
// machine's config.
func GenerateEndpointJSON(node *ParsedNode) (string, error) {
	return GenerateEndpointJSONFor(node, "")
}

// GenerateEndpointJSONFor — GenerateEndpointJSON для сборки конфига чужой
// машины: remoteRoot — корень состояния tailnet НА НЕЙ (пусто = своя машина,
// локальный корень). SPEC 178: корень едет параметром от цели сборки.
func GenerateEndpointJSONFor(node *ParsedNode, remoteRoot string) (string, error) {
	body, err := generateEndpointJSONBare(node, true, remoteRoot)
	if err != nil {
		return "", err
	}
	if node.Comment != "" {
		return "// " + sanitizeOutboundLineComment(node.Comment) + "\n" + body, nil
	}
	return body, nil
}

// GenerateEndpointJSONBare — endpoint ГОЛЫМ JSON-объектом, без строки
// комментария. Парная к GenerateNodeJSONBare: подпись содержимого и миграция
// legacy-ключей разбирают эмиссию обратно и обёртку видеть не должны.
func GenerateEndpointJSONBare(node *ParsedNode) (string, error) {
	return generateEndpointJSONBare(node, false, "")
}

func generateEndpointJSONBare(node *ParsedNode, forConfig bool, remoteRoot string) (string, error) {
	if node == nil || !IsEndpointScheme(node.Scheme) || node.Outbound == nil {
		return "", fmt.Errorf("GenerateEndpointJSON requires an endpoint-scheme node with Outbound set")
	}
	// Use node.Tag (includes tag_prefix, e.g. "4:wg-parnas") so endpoint tag matches outbound references
	endpoint := make(map[string]interface{})
	for k, v := range node.Outbound {
		endpoint[k] = v
	}
	if node.Tag != "" {
		endpoint["tag"] = node.Tag
	}
	if forConfig {
		applyTailscaleStateDirectory(endpoint, node.Scheme, TailscaleStateDirNameFor(node.StateDirID, node.Tag), remoteRoot)
	}
	jsonBytes, err := json.MarshalIndent(endpoint, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal %s endpoint: %w", node.Scheme, err)
	}
	if !forConfig {
		// Голая форма пишет КАНОНИЧЕСКОЕ тело узла (материализация, подпись
		// содержимого): гейт по ядру ей противопоказан — тело не должно
		// зависеть от того, какое ядро стояло в момент сохранения, ровно как
		// и state_directory этой машины (SPEC 122).
		return string(jsonBytes), nil
	}
	// Полевой гейт ядра для endpoint'ов (SPEC 131 §3.4): у wireguard добрая
	// половина AWG-полей несёт min_core и build_tag, и на ядре постарше любое
	// из них отвергает ВЕСЬ конфиг.
	//
	// Форма секции endpoints — pretty-printed (сборка кеширует её строками,
	// core/build/build.go:472), а гейт возвращает компактный JSON, поэтому
	// отступы восстанавливаются: иначе на ядре постарше endpoints уезжал бы
	// в конфиг одной строкой — рабочей, но нечитаемой человеку, который в
	// этот конфиг и заглядывает, когда что-то не так.
	gated, changed := gateBodyForCore(node.Scheme, node.Tag, jsonBytes, node.BuildTarget)
	if !changed {
		return string(jsonBytes), nil
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, gated, "", "  "); err != nil {
		return string(gated), nil
	}
	return buf.String(), nil
}

// EmitNodeJSONs renders one parsed node exactly as the final config carries
// it: endpoint scheme (IsEndpointScheme) → a single endpoints entry,
// everything else → one or more
// outbounds entries (SPEC 094 B3 detour-chain hops first, then the main
// outbound with "detour" stamped onto a copy of its map).
//
// Shared by the generation pipeline and the Source edit window's JSON tab —
// one emission point, so what the tab shows is byte-for-byte what the build
// puts into config.json.
func EmitNodeJSONs(node *ParsedNode) (outboundJSONs []string, endpointJSON string, err error) {
	return EmitNodeJSONsFor(node, "")
}

// EmitNodeJSONsFor — EmitNodeJSONs для цели сборки: remoteRoot — корень
// состояния tailnet на машине-исполнителе (пусто = своя машина). Превью окна
// машины обязано звать её с тем же корнем, что и сборка этой машины, иначе
// вкладка JSON показала бы не то, что уедет в конфиг.
func EmitNodeJSONsFor(node *ParsedNode, remoteRoot string) (outboundJSONs []string, endpointJSON string, err error) {
	if node == nil {
		return nil, "", fmt.Errorf("nil node")
	}

	if IsEndpointScheme(node.Scheme) {
		ep, err := GenerateEndpointJSONFor(node, remoteRoot)
		if err != nil {
			return nil, "", err
		}
		return nil, ep, nil
	}

	// Chain — источник правды; Jump продолжает работать для узлов из
	// Xray-пути и из state.json, написанного до SPEC 094.
	chain := chainOfNode(node)

	var jsons []string
	for _, hop := range chain {
		hopJSON, hopErr := generateWithDetourYield(hop)
		if hopErr != nil {
			return nil, "", fmt.Errorf("chain hop %s: %w", hop.Tag, hopErr)
		}
		jsons = append(jsons, hopJSON)
	}

	origOutbound := node.Outbound
	if len(chain) > 0 {
		cp := make(map[string]interface{}, len(node.Outbound)+1)
		for k, v := range node.Outbound {
			cp[k] = v
		}
		cp["detour"] = chain[0].Tag
		node.Outbound = cp
		yieldChainDetour(node)
	}
	mainJSON, err := GenerateNodeJSON(node)
	if len(chain) > 0 {
		node.Outbound = origOutbound
	}
	if err != nil {
		return nil, "", err
	}
	return append(jsons, mainJSON), "", nil
}

// generateWithDetourYield эмитит звено цепочки, снимая поля, уступающие его
// собственному detour (звено Xray-цепочки несёт detour в теле с разбора).
func generateWithDetourYield(hop *ParsedNode) (string, error) {
	if _, has := hop.Outbound[buildDetourField]; !has {
		return GenerateNodeJSON(hop)
	}
	orig := hop.Outbound
	cp := make(map[string]interface{}, len(orig))
	for k, v := range orig {
		cp[k] = v
	}
	hop.Outbound = cp
	yieldChainDetour(hop)
	out, err := GenerateNodeJSON(hop)
	hop.Outbound = orig
	return out, err
}

// yieldChainDetour — связи реестра `conflicts {with: detour}` для detour,
// который цепочка проставляет на эмите (контракт 1.1.84): тот же вопрос
// реестру, что у yieldToBuildDetour после detour Направлений. Отчёта сборки
// у эмита нет — снятие пишется в лог. Тело заменяется копией: вызывающий
// восстанавливает исходное.
func yieldChainDetour(n *ParsedNode) {
	for _, y := range yieldToBuildDetour(n) {
		target, _ := n.Outbound[buildDetourField].(string)
		debuglog.WarnLog("chain: %s (%s, applied=%t)", fmt.Sprintf(emitDetourFieldYieldText, n.Tag, y.Path, target), y.Code, y.Applied)
	}
}

// GenerateOutboundsFromParserConfig is the main entry point: эмитит узлы из
// МАТЕРИАЛИЗОВАННОГО канона каждого источника (SPEC 118 Т5 — конвейер сборки
// тела подписок не парсит), затем прогоняет три прохода (buildOutboundsInfo,
// computeOutboundValidity, generateSelectorJSONs) и возвращает
// сконкатенированные JSON-строки (узлы, локальные селекторы, глобальные
// селекторы) со счётчиками.
//
// progressCallback(0–100, message) необязателен. tagCounts — общий счётчик
// уникализации финальных тегов на всю сборку.
func GenerateOutboundsFromParserConfig(
	parserConfig *ParserConfig,
	tagCounts map[string]int,
	progressCallback func(float64, string),
	directions DirectionBuildOptions,
) (*OutboundGenerationResult, error) {
	// Объявленные имена Направлений снимаются ДО прохода 0: выключенное
	// Направление из списка выпадет, а опцией чужого Направления оно
	// остаётся законным именем (direction_options.go).
	var declaredDirectionTags []string
	if parserConfig != nil {
		declaredDirectionTags = directionDeclaredTags(parserConfig.ParserConfig.Outbounds)
	}

	// SPEC 104, проход 0 — раскрываем Направления: выключенные выпадают,
	// у остальных разворачиваются парные auto-группы. Делается ДО
	// подстановки переменных, чтобы `@urltest_*` в опциях двойника
	// подставились штатно, без отдельной ветки для них.
	PrepareDirections(parserConfig, directions.TwinOptions)

	// SPEC 118 W4, тот же проход 0 — разворачиваем свёртки папок (replace) в
	// локальные группы. После Направлений и до подстановки переменных: у
	// авто-группы замены те же `@urltest_*` в опциях.
	replaceWarnings, replaceTags := PrepareFolderReplaces(parserConfig, directions.TwinOptions, directions.SystemTags)
	// Тег замены — объявленное корневое имя: он занимает место в счётчике
	// финальных тегов РАНЬШЕ узлов, и узел-тёзка уникализируется суффиксом
	// (X-2) той же машиной, что любая коллизия финальных тегов (контракт
	// 1.1.80). Без этого узел и группа ушли бы в конфиг с одним тегом, и ядро
	// отвергло бы его целиком.
	if tagCounts != nil {
		for _, tag := range replaceTags {
			if tagCounts[tag] == 0 {
				tagCounts[tag] = 1
			}
		}
	}

	// Hotfix v0.8.8.1 — substitute `@varname` placeholders in
	// parser_config.outbounds[].options before generating selector JSONs. See
	// varsubst.go for the rationale; nil substituter falls back to v0.8.6
	// hard-coded defaults for the three known URLTest placeholders.
	SubstituteParserConfigPlaceholders(parserConfig, nil)

	// Step 1: Process all proxy sources and collect nodes
	allNodes := make([]*ParsedNode, 0)
	nodesBySource := make(map[int][]*ParsedNode) // Map source index to its nodes

	// Count only enabled sources as "total" for progress + summary purposes.
	// Disabled sources are skipped entirely (no fetch, no parse) and don't
	// participate in the success/failure counts — they're not something the
	// user is currently trying to get nodes from.
	totalSources := 0
	for _, p := range parserConfig.ParserConfig.Proxies {
		if !p.Disabled {
			totalSources++
		}
	}
	if progressCallback != nil {
		progressCallback(10, locale.Tf("Processing %d sources...", totalSources))
	}

	// Узловой гейт ядра (SPEC 044/122/123 → SPEC 142 волна 5): узел, который
	// ядру не по силам, снимается с кодом реестра вместо конфига, который
	// `sing-box check` отверг бы целиком. Возможности ядра — одна проба на
	// прогон.
	buildCore := coreCapabilitiesFor(parserConfig.BuildTarget)
	var coreSkips coreSkipTally

	// SPEC 118 W4: эмиссионные деградации канонического пути (битое тело,
	// пустая группа, снятое умолчание) — тот же адресат, что у причин
	// разбора: отчёт сборки. Ключ — позиция источника, как и там.
	emissionWarningsBySource := make(map[int][]string)

	processedIdx := 0
	succeededSources := 0
	failedSources := 0
	var parseFailedSources []SourceExclusion
	// Источники, у которых узлов на проходе 1 нет, но есть цепочки (они
	// собираются на проходе 2): пустыми они считаются, только если ни одна
	// цепочка не собралась.
	var chainOnlySources []int
	for i, proxySource := range parserConfig.ParserConfig.Proxies {
		if proxySource.Disabled {
			debuglog.DebugLog("GenerateOutboundsFromParserConfig: skipping source %d (disabled)", i+1)
			continue
		}
		if progressCallback != nil && totalSources > 0 {
			progressCallback(10+float64(processedIdx)*30.0/float64(totalSources),
				locale.Tf("Processing source %d/%d...", processedIdx+1, totalSources))
		}
		processedIdx++

		// SPEC 118 Т5: источник эмитится из МАТЕРИАЛИЗОВАННОГО канона —
		// конвейер сборки тело подписки не читает и парсеры по подпискам не
		// зовёт. Канона нет = собирать не из чего (узел без тела, подписку
		// ещё ни разу не обновляли): это состояние источника, а не вторая
		// ветка конвейера.
		var nodesFromSource []*ParsedNode
		if proxySource.Canonical != nil {
			emitted := EmitCanonicalSource(proxySource, i, tagCounts)
			nodesFromSource = emitted.Nodes
			if len(emitted.Warnings) > 0 {
				emissionWarningsBySource[i] = emitted.Warnings
			}
		}

		skippedCoreHere := 0
		{
			kept := nodesFromSource[:0]
			for _, n := range nodesFromSource {
				if refusal := nodeflow.NodeCoreRefusal(n.Scheme, n.Outbound, buildCore); refusal != nil {
					skippedCoreHere++
					coreSkips.add(n.Scheme, refusal)
					// Код деградации — из реестра (warnings.json): узел
					// выброшен, вешать пометку не на что, и код едет в лог
					// вместе с причиной.
					debuglog.WarnLog("GenerateOutboundsFromParserConfig: %s — skipping %s node %q — %s",
						refusal.Code, n.Scheme, n.Tag, refusal.Reason)
					continue
				}
				kept = append(kept, n)
			}
			nodesFromSource = kept
		}

		// A source whose every node was dropped by the core gate still
		// fetched and parsed fine — count it as succeeded, not silent-empty.
		if len(nodesFromSource) == 0 && skippedCoreHere > 0 {
			succeededSources++
			continue
		}

		if len(nodesFromSource) > 0 {
			for _, n := range nodesFromSource {
				n.SourceIndex = i
			}
			allNodes = append(allNodes, nodesFromSource...)
			nodesBySource[i] = nodesFromSource
			succeededSources++
		} else if sourceHasPendingChains(proxySource) {
			// Цепочка узлом становится только на проходе 2
			// (ResolveChainSources): здесь узлов у неё нет по построению, и
			// вердикт «источник пуст» выносится там, по итогу сборки цепочек.
			chainOnlySources = append(chainOnlySources, i)
		} else {
			// Silent-empty: source fetched OK but parsed zero nodes. From
			// the user's perspective this is indistinguishable from a hard
			// failure — they expected nodes, got none.
			//
			// SPEC 115: до этого место кончалось WARN'ом — в UI не было
			// НИЧЕГО, и строка Sources показывала здоровый источник. Причины
			// разбора уже собраны (хук выше), и здесь они становятся записью
			// отчёта: пользователю нужен ответ «почему пусто», а не факт
			// пустоты.
			// Причина «почему пусто» приезжает НЕ из разбора (его тут нет —
			// SPEC 118 Т5), а из состояния источника: warnings последнего
			// fetch'а кладёт в отчёт FeedBuildReportFromFetchStatus, а
			// эмиссионные деградации — emissionWarningsBySource.
			failure := sourceParseFailure(proxySource, emissionWarningsBySource[i])
			debuglog.WarnLog("GenerateOutboundsFromParserConfig: source %d/%d returned zero nodes (counted as failed): %s",
				i+1, totalSources, failure.Reason)
			failedSources++
			parseFailedSources = append(parseFailedSources, failure)
		}
	}

	if len(allNodes) == 0 {
		// Узлов не набралось ни одного — конфига не будет. Но причины УЖЕ
		// собраны выше (parseFailedSources), и возвращать их некому:
		// раньше здесь стоял голый `return nil, err`, и вместе с результатом
		// на пол летела вся диагностика. Наружу это выглядело так, что
		// подписка с внятным ответом провайдера («подписка неактивна»)
		// молчала в строке Sources, хотя Preview ту же причину показывал:
		// Preview разбирает источник сам, а строку красит отчёт сборки.
		//
		// Поэтому результат возвращается ВМЕСТЕ с ошибкой. Ошибка по-прежнему
		// не даёт собрать конфиг — вызывающий обязан её уважать; результат
		// несёт только диагностику (узлов в нём нет по определению), и его
		// единственный потребитель — фид отчёта.
		//
		// До прохода 2 дело не доходит, и цепочке собираться не из чего:
		// источник-цепочка здесь пуст на самом деле.
		for _, i := range chainOnlySources {
			failedSources++
			parseFailedSources = append(parseFailedSources,
				chainSourceFailure(parserConfig.ParserConfig.Proxies[i], i, nil))
		}
		diag := &OutboundGenerationResult{
			TotalSources:     totalSources,
			SucceededSources: succeededSources,
			FailedSources:    failedSources,
			CoreSkips:        coreSkips.list,
			// ExcludedSources здесь пуст по существу, а не по недосмотру:
			// исключения считает резолв графа ссылок ниже, и при нулевом наборе
			// узлов исключать нечего — до графа ссылок дело не дошло.
			ParseFailedSources: parseFailedSources,
		}
		if totalSources == 0 {
			return diag, fmt.Errorf("no enabled sources (all subscriptions disabled in wizard)")
		}
		if len(coreSkips.list) > 0 {
			return diag, fmt.Errorf("no usable nodes: %s", coreSkips.list[0].Summary())
		}
		return diag, fmt.Errorf("no nodes parsed from any source")
	}

	// SPEC 110: источники-цепочки становятся узлами здесь — их позиции
	// ссылаются на теги, окончательные только после загрузки ВСЕХ
	// источников (префиксы подписок, уникализация дублей). Направления
	// передаются отдельно: они разворачиваются позже, но их теги известны
	// уже сейчас.
	directionTagsForChains := make(map[string]bool, len(parserConfig.ParserConfig.Outbounds))
	for _, d := range parserConfig.ParserConfig.Outbounds {
		if d.Tag != "" && !d.Disabled {
			directionTagsForChains[d.Tag] = true
		}
	}

	// SPEC 118 W4: ЕДИНЫЙ резолв NodeLink. Строится один словарь целей на всю
	// сборку — узлы папок по сырым тегам + корневое пространство финальных
	// тегов (верхние узлы, Направления, replace-теги, системные) — и только
	// после него материализуется хоть одна ссылка (тот же инвариант
	// двухпроходности, что у node_ref.go).
	rootLinkTargets := allRootLinkTargets(parserConfig, directionTagsForChains, directions)
	linkTargets := BuildNodeLinkTargets(parserConfig.ParserConfig.Proxies, nodesBySource, rootLinkTargets)
	// Позиции цепочек — до ResolveChainSources: она строит узел по строковым
	// тегам и о ссылках не знает.
	// SPEC 116 W12 фикс 3: предупреждения эмиссии едут с адресатом
	// (SourceID/Направление), чтобы ⚠ встал у виновной строки Sources — так же,
	// как у деградаций подписок.
	linkTargets.SetDirectionNames(directionLinkNames(parserConfig))
	emissionWarnings := ResolveCanonicalChainHops(parserConfig, linkTargets)
	emissionWarnings = append(emissionWarnings, replaceWarnings...)

	allNodes, brokenChains, chainNotes := ResolveChainSources(parserConfig, allNodes, nodesBySource, directionTagsForChains)
	emissionWarnings = append(emissionWarnings, chainNotes...)
	// SPEC 201: цепочка — законный член группы; резолв членов узнаёт о
	// цепочках только теперь, когда они стали узлами.
	linkTargets.AddLateNodes(parserConfig.ParserConfig.Proxies, nodesBySource)
	// Вердикт по источникам-цепочкам, отложенный с прохода 1: пуст только тот,
	// у кого не собралась ни одна цепочка.
	for _, i := range chainOnlySources {
		if len(nodesBySource[i]) > 0 {
			succeededSources++
			continue
		}
		failure := chainSourceFailure(parserConfig.ParserConfig.Proxies[i], i, brokenChains)
		debuglog.WarnLog("GenerateOutboundsFromParserConfig: source %d/%d returned zero nodes (counted as failed): %s",
			i+1, totalSources, failure.Reason)
		failedSources++
		parseFailedSources = append(parseFailedSources, failure)
	}

	// Опции Направлений, которые не объявленные корневые имена
	// (direction_options.go). Узлы берутся ДО резолва ссылок: узел, выпавший
	// fail-closed, остаётся узлом, и назвать его «не найденным вариантом»
	// значило бы спрятать настоящую причину.
	optionNodeTags := make(map[string]bool, len(allNodes)+len(brokenChains))
	for _, n := range allNodes {
		if n != nil && n.Tag != "" {
			optionNodeTags[n.Tag] = true
		}
	}
	for _, b := range brokenChains {
		if b.Tag != "" {
			optionNodeTags[b.Tag] = true
		}
	}
	declaredOptionNames := make(map[string]bool, len(rootLinkTargets)+len(declaredDirectionTags))
	for _, tag := range append(append([]string(nil), rootLinkTargets...), declaredDirectionTags...) {
		declaredOptionNames[tag] = true
	}

	// Detour узлов и состав Auto-групп канона: недоступная цель detour
	// снимается с detour_unavailable (1.1.171), detour на себя и кольца —
	// fail-closed, prune по членам.
	var linkWarnings []EmissionWarning
	allNodes, linkWarnings = ApplyCanonicalNodeLinks(parserConfig.ParserConfig.Proxies, nodesBySource, allNodes, linkTargets)
	emissionWarnings = append(emissionWarnings, linkWarnings...)
	emissionWarnings = append(emissionWarnings,
		directionOptionWarnings(parserConfig.ParserConfig.Outbounds, declaredOptionNames, optionNodeTags)...)
	for i := 0; i < len(parserConfig.ParserConfig.Proxies); i++ {
		if ws := emissionWarningsBySource[i]; len(ws) > 0 {
			emissionWarnings = append(emissionWarnings,
				emissionWarningsFor(parserConfig.ParserConfig.Proxies[i], i, ws)...)
		}
	}

	// SPEC 118 W4: ЕДИНЫЙ гард занятости тегов (features/directions.md §8).
	// Столкновение «Направление x + replace-тег x» дало бы два `x-auto` и
	// отказ ядра на всём конфиге — здесь оно становится внятным
	// предупреждением сборки, адресованным пользователю.
	tagGuard := BuildTagGuard(
		parserConfig.ParserConfig.Outbounds,
		parserConfig.ParserConfig.Proxies,
		rootNodeTagsForGuard(parserConfig, nodesBySource),
		directions.SystemTags,
	)
	// Адресат столкновения: если спорный тег принадлежит узлу — это строка
	// Sources его источника; если Направлению или его твину — вкладка
	// Направлений. Без адресата пользователь читал бы «тег занят дважды» и не
	// знал, где именно чинить (фикс 3).
	for _, c := range tagGuard.Conflicts() {
		w := EmissionWarning{Text: c.Text()}
		if src, index, ok := sourceOfNodeTag(parserConfig.ParserConfig.Proxies, nodesBySource, c.Tag); ok {
			w.SourceID = strings.TrimSpace(src.ID)
			w.SourceLabel = sourceDisplayName(src, index)
		} else if dir := directionOwningTag(parserConfig.ParserConfig.Outbounds, c.Tag); dir != "" {
			w.DirectionTag = dir
		}
		emissionWarnings = append(emissionWarnings, w)
		debuglog.WarnLog("tag guard: %s", w.Text)
	}

	// SPEC 077 → SPEC 113-B: самоссылка и кольцо detour среди узлов. Fail-closed:
	// выбрасывается УЗЕЛ-носитель — кольцо не недоступная цель, и снять
	// detour значило бы выбрать за пользователя, чей переход не важен. Висячие
	// detour (на теги шаблонных/preset-групп и на выброшенных здесь) не
	// трогаются: их снимает с detour_unavailable граф-санитайзер (core/build),
	// которому виден полный набор тегов.
	allNodes = sanitizeNodeDetours(allNodes)
	// Локальные селекторы собираются по nodesBySource — выброшенный узел не
	// должен остаться в составе группы призраком.
	pruneNodesBySource(nodesBySource, allNodes)

	// Step 2: Generate JSON for all nodes
	if progressCallback != nil {
		progressCallback(40, locale.Tf("Generating JSON for %d nodes...", len(allNodes)))
	}

	selectorsJSON := make([]string, 0)
	endpointsJSON := make([]string, 0)
	nodesCount := 0
	endpointsCount := 0

	// SPEC 113-B: карта «тег узла → источник». Строится здесь, потому что это
	// последнее место, где узел и его источник видны вместе: дальше по конвейеру
	// от узла остаётся строка JSON.
	nodeOrigins := make(map[string]NodeOrigin, len(allNodes))
	for _, node := range allNodes {
		if node == nil || node.Tag == "" ||
			node.SourceIndex == UnsetSourceIndex ||
			node.SourceIndex >= len(parserConfig.ParserConfig.Proxies) {
			continue
		}
		ps := parserConfig.ParserConfig.Proxies[node.SourceIndex]
		nodeOrigins[node.Tag] = NodeOrigin{
			SourceID:    strings.TrimSpace(ps.ID),
			SourceLabel: sourceDisplayName(ps, node.SourceIndex),
			Container:   ps.Canonical != nil && ps.Canonical.IsContainer,
		}
	}

	// SPEC 132: та же причина и то же место — карта «финальный тег → узел
	// состояния» описывает ровно то, что уехало в конфиг. Узел, который
	// эмиссия не выпустила, ядро назвать не может, и запись о нём завела бы
	// сопоставление на узел, которого в конфиге нет.
	nodeLinks := make(map[string]configtypes.NodeLink, len(allNodes))
	var recordFlags map[string]configtypes.NodeRecordFlags
	for _, node := range allNodes {
		if node != nil && node.Record.Any() && node.Tag != "" {
			if recordFlags == nil {
				recordFlags = make(map[string]configtypes.NodeRecordFlags)
			}
			recordFlags[node.Tag] = node.Record
		}
	}
	for _, node := range allNodes {
		// SPEC 186: полевой гейт ядра — по машине-цели сборки, включая звенья.
		if node != nil && parserConfig.BuildTarget != nil {
			node.BuildTarget = parserConfig.BuildTarget
			for _, hop := range chainOfNode(node) {
				hop.BuildTarget = parserConfig.BuildTarget
			}
		}
		outJSONs, epJSON, err := EmitNodeJSONsFor(node, parserConfig.TailscaleRemoteStateDirRoot)
		if err != nil {
			debuglog.WarnLog("GenerateOutboundsFromParserConfig: Failed to generate JSON for node %s: %v", node.Tag, err)
			continue
		}
		if epJSON != "" {
			endpointsJSON = append(endpointsJSON, epJSON)
			endpointsCount++
		} else {
			selectorsJSON = append(selectorsJSON, outJSONs...)
			nodesCount++
		}
		if node.Tag != "" && node.CanonicalLink.Tag != "" {
			// Первый владелец тега побеждает: столкновение финальных тегов
			// разрешает уникализация, и двух записей на один тег тут быть не
			// должно. Если всё же есть — молчим о второй, а не переписываем
			// первую: выключить не тот узел хуже, чем не выключить никакой.
			if _, dup := nodeLinks[node.Tag]; !dup {
				nodeLinks[node.Tag] = node.CanonicalLink
			}
		}
	}

	// SPEC 122 «Каталог состояния: жизненный цикл», норма 3 — уборка
	// осиротевших каталогов состояния tailnet.
	//
	// Здесь, а не раньше: только после ПОЛНОЙ эмиссии известны финальные теги
	// со суффиксом уникализации, а он входит в имя каталога. Ожидаемый набор
	// шире эмиссии — в него входят и выключенные узлы, и снятые гейтом ядра
	// (их состояние живёт, пока живёт узел), поэтому он строится из канона
	// источников, а не из allNodes.
	//
	// Только для сборки ЭТОГО компьютера: у сборки для удалённой машины
	// (BuildTarget, SPEC 186) набор — узлы чужого профиля, а корень
	// TailscaleStateDirRoot локальный, и уборка снесла бы каталоги локальных
	// узлов, которых в профиле машины нет (SPEC 207).
	if !directions.DryRun && parserConfig.BuildTarget == nil && strings.TrimSpace(parserConfig.TailscaleRemoteStateDirRoot) == "" {
		GCTailscaleStateDirs(CollectTailscaleStateDirNames(parserConfig, allNodes))
		RememberTailscaleNodeTags(CollectTailscaleNodeTags(parserConfig, allNodes))
	}

	globalPool := FilterDirectionCandidatePool(allNodes, parserConfig.ParserConfig.Proxies)
	exposeCandidates := collectExposeTagCandidates(parserConfig)
	outboundsInfo, chainCycles, detourCycles := buildOutboundsInfo(parserConfig, nodesBySource, globalPool, progressCallback)
	computeOutboundValidity(outboundsInfo, parserConfig, exposeCandidates, progressCallback)
	selectorJSONs, localSelectorsCount, globalSelectorsCount, emptyDirections, emptyReplaceWarnings := generateSelectorJSONs(
		parserConfig, nodesBySource, globalPool, outboundsInfo, exposeCandidates, progressCallback, directions)
	selectorsJSON = append(selectorsJSON, selectorJSONs...)
	emissionWarnings = append(emissionWarnings, emptyReplaceWarnings...)
	emissionWarnings = append(emissionWarnings, chainCycleWarnings(chainCycles)...)
	// Кольцо detour→группа — тем же каналом: до этого выброс жил только в
	// логе, и в Мастере читался как «фильтр Направления не сработал».
	emptiedStates := emptiedDirectionStates(parserConfig, selectorJSONs, directions)
	var emptiedRiders []DetourCycle
	if len(emptiedStates) > 0 {
		emitted := make([]string, 0, len(selectorsJSON)+len(endpointsJSON))
		emitted = append(append(emitted, selectorsJSON...), endpointsJSON...)
		emptiedRiders = emptiedDirectionRiders(emptiedStates, emitted, allNodes)
	}
	emissionWarnings = append(emissionWarnings, detourCycleWarnings(detourCycles, parserConfig.ParserConfig.Proxies,
		emptiedStates, emptiedRiders)...)

	return &OutboundGenerationResult{
		OutboundsJSON:        selectorsJSON,
		EndpointsJSON:        endpointsJSON,
		NodesCount:           nodesCount,
		EndpointsCount:       endpointsCount,
		LocalSelectorsCount:  localSelectorsCount,
		GlobalSelectorsCount: globalSelectorsCount,
		TotalSources:         totalSources,
		SucceededSources:     succeededSources,
		FailedSources:        failedSources,
		CoreSkips:            coreSkips.list,
		EmptyDirections:      emptyDirections,
		BrokenChains:         brokenChains,
		ChainCycles:          chainCycles,
		DetourCycles:         detourCycles,
		ParseFailedSources:   parseFailedSources,
		EmissionWarnings:     emissionWarnings,
		NodeOrigins:          nodeOrigins,
		RecordFlags:          recordFlags,
		NodeLinks:            nodeLinks,
	}, nil
}

// generateGroupNodeJSON emits a selector/urltest node imported from a sing-box
// config (SPEC 094 A5).
//
// Unlike every other scheme this node has no server/server_port; its payload is
// the member list plus the group's own options (url/interval/tolerance/…),
// already validated at parse time.
//
// Emitting an empty group is not allowed: sing-box refuses to start on an
// urltest with no outbounds, so a group that lost all its members must have
// been dropped earlier. Returning an error here is the last line of defence.
//
// Возвращает ГОЛЫЙ объект: комментарий и запятую добавляет
// wrapOutboundForConfig, когда эмиссия идёт в config.json.
func generateGroupNodeJSON(node *ParsedNode) (string, error) {
	if node.Outbound == nil {
		return "", fmt.Errorf("group node %q has no outbound data", node.Tag)
	}

	groupType, _ := node.Outbound["type"].(string)
	groupType = strings.TrimSpace(groupType)
	if groupType == "" {
		return "", fmt.Errorf("group node %q has no type", node.Tag)
	}

	members := groupMemberTags(node)
	if len(members) == 0 {
		return "", fmt.Errorf("group node %q has no members", node.Tag)
	}

	var parts []string
	parts = append(parts, fmt.Sprintf(`"tag":%s`, marshalJSONString(node.Tag)))
	parts = append(parts, fmt.Sprintf(`"type":%s`, marshalJSONString(groupType)))

	quoted := make([]string, 0, len(members))
	for _, m := range members {
		quoted = append(quoted, marshalJSONString(m))
	}
	parts = append(parts, fmt.Sprintf(`"outbounds":[%s]`, strings.Join(quoted, ",")))

	// Остальные поля группы эмитятся в отсортированном порядке: детерминизм
	// нужен и golden-тестам, и хешу идентичности узла.
	extraKeys := make([]string, 0, len(node.Outbound))
	for k := range node.Outbound {
		switch k {
		case "tag", "type", GroupMembersKey:
			continue
		}
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)

	for _, k := range extraKeys {
		encoded, err := json.Marshal(node.Outbound[k])
		if err != nil {
			debuglog.WarnLog("GenerateNodeJSON: group %q: dropping unencodable field %q: %v", node.Tag, k, err)
			continue
		}
		parts = append(parts, fmt.Sprintf(`%s:%s`, marshalJSONString(k), string(encoded)))
	}

	return "{" + strings.Join(parts, ",") + "}", nil
}

// generateRawNodeJSON emits a manual config_json node (ParsedNode.EmitRaw):
// the Outbound map goes into the config verbatim, except tag (restamped with
// the node's final tag — label/mask/uniquify already applied) and detour
// (stamped into the map itself by the canonical link resolve / chain logic).
//
// tag and type lead for readability, the rest is sorted: determinism is
// needed by the node identity hash, which is computed from the emitted JSON.
//
// Возвращает ГОЛЫЙ объект — обёртку для config.json ставит
// wrapOutboundForConfig.
func generateRawNodeJSON(node *ParsedNode) (string, error) {
	if node.Outbound == nil {
		return "", fmt.Errorf("manual node %q has no outbound data", node.Tag)
	}

	typ, _ := node.Outbound["type"].(string)
	typ = strings.TrimSpace(typ)
	if typ == "" {
		return "", fmt.Errorf("manual node %q has no type", node.Tag)
	}
	// Правила-починки реестра (REALITY без uTLS, random под REALITY) — и у
	// ручного объекта: это свойство ядра, а не входа. Остальное — как есть.
	ob, notes := nodeflow.RepairsFor(node.Scheme, node.Authored, node.Outbound)
	logBuildRepairs(node.Scheme, node.Tag, notes)

	var parts []string
	parts = append(parts, fmt.Sprintf(`"tag":%s`, marshalJSONString(node.Tag)))
	parts = append(parts, fmt.Sprintf(`"type":%s`, marshalJSONString(typ)))

	extraKeys := make([]string, 0, len(ob))
	for k := range ob {
		if k == "tag" || k == "type" {
			continue
		}
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)

	for _, k := range extraKeys {
		encoded, err := json.Marshal(ob[k])
		if err != nil {
			debuglog.WarnLog("GenerateNodeJSON: manual node %q: dropping unencodable field %q: %v", node.Tag, k, err)
			continue
		}
		parts = append(parts, fmt.Sprintf(`%s:%s`, marshalJSONString(k), string(encoded)))
	}

	return "{" + strings.Join(parts, ",") + "}", nil
}

// generateCanonicalBodyJSON эмитит узел из материализованного тела канона v7
// (SPEC 118 W4).
//
// Тело хранится БЕЗ ключей tag и detour — их владелец модель, а не тело
// (SPEC Т2: «body чист от detour»). Здесь они возвращаются на прежние места:
// `tag` первым, `detour` последним — ровно там, где их писал per-scheme
// эмиттер, из которого тело и получилось. Порядок остальных ключей не
// трогается вовсе, поэтому байты совпадают со старым движком.
func generateCanonicalBodyJSON(node *ParsedNode) (string, error) {
	// Полевой гейт ядра (SPEC 131 §3.4): тело заморожено и от ядра не
	// зависит, но ключ, которого ЭТО ядро не знает, отвергает весь конфиг.
	// Здесь единственное место, где сохранённое тело становится outbound'ом
	// config.json, — значит и гейту место здесь, одной табличной проверкой
	// по реестру вместо частной пробы на каждое поле.
	gated, _ := gateBodyForCore(node.Scheme, node.Tag, repairBodyForBuild(node.Scheme, node.Tag, node.Authored, node.EmitBody), node.BuildTarget)
	return stampTagAndDetour(gated, node)
}

// stampTagAndDetour возвращает `tag` и `detour` на их места в теле.
//
// Тело узла ими не владеет — владеет МОДЕЛЬ узла (SPEC Т2), и конвейер их
// снимает как managed-ключи сборки. Но outbound в config.json без тега не
// существует, а detour приезжает резолвом Направлений (проход 2), поэтому
// ровно здесь, на границе «тело → outbound», они дописываются обратно:
// tag первым ключом, detour последним — так их писал и прежний per-scheme
// эмиттер, и так их ждут глаза читающего config.json.
func stampTagAndDetour(body []byte, node *ParsedNode) (string, error) {
	obj, err := decodeOrderedJSONObject(body)
	if err != nil {
		return "", fmt.Errorf("node %q: %w", node.Tag, err)
	}
	obj.setFirst("tag", marshalJSONStringRaw(node.Tag))
	// Detour приезжает резолвом (проход 2) через ту же карту Outbound, что
	// и у остальных узлов: единая точка, а не отдельный канал.
	if node.Outbound != nil {
		if d, ok := node.Outbound["detour"].(string); ok {
			if d = strings.TrimSpace(d); d != "" {
				obj.setLast("detour", marshalJSONStringRaw(d))
				yieldBodyToDetour(obj, node.Scheme, node.Authored)
			}
		}
	}
	return string(obj.encode()), nil
}

// yieldBodyToDetour снимает с готового тела поля, которые реестр объявил
// уступающими detour (`conflicts {with: detour}`, registry.Registry.YieldsTo).
//
// Отчёт о снятии ставит тот, кто detour проставил (yieldToBuildDetour у
// Направлений, yieldChainDetour у цепочек), но снимает он с карты Outbound, а
// материализованный узел эмитится из замороженного EmitBody. Поэтому
// исполнение правила — здесь, на границе «тело → outbound», где detour и
// встречается с телом (контракт 1.1.84).
//
// Снятие — через точку правки nodeflow.Decide (контракт 1.1.87): у
// авторского тела мягкое правило (tls.fragment) поле оставляет, жёсткое
// (listen_port WireGuard, отказ ядра) снимает.
func yieldBodyToDetour(obj *orderedJSONObject, scheme string, authored bool) {
	reg, err := registry.Get()
	if err != nil {
		return
	}
	var m map[string]interface{}
	if err := json.Unmarshal(obj.encode(), &m); err != nil {
		return
	}
	for _, y := range reg.YieldsTo(scheme, buildDetourField, m) {
		if apply, _ := nodeflow.Decide(scheme, authored, nodeflow.Warning{Code: y.Code, Path: y.Path}); apply {
			deleteOrderedPath(obj, strings.Split(y.Path, "."))
		}
	}
}

// deleteOrderedPath убирает ключ по пути, сохраняя порядок ключей объектов
// на пути к нему.
func deleteOrderedPath(obj *orderedJSONObject, parts []string) {
	if obj == nil || len(parts) == 0 {
		return
	}
	if len(parts) == 1 {
		obj.delete(parts[0])
		return
	}
	raw, ok := obj.values[parts[0]]
	if !ok {
		return
	}
	inner, err := decodeOrderedJSONObject(raw)
	if err != nil {
		return
	}
	deleteOrderedPath(inner, parts[1:])
	obj.values[parts[0]] = inner.encode()
}

// groupMemberTags returns the group's member tags in order.
func groupMemberTags(node *ParsedNode) []string {
	if node == nil || node.Outbound == nil {
		return nil
	}
	raw, ok := node.Outbound[GroupMembersKey].([]interface{})
	if !ok {
		// Уже нормализованный срез строк — форма после round-trip через state.
		if strs, ok := node.Outbound[GroupMembersKey].([]string); ok {
			return strs
		}
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// chainOfNode returns the node's detour chain, nearest hop first (SPEC 094 B3).
//
// Chain is authoritative. When it is empty the legacy single-hop Jump is
// promoted to a one-element chain, so nodes produced by the Xray dialerProxy
// path — and state.json files written before SPEC 094 — keep chaining exactly
// as before.
//
// Each hop is returned as a ready-to-emit ParsedNode; hops carry their own
// detour to the next one, stamped at parse time.
func chainOfNode(node *ParsedNode) []*ParsedNode {
	if node == nil {
		return nil
	}

	if len(node.Chain) > 0 {
		out := make([]*ParsedNode, 0, len(node.Chain))
		for _, hop := range node.Chain {
			if hop == nil {
				continue
			}
			out = append(out, normalizeChainHop(hop, node))
		}
		return out
	}

	if node.Jump == nil {
		return nil
	}
	return []*ParsedNode{normalizeChainHop(&ParsedNode{
		Tag:      node.Jump.Tag,
		Scheme:   node.Jump.Scheme,
		Server:   node.Jump.Server,
		Port:     node.Jump.Port,
		Flow:     node.Jump.Flow,
		Outbound: node.Jump.Outbound,
	}, node)}
}

// normalizeChainHop fills in the defaults a hop needs to emit cleanly.
//
// An empty scheme means SOCKS for backward compatibility (ParsedJump documented
// it that way). A missing SOCKS `version` is NOT filled in: the core treats an
// empty version as 5 (registry socks.json body.version), and PARSING_PRINCIPLES §2.4 does
// not materialize core defaults (SPEC 142 A10).
func normalizeChainHop(hop, owner *ParsedNode) *ParsedNode {
	out := &ParsedNode{
		Tag:      hop.Tag,
		Scheme:   hop.Scheme,
		Server:   hop.Server,
		Port:     hop.Port,
		Flow:     hop.Flow,
		Outbound: hop.Outbound,
		Label:    owner.Label,
		Comment:  owner.Comment,
	}
	if out.Scheme == "" {
		out.Scheme = "socks"
	}
	if out.Outbound == nil {
		out.Outbound = map[string]interface{}{}
	}
	return out
}

// sanitizeNodeDetours выбрасывает узлы, чей detour сломал бы sing-box
// (SPEC 077 → SPEC 113-B). Fail-closed: выбрасывается УЗЕЛ-носитель, а не поле
// detour. Снятие поля — тихий переход на прямой дозвон, запрещённый на всех
// уровнях: переход выбирали, чтобы спрятать за ним трафик.
//
// Два случая, оба разрешимые по одному лишь набору узлов:
//
//   - самоссылка: node.detour == node.tag;
//   - кольцо среди узлов: идя по node.detour от узла к узлу, возвращаемся к уже
//     пройденному (A→B→A и длиннее). Выпадают ВСЕ участники кольца, а не один
//     замкнувший его: у кольца нет виноватого, и оставить часть значило бы
//     решить за пользователя, чей переход не важен.
//
// Каскада нет (контракт 1.1.171): узел, ходивший через выброшенного, остаётся
// с висячим detour, и его снимает граф-санитайзер (core/build, правило 1) с
// записью detour_unavailable — цель недоступна, узел ходит напрямую.
//
// Detour на теги вне набора узлов (шаблонные/preset-группы, служебные
// outbound'ы) здесь не трогается — они сводятся только при финальной сборке, и
// решение принимает граф-санитайзер (core/build).
//
// Возвращает отфильтрованный список узлов.
func sanitizeNodeDetours(nodes []*ParsedNode) []*ParsedNode {
	// detourOf[tag] = the detour target of the node with that tag, but only
	// when the target is itself a node (intra-node edge). Also drop self-refs.
	nodeByTag := make(map[string]*ParsedNode, len(nodes))
	for _, n := range nodes {
		if n != nil && n.Tag != "" {
			nodeByTag[n.Tag] = n
		}
	}

	// dropped — теги узлов-носителей, выброшенных fail-closed (SPEC 113-B).
	dropped := make(map[string]bool)

	detourOf := make(map[string]string)
	for _, n := range nodes {
		if n == nil || n.Outbound == nil {
			continue
		}
		d, _ := n.Outbound["detour"].(string)
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if d == n.Tag {
			debuglog.WarnLog("Parser: node %q has a detour pointing at itself — node excluded (fail-closed: dropping the detour would send its traffic direct)", n.Tag)
			dropped[n.Tag] = true
			continue
		}
		if _, isNode := nodeByTag[d]; isNode {
			detourOf[n.Tag] = d // only intra-node edges can form a cycle we can see
		}
	}

	// Cycle detection over intra-node detour edges. Classic DFS colouring:
	// walking the unique out-edge of each tag, a back-edge to a node already on
	// the current path is a cycle — drop the closing edge's detour.
	const (
		white = 0 // unvisited
		gray  = 1 // on current path
		black = 2 // fully explored, acyclic
	)
	color := make(map[string]int, len(detourOf))
	for start := range detourOf {
		if color[start] != white {
			continue
		}
		// iterative walk of the single out-edge chain
		path := []string{}
		cur := start
		for {
			if color[cur] == gray {
				// Back-edge: cur лежит на текущем пути. SPEC 113-B — кольцо
				// fail-closed для ВСЕХ участников: разорвать его снятием detour
				// значило бы отправить трафик одного из узлов напрямую, молча.
				at := -1
				for k, v := range path {
					if v == cur {
						at = k
						break
					}
				}
				if at >= 0 {
					for _, v := range path[at:] {
						debuglog.WarnLog("Parser: detour ring through node %q — node excluded (fail-closed, all ring members)", v)
						dropped[v] = true
						delete(detourOf, v)
					}
				}
				break
			}
			if color[cur] == black {
				break // joins an already-cleared, acyclic chain
			}
			color[cur] = gray
			path = append(path, cur)
			next, ok := detourOf[cur]
			if !ok {
				break // chain ends at a non-node target or a node without detour
			}
			cur = next
		}
		for _, t := range path {
			color[t] = black
		}
	}

	if len(dropped) == 0 {
		return nodes
	}

	kept := make([]*ParsedNode, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.Tag != "" && dropped[n.Tag] {
			continue
		}
		kept = append(kept, n)
	}
	return kept
}

// pruneNodesBySource приводит per-source карту в соответствие с оставшимся
// набором узлов (SPEC 113-B). Узел, выброшенный fail-closed, иначе доехал бы
// до состава локального селектора и остался бы там ссылкой-призраком.
func pruneNodesBySource(nodesBySource map[int][]*ParsedNode, allNodes []*ParsedNode) {
	alive := make(map[*ParsedNode]bool, len(allNodes))
	for _, n := range allNodes {
		alive[n] = true
	}
	for i, list := range nodesBySource {
		kept := make([]*ParsedNode, 0, len(list))
		for _, n := range list {
			if alive[n] {
				kept = append(kept, n)
			}
		}
		if len(kept) == len(list) {
			continue
		}
		if len(kept) == 0 {
			delete(nodesBySource, i)
			continue
		}
		nodesBySource[i] = kept
	}
}

// СНЯТЫ вместе с per-scheme эмиттером (контракт 1.1.11): obfsIntField,
// tolerantInt, tolerantStringSlice. Они существовали, чтобы эмиттер читал
// число и список из ЛЮБОЙ формы, в которой те приехали (int от URI-парсера,
// float64 от разбора JSON, строка от маппера W2d) — ловушка Л8 «JSON-карта и
// .(int)-ассерты». Приведением типов теперь занимается nodeflow/coerce.go по
// реестру, ровно один раз и на все схемы сразу.

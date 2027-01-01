// File outbound_graph_sanitize.go — финальный рубеж перед эмиссией
// outbound-секций: один проход по ГРАФУ зависимостей вместо трёх частных
// проверок, живших в непересекающихся подграфах.
//
// У ядра рёбра зависимостей одни — member группы, detour узла, позиция
// цепочки, — и любая висячая ссылка или кольцо в этом графе фатальны для
// конфига ЦЕЛИКОМ: `sing-box check` отвергает файл с сообщением, которое
// указывает не на виновника, а на первого, кто на него сослался. Частные
// проверки выше по конвейеру (sanitizeNodeDetours, dropChainsThroughDirection,
// dropNodesDetouringThroughGroup) ловят каждая свой класс, но не транзит
// через рёбра ЧУЖОГО вида: узел, задетуренный на группу через промежуточный
// узел; цепочка, чей хоп исчез уже ПОСЛЕ её разрешения (hash-detour дропнул
// источник); группа, у которой после каскада удалений не осталось участников.
//
// Здесь — последняя точка, где виден весь граф целиком, поэтому политика
// одна и окончательная: деградировать один элемент с warning, а не отдать
// ядру конфиг, который оно отвергнет.
//
// Правила:
//  1. detour на несуществующий тег — ключ detour снимается, узел остаётся и
//     ходит напрямую, источник получает detour_unavailable (контракт 1.1.171,
//     D-148, решение владельца 16.11.2026: «если detour не доступен собираем
//     без него и даем ⚠»). С SPEC 113-B до 1.1.171 тут выбрасывался носитель;
//     до SPEC 113-B ключ снимался молча — теперь снимается с записью в отчёт,
//     одной на пару источник × цель. Сюда висячий detour доезжает, только
//     если цель — исчезнувший селектор шаблона (выключили мульти-VPN) или
//     выше по конвейеру баг: недоступную цель канонического detour снимает
//     резолв NodeLink (core/config/nodelink_resolve.go);
//     так же — detour внутри derp_dialer и wireguard_dialer узла Tailscale;
//     handshake_detour на несуществующий тег — запись удаляется целиком с
//     кодом handshake_detour_unavailable (контракт 1.1.261): без ключа узел
//     молча вышел бы со своей страной;
//  2. группа: участники-призраки исключаются; пустая группа удаляется;
//     default вне состава заменяется первым участником;
//  3. цепочка: позиция на несуществующий тег ИЛИ другая цепочка на позиции
//     ≥ 1 — цепочка удаляется целиком (маршрут без хопа — другой маршрут,
//     см. WIZARD_STATE.md);
//  4. группа, стоящая позицией ≥ 1 какой-либо цепочки (транзитивно, через
//     вложенные группы), не содержит цепочек: ядро обходит ЛИСТЬЯ группы на
//     старте и отвергает вложенную цепочку («nested chain is only allowed at
//     position 0») — check это не ловит, падает только run;
//  5. кольцо по любым рёбрам (member → позиция цепочки → …) разрывается по
//     ребру, замкнувшему цикл; кольцо, замкнувшееся ребром detour, — выходом узла
//     из состава ближайшей группы на этом пути, а без групп — выбросом носителя:
//     снять detour значило бы тот же тихий direct.
//     Кольцо со ссылкой handshake_detour рвётся одинаково, с какого бы узла его
//     ни нашли (ringBreaks): есть в нём группа — узел выходит из её состава,
//     нет — выпадают все носители ссылок;
//  7. цепочка как перезапись detour (SPEC 165 ядра, только когда ядро цели
//     её делает): конфликт места, кольцо через хоп, локальный порт, занятый
//     тег хопа, rewrite с detour снимают цепочку — outbound_graph_chain_detour.go;
//  6. urltest с interval больше idle_timeout (в том числе дефолтного, 30m):
//     idle_timeout поднимается до interval — ядро отвергает такую пару в
//     конструкторе группы, и check это снова не ловит, падает только run
//     (см. outbound_graph_urltest.go).
//
// Удаление узла может делать висячими новые ссылки — проход повторяется до
// фикспойнта. finalTags мутируется на месте: секция route собирается позже
// и обязана видеть уже итоговое множество тегов.
package build

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/debuglog"
)

// graphEntry — разобранная запись кэша (outbound или endpoint).
type graphEntry struct {
	prefix     string // `// comment`-префикс легаси-записей
	m          map[string]interface{}
	raw        json.RawMessage // исходная строка для неразбираемых записей
	tag        string
	isEndpoint bool
	dirty      bool
	dropped    bool
}

// graphRef — ребро графа: запись from ведёт на тег ref.
type graphRef struct {
	from *graphEntry
	ref  string
	kind string // "detour" | "handshake_detour" | "member" | "chain"
}

// refs — рёбра записи в порядке обхода.
func (e *graphEntry) refs() []graphRef {
	memberKind := "member"
	if e.isChain() {
		memberKind = "chain"
	}
	out := make([]graphRef, 0, 8)
	for _, r := range e.members() {
		out = append(out, graphRef{e, r, memberKind})
	}
	if d, _ := e.m["detour"].(string); d != "" {
		out = append(out, graphRef{e, d, "detour"})
	}
	for _, key := range innerDialerKeys {
		if d := e.innerDetour(key); d != "" {
			out = append(out, graphRef{e, d, "detour"})
		}
	}
	if d := e.handshakeDetour(); d != "" {
		out = append(out, graphRef{e, d, handshakeDetourKey})
	}
	return out
}

// innerDialerKeys — объекты внутри узла со своим detour: ретранслятор и прямые
// соединения Tailscale (контракт 1.1.306).
var innerDialerKeys = []string{"derp_dialer", "wireguard_dialer"}

func (e *graphEntry) innerDetour(key string) string {
	dialer, _ := e.m[key].(map[string]interface{})
	d, _ := dialer["detour"].(string)
	return d
}

func (e *graphEntry) typ() string {
	t, _ := e.m["type"].(string)
	return t
}

func (e *graphEntry) isGroup() bool {
	t := e.typ()
	return t == "selector" || t == "urltest"
}

// handshakeDetourKey — ключ узла, чей туннель открывается через другой узел
// (контракт 1.1.261).
const handshakeDetourKey = "handshake_detour"

func (e *graphEntry) handshakeDetour() string {
	d, _ := e.m[handshakeDetourKey].(string)
	return d
}

func (e *graphEntry) isChain() bool { return e.typ() == "chain" }

// members возвращает срез строковых ссылок из m["outbounds"].
func (e *graphEntry) members() []string {
	arr, _ := e.m["outbounds"].([]interface{})
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (e *graphEntry) setMembers(members []string) {
	arr := make([]interface{}, len(members))
	for i, s := range members {
		arr[i] = s
	}
	e.m["outbounds"] = arr
	e.dirty = true
}

// sanitizeOutboundGraph — точка входа: принимает кэш и множество финальных
// тегов (template static + generated), возвращает кэш с вычищенным графом.
// finalTags мутируется: теги удалённых узлов исключаются.
//
// Второе значение — потери последнего рубежа: источники, чьи узлы выпали
// кольцом через detour (SPEC 113-B), и узлы, у которых снят detour на
// недоступную цель (1.1.171). Вызывающий доливает их в отчёт сборки: без
// этого и то и другое было бы молчаливым.
func sanitizeOutboundGraph(cache *ParsedCache, finalTags map[string]bool, chainDetour bool) (*ParsedCache, graphLosses) {
	return sanitizeGraph(cache, finalTags, nil, chainDetour, debuglog.WarnLog)
}

// warnFunc — куда сборка пишет предупреждения: журнал или никуда (noWarn),
// когда считают ответ, а конфиг не собирают.
type warnFunc func(format string, args ...interface{})

func noWarn(string, ...interface{}) {}

// static — outbound'ы шаблона (staticOutbounds): по ним видно, что помощник
// handshake_detour ведёт напрямую или в блок.
func sanitizeGraph(cache *ParsedCache, finalTags map[string]bool, static []json.RawMessage, chainDetour bool, warn warnFunc) (*ParsedCache, graphLosses) {
	if cache == nil || (len(cache.Outbounds) == 0 && len(cache.Endpoints) == 0) {
		return cache, graphLosses{}
	}

	entries := make([]*graphEntry, 0, len(cache.Outbounds)+len(cache.Endpoints))
	parse := func(raw json.RawMessage, isEndpoint bool) {
		prefix, jsonPart := splitEntryComment(string(raw))
		body := strings.TrimRight(strings.TrimSpace(jsonPart), ",")
		e := &graphEntry{prefix: prefix, raw: raw, isEndpoint: isEndpoint}
		if body != "" {
			dec := json.NewDecoder(strings.NewReader(body))
			dec.UseNumber()
			var m map[string]interface{}
			if err := dec.Decode(&m); err == nil {
				e.m = m
				e.tag, _ = m["tag"].(string)
			}
		}
		entries = append(entries, e)
	}
	for _, raw := range cache.Outbounds {
		parse(raw, false)
	}
	for _, raw := range cache.Endpoints {
		parse(raw, true)
	}

	byTag := make(map[string]*graphEntry, len(entries))
	for _, e := range entries {
		if e.m != nil && e.tag != "" {
			byTag[e.tag] = e
		}
	}

	dropped := map[string]string{}
	drop := func(e *graphEntry, why string) {
		if e.dropped {
			return
		}
		e.dropped = true
		if e.tag != "" {
			dropped[e.tag] = why
		}
		delete(finalTags, e.tag)
		warn("build: outbound %q removed from the config: %s", e.tag, why)
	}

	// dropDetourCarrier — выброс носителя перехода, замкнувшего кольцо, плюс
	// запись в реестр исключений. Собирается по источникам, а не по узлам: у подписки на
	// 500 нод сломанный detour ломает их все разом, и 500 одинаковых пометок в
	// UI были бы не сообщением, а шумом.
	excludedBySource := make(map[string]*SourceExclusion)
	var excludedOrder []string
	dropDetourCarrier := func(e *graphEntry, reason string) {
		if e.dropped {
			return
		}
		origin := cache.NodeOrigins[e.tag]
		drop(e, reason+" — the hop exists for anonymity and must not silently become a direct dial")
		key := origin.SourceID
		if key == "" {
			key = origin.SourceLabel
		}
		if key == "" {
			// Узел не из источника (ручной outbound шаблона) — реестр он не
			// наполняет: привязать пометку не к чему, warning выше уже сказан.
			return
		}
		if _, seen := excludedBySource[key]; !seen {
			excludedOrder = append(excludedOrder, key)
			excludedBySource[key] = &SourceExclusion{
				SourceID:    origin.SourceID,
				SourceLabel: origin.SourceLabel,
				Reason:      reason,
			}
		}
		// Счётчик растёт на КАЖДЫЙ снятый узел, а причина остаётся первой:
		// у подписки на 500 узлов сломанный переход снимает их все с одной и
		// той же причиной, и пользователю важно число, а не 500 повторов
		// (SPEC 115 §2, группировка по источнику).
		excludedBySource[key].DroppedNodes++
	}

	// stripDetour — правило 1: снятие detour на недоступную цель с записью
	// одной на пару источник × цель (как у резолва NodeLink).
	strippedByKey := make(map[string]*DetourStripped)
	var strippedOrder []string
	stripDetour := func(e *graphEntry, target string) {
		if e.m["detour"] == target {
			delete(e.m, "detour")
		}
		for _, key := range innerDialerKeys {
			if e.innerDetour(key) != target {
				continue
			}
			dialer := e.m[key].(map[string]interface{})
			if delete(dialer, "detour"); len(dialer) == 0 {
				delete(e.m, key)
			}
		}
		e.dirty = true
		origin := cache.NodeOrigins[e.tag]
		src := origin.SourceID
		if src == "" {
			src = origin.SourceLabel
		}
		if src == "" {
			// Узел не из источника (ручной outbound шаблона) — адресата нет,
			// warning в логе уже сказан.
			return
		}
		key := src + "\x00" + target
		if _, seen := strippedByKey[key]; !seen {
			strippedOrder = append(strippedOrder, key)
			strippedByKey[key] = &DetourStripped{SourceID: origin.SourceID, SourceLabel: origin.SourceLabel, Target: target}
		}
		strippedByKey[key].Nodes = append(strippedByKey[key].Nodes, e.tag)
	}

	// dropCoded — выброс записи с кодом реестра в отчёт на её источник.
	var warnings []GraphWarning
	dropCoded := func(e *graphEntry, code string, params map[string]string, why string) {
		if e.dropped {
			return
		}
		drop(e, why)
		origin := cache.NodeOrigins[e.tag]
		warnings = append(warnings, GraphWarning{
			SourceID:    origin.SourceID,
			SourceLabel: origin.SourceLabel,
			Subject:     e.tag,
			Code:        code,
			Params:      params,
			Reason:      why,
		})
	}
	// dropChain — правило 7: цепочка снята конфликтом перехвата.
	dropChain := func(c *graphEntry, code string, params map[string]string, why string) {
		p := map[string]string{"chain": c.tag}
		for k, v := range params {
			p[k] = v
		}
		dropCoded(c, code, p, why)
	}
	// dropHandshake — узел, которому не через кого открыться.
	dropHandshake := func(e *graphEntry, why string) {
		dropCoded(e, "handshake_detour_unavailable", map[string]string{"tag": e.tag, "target": e.handshakeDetour()}, why)
	}

	leftOut := &ringLosses{byTag: byTag, members: map[string][]ringLoss{}}
	exitTypes, staticMembers := exitMap(static, entries)

	// Fixpoint: каждое исправление может открыть следующее. Верхняя граница —
	// защитная: каждый содержательный проход удаляет узел или ребро, их
	// конечное число.
	for iter := 0; iter < len(entries)*4+8; iter++ {
		changed := false
		for _, e := range entries {
			if e.dropped || e.m == nil {
				continue
			}
			if sanitizeEntryRefs(e, byTag, finalTags, drop, stripDetour, dropHandshake, warn) {
				changed = true
			}
		}
		if pruneChainLeavesUnderGroups(entries, byTag, warn) {
			changed = true
		}
		if breakDependencyCycle(entries, byTag, !changed, drop, dropDetourCarrier, dropHandshake, leftOut.note, warn) {
			changed = true
		}
		if !changed && dropHandshakeWithoutExit(entries, exitTypes, staticMembers, dropHandshake) {
			changed = true
		}
		// Правило 7 — только на устоявшемся графе: висячие ссылки и кольца по
		// обычным рёбрам сперва разбирают правила 1–5.
		if !changed && chainDetour && applyChainDetourRules(entries, dropChain) {
			changed = true
		}
		if !changed {
			break
		}
	}

	out := &ParsedCache{}
	*out = *cache
	out.Outbounds = rebuildEntries(entries, false, true)
	out.Endpoints = rebuildEntries(entries, true, false)

	var losses graphLosses
	for _, key := range excludedOrder {
		losses.excluded = append(losses.excluded, *excludedBySource[key])
	}
	for _, key := range strippedOrder {
		losses.stripped = append(losses.stripped, *strippedByKey[key])
	}
	losses.warnings = warnings
	losses.dropped = dropped
	losses.leftOut = leftOut.groups(cache.NodeOrigins)
	return out, losses
}

// graphLosses — потери последнего рубежа для отчёта сборки.
type graphLosses struct {
	excluded []SourceExclusion
	stripped []DetourStripped
	warnings []GraphWarning
	dropped  map[string]string // тег снятой записи → почему
	route    routeLosses
	leftOut  []config.GroupLeftOut
}

// sanitizeEntryRefs — правила 1–3 для одной записи. Возвращает true, если
// что-то изменилось.
func sanitizeEntryRefs(e *graphEntry, byTag map[string]*graphEntry, finalTags map[string]bool, drop func(*graphEntry, string), stripDetour, dropHandshake func(*graphEntry, string), warn warnFunc) bool {
	changed := false

	// Контракт 1.1.171: висячий detour снимается, узел остаётся, источник
	// получает detour_unavailable.
	if d, _ := e.m["detour"].(string); d != "" && !finalTags[d] {
		warn("build: %q has detour target %q missing from the final config — hop removed, the node connects directly (detour_unavailable)", e.tag, d)
		stripDetour(e, d)
		changed = true
	}
	for _, key := range innerDialerKeys {
		if d := e.innerDetour(key); d != "" && !finalTags[d] {
			warn("build: %q has %s.detour target %q missing from the final config — removed (detour_unavailable)", e.tag, key, d)
			stripDetour(e, d)
			changed = true
		}
	}
	if d := e.handshakeDetour(); d != "" && !finalTags[d] {
		dropHandshake(e, "it is opened through “"+d+"”, which is not in the final config")
		return true
	}

	switch {
	case e.isChain():
		for i, ref := range e.members() {
			if !finalTags[ref] {
				drop(e, "position “"+ref+"” does not exist in the final config — a route without the hop is a different route")
				return true
			}
			if i >= 1 {
				// Прямая ссылка на другую цепочку законна только позицией 0
				// (инвариант ядра, protocol/chain). Группы с цепочками в
				// листьях чистит pruneChainLeavesUnderGroups.
				if t := byTag[ref]; t != nil && !t.dropped && t.isChain() {
					drop(e, "chain “"+ref+"” sits at position ≥ 1 — the core allows a nested chain only as the first position")
					return true
				}
			}
		}
	case e.isGroup():
		// Правило 6 — не про рёбра, а про опции самой группы, поэтому идёт
		// до разбора состава: пара interval/idle_timeout ломает старт даже у
		// группы, чей состав безупречен.
		if sanitizeURLTestTimings(e, warn) {
			changed = true
		}
		members := e.members()
		kept := members[:0]
		var lost []string
		for _, ref := range members {
			if finalTags[ref] {
				kept = append(kept, ref)
			} else {
				lost = append(lost, ref)
			}
		}
		if len(lost) > 0 {
			warn("build: group %q: members %v do not exist in the final config — excluded from the members", e.tag, lost)
			e.setMembers(kept)
			changed = true
		}
		if len(kept) == 0 {
			drop(e, "no members left")
			return true
		}
		if def, _ := e.m["default"].(string); def != "" && !containsString(kept, def) {
			warn("build: group %q: default %q is outside the members — replaced with %q", e.tag, def, kept[0])
			e.m["default"] = kept[0]
			e.dirty = true
			changed = true
		}
	}
	return changed
}

// pruneChainLeavesUnderGroups — правило 4: множество групп, достижимых как
// позиция ≥ 1 какой-либо цепочки (транзитивно через вложенные группы), не
// должно содержать цепочек в участниках.
func pruneChainLeavesUnderGroups(entries []*graphEntry, byTag map[string]*graphEntry, warn warnFunc) bool {
	// Стартовое множество: группы, на которые ссылаются позиции ≥ 1.
	queue := make([]string, 0, 8)
	seen := make(map[string]bool, 8)
	for _, e := range entries {
		if e.dropped || e.m == nil || !e.isChain() {
			continue
		}
		for i, ref := range e.members() {
			if i == 0 {
				continue
			}
			if t := byTag[ref]; t != nil && !t.dropped && t.isGroup() && !seen[ref] {
				seen[ref] = true
				queue = append(queue, ref)
			}
		}
	}
	changed := false
	for len(queue) > 0 {
		tag := queue[0]
		queue = queue[1:]
		g := byTag[tag]
		if g == nil || g.dropped {
			continue
		}
		members := g.members()
		kept := members[:0]
		var lost []string
		for _, ref := range members {
			t := byTag[ref]
			if t != nil && !t.dropped && t.isChain() {
				lost = append(lost, ref)
				continue
			}
			if t != nil && !t.dropped && t.isGroup() && !seen[ref] {
				seen[ref] = true
				queue = append(queue, ref)
			}
			kept = append(kept, ref)
		}
		if len(lost) > 0 {
			warn("build: group %q sits at chain position ≥ 1 — chains %v excluded from its members (the core allows a nested chain only as the first position)", tag, lost)
			g.setMembers(kept)
			changed = true
			// Пустая группа и default вне состава доработаются правилом 2
			// на следующей итерации фикспойнта.
		}
	}
	return changed
}

// findRing — обход в глубину от starts по рёбрам записей; один на сборку и на
// проверку правки до записи (LinkGraph). to пуст — первое найденное кольцо,
// его рёбра по порядку, последнее замыкает. to задан — путь от одного из
// starts до тега to. nil — не найдено.
func findRing(starts []*graphEntry, byTag map[string]*graphEntry, to string) []graphRef {
	return walkRings(starts, byTag, to, nil)
}

// walkRings — findRing, который найденное кольцо сперва отдаёт в cut: ответ ≥ 0 —
// номер снимаемого ребра кольца, и обход идёт дальше от записи, у которой его
// сняли; -1 — остановиться и вернуть кольцо. Если ребро — detour или позиция,
// cut выбросил саму запись. Итог тот же, что у обхода с начала после каждого
// снятия: у подписки, которая ходит через Направление, колец столько же, сколько
// узлов, и начинать заново на каждом долго. Состав групп правится перед возвратом.
func walkRings(starts []*graphEntry, byTag map[string]*graphEntry, to string, cut func(ring []graphRef) int) []graphRef {
	gone := map[*graphEntry]map[string]bool{}
	defer func() {
		for e, refs := range gone {
			e.dropMembers(refs)
		}
	}()
	const (
		white = 0
		grey  = 1
		black = 2
	)
	color := make(map[string]int)
	var path []graphRef
	var back *graphEntry // запись, к которой обход возвращается после снятия
	var visit func(e *graphEntry) bool
	visit = func(e *graphEntry) bool {
		color[e.tag] = grey
		for _, r := range e.refs() {
			if to != "" && r.ref == to {
				path = append(path, r)
				return true
			}
			t := byTag[r.ref]
			if t == nil || t.dropped || t.m == nil || gone[e][r.ref] {
				continue
			}
			switch color[r.ref] {
			case grey:
				if to != "" {
					continue
				}
				path = append(path, r)
				at := 0
				for i := range path {
					if path[i].from == t {
						at = i
						break
					}
				}
				i := -1
				if cut != nil {
					i = cut(path[at:])
				}
				if i < 0 {
					path = path[at:]
					return true
				}
				off := path[at+i]
				path = path[:len(path)-1]
				if off.kind == "member" {
					if gone[off.from] == nil {
						gone[off.from] = map[string]bool{}
					}
					gone[off.from][off.ref] = true
				}
				switch {
				case e.dropped:
					color[e.tag] = black
					return false
				case off.from != e:
					back = off.from
					color[e.tag] = white
					return false
				}
			case white:
				path = append(path, r)
				if visit(t) {
					return true
				}
				path = path[:len(path)-1]
				if back == e {
					back = nil
				} else if back != nil {
					color[e.tag] = white
					return false
				}
			}
		}
		color[e.tag] = black
		return false
	}
	for _, e := range starts {
		if e.dropped || e.m == nil || e.tag == "" || color[e.tag] != white {
			continue
		}
		if visit(e) {
			return path
		}
	}
	return nil
}

// breakDependencyCycle — правило 5: DFS по рёбрам detour/member/позиция.
// Кольца, которые рвутся составом группы, снимаются за один обход, если висячие
// ссылки уже разобраны (calm); выброс записи
// и опустевшая группа меняют граф сильнее, и на них обход останавливается.
// true — что-то изменилось: фикспойнт вызовет снова, пока колец не останется.
func breakDependencyCycle(entries []*graphEntry, byTag map[string]*graphEntry, calm bool, drop, dropDetourCarrier, dropHandshake func(*graphEntry, string), note func(ring []graphRef, cut graphRef), warn warnFunc) bool {
	left := map[*graphEntry]int{}
	changed := false
	ring := walkRings(entries, byTag, "", func(ring []graphRef) int {
		breaks := ringBreaks(ring)
		if !calm || len(breaks) != 1 || breaks[0].kind != "member" {
			return -1
		}
		g := breaks[0].from
		if _, seen := left[g]; !seen {
			uniq := map[string]bool{}
			for _, m := range g.members() {
				if t := byTag[m]; t == nil || !t.dropped {
					uniq[m] = true
				}
			}
			left[g] = len(uniq)
		}
		if left[g] <= 1 {
			return -1
		}
		left[g]--
		changed = true
		warnMemberRing(breaks[0], warn)
		note(ring, breaks[0])
		return ringIndex(ring, breaks[0])
	})
	if ring == nil {
		return changed
	}
	for _, found := range ringBreaks(ring) {
		note(ring, found)
		breakRing(found, drop, dropDetourCarrier, dropHandshake, warn)
	}
	return true
}

// exitMap — типы записей и состав групп шаблона.
func exitMap(static []json.RawMessage, entries []*graphEntry) (types map[string]string, members map[string][]string) {
	types, members = map[string]string{}, map[string][]string{}
	note := func(e *graphEntry) { types[e.tag] = e.typ() }
	for _, raw := range static {
		e := &graphEntry{}
		if json.Unmarshal(raw, &e.m) != nil || e.m == nil {
			continue
		}
		e.tag, _ = e.m["tag"].(string)
		note(e)
		members[e.tag] = config.ExitMembers(e.typ(), e.members())
	}
	for _, e := range entries {
		if e.m != nil {
			note(e)
		}
	}
	return types, members
}

// dropHandshakeWithoutExit — узел с handshake_detour, чей помощник не годится
// (config.HandshakeTargetFits), удаляется. Обычно его снимает генератор; сюда доходит
// группа, опустевшая здесь.
func dropHandshakeWithoutExit(entries []*graphEntry, types map[string]string, static map[string][]string, dropHandshake func(*graphEntry, string)) bool {
	var members map[string][]string
	changed := false
	for _, e := range entries {
		if e.dropped || e.m == nil || e.handshakeDetour() == "" {
			continue
		}
		if members == nil {
			members = make(map[string][]string, len(static))
			for tag, list := range static {
				members[tag] = list
			}
			for _, g := range entries {
				if !g.dropped && g.m != nil {
					members[g.tag] = config.ExitMembers(g.typ(), g.members())
				}
			}
		}
		if !config.HandshakeTargetFits(e.handshakeDetour(), types, members) {
			dropHandshake(e, "it is opened through “"+e.handshakeDetour()+"”, which has no server to choose, can block the traffic or picks a direct connection by itself")
			changed = true
		}
	}
	return changed
}

// ringBreaks — рёбра, по которым рвётся кольцо.
//
// Кольцо, замкнутое ссылкой detour, рвётся составом ближайшей перед ней группы:
// сервер через `vpn ①`, который предлагает `proxy-out`, а тот берёт все серверы,
// уходит из состава `proxy-out` и остаётся в конфиге — тот же принцип, что у
// сервера прямо через Направление (решение владельца 13.12.2026). Групп в кольце
// нет — выпадает носитель. В кольце со ссылкой handshake_detour — то же от неё, а
// без групп — все ссылки detour и handshake_detour кольца. Иначе — замкнувшее ребро.
func ringBreaks(ring []graphRef) []graphRef {
	at := -1
	for i, r := range ring {
		if r.kind == handshakeDetourKey {
			at = i
		}
	}
	last := len(ring) - 1
	if at < 0 {
		if ring[last].kind == "detour" {
			for i := last; i >= 0; i-- {
				if ring[i].kind == "member" {
					return ring[i : i+1]
				}
			}
		}
		return ring[last:]
	}
	var out []graphRef
	for i := range ring {
		r := ring[(at-i+len(ring))%len(ring)]
		switch r.kind {
		case "member":
			return []graphRef{r}
		case "detour", handshakeDetourKey:
			out = append(out, r)
		}
	}
	return out
}

// breakRing разрывает кольцо по ребру found.
func breakRing(found graphRef, drop, dropDetourCarrier, dropHandshake func(*graphEntry, string), warn warnFunc) {
	switch found.kind {
	case handshakeDetourKey:
		dropHandshake(found.from, "it is opened through “"+found.ref+"”, and the way from there leads back to it")
	case "detour":
		// SPEC 113-B: снять detour значило бы отправить трафик носителя напрямую
		// — молча и вопреки настройке. Выбрасывается носитель.
		warn("build: dependency ring through detour %q → %q — node excluded (fail-closed)", found.from.tag, found.ref)
		dropDetourCarrier(found.from, "circular link: the hop to “"+found.ref+"” comes back around the chain")
	case "chain":
		drop(found.from, "dependency ring through position “"+found.ref+"”")
	default: // member
		warnMemberRing(found, warn)
		found.from.dropMembers(map[string]bool{found.ref: true})
	}
}

func warnMemberRing(r graphRef, warn warnFunc) {
	warn("build: dependency ring: %q excluded from the members of group %q", r.ref, r.from.tag)
}

func (e *graphEntry) dropMembers(gone map[string]bool) {
	members := e.members()
	kept := members[:0]
	for _, ref := range members {
		if !gone[ref] {
			kept = append(kept, ref)
		}
	}
	e.setMembers(kept)
}

func ringIndex(ring []graphRef, r graphRef) int {
	for i := range ring {
		if ring[i] == r {
			return i
		}
	}
	return -1
}

// rebuildEntries собирает записи обратно в срез кэша.
func rebuildEntries(entries []*graphEntry, endpoints bool, compact bool) []json.RawMessage {
	var out []json.RawMessage
	for _, e := range entries {
		if e.isEndpoint != endpoints {
			continue
		}
		if e.dropped {
			continue
		}
		if e.m == nil || !e.dirty {
			out = append(out, e.raw)
			continue
		}
		var rebuilt []byte
		var err error
		if compact {
			rebuilt, err = json.Marshal(e.m)
		} else {
			rebuilt, err = json.MarshalIndent(e.m, "", IndentBase)
		}
		if err != nil {
			out = append(out, e.raw)
			continue
		}
		out = append(out, json.RawMessage(e.prefix+string(rebuilt)))
	}
	return out
}

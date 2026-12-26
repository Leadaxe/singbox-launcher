// File chain_validate.go — предупреждения о цепочке, которые нельзя вывести
// из неё одной (SPEC 110, фаза 4).
//
// От ChainEmitError отличаются тем, что смотрят НЕ на цепочку, а на то, из
// чего она составлена: какие узлы стоят на позициях и что у них внутри.
// Эмиттер этого не знает и знать не должен — он получает уже отобранный
// набор тегов.
package config

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/usererr"
)

// ChainNestedConflict — теги вложенных цепочек, стоящих не на позиции 0.
//
// Ядро допускает вложенную цепочку только первой позицией
// (`protocol/chain/chain.go:279`): звено — это «узел через предыдущую
// позицию», а цепочка не узел, её нельзя пересобрать под чужой диалер.
func ChainNestedConflict(c *configtypes.SourceChain, chainTags map[string]bool) []string {
	if c == nil || len(chainTags) == 0 {
		return nil
	}
	var out []string
	hops := c.HopsOrNil()
	for i := 1; i < len(hops); i++ {
		if chainTags[hops[i]] {
			out = append(out, hops[i])
		}
	}
	return out
}

// ChainLayerTag — служебный тег префикса цепочки: путь от клиента до позиции
// pos включительно.
//
// Парен ChainInternalTag: там эти теги распознаются, чтобы не пустить их в
// конфиг, здесь — собираются, чтобы спросить у ядра задержку. Схема имени
// принадлежит ядру (`protocol/chain`), и держать её в одном файле с
// распознавателем обязательно: разойдись они — проба молча мерила бы не то.
func ChainLayerTag(chainTag string, pos int) string {
	return chainTag + "#" + strconv.Itoa(pos)
}

// ChainInternalTag — тег вида `<chain>#<i>`, который цепочка резервирует под
// свои звенья.
//
// Такие теги существуют только в рантайме ядра: в конфиге их нет, целью
// правила они быть не могут, и предлагать их пользователю — значит дать
// собрать конфиг со ссылкой в никуда (SPEC 110 T6).
//
// Пробел перед `#` исключает совпадение: публичные подписки сплошь и рядом
// называют узлы «Germany #1», и без этой оговорки живой узел пропадал бы из
// кандидатов позиций и целей правил. Имя цепочки обрезается по краям при
// сохранении, поэтому настоящий служебный тег пробела перед `#` не несёт.
func ChainInternalTag(tag string) bool {
	i := strings.LastIndex(tag, "#")
	if i <= 0 || i == len(tag)-1 {
		return false
	}
	if tag[i-1] == ' ' || tag[i-1] == '\t' {
		return false
	}
	for _, r := range tag[i+1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ChainBuiltinHopTags — служебные теги шаблона, которые форма предлагает
// позициями цепочки и которые ResolveChainSources обязан считать известными:
// шаблонные константы подмешиваются в конфиг только на финальной сборке, и
// без этого списка форма и сборка расходились бы («direct-out» предложен —
// «direct-out» не найден).
var ChainBuiltinHopTags = []string{"direct-out"}

// ChainDetourProblem — то, на чём ядро с перезаписью цепочки в detour (SPEC 165
// форка) отвергнет весь конфиг. Chain — цепочка, которую надо снять (или
// исправить в редакторе); Code и Params — запись реестра warnings.json.
type ChainDetourProblem struct {
	Chain  string
	Code   string
	Params map[string]string
	Reason string
}

// chainHopLocalPortFields — фиксированные локальные порты по типу узла
// (ALGORITHM К5 ядра): под detour сокет узлу открывает хоп.
var chainHopLocalPortFields = map[string][]string{
	"wireguard":   {"listen_port"},
	"tailscale":   {"listen_port", "relay_server_port"},
	"openconnect": {"dtls_local_port"},
}

// CopyChainPortFields переносит в dst (type уже стоит) фиксированные локальные
// порты тела узла: по ним ChainDetourProblems судит позицию цепочки.
func CopyChainPortFields(dst, body map[string]interface{}) {
	typ, _ := dst["type"].(string)
	for _, f := range chainHopLocalPortFields[typ] {
		if v, ok := body[f]; ok {
			dst[f] = v
		}
	}
}

// chainGraph — граф исходящих в форме конфига глазами перехвата цепочек.
type chainGraph struct {
	byTag  map[string]map[string]interface{}
	chains []map[string]interface{}
}

func newChainGraph(entries []map[string]interface{}) *chainGraph {
	g := &chainGraph{byTag: make(map[string]map[string]interface{}, len(entries))}
	for _, e := range entries {
		tag, _ := e["tag"].(string)
		if tag == "" {
			continue
		}
		g.byTag[tag] = e
		if t, _ := e["type"].(string); t == configtypes.ChainOutboundType {
			g.chains = append(g.chains, e)
		}
	}
	return g
}

func (g *chainGraph) typeOf(tag string) string {
	t, _ := g.byTag[tag]["type"].(string)
	return t
}

func chainRefs(v interface{}) []string {
	arr, _ := v.([]interface{})
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (g *chainGraph) isGroup(tag string) bool {
	t := g.typeOf(tag)
	return t == "selector" || t == "urltest"
}

// reach — тег и всё, что достижимо из него через члены групп.
func (g *chainGraph) reach(tag string) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(string)
	walk = func(t string) {
		if seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
		if g.isGroup(t) {
			for _, m := range chainRefs(g.byTag[t]["outbounds"]) {
				walk(m)
			}
		}
	}
	walk(tag)
	return out
}

func (g *chainGraph) counted(tag string) bool {
	if _, ok := g.byTag[tag]; !ok {
		return false // статика шаблона (direct-out): ядро её не перехватывает
	}
	t := g.typeOf(tag)
	return t != "direct" && t != "block"
}

// handshakeDetour — через кого открывается туннель узла (контракт 1.1.261).
// Такому узлу ядро detour цепочки не ставит.
func (g *chainGraph) handshakeDetour(tag string) string {
	d, _ := g.byTag[tag][buildHandshakeDetourField].(string)
	return strings.TrimSpace(d)
}

// ChainIntercept — узел, которому ядро с перезаписью цепочки ставит detour на
// позицию ниже.
type ChainIntercept struct {
	Below string // тег позиции ниже
	Chain string
	At    string // тег позиции, через которую узел перехвачен
	Pos   int    // номер этой позиции (с нуля)
}

// intercepts — перехваченные узлы по тегам; цепочки из skip не в счёт.
func (g *chainGraph) intercepts(skip map[string]bool) map[string]ChainIntercept {
	out := map[string]ChainIntercept{}
	for _, c := range g.chains {
		ctag, _ := c["tag"].(string)
		if skip[ctag] {
			continue
		}
		hops := chainRefs(c["outbounds"])
		for pos := 1; pos < len(hops); pos++ {
			for _, t := range g.reach(hops[pos]) {
				if g.counted(t) && !g.isGroup(t) && g.typeOf(t) != configtypes.ChainOutboundType && g.handshakeDetour(t) == "" {
					if _, ok := out[t]; !ok {
						out[t] = ChainIntercept{Below: hops[pos-1], Chain: ctag, At: hops[pos], Pos: pos}
					}
				}
			}
		}
	}
	return out
}

// ChainIntercepts — перехваченные узлы графа (форма — как у ChainDetourProblems).
func ChainIntercepts(entries []map[string]interface{}) map[string]ChainIntercept {
	return newChainGraph(entries).intercepts(nil)
}

// ChainDetourProblems проверяет граф исходящих (outbounds и endpoints в форме
// конфига, в порядке записей) по правилам перезаписи цепочки ядра (SPEC 165,
// сверено с ядром d9fc75468) и возвращает проблемы в порядке цепочек. Одна и
// та же функция зовётся сборкой (снимает цепочку) и редактором цепочки
// (показывает причину до сохранения), чтобы они не разошлись.
//
//   - одно место на тег: узел или группа, достижимые с позиций цепочек (все
//     члены групп любой вложенности, кроме direct и block), не нужны двум
//     местам, из которых хотя бы одно — позиция ≥ 1: другой цепочке или
//     второй позиции ≥ 1 той же; общий вход двух цепочек (позиция 0 обеих) —
//     не конфликт (решение владельца 26.11); снимается поздняя из двух;
//   - кольцо: узел позиции ≥ 1 ходит через позицию ниже, и если оттуда (по
//     членам групп, detour и позициям цепочек) путь возвращается к нему —
//     кольцо: `[A, Группа{A, X}]` (chain_detour_ring, подсказка — копия группы
//     без A) или свой detour узла нижней позиции в узел выше
//     (chain_detour_ring_detour);
//   - фиксированный локальный порт у узла позиции ≥ 1;
//   - handshake_detour у узла позиции ≥ 1: ядро конфиг примет, но трафик узла
//     пойдёт мимо нижних позиций;
//   - тег хопа `<цепочка>#<i>` занят;
//   - rewrite цепочки меняет detour или под типом узла позиции ≥ 1 несёт не объект
//     (chain_invalid; тип, которого в цепочке нет, ядру не мешает).
func ChainDetourProblems(entries []map[string]interface{}) []ChainDetourProblem {
	g := newChainGraph(entries)
	byTag, chains := g.byTag, g.chains
	typeOf, strs, isGroup, reach, counted := g.typeOf, chainRefs, g.isGroup, g.reach, g.counted

	var out []ChainDetourProblem
	dropped := map[string]bool{}
	add := func(chain, code, reason string, params map[string]string) {
		if dropped[chain] {
			return
		}
		dropped[chain] = true
		p := map[string]string{"chain": chain}
		for k, v := range params {
			p[k] = v
		}
		out = append(out, ChainDetourProblem{Chain: chain, Code: code, Params: p, Reason: reason})
	}

	// Собственные проверки цепочки: тег хопа, rewrite, локальный порт.
	for _, c := range chains {
		ctag, _ := c["tag"].(string)
		hops := strs(c["outbounds"])
		for i := range hops {
			if ht := ChainLayerTag(ctag, i); byTag[ht] != nil {
				add(ctag, "chain_hop_tag_taken", "tag “"+ht+"” is reserved for the chain hop but already used", map[string]string{"tag": ht})
			}
		}
		rewrite, _ := c["rewrite"].(map[string]interface{})
		for typ, patch := range rewrite {
			if pm, ok := patch.(map[string]interface{}); ok {
				if _, has := pm["detour"]; has {
					add(ctag, "chain_rewrite_detour", "rewrite["+typ+"] cannot change detour", map[string]string{"type": typ})
				}
			}
		}
		for pos := 1; pos < len(hops); pos++ {
			for _, t := range reach(hops[pos]) {
				if !counted(t) || isGroup(t) {
					continue
				}
				if patch, has := rewrite[typeOf(t)]; has {
					if _, why := ChainRewriteError(map[string]interface{}{typeOf(t): patch}); why != "" {
						add(ctag, codeChainInvalid, why, map[string]string{"reason": why})
					}
				}
				if g.handshakeDetour(t) != "" {
					add(ctag, "chain_hop_handshake_detour", "node “"+t+"” at position "+strconv.Itoa(pos+1)+" is opened through its own server and then connects directly, past the positions below",
						map[string]string{"node": t, "position": strconv.Itoa(pos + 1)})
				}
				var fields []string
				for _, f := range chainHopLocalPortFields[typeOf(t)] {
					if v, has := byTag[t][f]; has && !chainZeroJSON(v) {
						fields = append(fields, f)
					}
				}
				if len(fields) > 0 {
					add(ctag, "chain_hop_local_port", "node “"+t+"” at position "+strconv.Itoa(pos+1)+" has "+strings.Join(fields, ", "),
						map[string]string{"node": t, "position": strconv.Itoa(pos + 1), "fields": strings.Join(fields, ", ")})
				}
			}
		}
	}

	// Одно место на тег.
	type place struct {
		chain string
		pos   int
		order int
	}
	places := map[string][]place{}
	for ci, c := range chains {
		ctag, _ := c["tag"].(string)
		if dropped[ctag] {
			continue
		}
		for pos, h := range strs(c["outbounds"]) {
			for _, t := range reach(h) {
				if !counted(t) {
					continue
				}
				dup := false
				for _, p := range places[t] {
					if p.chain == ctag && p.pos == pos {
						dup = true
					}
				}
				if !dup {
					places[t] = append(places[t], place{ctag, pos, ci})
				}
			}
		}
	}
	tags := make([]string, 0, len(places))
	for t := range places {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	for _, t := range tags {
		ps := places[t]
	pairs:
		for i := range ps {
			for j := i + 1; j < len(ps); j++ {
				a, b := ps[i], ps[j]
				// Решение владельца 26.11: общий вход двух цепочек (узел или
				// группа на позиции 0 обеих) — не конфликт; конфликт — когда
				// место нужно хотя бы одной цепочке на позиции ≥ 1. Позиция 0
				// и позиция выше одной цепочки — кольцо, ниже.
				if a.pos == 0 && b.pos == 0 {
					continue
				}
				if a.chain == b.chain && (a.pos == 0 || b.pos == 0 || a.pos == b.pos) {
					continue
				}
				victim, other := b, a
				if a.order > b.order {
					victim, other = a, b
				}
				add(victim.chain, "chain_detour_conflict",
					"“"+t+"” is needed on chain “"+other.chain+"” position "+strconv.Itoa(other.pos+1)+" and on chain “"+victim.chain+"” position "+strconv.Itoa(victim.pos+1)+" — make a copy of it for one of them",
					map[string]string{"node": t, "other": other.chain})
				break pairs
			}
		}
	}

	// Кольца: рёбра — члены групп, detour (у перехваченного узла — хоп, то
	// есть позиция ниже его цепочки) и позиции цепочек.
	intercept := g.intercepts(dropped)
	entryOf := map[string]map[string]bool{} // цепочка → достижимое с позиции 0
	for _, c := range chains {
		ctag, _ := c["tag"].(string)
		if dropped[ctag] {
			continue
		}
		if hops := strs(c["outbounds"]); len(hops) > 0 {
			entryOf[ctag] = map[string]bool{}
			for _, t := range reach(hops[0]) {
				entryOf[ctag][t] = true
			}
		}
	}
	next := func(tag string) []string {
		e := byTag[tag]
		if e == nil {
			return nil
		}
		var refs []string
		if isGroup(tag) || typeOf(tag) == configtypes.ChainOutboundType {
			refs = append(refs, strs(e["outbounds"])...)
		}
		if i, ok := intercept[tag]; ok {
			refs = append(refs, i.Below)
		} else if d, _ := e["detour"].(string); d != "" {
			refs = append(refs, d)
		} else if d := g.handshakeDetour(tag); d != "" {
			refs = append(refs, d)
		}
		return refs
	}
	reaches := func(from, target string) bool {
		seen := map[string]bool{}
		stack := []string{from}
		for len(stack) > 0 {
			t := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if t == target {
				return true
			}
			if seen[t] {
				continue
			}
			seen[t] = true
			stack = append(stack, next(t)...)
		}
		return false
	}
	ringNodes := make([]string, 0, len(intercept))
	for t := range intercept {
		ringNodes = append(ringNodes, t)
	}
	sort.Strings(ringNodes)
	for _, t := range ringNodes {
		if !reaches(intercept[t].Below, t) {
			continue
		}
		c := intercept[t].Chain
		pos := strconv.Itoa(intercept[t].Pos + 1)
		if entryOf[c][t] {
			// Узел стоит на входе и внутри группы позиции выше.
			add(c, "chain_detour_ring",
				"node “"+t+"” is on the entry and inside “"+intercept[t].At+"” on position "+pos+" — make a copy of the group without “"+t+"” for this position",
				map[string]string{"node": t, "group": intercept[t].At, "position": pos})
			continue
		}
		add(c, "chain_detour_ring_detour",
			"the detour of a lower position leads into “"+t+"” on position "+pos+" — a ring; clear that detour",
			map[string]string{"node": t, "position": pos})
	}
	return out
}

// chainZeroJSON — значение, которое ядро считает незаданным (0, "", false,
// пустой список или объект).
func chainZeroJSON(v interface{}) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case string:
		return x == ""
	case float64:
		return x == 0
	case json.Number:
		return x.String() == "0"
	case []interface{}:
		return len(x) == 0
	case map[string]interface{}:
		return len(x) == 0
	}
	return false
}

// Text — причина на языке интерфейса (реестр warnings.json).
func (p ChainDetourProblem) Text() string {
	return registryWarningText(p.Code, p.Params, p.Reason)
}

// ChainRewriteError — чем негодна таблица rewrite и для какого типа сервера: ядро
// ждёт под каждым типом объект опций и с другим значением не грузит весь конфиг.
// Пусто — годна. Одна у Debug API, вкладки JSON окна и сборки.
func ChainRewriteError(rewrite map[string]interface{}) (typ, why string) {
	typ, err := ChainRewriteRefusal(rewrite)
	if err != nil {
		why = err.Error()
	}
	return typ, why
}

// ChainRewriteRefusal — то же ошибкой: окно показывает её на своём языке.
func ChainRewriteRefusal(rewrite map[string]interface{}) (string, error) {
	types := make([]string, 0, len(rewrite))
	for typ := range rewrite {
		types = append(types, typ)
	}
	sort.Strings(types)
	for _, typ := range types {
		if strings.TrimSpace(typ) == "" {
			return typ, usererr.Userf("rewrite: a server type is empty: use the type from sing-box, for example \"vless\"")
		}
		options, ok := rewrite[typ].(map[string]interface{})
		if !ok {
			return typ, usererr.Userf("rewrite.%s must be an object with the options of this server type", typ)
		}
		for key := range options {
			if strings.TrimSpace(key) == "" {
				return typ, usererr.Userf("rewrite.%s: the name of an option is empty", typ)
			}
		}
	}
	return "", nil
}

// ChainEditProblems — ChainEditIssues текстами реестра на языке UI: с ними окно
// цепочки не сохраняется.
func ChainEditProblems(entries []map[string]interface{}, originalTag string, chain map[string]interface{}) []string {
	var out []string
	for _, p := range ChainEditIssues(entries, originalTag, chain) {
		out = append(out, p.Text())
	}
	return out
}

// ChainEditIssues — проблемы перезаписи цепочки до её сохранения: entries — граф
// исходящих, в котором запись правимой цепочки (по прежнему тегу originalTag)
// заменяется объектом chain. Только те, где цепочка — снимаемая или вторая сторона
// конфликта.
func ChainEditIssues(entries []map[string]interface{}, originalTag string, chain map[string]interface{}) []ChainDetourProblem {
	tag, _ := chain["tag"].(string)
	graph := make([]map[string]interface{}, 0, len(entries)+1)
	replaced := false
	for _, m := range entries {
		if t, _ := m["tag"].(string); t != "" && (t == originalTag || t == tag) {
			if !replaced {
				graph = append(graph, chain)
				replaced = true
			}
			continue
		}
		graph = append(graph, m)
	}
	if !replaced {
		graph = append(graph, chain)
	}
	var out []ChainDetourProblem
	for _, p := range ChainDetourProblems(graph) {
		if p.Chain != tag && p.Params["other"] != tag {
			continue
		}
		out = append(out, p)
	}
	return out
}

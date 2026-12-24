// File link_graph.go — «появится ли кольцо после этой правки»: граф ссылок
// состояния в тех же записях, рёбрах и обходе (findRing), что у последнего
// рубежа сборки. Команда, которая пишет состояние, сравнивает граф до и после
// правки и отказывает, вместо того чтобы сборка потом молча выбросила сервер.
package build

import (
	"encoding/json"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// LinkGraph — включённые узлы, группы, цепочки и Направления под тегами сборки.
//
// Рёбра двух видов. Названные: detour (личный и общий папки), handshake_detour,
// позиции цепочки, члены группы (папка или подписка целиком тоже), опции Направления.
// Отобранные: узлы, которых Направление или свёртка берёт фильтром. Кольцо из
// названных — всегда ошибка. Кольцо через отбор сборка обычно разбирает сама —
// не предлагает узел в Направлении, через которое он ходит (решение владельца
// 13.12.2026), — и ошибка оно, только если при этом выпадает сам узел.
type LinkGraph struct {
	entries  []*graphEntry
	byTag    map[string]*graphEntry
	selected map[*graphEntry][]string
	edges    map[linkEdge]bool // названные
	picks    map[linkEdge]bool // отобранные
	// broken — цепочки, которых в конфиге всё равно нет: позиция не нашлась.
	broken map[string]bool
	// twins — двойник автовыбора → его Направление или свёртка.
	twins map[string]string
	// rewrite — ядро цели ставит узлам цепочки detour на позицию ниже.
	rewrite bool
}

// RingStep — звено кольца: From ходит через To. Chain — в этой цепочке, а не
// своей ссылкой; At — позиция цепочки, в составе которой стоит From.
type RingStep struct{ From, To, Chain, At string }

type linkEdge struct{ from, to string }

// NewLinkGraph строит граф; st не меняется и после вызова не нужен. withOff —
// выключенное считать включённым: для NewNamedRing.
func NewLinkGraph(st *state.State, td *template.TemplateData, withOff bool) *LinkGraph {
	g := &LinkGraph{byTag: map[string]*graphEntry{}, selected: map[*graphEntry][]string{},
		edges: map[linkEdge]bool{}, picks: map[linkEdge]bool{}, broken: map[string]bool{}, twins: map[string]string{}}
	target := TargetSpecFromState(st)
	pc := &configtypes.ParserConfig{}
	pc.ParserConfig.Outbounds = copyDirections(st.Directions)
	for i := range st.Sources {
		pc.ParserConfig.Proxies = append(pc.ParserConfig.Proxies, st.Sources[i].ToProxySourceV4())
	}
	if withOff {
		switchAllOn(pc)
	}
	PrepareOutboundsForGenerator(pc, st.Rules, td, target)

	var systemTags []string
	if td != nil {
		systemTags = td.SystemOutboundTags()
	}
	var nodes, chains []*configtypes.ParsedNode
	bySource := map[int][]*configtypes.ParsedNode{}
	hops := map[*configtypes.ParsedNode][]configtypes.NodeLink{}
	config.EmitSources(pc, config.EmitSourcesOptions{SystemTags: systemTags}, func(i int, emitted *config.CanonicalEmitResult) bool {
		nodes = append(nodes, emitted.Nodes...)
		bySource[i] = emitted.Nodes
		return true
	})
	proxies := pc.ParserConfig.Proxies

	var directions, roots []string
	for _, d := range pc.ParserConfig.Outbounds {
		directions = append(directions, d.Tag)
	}
	roots = append(append(roots, directions...), systemTags...)
	for i := range proxies {
		for _, d := range proxies[i].LocalGroups {
			roots = append(roots, d.Tag)
		}
	}
	targets := config.BuildNodeLinkTargets(proxies, bySource, roots)
	targets.SetDirectionNames(directions)
	// Цепочки узлами становятся после словаря целей, как у сборки.
	for i := range proxies {
		if proxies[i].Disabled || proxies[i].Canonical == nil {
			continue
		}
		for _, cn := range proxies[i].Canonical.Nodes {
			if cn.Kind != string(state.SourceKindChain) || !cn.Enabled {
				continue
			}
			c := &configtypes.ParsedNode{Tag: cn.Tag, IdentityTag: cn.Tag, Scheme: configtypes.ChainOutboundType, SourceIndex: i}
			hops[c] = cn.Hops
			chains = append(chains, c)
			bySource[i] = append(bySource[i][:len(bySource[i]):len(bySource[i])], c)
		}
	}
	targets.AddLateNodes(proxies, bySource)
	nodes = append(nodes, chains...)

	add := func(tag, typ string, endpoint bool) *graphEntry {
		e := &graphEntry{tag: tag, isEndpoint: endpoint, m: map[string]interface{}{"tag": tag, "type": typ}}
		if _, dup := g.byTag[tag]; !dup {
			g.byTag[tag] = e
		}
		g.entries = append(g.entries, e)
		return e
	}
	resolve := func(links []configtypes.NodeLink) []string {
		var out []string
		for _, l := range links {
			found, _ := targets.ResolveMember(l)
			for _, r := range found {
				out = append(out, r.Tag)
			}
		}
		return out
	}
	hasGroup := false
	for _, n := range nodes {
		if n == nil || n.Tag == "" {
			continue
		}
		if n.Scheme == configtypes.ChainOutboundType {
			to := resolve(hops[n])
			if len(to) == 0 || len(to) != len(hops[n]) {
				g.broken[n.Tag] = true
				continue
			}
			add(n.Tag, configtypes.ChainOutboundType, false).setMembers(to)
			continue
		}
		typ, _ := n.Outbound["type"].(string)
		e := add(n.Tag, typ, config.IsEndpointScheme(n.Scheme))
		switch {
		case n.Scheme == configtypes.SchemeGroup:
			hasGroup = true
			e.setMembers(resolve(n.CanonicalGroupMembers))
		case n.CanonicalDetour != nil:
			if to := resolve([]configtypes.NodeLink{*n.CanonicalDetour}); len(to) == 1 {
				e.m["detour"] = to[0]
			}
		case n.CanonicalHandshakeDetour != nil:
			if to := resolve([]configtypes.NodeLink{*n.CanonicalHandshakeDetour}); len(to) == 1 {
				e.m[handshakeDetourKey] = to[0]
			}
		}
	}

	// Направления и свёртки — после узлов, как их выпускает генератор.
	picks := map[*graphEntry][]*configtypes.ParsedNode{}
	group := func(d configtypes.Direction, pool []*configtypes.ParsedNode, noGroups bool) {
		typ := d.Type
		if typ == "" {
			typ = "selector"
		}
		dir := add(d.Tag, typ, false)
		dir.setMembers(d.AddOutbounds)
		members, _ := config.PreviewSelectorNodes(pool, d)
		for _, n := range members {
			e := g.byTag[n.Tag]
			if e == nil {
				continue // цепочка без позиции
			}
			detour, _ := e.m["detour"].(string)
			if detour == "" {
				detour = e.handshakeDetour()
			}
			if (noGroups && n.Scheme == configtypes.SchemeGroup) || (detour != "" && (detour == d.Tag || detour == d.TwinOf)) {
				continue
			}
			picks[dir] = append(picks[dir], n)
		}
	}
	for i := range proxies {
		for _, d := range proxies[i].LocalGroups {
			group(d, bySource[i], d.NoGroupMembers)
		}
		if cs := proxies[i].Canonical; cs != nil && cs.Replace != nil {
			g.twins[cs.Replace.Tag+"-auto"] = cs.Replace.Tag
		}
	}
	pool := config.FilterDirectionCandidatePool(nodes, proxies)
	for _, d := range pc.ParserConfig.Outbounds {
		group(d, pool, d.TwinOf != "")
		if d.TwinOf != "" {
			g.twins[d.Tag] = d.TwinOf
		}
	}
	for _, e := range g.entries {
		for _, r := range e.refs() {
			g.edges[linkEdge{e.tag, r.ref}] = true
		}
	}
	g.pickMembers(picks, hasGroup)

	// Свёртка в пуле стоит тегом замены.
	for i := range proxies {
		if proxies[i].Disabled || proxies[i].Canonical == nil || proxies[i].Canonical.Replace == nil {
			continue
		}
		tag := config.FolderReplacePoolTag(proxies[i].Canonical.Replace)
		for _, d := range pc.ParserConfig.Outbounds {
			if d.TwinOf == "" && config.SelectorFiltersAcceptNode(d.Filters, config.ExposeTagSyntheticNode(tag, "")) {
				g.pick(g.byTag[d.Tag], tag)
			}
		}
	}

	g.rewrite = chainDetourRewriteActive(targetCoreVersion(target))
	return g
}

// switchAllOn включает всё в копии, собранной для графа.
func switchAllOn(pc *configtypes.ParserConfig) {
	for i := range pc.ParserConfig.Outbounds {
		pc.ParserConfig.Outbounds[i].Disabled = false
	}
	for i := range pc.ParserConfig.Proxies {
		ps := &pc.ParserConfig.Proxies[i]
		if ps.Canonical == nil {
			continue
		}
		ps.Disabled = false
		for j := range ps.Canonical.Nodes {
			ps.Canonical.Nodes[j].Enabled = true
		}
	}
}

// copyDirections — копия без общих карт: подготовка к генератору правит записи.
func copyDirections(dirs []configtypes.Direction) []configtypes.Direction {
	var out []configtypes.Direction
	raw, err := json.Marshal(dirs)
	if err != nil || json.Unmarshal(raw, &out) != nil {
		return append([]configtypes.Direction(nil), dirs...)
	}
	return out
}

func (g *LinkGraph) pick(e *graphEntry, tag string) {
	g.selected[e] = append(g.selected[e], tag)
	g.picks[linkEdge{e.tag, tag}] = true
}

// pickMembers — состав по фильтрам без цепочек и групп, путь которых ведёт
// обратно: их из состава вынимает генератор (dropChainsThroughDirection). Без
// групп он не видит и пути через другое Направление.
func (g *LinkGraph) pickMembers(picks map[*graphEntry][]*configtypes.ParsedNode, hasGroup bool) {
	structural := func(n *configtypes.ParsedNode) bool {
		return n.Scheme == configtypes.SchemeGroup || n.Scheme == configtypes.ChainOutboundType
	}
	view := make(map[string]*graphEntry, len(g.byTag))
	for tag, e := range g.byTag {
		if e.isGroup() && picks[e] != nil {
			if !hasGroup {
				continue
			}
			c := &graphEntry{tag: tag, m: map[string]interface{}{"type": e.typ()}}
			members := e.members()
			for _, n := range picks[e] {
				if structural(n) {
					members = append(members, n.Tag)
				}
			}
			c.setMembers(members)
			e = c
		}
		view[tag] = e
	}
	for _, e := range g.entries {
		for _, n := range picks[e] {
			if structural(n) && findRing([]*graphEntry{view[n.Tag]}, view, e.tag) != nil {
				continue
			}
			g.pick(e, n.Tag)
		}
	}
}

// NewRing — кольцо, которого в before не было, по звеньям от нового. nil —
// правка кольца не создаёт; кольцо, которое было до неё, не в счёт. Оба графа
// после вызова не годны.
func (g *LinkGraph) NewRing(before *LinkGraph) []RingStep {
	return g.withoutTwins(g.newRing(before))
}

func (g *LinkGraph) newRing(before *LinkGraph) []RingStep {
	if ring := g.newNamedRing(before); ring != nil {
		return ring
	}
	// Отбор: ошибка — новое кольцо, из-за которого выпадает сама запись.
	if ring := g.settle(before); ring != nil {
		return ring
	}
	// Перезапись цепочек. Цепочка, которой в конфиге не было и до правки, не в
	// счёт: из-за неё нельзя отказать во включении её же сервера.
	if !g.rewrite {
		return nil
	}
	before.settle(nil)
	for tag := range before.chainRings() {
		before.broken[tag] = true
	}
	rings := g.chainRings()
	for _, e := range g.entries {
		if ring := rings[e.tag]; ring != nil && !before.broken[e.tag] {
			return ring
		}
	}
	return nil
}

// NewNamedRing — то же только по названным ссылкам: от каждого нового ребра —
// не вернулся ли путь назад.
func (g *LinkGraph) NewNamedRing(before *LinkGraph) []RingStep {
	return g.withoutTwins(g.newNamedRing(before))
}

func (g *LinkGraph) newNamedRing(before *LinkGraph) []RingStep {
	for _, e := range g.entries {
		if g.byTag[e.tag] != e {
			continue
		}
		var fresh []graphRef
		var starts []*graphEntry
		for _, r := range e.refs() {
			t := g.byTag[r.ref]
			if t == nil || before.edges[linkEdge{e.tag, r.ref}] {
				continue
			}
			if t == e {
				return ringSteps([]graphRef{r})
			}
			fresh, starts = append(fresh, r), append(starts, t)
		}
		if len(starts) == 0 {
			continue
		}
		if path := findRing(starts, g.byTag, e.tag); path != nil {
			for _, r := range fresh {
				if r.ref == path[0].from.tag {
					return ringSteps(append([]graphRef{r}, path...))
				}
			}
		}
	}
	return nil
}

// settle рвёт кольца графа с отбором в порядке и правилами сборки. before —
// вернуть новое кольцо, разорванное выбросом записи; nil — рвать все.
func (g *LinkGraph) settle(before *LinkGraph) []RingStep {
	for e, tags := range g.selected {
		e.setMembers(append(e.members(), tags...))
	}
	var order []*graphEntry
	for _, endpoints := range []bool{false, true} {
		for _, e := range g.entries {
			if e.isEndpoint == endpoints {
				order = append(order, e)
			}
		}
	}
	drop := func(e *graphEntry, _ string) { e.dropped = true }
	for {
		ring := findRing(order, g.byTag, "")
		if ring == nil {
			return nil
		}
		breaks := ringBreaks(ring)
		if breaks[0].kind != "member" && before != nil {
			for i, r := range ring {
				edge := linkEdge{r.from.tag, r.ref}
				if !before.edges[edge] && !before.picks[edge] {
					return ringSteps(append(append([]graphRef(nil), ring[i:]...), ring[:i]...))
				}
			}
		}
		for _, r := range breaks {
			breakRing(r, drop, drop, drop, noWarn)
		}
	}
}

// chainRings — кольца через перезапись цепочек (правило 7) по тегу цепочки.
// Зовётся после settle: рёбра узлов дальше — как у ядра.
func (g *LinkGraph) chainRings() map[string][]RingStep {
	var raw []map[string]interface{}
	for _, e := range g.entries {
		if !e.dropped && g.byTag[e.tag] == e {
			raw = append(raw, e.m)
		}
	}
	hops := config.ChainIntercepts(raw)
	for tag, hop := range hops {
		g.byTag[tag].m["detour"] = hop.Below
	}
	out := map[string][]RingStep{}
	for _, e := range g.entries {
		hop, ok := hops[e.tag]
		if !ok || out[hop.Chain] != nil {
			continue
		}
		var ring []RingStep
		first := graphRef{from: e, ref: hop.Below, kind: "detour"}
		if hop.Below == e.tag {
			ring = ringSteps([]graphRef{first})
		} else if t := g.byTag[hop.Below]; t != nil {
			if path := findRing([]*graphEntry{t}, g.byTag, e.tag); path != nil {
				ring = ringSteps(append([]graphRef{first}, path...))
			}
		}
		for i := range ring {
			if h, ok := hops[ring[i].From]; ok && h.Below == ring[i].To {
				ring[i].Chain, ring[i].At = h.Chain, h.At
			}
		}
		if ring != nil {
			out[hop.Chain] = ring
		}
	}
	return out
}

func ringSteps(ring []graphRef) []RingStep {
	out := make([]RingStep, 0, len(ring))
	for _, r := range ring {
		out = append(out, RingStep{From: r.from.tag, To: r.ref})
	}
	return out
}

// withoutTwins — кольцо без шага «Направление → его двойник»: человек видит
// одно Направление.
func (g *LinkGraph) withoutTwins(ring []RingStep) []RingStep {
	var out []RingStep
	parent := ""
	for i, r := range ring {
		if g.twins[r.To] == r.From && len(ring) > 2 && i < len(ring)-1 {
			parent = r.From
			continue
		}
		if parent != "" {
			r.From, parent = parent, ""
		}
		out = append(out, r)
	}
	return out
}

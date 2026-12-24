// File link_graph.go — «появится ли кольцо после этой правки»: граф ссылок
// состояния в тех же записях, рёбрах и обходе (findRing), что у последнего
// рубежа сборки. Команда, которая пишет состояние, сравнивает граф до и после
// правки и отказывает, вместо того чтобы сборка потом молча выбросила сервер.
package build

import (
	"encoding/json"
	"strings"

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
	// detours — сколько узлов ходит через цель; lost — первый узел, чей detour
	// на эту цель сборка снимет: узел пошёл бы напрямую.
	detours map[linkTarget]int
	lost    map[linkTarget]LostDetour
	targets *config.NodeLinkTargets
	// problems — цепочки, которые сборка снимет за конфликт места или порт.
	problems []config.ChainDetourProblem
}

// linkTarget — адрес цели ссылки.
type linkTarget struct{ folder, tag string }

// LostDetour — узел From, чей detour на To сборка снимет. Chain — To — цепочка:
// сервер через цепочку не ходит; иначе цели нет в конфиге (выключена, пуста).
type LostDetour struct {
	From, To string
	Chain    bool
}

// RingStep — звено кольца: From ходит через To. Chain — в этой цепочке, а не
// своей ссылкой; At — позиция цепочки, в составе которой стоит From.
type RingStep struct{ From, To, Chain, At string }

type linkEdge struct{ from, to string }

// NewLinkGraph строит граф; st не меняется и после вызова не нужен. withOff —
// выключенное считать включённым: для NewNamedRing.
func NewLinkGraph(st *state.State, td *template.TemplateData, withOff bool) *LinkGraph {
	g := &LinkGraph{byTag: map[string]*graphEntry{}, selected: map[*graphEntry][]string{},
		edges: map[linkEdge]bool{}, picks: map[linkEdge]bool{}, broken: map[string]bool{}, twins: map[string]string{},
		detours: map[linkTarget]int{}, lost: map[linkTarget]LostDetour{}}
	target := TargetSpecFromState(st)
	pc := generatorInput(st, td, target, withOff)

	var systemTags []string
	if td != nil {
		systemTags = td.SystemOutboundTags()
	}
	var nodes, chains []*configtypes.ParsedNode
	bySource := map[int][]*configtypes.ParsedNode{}
	hops := map[*configtypes.ParsedNode][]configtypes.NodeLink{}
	bodies := map[*configtypes.ParsedNode]json.RawMessage{}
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
	g.targets = targets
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
			hops[c], bodies[c] = cn.Hops, cn.Body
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
	type riding struct {
		from string
		link linkTarget
		via  *configtypes.ParsedNode
	}
	var riders []riding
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
			e := add(n.Tag, configtypes.ChainOutboundType, false)
			if rw := configtypes.ChainFromBody(bodies[n], to).Rewrite; len(rw) > 0 {
				e.m["rewrite"] = rw
			}
			e.setMembers(to)
			continue
		}
		typ, _ := n.Outbound["type"].(string)
		e := add(n.Tag, typ, config.IsEndpointScheme(n.Scheme))
		config.CopyChainPortFields(e.m, n.Outbound)
		switch {
		case n.Scheme == configtypes.SchemeGroup:
			hasGroup = true
			e.setMembers(resolve(n.CanonicalGroupMembers))
		case n.CanonicalDetour != nil:
			if to := resolve([]configtypes.NodeLink{*n.CanonicalDetour}); len(to) == 1 {
				e.m["detour"] = to[0]
			}
			link := linkTarget{strings.TrimSpace(n.CanonicalDetour.FolderID), strings.TrimSpace(n.CanonicalDetour.Tag)}
			g.detours[link]++
			// Resolve — тот же резолв, что у сборки: цепочек он не видит.
			if res := targets.Resolve(*n.CanonicalDetour); res.Problem != "" {
				lost := LostDetour{From: n.Tag, To: link.tag}
				if found, _ := targets.ResolveMember(*n.CanonicalDetour); len(found) == 1 {
					lost.To, lost.Chain = found[0].Tag, true
				}
				g.lose(link, lost)
			} else if res.Node != nil && res.Node.Scheme == configtypes.SchemeGroup {
				riders = append(riders, riding{n.Tag, link, res.Node})
			}
		case n.CanonicalHandshakeDetour != nil:
			if to := resolve([]configtypes.NodeLink{*n.CanonicalHandshakeDetour}); len(to) == 1 {
				e.m[handshakeDetourKey] = to[0]
			}
		}
	}

	// Группа без членов в конфиг не идёт.
	for _, r := range riders {
		if e := g.byTag[r.via.Tag]; e != nil && len(e.members()) == 0 {
			g.lose(r.link, LostDetour{From: r.from, To: r.via.Tag})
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

// generatorInput — одноразовая проекция состояния в вход генератора узлов.
func generatorInput(st *state.State, td *template.TemplateData, target template.TargetSpec, withOff bool) *configtypes.ParserConfig {
	pc := &configtypes.ParserConfig{}
	pc.ParserConfig.Outbounds = copyDirections(st.Directions)
	for i := range st.Sources {
		pc.ParserConfig.Proxies = append(pc.ParserConfig.Proxies, st.Sources[i].ToProxySourceV4())
	}
	if withOff {
		switchAllOn(pc)
	}
	PrepareOutboundsForGenerator(pc, st.Rules, td, target)
	return pc
}

func (g *LinkGraph) lose(link linkTarget, l LostDetour) {
	if _, dup := g.lost[link]; !dup {
		g.lost[link] = l
	}
}

// NewLostDetour — ссылка detour, которую поставила правка и которую сборка
// снимет: узел пошёл бы напрямую, мимо VPN. all — граф до правки с включённым
// выключенным: ссылка, которая уже была, не в счёт, даже если её узел только
// включили или переименовали.
func (g *LinkGraph) NewLostDetour(all *LinkGraph) (LostDetour, bool) {
	for _, e := range g.entries {
		for link, l := range g.lost {
			if l.From == e.tag && g.detours[link] > all.detours[link] {
				return l, true
			}
		}
	}
	return LostDetour{}, false
}

// NewChainProblem — цепочка, которую из-за правки снимет сборка (конфликт места,
// локальный порт). Зовётся после NewRing.
func (g *LinkGraph) NewChainProblem(before *LinkGraph) (config.ChainDetourProblem, bool) {
	old := map[string]bool{}
	for _, p := range before.problems {
		old[p.Chain] = true
	}
	for _, p := range g.problems {
		if !old[p.Chain] && !before.broken[p.Chain] {
			return p, true
		}
	}
	return config.ChainDetourProblem{}, false
}

// ChainEntries — записи графа в форме конфига для проверки цепочки в редакторе
// (config.ChainEditProblems). Граф после вызова не годен.
func (g *LinkGraph) ChainEntries() []map[string]interface{} {
	g.settle(nil)
	return g.live()
}

func (g *LinkGraph) live() []map[string]interface{} {
	var raw []map[string]interface{}
	for _, e := range g.entries {
		if !e.dropped && g.byTag[e.tag] == e {
			raw = append(raw, e.m)
		}
	}
	return raw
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

// detourRingsWork — предел работы DetourRings (цели × записи): список целей
// открывается в окне. Цель сверх него не помечена, её остановит сохранение.
const detourRingsWork = 1000000

// DetourRings — какие из целей to замкнули бы круг, став detour узла holder.
// Старые кольца разобраны один раз на весь список. Граф остаётся годным.
func (g *LinkGraph) DetourRings(holder configtypes.NodeLink, to []configtypes.NodeLink) []bool {
	out := make([]bool, len(to))
	h := g.targets.Resolve(holder)
	if h.Problem != "" || g.byTag[h.Tag] == nil {
		return out
	}
	base := g.clone()
	base.settle(nil)
	base.selected = nil // отбор уже в составе групп
	back := base.reaching(h.Tag)
	work := 0
	for i, link := range to {
		t := g.targets.Resolve(link)
		if t.Problem != "" || !back[t.Tag] {
			continue
		}
		if work += len(g.entries); work > detourRingsWork {
			break
		}
		after := base.clone()
		after.byTag[h.Tag].m["detour"] = t.Tag
		out[i] = after.newNamedRing(base) != nil || after.settle(base) != nil
	}
	return out
}

// reaching — записи, от которых путь ведёт в to.
func (g *LinkGraph) reaching(to string) map[string]bool {
	in := map[string][]string{}
	for _, e := range g.entries {
		if e.dropped {
			continue
		}
		for _, r := range e.refs() {
			in[r.ref] = append(in[r.ref], e.tag)
		}
	}
	seen := map[string]bool{to: true}
	for queue := []string{to}; len(queue) > 0; queue = queue[1:] {
		for _, from := range in[queue[0]] {
			if !seen[from] {
				seen[from] = true
				queue = append(queue, from)
			}
		}
	}
	return seen
}

// adds — есть ли ребро, которого в before не было: без нового ребра нет и нового
// кольца, а разбор старых на больших подписках долгий.
func (g *LinkGraph) adds(before *LinkGraph) bool {
	for e := range g.edges {
		if !before.edges[e] {
			return true
		}
	}
	for e := range g.picks {
		if !before.picks[e] {
			return true
		}
	}
	return false
}

// clone — копия, которую можно потратить на NewRing; рёбра общие, их после
// постройки никто не меняет.
func (g *LinkGraph) clone() *LinkGraph {
	c := *g
	c.entries = make([]*graphEntry, 0, len(g.entries))
	c.byTag = make(map[string]*graphEntry, len(g.byTag))
	c.selected = make(map[*graphEntry][]string, len(g.selected))
	c.broken = make(map[string]bool, len(g.broken))
	for tag := range g.broken {
		c.broken[tag] = true
	}
	for _, e := range g.entries {
		n := *e
		n.m = make(map[string]interface{}, len(e.m)+1)
		for k, v := range e.m {
			n.m[k] = v
		}
		c.entries = append(c.entries, &n)
		if g.byTag[e.tag] == e {
			c.byTag[e.tag] = &n
		}
		if tags, ok := g.selected[e]; ok {
			c.selected[&n] = tags
		}
	}
	return &c
}

// NewRing — кольцо, которого в before не было, по звеньям от нового. nil —
// правка кольца не создаёт; кольцо, которое было до неё, не в счёт. Оба графа
// после вызова не годны.
func (g *LinkGraph) NewRing(before *LinkGraph) []RingStep {
	return g.withoutTwins(g.newRing(before))
}

func (g *LinkGraph) newRing(before *LinkGraph) []RingStep {
	if !g.adds(before) {
		return nil
	}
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
	// isNew — правка дала хоть одно ребро кольца; с какого оно места.
	isNew := func(ring []graphRef) (int, bool) {
		for i, r := range ring {
			edge := linkEdge{r.from.tag, r.ref}
			if before != nil && !before.edges[edge] && !before.picks[edge] {
				return i, true
			}
		}
		return 0, false
	}
	// Кольцо рвётся на ходу по замкнувшему ребру: у подписки, которая ходит
	// через Направление, колец столько же, сколько узлов. Группу обход проходит
	// один раз, поэтому состав правится после него.
	gone := map[*graphEntry]map[string]bool{}
	cut := func(ring []graphRef) bool {
		breaks := ringBreaks(ring)
		if len(breaks) != 1 || breaks[0] != ring[len(ring)-1] {
			return false
		}
		e := breaks[0].from
		if breaks[0].kind != "member" {
			if _, fresh := isNew(ring); fresh {
				return false
			}
			breakRing(breaks[0], drop, drop, drop, noWarn)
			return true
		}
		if gone[e] == nil {
			gone[e] = map[string]bool{}
		}
		gone[e][breaks[0].ref] = true
		return true
	}
	for {
		ring := walkRings(order, g.byTag, "", cut)
		for e, refs := range gone {
			var kept []string
			for _, m := range e.members() {
				if !refs[m] {
					kept = append(kept, m)
				}
			}
			e.setMembers(kept)
			delete(gone, e)
		}
		if ring == nil {
			return nil
		}
		breaks := ringBreaks(ring)
		if breaks[0].kind != "member" {
			if i, fresh := isNew(ring); fresh {
				return ringSteps(append(append([]graphRef(nil), ring[i:]...), ring[:i]...))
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
	raw := g.live()
	g.problems = config.ChainDetourProblems(raw)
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

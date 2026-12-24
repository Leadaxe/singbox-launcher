// File detour_loop.go — «путь вернётся сюда» для целей detour: узлы корня и
// узлы папок (решение владельца 11.12.2026, паритет с L×Box §239).
//
// Цель помечается Loop, если от неё переходы, которые реально получит сборка,
// приходят в узел, который получит выбираемую ссылку. Следующий хоп узла —
// как у сборки (core/config/canonical_emit.go:applyCanonicalDetourLink):
// личный detour узла, а без него — общий detour папки, и общий только у
// server-узла; у цепочки — её позиции, у группы — её члены. Группы свёртки ловит
// linkGraphReaches (SPEC 182). Путь через Направление зависит от его фильтра:
// такую цель судит граф сборки (build.LinkGraph.DetourRings).
package business

import (
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// detourGraph — индекс модели для поиска колец: строится один раз на
// список целей (папки бывают на сотни узлов).
type detourGraph struct {
	model     *wizardmodels.WizardModel
	rootOwner map[string]int // корневое имя → индекс источника
	byID      map[string]int // ULID источника → индекс
	// directions — включённые Направления и их двойники.
	directions map[string]bool
}

// LinkLoops — «цель ведёт обратно» для списков выбора.
type LinkLoops struct{ g *detourGraph }

// NewLinkLoops — индекс строится один раз на список целей.
func NewLinkLoops(model *wizardmodels.WizardModel) LinkLoops {
	return LinkLoops{newDetourGraph(model)}
}

// LeadsBack — вернётся ли путь от цели target к носителю h.
func (l LinkLoops) LeadsBack(h LinkHolder, target corestate.NodeLink) bool {
	back, _ := l.g.leadsBack(h, &target)
	return back
}

// markDirectionLoops помечает Loop у целей, путь от которых возвращается к
// узлу-носителю через Направление. Направление само целью не судится: сервер
// через Направление, чей фильтр берёт этот сервер, разрешён (решение владельца
// 13.12.2026). У папки носитель — сразу все её серверы: такой круг называет
// отказ при сохранении.
func markDirectionLoops(model *wizardmodels.WizardModel, holder detourHolder, keys []string, choices map[string]DetourChoice) {
	if len(keys) == 0 {
		return
	}
	link := configtypes.NodeLink{FolderID: holder.selfFolderID, Tag: holder.selfRawTag}
	if holder.selfID != "" {
		src := findSourceByID(model, holder.selfID)
		if src == nil || src.Kind != corestate.SourceKindServer {
			return
		}
		link = configtypes.NodeLink{Tag: strings.TrimSpace(src.NodeTagOrLabel())}
	}
	to := make([]configtypes.NodeLink, 0, len(keys))
	for _, k := range keys {
		l := choices[k].Link
		to = append(to, configtypes.NodeLink{FolderID: l.FolderID, Tag: l.Tag})
	}
	for i, loop := range build.NewLinkGraph(linkState(model), model.TemplateData, false).DetourRings(link, to) {
		if loop {
			c := choices[keys[i]]
			c.Loop = true
			choices[keys[i]] = c
		}
	}
}

func newDetourGraph(model *wizardmodels.WizardModel) *detourGraph {
	g := &detourGraph{model: model, rootOwner: map[string]int{}, byID: map[string]int{}, directions: map[string]bool{}}
	if model == nil {
		return g
	}
	for i := range model.GlobalOutbounds {
		if d := &model.GlobalOutbounds[i]; !d.Disabled {
			g.directions[d.Tag], g.directions[d.AutoTag()] = true, true
		}
	}
	for i := range model.Sources {
		s := &model.Sources[i]
		if s.ID != "" {
			g.byID[s.ID] = i
		}
		if !s.Enabled {
			continue
		}
		switch s.Kind {
		case corestate.SourceKindServer, corestate.SourceKindChain, corestate.SourceKindAuto:
			if tag := strings.TrimSpace(s.NodeTagOrLabel()); tag != "" {
				if _, dup := g.rootOwner[tag]; !dup {
					g.rootOwner[tag] = i
				}
			}
		}
	}
	// Свёртка главнее тёзки-узла (узел на сборке получает суффикс).
	for i := range model.Sources {
		s := &model.Sources[i]
		if !s.Enabled || s.Replace == nil {
			continue
		}
		if tag := strings.TrimSpace(s.Replace.Tag); tag != "" {
			g.rootOwner[tag] = i
			if s.Replace.Mode == corestate.FolderReplaceBoth {
				g.rootOwner[tag+"-auto"] = i
			}
		}
	}
	return g
}

// detourEntity — источник idx целиком (raw == "") или узел raw в нём.
type detourEntity struct {
	idx int
	raw string
}

func (g *detourGraph) resolve(link *corestate.NodeLink) (detourEntity, bool) {
	if link == nil || (strings.TrimSpace(link.Tag) == "" && !link.IsContainerLink()) {
		return detourEntity{}, false
	}
	if link.FolderID != "" {
		idx, ok := g.byID[link.FolderID]
		if !ok || !g.model.Sources[idx].Enabled {
			return detourEntity{}, false
		}
		return detourEntity{idx: idx, raw: link.Tag}, true
	}
	idx, ok := g.rootOwner[strings.TrimSpace(link.Tag)]
	if !ok {
		return detourEntity{}, false
	}
	return detourEntity{idx: idx}, true
}

func (g *detourGraph) node(idx int, raw string) *corestate.Node {
	s := &g.model.Sources[idx]
	for i := range s.Nodes {
		if s.Nodes[i].Tag == raw {
			return &s.Nodes[i]
		}
	}
	return nil
}

// reachesHolder — получит ли сущность e ссылку, которую выбирает носитель h.
func (g *detourGraph) reachesHolder(h LinkHolder, e detourEntity) bool {
	s := &g.model.Sources[e.idx]
	switch {
	case h.SourceID != "":
		if s.ID != h.SourceID {
			return false
		}
		if e.raw == "" || (s.Kind != corestate.SourceKindFolder && s.Kind != corestate.SourceKindSubscription) {
			return true
		}
		// Общий detour папки достаётся только server-узлу без личного.
		n := g.node(e.idx, e.raw)
		return n != nil && n.Detour == nil && n.Kind == corestate.SourceKindServer
	case h.FolderID != "":
		return s.ID == h.FolderID && (e.raw == "" || e.raw == h.RawTag)
	case h.RawTag != "":
		return e.raw == "" && strings.TrimSpace(s.NodeTagOrLabel()) == h.RawTag
	}
	return false
}

// next — ссылки, по которым сборка пойдёт дальше от сущности e.
func (g *detourGraph) next(e detourEntity) []*corestate.NodeLink {
	s := &g.model.Sources[e.idx]
	var out []*corestate.NodeLink
	addNode := func(n *corestate.Node) {
		out = append(out, n.HandshakeDetour)
		for i := range n.Hops {
			out = append(out, &n.Hops[i])
		}
		if n.Group != nil {
			for i := range n.Group.Members {
				out = append(out, &n.Group.Members[i])
			}
		}
		switch {
		case n.Detour != nil:
			out = append(out, n.Detour)
		case n.Kind == corestate.SourceKindServer && s.Kind != corestate.SourceKindServer:
			out = append(out, s.Detour)
		}
	}
	if e.raw != "" {
		if n := g.node(e.idx, e.raw); n != nil && n.Enabled {
			addNode(n)
		}
		return out
	}
	out = append(out, s.Detour, s.HandshakeDetour)
	for i := range s.Hops {
		out = append(out, &s.Hops[i])
	}
	if s.Group != nil {
		for i := range s.Group.Members {
			out = append(out, &s.Group.Members[i])
		}
	}
	for i := range s.Nodes {
		if s.Nodes[i].Enabled {
			addNode(&s.Nodes[i])
		}
	}
	return out
}

// leadsBack — вернётся ли путь от цели target к носителю h; viaDirection — по
// дороге встретилось Направление, его состав здесь не раскрыт.
func (g *detourGraph) leadsBack(h LinkHolder, target *corestate.NodeLink) (back, viaDirection bool) {
	if g.model == nil || (h.SourceID == "" && h.FolderID == "" && h.RawTag == "") {
		return false, false
	}
	seen := map[detourEntity]bool{}
	stack := []*corestate.NodeLink{target}
	for len(stack) > 0 {
		link := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		e, ok := g.resolve(link)
		if !ok && link != nil && link.FolderID == "" && g.directions[strings.TrimSpace(link.Tag)] {
			viaDirection = true
		}
		if !ok || seen[e] {
			continue
		}
		seen[e] = true
		if g.reachesHolder(h, e) {
			return true, viaDirection
		}
		stack = append(stack, g.next(e)...)
	}
	return false, viaDirection
}

package stateedit

// Отказ в правке, после которой ссылка между серверами вела бы не туда: круг
// (сервер идёт через сервер, а тот — обратно через него), сервер через цепочку,
// основное Направление без серверов, цепочка, которую сборка снимет. Граф и
// поиск круга — сборки (build.LinkGraph). Спрашивают и Debug API, и окно
// Конфигуратора — по несохранённой модели.

import (
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
)

// DetourField — поле запроса с целью дозвона.
const DetourField = "detour.tag"

// HandshakeDetourField — поле запроса с jump-сервером.
const HandshakeDetourField = "handshake_detour.tag"

// FoldField — поле запроса со свёрткой папки или подписки.
const FoldField = "replace"

// Тексты отказов: Debug API отдаёт их как есть, окно — переводом (ключ локали —
// английский текст).
const (
	linkRingText         = "%s: this is a circle, the traffic would never get out. Nothing was changed."
	linkRingFirstText    = "%s goes through %s"
	linkRingNextText     = "%s already goes through %s"
	linkRingLastText     = "%s, and %s"
	linkRingMemberText   = "%s as a member of %s"
	linkRingSelfText     = "itself"
	linkRingChainText    = "%s in chain %s"
	linkDetourChainText  = "%[1]s cannot go through %[2]s: %[2]s is a chain, and a server cannot go through a chain. It would connect directly, past the VPN. Nothing was changed."
	linkDetourLostText   = "%[1]s cannot go through %[2]s: %[2]s is switched off or not in the config. The server would connect directly, past the VPN. Nothing was changed."
	linkMainEmptiedText  = "This would leave %s without servers: every server in it would go through it. Keep at least one server in %s that does not use it as detour."
	linkPastVPNText      = "%[1]s cannot go through %[2]s: apart from it, %[2]s has no servers, so its servers would connect directly, past the VPN. Add other servers to %[2]s or choose another detour. Nothing was changed."
	linkNoWayText        = "%[1]s cannot go through %[2]s: apart from it, %[2]s has no servers, so its servers would not connect. Add other servers to %[2]s or choose another detour. Nothing was changed."
	linkChainRefusedText = "Chain %s would not get into the config. %s Nothing was changed."
)

// LinkRefusal — отказ в правке ссылки. Заполнено одно из полей.
type LinkRefusal struct {
	Ring    []build.RingStep
	Detour  *build.LostDetour
	Emptied string // основное Направление, в котором не осталось бы серверов
	Chain   *config.ChainDetourProblem
	Alone   *LoneContainer
}

// LoneContainer — папка или подписка From, пущенная через Направление To, в котором
// кроме неё серверов нет. Traffic — куда пошёл бы его трафик.
type LoneContainer struct{ From, To, Traffic string }

// Text — отказ словами: по-английски (Debug API) или на языке окна.
func (r *LinkRefusal) Text(localized bool) string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	quote := func(s string) string { return `"` + s + `"` }
	switch {
	case r.Detour != nil && r.Detour.Chain:
		return linkText(linkDetourChainText, quote(r.Detour.From), quote(r.Detour.To))
	case r.Detour != nil:
		return linkText(linkDetourLostText, quote(r.Detour.From), quote(r.Detour.To))
	case r.Emptied != "":
		return linkText(linkMainEmptiedText, r.Emptied, r.Emptied)
	case r.Alone != nil:
		if r.Alone.Traffic == config.DirectionTrafficDirect {
			return linkText(linkPastVPNText, quote(r.Alone.From), quote(r.Alone.To))
		}
		return linkText(linkNoWayText, quote(r.Alone.From), quote(r.Alone.To))
	case r.Chain != nil:
		why := r.Chain.Reason + "."
		if localized {
			why = r.Chain.Text()
		}
		return linkText(linkChainRefusedText, quote(r.Chain.Chain), why)
	}
	parts := make([]string, 0, len(r.Ring))
	for i, s := range r.Ring {
		who, to := quote(s.From), quote(s.To)
		if s.At != "" && s.At != s.From {
			who = linkText(linkRingMemberText, who, quote(s.At))
		}
		if s.To == s.From {
			to = linkText(linkRingSelfText)
		}
		if s.Chain != "" {
			to = linkText(linkRingChainText, to, quote(s.Chain))
		}
		if i == 0 {
			parts = append(parts, linkText(linkRingFirstText, who, to))
			continue
		}
		parts = append(parts, linkText(linkRingNextText, who, to))
	}
	last := len(parts) - 1
	steps := parts[last]
	if last > 0 {
		steps = linkText(linkRingLastText, strings.Join(parts[:last], ", "), parts[last])
	}
	return linkText(linkRingText, steps)
}

// LinkGuard помнит состояние до правки.
type LinkGuard struct {
	td          *template.TemplateData
	field       string
	st          *state.State
	before, all *build.LinkGraph
}

// WatchLinks запоминает st до правки; саму st правка потом может менять. field —
// поле запроса, к которому относится отказ (пусто — без поля); DetourField,
// HandshakeDetourField, MembersField и FoldField — правка ставит ссылку, а не только
// включает запись.
func WatchLinks(st *state.State, td *template.TemplateData, field string) *LinkGuard {
	g := &LinkGuard{td: td, field: field, st: linkSnapshot(st), before: build.NewLinkGraph(st, td, false)}
	if field == DetourField || field == HandshakeDetourField || field == MembersField || field == FoldField {
		// Ссылку на круг не принимаем и у выключенного сервера: включить его
		// потом было бы нельзя.
		g.all = build.NewLinkGraph(st, td, true)
	}
	return g
}

// linkSnapshot — копия того, что правка меняет на месте.
func linkSnapshot(st *state.State) *state.State {
	cp := *st
	cp.Sources = append([]state.Source(nil), st.Sources...)
	for i := range cp.Sources {
		cp.Sources[i].Nodes = append([]state.Node(nil), cp.Sources[i].Nodes...)
	}
	cp.Directions = append(cp.Directions[:0:0], st.Directions...)
	cp.Rules = append(cp.Rules[:0:0], st.Rules...)
	return &cp
}

// Check — отказ, если правка создала недопустимую ссылку. Та, что была до
// правки, ей не мешает.
func (g *LinkGuard) Check(st *state.State) error {
	r := g.Refusal(st)
	if r == nil {
		return nil
	}
	return fieldErr(g.field, "%s", r.Text(false))
}

// Refusal — Check без текста; nil — правка годится. Зовётся один раз.
func (g *LinkGuard) Refusal(st *state.State) *LinkRefusal {
	after := build.NewLinkGraph(st, g.td, false)
	mains := g.moreLeadTo(after) // до NewRing: он тратит графы
	folds := after.FoldRings(st.Sources)
	var on *build.LinkGraph
	if g.all != nil {
		on = build.NewLinkGraph(st, g.td, true)
		for _, r := range on.FoldRings(st.Sources) { // и у выключенной папки
			if !st.Sources[r.Source].Enabled {
				folds = append(folds, r)
			}
		}
		if ring := on.NewNamedRing(g.all); ring != nil {
			return &LinkRefusal{Ring: ring}
		}
	}
	if ring := after.NewRing(g.before); ring != nil {
		return &LinkRefusal{Ring: ring}
	}
	if ring := g.throughItself(st, folds); ring != nil {
		return &LinkRefusal{Ring: ring}
	}
	if g.all != nil {
		for _, now := range []*build.LinkGraph{after, on} { // on — и у выключенного сервера
			if l, lost := now.NewLostDetour(g.all); lost {
				return &LinkRefusal{Detour: &l}
			}
		}
	}
	if p, refused := after.NewChainProblem(g.before); refused {
		return &LinkRefusal{Chain: &p}
	}
	if tag := g.emptiedMain(st, mains); tag != "" {
		return &LinkRefusal{Emptied: tag}
	}
	if alone := g.throughEmpty(st); alone != nil {
		return &LinkRefusal{Alone: alone}
	}
	return nil
}

// throughEmpty — папка или подписка, которую правка пускает через Направление, где
// кроме неё серверов нет: её серверы пошли бы мимо VPN (решение владельца
// 26.12.2026). Та, что шла через него и до правки, отказа не даёт.
func (g *LinkGuard) throughEmpty(st *state.State) *LoneContainer {
	if g.td == nil {
		return nil
	}
	was := map[string]*state.Source{}
	for i := range g.st.Sources {
		was[g.st.Sources[i].ID] = &g.st.Sources[i]
	}
	for i := range st.Sources {
		s := &st.Sources[i]
		if s.Kind != state.SourceKindFolder && s.Kind != state.SourceKindSubscription {
			continue
		}
		to := rootDetour(s)
		if to == "" || (!s.Enabled && g.all == nil) { // выключенную судит правка её ссылки
			continue
		}
		if old := was[s.ID]; old != nil && rootDetour(old) == to && (old.Enabled || !s.Enabled) && (old.Replace != nil || s.Replace == nil) {
			continue
		}
		for k := range st.Directions {
			d := &st.Directions[k]
			if d.Disabled || (d.Tag != to && d.AutoTag() != to) {
				continue
			}
			if traffic := build.EmptyDirections(withSourceOn(st, i), g.td)[d.Tag]; traffic != "" {
				return &LoneContainer{From: containerName(s), To: d.Tag, Traffic: traffic}
			}
		}
	}
	return nil
}

// rootDetour — имя, через которое ходит вся папка или подписка; "" — не через
// корневое имя.
func rootDetour(s *state.Source) string {
	if s.Detour == nil || strings.TrimSpace(s.Detour.FolderID) != "" {
		return ""
	}
	return strings.TrimSpace(s.Detour.Tag)
}

// throughItself — папка или подписка, показанная одной группой, пущенная прямо через
// эту группу (или её автовыбор), когда серверов в группе не осталось бы: она выпала
// бы из конфига, а её серверы пошли бы напрямую, мимо VPN. Та, что была такой и до
// правки, отказа не даёт. Круг через Направление или другую группу — не отказ, а
// предупреждение (FoldWatch).
func (g *LinkGuard) throughItself(st *state.State, folds []build.FoldRing) []build.RingStep {
	var was []build.FoldRing
	known := false
	for _, f := range folds {
		now := &st.Sources[f.Source]
		rings := straightRings(now, f)
		if len(rings) == 0 || foldServers(st, g.td, f) > 0 {
			continue
		}
		if !known {
			was, known = foldRings(g.st, g.td), true
		}
		stale, rode := false, map[string]bool{}
		for _, old := range was {
			src := &g.st.Sources[old.Source]
			// Имя могло смениться той же правкой: место в паре — то же.
			if src.ID != now.ID || (!src.Enabled && now.Enabled) || strings.HasSuffix(old.Tag, "-auto") != strings.HasSuffix(f.Tag, "-auto") {
				continue
			}
			before := straightRings(src, old)
			for _, ring := range before {
				rode[ring[0].From] = true
			}
			stale = stale || (len(before) >= len(rings) && foldServers(g.st, g.td, old) == 0)
		}
		if stale {
			continue
		}
		// Виноват сервер, который правка и завела в круг; если его нет — сама группа.
		for _, ring := range rings {
			if !rode[ring[0].From] {
				return ring
			}
		}
		return rings[0]
	}
	return nil
}

// straightRings — круги свёртки f, в которых сервер идёт прямо через неё.
func straightRings(src *state.Source, f build.FoldRing) [][]build.RingStep {
	own := strings.TrimSpace(src.Replace.Tag)
	var out [][]build.RingStep
	for _, ring := range f.Rings {
		if ring[0].To == own || ring[0].To == own+"-auto" {
			out = append(out, ring)
		}
	}
	return out
}

// foldServers — сколько серверов останется в свёртке f; выключенная судится, как
// включённая.
func foldServers(st *state.State, td *template.TemplateData, f build.FoldRing) int {
	return build.FoldServerCount(withSourceOn(st, f.Source), td, f.Tag, strings.TrimSpace(st.Sources[f.Source].Replace.Tag)+"-auto")
}

// withSourceOn — st, в котором запись at включена; сам st не меняется.
func withSourceOn(st *state.State, at int) *state.State {
	if st.Sources[at].Enabled {
		return st
	}
	on := *st
	on.Sources = append([]state.Source(nil), st.Sources...)
	on.Sources[at].Enabled = true
	return &on
}

// foldRings — build.LinkGraph.FoldRings, и у выключенных папок и подписок.
func foldRings(st *state.State, td *template.TemplateData) []build.FoldRing {
	folded, off := false, false
	for i := range st.Sources {
		if st.Sources[i].Replace != nil {
			folded, off = true, off || !st.Sources[i].Enabled
		}
	}
	if !folded {
		return nil
	}
	rings := build.NewLinkGraph(st, td, false).FoldRings(st.Sources)
	if off {
		for _, r := range build.NewLinkGraph(st, td, true).FoldRings(st.Sources) {
			if !st.Sources[r.Source].Enabled {
				rings = append(rings, r)
			}
		}
	}
	return rings
}

// moreLeadTo — основные Направления (обязательные по шаблону), на которые после
// правки ведёт больше записей: прямо или через другое Направление, группу, сервер.
func (g *LinkGuard) moreLeadTo(after *build.LinkGraph) []string {
	var tags []string
	for tag := range g.td.RequiredOutboundTags() {
		if after.LeadingTo(tag) > g.before.LeadingTo(tag) {
			tags = append(tags, tag)
		}
	}
	sort.Strings(tags)
	return tags
}

// emptiedMain — то из mains, в котором из-за новой ссылки не осталось бы
// серверов: все они ходили бы через него самого, сборка вынула бы их из состава,
// и его трафик пошёл бы напрямую (решение владельца 13.12.2026). Уже пустое
// отказа не даёт.
func (g *LinkGuard) emptiedMain(st *state.State, mains []string) string {
	for _, tag := range mains {
		if n, ok := build.DirectionServerCount(st, g.td, tag); !ok || n > 0 {
			continue
		}
		if n, ok := build.DirectionServerCount(g.st, g.td, tag); ok && n > 0 {
			return tag
		}
	}
	return ""
}

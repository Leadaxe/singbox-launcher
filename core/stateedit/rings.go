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
	linkChainRefusedText = "Chain %s would not get into the config. %s Nothing was changed."
)

// LinkRefusal — отказ в правке ссылки. Заполнено одно из полей.
type LinkRefusal struct {
	Ring    []build.RingStep
	Detour  *build.LostDetour
	Emptied string // основное Направление, в котором не осталось бы серверов
	Chain   *config.ChainDetourProblem
}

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
// поле запроса, к которому относится отказ (пусто — без поля); DetourField —
// правка ставит ссылку, а не только включает запись.
func WatchLinks(st *state.State, td *template.TemplateData, field string) *LinkGuard {
	g := &LinkGuard{td: td, field: field, st: linkSnapshot(st), before: build.NewLinkGraph(st, td, false)}
	if field == DetourField {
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
	var on *build.LinkGraph
	if g.all != nil {
		on = build.NewLinkGraph(st, g.td, true)
		if ring := on.NewNamedRing(g.all); ring != nil {
			return &LinkRefusal{Ring: ring}
		}
	}
	after := build.NewLinkGraph(st, g.td, false)
	if ring := after.NewRing(g.before); ring != nil {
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
	if tag := g.emptiedMain(st); tag != "" {
		return &LinkRefusal{Emptied: tag}
	}
	return nil
}

// emptiedMain — основное Направление (обязательное по шаблону), в котором из-за
// новой ссылки на него не осталось бы серверов: все они ходили бы через него
// самого, сборка вынула бы их из состава, и его трафик пошёл бы напрямую
// (решение владельца 13.12.2026). Уже пустое отказа не даёт.
func (g *LinkGuard) emptiedMain(st *state.State) string {
	var tags []string
	for tag := range g.td.RequiredOutboundTags() {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	for _, tag := range tags {
		if linksTo(st, tag) <= linksTo(g.st, tag) {
			continue
		}
		if n, ok := build.DirectionServerCount(st, g.td, tag); !ok || n > 0 {
			continue
		}
		if n, ok := build.DirectionServerCount(g.st, g.td, tag); ok && n > 0 {
			return tag
		}
	}
	return ""
}

// linksTo — сколько включённых узлов ведёт на корневое имя tag: detour (общий
// папки — у каждого её сервера без личного), handshake_detour, позиция цепочки,
// член группы.
func linksTo(st *state.State, tag string) int {
	hit := func(l *state.NodeLink) bool {
		return l != nil && l.FolderID == "" && strings.TrimSpace(l.Tag) == tag
	}
	n := 0
	node := func(nd *state.Node, shared *state.NodeLink) {
		if !nd.Enabled {
			return
		}
		detour := nd.Detour
		if detour == nil && nd.Kind == state.SourceKindServer {
			detour = shared
		}
		found := hit(detour) || hit(nd.HandshakeDetour)
		for i := range nd.Hops {
			found = found || hit(&nd.Hops[i])
		}
		if nd.Group != nil {
			for i := range nd.Group.Members {
				found = found || hit(&nd.Group.Members[i])
			}
		}
		if found {
			n++
		}
	}
	for i := range st.Sources {
		s := &st.Sources[i]
		if !s.Enabled {
			continue
		}
		if s.Kind != state.SourceKindFolder && s.Kind != state.SourceKindSubscription {
			node(&s.Node, nil)
			continue
		}
		for j := range s.Nodes {
			node(&s.Nodes[j], s.Detour)
		}
	}
	return n
}

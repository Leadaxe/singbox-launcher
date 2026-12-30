package state

// offInSubscription — узел такого вида подписка приносит выключенным: он
// открывает компьютер чужой сети, и включает его человек (контракт 1.1.298).
func (n *Node) offInSubscription() bool {
	return n != nil && n.Kind == SourceKindServer && len(n.Body) > 0 &&
		migrationHooks.OffInSubscription != nil && migrationHooks.OffInSubscription(n.Body)
}

// serviceHops — служебные звенья, через которые дозванивается узел i, от
// первого до последнего. Звено лежит в том же контейнере.
func serviceHops(nodes []Node, byTag map[string]int, i int) []int {
	var hops []int
	for link := nodes[i].Detour; link != nil && len(hops) < len(nodes); {
		h, ok := byTag[link.Tag]
		if !ok || !nodes[h].Service {
			break
		}
		hops = append(hops, h)
		link = nodes[h].Detour
	}
	return hops
}

func nodeIndexByTag(nodes []Node) map[string]int {
	byTag := make(map[string]int, len(nodes))
	for i := range nodes {
		byTag[nodes[i].Tag] = i
	}
	return byTag
}

// arrivingOff — теги узлов, которые подписка приносит выключенными: сам узел
// такого вида либо такое звено на его пути (контракт 1.1.299). Служебное
// звено выключенным не бывает: без него владелец пошёл бы в обход, а в конфиг
// оно попадает только с включённым владельцем (idleServiceHops).
func arrivingOff(nodes []Node) map[string]bool {
	off, byTag := map[string]bool{}, nodeIndexByTag(nodes)
	for i := range nodes {
		if nodes[i].Service {
			continue
		}
		out := nodes[i].offInSubscription()
		for _, h := range serviceHops(nodes, byTag, i) {
			out = out || nodes[h].offInSubscription()
		}
		if out {
			off[nodes[i].Tag] = true
		}
	}
	return off
}

// SwitchOffArriving выключает такие узлы в свежем ответе подписки.
func SwitchOffArriving(nodes []Node) {
	off := arrivingOff(nodes)
	for i := range nodes {
		if off[nodes[i].Tag] {
			nodes[i].Enabled = false
		}
	}
}

// idleServiceHops — звенья вида off_in_subscription, все владельцы которых
// выключены: в конфиг они не идут.
func idleServiceHops(nodes []Node) map[int]bool {
	idle := map[int]bool{}
	for i := range nodes {
		if nodes[i].Service && nodes[i].offInSubscription() {
			idle[i] = true
		}
	}
	if len(idle) == 0 {
		return idle
	}
	byTag := nodeIndexByTag(nodes)
	for i := range nodes {
		if nodes[i].Service || !nodes[i].Enabled {
			continue
		}
		for _, h := range serviceHops(nodes, byTag, i) {
			delete(idle, h)
		}
	}
	return idle
}

// WarnOffByDefault — код узла, который подписка приносит выключенным и который
// человек не включил. Не хранится: вместе с выключателем он и появляется, и
// пропадает.
const WarnOffByDefault = "off_by_default"

// OffByDefault — теги таких узлов контейнера.
func (s *Source) OffByDefault() map[string]bool {
	if s == nil || s.Kind != SourceKindSubscription && s.Kind != SourceKindFolder {
		return nil
	}
	off := arrivingOff(s.Nodes)
	for i := range s.Nodes {
		if n := &s.Nodes[i]; off[n.Tag] && (n.Enabled || !fromSubscription(s.Kind, n)) {
			delete(off, n.Tag)
		}
	}
	return off
}

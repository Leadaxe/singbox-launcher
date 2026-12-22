package config

// Кольца и висячие ссылки detour между узлами до сборки селекторов.

import (
	"strings"

	"singbox-launcher/internal/debuglog"
)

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

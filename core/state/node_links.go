// File node_links.go — обход и правка ссылок NodeLink на узел.
package state

import "strings"

// LinkAction — что правка делает с одной ссылкой.
type LinkAction int

const (
	// LinkKeep — ссылка не задета.
	LinkKeep LinkAction = iota
	// LinkReplace — ссылка переписана на возвращённый адрес.
	LinkReplace
	// LinkDrop — ссылка гаснет: detour и умолчание снимаются, позиция и член
	// выходят из своих списков. handshake_detour остаётся висячей: снятая, она
	// молча вернула бы узлу его страну, а с висячей узел в конфиг не идёт. Среди
	// задетых мест она есть: удаление обязано назвать узел, который выпадет.
	LinkDrop
)

// LinkField — где у узла стоит ссылка.
type LinkField string

const (
	LinkFieldDetour          LinkField = "detour"
	LinkFieldHandshakeDetour LinkField = "handshake_detour"
	LinkFieldHops            LinkField = "hops"
	LinkFieldMembers         LinkField = "group.members"
	LinkFieldDefault         LinkField = "group.default"
)

// LinkPlace — место задетой ссылки. Node = -1 — сама запись sources[].
type LinkPlace struct {
	Source, Node int
	Field        LinkField
}

// Addresses — ведёт ли ссылка на адрес target.
//
// space — чьим адресом считается ссылка без folder_id (NODE_LINK.md §5.1):
// у detour и позиции это корень (№ 7), у члена группы внутри контейнера — сам
// контейнер (№ 8). Без этого различия переименование корневого узла уводило
// бы членство провайдерской группы в корень, а перепись узла папки не
// замечала бы члена, записанного без адреса.
func (l NodeLink) Addresses(space string, target NodeLink) bool {
	folderID := strings.TrimSpace(l.FolderID)
	if folderID == "" {
		folderID = space
	}
	return folderID == target.FolderID && l.Tag == target.Tag
}

// EditNodeLinks — ЕДИНЫЙ обход реестра ссылок на узел: detour, handshake_detour и
// позиции корневых записей и членов контейнеров, члены и умолчания групп в корне и
// в контейнерах (features/directions.md §9, NODE_LINK.md §4.1).
//
// edit получает ссылку и её пространство (см. Addresses) и решает её судьбу.
// Возвращает места задетых ссылок в порядке обхода, по записи на ссылку.
//
// Новый вид ссылки на узел — сначала сюда, потом в модель.
func EditNodeLinks(sources []Source, edit func(link NodeLink, space string) (NodeLink, LinkAction)) []LinkPlace {
	var places []LinkPlace
	node := func(n *Node, space string, i, j int) {
		hit := func(field LinkField, times int) {
			for ; times > 0; times-- {
				places = append(places, LinkPlace{Source: i, Node: j, Field: field})
			}
		}
		// detour адресует корень, если folder_id пуст (§5.1 № 7), позиция тоже.
		hit(LinkFieldDetour, editLinkPtr(&n.Detour, "", edit))
		hit(LinkFieldHandshakeDetour, editLinkPtr(&n.HandshakeDetour, "", keepDropped(edit)))
		hit(LinkFieldHops, editLinkList(&n.Hops, "", edit))
		if n.Group == nil {
			return
		}
		// Умолчание решается тем же edit, что члены: адрес у них один, поэтому
		// переписанный член уносит умолчание с собой, а погасший снимает его, и
		// группа не эмитится с default вне состава.
		hit(LinkFieldMembers, editLinkList(&n.Group.Members, space, edit))
		hit(LinkFieldDefault, editLinkPtr(&n.Group.Default, space, edit))
	}
	for i := range sources {
		s := &sources[i]
		// Верхняя запись: detour узла или общий detour контейнера, позиции
		// корневой цепочки, члены корневой группы — всё в корневом
		// пространстве.
		node(&s.Node, "", i, -1)
		space := strings.TrimSpace(s.ID)
		for j := range s.Nodes {
			node(&s.Nodes[j], space, i, j)
		}
	}
	return places
}

// keepDropped — та же правка, но погасшая ссылка остаётся как есть.
func keepDropped(edit func(NodeLink, string) (NodeLink, LinkAction)) func(NodeLink, string) (NodeLink, LinkAction) {
	return func(l NodeLink, space string) (NodeLink, LinkAction) {
		to, act := edit(l, space)
		if act == LinkDrop {
			return l, LinkReplace
		}
		return to, act
	}
}

// editLinkPtr — одиночная ссылка: новый экземпляр либо nil. По указателю не
// правится: его может делить поверхностная копия узла.
func editLinkPtr(link **NodeLink, space string, edit func(NodeLink, string) (NodeLink, LinkAction)) int {
	if *link == nil {
		return 0
	}
	next, act := edit(**link, space)
	switch act {
	case LinkReplace:
		*link = &next
	case LinkDrop:
		*link = nil
	default:
		return 0
	}
	return 1
}

// editLinkList — список ссылок (позиции цепочки, члены группы): переписанные
// остаются на месте, погасшие выходят из списка. Незадетый список остаётся тем
// же срезом; изменённый — новый, исходный массив не портится.
func editLinkList(links *[]NodeLink, space string, edit func(NodeLink, string) (NodeLink, LinkAction)) int {
	hits := 0
	out := (*links)[:0:0]
	for _, link := range *links {
		next, act := edit(link, space)
		switch act {
		case LinkReplace:
			// Вид члена группы (SPEC 201) переживает перепись адреса: правка
			// меняет, КУДА ведёт ссылка, а не что это за цель.
			next.Type = link.Type
			out = append(out, next)
		case LinkDrop:
		default:
			out = append(out, link)
			continue
		}
		hits++
	}
	if hits > 0 {
		*links = out
	}
	return hits
}

package stateedit

// Узлы: включить и выключить сервер, цепочку или авто-группу; список, чтение
// и удаление цепочек и авто-групп.

import (
	"fmt"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// UsedBy — кто ссылается на запись.
type UsedBy struct {
	// Kind — вид ссылки: link (detour, позиция цепочки, член группы), name
	// (цель правила, route.final, detour DNS-сервера, состав Направления);
	// у DNS-сервера — слово контракта (state.DNSServerHolders).
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

// findNode — корневой узел вида kind (folder пуст) либо узел папки или
// подписки. Для вида server внутри контейнера подходит узел любого вида, как у
// DeleteServer.
func findNode(st *state.State, kind state.SourceKind, tag, folder string) (*state.Node, *state.Source, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, nil, fieldErr("tag", "tag is required")
	}
	if strings.TrimSpace(folder) == "" {
		for i := range st.Sources {
			if st.Sources[i].Kind == kind && st.Sources[i].Tag == tag {
				return &st.Sources[i].Node, nil, nil
			}
		}
		if kind == state.SourceKindAuto {
			if err := foldGroupRefusal(st, tag); err != nil {
				return nil, nil, err
			}
		}
		return nil, nil, fmt.Errorf("%s %q in root: %w", kind, tag, ErrNotFound)
	}
	idx, err := findContainer(st, folder)
	if err != nil {
		return nil, nil, fmt.Errorf("folder or subscription %q: %w", folder, ErrNotFound)
	}
	src := &st.Sources[idx]
	for i := range src.Nodes {
		if n := &src.Nodes[i]; n.Tag == tag && (kind == state.SourceKindServer || n.Kind == kind) {
			return n, src, nil
		}
	}
	return nil, nil, fmt.Errorf("%s %q in %s %q: %w", kind, tag, src.Kind, folder, ErrNotFound)
}

// ServerPlace — индекс источника, в котором стоит сервер: он сам, его папка или
// подписка. Адрес — как у SetNodeEnabled.
func ServerPlace(st *state.State, tag, folder string) (int, error) {
	n, src, err := findNode(st, state.SourceKindServer, tag, folder)
	if err != nil {
		return -1, err
	}
	for i := range st.Sources {
		if s := &st.Sources[i]; s == src || &s.Node == n {
			return i, nil
		}
	}
	return -1, fmt.Errorf("server %q: %w", tag, ErrNotFound)
}

// SetNodeEnabled включает или выключает узел (findNode) и называет, кто на него
// ссылается: выключение ссылок не снимает.
func SetNodeEnabled(st *state.State, kind state.SourceKind, tag, folder string, enabled bool) (NodeDetail, bool, error) {
	n, src, err := findNode(st, kind, tag, folder)
	if err != nil {
		return NodeDetail{}, false, err
	}
	if enabled && n.IsUnsupported() {
		return NodeDetail{}, false, fieldErr("tag", "%q could not be parsed and cannot be switched on: %s", n.Tag, n.Reason)
	}
	// Повтор той же включённости не правка: SetNodeEnabled стёр бы причину, по
	// которой узел выключило приложение.
	changed := n.Enabled != enabled && n.SetNodeEnabled(enabled)
	return nodeDetail(st, n, src), changed, nil
}

// NodeDetail — узел списков цепочек и авто-групп.
type NodeDetail struct {
	ServerView
	// Hops — позиции цепочки, ближняя к этому компьютеру первой.
	Hops []state.NodeLink `json:"hops,omitempty"`
	// GroupType, Members — вид и состав авто-группы.
	GroupType string           `json:"group_type,omitempty"`
	Members   []state.NodeLink `json:"members,omitempty"`
	// Strategy — автовыбор группы; у selector его нет.
	Strategy *state.AutoStrategy `json:"strategy,omitempty"`
	// BrokenMembers — члены без цели (FillBrokenMembers).
	BrokenMembers []BrokenMember `json:"broken_members,omitempty"`
	// Replaces — группа стоит вместо серверов папки или подписки (FoldGroups).
	Replaces *Replaces `json:"replaces,omitempty"`
	UsedBy   []UsedBy  `json:"used_by"`
}

func nodeDetail(st *state.State, n *state.Node, src *state.Source) NodeDetail {
	v := NodeDetail{ServerView: serverView(n, src), Hops: n.Hops}
	if n.Group != nil {
		v.GroupType, v.Members = n.Group.GroupType, n.Group.Members
		v.Strategy = groupStrategyView(n.Group)
	}
	link := state.NodeLink{Tag: n.Tag}
	if src != nil {
		link.FolderID = strings.TrimSpace(src.ID)
		v.UsedBy = usedBy(st, link)
		// Целью по имени бывает сервер папки — своим финальным тегом; узел
		// подписки не бывает. Имя, занятое в корне, ведёт туда.
		if final, ok := state.NodeLinkFinalTag(src.TagPolicy, n.Tag); ok &&
			src.Kind == state.SourceKindFolder && n.Kind == state.SourceKindServer && !state.TakenRootTags(st)[final] {
			v.UsedBy = append(v.UsedBy, namedBy(st, final)...)
		}
		return v
	}
	v.UsedBy = usedBy(st, link, n.Tag)
	return v
}

// ListNodes — корневые узлы и члены папок вида kind в порядке состояния.
func ListNodes(st *state.State, kind state.SourceKind) []NodeDetail {
	out := []NodeDetail{}
	for i := range st.Sources {
		src := &st.Sources[i]
		if src.Kind == kind {
			out = append(out, nodeDetail(st, &src.Node, nil))
		}
		if src.Kind != state.SourceKindFolder {
			continue
		}
		for k := range src.Nodes {
			if src.Nodes[k].Kind == kind {
				out = append(out, nodeDetail(st, &src.Nodes[k], src))
			}
		}
	}
	return out
}

// GetNode — один узел и его запись, как она лежит в состоянии.
func GetNode(st *state.State, kind state.SourceKind, tag, folder string) (NodeDetail, state.Node, error) {
	n, src, err := findNode(st, kind, tag, folder)
	if err != nil {
		return NodeDetail{}, state.Node{}, err
	}
	return nodeDetail(st, n, src), *n, nil
}

// DeleteNodeResult — исход удаления цепочки или авто-группы.
type DeleteNodeResult struct {
	*DeleteServerResult
	Moved *Moved `json:"moved,omitempty"`
}

// Moved — ссылки, переведённые на замену.
type Moved struct {
	Target string   `json:"target"`
	Refs   []string `json:"refs"`
}

// DeleteNode удаляет цепочку или авто-группу. Правила, route.final и
// DNS-серверы, которые её называли, переходят на target (switchTargets).
func DeleteNode(st *state.State, td *template.TemplateData, kind state.SourceKind, tag, folder, target string) (*DeleteNodeResult, error) {
	tag = strings.TrimSpace(tag)
	if _, src, err := findNode(st, kind, tag, folder); err != nil {
		return nil, err
	} else if src != nil && src.Kind == state.SourceKindSubscription {
		return nil, fieldErr("folder", "%q is a subscription: its nodes are managed by the provider, switch this one off instead", folder)
	}
	var moved *Moved
	if strings.TrimSpace(folder) == "" {
		var err error
		if moved, err = switchTargets(st, td, map[string]bool{tag: true}, target); err != nil {
			return nil, err
		}
	}
	res, err := deleteNode(st, kind, tag, folder)
	if err != nil {
		return nil, err
	}
	return &DeleteNodeResult{DeleteServerResult: res, Moved: moved}, nil
}

// usedBy — ссылки на узел: NodeLink на link и имена names.
func usedBy(st *state.State, link state.NodeLink, names ...string) []UsedBy {
	out := []UsedBy{}
	places := state.EditNodeLinks(st.Sources, func(l state.NodeLink, space string) (state.NodeLink, state.LinkAction) {
		if l.Addresses(space, link) {
			return l, state.LinkReplace // той же ссылкой: нужны только места
		}
		return l, state.LinkKeep
	})
	for _, p := range nodeLinkPlaceNames(st, places) {
		out = append(out, UsedBy{Kind: "link", Name: p})
	}
	return append(out, namedBy(st, names...)...)
}

func namedBy(st *state.State, names ...string) []UsedBy {
	var out []UsedBy
	for _, name := range names {
		for _, holder := range nameRefs(st, name) {
			out = append(out, UsedBy{Kind: "name", Name: holder})
		}
	}
	return out
}

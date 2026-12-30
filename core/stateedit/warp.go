package stateedit

// Узлы быстрого старта WARP — в своей папке, как у вкладки Auto окна «Get WARP».

import (
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/core/warp"
)

// WarpFolderName — «WARP», затем «WARP 2»…: свободно и имя контейнера, и тег
// свёртки (он живёт в корневом пространстве тегов, его занятость знает taken).
func WarpFolderName(sources []state.Source, taken func(tag string) bool) string {
	used := map[string]bool{}
	for i := range sources {
		if n := strings.TrimSpace(sources[i].Name); n != "" {
			used[n] = true
		}
	}
	for i := 1; ; i++ {
		name := "WARP"
		if i > 1 {
			name += " " + strconv.Itoa(i)
		}
		if !used[name] && !taken(name) {
			return name
		}
	}
}

// NewWarpFolder — пустая папка быстрого старта, свёрнутая в группу автовыбора.
func NewWarpFolder(name string) state.Source {
	folder := state.NewFolderSource(name)
	folder.Replace = &state.FolderReplace{Mode: state.FolderReplaceAuto, Tag: name}
	return folder
}

// AddWarpServers кладёт узлы быстрого старта в папку folderID; пусто или такой папки
// уже нет — в новую. Узел, того, через кого идёт, в папке уже нет, не ложится: без
// него он вышел бы в стране человека. tags — имена по порядку nodes, "" — не лёг.
func AddWarpServers(st *state.State, td *template.TemplateData, folderID string, nodes []warp.QuickNode) (folder FolderView, added []AddedServer, tags []string, err error) {
	at := folderAt(st.Sources, folderID)
	if at < 0 {
		known := KnownRuleTargets(st, td)
		st.Sources = append(st.Sources, NewWarpFolder(WarpFolderName(st.Sources, func(tag string) bool { return known[tag] })))
		at = len(st.Sources) - 1
	}
	fit, uris := WarpNodesThatFit(&st.Sources[at], nodes)
	if len(uris) > 0 {
		res, err := AddServers(st, td, AddServersRequest{Input: strings.Join(uris, "\n"), Folder: st.Sources[at].ID})
		if err != nil {
			return FolderView{}, nil, nil, err
		}
		if len(res.Added) != len(uris) {
			return FolderView{}, nil, nil, fmt.Errorf("warp: %d of %d nodes were added", len(res.Added), len(uris))
		}
		added = res.Added
	}
	tags = ArrangeWarpFolder(&st.Sources[at], nodes, fit, func(tag string) bool { return KnownRuleTargets(st, td)[tag] })
	for i := range added {
		for k := range st.Sources[at].Nodes {
			if n := &st.Sources[at].Nodes[k]; n.Tag == added[i].Tag {
				added[i].Detour, added[i].HandshakeDetour = n.Detour, n.HandshakeDetour
			}
		}
	}
	return folderView(&st.Sources[at]), added, tags, nil
}

func folderAt(sources []state.Source, id string) int {
	for i := range sources {
		if id != "" && sources[i].ID == id && sources[i].Kind == state.SourceKindFolder {
			return i
		}
	}
	return -1
}

// WarpNodePlaced — лежит ли в папке folderID узел с таким именем.
func WarpNodePlaced(sources []state.Source, folderID, tag string) bool {
	at := folderAt(sources, folderID)
	return at >= 0 && nodeInFolder(&sources[at], tag) != nil
}

func nodeInFolder(folder *state.Source, tag string) *state.Node {
	for i := range folder.Nodes {
		if tag != "" && folder.Nodes[i].Tag == tag {
			return &folder.Nodes[i]
		}
	}
	return nil
}

// WarpNodesThatFit — какие из узлов ложатся в папку и их ссылки по порядку.
func WarpNodesThatFit(folder *state.Source, nodes []warp.QuickNode) (fit []bool, uris []string) {
	fit = make([]bool, len(nodes))
	coming := map[string]bool{}
	for _, n := range nodes {
		coming[n.Name] = true
	}
	for i, n := range nodes {
		fit[i] = true
		for _, to := range []string{n.Detour, n.Handshake} {
			if to != "" && !coming[to] && nodeInFolder(folder, to) == nil {
				fit[i] = false
			}
		}
		if fit[i] {
			uris = append(uris, n.URI)
		}
	}
	return fit, uris
}

// ArrangeWarpFolder доводит папку, в конец которой легли узлы fit: ставит им detour и
// handshake_detour и убирает из автовыбора те, что включают руками. Вид «Auto» берёт
// каждый сервер папки, поэтому с такими серверами папка становится ручным выбором
// (Manual), где первым, а значит по умолчанию, стоит группа «<папка> auto» с
// остальными. Вид, выбранный человеком, не меняется. taken — занято ли имя.
func ArrangeWarpFolder(folder *state.Source, nodes []warp.QuickNode, fit []bool, taken func(tag string) bool) (tags []string) {
	tags = make([]string, len(nodes))
	first := len(folder.Nodes)
	for _, ok := range fit {
		if ok {
			first--
		}
	}
	at, placed := first, map[string]string{}
	for i, ok := range fit {
		if ok {
			tags[i] = folder.Nodes[at].Tag
			placed[nodes[i].Name] = tags[i]
			at++
		}
	}
	link := func(to string) *state.NodeLink {
		if to == "" {
			return nil
		}
		if tag := placed[to]; tag != "" {
			to = tag
		}
		return &state.NodeLink{FolderID: folder.ID, Tag: to}
	}
	manual := map[string]bool{}
	for i, tag := range tags {
		if tag != "" {
			n := nodeInFolder(folder, tag)
			n.Detour, n.HandshakeDetour = link(nodes[i].Detour), link(nodes[i].Handshake)
			manual[tag] = !nodes[i].InAuto
		}
	}
	members := func(list []state.Node) (out []state.NodeLink) {
		for i := range list {
			if n := &list[i]; n.Kind == state.SourceKindServer && !manual[n.Tag] {
				out = append(out, state.NodeLink{Type: configtypes.LinkTypeNode, FolderID: folder.ID, Tag: n.Tag})
			}
		}
		return out
	}

	auto := folder.Name + " auto"
	if n := nodeInFolder(folder, auto); n != nil && n.Kind == state.SourceKindAuto && n.Group != nil {
		group := *n.Group
		group.Members = append(append([]state.NodeLink(nil), group.Members...), members(folder.Nodes[first:])...)
		n.Group = &group
		return tags
	}
	leave := false
	for _, m := range manual {
		leave = leave || m
	}
	in := members(folder.Nodes)
	if !leave || len(in) == 0 || folder.Replace == nil || folder.Replace.Mode != state.FolderReplaceAuto {
		return tags
	}
	tag := state.FreeName(auto, func(name string) bool { return taken(name) || nodeInFolder(folder, name) != nil })
	strategy := newAutoSelect("")
	if folder.Replace.Strategy != nil {
		strategy = *folder.Replace.Strategy
	}
	folder.Nodes = append([]state.Node{{
		Kind: state.SourceKindAuto, Tag: tag, Enabled: true,
		Group: &state.AutoGroup{GroupType: "urltest", Members: in, Strategy: strategy},
	}}, folder.Nodes...)
	folder.Replace = &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: folder.Replace.Tag}
	return tags
}

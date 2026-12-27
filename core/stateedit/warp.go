package stateedit

// Узлы быстрого старта WARP — в своей папке, как у вкладки Auto окна «Get WARP».

import (
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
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

// AddWarpServers кладёт узлы по ссылкам uris в папку folderID; пусто или такой
// папки уже нет — в новую. Легли не все — ошибка.
func AddWarpServers(st *state.State, td *template.TemplateData, folderID string, uris []string) (FolderView, []AddedServer, error) {
	at := -1
	for i := range st.Sources {
		if folderID != "" && st.Sources[i].ID == folderID && st.Sources[i].Kind == state.SourceKindFolder {
			at = i
		}
	}
	if at < 0 {
		known := KnownRuleTargets(st, td)
		st.Sources = append(st.Sources, NewWarpFolder(WarpFolderName(st.Sources, func(tag string) bool { return known[tag] })))
		at = len(st.Sources) - 1
	}
	res, err := AddServers(st, td, AddServersRequest{Input: strings.Join(uris, "\n"), Folder: st.Sources[at].ID})
	if err != nil {
		return FolderView{}, nil, err
	}
	if len(res.Added) != len(uris) {
		return FolderView{}, nil, fmt.Errorf("warp: %d of %d nodes were added", len(res.Added), len(uris))
	}
	return folderView(&st.Sources[at]), res.Added, nil
}

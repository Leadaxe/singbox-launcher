package stateedit

// Папка или подписка, показанная одной группой, как цель правила и DNS-сервера
// (SPEC 205 §14): какие имена уходят вместе с группой, куда переходят смотревшие
// на неё, и как она видна среди групп.

import (
	"fmt"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// FoldTagsGone — имена группы sources[at], которых не станет, если её свёртка
// станет after; nil — свёртку сняли или источник удалили. Переименование имени не
// теряет: ссылки идут за ним. Имя, которое носит в корне и кто-то ещё, не уходит.
func FoldTagsGone(sources []state.Source, dirs []configtypes.Direction, td *template.TemplateData, at int, after *state.FolderReplace) map[string]bool {
	gone := map[string]bool{}
	if at < 0 || at >= len(sources) {
		return gone
	}
	before := sources[at].Replace
	for _, tag := range FoldTags(&sources[at]) {
		gone[strings.TrimSpace(tag)] = true
	}
	for _, tag := range FoldTags(&state.Source{Replace: after}) {
		delete(gone, strings.TrimSpace(tag))
	}
	for old := range state.FoldRenames(before, after) {
		delete(gone, old)
	}
	if len(gone) == 0 {
		return gone
	}
	rest := append([]state.Source(nil), sources...)
	rest[at].Replace = nil
	for tag := range gone {
		if state.RootNameOwned(rest, dirs, tag) || containsName(td.SystemOutboundTags(), tag) {
			delete(gone, tag)
		}
	}
	return gone
}

// SwitchFoldTargets переводит правила, маршрут по умолчанию и DNS-серверы, которые
// смотрят на уходящую группу источника at, на target (switchTargets). Зовётся до
// правки. nil — переводить нечего.
func SwitchFoldTargets(st *state.State, td *template.TemplateData, at int, after *state.FolderReplace, target string) (*Moved, error) {
	gone := FoldTagsGone(st.Sources, st.Directions, td, at, after)
	if len(gone) == 0 && strings.TrimSpace(target) != "" {
		return nil, fieldErr("target", "target is only for taking a group away: nothing that a rule could lead to goes with this change. Nothing was changed")
	}
	return switchTargets(st, td, gone, target)
}

// FoldServers — сколько включённых серверов у папки или подписки.
func FoldServers(s *state.Source) int {
	n := 0
	for i := range s.Nodes {
		if s.Nodes[i].Enabled && !s.Nodes[i].IsUnsupported() {
			n++
		}
	}
	return n
}

// Replaces — чья это группа: папка или подписка, вместо серверов которой она стоит.
type Replaces struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
	// Mode — manual, auto или both.
	Mode string `json:"mode"`
	// Servers — сколько в ней включённых серверов.
	Servers int `json:"servers"`
}

// FoldGroups — группы папок и подписок в порядке состояния, той же строкой, что
// авто-группа.
func FoldGroups(st *state.State) []NodeDetail {
	var out []NodeDetail
	for i := range st.Sources {
		s := &st.Sources[i]
		if s.Replace == nil || strings.TrimSpace(s.Replace.Tag) == "" {
			continue
		}
		tag := strings.TrimSpace(s.Replace.Tag)
		mode := s.Replace.Mode
		if mode == "" {
			mode = state.FolderReplaceManual
		}
		v := NodeDetail{
			ServerView: ServerView{Tag: tag, Kind: string(state.SourceKindAuto), Enabled: s.Enabled},
			GroupType:  "selector",
			Replaces:   &Replaces{Kind: string(s.Kind), ID: s.ID, Name: s.DisplayName(), Mode: mode, Servers: FoldServers(s)},
			UsedBy:     usedBy(st, state.NodeLink{Tag: tag}, tag),
		}
		if mode == state.FolderReplaceAuto {
			v.GroupType = "urltest"
		}
		if mode != state.FolderReplaceManual {
			v.Strategy = autoView(s.Replace.Strategy)
		}
		out = append(out, v)
	}
	return out
}

// FoldGroup — группа папки или подписки с именем tag и её запись.
func FoldGroup(st *state.State, tag string) (NodeDetail, *state.FolderReplace, bool) {
	tag = strings.TrimSpace(tag)
	for _, v := range FoldGroups(st) {
		if v.Tag != tag {
			continue
		}
		for i := range st.Sources {
			if st.Sources[i].ID == v.Replaces.ID {
				return v, st.Sources[i].Replace, true
			}
		}
	}
	return NodeDetail{}, nil, false
}

// foldTargets — группы, которые выбираются целью: сборка их построит, и в источнике
// есть включённый сервер.
func foldTargets(st *state.State, td *template.TemplateData) []string {
	var out []string
	built := builtFolds(st, td)
	for i := range st.Sources {
		if tag, ok := built[i]; ok && FoldServers(&st.Sources[i]) > 0 {
			out = append(out, tag)
		}
	}
	return out
}

func containerPath(kind string) string {
	if kind == string(state.SourceKindSubscription) {
		return "/state/subscriptions?subscription="
	}
	return "/state/folders?folder="
}

// foldGroupRefusal — группу tag правит её папка или подписка, а не команды групп.
// nil — такой группы нет.
func foldGroupRefusal(st *state.State, tag string) error {
	v, _, ok := FoldGroup(st, tag)
	if !ok {
		return nil
	}
	return conflictErr("group %q stands in place of the servers of %s: change it or take it away with PATCH %s%s, field replace. Nothing was changed",
		v.Tag, quoted(state.SourceKind(v.Replaces.Kind), v.Replaces.Name), containerPath(v.Replaces.Kind), v.Replaces.ID)
}

// ReadyFoldNote — заметка к новой группе из одного источника целиком, который уже
// показан группой: готовая годится целью сама. Пусто — сказать нечего.
func ReadyFoldNote(st *state.State, members []state.NodeLink) string {
	if len(members) != 1 || members[0].Filter != "" ||
		members[0].Type != configtypes.LinkTypeFolder && members[0].Type != configtypes.LinkTypeSubscription {
		return ""
	}
	for _, v := range FoldGroups(st) {
		if v.Enabled && v.Replaces.ID == members[0].FolderID {
			return fmt.Sprintf("%s is already shown as one group %q with the same servers (mode %s): a rule or a DNS server can lead to it too",
				quoted(state.SourceKind(v.Replaces.Kind), v.Replaces.Name), v.Tag, v.Replaces.Mode)
		}
	}
	return ""
}

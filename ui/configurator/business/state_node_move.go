// File state_node_move.go — имя и место узла над файлом состояния, без окна:
// переименование, перенос, копия в другое место, «Move nodes to root» и «Fill
// from subscription…» для Debug API. Правит тот же код, что у окна (node_move.go,
// folder_fill_subscription.go); в пакет debugapi он приходит хуком, как и
// state_copy.go.
package business

import (
	"errors"
	"fmt"
	"strings"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
)

// stateTargets — цели правил и DNS-серверов состояния.
func stateTargets(st *corestate.State) targetNames {
	return func(decide rootRefDecide) (rules, dns []string) {
		rules, _, dns = corestate.EditTargetNames(st, false, decide)
		return rules, dns
	}
}

// followed — места, где ссылки пошли за узлом. Оставшиеся на прежнем имени окно
// называет в том же списке с пометкой на своём языке; у API для них отдельное
// поле (stateedit.LeftNames).
func followed(places []string) []string {
	lost := locale.Tf("%s (choose a new target)", "")
	out := []string{}
	for _, p := range places {
		if !strings.HasSuffix(p, lost) {
			out = append(out, p)
		}
	}
	return out
}

// RenameNodeInState даёт узлу tag источника at (папка или он сам) имя name, как
// Save его окна. Возвращает, где переписаны ссылки.
func RenameNodeInState(st *corestate.State, td *template.TemplateData, at int, tag, name string) ([]string, error) {
	m := namingModel(st, td)
	src, node, err := lookupNodeForMove(m, at, tag)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	switch {
	case src.Kind == corestate.SourceKindSubscription:
		return nil, &stateedit.FieldError{Field: "folder", Msg: fmt.Sprintf(
			"%q is a subscription: its nodes are named by the provider. Copy the server with POST /state/servers/copy and name the copy. Nothing was changed", SourceDisplayName(*src))}
	case name == "":
		return nil, &stateedit.FieldError{Field: "tag", Msg: "tag must be a non-empty string: the server needs a name. Nothing was changed"}
	case name == tag:
		return nil, nil
	}
	taken := func(owner, free string) error {
		msg := fmt.Sprintf("tag %q is already taken by %s: choose another one", name, owner)
		if free != "" {
			msg += fmt.Sprintf(", %q is free", free)
		}
		return &stateedit.FieldError{Field: "tag", Msg: msg + ". Nothing was changed"}
	}
	inFolder := src.Kind == corestate.SourceKindFolder
	final, _ := corestate.NodeLinkFinalTag(src.TagPolicy, name)
	if !inFolder {
		final = name
	}
	if err := stateedit.AutoNameRefusal(st.Directions, final, "tag"); err != nil {
		return nil, err
	}
	place := -1
	if inFolder {
		for j := range src.Nodes {
			if n := &src.Nodes[j]; n == node {
				place = j
			} else if n.Tag == name {
				return nil, taken(fmt.Sprintf("another node of folder %q", SourceDisplayName(*src)), "")
			}
		}
	}
	if node.Kind == corestate.SourceKindServer {
		names := NamesForServer(m, at, place)
		if holder, busy := names.Holder(name); busy {
			owner := "a Direction, a group, a chain or a service outbound"
			switch {
			case holder.InFolder:
				owner = fmt.Sprintf("a node of folder %q", holder.Folder)
			case holder.Server:
				owner = "another server"
			}
			return nil, taken(owner, names.Suggest(name))
		}
	}
	if !inFolder && RootNodeTagTaken(m, name, tag) {
		return nil, taken("a Direction, a node or a service outbound", "")
	}

	node.Tag = name
	if inFolder {
		DereferenceNodeOrigin(node) // «ручной чих»: заливка подписки его больше не ведёт
		FreezeTailscaleStateDirForNode(src, tag, src, node)
		affected := repointContainerNodeLinks(m, stateTargets(st), src.ID, tag, name)
		st.Sources = m.Sources
		return followed(affected), nil
	}
	FreezeTailscaleStateDirForNode(nil, tag, nil, node)
	st.Sources = m.Sources
	return corestate.RenameRootName(st, tag, name), nil
}

// MoveNodeInState переносит узел tag источника at в папку to (её id; пусто — в
// корень). Возвращает его имя на новом месте и где переписаны ссылки.
func MoveNodeInState(st *corestate.State, td *template.TemplateData, at int, tag, to string) (string, []string, error) {
	m := namingModel(st, td)
	src, _, err := lookupNodeForMove(m, at, tag)
	if err != nil {
		return "", nil, err
	}
	if src.Kind == corestate.SourceKindSubscription {
		return "", nil, &stateedit.FieldError{Field: "folder", Msg: fmt.Sprintf(
			"%q is a subscription: its nodes are managed by the provider and cannot be moved. Copy the server: POST /state/servers/copy with to. Nothing was changed", SourceDisplayName(*src))}
	}
	var name string
	var affected []string
	if to == "" {
		name, affected, err = moveNodeToRoot(m, stateTargets(st), at, tag)
	} else {
		// Ссылки корня, которые за узлом не идут, называет stateedit.LeftNames.
		refs := moveRefs{targets: stateTargets(st), left: func(nodeContainerRef) []string { return nil }}
		name, affected, err = moveNodeToFolder(m, refs, at, tag, to)
	}
	if err != nil {
		return "", nil, err
	}
	st.Sources = m.Sources
	return name, followed(affected), nil
}

// CopyNodeInState кладёт копию узла tag источника at в папку to (её id; пусто — в
// корень) — из подписки тоже. name пусто — прежнее имя, занятое — «X #2».
func CopyNodeInState(st *corestate.State, td *template.TemplateData, at int, tag, name, to string) (string, error) {
	m := namingModel(st, td)
	var copied string
	var err error
	if to == "" {
		copied, err = copyNodeToRoot(m, at, tag, name)
	} else {
		copied, err = copyNodeToFolder(m, at, tag, to, name)
	}
	if err != nil {
		return "", err
	}
	st.Sources = m.Sources
	return copied, nil
}

// ExtractFolderInState выносит узлы папки at в корень; сама она остаётся пустой.
// moved — пары «имя в папке → имя в корне».
func ExtractFolderInState(st *corestate.State, td *template.TemplateData, at int) (moved [][2]string, affected []string) {
	m := namingModel(st, td)
	moved, affected = extractFolderNodesToRoot(m, stateTargets(st), at)
	st.Sources = m.Sources
	return moved, followed(affected)
}

// FillFolderInState заливает узлы подписки subID в папку folderID.
func FillFolderInState(st *corestate.State, td *template.TemplateData, folderID, subID string) (changed bool, warnings []string, err error) {
	m := namingModel(st, td)
	if i, err := lookupSubscriptionIndex(m, subID); err == nil && strings.TrimSpace(m.Sources[i].URL) == "" {
		return false, nil, &stateedit.FieldError{Field: "subscription", Msg: fmt.Sprintf(
			"subscription %q has no address, its nodes cannot be told apart later. Set url with PATCH /state/subscriptions. Nothing was changed", SourceDisplayName(m.Sources[i]))}
	}
	res, err := FillFolderFromSubscription(m, folderID, subID)
	if errors.Is(err, ErrSubscriptionNotFetched) {
		return false, nil, &stateedit.FieldError{Field: "subscription", Msg: fmt.Sprintf(
			"subscription %q has no nodes yet: update it with POST /state/subscriptions/refresh, then fill the folder. Nothing was changed", res.SubName)}
	}
	if err != nil {
		return false, nil, err
	}
	st.Sources = m.Sources
	return res.Changed, res.Warnings, nil
}

// File unique_names.go — имена серверов, добавленных импортом, не повторяют
// уже занятых (BACKUP.md §9, решение владельца 19.12.2026).
package backup

import (
	"fmt"
	"strings"

	"singbox-launcher/core/state"
)

// uniqueImportedNames даёт серверам, которые файл добавил, свободные имена.
//
// Слияние сверяет тег только внутри своей папки или корня, а в конфиге имя
// одно на всех: сервер папки «DE» и корневой «DE» — тёзки, и по цели правила
// не понять, который выбран. Сравнивается финальный тег, суффикс «-2» ставится
// к сырому. Имя уступает добавленный сервер: то, что у приёмника было, не
// переименовывается. Среди добавленных первыми имена получают корневые, затем
// включённые серверы папок, затем выключенные, — каждые в порядке файла.
//
// Зовётся до переписи ссылок: карта адресов меняется вместе с именем, и
// ссылки файла и цели правил идут за сервером.
func uniqueImportedNames(s *state.State, merged *mergedInfo, rootNames map[string]bool) {
	landed := &merged.landed
	if len(landed.added) == 0 {
		return
	}
	added := make(map[nodeAddr]bool, len(landed.added))
	for _, at := range landed.added {
		added[at] = true
	}
	// Занято приёмником и всем, чему импорт имени не даёт.
	taken := map[string]bool{}
	for name := range rootNames {
		taken[finalName(nil, name)] = true
	}
	// Исходные имена добавленных: суффикс не должен попасть в чужое.
	original := map[string]bool{}
	for i := range s.Sources {
		src := &s.Sources[i]
		note := func(at nodeAddr, name string) {
			if name == "" {
				return
			}
			if added[at] {
				original[name] = true
			} else {
				taken[name] = true
			}
		}
		switch src.Kind {
		case state.SourceKindServer, state.SourceKindChain, state.SourceKindAuto:
			note(nodeAddr{src: i, node: -1}, finalName(nil, src.NodeTagOrLabel()))
		default:
			for j := range src.Nodes {
				if n := &src.Nodes[j]; !n.IsUnsupported() {
					policy := src.TagPolicy
					if n.Kind == state.SourceKindChain {
						policy = nil
					}
					note(nodeAddr{src: i, node: j}, finalName(policy, src.NodeEmitTag(n)))
				}
			}
		}
	}

	for rank := 0; rank < 3; rank++ {
		for _, at := range landed.added {
			src := &s.Sources[at.src]
			if at.node < 0 {
				if rank == 0 {
					name := freeName(nil, src.NodeTagOrLabel(), taken, original, nil)
					if old := src.NodeTagOrLabel(); name != old {
						src.Tag = name
						merged.readdress(state.NodeLink{Tag: old}, state.NodeLink{Tag: name})
					}
				}
				continue
			}
			n := &src.Nodes[at.node]
			if on := src.Enabled && n.Enabled; rank == 0 || on != (rank == 1) {
				continue
			}
			inFolder := map[string]bool{}
			for j := range src.Nodes {
				if j != at.node {
					inFolder[src.Nodes[j].Tag] = true
				}
			}
			if name := freeName(src.TagPolicy, n.Tag, taken, original, inFolder); name != n.Tag {
				old := state.NodeLink{FolderID: src.ID, Tag: n.Tag}
				n.Tag = name
				merged.readdress(old, state.NodeLink{FolderID: src.ID, Tag: name})
			}
		}
	}
}

// finalName — финальный тег; "" — политика с переменными, имя знает сборка.
func finalName(policy *state.TagPolicy, raw string) string {
	name, _ := state.NodeLinkFinalTag(policy, raw)
	return name
}

// freeName — сырой тег, чей финальный свободен; имя сразу занимается.
func freeName(policy *state.TagPolicy, raw string, taken, original, inFolder map[string]bool) string {
	final := finalName(policy, raw)
	if final == "" {
		return raw
	}
	if !taken[final] {
		taken[final] = true
		return raw
	}
	for k := 2; ; k++ {
		next := fmt.Sprintf("%s-%d", strings.TrimSpace(raw), k)
		final = finalName(policy, next)
		if !taken[final] && !original[final] && !inFolder[next] {
			taken[final] = true
			return next
		}
	}
}

// readdress — сервер сменил имя здесь: все записи карты, которые на него
// указывали, указывают на новое.
func (m *mergedInfo) readdress(old, now state.NodeLink) {
	l := &m.landed
	if old.FolderID == "" {
		for tag, here := range l.roots {
			if here == old.Tag {
				l.roots[tag] = now.Tag
			}
		}
		delete(l.renamedRoots, old.Tag)
		l.renamedRoots[now.Tag] = true
	} else {
		for key, here := range l.members {
			if here == old.Tag && m.folderIDs[key.folderID] == old.FolderID {
				l.members[key] = now.Tag
			}
		}
		delete(l.renamed, old)
		l.renamed[now] = true
	}
	for id, here := range l.legacyIDs {
		if here == old {
			l.legacyIDs[id] = now
		}
	}
	for _, byTag := range []map[string][]state.NodeLink{l.fileFinals, l.legacyTags} {
		for _, hits := range byTag {
			for i := range hits {
				if hits[i] == old {
					hits[i] = now
				}
			}
		}
	}
	for i := range l.folderServers {
		if l.folderServers[i].here == old {
			l.folderServers[i].here = now
		}
	}
}

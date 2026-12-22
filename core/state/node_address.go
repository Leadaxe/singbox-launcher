// File node_address.go — адресация узлов: поиск по ссылке и по финальному
// тегу. Одна на состояние, Конфигуратор, Debug API и страховку отказа ядра.
package state

import "strings"

// FindNodeByLink — узел по ссылке {FolderID, сырой тег} и запись sources[], в
// которой он лежит. Корневой узел (сервер, цепочка, авто-группа) адресуется
// именем, под которым его знает конфиг (NodeTagOrLabel). Узла нет — nil, nil.
func FindNodeByLink(sources []Source, link NodeLink) (*Source, *Node) {
	if link.Tag == "" {
		return nil, nil
	}
	folderID := strings.TrimSpace(link.FolderID)
	for i := range sources {
		src := &sources[i]
		if folderID == "" {
			switch src.Kind {
			case SourceKindServer, SourceKindChain, SourceKindAuto:
				if strings.TrimSpace(src.NodeTagOrLabel()) == strings.TrimSpace(link.Tag) {
					return src, &src.Node
				}
			}
			continue
		}
		if strings.TrimSpace(src.ID) != folderID {
			continue
		}
		for j := range src.Nodes {
			if src.Nodes[j].Tag == link.Tag {
				return src, &src.Nodes[j]
			}
		}
	}
	return nil, nil
}

// NodePos — место узла: индексы в sources[] и nodes[]; у корневого Node = -1.
type NodePos struct{ Source, Node int }

// FinalTagHolders — кто на сборке первым займёт финальный тег. Выключенный
// узел включённого контейнера имя занимает, выключенный источник — нет
// (NODE_LINK.md §3, uniq). Узлы контейнера с переменными в тег-политике не
// перечисляются: их тег знает только сборка.
func FinalTagHolders(sources []Source) map[string]NodePos {
	return finalTagHolders(sources, func(s *Source) bool { return s.Enabled })
}

func finalTagHolders(sources []Source, use func(*Source) bool) map[string]NodePos {
	out := map[string]NodePos{}
	claim := func(tag string, at NodePos) {
		if _, taken := out[tag]; tag != "" && !taken {
			out[tag] = at
		}
	}
	for i := range sources {
		s := &sources[i]
		if !use(s) {
			continue
		}
		switch s.Kind {
		case SourceKindServer, SourceKindAuto:
			tag, _ := NodeLinkFinalTag(nil, s.NodeTagOrLabel())
			claim(tag, NodePos{i, -1})
		case SourceKindFolder, SourceKindSubscription:
			for j := range s.Nodes {
				n := &s.Nodes[j]
				if n.IsUnsupported() || n.Kind == SourceKindChain {
					continue
				}
				tag, _ := NodeLinkFinalTag(s.TagPolicy, s.NodeEmitTag(n))
				claim(tag, NodePos{i, j})
			}
		}
	}
	return out
}

// FindNodeByFinalTag — узел, которому сборка отдаёт финальный тег, и его
// запись sources[]: так называет узел работающее ядро. Среди включённых
// источников тега нет — ищется и в выключенных: источник могли выключить уже
// после запуска ядра. Суффикс уникализации и переменные тег-политики знает
// только сборка — такой тег не находится (nil, nil).
func FindNodeByFinalTag(sources []Source, finalTag string) (*Source, *Node) {
	at, ok := FinalTagHolders(sources)[finalTag]
	if !ok {
		at, ok = finalTagHolders(sources, func(*Source) bool { return true })[finalTag]
	}
	if !ok {
		return nil, nil
	}
	src := &sources[at.Source]
	if at.Node < 0 {
		return src, &src.Node
	}
	return src, &src.Nodes[at.Node]
}

// SourceLabel — чей узел, для списка выключенных ядром серверов: подпись
// источника, у папки и подписки — их имя, у корневого узла — его тег.
func SourceLabel(src *Source) string {
	if src == nil {
		return ""
	}
	for _, v := range []string{src.Label, src.Name, src.Tag} {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

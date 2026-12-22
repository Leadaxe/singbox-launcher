// File node_address.go — адресация узлов: поиск по ссылке. Одна на
// состояние, Конфигуратор, Debug API и страховку отказа ядра.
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

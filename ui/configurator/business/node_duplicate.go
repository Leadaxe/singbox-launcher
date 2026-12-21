// File node_duplicate.go — «Duplicate» у сервера и префикс копии папки
// (паритет L×Box; решение владельца 21.12.2026: копия «в списке копируется»,
// «префикс явно делать #2 … #NN => #NN+1»).
package business

import (
	"fmt"
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// nextCopyLabel — единое правило имени копии (решение владельца 21.12.2026:
// «X или X #NN => X #NN+1»): «X» → «X #2», «X #4» → «X #5», пусто → «#2».
// Номер, для которого taken истинно, пропускается.
func nextCopyLabel(raw string, taken func(string) bool) string {
	base, n := corestate.NumberedNameBase(raw)
	for ; ; n++ {
		label := corestate.NumberedName(base, n)
		if taken == nil || !taken(label) {
			return label
		}
	}
}

// copyNodeName — имя копии сервера по nextCopyLabel: «X» → «X #2», занято —
// «X #3»…. Имя не занимается: это делает вызывающий
// (placeNodeIntoFolder / promoteNodeToRoot).
func copyNodeName(raw string, names *ServerNames) string {
	return nextCopyLabel(raw, func(n string) bool {
		_, taken := names.Holder(n)
		return taken
	})
}

// NextFolderCopyPrefix — префикс копии папки по nextCopyLabel: «X» → «X #2»,
// «X #4» → «X #5»; номер, занятый префиксом другой папки, пропускается.
// Пробелы в конце префикса (разделитель перед именем узла) остаются на месте.
// У папки без префикса — «#2 », чтобы метка не слиплась с именем узла.
func NextFolderCopyPrefix(m *wizardmodels.WizardModel, prefix string) string {
	core := strings.TrimRight(prefix, " ")
	tail := prefix[len(core):]
	if core == "" {
		tail = " "
	}
	taken := map[string]bool{}
	if m != nil {
		for i := range m.Sources {
			if tp := m.Sources[i].TagPolicy; tp != nil {
				taken[strings.TrimSpace(tp.Prefix)] = true
			}
		}
	}
	return nextCopyLabel(core, func(p string) bool { return taken[p] }) + tail
}

// NextFolderCopyName — имя копии папки по общему правилу: «X» → «X #2»,
// «X #4» → «X #5», номер, занятый именем другого источника, пропускается
// (решение владельца 21.12.2026: «тут copy а не логика #(n+1)»).
func NextFolderCopyName(m *wizardmodels.WizardModel, name string) string {
	taken := map[string]bool{}
	if m != nil {
		for i := range m.Sources {
			taken[strings.TrimSpace(m.Sources[i].Name)] = true
		}
	}
	return nextCopyLabel(strings.TrimSpace(name), func(n string) bool { return taken[n] })
}

// FolderTagPrefix — префикс тег-политики папки по ULID (пусто — нет политики
// или папки).
func FolderTagPrefix(m *wizardmodels.WizardModel, folderID string) string {
	if idx, err := lookupFolderIndex(m, folderID); err == nil {
		if tp := m.Sources[idx].TagPolicy; tp != nil {
			return tp.Prefix
		}
	}
	return ""
}

// DuplicateNode — копия узла (srcIndex, rawTag) сразу под оригиналом, в том же
// месте, ВЫКЛЮЧЕННАЯ, с именем «<имя> #2». Возвращает имя копии.
//
//   - узел папки — копия в той же папке, следующей строкой;
//   - корневой узел — корневой источник сразу за оригиналом;
//   - узел подписки — корневой сервер сразу за подпиской (состав подписки
//     принадлежит провайдеру), отвязанный от неё: это снимок узла, заливка
//     подписки его не трогает.
//
// Выключена — иначе копия сразу встала бы во все Направления и группы рядом
// с оригиналом (то же, что у DuplicateFolder). Каталог Tailscale новый: общий
// сделал бы два узла одной машиной. Ссылки на оригинал не меняются.
func DuplicateNode(m *wizardmodels.WizardModel, srcIndex int, rawTag string) (string, error) {
	return DuplicateNodeAt(m, srcIndex, 0, rawTag)
}

// DuplicateNodeAt — то же, что DuplicateNode, но узел контейнера адресован
// ещё и позицией pos в составе (с 1; 0 — неизвестна). Сырые теги в подписке
// повторяются (два «QX» у провайдера), и по одному тегу нашёлся бы первый —
// копия второго «QX» получила бы тело первого. Позиция принимается, только
// если под ней лежит узел с тем же сырым тегом: состав мог поехать, пока
// висело меню, — тогда поиск по тегу, как прежде.
func DuplicateNodeAt(m *wizardmodels.WizardModel, srcIndex, pos int, rawTag string) (string, error) {
	src, node, err := lookupNodeAt(m, srcIndex, pos, rawTag)
	if err != nil {
		return "", err
	}
	c := cloneCanonicalNodeForMove(*node)
	c.Enabled = false
	c.DisabledByRule = false
	reseedTailscaleStateDir(&c)

	if src.Kind == corestate.SourceKindFolder {
		names := autoNames(m, srcIndex, func(int, int) bool { return false })
		if c.Kind == corestate.SourceKindChain {
			names.policy = nil // цепочку политика папки не трогает
		}
		c.Tag = copyNodeName(rawTag, names.forNode(&c))
		at := len(src.Nodes)
		for i := range src.Nodes {
			if &src.Nodes[i] == node {
				at = i + 1
				break
			}
		}
		src.Nodes = append(src.Nodes, corestate.Node{})
		copy(src.Nodes[at+1:], src.Nodes[at:])
		src.Nodes[at] = c
		InvalidateNodePool(m)
		return c.Tag, nil
	}

	if src.Kind == corestate.SourceKindSubscription {
		DereferenceNodeOrigin(&c)
	}
	c.Tag = copyNodeName(rawTag, autoNamesForServer(m, -1, -1).forNode(&c))
	if c.Tag == "" {
		return "", fmt.Errorf("duplicate node: node has no tag")
	}
	insertSourceAfter(m, srcIndex, corestate.Source{Node: c, ID: corestate.MakeULID()})
	InvalidateNodePool(m)
	return c.Tag, nil
}

// lookupNodeAt — lookupNodeForMove с подсказкой позиции (см. DuplicateNodeAt).
func lookupNodeAt(m *wizardmodels.WizardModel, srcIndex, pos int, rawTag string) (*corestate.Source, *corestate.Node, error) {
	if m != nil && srcIndex >= 0 && srcIndex < len(m.Sources) && pos > 0 {
		s := &m.Sources[srcIndex]
		if (s.Kind == corestate.SourceKindFolder || s.Kind == corestate.SourceKindSubscription) &&
			pos <= len(s.Nodes) && s.Nodes[pos-1].Tag == rawTag {
			return s, &s.Nodes[pos-1], nil
		}
	}
	return lookupNodeForMove(m, srcIndex, rawTag)
}

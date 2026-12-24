// File node_duplicate.go — «Duplicate» у сервера и префикс копии папки
// (паритет L×Box; решение владельца 21.12.2026: копия «в списке копируется»,
// «префикс явно делать #2 … #NN => #NN+1»).
package business

import (
	"fmt"
	"strings"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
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

// nameForCopy — заданное имя копии, если оно свободно; не задано — copyNodeName.
func nameForCopy(raw, asked string, names *ServerNames) (string, error) {
	asked = strings.TrimSpace(asked)
	if asked == "" {
		return copyNodeName(raw, names), nil
	}
	if _, taken := names.Holder(asked); taken {
		return "", &stateedit.ConflictError{Msg: fmt.Sprintf("name %q is taken; free: %q", asked, names.Suggest(asked))}
	}
	return asked, nil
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
// с оригиналом (то же, что у DuplicateFolderWithPrefix). Каталог Tailscale новый: общий
// сделал бы два узла одной машиной. Ссылки на оригинал не меняются.
func DuplicateNode(m *wizardmodels.WizardModel, srcIndex int, rawTag string) (string, error) {
	return DuplicateNodeAs(m, srcIndex, rawTag, "")
}

// DuplicateNodeAs — DuplicateNode с заданным именем копии; пусто — «X #2».
// Занятое имя — stateedit.ConflictError, модель не тронута.
func DuplicateNodeAs(m *wizardmodels.WizardModel, srcIndex int, rawTag, name string) (string, error) {
	src, node, err := lookupNodeForMove(m, srcIndex, rawTag)
	if err != nil {
		return "", err
	}
	c := cloneNodeForMove(*node)
	c.Enabled = false
	c.DisabledByRule = false
	reseedTailscaleStateDir(&c)

	if src.Kind == corestate.SourceKindFolder {
		names := autoNames(m, srcIndex, func(int, int) bool { return false })
		if c.Kind == corestate.SourceKindChain {
			names.policy = nil // цепочку политика папки не трогает
		}
		if c.Tag, err = nameForCopy(rawTag, name, names.forNode(&c)); err != nil {
			return "", err
		}
		pos := len(src.Nodes)
		for i := range src.Nodes {
			if src.Nodes[i].Tag == rawTag {
				pos = i + 1
				break
			}
		}
		src.Nodes = append(src.Nodes, corestate.Node{})
		copy(src.Nodes[pos+1:], src.Nodes[pos:])
		src.Nodes[pos] = c
		InvalidateNodePool(m)
		return c.Tag, nil
	}

	if src.Kind == corestate.SourceKindSubscription {
		DereferenceNodeOrigin(&c)
	}
	if c.Tag, err = nameForCopy(rawTag, name, autoNamesForServer(m, -1, -1).forNode(&c)); err != nil {
		return "", err
	}
	if c.Tag == "" {
		return "", fmt.Errorf("duplicate node: node has no tag")
	}
	insertSourceAfter(m, srcIndex, corestate.Source{Node: c, ID: corestate.MakeULID()})
	InvalidateNodePool(m)
	return c.Tag, nil
}

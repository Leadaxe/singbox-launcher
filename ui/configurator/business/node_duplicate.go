// File node_duplicate.go — «Duplicate» у сервера и префикс копии папки
// (паритет L×Box; решение владельца 21.12.2026: копия «в списке копируется»,
// «префикс явно делать #2 … #NN => #NN+1»).
package business

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// copyNamePrefixRe — имя, уже несущее метку копии: «Copy X», «Copy2 X».
var copyNamePrefixRe = regexp.MustCompile(`^Copy\d* (.+)$`)

// copyNodeName — имя копии сервера: «Copy X», занято — «Copy2 X», «Copy3 X»….
// Копия копии нумеруется от исходного имени, без «Copy Copy X».
func copyNodeName(raw string, names *ServerNames) string {
	base := strings.TrimSpace(raw)
	if mm := copyNamePrefixRe.FindStringSubmatch(base); mm != nil {
		base = mm[1]
	}
	for k := 1; ; k++ {
		label := "Copy"
		if k > 1 {
			label = "Copy" + strconv.Itoa(k)
		}
		name := label + " " + base
		if _, taken := names.Holder(name); !taken {
			return name // занимает вызывающий (placeNodeIntoFolder / promoteNodeToRoot)
		}
	}
}

// folderPrefixNumRe — префикс, кончающийся меткой копии «#N».
var folderPrefixNumRe = regexp.MustCompile(`^(.*)#(\d+)$`)

// NextFolderCopyPrefix — префикс копии папки: «X» → «X#2», «X#4» → «X#5»;
// номер, занятый префиксом другой папки, пропускается. Пробелы в конце
// префикса (разделитель перед именем узла) остаются на месте. У папки без
// префикса — «#2 », чтобы метка не слиплась с именем узла.
func NextFolderCopyPrefix(m *wizardmodels.WizardModel, prefix string) string {
	core := strings.TrimRight(prefix, " ")
	tail := prefix[len(core):]
	if core == "" {
		tail = " "
	}
	base, n := core, 2
	if mm := folderPrefixNumRe.FindStringSubmatch(core); mm != nil {
		if v, err := strconv.Atoi(mm[2]); err == nil {
			base, n = mm[1], v+1
		}
	}
	taken := map[string]bool{}
	if m != nil {
		for i := range m.Sources {
			if tp := m.Sources[i].TagPolicy; tp != nil {
				taken[strings.TrimRight(tp.Prefix, " ")] = true
			}
		}
	}
	for ; taken[base+"#"+strconv.Itoa(n)]; n++ {
	}
	return base + "#" + strconv.Itoa(n) + tail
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
// месте, ВЫКЛЮЧЕННАЯ, с именем «Copy <имя>». Возвращает имя копии.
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
	src, node, err := lookupNodeForMove(m, srcIndex, rawTag)
	if err != nil {
		return "", err
	}
	c := cloneCanonicalNodeForMove(*node)
	c.Enabled = false
	c.DisabledByRule = false
	reseedTailscaleStateDir(&c)

	if src.Kind == corestate.SourceKindFolder {
		names := namesExcept(m, srcIndex, func(int, int) bool { return false })
		if c.Kind == corestate.SourceKindChain {
			names.policy = nil // цепочку политика папки не трогает
		}
		c.Tag = copyNodeName(rawTag, names)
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
	c.Tag = copyNodeName(rawTag, NamesForServer(m, -1, -1))
	if c.Tag == "" {
		return "", fmt.Errorf("duplicate node: node has no tag")
	}
	insertSourceAfter(m, srcIndex, corestate.Source{Node: c, ID: corestate.MakeULID()})
	InvalidateNodePool(m)
	return c.Tag, nil
}

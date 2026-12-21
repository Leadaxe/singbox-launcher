// File server_names.go — имя сервера одно на всех своих: корневых и в папках,
// выключенных тоже (NODE_LINK.md §3, решение владельца 19.12.2026).
package business

import (
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// NameHolder — кто уже носит имя.
type NameHolder struct {
	// Name — занятое имя, финальное: у папки с префиксом оно длиннее сырого.
	Name string
	// Folder — имя папки; InFolder отличает папку без имени от корня.
	Folder   string
	InFolder bool
	// Server — корневой сервер. Ни папки, ни сервера — Направление, цепочка,
	// группа, свёртка или служебное имя.
	Server bool
}

// ServerNames — занятые имена глазами одного сервера.
//
// Сравнивается финальный тег: одно имя в конфиге дают и «DE» в папке с
// префиксом «W-», и корневой «W-DE». Сырой тег сверяется ещё и внутри папки —
// он адрес узла в ссылках. Узлы подписок не считаются: их состав меняется сам.
type ServerNames struct {
	policy *corestate.TagPolicy
	final  map[string]NameHolder
	raw    map[string]NameHolder
}

// NamesForServer собирает имена для сервера в sources[source]: node — его место
// в папке, у корневого -1. Своё прежнее имя сервер не занимает. Новому серверу
// папки передают node = -1, новому корневому — source = -1.
func NamesForServer(m *wizardmodels.WizardModel, source, node int) *ServerNames {
	return namesExcept(m, source, func(i, j int) bool { return i == source && j == node })
}

// namesExcept — имена глазами узла, который ляжет в sources[at] (-1 — корень).
// skip — чьи места имён не занимают: j — узел папки, у корневой записи -1. Так
// переносимый узел не мешает сам себе на прежнем месте.
func namesExcept(m *wizardmodels.WizardModel, at int, skip func(i, j int) bool) *ServerNames {
	n := &ServerNames{final: map[string]NameHolder{}, raw: map[string]NameHolder{}}
	if m == nil {
		return n
	}
	claim := func(policy *corestate.TagPolicy, raw string, h NameHolder) {
		final, ok := corestate.NodeLinkFinalTag(policy, raw)
		if !ok {
			return
		}
		if _, taken := n.final[final]; !taken {
			h.Name = final
			n.final[final] = h
		}
	}
	for i := range m.Sources {
		s := &m.Sources[i]
		switch s.Kind {
		case corestate.SourceKindSubscription:
		case corestate.SourceKindFolder:
			if i == at {
				n.policy = s.TagPolicy
			}
			h := NameHolder{Folder: SourceDisplayName(*s), InFolder: true}
			for j := range s.Nodes {
				nd := &s.Nodes[j]
				if skip(i, j) {
					continue
				}
				if i == at && nd.Tag != "" {
					own := h
					own.Name = nd.Tag
					n.raw[nd.Tag] = own
				}
				if nd.IsUnsupported() {
					continue
				}
				policy := s.TagPolicy
				if nd.Kind == corestate.SourceKindChain {
					policy = nil // цепочку политика папки не трогает
				}
				claim(policy, s.NodeEmitTag(nd), h)
			}
		default:
			if !skip(i, -1) {
				claim(nil, s.NodeTagOrLabel(), NameHolder{Server: s.Kind == corestate.SourceKindServer})
			}
		}
	}
	// Остальной корень. Имена корневых узлов собраны выше по месту: реестр не
	// отличил бы сам сервер от его тёзки.
	nodes := map[string]bool{}
	for _, tag := range ModelRootNodeTags(m) {
		nodes[tag] = true
	}
	for _, o := range corestate.OwnServers(m.Sources) {
		nodes[o.Tag] = true
	}
	for tag, kind := range ModelTagOwners(m) {
		if kind != "node" {
			claim(nil, tag, NameHolder{})
		}
	}
	for tag := range KnownRuleTargetTags(m) {
		if !nodes[tag] {
			claim(nil, tag, NameHolder{})
		}
	}
	return n
}

// Holder — кто носит имя, которое дал бы сырой тег raw.
func (n *ServerNames) Holder(raw string) (NameHolder, bool) {
	raw = strings.TrimSpace(raw)
	if h, taken := n.raw[raw]; taken {
		return h, true
	}
	if final, ok := corestate.NodeLinkFinalTag(n.policy, raw); ok {
		h, taken := n.final[final]
		return h, taken
	}
	return NameHolder{}, false
}

// Suggest — raw или первое свободное «raw #2», «raw #3»… (решение владельца
// 21.12.2026: «X или X #NN => X #NN+1»).
func (n *ServerNames) Suggest(raw string) string {
	raw = strings.TrimSpace(raw)
	name := raw
	_, taken := n.Holder(raw)
	base, k := corestate.NumberedNameBase(raw)
	for ; taken; k++ {
		name = corestate.NumberedName(base, k)
		_, taken = n.Holder(name)
	}
	return name
}

// Free — то же, что Suggest, и имя сразу занимается: для пачки серверов.
func (n *ServerNames) Free(raw string) string {
	name := n.Suggest(raw)
	if name == "" {
		return ""
	}
	n.raw[name] = NameHolder{Name: name}
	if final, ok := corestate.NodeLinkFinalTag(n.policy, name); ok {
		n.final[final] = NameHolder{Name: final}
	}
	return name
}

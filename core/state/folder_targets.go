// File folder_targets.go — сервер папки как цель правила и detour
// DNS-сервера (SPEC 205 §13, контракт NODE_LINK.md §9.2).
//
// Цель хранится строкой — финальным тегом сервера без суффикса глобальной
// уникализации (NodeLinkFinalTag). Одно определение на список цели, перепись
// ссылок, импорт и сборку: разойдись они — список предлагал бы цель, правило
// на которую сборка снимает.
package state

import (
	"strings"

	"singbox-launcher/internal/textnorm"
)

// OwnServer — свой сервер: корневой или член папки. Узлы подписок, цепочки и
// группы сюда не входят.
type OwnServer struct {
	// Link — адрес; у корневого сервера FolderID пуст.
	Link NodeLink
	// Tag — финальный тег без суффикса уникализации.
	Tag string
	// On — сервер идёт в конфиг: включены и он, и его папка.
	On bool
	// Source, Node — индексы в sources[] и nodes[]; у корневого Node = -1.
	Source, Node int
}

// InFolder — сервер лежит в папке.
func (o OwnServer) InFolder() bool { return o.Node >= 0 }

// OwnServers — свои серверы в порядке sources[], выключенные тоже. Член
// папки, чья политика тегов несёт переменные, не перечисляется: его финальный
// тег знает только сборка.
func OwnServers(sources []Source) []OwnServer {
	var out []OwnServer
	for i := range sources {
		s := &sources[i]
		switch s.Kind {
		case SourceKindServer:
			raw := strings.TrimSpace(s.NodeTagOrLabel())
			if raw == "" {
				continue
			}
			out = append(out, OwnServer{Link: NodeLink{Tag: raw},
				Tag: textnorm.NormalizeProxyDisplay(raw), On: s.Enabled, Source: i, Node: -1})
		case SourceKindFolder:
			for j := range s.Nodes {
				n := &s.Nodes[j]
				if n.Kind != SourceKindServer {
					continue
				}
				tag, ok := NodeLinkFinalTag(s.TagPolicy, n.Tag)
				if !ok {
					continue
				}
				out = append(out, OwnServer{Link: NodeLink{FolderID: strings.TrimSpace(s.ID), Tag: n.Tag},
					Tag: tag, On: s.Enabled && n.Enabled, Source: i, Node: j})
			}
		}
	}
	return out
}

// HasNamesake — носит ли тег сервера own[i] ещё один свой сервер: тогда по
// тегу не понять, который из них имели в виду. Выключенный сервер папки не
// считается (так стоит копия папки), выключенный корневой — считается:
// правило могло остаться на нём.
func HasNamesake(own []OwnServer, i int) bool {
	for j := range own {
		if j != i && own[j].Tag == own[i].Tag && (own[j].On || !own[j].InFolder()) {
			return true
		}
	}
	return false
}

// FolderTargets — серверы папок, годные в цели: финальный тег → адрес. Только
// идущие в конфиг и без тёзки среди своих серверов. Достался ли им этот тег
// на сборке (его мог занять источник выше), здесь не видно: это сверяет
// вызывающий.
func FolderTargets(sources []Source) map[string]NodeLink {
	own := OwnServers(sources)
	count := make(map[string]int, len(own))
	for _, o := range own {
		if o.On || !o.InFolder() {
			count[o.Tag]++
		}
	}
	out := map[string]NodeLink{}
	for _, o := range own {
		if o.InFolder() && o.On && count[o.Tag] == 1 {
			out[o.Tag] = o.Link
		}
	}
	return out
}

// File node_sources.go — ОТКУДА узел, адресуемое ФИНАЛЬНЫМ тегом.
//
// # Зачем слой
//
// Близнец node_warnings.go и построен тем же приёмом по той же причине:
// вкладка Servers живёт на `api.ProxyInfo` из Clash API, а тот знает про узел
// ровно одно имя — тег, под которым узел уехал в конфиг. Принадлежность же
// узла источнику живёт в `state.json`, где узел адресуется СЫРЫМ тегом в
// рамках источника (идентичность, SPEC 112). Между ними стоит тег-машина:
// `norm(prefix + сырой + postfix)`.
//
// Индекс нужен фильтру списка (категория «Источник»): чипы перечисляют
// подписки и папки, реально представленные в текущем списке, и клик по чипу
// обязан оставить узлы именно этой подписки.
//
// Теги индекс не считает сам: их раздаёт core.TaggedNodes — той же раздачей
// имён, что у сборки, с номерами «#2» и `{$num}` в префиксе. Узел, которого там
// нет, фильтр по источнику НЕ отсекает (Lookup отдаёт ok=false: «источник
// неизвестен», а не «чужой источник»): узел с неизвестным происхождением,
// спрятанный выбором «Proton», выглядел бы пропавшим.
//
// Кэш — по (путь, mtime, размер) state.json: пересборка меняет файл, и индекс
// перечитывается сам, как у LoadConfigNodes и LoadNodeWarnings.
//
// go1.20-совместимо (Win7-джоба): без slices/maps/min/max/clear.
package business

import (
	"net/url"
	"os"
	"strings"
	"sync"

	"singbox-launcher/core"
	"singbox-launcher/core/state"
)

// NodeSource — источник узла, каким его называет UI.
type NodeSource struct {
	// ID — ULID источника; ключ выбора в фильтре. Устойчив к переименованию.
	ID string
	// Name — отображаемое имя: имя источника, иначе заголовок профиля от
	// провайдера, иначе хост ссылки, иначе тег узлового источника.
	Name string
	// Container — источник-КОНТЕЙНЕР (подписка или папка), то есть тот, что
	// объединяет несколько узлов.
	//
	// Узловой источник (server/chain/auto) — это один узел, и чип для него
	// повторял бы строку списка: «server-17 1» рядом с узлом «server-17»
	// ничего не отбирает, а место занимает наравне с подпиской на 200 узлов.
	// Поэтому чипы строятся только по контейнерам (решение владельца), а узлы
	// одиночных источников идут по общей формуле как «не член выбора».
	Container bool
}

// NodeSourceIndex — снимок принадлежности узлов источникам по финальному тегу.
type NodeSourceIndex struct {
	byTag map[string]NodeSource
}

// Lookup — источник узла с таким финальным тегом; ok=false, если неизвестен.
func (idx *NodeSourceIndex) Lookup(tag string) (NodeSource, bool) {
	if idx == nil || idx.byTag == nil {
		return NodeSource{}, false
	}
	src, ok := idx.byTag[strings.TrimSpace(tag)]
	return src, ok
}

// Len — сколько узлов состояния удалось приписать источнику.
func (idx *NodeSourceIndex) Len() int {
	if idx == nil {
		return 0
	}
	return len(idx.byTag)
}

type nodeSourceCacheEntry struct {
	modTime int64
	size    int64
	parsed  *NodeSourceIndex
}

var nodeSourceCache struct {
	mu     sync.RWMutex
	byPath map[string]nodeSourceCacheEntry
}

// LoadNodeSources читает state.json по пути path и строит индекс.
//
// При любой ошибке — пустой индекс, а не nil: вызывающий делает Lookup без
// проверок, и категория «Источник» просто остаётся без чипов.
func LoadNodeSources(path string) *NodeSourceIndex {
	path = strings.TrimSpace(path)
	if path == "" {
		return &NodeSourceIndex{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return &NodeSourceIndex{}
	}
	modTime, size := info.ModTime().UnixNano(), info.Size()

	nodeSourceCache.mu.RLock()
	if e, ok := nodeSourceCache.byPath[path]; ok &&
		e.parsed != nil && e.modTime == modTime && e.size == size {
		nodeSourceCache.mu.RUnlock()
		return e.parsed
	}
	nodeSourceCache.mu.RUnlock()

	parsed := buildNodeSourceIndex(path)

	nodeSourceCache.mu.Lock()
	if nodeSourceCache.byPath == nil {
		nodeSourceCache.byPath = make(map[string]nodeSourceCacheEntry, 2)
	}
	nodeSourceCache.byPath[path] = nodeSourceCacheEntry{
		modTime: modTime, size: size, parsed: parsed,
	}
	nodeSourceCache.mu.Unlock()
	return parsed
}

// buildNodeSourceIndex — один проход по источникам состояния.
func buildNodeSourceIndex(path string) *NodeSourceIndex {
	s, err := state.Load(path)
	if err != nil || s == nil {
		return &NodeSourceIndex{}
	}
	idx := &NodeSourceIndex{byTag: make(map[string]NodeSource, 16)}
	entries := map[*state.Source]NodeSource{}
	for _, t := range core.TaggedNodes(s) {
		src := t.Source
		entry, seen := entries[src]
		if !seen {
			entry = NodeSource{
				ID:   sourceIndexID(src),
				Name: sourceDisplayName(src),
				Container: src.Kind == state.SourceKindSubscription ||
					src.Kind == state.SourceKindFolder,
			}
			entries[src] = entry
		}
		if entry.ID != "" && entry.Name != "" {
			idx.byTag[t.Tag] = entry
		}
	}
	return idx
}

// sourceIndexID — ключ источника для фильтра.
//
// ULID, если он есть; иначе тег узлового источника — старые состояния его без
// ULID переживали, и остаться без чипа «сервер, добавленный руками» было бы
// хуже, чем ключ другой природы: ключ здесь живёт только в памяти окна.
func sourceIndexID(src *state.Source) string {
	if id := strings.TrimSpace(src.ID); id != "" {
		return id
	}
	return strings.TrimSpace(src.NodeTagOrLabel())
}

// sourceDisplayName — как источник зовут в чипе.
//
// Порядок повторяет остальной UI: каноническое имя → заголовок профиля от
// провайдера (у подписки, добавленной одной ссылкой, имя часто пусто) → хост
// ссылки → тег узлового источника.
func sourceDisplayName(src *state.Source) string {
	if name := strings.TrimSpace(src.Name); name != "" {
		return name
	}
	if src.Meta != nil {
		if title := strings.TrimSpace(src.Meta.ProfileTitle); title != "" {
			return title
		}
	}
	if raw := strings.TrimSpace(src.URL); raw != "" {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return strings.TrimSpace(src.NodeTagOrLabel())
}

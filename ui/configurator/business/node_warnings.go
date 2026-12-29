// File node_warnings.go — предупреждения узла, адресуемые ФИНАЛЬНЫМ тегом
// (SPEC 131 §6, волна W3).
//
// # Зачем слой
//
// Вкладка Servers, окно Core runtime и окно Info живут на `api.ProxyInfo` из
// Clash API, а тот знает про узел ровно одно имя — тег, под которым узел
// уехал в конфиг. Предупреждения же живут в `state.json`, у записи узла, и
// адресуются СЫРЫМ тегом в рамках источника (идентичность, SPEC 112).
// Между ними стоит тег-машина: `norm(prefix + сырой + postfix)`.
//
// Отсюда индекс: один проход по состоянию строит карту «финальный тег →
// предупреждения», и три поверхности спрашивают её тем именем, которое у них
// на руках. Теги раздаёт core.TaggedNodes — той же раздачей имён, что у сборки,
// с номерами «#2»; своего пересчёта здесь нет.
//
// Кэш — по (путь, mtime, размер) state.json, тот же приём, что у
// LoadConfigNodes: список серверов зовёт индекс на каждую строку, и разбор
// состояния на каждую перерисовку съел бы список из пятисот узлов.
//
// go1.20-совместимо (Win7-джоба): без slices/maps/min/max/clear.
package business

import (
	"os"
	"strings"
	"sync"

	"singbox-launcher/core"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// NodeWarningIndex — снимок предупреждений состояния по финальному тегу.
type NodeWarningIndex struct {
	byTag map[string][]state.NodeWarning
	// pinned — узлы с отпечатком сертификата; умеет ли его ядро цели target,
	// спрашивается при показе: ядро меняют, не трогая состояния.
	pinned map[string]bool
	target template.TargetSpec
}

// certPinCoreCode — отпечаток сертификата, которого ядро цели не проверяет
// (contract/registry/warnings.json). Живой код, в узле не хранится.
const certPinCoreCode = "cert_pin_core_unsupported"

// Lookup — предупреждения узла с таким финальным тегом; nil, если их нет.
//
// Отсутствие записи — не ошибка: Clash API отдаёт и служебные outbound'ы, и
// теги, которых в состоянии не было никогда (Направления, группы).
func (idx *NodeWarningIndex) Lookup(tag string) []state.NodeWarning {
	if idx == nil || idx.byTag == nil {
		return nil
	}
	tag = strings.TrimSpace(tag)
	warns := idx.byTag[tag]
	if idx.pinned[tag] {
		version := ""
		if build.CoreVersionForTarget != nil {
			version = build.CoreVersionForTarget(idx.target)
		}
		if !config.CoreChecksCertPin(version) {
			warns = append(append([]state.NodeWarning(nil), warns...), state.NodeWarning{Code: certPinCoreCode})
		}
	}
	return warns
}

// Len — сколько узлов состояния несут предупреждения.
func (idx *NodeWarningIndex) Len() int {
	if idx == nil {
		return 0
	}
	return len(idx.byTag)
}

type nodeWarnCacheEntry struct {
	modTime int64
	size    int64
	parsed  *NodeWarningIndex
}

var nodeWarnCache struct {
	mu     sync.RWMutex
	byPath map[string]nodeWarnCacheEntry
}

// LoadNodeWarnings читает state.json по пути path и строит индекс.
//
// При любой ошибке — пустой индекс, а не nil: вызывающий делает Lookup без
// проверок, и строка просто остаётся без пометки.
func LoadNodeWarnings(path string) *NodeWarningIndex {
	path = strings.TrimSpace(path)
	if path == "" {
		return &NodeWarningIndex{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return &NodeWarningIndex{}
	}
	modTime, size := info.ModTime().UnixNano(), info.Size()

	nodeWarnCache.mu.RLock()
	if e, ok := nodeWarnCache.byPath[path]; ok &&
		e.parsed != nil && e.modTime == modTime && e.size == size {
		nodeWarnCache.mu.RUnlock()
		return e.parsed
	}
	nodeWarnCache.mu.RUnlock()

	parsed := buildNodeWarningIndex(path)

	nodeWarnCache.mu.Lock()
	if nodeWarnCache.byPath == nil {
		nodeWarnCache.byPath = make(map[string]nodeWarnCacheEntry, 2)
	}
	nodeWarnCache.byPath[path] = nodeWarnCacheEntry{
		modTime: modTime, size: size, parsed: parsed,
	}
	nodeWarnCache.mu.Unlock()
	return parsed
}

// buildNodeWarningIndex — один проход по источникам состояния.
func buildNodeWarningIndex(path string) *NodeWarningIndex {
	s, err := state.Load(path)
	if err != nil || s == nil {
		return &NodeWarningIndex{}
	}
	idx := &NodeWarningIndex{
		byTag: make(map[string][]state.NodeWarning, 8), pinned: map[string]bool{},
		target: build.TargetSpecFromState(s),
	}
	for _, t := range core.TaggedNodes(s) {
		// Отбор по ПУСТОТЕ, а не по уровню (nodewarn.HasProblems), и это
		// намеренно: индекс — сырые данные для всех поверхностей сразу, а
		// решение «показывать или нет» принимает каждая сама. Вкладка
		// Servers ставит по этим же записям значок «(i)», и фильтр по
		// уровню здесь молча лишил бы её info-кодов.
		if len(t.Node.Warnings) > 0 {
			idx.byTag[t.Tag] = t.Node.Warnings
		}
		if config.HasCertPin(t.Node.Body) {
			idx.pinned[t.Tag] = true
		}
	}
	return idx
}

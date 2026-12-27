package build

import "encoding/json"

// nodeLabels — подписи узлов (строки `// имя` перед телом), снятые на время
// шагов под ядро цели: те разбирают тело как JSON и запись с подписью молча
// пропустили бы.
type nodeLabels struct {
	entry  map[string]json.RawMessage // тело без подписи → запись, какой она была
	prefix map[string]string          // тег → подпись: тело сменилось или ушло в endpoints
}

// detachLabels — копия кэша без подписей. Подписей нет — тот же кэш.
func detachLabels(cache *ParsedCache) (*ParsedCache, nodeLabels) {
	labels := nodeLabels{entry: map[string]json.RawMessage{}, prefix: map[string]string{}}
	if cache == nil {
		return nil, labels
	}
	strip := func(entries []json.RawMessage) []json.RawMessage {
		out := append([]json.RawMessage(nil), entries...)
		for i, raw := range out {
			prefix, body := splitEntryComment(string(raw))
			var node struct {
				Tag string `json:"tag"`
			}
			if prefix == "" || json.Unmarshal([]byte(body), &node) != nil {
				continue
			}
			labels.entry[body], labels.prefix[node.Tag] = raw, prefix
			out[i] = json.RawMessage(body)
		}
		return out
	}
	c := *cache
	c.Outbounds, c.Endpoints = strip(cache.Outbounds), strip(cache.Endpoints)
	if len(labels.entry) == 0 {
		return cache, labels
	}
	return &c, labels
}

// attach возвращает подписи; нетронутая запись — прежняя байт в байт.
func (l nodeLabels) attach(cache *ParsedCache) *ParsedCache {
	if cache == nil || len(l.entry) == 0 {
		return cache
	}
	put := func(entries []json.RawMessage) []json.RawMessage {
		out := append([]json.RawMessage(nil), entries...)
		for i, body := range out {
			if raw, ok := l.entry[string(body)]; ok {
				out[i] = raw
				continue
			}
			var node struct {
				Tag string `json:"tag"`
			}
			if json.Unmarshal(body, &node) == nil && l.prefix[node.Tag] != "" {
				out[i] = json.RawMessage(l.prefix[node.Tag] + string(body))
			}
		}
		return out
	}
	c := *cache
	c.Outbounds, c.Endpoints = put(cache.Outbounds), put(cache.Endpoints)
	return &c
}

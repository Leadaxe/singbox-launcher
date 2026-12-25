package nodeflow

import (
	"encoding/json"
)

// RaiseForCore доводит готовый конфиг, собранный под ядро старше или под
// неизвестную версию, до формы, которую требует ядро версии version: узлы —
// в новую форму, дефолты и загрузка наборов — как на сборке. true — что-то
// изменено. Узел, который новой формой не выразить, остаётся как был: на него
// могут ссылаться группы, и отказ ядра назовёт его сам; такие — в kept. notes —
// поля, без которых узел переведён.
func RaiseForCore(root map[string]json.RawMessage, version string) (changed bool, kept []SuccessorDrop, notes []SuccessorNote) {
	outbounds, endpoints := rawList(root["outbounds"]), rawList(root["endpoints"])
	left, moved, dropped, notes := PromoteNodes(root, outbounds, endpoints, version)
	if len(moved) > 0 {
		if len(dropped) > 0 {
			left = keepDropped(outbounds, left, moved)
		}
		endpoints = append(append([]json.RawMessage(nil), endpoints...), moved...)
		outbounds = left
		changed = setList(root, "outbounds", outbounds)
	}
	lean := OmitDefaults(endpoints, version)
	if len(moved) > 0 || len(lean) > 0 && &lean[0] != &endpoints[0] {
		endpoints = lean
		changed = setList(root, "endpoints", endpoints) || changed
	}
	if route, ok := AdaptRuleSetsForCore(root["route"], append(append([]json.RawMessage(nil), outbounds...), endpoints...), version); ok {
		root["route"] = route
		changed = true
	}
	return changed, dropped, notes
}

// keepDropped — исходящие в прежнем порядке без переведённых: оставшиеся и те,
// которые таблицей не выразить.
func keepDropped(outbounds, left, moved []json.RawMessage) []json.RawMessage {
	gone := map[string]bool{}
	for _, raw := range moved {
		if body, ok := decodeObject(raw); ok {
			tag, _ := body["tag"].(string)
			gone[tag] = true
		}
	}
	out := make([]json.RawMessage, 0, len(outbounds))
	for _, raw := range outbounds {
		if body, ok := decodeObject(raw); ok {
			if tag, _ := body["tag"].(string); gone[tag] {
				continue
			}
		}
		out = append(out, raw)
	}
	if len(out) < len(left) {
		return left
	}
	return out
}

func setList(root map[string]json.RawMessage, key string, list []json.RawMessage) bool {
	if list == nil {
		list = []json.RawMessage{}
	}
	enc, err := json.Marshal(list)
	if err != nil {
		return false
	}
	root[key] = enc
	return true
}

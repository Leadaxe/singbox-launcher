package nodeflow

import (
	"encoding/json"

	"singbox-launcher/core/config/registry"
)

// Блок ключей (`key_blocks` тела протокола, контракт 1.1.308): ядро не младше
// порога читает несколько ключей узла одним объектом (`handshake` у
// masque-client). В записи, бэкапе, графе и правилах реестра ключи всегда
// плоские: блок раскладывается на входе, а складывается последним шагом сборки.

// UnfoldKeyBlocks раскладывает блоки тела в плоские ключи; true — тело изменено.
//
// Действует блок: плоские ключи рядом с ним снимаются. Исключение — ссылка сборки
// (`managed`), которой в блоке нет: без неё узел работал бы не так, как записан.
// Незнакомого блоку ключа ядро не примет со всем конфигом, он не переносится.
func UnfoldKeyBlocks(body map[string]interface{}) bool {
	changed := false
	for _, b := range keyBlocksOf(body) {
		raw, present := body[b.Name]
		if !present {
			continue
		}
		changed = true
		delete(body, b.Name)
		inner, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		for name, flat := range b.Fields {
			v, set := inner[name]
			if set = set && v != nil && v != ""; set {
				body[flat] = v
			} else if f := b.fields[flat]; f == nil || !f.Managed {
				delete(body, flat)
			}
		}
	}
	return changed
}

// UnfoldedKeyBlocks — то же без правки body: блока нет — оно само, есть — копия.
func UnfoldedKeyBlocks(body map[string]interface{}) map[string]interface{} {
	for _, b := range keyBlocksOf(body) {
		if _, present := body[b.Name]; present {
			flat := make(map[string]interface{}, len(body))
			for k, v := range body {
				flat[k] = v
			}
			UnfoldKeyBlocks(flat)
			return flat
		}
	}
	return body
}

// UnfoldedKeyBlocksOf — то же для части тела узла типа typ. Плоские ключи, которых в
// блоке нет, остаются: в правке они значат «не трогать».
func UnfoldedKeyBlocksOf(typ string, patch map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(patch))
	for k, v := range patch {
		out[k] = v
	}
	for _, b := range keyBlocksOf(map[string]interface{}{"type": typ}) {
		raw, present := out[b.Name]
		if !present {
			continue
		}
		inner, ok := raw.(map[string]interface{})
		if !ok {
			continue // не объект: правка откажет сама
		}
		delete(out, b.Name)
		for name, v := range inner {
			if flat, known := b.Fields[name]; known {
				out[flat] = v
			} else {
				out[b.Name] = raw
			}
		}
	}
	return out
}

// UnfoldKeyBlocksRaw — то же для тела текстом; блока нет — те же байты.
func UnfoldKeyBlocksRaw(raw []byte) []byte {
	var probe struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &probe) != nil || len(keyBlocksOf(map[string]interface{}{"type": probe.Type})) == 0 {
		return raw
	}
	body, ok := decodeObject(raw)
	if !ok || !UnfoldKeyBlocks(body) {
		return raw
	}
	out, err := json.Marshal(body)
	if err != nil {
		return raw
	}
	return out
}

// FoldKeyBlocks складывает плоские ключи тела в блоки для ядра версии version;
// true — тело изменено. Значение «не задано» (`absent_values`) не пишется, пустой
// блок тоже. Ядру младше порога и неизвестной версии тело не меняется.
func FoldKeyBlocks(body map[string]interface{}, version string) bool {
	changed := false
	for _, b := range keyBlocksOf(body) {
		if !CoreReached(version)(b.MinCore) {
			continue
		}
		inner := map[string]interface{}{}
		for name, flat := range b.Fields {
			v, present := body[flat]
			if !present {
				continue
			}
			changed = true
			delete(body, flat)
			if f := b.fields[flat]; v != nil && v != "" && (f == nil || !isAbsentValue(f, v)) {
				inner[name] = v
			}
		}
		if len(inner) > 0 {
			body[b.Name] = inner
		}
	}
	return changed
}

// FoldKeyBlocksRaw — то же для списка записей конфига; менять нечего — тот же список.
func FoldKeyBlocksRaw(entries []json.RawMessage, version string) []json.RawMessage {
	return rewriteBlocks(entries, func(body map[string]interface{}) bool { return FoldKeyBlocks(body, version) })
}

// UnfoldKeyBlocksInRoot и foldKeyBlocksInRoot — то же для готового конфига.
func UnfoldKeyBlocksInRoot(root map[string]json.RawMessage) bool {
	return rewriteBlocksInRoot(root, UnfoldKeyBlocks)
}

func foldKeyBlocksInRoot(root map[string]json.RawMessage, version string) bool {
	return rewriteBlocksInRoot(root, func(body map[string]interface{}) bool { return FoldKeyBlocks(body, version) })
}

// WithFlatKeys исполняет шаги edit над готовым конфигом, в котором блоки ключей
// разложены, и складывает их обратно для ядра version. true — вид ключей стал
// другим: конфиг собран для ядра по ту сторону порога.
func WithFlatKeys(root map[string]json.RawMessage, version string, edit func()) bool {
	had := len(rawList(root["endpoints"])) > 0 || len(rawList(root["outbounds"])) > 0
	if !had {
		edit()
		return false
	}
	before := map[string]json.RawMessage{"endpoints": root["endpoints"], "outbounds": root["outbounds"]}
	unfolded := UnfoldKeyBlocksInRoot(root)
	flat := map[string]string{"endpoints": string(root["endpoints"]), "outbounds": string(root["outbounds"])}
	edit()
	untouched := map[string]bool{}
	for key, text := range flat {
		untouched[key] = text == string(root[key])
	}
	folded := foldKeyBlocksInRoot(root, version)
	if !unfolded && !folded {
		return false
	}
	changed := false
	for key, raw := range before {
		if untouched[key] && sameJSONText(raw, root[key]) {
			if raw != nil {
				root[key] = raw
			}
			continue
		}
		changed = true
	}
	return changed
}

func sameJSONText(a, b json.RawMessage) bool {
	var x, y interface{}
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && sameJSON(x, y)
}

func rewriteBlocksInRoot(root map[string]json.RawMessage, edit func(map[string]interface{}) bool) bool {
	changed := false
	for _, section := range []string{"endpoints", "outbounds"} {
		list := rawList(root[section])
		out := rewriteBlocks(list, edit)
		if len(list) > 0 && &out[0] != &list[0] {
			changed = setList(root, section, out) || changed
		}
	}
	return changed
}

func rewriteBlocks(entries []json.RawMessage, edit func(map[string]interface{}) bool) []json.RawMessage {
	var out []json.RawMessage
	for i, raw := range entries {
		var probe struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &probe) != nil || len(keyBlocksOf(map[string]interface{}{"type": probe.Type})) == 0 {
			continue
		}
		body, ok := decodeObject(raw)
		if !ok || !edit(body) {
			continue
		}
		enc, err := json.Marshal(body)
		if err != nil {
			continue
		}
		if out == nil {
			out = append([]json.RawMessage(nil), entries...)
		}
		out[i] = enc
	}
	if out == nil {
		return entries
	}
	return out
}

type keyBlock struct {
	registry.KeyBlock
	fields map[string]*registry.Field
}

// keyBlocksOf — блоки ключей у типа тела body.
func keyBlocksOf(body map[string]interface{}) []keyBlock {
	typ, _ := body["type"].(string)
	reg, err := registry.Get()
	if err != nil || typ == "" {
		return nil
	}
	scheme, ok := reg.NodeSchemeForSingboxType(typ)
	if !ok {
		return nil
	}
	schema, ok := reg.Body(scheme)
	if !ok || len(schema.KeyBlocks) == 0 {
		return nil
	}
	out := make([]keyBlock, 0, len(schema.KeyBlocks))
	for _, b := range schema.KeyBlocks {
		out = append(out, keyBlock{b, schema.Fields})
	}
	return out
}

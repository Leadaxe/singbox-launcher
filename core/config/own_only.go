package config

import (
	"bytes"
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/jsonfmt"
)

// stripOwnOnly — тело узла подписки без полей с own_only реестра, его исходный
// текст без них же и коды о снятом с тела; порядок остальных ключей прежний.
func stripOwnOnly(body json.RawMessage, originRaw string) (json.RawMessage, string, []state.NodeWarning) {
	names, codes := ownOnlyFields(body)
	if len(names) == 0 {
		return body, originRaw, nil
	}
	clean, dropped := dropOwnOnlyKeys(body, names)
	var warns []state.NodeWarning
	for _, name := range dropped {
		warns = append(warns, state.NodeWarning{Code: codes[name], Path: name, Params: map[string]string{"path": name}})
	}
	if raw, changed := dropOwnOnlyFromText(originRaw); changed {
		originRaw = raw
	}
	return clean, originRaw, warns
}

// offInSubscription — новый узел подписки с таким телом приходит выключенным
// (off_in_subscription реестра, контракт 1.1.298).
func offInSubscription(body json.RawMessage) bool {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(body, &head) != nil {
		return false
	}
	reg := registry.MustGet()
	scheme, ok := reg.NodeSchemeForSingboxType(strings.TrimSpace(head.Type))
	if !ok {
		return false
	}
	rules, ok := reg.Body(scheme)
	return ok && rules.OffInSubscription
}

// ownOnlyFields — поля с own_only у схемы узла obj в порядке реестра и их коды.
func ownOnlyFields(obj []byte) (names []string, codes map[string]string) {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(obj, &head) != nil {
		return nil, nil
	}
	reg := registry.MustGet()
	scheme, ok := reg.NodeSchemeForSingboxType(strings.TrimSpace(head.Type))
	if !ok {
		return nil, nil
	}
	rules, ok := reg.Body(scheme)
	if !ok {
		return nil, nil
	}
	codes = map[string]string{}
	for _, name := range rules.Order {
		if f := rules.Fields[name]; f != nil && f.OwnOnly != nil {
			names = append(names, name)
			codes[name] = f.OwnOnly.Code
		}
	}
	return names, codes
}

// dropOwnOnlyKeys снимает ключи names с объекта. Имя сравнивается без учёта
// регистра: так его читает ядро.
func dropOwnOnlyKeys(body []byte, names []string) (json.RawMessage, []string) {
	obj, err := decodeOrderedJSONObject(body)
	if err != nil {
		return body, nil
	}
	var dropped []string
	for _, name := range names {
		for _, key := range append([]string(nil), obj.keys...) {
			if strings.EqualFold(key, name) {
				obj.delete(key)
				dropped = append(dropped, name)
			}
		}
	}
	if len(dropped) == 0 {
		return body, nil
	}
	return obj.encode(), dropped
}

// dropOwnOnlyFromText — то же для исходного текста узла: объект узла, массив
// узлов или документ с outbounds и endpoints. Не JSON — текст прежний.
func dropOwnOnlyFromText(text string) (string, bool) {
	raw := bytes.TrimSpace([]byte(text))
	if !json.Valid(raw) {
		raw = bytes.TrimSpace([]byte(jsonfmt.StripComments(text)))
	}
	if len(raw) == 0 || !json.Valid(raw) {
		return text, false
	}
	clean, changed := dropOwnOnlyFromValue(raw)
	if !changed {
		return text, false
	}
	return string(clean), true
}

func dropOwnOnlyFromValue(raw json.RawMessage) (json.RawMessage, bool) {
	raw = bytes.TrimSpace(raw)
	switch {
	case len(raw) > 0 && raw[0] == '[':
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return raw, false
		}
		changed := false
		for i := range items {
			clean, did := dropOwnOnlyFromValue(items[i])
			items[i], changed = clean, changed || did
		}
		if !changed {
			return raw, false
		}
		out, err := json.Marshal(items)
		if err != nil {
			return raw, false
		}
		return out, true
	case len(raw) > 0 && raw[0] == '{':
		changed := false
		if names, _ := ownOnlyFields(raw); len(names) > 0 {
			clean, dropped := dropOwnOnlyKeys(raw, names)
			raw, changed = clean, len(dropped) > 0
		}
		obj, err := decodeOrderedJSONObject(raw)
		if err != nil {
			return raw, changed
		}
		nested := false
		for _, key := range obj.keys {
			if !strings.EqualFold(key, "endpoints") && !strings.EqualFold(key, "outbounds") {
				continue
			}
			if clean, did := dropOwnOnlyFromValue(obj.values[key]); did {
				obj.values[key], nested = clean, true
			}
		}
		if nested {
			return obj.encode(), true
		}
		return raw, changed
	}
	return raw, false
}

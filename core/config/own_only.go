package config

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/state"
)

// stripOwnOnly — тело узла подписки без полей с own_only реестра и коды о
// снятом; порядок остальных ключей прежний. Имя ключа сравнивается без учёта
// регистра: так его читает ядро.
func stripOwnOnly(body json.RawMessage) (json.RawMessage, []state.NodeWarning) {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(body, &head) != nil {
		return body, nil
	}
	reg := registry.MustGet()
	scheme, ok := reg.NodeSchemeForSingboxType(strings.TrimSpace(head.Type))
	if !ok {
		return body, nil
	}
	rules, ok := reg.Body(scheme)
	if !ok {
		return body, nil
	}
	var obj *orderedJSONObject
	var warns []state.NodeWarning
	for _, name := range rules.Order {
		f := rules.Fields[name]
		if f == nil || f.OwnOnly == nil {
			continue
		}
		if obj == nil {
			var err error
			if obj, err = decodeOrderedJSONObject(body); err != nil {
				return body, nil
			}
		}
		for _, key := range append([]string(nil), obj.keys...) {
			if strings.EqualFold(key, name) {
				obj.delete(key)
				warns = append(warns, state.NodeWarning{Code: f.OwnOnly.Code, Path: name, Params: map[string]string{"path": name}})
			}
		}
	}
	if len(warns) == 0 {
		return body, nil
	}
	return obj.encode(), warns
}

package nodeflow

import (
	"encoding/json"
	"sort"
	"strings"

	"singbox-launcher/core/config/registry"
)

// Дефолт, который ядру писать не нужно (`default_when.omit` реестра, контракт
// 1.1.268): поле хранится в записи узла, а в конфиг ядра не младше порога не
// идёт, если равно дефолту и элемент списка в узле один. Готовый конфиг, который
// уходит ядру младше порога или неизвестной версии, получает поле обратно:
// без него такое ядро отвергает конфиг целиком.

type omittedField struct {
	list, field string
	value       []interface{}
	minCore     string
}

// omittedFields — поля элементов списков с `default_when.omit`, по типу узла.
func omittedFields() map[string][]omittedField {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	out := map[string][]omittedField{}
	for _, scheme := range reg.Schemes() {
		schema, ok := reg.Body(scheme)
		if !ok {
			continue
		}
		t := reg.SingboxType(scheme)
		if out[t] != nil {
			continue // тип общий у нескольких схем
		}
		for list, f := range schema.Fields {
			if f == nil || f.Items == nil {
				continue
			}
			for name, sub := range f.Items.Fields {
				if sub == nil || sub.DefaultWhen == nil || sub.DefaultWhen.Omit == nil {
					continue
				}
				if value, ok := sub.DefaultWhen.Value.([]interface{}); ok {
					out[t] = append(out[t], omittedField{list, name, value, sub.DefaultWhen.Omit.MinCore})
				}
			}
		}
	}
	return out
}

// OmitDefaults снимает такие поля с тел узлов под ядро версии version. Версия
// младше порога или неизвестна — список прежний. Входные тела не меняются.
func OmitDefaults(entries []json.RawMessage, version string) []json.RawMessage {
	version = strings.TrimSpace(version)
	if version == "" {
		return entries
	}
	return rewriteOmitted(entries, func(f omittedField, item map[string]interface{}) bool {
		if !CoreAtLeast(version, f.minCore) || !sameSet(item[f.field], f.value) {
			return false
		}
		delete(item, f.field)
		return true
	})
}

// RestoreDefaults возвращает снятые поля узлам готового конфига, если ядро
// версии version без них не загрузится; true — что-то возвращено.
func RestoreDefaults(root map[string]json.RawMessage, version string) bool {
	version = strings.TrimSpace(version)
	changed := false
	for _, section := range []string{"endpoints", "outbounds"} {
		var entries []json.RawMessage
		if len(root[section]) == 0 || json.Unmarshal(root[section], &entries) != nil {
			continue
		}
		touched := false
		out := rewriteOmitted(entries, func(f omittedField, item map[string]interface{}) bool {
			if version != "" && CoreAtLeast(version, f.minCore) {
				return false
			}
			if !restoreField(f, item) {
				return false
			}
			touched = true
			return true
		})
		if !touched {
			continue
		}
		if enc, err := json.Marshal(out); err == nil {
			root[section] = enc
			changed = true
		}
	}
	return changed
}

// RestoreNodeDefaults — то же для одного тела; снятых полей нет — тело то же.
func RestoreNodeDefaults(body map[string]interface{}) map[string]interface{} {
	t, _ := body["type"].(string)
	fields := omittedFields()[t]
	if len(fields) == 0 {
		return body
	}
	out, _ := copyTree(body).(map[string]interface{})
	changed := false
	for _, f := range fields {
		if item := singleItem(out, f.list); item != nil && restoreField(f, item) {
			changed = true
		}
	}
	if !changed {
		return body
	}
	return out
}

func restoreField(f omittedField, item map[string]interface{}) bool {
	if _, has := item[f.field]; has {
		return false
	}
	item[f.field] = copyTree(f.value)
	return true
}

func rewriteOmitted(entries []json.RawMessage, edit func(omittedField, map[string]interface{}) bool) []json.RawMessage {
	byType := omittedFields()
	if len(byType) == 0 {
		return entries
	}
	out := entries
	for i, raw := range entries {
		var probe struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &probe) != nil || len(byType[probe.Type]) == 0 {
			continue
		}
		body, ok := decodeObject(raw)
		if !ok {
			continue
		}
		changed := false
		for _, f := range byType[probe.Type] {
			if item := singleItem(body, f.list); item != nil && edit(f, item) {
				changed = true
			}
		}
		if !changed {
			continue
		}
		enc, err := json.Marshal(body)
		if err != nil {
			continue
		}
		if &out[0] == &entries[0] {
			out = append([]json.RawMessage(nil), entries...)
		}
		out[i] = enc
	}
	return out
}

// singleItem — единственный элемент списка узла; элементов больше или нет — nil.
func singleItem(body map[string]interface{}, list string) map[string]interface{} {
	items, _ := body[list].([]interface{})
	if len(items) != 1 {
		return nil
	}
	item, _ := items[0].(map[string]interface{})
	return item
}

// sameSet — список строк v равен want без учёта порядка.
func sameSet(v interface{}, want []interface{}) bool {
	list, ok := v.([]interface{})
	if !ok || len(list) != len(want) {
		return false
	}
	keys := func(in []interface{}) []string {
		out := make([]string, 0, len(in))
		for _, x := range in {
			s, _ := x.(string)
			out = append(out, strings.TrimSpace(s))
		}
		sort.Strings(out)
		return out
	}
	return strings.Join(keys(list), "\n") == strings.Join(keys(want), "\n")
}

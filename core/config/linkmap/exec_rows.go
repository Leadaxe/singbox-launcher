package linkmap

// Примитив `rows` (контракт 1.1.251): строки источника → массив объектов
// тела. Источник — массив: элемент либо список аргументов (`item.0`), либо
// объект (`item.<путь>`). Поле элемента берёт первое непустое значение из
// своих источников; источник без `item.` читается из общего пространства —
// так значение «для всех» служит умолчанием строки.

import (
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
)

const rowItemPrefix = "item."

// applyRows исполняет запись с `rows`.
func (st *execState) applyRows(e *Entry) {
	p := e.Param
	items, src, ok := st.lookupSourceList(p)
	if !ok {
		st.applyMissing(e)
		return
	}
	out := make([]interface{}, 0, len(items))
	for i, item := range items {
		st.noteRowExtra(p.Rows, e.Name, i, item)
		if row := st.buildRow(p.Rows, item); row != nil {
			out = append(out, row)
		}
	}
	if len(out) == 0 {
		st.applyMissing(e)
		return
	}
	if len(out) == 1 && p.Rows.SingleAtRoot {
		row := out[0].(map[string]interface{})
		for _, f := range p.Rows.Fields {
			if v, has := row[f.Path]; has {
				st.write(e.Name+"."+f.Path, src, items, v, f.Path, p.Priority, e.Decl, "")
			}
		}
		st.applyImplies(e)
		return
	}
	path := st.pathOf(p)
	if path == "" {
		return
	}
	st.writeMerge(e.Name, src, items, out, path, p.Priority, e.Decl, "", p.Merge)
	st.applyImplies(e)
}

// buildRow — объект одной строки; nil — нет обязательного поля.
func (st *execState) buildRow(spec *registry.Rows, item interface{}) map[string]interface{} {
	row := map[string]interface{}{}
	for i := range spec.Fields {
		f := &spec.Fields[i]
		v, ok := st.rowValue(f, item)
		if !ok {
			if f.Required {
				return nil
			}
			continue
		}
		row[f.Path] = v
	}
	if len(row) == 0 {
		return nil
	}
	return row
}

func (st *execState) rowValue(f *registry.RowField, item interface{}) (interface{}, bool) {
	raw, found := "", false
	for _, name := range f.Source.All() {
		var v string
		var ok bool
		if strings.HasPrefix(name, rowItemPrefix) {
			v, ok = jsonScalar(item, strings.TrimPrefix(name, rowItemPrefix))
		} else {
			v, ok = st.space.Lookup(name)
		}
		if ok && strings.TrimSpace(v) != "" {
			raw, found = v, true
			break
		}
	}
	if !found {
		if f.Default == nil {
			return nil, false
		}
		return normalizeNumber(f.Default), true
	}
	if f.Normalize != "" {
		raw = normalizeValue(f.Normalize, raw)
	}
	if len(f.ValueMap) > 0 {
		mapped, hit, isNull := applyValueMapCase(f.ValueMap, raw, true)
		if isNull {
			return nil, false
		}
		if hit {
			raw = mapped
		}
	}
	conv, drop := convertType(f.Type, raw)
	if drop {
		// Не то, что объявлено: в тело уходит как есть — судит санитайзер, и
		// потеря получает код, а не тишину.
		return raw, true
	}
	return conv, true
}

// noteRowExtra ставит код за ключи объекта-строки вне `known`.
func (st *execState) noteRowExtra(spec *registry.Rows, entry string, index int, item interface{}) {
	if spec.OnExtra == nil || spec.OnExtra.Code == "" {
		return
	}
	obj, ok := item.(map[string]interface{})
	if !ok {
		return
	}
	for _, k := range sortedKeysOf(obj) {
		if containsFold(spec.OnExtra.Known, k) {
			continue
		}
		st.notePath(spec.OnExtra.Code, entry+"["+strconv.Itoa(index)+"]."+k, map[string]string{"value": k})
	}
}

func sortedKeysOf(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

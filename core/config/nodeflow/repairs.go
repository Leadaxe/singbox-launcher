package nodeflow

// Что делать с негодным значением: on_invalid, unwrap, advisory, отметка
// о нормализации.

import (
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/locale"
)

// noteNormalized сообщает, что normalize ВЫБРОСИЛ часть значения.
//
// Обрезка пробелов и смена регистра деградацией не считаются: ядро читает
// такое значение одинаково, и код на каждой второй ноде был бы шумом.
// Сравнение поэтому идёт с уже обрезанной и приведённой формой — код ставится
// только там, где исчезли символы (hex_only на short_id: `0x1a2` → `01a2` —
// ДРУГОЙ идентификатор, и сервер такой узел не узнает).
func (s *sanitizer) noteNormalized(path string, f *registry.Field, raw, v interface{}) {
	if f.NormalizeCode == "" {
		return
	}
	before, ok := raw.(string)
	if !ok {
		return
	}
	after, ok := v.(string)
	if !ok || after == strings.ToLower(strings.TrimSpace(before)) {
		return
	}
	params := map[string]string{"path": path}
	if !f.Secret {
		params["value"] = displayValue(before)
	}
	s.warn(f.NormalizeCode, path, before, f.Secret, params)
}

// advisory ставит информационный код на значении, которое ядро принимает, но
// человеку о нём знать стоит (legacy-шифры shadowsocks, отпечаток без
// гибридного шара под REALITY).
//
// Три формы правила, в порядке разбора:
//
//   - `values` — код на перечисленных значениях;
//   - `except` — код на ЛЮБОМ значении, кроме перечисленных (правило вида
//     «все, кто не умеет X»); пустое значение под него не попадает — это
//     «не задано», а не выбор автора ссылки;
//   - `when` — условие по соседнему полю: без него правило сработало бы у
//     узлов, к которым отношения не имеет.
func (s *sanitizer) advisory(path, prefix string, f *registry.Field, v interface{}) {
	for _, a := range f.Advisory {
		if !advisoryValueMatches(a, v) {
			continue
		}
		if a.When != nil && a.When.Path != "" {
			want := true
			if a.When.Present != nil {
				want = *a.When.Present
			}
			if s.pathPresent(a.When.Path, prefix) != want {
				continue
			}
		}
		params := map[string]string{"path": path}
		if !f.Secret {
			params["value"] = displayValue(v)
		}
		s.warn(a.Code, path, v, f.Secret, params)
		return
	}
}

// advisoryValueMatches — подходит ли значение под values/except правила.
func advisoryValueMatches(a registry.Advisory, v interface{}) bool {
	for _, want := range a.Values {
		if sameValue(want, v) {
			return true
		}
	}
	if len(a.Except) == 0 {
		return false
	}
	if str, ok := v.(string); ok && str == "" {
		return false
	}
	for _, skip := range a.Except {
		if sameValue(skip, v) {
			return false
		}
	}
	return true
}

// onInvalid исполняет правило on_invalid: снять, подставить, развернуть
// обёртку (unwrap) или отбросить узел. Без правила — снять с type_invalid: значение, которое ядро отвергает
// фатально, в теле остаться не может (PARSING_PRINCIPLES §8).
func (s *sanitizer) onInvalid(path string, f *registry.Field, raw interface{}) (interface{}, bool) {
	oi := f.OnInvalid
	if oi == nil {
		s.warn("type_invalid", path, raw, f.Secret, map[string]string{"path": path})
		return nil, false
	}
	params := map[string]string{"path": path, "field": path}
	if !f.Secret {
		params["value"] = displayValue(raw)
	}
	if oi.ReasonEn != "" {
		params["reason"] = oi.ReasonEn
		if locale.GetLang() == "ru" && oi.ReasonRu != "" {
			params["reason"] = oi.ReasonRu
		}
	}
	switch oi.Action {
	case "coerce":
		v, ok := coerce(f, oi.Value)
		if !ok {
			s.warn(codeOr(oi.Code, "type_invalid"), path, raw, f.Secret, params)
			return nil, false
		}
		s.warn(codeOr(oi.Code, "type_invalid"), path, raw, f.Secret, params)
		return v, true
	case "drop_node":
		s.dropNode(codeOr(oi.Code, "type_invalid"), path, raw, f.Secret, params)
		return nil, false
	case "unwrap":
		return s.unwrap(path, f, raw)
	default: // drop
		s.warn(codeOr(oi.Code, "type_invalid"), path, raw, f.Secret, params)
		return nil, false
	}
}

// unwrap исполняет on_invalid `unwrap`: значение приехало ОБЁРТКОЙ соседнего
// диалекта — объектом там, где поле ждёт скаляр, — и годное содержимое лежит
// в члене `key` этого объекта.
//
// Три исхода, все с кодом (молча узел не меняется):
//   - объект с годным членом `key` (приводится к типу поля, не пуст, проходит
//     ограничения поля) — поле получает член, код `code`;
//   - объект без годного члена — поле снято, код `else_code` (по умолчанию
//     type_invalid). Скалярные члены объекта уходят в параметры кода: так
//     `{type}` доезжает до текста «обфускация типа … задана без пароля»;
//     лишнее отсекает declaredParams;
//   - не объект — поле снято с type_invalid, как у поля без on_invalid.
//
// Имён схем и полей здесь нет: какой член брать, говорит реестр.
func (s *sanitizer) unwrap(path string, f *registry.Field, raw interface{}) (interface{}, bool) {
	oi := f.OnInvalid
	params := map[string]string{"path": path, "field": path}
	obj, isObj := asObject(raw)
	if !isObj {
		if !f.Secret {
			params["value"] = displayValue(raw)
		}
		s.warn("type_invalid", path, raw, f.Secret, params)
		return nil, false
	}
	if inner, has := obj[oi.Key]; has && oi.Key != "" {
		if v, ok := coerce(f, inner); ok && !blankString(v) && !isAbsentValue(f, v) && s.constraintsOK(f, v) {
			s.warn(oi.Code, path, raw, f.Secret, params)
			return v, true
		}
	}
	for k, member := range obj {
		// Сам член `key` в параметры не идёт никогда: у секретного поля это
		// секрет, пусть и негодный.
		if _, taken := params[k]; taken || k == oi.Key {
			continue
		}
		switch member.(type) {
		case string, bool, float64, int:
			params[k] = displayValue(member)
		}
	}
	s.warn(codeOr(oi.ElseCode, "type_invalid"), path, raw, f.Secret, params)
	return nil, false
}

// Repairs переносит правила-починки реестра (`requires … set`,
// `coerce_when`) на тело, которое санитайзер при сборке не ведёт: замороженное
// тело состояния (канон v7 эмитится как есть) и ручной config_json. Тело
// прогоняется через санитайзер на копии; из его результата берутся ТОЛЬКО
// записанные починками пути, всё остальное остаётся как было — ни снятий, ни
// приведений, которых такое тело по своей природе не проходит.
//
// Нужны они там потому, что правило — свойство ядра, а не входа: REALITY без
// uTLS ядро не поднимает, чьё бы тело это ни было. Без правок возвращается
// та же карта.
func Repairs(scheme string, m map[string]interface{}) (map[string]interface{}, []Warning) {
	if m == nil {
		return m, nil
	}
	res := Sanitize(scheme, deepCopyMap(m))
	if len(res.Repaired) == 0 {
		return m, nil
	}
	out := deepCopyMap(m)
	for _, p := range res.Repaired {
		parts := strings.Split(p, ".")
		if v, ok := lookupPath(res.Clean, parts); ok {
			setPath(out, parts, v)
		}
	}
	return out, res.RepairWarnings
}

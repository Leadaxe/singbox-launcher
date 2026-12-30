package registry

// Массив объектов строками формы (`form.rows`, контракт 1.1.251): первый
// элемент — поля корня `head`, остальные — строки многострочного поля.
//
// У ядра это две несовместимые записи одного и того же: один элемент
// полями корня либо массив. Форма видит одну — «корень и строки», —
// а какая уйдёт в тело, решает число строк.
//
// go1.20-совместимо: без slices/maps/min/max.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// formRowsFields — поля верхнего уровня схемы с `form.rows`, по имени.
func formRowsFields(b *BodySchema) []string {
	var out []string
	for name, f := range b.Fields {
		if f != nil && f.Type == "array" && f.Form != nil && f.Form.Rows != nil && f.Items != nil {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// LongForm — объект на месте его короткой записи true/false (`bool_as`); прочее
// значение возвращается как есть.
func (f *Field) LongForm(raw interface{}) (interface{}, bool) {
	on, short := raw.(bool)
	if !short || f.BoolAs == "" {
		return raw, false
	}
	return map[string]interface{}{f.BoolAs: on}, true
}

// LiftFormRows — тело в виде формы: первый элемент массива поднят в поля
// корня, в массиве остались прочие. Тело без массива и схема без `rows`
// возвращаются как есть; вход не меняется.
func (r *Registry) LiftFormRows(scheme string, body map[string]interface{}) map[string]interface{} {
	b, ok := r.bodies[scheme]
	if !ok || b.Form == nil {
		return body
	}
	return liftFormRows(b, body)
}

func liftFormRows(b *BodySchema, body map[string]interface{}) map[string]interface{} {
	for name, f := range b.Fields {
		if f == nil {
			continue
		}
		// Короткая запись объекта: форма читает и пишет его члены.
		if v, short := f.LongForm(body[name]); short {
			body = copyFormMap(body)
			body[name] = v
		}
	}
	for _, name := range formRowsFields(b) {
		list, ok := body[name].([]interface{})
		if !ok || len(list) == 0 {
			continue
		}
		first, ok := list[0].(map[string]interface{})
		if !ok {
			continue
		}
		body = copyFormMap(body)
		rest := copyFormValue(list[1:]).([]interface{})
		for _, h := range b.Fields[name].Form.Rows.Head {
			def, hasDef := body[h]
			if v, has := first[h]; has {
				body[h] = v
			}
			// Умолчание корня действовало на все элементы массива: после
			// подъёма корень — это первый элемент, и прочим оно нужно явно.
			for _, item := range rest {
				if m, isObj := item.(map[string]interface{}); isObj && hasDef {
					if _, has := m[h]; !has {
						m[h] = def
					}
				}
			}
		}
		if len(rest) == 0 {
			delete(body, name)
		} else {
			body[name] = rest
		}
	}
	return body
}

// LowerFormRows — обратный перевод: строки есть — массив из полей корня и
// строк, поля корня снимаются; строк нет — остаются поля корня. Вход не
// меняется.
func (r *Registry) LowerFormRows(scheme string, body map[string]interface{}) map[string]interface{} {
	b, ok := r.bodies[scheme]
	if !ok || b.Form == nil {
		return body
	}
	for _, name := range formRowsFields(b) {
		list, ok := body[name].([]interface{})
		if !ok || len(list) == 0 {
			continue
		}
		body = copyFormMap(body)
		first := map[string]interface{}{}
		for _, h := range b.Fields[name].Form.Rows.Head {
			if v, has := body[h]; has {
				first[h] = v
				delete(body, h)
			}
		}
		body[name] = append([]interface{}{first}, body[name].([]interface{})...)
	}
	return body
}

// FormRowsText — строки многострочного поля для значения массива.
func FormRowsText(f *Field, v interface{}) string {
	list, _ := v.([]interface{})
	lines := make([]string, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		var words []string
		for _, name := range f.Items.Order {
			val, has := m[name]
			if !has {
				break
			}
			words = append(words, formWord(val))
		}
		lines = append(lines, strings.Join(words, f.Form.Rows.Sep))
	}
	return strings.Join(lines, "\n")
}

func formWord(v interface{}) string {
	if n, ok := v.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// ParseFormRows — значение массива из текста поля; ошибка называет строку,
// которая не читается (номер с 1).
func ParseFormRows(f *Field, text string) ([]interface{}, error) {
	var out []interface{}
	for i, line := range strings.Split(text, "\n") {
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		if len(words) > len(f.Items.Order) {
			return nil, &FormRowError{Line: i + 1}
		}
		m := map[string]interface{}{}
		for k, w := range words {
			sub := f.Items.Fields[f.Items.Order[k]]
			switch sub.Type {
			case "int", "uint16":
				n, err := strconv.Atoi(w)
				if err != nil || n < 0 || (sub.Type == "uint16" && (n < 1 || n > 65535)) {
					return nil, &FormRowError{Line: i + 1}
				}
				m[f.Items.Order[k]] = n
			case "enum":
				if !printedIn(sub.Values, w) {
					return nil, &FormRowError{Line: i + 1}
				}
				m[f.Items.Order[k]] = w
			default:
				m[f.Items.Order[k]] = w
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// FormRowError — строка поля не разбирается.
type FormRowError struct{ Line int }

func (e *FormRowError) Error() string { return "line " + strconv.Itoa(e.Line) }

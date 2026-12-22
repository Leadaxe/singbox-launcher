package nodeflow

// Мелочи над значениями тела: пустота, сравнение, копия, путь.

import (
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
)

// isAbsentValue — значение является литералом-выключателем (Field.AbsentValues).
//
// Сравнение ТОЧНОЕ и только для строк: смысл атрибута в том, чтобы повторить
// литерал ядра буква в букву. Регистронезависимое сравнение здесь было бы
// прямой ошибкой — ядро сличает свой `none` с учётом регистра, и `None` для
// него настоящее значение, на котором падает весь конфиг; спрятать его под
// видом «нет слоя» значит пропустить негодный узел в ядро.
func isAbsentValue(f *registry.Field, v interface{}) bool {
	if len(f.AbsentValues) == 0 {
		return false
	}
	str, ok := v.(string)
	if !ok {
		return false
	}
	for _, a := range f.AbsentValues {
		if as, ok := a.(string); ok && as == str {
			return true
		}
	}
	return false
}

// pathValue — значение соседа по пути: из ЧИСТОЙ карты, если поле уже
// обошли, иначе из исходной (те же кандидаты пути, что у pathEquals).
func (s *sanitizer) pathValue(path, prefix string) (interface{}, bool) {
	candidates := []string{path}
	if prefix != "" {
		if i := strings.Index(path, "."); i >= 0 {
			head := path[:i]
			if head == prefix || strings.HasSuffix(prefix, "."+head) {
				candidates = append(candidates, joinPath(prefix, path[i+1:]))
			}
		}
		candidates = append(candidates, joinPath(prefix, path))
	}
	for _, p := range candidates {
		if s.gone(p) {
			continue
		}
		parts := strings.Split(p, ".")
		if v, ok := s.lookupClean(parts); ok {
			return v, true
		}
		if v, ok := lookupPath(s.srcRoot, parts); ok {
			return v, true
		}
	}
	return nil, false
}

// blankString — строка из одних пробелов (или пустая): извлечённый из обёртки
// член с таким значением годным не считается — «не задано».
func blankString(v interface{}) bool {
	str, ok := v.(string)
	return ok && strings.TrimSpace(str) == ""
}

// codeOr — код правила или запасной, если реестр код не назвал.
func codeOr(code, fallback string) string {
	if code != "" {
		return code
	}
	return fallback
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// sortedKeys — детерминированный порядок для ключей вне схемы: карта в Go
// обходится случайно, а список warnings обязан быть сравним в корпусе.
func sortedKeys(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// isEmptyValue — «значение не задано» для слоя связей (conflicts / requires).
//
// Ядро судит взаимоисключающие поля по ЗНАЧЕНИЮ, а не по наличию ключа:
// у transport.xmux конфликт max_concurrency↔max_connections срабатывает только
// когда оба > 0 (transport/v2rayxhttp/xmux.go), а "0" в JSON означает «не
// задано». Поэтому нулём считается и число-строка "0"/"0-0": подписка,
// выписавшая все поля секции с нулями, не должна терять заданные соседние
// значения. То же правило нужно certificate↔pins и reality↔ech.
func isEmptyValue(v interface{}) bool {
	switch vv := v.(type) {
	case nil:
		return true
	case string:
		return isZeroNumericString(vv)
	case bool:
		return !vv
	case float64:
		return vv == 0
	case int:
		return vv == 0
	case []interface{}:
		return len(vv) == 0
	case []string:
		return len(vv) == 0
	case map[string]interface{}:
		return len(vv) == 0
	}
	return false
}

// isZeroNumericString — пустая строка или число/диапазон из одних нулей
// ("0", "0-0"). Диапазоны XmuxRange приходят строками, и "0" в них — штатная
// запись «без лимита», то есть «поле не задано».
func isZeroNumericString(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	seenDigit := false
	for _, r := range s {
		switch {
		case r == '0':
			seenDigit = true
		case r == '-':
			// разделитель диапазона; знак минуса тут не встречается
		case r >= '1' && r <= '9':
			return false
		default:
			return false // не число и не диапазон — обычная строка
		}
	}
	return seenDigit
}

func displayValue(v interface{}) string {
	switch vv := v.(type) {
	case string:
		return vv
	case float64:
		if vv == float64(int64(vv)) {
			return strconv.FormatInt(int64(vv), 10)
		}
		return strconv.FormatFloat(vv, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(vv)
	case []string:
		return strings.Join(vv, ",")
	}
	return fmt.Sprintf("%v", v)
}

func sameValue(want, got interface{}) bool {
	return displayValue(want) == displayValue(got)
}

// setPath пишет значение по пути, заводя недостающие объекты. Путь, на
// котором по дороге лежит не объект, не пишется.
func setPath(m map[string]interface{}, parts []string, v interface{}) bool {
	if len(parts) == 0 {
		return false
	}
	cur := m
	for _, p := range parts[:len(parts)-1] {
		next, ok := cur[p]
		if !ok {
			nm := map[string]interface{}{}
			cur[p] = nm
			cur = nm
			continue
		}
		nm, ok := next.(map[string]interface{})
		if !ok {
			return false
		}
		cur = nm
	}
	cur[parts[len(parts)-1]] = v
	return true
}

// deepCopyMap — копия карты тела с вложенными объектами и массивами.
func deepCopyMap(m map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = deepCopyValue(v)
	}
	return out
}

func deepCopyValue(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		return deepCopyMap(t)
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, x := range t {
			out[i] = deepCopyValue(x)
		}
		return out
	}
	return v
}

package linkmap

// Пути тела: чтение, запись и удаление по `a.b[0].c`.

import (
	"strings"
)

// arrayStep — уровень пути, записанный как массив: "peers[]".
//
// Второе возвращаемое — было ли "[]"; первое — имя без него.
//
// Массив ОДНОЭЛЕМЕНТНЫЙ по построению: ссылка и .conf несут ровно один peer
// (форма `key@host:port` другого и не выражает), а многопировый sing-box-вход
// приезжает готовым телом и маппера не касается. Поэтому элемент не
// индексируется: "peers[].address" читается как «поле address единственного
// элемента peers».
func arrayStep(part string) (string, bool) {
	if strings.HasSuffix(part, "[]") {
		return strings.TrimSuffix(part, "[]"), true
	}
	return part, false
}

// descendPath спускается по пути до ПРЕДПОСЛЕДНЕГО уровня, создавая
// недостающие. create=false — только чтение (nil, если уровня нет).
//
// Уровень с "[]" материализуется как []interface{} из одной карты: тело
// wireguard держит peers массивом, и без этого шага путь "peers[].address"
// оседал бы в теле буквальным ключом "peers[]" — ядро такого поля не знает, а
// санитайзер не находил обязательный peers[].address и ронял узел с
// field_missing.
func descendPath(root map[string]interface{}, parts []string, create bool) map[string]interface{} {
	cur := root
	for _, part := range parts {
		name, isArray := arrayStep(part)
		if !isArray {
			next, ok := cur[name].(map[string]interface{})
			if !ok {
				if !create {
					return nil
				}
				next = map[string]interface{}{}
				cur[name] = next
			}
			cur = next
			continue
		}
		switch existing := cur[name].(type) {
		case []interface{}:
			if len(existing) > 0 {
				if m, ok := existing[0].(map[string]interface{}); ok {
					cur = m
					continue
				}
			}
			if !create {
				return nil
			}
			m := map[string]interface{}{}
			cur[name] = []interface{}{m}
			cur = m
		default:
			if !create {
				return nil
			}
			m := map[string]interface{}{}
			cur[name] = []interface{}{m}
			cur = m
		}
	}
	return cur
}

// setPath кладёт значение по точечному пути, создавая недостающие уровни.
func setPath(root map[string]interface{}, path string, v interface{}) {
	v = normalizeNumber(v)
	parts := strings.Split(path, ".")
	cur := descendPath(root, parts[:len(parts)-1], true)
	last, isArray := arrayStep(parts[len(parts)-1])
	if isArray {
		// Последний уровень сам массив ("peers[]" целиком): значение —
		// единственный элемент.
		cur[last] = []interface{}{v}
		return
	}
	cur[last] = v
}

// getPath читает значение по точечному пути.
func getPath(root map[string]interface{}, path string) (interface{}, bool) {
	parts := strings.Split(path, ".")
	cur := descendPath(root, parts[:len(parts)-1], false)
	if cur == nil {
		return nil, false
	}
	last, isArray := arrayStep(parts[len(parts)-1])
	v, ok := cur[last]
	if !ok {
		return nil, false
	}
	if isArray {
		if arr, isSlice := v.([]interface{}); isSlice && len(arr) > 0 {
			return arr[0], true
		}
	}
	return v, true
}

// delPath снимает путь; опустевшие родительские уровни убираются вместе с ним,
// иначе в теле остались бы пустые объекты, которых никто не писал.
func delPath(root map[string]interface{}, path string) {
	parts := strings.Split(path, ".")
	maps := []map[string]interface{}{root}
	cur := root
	for i := 0; i < len(parts)-1; i++ {
		next := descendPath(cur, parts[i:i+1], false)
		if next == nil {
			return
		}
		maps = append(maps, next)
		cur = next
	}
	last, _ := arrayStep(parts[len(parts)-1])
	delete(cur, last)
	// Опустевший уровень снимается вместе с путём. Имя уровня берётся БЕЗ
	// "[]": в теле лежит ключ "peers", массив — его значение.
	for i := len(maps) - 1; i > 0; i-- {
		if len(maps[i]) == 0 {
			name, _ := arrayStep(parts[i-1])
			delete(maps[i-1], name)
		}
	}
}

// --- мелочи ---

// isEmptyValue — «поле пусто» для проверки `required`.
//
// Отдельно от toString потому, что toString отвечает на другой вопрос: он
// даёт ПЕЧАТНУЮ форму скаляра и у составного значения честно возвращает "".
// Проверке обязательности это давало ложное «пусто» у записи со `list`:
// `address=10.0.0.2/32` разбирался в непустой []string, и узел отказывался
// разбираться с текстом «обязательное поле "address" пусто». До wireguard
// пара `required` + `list` встречалась лишь у masque, где она идёт веткой
// `split_into` выше и до этой строки не доходит.
func isEmptyValue(v interface{}) bool {
	switch t := v.(type) {
	case nil:
		return true
	case []string:
		return len(t) == 0
	case []interface{}:
		return len(t) == 0
	case []int:
		return len(t) == 0
	case map[string]interface{}:
		return len(t) == 0
	}
	return toString(v) == ""
}

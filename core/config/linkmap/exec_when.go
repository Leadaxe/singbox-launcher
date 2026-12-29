package linkmap

// Условия записи и вида источника (`when`).

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// resolveKind — РОД узла по условию на ВХОД (`kind_when` секции).
//
// Судит ИСКЛЮЧИТЕЛЬНО пространство источников, а не тело: к моменту, когда
// записи снимут негодные значения, в теле может не остаться ни одного
// признака рода — ссылка `awg://` с битыми awg-параметрами оставляет тело,
// неотличимое от обычного WireGuard. Ровно ради этого случая примитив и
// заведён (contract/docs/MAPPER_ENGINE.md).
//
// Имена родов перебираются в АЛФАВИТНОМ порядке, побеждает первый
// подошедший: порядок ключей карты в Go не определён, а род входит в
// поведение правил, и оставлять его на волю обхода нельзя.
//
// Поддержаны две формы условия:
//
//	{"any_set": ["query.jc", …]}          — задан любой из источников;
//	{"query.keepalive": {"matches": "-"}} — источник содержит подстроку.
func resolveKind(spec map[string]map[string]interface{}, space *Space) string {
	if len(spec) == 0 || space == nil {
		return ""
	}
	names := make([]string, 0, len(spec))
	for name := range spec {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if kindCondHolds(spec[name], space) {
			return name
		}
	}
	return ""
}

// kindCondHolds — одно условие рода. Служебные ключи с ведущим `$` (`$impl`)
// пропускаются: это заметки автора секции, а не предикаты.
func kindCondHolds(cond map[string]interface{}, space *Space) bool {
	matched := false
	for key, want := range cond {
		if strings.HasPrefix(key, "$") {
			continue
		}
		if key == "any_set" {
			list, _ := want.([]interface{})
			hit := false
			for _, item := range list {
				name, _ := item.(string)
				if name == "" {
					continue
				}
				// Считается НАЛИЧИЕ источника, а не непустота значения:
				// `jc=0` — законное «мусор выключен» у настоящего
				// AmneziaWG-узла, и прочесть его как «поля нет» значило бы
				// снять с узла потолок MTU.
				if _, ok := space.Lookup(name); ok {
					hit = true
					break
				}
			}
			if !hit {
				return false
			}
			matched = true
			continue
		}
		v, ok := space.Lookup(key)
		if !ok {
			return false
		}
		spec, _ := want.(map[string]interface{})
		sub, _ := spec["matches"].(string)
		if sub == "" || !strings.Contains(v, sub) {
			return false
		}
		matched = true
	}
	return matched
}

// whenHolds проверяет условие записи.
//
// Ключ-путь тела читается по УЖЕ ПОСТРОЕННОМУ телу, ключ-источник — по входу;
// `$type` — тип тела, `$form` — id сработавшей формы. Условие по источнику
// необходимо там, где род узла объявляет ВХОД, а не тело.
func (st *execState) whenHolds(when map[string]interface{}) bool {
	if len(when) == 0 {
		return true
	}
	keys := make([]string, 0, len(when))
	for k := range when {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !st.oneWhen(key, when[key]) {
			return false
		}
	}
	return true
}

func (st *execState) oneWhen(key string, want interface{}) bool {
	var got interface{}
	var present bool
	switch {
	case key == "$type":
		got, present = st.bodyType, st.bodyType != ""
	case key == "$form":
		got, present = st.form.ID, st.form.ID != ""
	case key == "$value":
		// Собственное значение записи — то, что она прочтёт из своих
		// `source` (первый найденный, пустое = отсутствует). Источник при
		// этом прочитанным не отмечается (§10.2).
		if st.curParam != nil {
			v, _, ok := st.lookupSource(st.curParam)
			got, present = v, ok
		}
	case isSourceName(key):
		key = st.substituteBase(key)
		v, ok := st.space.Lookup(key)
		got, present = v, ok
	default:
		got, present = getPath(st.res.Body, key)
	}

	// type_of — ТИП значения источника (object/array/string/number/bool),
	// как у одноимённого предиката detect (контракт 1.1.63). Нужен условию
	// о контейнере: `present` судит скаляр, а объект (`settings.fragment`
	// у Xray-freedom) скаляром не читается.
	if op, ok := want.(map[string]interface{}); ok {
		if typ, ok := op["type_of"].(string); ok {
			if !isSourceName(key) {
				v, has := getPath(st.res.Body, key)
				return has && jsonTypeOf(v) == typ
			}
			v, has := st.space.LookupRaw(key)
			return has && jsonTypeOf(v) == typ
		}
	}

	return matchCondition(got, present, want)
}

// matchCondition — значение против условия: скаляр, null («адреса нет») либо
// объект-оператор. Общее для `when` и `emit_if`.
func matchCondition(got interface{}, present bool, want interface{}) bool {
	switch w := want.(type) {
	case nil:
		return !present
	case string:
		if !present {
			return w == ""
		}
		return strings.EqualFold(toString(got), w)
	case bool:
		if !present {
			return !w
		}
		b, ok := got.(bool)
		if !ok {
			b = flagTrue(toString(got))
		}
		return b == w
	case float64:
		if !present {
			return false
		}
		return toString(got) == formatNumber(w)
	case map[string]interface{}:
		return whenOperator(got, present, w)
	}
	return false
}

// whenOperator — операторы условия: in / not_in / matches / not_matches /
// present / absent / lt / gt.
func whenOperator(got interface{}, present bool, spec map[string]interface{}) bool {
	if list, ok := spec["in"].([]interface{}); ok {
		if !present {
			// A parameter that is not there is the same as an empty one: `type`
			// left out is tcp. The list says so itself by having "".
			return valueInList("", list)
		}
		return valueInList(got, list)
	}
	if list, ok := spec["not_in"].([]interface{}); ok {
		if !present {
			return true
		}
		return !valueInList(got, list)
	}
	if re, ok := spec["matches"].(string); ok {
		rx, err := compileShared(re)
		return present && err == nil && rx.MatchString(toString(got))
	}
	if re, ok := spec["not_matches"].(string); ok {
		rx, err := compileShared(re)
		return present && err == nil && !rx.MatchString(toString(got))
	}
	if v, ok := spec["present"].(bool); ok {
		return present == v
	}
	if v, ok := spec["absent"].(bool); ok {
		return present != v
	}
	// lt / gt — ЧИСЛОВОЕ сравнение (GRAMMAR_SYNC §1 №7). Заведены ради знака
	// у Xray-sockopt: tcpKeepAliveIdle 0 = «не задано», отрицательное =
	// «выключить keep-alive» (disable_tcp_keep_alive: true). Без них знак
	// выражался бы веткой в коде.
	//
	// Это НЕ min/max реестра: те судят ЗНАЧЕНИЕ и ставят код, lt/gt выбирают,
	// исполнять ли запись. Нечисловое значение и отсутствие источника дают
	// false у обоих операторов: «меньше нуля» неверно для того, чего нет, и
	// неверно для строки — молчаливое приведение прятало бы мусор во входе.
	if v, ok := numericBound(spec["lt"]); ok {
		n, okNum := numericBound(got)
		return present && okNum && n < v
	}
	if v, ok := numericBound(spec["gt"]); ok {
		n, okNum := numericBound(got)
		return present && okNum && n > v
	}
	return false
}

// numericBound приводит значение к числу для lt/gt: JSON несёт float64, а
// пространство источников — строку (query-параметр, поле ini).
func numericBound(v interface{}) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

func valueInList(got interface{}, list []interface{}) bool {
	s := toString(got)
	for _, item := range list {
		switch t := item.(type) {
		case string:
			if strings.EqualFold(s, t) {
				return true
			}
		case float64:
			if s == formatNumber(t) {
				return true
			}
		case bool:
			if s == strconv.FormatBool(t) {
				return true
			}
		}
	}
	return false
}

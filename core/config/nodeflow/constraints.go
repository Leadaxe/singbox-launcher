package nodeflow

// Ограничения значения: enum, границы, форматы, id_space.

import (
	"encoding/base64"
	"encoding/hex"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"singbox-launcher/core/config/registry"
)

// applyMaxWhen исполняет условный потолок значения (Field.MaxWhen).
//
// Потолок применяется ПОСЛЕ обычных проверок: значение, которое ядро не
// примет в принципе (mtu 9000 при max 1500), снимает on_invalid, и клампить
// там нечего.
//
// При `keep: true` значение остаётся на любом входе, узел получает code (mtu
// AmneziaWG, решение владельца 19.12.2026). Иначе два исхода, и разделяет их
// не техника, а владение телом:
//
//   - вход из `except_sources` (sing-box JSON) — тело написано в форме ядра
//     самим человеком или подпиской; значение остаётся как есть, узел
//     получает информационный код. Молча переписывать чужое осознанное
//     решение лаунчер не вправе;
//   - все прочие входы (ссылка, .conf, форма) — значение сочинил генератор
//     провайдера; оно заменяется потолком с кодом-предупреждением.
//
// Решение владельца 18.09.2026: парность входов здесь нарушена НАМЕРЕННО
// (DRIFT §7.23).
func (s *sanitizer) applyMaxWhen(path string, f *registry.Field, v interface{}) interface{} {
	mw := f.MaxWhen
	if mw == nil || !s.conditionHolds(mw.When) {
		return v
	}
	n, ok := numericValue(v)
	if !ok || n <= mw.Max {
		return v
	}
	params := map[string]string{"path": path, "value": displayValue(v)}
	if mw.Keep {
		// Предупредить и не менять: написанное в узле уходит в ядро.
		s.warn(mw.Code, path, v, f.Secret, params)
		return v
	}
	if s.sourceExcepted(mw.ExceptSources) {
		// Значение остаётся; человеку сообщают, чем это грозит.
		s.warn(mw.NoteCode, path, v, f.Secret, params)
		return v
	}
	s.warn(mw.Code, path, v, f.Secret, params)
	capped, ok := coerce(f, mw.Max)
	if !ok {
		return v
	}
	return capped
}

// applyMinWhen исполняет условный минимум значения (Field.MinWhen).
//
// Зеркало applyMaxWhen, но без исключения по входу и БЕЗ замены значения:
// порог здесь стоит не ради качества связи, а ради того, примет ли ядро
// конфиг вообще. Подставить минимум вместо написанного значило бы выдумать
// за провайдера размер паддинга, от которого зависит рукопожатие.
//
// Второй результат false — значение порог не прошло и поле снято (либо узел
// похоронен, если правило так велит).
func (s *sanitizer) applyMinWhen(path string, f *registry.Field, v interface{}) bool {
	mw := f.MinWhen
	if mw == nil || !s.conditionHolds(mw.When) {
		return true
	}
	n, ok := numericValue(v)
	if !ok || n >= mw.Min {
		return true
	}
	params := map[string]string{
		"path":  path,
		"field": path,
		"min":   displayValue(mw.Min),
	}
	if !f.Secret {
		params["value"] = displayValue(v)
	}
	if mw.Action == "drop_node" {
		s.dropNode(mw.Code, path, v, f.Secret, params)
	} else {
		s.warn(mw.Code, path, v, f.Secret, params)
	}
	return false
}

// applyIDSpace судит ёмкость пространства идентификаторов (Field.IDSpace):
// поле — диапазон длины, сосед — алфавит. Ядро xhttp (resolveSessionID)
// отвергает весь конфиг, если алфавит не ASCII, длина не разбирается, нижняя
// граница не выше нуля или len(alphabet)^min < порога. Нижняя граница, которой
// мало, поднимается внутри диапазона (RaisedCode): идентификатор сочиняет клиент,
// сервер длину не сверяет. Поднимать некуда — узел уходит в dropped. Судится
// только пара, где заданы оба поля: одно без другого — забота requires.
func (s *sanitizer) applyIDSpace(path, prefix string, f *registry.Field, v interface{}) (interface{}, bool) {
	is := f.IDSpace
	if is == nil || is.Action != "drop_node" {
		return v, true
	}
	length, ok := v.(string)
	if !ok {
		return v, true
	}
	length = strings.TrimSpace(length)
	raw, ok := s.pathValue(is.Alphabet, prefix)
	if !ok {
		return v, true
	}
	table, ok := raw.(string)
	if !ok {
		return v, true
	}
	table = strings.TrimSpace(table)
	if length == "" || table == "" {
		return v, true
	}
	need := IDSpaceMinLength(table, is.Named, is.Min)
	lo, hi, ok := idSpaceRange(length)
	if ok && need > 0 && lo > 0 && lo >= need {
		return v, true
	}
	if ok && need > 0 && lo > 0 && hi >= need && is.RaisedCode != "" {
		raised := strconv.Itoa(need)
		if hi > need {
			raised += "-" + strconv.Itoa(hi)
		}
		s.warn(is.RaisedCode, path, v, f.Secret, map[string]string{"path": path, "value": length, "used": raised})
		return raised, true
	}
	shown := is.Alphabet[strings.LastIndex(is.Alphabet, ".")+1:] + "=" + table + " " +
		path[strings.LastIndex(path, ".")+1:] + "=" + length
	s.dropNode(is.Code, path, shown, false, map[string]string{
		"path":  path,
		"field": path,
		"value": shown,
	})
	return v, false
}

// IDSpaceMinLength — наименьшая длина, при которой ядро принимает алфавит
// (resolveSessionID, transport/v2rayxhttp/meta.go): имя разворачивается по named
// (регистр значим), len(alphabet)^length ≥ minSpace. 0 — такой длины нет: алфавит не
// ASCII или из одного символа.
func IDSpaceMinLength(table string, named map[string]string, minSpace float64) int {
	if chars, ok := named[table]; ok {
		table = chars
	}
	for i := 0; i < len(table); i++ {
		if table[i] > 127 {
			return 0
		}
	}
	if len(table) <= 1 {
		return 0
	}
	length := 1
	for space := float64(len(table)); space < minSpace; space *= float64(len(table)) {
		length++
	}
	return length
}

// idSpaceRange — границы диапазона так, как их читает parseRange ядра: без «-» —
// одно число, иначе две части по первому «-»; перевёрнутая пара допустима.
func idSpaceRange(text string) (lo, hi int, ok bool) {
	parts := strings.SplitN(text, "-", 2)
	lo, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, false
	}
	hi = lo
	if len(parts) == 2 {
		if hi, err = strconv.Atoi(strings.TrimSpace(parts[1])); err != nil {
			return 0, 0, false
		}
	}
	if hi < lo {
		lo, hi = hi, lo
	}
	return lo, hi, true
}

// minWhenAbsent разбирает поля, которые порога не прошли ОТСУТСТВИЕМ.
//
// Ядро читает незаданный s2 как 0, поэтому пара «ключ защиты заголовков
// задан + паддинга нет» так же фатальна, как «ключ + паддинг 5»: конфиг не
// загрузится целиком. Обычный обход такое поле не видит вовсе (нет ключа —
// нет и проверок), и без отдельного прохода правило молчало бы ровно на том
// случае, который в живых подписках встречается чаще битого значения.
func (s *sanitizer) minWhenAbsent(order []string, fields map[string]*registry.Field, src map[string]interface{}) {
	for _, name := range order {
		f := fields[name]
		if f == nil || f.Wildcard || f.MinWhen == nil || !f.MinWhen.AbsentIsZero {
			continue
		}
		if _, present := src[name]; present {
			continue
		}
		if f.MinWhen.Min <= 0 || !s.conditionHolds(f.MinWhen.When) {
			continue
		}
		params := map[string]string{
			"path":  name,
			"field": name,
			"min":   displayValue(f.MinWhen.Min),
			"value": "0",
		}
		if f.MinWhen.Action == "drop_node" {
			s.dropNode(f.MinWhen.Code, name, nil, false, params)
		} else {
			s.warn(f.MinWhen.Code, name, nil, false, params)
		}
	}
}

// constraintsOK — enum, format, min/max, len, len_parity.
func (s *sanitizer) constraintsOK(f *registry.Field, v interface{}) bool {
	// Обязательное строковое поле пустым быть не может: ядро пишет такие
	// поля без omitempty и на пустом значении падает («invalid server
	// address»). У необязательного поля пустое значение — это «не задано»,
	// и его снимает omitAsUnset уже после проверок.
	if f.Required {
		if str, isStr := v.(string); isStr && strings.TrimSpace(str) == "" {
			return false
		}
	}
	if len(f.Values) > 0 {
		switch vv := v.(type) {
		case []string:
			for _, item := range vv {
				if !inValues(f.Values, item) {
					return false
				}
			}
		case string, float64, int, int64, bool:
			if !inValues(f.Values, v) {
				return false
			}
		}
	}
	str, isStr := v.(string)
	if f.Format != "" {
		switch vv := v.(type) {
		case []string:
			for _, item := range vv {
				if !formatOK(f.Format, item) {
					return false
				}
			}
		default:
			if isStr && !formatOK(f.Format, str) {
				return false
			}
			if !isStr && !numericFormatOK(f.Format, vv) {
				return false
			}
		}
	}
	if f.Pattern != "" {
		switch vv := v.(type) {
		case []string:
			for _, item := range vv {
				if !patternOK(f.Pattern, item) {
					return false
				}
			}
		default:
			if isStr && !patternOK(f.Pattern, str) {
				return false
			}
		}
	}
	// min/max: у строк это длина, у чисел — значение (реестр так и
	// использует: short_id max:16 — длина, server_port max:65535 — значение).
	if f.Min != nil || f.Max != nil {
		// У МАССИВА ЧИСЕЛ границы относятся к ЭЛЕМЕНТУ, а не к длине:
		// длину такого поля задаёт `len` (он тут же ниже), и мерить её ещё
		// и через min/max было бы вторым способом сказать то же самое.
		// Элемент вне границ делает негодным всё поле — `reserved` у WARP
		// это тройка БАЙТ, и «1,2,999» не «почти годное» значение, а
		// испорченное (ядро припишет его к каждому пакету).
		//
		// Прежде []int проваливался в ветку default с measure = 0, то есть
		// объявленные границы не проверялись вовсе и значение уезжало в
		// ядро как есть.
		if items, ok := v.([]int); ok {
			for _, item := range items {
				m := float64(item)
				if f.Min != nil && m < *f.Min {
					return false
				}
				if f.Max != nil && m > *f.Max {
					return false
				}
			}
		} else {
			var measure float64
			switch vv := v.(type) {
			case string:
				measure = float64(len(vv))
			case float64:
				measure = vv
			case int:
				measure = float64(vv)
			case int64:
				measure = float64(vv)
			case []string:
				measure = float64(len(vv))
			default:
				measure = 0
			}
			if f.Min != nil && measure < *f.Min {
				return false
			}
			if f.Max != nil && measure > *f.Max {
				return false
			}
		}
	}
	if f.Len != nil {
		switch vv := v.(type) {
		case string:
			if len(vv) != *f.Len {
				return false
			}
		case []string:
			if len(vv) != *f.Len {
				return false
			}
		case []int:
			if len(vv) != *f.Len {
				return false
			}
		}
	}
	if f.LenParity != "" && isStr {
		odd := len(str)%2 == 1
		if (f.LenParity == "even" && odd) || (f.LenParity == "odd" && !odd) {
			return false
		}
	}
	return true
}

func inValues(values []interface{}, v interface{}) bool {
	got := displayValue(v)
	for _, want := range values {
		if displayValue(want) == got {
			return true
		}
	}
	return false
}

// patternCache — скомпилированные выражения Field.Pattern.
//
// Реестр неизменен в пределах процесса, а выражений всего несколько, поэтому
// кэш растёт до размера реестра и больше не двигается. Под мьютексом:
// санитайзер зовут из разбора подписок, а тот ходит по узлам параллельно.
var (
	patternCacheMu sync.Mutex
	patternCache   = map[string]*regexp.Regexp{}
)

// patternOK — соответствие значения выражению Field.Pattern.
//
// Невалидное выражение ПРОПУСКАЕТ значение, а не отбраковывает его: реестр
// может уехать вперёд кода, и молчаливый отказ узлов из-за опечатки в
// контракте был бы хуже пропущенной проверки. Сама опечатка ловится раньше —
// линтером реестра, который обязан компилировать каждое выражение.
//
// Якоря живут в самом выражении (см. Field.Pattern): здесь совпадение
// проверяется как есть, без неявного оборачивания в ^…$.
func patternOK(pattern, v string) bool {
	patternCacheMu.Lock()
	re, seen := patternCache[pattern]
	if !seen {
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			compiled = nil
		}
		patternCache[pattern] = compiled
		re = compiled
	}
	patternCacheMu.Unlock()
	if re == nil {
		return true
	}
	return re.MatchString(v)
}

// formatOK — проверка строкового формата. Неизвестный формат пропускается:
// реестр может уехать вперёд кода, и молчаливый отказ был бы хуже.
func formatOK(format, v string) bool {
	switch format {
	case "uuid":
		return uuidOK(v)
	case "hex":
		if v == "" {
			return true
		}
		_, err := hex.DecodeString(v)
		return err == nil
	case "base64":
		if v == "" {
			return true
		}
		if _, err := base64.StdEncoding.DecodeString(v); err == nil {
			return true
		}
		if _, err := base64.RawURLEncoding.DecodeString(v); err == nil {
			return true
		}
		_, err := base64.RawStdEncoding.DecodeString(v)
		return err == nil
	case "base64_32":
		// Ключ Curve25519/X25519: 32 байта ПОСЛЕ декода (REALITY public_key,
		// ключи wireguard и masque). Просто «декодируется» здесь мало:
		// `enabled` и `true` — валидный base64 на 5 и 3 байта, и ядро на них
		// отвечает «invalid public_key» отказом ВСЕГО конфига (DRIFT §2(b2)).
		// Длина считается по декоду, а не по строке: один и тот же ключ
		// записывают base64url без padding (43 символа) и base64std с ним (44).
		if v == "" {
			return true
		}
		return decodedKeyLen(v) == 32
	case "host":
		// Пустую строку решает НЕ формат, а обязательность поля, и решает её
		// вызывающий (constraintsOK): у обязательного адреса пустое значение
		// фатально («invalid server address» на весь конфиг), у
		// необязательного tls.server_name — законное «не задано», которое
		// ядро принимает и заменяет адресом сервера. Один и тот же формат,
		// разные исходы — потому что разная обязательность.
		return !strings.ContainsAny(v, " \t\r\n/")
	case "url_path":
		// Путь, который ядро разбирает через url.Parse (ws/httpupgrade/http):
		// битое percent-кодирование даёт «invalid URL escape» и отказ ВСЕГО
		// конфига. Проверяем ровно то, на чём падает ядро, — синтаксис
		// экранирования, а не форму пути.
		return validPercentEscapes(v)
	case "port":
		n, err := strconv.Atoi(v)
		return err == nil && n >= 1 && n <= 65535
	case "ipv4":
		ip := net.ParseIP(v)
		return ip != nil && ip.To4() != nil
	case "cidr":
		if _, _, err := net.ParseCIDR(v); err == nil {
			return true
		}
		return net.ParseIP(v) != nil
	}
	return true
}

func numericFormatOK(format string, v interface{}) bool {
	if format != "port" {
		return true
	}
	switch vv := v.(type) {
	case int:
		return vv >= 1 && vv <= 65535
	case int64:
		return vv >= 1 && vv <= 65535
	case float64:
		return vv >= 1 && vv <= 65535
	}
	return true
}

func uuidOK(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i, c := range v {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !isHexDigit(byte(c)) {
				return false
			}
		}
	}
	return true
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// validPercentEscapes — корректно ли экранирование в строке: каждый «%»
// сопровождается двумя hex-цифрами. Ровно этот разбор делает url.Parse в
// ядре, и ровно на нём оно роняет конфиг целиком.
func validPercentEscapes(v string) bool {
	for i := 0; i < len(v); i++ {
		if v[i] != '%' {
			continue
		}
		if i+2 >= len(v) || !isHexDigit(v[i+1]) || !isHexDigit(v[i+2]) {
			return false
		}
		i += 2
	}
	return true
}

// decodedKeyLen — длина ключа после декода base64, -1 если не декодируется.
//
// Перебираются все четыре написания (url/std × с padding и без): один и тот
// же 32-байтный ключ панели пишут по-разному, и отвергнуть рабочий узел
// из-за формы записи нельзя.
func decodedKeyLen(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.URLEncoding,
		base64.RawStdEncoding, base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(v); err == nil {
			return len(b)
		}
	}
	return -1
}

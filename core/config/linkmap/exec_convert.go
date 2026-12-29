package linkmap

// Преобразование значения: convert, split_into, build_list, value_map,
// normalize, percent-декодирование, числа.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
)

// valueAllowed — значение перечислено в `allow` записи (регистронезависимо,
// по тому же правилу, что имена параметров, §5).
func valueAllowed(p *registry.Param, v string) bool {
	for _, a := range p.Allow {
		if strings.EqualFold(a, v) {
			return true
		}
	}
	return false
}

// substituteBase подставляет якорь формы вместо $base.
func (st *execState) substituteBase(name string) string {
	if st.form.Base == "" || !strings.Contains(name, "$base") {
		return name
	}
	return strings.Replace(name, "$base", st.form.Base, 1)
}

// decodeValue применяет decode_extra и форм-семантику `+`.
func (st *execState) decodeValue(p *registry.Param, raw string) string {
	val := raw
	if p.DecodeExtra != nil {
		n, untilStable := p.DecodeExtra.PassCount()
		val = decodePasses(val, n, untilStable, p.DecodeExtra.Max)
	}
	// Формат `pem` — РАЗДЕЛЬНАЯ политика `+` (PRIMITIVES §0.4a): в
	// заголовочных строках это пробел, в теле ключа — символ алфавита
	// base64. Булев plus_literal тут не работает ни в одном положении:
	// true ломает заголовок, false ломает тело (QUIRKS Q133-40).
	if p.Format == "pem" {
		return plusInPEM(val)
	}
	if st.formEncoded() && !st.plusLiteral(p) {
		val = PlusToSpace(val)
	}
	return val
}

// formEncoded — есть ли у пространства формы ФОРМ-КОДИРОВАНИЕ, то есть
// семантика `+` = пробел.
//
// Свойство ПРОСТРАНСТВА, а не поля. `+` = пробел придумано для
// application/x-www-form-urlencoded, и живёт оно ровно там, где значения
// приезжают query-строкой. В ini-документе `.conf` такого кодирования нет
// вовсе: `+` там всегда литерал — и в ключе base64, и в любом другом
// значении.
//
// Без этой проверки ключ Proton `0GCSi+xv9…` превращался в `0GCSi xv9…`,
// переставал быть 32 байтами и ронял узел на санитайзере. Поле-то объявило
// формат в ТЕЛЕ (`body.fields.private_key.normalize: base64_std`), а запись
// маппера ни `type`, ни `format` не несёт — и правило по формату поля,
// верное для ссылок, здесь просто не за что зацепиться. Чинить перечислением
// форматов у каждой записи значило бы лечить следствие: вопрос не в том,
// какое это поле, а в том, что документ не является формой.
func (st *execState) formEncoded() bool {
	switch st.form.Space {
	case "ini", "json", "directives":
		return false
	}
	return true
}

// plusInPEM применяет политику `+` к PEM-блоку построчно.
//
// Заголовок (-----BEGIN …----- / -----END …-----) читает `+` как пробел,
// всё остальное — как литерал. Строка, не похожая ни на то, ни на другое,
// считается телом: испортить ключ хуже, чем оставить лишний плюс в тексте.
func plusInPEM(val string) string {
	if !strings.Contains(val, "+") {
		return val
	}
	lines := strings.Split(val, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "-----") {
			lines[i] = PlusToSpace(line)
		}
	}
	return strings.Join(lines, "\n")
}

// plusLiteral — читается ли `+` буквально.
//
// По умолчанию выводится из формата поля (base64*), явное указание
// перекрывает. Одно правило вместо заплат у каждого ключа (D133-7).
func (st *execState) plusLiteral(p *registry.Param) bool {
	if p.DecodeExtra != nil && p.DecodeExtra.PlusLiteral != nil {
		return *p.DecodeExtra.PlusLiteral
	}
	if p.DecodeExtra != nil && p.DecodeExtra.Mode == "path" {
		// В пути `+` литерален: `/ws+v2` не должен стать `/ws v2` (D133-14).
		return true
	}
	// Формат ПОЛЯ и тип записи оба называют base64 одним словом, и правило
	// одно на обоих (D133-7: «политика `+` — свойство ПОЛЯ»). Читался же
	// только `type`, и запись, объявившая `format: base64_32` (ключ защиты
	// заголовка AWG3), получала query-семантику: `+` внутри ключа
	// превращался в пробел, ключ переставал быть 32 байтами и санитайзер
	// ронял узел кодом awg3_header_key_invalid — ровно тот класс «знаем, но
	// читаем не так», ради которого затеяна кампания.
	return strings.HasPrefix(p.Type, "base64") || strings.HasPrefix(p.Format, "base64")
}

// convert применяет normalize, type и value_map.
//
// Второе возвращаемое — «значения нет» (value_map в null, либо тип не сошёлся
// и запись объявила on_invalid с drop).
func (st *execState) convert(p *registry.Param, val string) (interface{}, bool) {
	v := val
	// У СПИСКА нормализация применяется к ЭЛЕМЕНТУ, а не к строке целиком:
	// она описывает форму одного значения. `port_range_spec` над
	// «41000,42000-43000» увидел бы одну строку с дефисом и оставил
	// первый элемент голым — а ядру нужны обе пары (корпус
	// hysteria2/mport_comma_list). Элементы нормализует buildList.
	if p.Normalize != "" && p.List == nil {
		v = normalizeValue(p.Normalize, v)
	}

	if len(p.ValueMap) > 0 {
		mapped, hit, isNull := applyValueMapCase(p.ValueMap, v, p.ValueMapCase != "sensitive")
		if isNull {
			return nil, true
		}
		if hit {
			v = mapped
		}
		// ЗНАЧЕНИЕ НЕ НАЗВАНО ТАБЛИЦЕЙ, и запись объявила on_invalid с drop.
		//
		// Прежде on_invalid у записи с value_map не исполнялся вовсе: промах
		// таблицы означал «вези как пришло», и `network: "kcp"` уезжал в
		// transport.type дословно. Санитайзер снимал такой транспорт правилом
		// enum — МОЛЧА, — и узел выходил рабочим plain-TCP: сервер, который
		// ждёт mKCP, такое соединение не примет, а человек не получал ни кода,
		// ни причины. Это худший вид расхождения — молчаливая подмена узла, и
		// объявленное `on_invalid: {action: drop, code: transport_unsupported}`
		// (Q133-17, M-01) стояло в реестре ровно против него.
		//
		// `drop` у СЕЛЕКТОРА снимает узел целиком, у обычной записи — только
		// своё поле: селектор строит ось, по которой гейтятся остальные записи
		// (`transport.type`), и «оси нет» значит, что узла нет. Действие
		// `keep` сохраняет прежнее поведение — вези как пришло.
		//
		// Промахом считается лишь значение, которого нет и в `allow`: таблица
		// перечисляет то, что ПЕРЕВОДИТСЯ («h2» → «http»), а имена, совпадающие
		// с каноном ядра («ws», «grpc»), проходят через неё как есть и промахом
		// не являются. Набор знаемых написаний объявляет реестр — тем же
		// приёмом, что `when.in` у селектора URI, — а не код движка.
		if !hit && !valueAllowed(p, v) && actionOf(p.OnInvalid) == "drop" {
			if code := codeOf(p.OnInvalid); code != "" {
				params := paramsOf(p.OnInvalid)
				if params == nil {
					params = map[string]string{}
				}
				if name := rejectValueParam(code); params[name] == "" {
					params[name] = val
				}
				st.notePath(code, val, params)
			}
			if p.Selector {
				st.dropCode = codeOf(p.OnInvalid)
				st.dropValue = val
			}
			return nil, true
		}
	}

	if p.List != nil {
		return st.buildList(p, v), false
	}

	if p.Type != "" {
		conv, drop := convertType(p.Type, v)
		if drop {
			// Тип не сошёлся — решает запись своим `on_invalid`, а не движок.
			//
			// `keep` означает «вези КАК ПРИШЛО»: годность значения судит
			// реестр на стадии санитайзера (body.fields), и привести его
			// здесь к типу значило бы вынести суждение раньше и молча. Так
			// объявлен min_idle_session у anytls: `abc` обязан доехать до
			// тела строкой и получить код anytls_min_idle_invalid от правила
			// min:0, а не исчезнуть на маппере.
			if actionOf(p.OnInvalid) == "keep" {
				if code := codeOf(p.OnInvalid); code != "" {
					st.note(code, paramsOf(p.OnInvalid))
				}
				return v, false
			}
			return nil, true
		}
		return conv, false
	}
	return v, false
}

// listSpecOf читает объявление списка у ГРУППЫ extract (карта из JSON).
func listSpecOf(t map[string]interface{}) *registry.ListSpec {
	raw, ok := t["list"].(map[string]interface{})
	if !ok {
		return nil
	}
	ls := &registry.ListSpec{}
	if s, ok := raw["sep"].(string); ok {
		ls.Sep = s
	}
	if s, ok := raw["item"].(string); ok {
		ls.Item = s
	}
	return ls
}

// applySplitInto раскладывает список по путям тела: каждый путь объявляет
// условие на ЭЛЕМЕНТ и то, какой из подошедших берётся.
//
// Условие — по элементу (`when.item`), а не по телу: тела на этот момент
// ещё нет, и вопрос стоит о самом значении. `take: "first"` означает
// «первый подошедший»: у ядра поле одно на семейство, и второй адрес того
// же вида в тело не поместится.
func (st *execState) applySplitInto(e *Entry, src, raw, val string) {
	items := st.buildListWith(e.Param.List, e.Param.Normalize, val)
	// Пути перебираются в стабильном порядке имён. Порядок объявления здесь
	// НЕ нормативен, в отличие от порядка записей таблицы: пути split_into
	// независимы — каждый отбирает свои элементы по своему условию и пишет
	// в СВОЙ ключ тела, — и переставить их местами значит получить то же
	// тело. Сортировка нужна только чтобы трасса не плясала между запусками.
	paths := make([]string, 0, len(e.Param.SplitInto))
	for k := range e.Param.SplitInto {
		paths = append(paths, k)
	}
	sort.Strings(paths)
	for _, path := range paths {
		spec, _ := e.Param.SplitInto[path].(map[string]interface{})
		if spec == nil {
			continue
		}
		cond, _ := mapOf(spec["when"])["item"].(map[string]interface{})
		for _, it := range items {
			item := toString(it)
			if item == "" || !itemMatches(cond, item) {
				continue
			}
			st.write(e.Name+"."+path, src, raw, item, path, e.Param.Priority, e.Decl, "")
			if take, _ := spec["take"].(string); take == "" || take == "first" {
				break
			}
		}
	}
}

// itemMatches проверяет условие на элементе: matches / not_matches.
func itemMatches(cond map[string]interface{}, item string) bool {
	if len(cond) == 0 {
		return true
	}
	if re, _ := cond["matches"].(string); re != "" {
		rx, err := compileShared(re)
		if err != nil || !rx.MatchString(item) {
			return false
		}
	}
	if re, _ := cond["not_matches"].(string); re != "" {
		rx, err := compileShared(re)
		if err != nil || rx.MatchString(item) {
			return false
		}
	}
	return true
}

// buildList режет значение по разделителю, обрезая края элементов.
func (st *execState) buildList(p *registry.Param, v string) []interface{} {
	return st.buildListWith(p.List, p.Normalize, v)
}

// buildListWith — то же для объявления, пришедшего не от записи, а от
// группы extract.
func (st *execState) buildListWith(ls *registry.ListSpec, normalize, v string) []interface{} {
	p := &registry.Param{List: ls, Normalize: normalize}
	return st.buildListInner(p, v)
}

func (st *execState) buildListInner(p *registry.Param, v string) []interface{} {
	sep := p.List.Sep
	if sep == "" {
		sep = ","
	}
	parts := strings.Split(v, sep)
	out := make([]interface{}, 0, len(parts))
	for _, item := range parts {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if p.Normalize != "" {
			item = normalizeValue(p.Normalize, item)
		}
		if set, ok := p.List.ItemMap[item]; ok {
			for _, s := range set {
				out = append(out, s)
			}
			continue
		}
		if p.List.Item != "" {
			conv, drop := convertType(p.List.Item, item)
			if drop {
				continue
			}
			out = append(out, conv)
			continue
		}
		out = append(out, item)
	}
	return out
}

// asValueList приводит значение тела к списку элементов, если оно список.
func asValueList(v interface{}) ([]interface{}, bool) {
	switch t := v.(type) {
	case []interface{}:
		return t, true
	case []string:
		out := make([]interface{}, 0, len(t))
		for _, s := range t {
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// substitute разрешает плейсхолдеры значения записи (Param.Substitute).
//
// Значение режется по sep, каждый элемент обрезается; элемент, равный
// плейсхолдеру, заменяется значением своего источника, а при пустом или
// отсутствующем источнике снимается. Значение без единого плейсхолдера
// возвращается как есть — написание автора не переписывается. Второй
// результат false — не осталось ни одного элемента.
func (st *execState) substitute(spec *registry.Substitute, raw string) (string, bool) {
	if len(spec.Tokens) == 0 {
		return raw, true
	}
	sep := spec.Sep
	if sep == "" {
		sep = ","
	}
	parts := strings.Split(raw, sep)
	hit := false
	for _, part := range parts {
		if _, ok := spec.Tokens[strings.TrimSpace(part)]; ok {
			hit = true
			break
		}
	}
	if !hit {
		return raw, true
	}
	join := spec.Join
	if join == "" {
		join = sep
	}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if source, ok := spec.Tokens[item]; ok {
			v, has := st.space.Lookup(st.substituteBase(source))
			item = strings.TrimSpace(v)
			if !has || item == "" {
				continue
			}
		}
		if item == "" {
			continue
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return "", false
	}
	return strings.Join(out, join), true
}

// --- общие преобразования значений ---

// applyValueMapCase — то же с явным указанием, значим ли регистр.
//
// Регистронезависимое попадание — общее правило (живые списки шлют
// `security=NONE`), но там, где ядро сравнивает литерал точно, оно молча
// проглатывает негодное значение: `encryption=None` у vless обязано доехать
// до тела и быть отвергнутым, а не стать «слоя нет».
func applyValueMapCase(vm map[string]interface{}, v string, fold bool) (string, bool, bool) {
	// $ref — именованная таблица общих блоков, разрешённая при сборке плана.
	if ref, ok := vm["$ref"].(string); ok {
		resolved := lookupNamedValueMap(ref)
		if resolved == nil {
			return v, false, false
		}
		vm = resolved
	}
	if raw, ok := vm["prefix"].(map[string]interface{}); ok {
		key := strings.ToLower(v)
		if strip, ok := vm["strip"].([]interface{}); ok {
			for _, s := range strip {
				if ss, ok := s.(string); ok {
					key = strings.ReplaceAll(key, ss, "")
				}
			}
		}
		prefixes := make([]string, 0, len(raw))
		for k := range raw {
			prefixes = append(prefixes, k)
		}
		// Длинный префикс раньше короткого: "hellorandomized" не должен
		// проиграть "hellorandom".
		sort.Slice(prefixes, func(i, j int) bool { return len(prefixes[i]) > len(prefixes[j]) })
		for _, p := range prefixes {
			if strings.HasPrefix(key, p) {
				s, _ := raw[p].(string)
				return s, true, false
			}
		}
		return v, false, false
	}

	if mapped, ok := vm[v]; ok {
		if mapped == nil {
			return "", true, true
		}
		return toString(mapped), true, false
	}
	if !fold {
		return v, false, false
	}
	// Регистронезависимое попадание.
	low := strings.ToLower(v)
	for k, mapped := range vm {
		if strings.ToLower(k) == low {
			if mapped == nil {
				return "", true, true
			}
			return toString(mapped), true, false
		}
	}
	return v, false, false
}

// convertType приводит значение к объявленному типу. Второе возвращаемое —
// «значения нет» (негодная форма).
func convertType(typ, v string) (interface{}, bool) {
	switch typ {
	case "", "string":
		return v, false
	case "int":
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, true
		}
		return n, false
	case "bool", "bool_spelled":
		if !flagTrue(v) {
			return nil, true
		}
		return true, false
	case "duration":
		// Форма записи — работа маппера; годность судит реестр. Поэтому
		// значение едет строкой как есть: приведение к числу здесь означало
		// бы суждение о том, что ядро считает валидной длительностью.
		return v, false
	default:
		return v, false
	}
}

// flagTrue — одно правило истинности на все булевы параметры всех схем.
func flagTrue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// normalizeValue — объявленные нормализации формы значения.
func normalizeValue(kind, v string) string {
	switch kind {
	case "trim":
		return strings.TrimSpace(v)
	case "trim_lower":
		return strings.ToLower(strings.TrimSpace(v))
	case "strip_control":
		return stripControl(v)
	case "cidr_prefix":
		// Голый адрес получает префикс «весь хост»: ядро ждёт CIDR, а
		// подписки пишут и так, и так. /32 для IPv4, /128 для IPv6 —
		// семейство видно по двоеточию.
		t := strings.TrimSpace(v)
		if t == "" || strings.Contains(t, "/") {
			return v
		}
		if strings.Contains(t, ":") {
			return t + "/128"
		}
		return t + "/32"
	case "optional_upper":
		// Имя из словаря в верхнем регистре; ведущий `?` («если умеешь») —
		// пометка списка, а не часть имени.
		return strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(v), "?"))
	case "hex_compact":
		// Отпечаток без двоеточий, нижним регистром.
		return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), ":", ""))
	case "hex_sha256_base64":
		// SHA-256 в hex (двоеточия допустимы) → base64. Прочее остаётся как
		// пришло: годность судит правило поля тела.
		raw, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(v), ":", ""))
		if err != nil || len(raw) != sha256.Size {
			return v
		}
		return base64.StdEncoding.EncodeToString(raw)
	case "cidr_netmask":
		return cidrFromNetmask(v)
	case "cidr_ifconfig":
		return cidrFromIfconfig(v)
	case "port_range_spec":
		// Диапазон портов ссылки → форма ядра. Ссылка пишет дефисом
		// (`20000-30000`, конвенция hysteria2), ядро ждёт ДВОЕТОЧИЕ и на
		// дефисе валит весь конфиг («bad port range»). Одиночный порт
		// становится парой N:N — для ядра это и есть «ровно этот порт».
		//
		// Перевод диалекта, а не суждение: мусор уезжает как есть и его
		// судит санитайзер.
		t := strings.TrimSpace(v)
		if t == "" {
			return v
		}
		t = strings.ReplaceAll(t, "-", ":")
		if !strings.Contains(t, ":") {
			t = t + ":" + t
		}
		return t
	case "bandwidth_mbps":
		// Полоса с ЕДИНИЦЕЙ ИЗМЕРЕНИЯ → число мегабит. Форки Xray пишут её
		// строкой («100mbps», «300 Mbps», «1gbps»), а поле ядра — целое
		// в мегабитах: `type: int` на такой строке давал отсутствие значения,
		// и полоса терялась МОЛЧА на обеих сторонах
		// (contract/registry/protocols/hysteria2.json, up_mbps/down_mbps).
		//
		// Перевод написания диалекта, а не суждение о величине: годность
		// результата по-прежнему судит `type: int` и правило поля тела.
		// Неизвестный суффикс значения не даёт — такую строку мы не понимаем,
		// и выдумывать за автора нельзя.
		return normalizeBandwidthMbps(v)
	case "duration_bare_seconds":
		// Голое число — это СЕКУНДЫ: живая конвенция панелей
		// (`idle_session_timeout=30`), а ядро ждёт единицу измерения и на
		// голом числе валит весь конфиг. Значение с уже написанной единицей
		// не трогаем: это перевод диалекта, а не нормализация величины.
		t := strings.TrimSpace(v)
		if t == "" {
			return v
		}
		for i := 0; i < len(t); i++ {
			if t[i] < '0' || t[i] > '9' {
				return v
			}
		}
		return t + "s"
	}
	return v
}

// normalizeBandwidthMbps приводит полосу с суффиксом к целому числу мегабит.
//
// Порядок проверки суффиксов от ДЛИННОГО к короткому: «mbps» обязан выиграть
// у «bps», иначе «100mbps» прочиталось бы как сто бит. Дробная часть после
// пересчёта отбрасывается вниз — поле ядра целое, а округление вверх
// обещало бы полосу, которой сервер не давал.
func normalizeBandwidthMbps(v string) string {
	t := strings.ToLower(strings.TrimSpace(v))
	if t == "" {
		return v
	}
	// Голое число уже в мегабитах — не трогаем (и не переписываем написание).
	if _, err := strconv.ParseFloat(t, 64); err == nil {
		return v
	}
	// Множитель к мегабитам. «mbit/s» и «mbit» — те же мегабиты другим
	// написанием; «m»/«k»/«g» в одиночку двусмысленны и не принимаются.
	units := []struct {
		suffix string
		mul    float64
	}{
		{"mbit/s", 1},
		{"mbit", 1},
		{"gbit/s", 1000},
		{"gbit", 1000},
		{"kbit/s", 1.0 / 1000},
		{"kbit", 1.0 / 1000},
		{"mbps", 1},
		{"gbps", 1000},
		{"kbps", 1.0 / 1000},
		{"bps", 1.0 / 1000000},
	}
	for _, u := range units {
		if !strings.HasSuffix(t, u.suffix) {
			continue
		}
		num := strings.TrimSpace(strings.TrimSuffix(t, u.suffix))
		f, err := strconv.ParseFloat(num, 64)
		if err != nil || f < 0 {
			return v
		}
		return strconv.FormatInt(int64(f*u.mul), 10)
	}
	// Суффикс не опознан — значение уезжает как есть, и его судит `type`.
	return v
}

// cidrFromIfconfig — «свой адрес, маска либо адрес другой стороны» в запись
// CIDR своего адреса: второе слово — маска, когда это непрерывная маска
// (255.…), иначе сторона точка-точка, и префикс — один адрес.
func cidrFromIfconfig(v string) string {
	words := strings.Fields(v)
	if len(words) == 0 {
		return ""
	}
	addr, err := netip.ParseAddr(words[0])
	if err != nil {
		return ""
	}
	bits := addr.BitLen()
	if len(words) > 1 && addr.Is4() && strings.HasPrefix(words[1], "255.") {
		if mask, err := netip.ParseAddr(words[1]); err == nil && mask.Is4() {
			m := mask.As4()
			if ones, size := net.IPMask(m[:]).Size(); size != 0 {
				bits = ones
			}
		}
	}
	return netip.PrefixFrom(addr, bits).String()
}

// cidrFromNetmask — «сеть [маска] [шлюз …]» в запись CIDR. Маска —
// четвёрка десятичных чисел с непрерывными единицами; без маски — один
// адрес; запись, уже несущая `/`, остаётся. Пусто — сеть не адрес, маска
// негодна либо шлюзом назван путь мимо туннеля (`net_gateway`,
// `net_gateway_ipv6`):
// такая строка маршрутом в туннель не является.
func cidrFromNetmask(v string) string {
	words := strings.Fields(v)
	if len(words) == 0 {
		return ""
	}
	for _, w := range words[1:] {
		if w == "net_gateway" || w == "net_gateway_ipv6" {
			return ""
		}
	}
	if strings.Contains(words[0], "/") {
		p, err := netip.ParsePrefix(words[0])
		if err != nil {
			return ""
		}
		return p.Masked().String()
	}
	addr, err := netip.ParseAddr(words[0])
	if err != nil {
		return ""
	}
	bits := addr.BitLen()
	if len(words) > 1 && addr.Is4() && words[1] != "default" {
		mask, err := netip.ParseAddr(words[1])
		if err != nil || !mask.Is4() {
			return ""
		}
		m := mask.As4()
		ones, size := net.IPMask(m[:]).Size()
		if size == 0 {
			return ""
		}
		bits = ones
	}
	return netip.PrefixFrom(addr, bits).Masked().String()
}

// stripControl снимает C0-управляющие и DEL, оставляя tab/CR/LF.
//
// Невалидный UTF-8 не выбрасывается, а заменяется U+FFFD (контракт 1.1.74,
// MAPPER_ENGINE §1): битый байт в метке — след мусора (cp1251 от
// агрегатора), и молча склеивать соседние куски имени нельзя — место
// повреждения должно остаться видно.
func stripControl(s string) string {
	if s == "" {
		return s
	}
	s = strings.ToValidUTF8(s, "\uFFFD")
	var b strings.Builder
	for _, r := range s {
		if r == '\t' || r == '\n' || r == '\r' {
			b.WriteRune(r)
			continue
		}
		if r <= 0x1F || r == 0x7F {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// decodePasses выполняет дополнительные проходы percent-декода.
//
// Режима у прохода нет: разницу «путь против query» несёт не он, а
// `plus_literal` — percent-декод к `+` не прикасается вовсе, и решение о
// знаке принимается ОДИН раз, декодером формы (см. plusLiteralFor).
func decodePasses(v string, n int, untilStable bool, max int) string {
	if untilStable {
		if max <= 0 {
			max = 16
		}
		for i := 0; i < max; i++ {
			next := decodeOnce(v)
			if next == v {
				return v
			}
			v = next
		}
		return v
	}
	for i := 0; i < n; i++ {
		v = decodeOnce(v)
	}
	return v
}

// decodeOnce — один проход percent-декода.
func decodeOnce(v string) string {
	dec, err := percentUnescape(v)
	if err != nil {
		return v
	}
	return dec
}

// percentUnescape — percent-декод, НЕ трогающий `+` (путь и query решают о нём
// сами). Битая последовательность оставляется как есть: она законна в живых
// подписках, и ронять из-за неё узел нельзя.
func percentUnescape(s string) (string, error) {
	if !strings.Contains(s, "%") {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+2 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		hi, ok1 := unhex(s[i+1])
		lo, ok2 := unhex(s[i+2])
		if !ok1 || !ok2 {
			b.WriteByte(s[i])
			continue
		}
		b.WriteByte(hi<<4 | lo)
		i += 2
	}
	return b.String(), nil
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// --- пути тела ---

// normalizeNumber приводит ЦЕЛОЕ число из JSON к int.
//
// Значения `defaults`, `sets` и `scheme_sets` приезжают из реестра через
// encoding/json, а он делает из любого числа float64. В теле узла это мина:
// `json.Marshal` печатает float64 так же, как int, поэтому канон сверки и
// корпус разницы не видят, — а код, читающий тело ассертом `.(int)`, молча
// получает ноль. Ровно так у hysteria v1 терялись up_mbps и server_ports, и
// ядро не стартовало (память проекта json-map-type-assert-trap).
//
// Дробное число остаётся float64: превращать 1.5 в 1 значило бы судить
// значение, а маппер значений не судит.
func normalizeNumber(v interface{}) interface{} {
	f, ok := v.(float64)
	if !ok {
		return v
	}
	if f != float64(int64(f)) {
		return v
	}
	// Диапазон int на 32-битных сборках уже int64 — значение, не влезающее в
	// int, оставляем как есть: порча тихим переполнением хуже float64.
	n := int64(f)
	if int64(int(n)) != n {
		return v
	}
	return int(n)
}

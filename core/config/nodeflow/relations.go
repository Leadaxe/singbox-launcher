package nodeflow

// Связи полей: порядок, соседство, диапазоны, условия и чтение уже
// очищенного тела.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
)

// relations исполняет связи МЕЖДУ НЕСКОЛЬКИМИ полями тела (Relation2).
//
// Неизвестный вид связи пропускается молча: реестр вправе уехать вперёд
// кода, и правило, которого исполнитель ещё не знает, не должно ронять узлы.
func (s *sanitizer) relations(rels []registry.Relation2) {
	for i := range rels {
		switch rels[i].Kind {
		case "ranges_disjoint":
			s.rangesDisjoint(&rels[i])
		case "cooccurrence":
			s.cooccurrence(&rels[i])
		case "ordered":
			s.ordered(&rels[i])
		}
	}
}

// ordered — значения перечисленных полей обязаны идти по НЕУБЫВАНИЮ
// (контракт 1.1.63): paths[i] ≤ paths[i+1].
//
// Свойство ПАРЫ, а не одного поля: у AmneziaWG jmin > jmax ядро отвергает
// endpoint целиком («jmin (N) must be <= jmax (M)», sing-box-lx
// transport/wireguard/device_awg.go validateJunk) — без проверки падает ВЕСЬ
// конфиг. Какое из двух чисел ошибочно, по телу не понять, поэтому связь не
// назначает виноватого: действие `drop` снимает ВСЕ участвующие поля пары,
// `drop_node` — узел, `warn` только сообщает.
//
// Читается только ЧИСТАЯ карта, как у rangesDisjoint: поле, снятое своим
// правилом, в тело не поедет, и судить порядок по нему нельзя. Участник,
// которого в теле нет, пару не образует — «одно поле без соседа» судят
// requires/conflicts самих полей. Значение-диапазон сравнивается границами:
// верхняя граница левого не выше нижней границы правого.
func (s *sanitizer) ordered(rel *registry.Relation2) {
	type bound struct {
		path   string
		lo, hi float64
	}
	present := make([]bound, 0, len(rel.Paths))
	for _, p := range rel.Paths {
		v, ok := lookupPath(s.cleanRoot, strings.Split(p, "."))
		if !ok {
			continue
		}
		lo, hi, parsed := rangeBounds(v)
		if !parsed {
			continue
		}
		present = append(present, bound{path: p, lo: lo, hi: hi})
	}
	for i := 0; i+1 < len(present); i++ {
		a, b := present[i], present[i+1]
		if a.hi <= b.lo {
			continue
		}
		v, _ := lookupPath(s.cleanRoot, strings.Split(a.path, "."))
		w, _ := lookupPath(s.cleanRoot, strings.Split(b.path, "."))
		params := map[string]string{
			"a": a.path, "b": b.path,
			"value": displayValue(v), "with": displayValue(w),
		}
		switch rel.Action {
		case "drop_node":
			s.dropNode(rel.Code, a.path, nil, false, params)
		case "drop":
			s.warn(rel.Code, a.path, nil, false, params)
			for _, p := range present {
				parts := strings.Split(p.path, ".")
				deleteClean(s.cleanRoot, parts)
				s.dropped[p.path] = true
			}
		default:
			s.warn(rel.Code, a.path, nil, false, params)
		}
		return
	}
}

// deleteClean снимает путь из чистой карты (родителей не трогает).
func deleteClean(m map[string]interface{}, parts []string) {
	if len(parts) == 0 {
		return
	}
	cur := m
	for _, p := range parts[:len(parts)-1] {
		next, ok := cur[p].(map[string]interface{})
		if !ok {
			return
		}
		cur = next
	}
	delete(cur, parts[len(parts)-1])
}

// cooccurrence — сочетание полей, о котором человеку стоит знать.
//
// Отличие от rangesDisjoint: тот судит набор по ОДНОМУ свойству (попарная
// непересекаемость), этот — по разнородному условию `when` над разными
// полями. У AmneziaWG 3.x это `random_trailers` вместе с широким диапазоном
// magic-заголовков: ни одно из полей не битое, менять нечего, узел живёт —
// сообщается лишь цена сочетания (сервер референсной реализации принимает
// часть исходящих пакетов за хендшейки и отбрасывает их).
//
// Условие читается по ЧИСТОЙ карте: поле, снятое санитайзером за негодное
// значение, в тело не поедет, и судить по нему сочетание значило бы винить
// настройку, которой не будет (тот же довод, что у rangesDisjoint).
func (s *sanitizer) cooccurrence(rel *registry.Relation2) {
	if len(rel.When) == 0 {
		// Связь без условия сработала бы на каждом узле, где поля просто
		// есть. Это заведомо не то, что имел в виду реестр, — молчим.
		return
	}
	for key, want := range rel.When {
		if !s.relationWhenHolds(key, want) {
			return
		}
	}
	if rel.Action == "drop_node" {
		s.dropNode(rel.Code, rel.Paths[0], nil, false, nil)
		return
	}
	s.warn(rel.Code, rel.Paths[0], nil, false, nil)
}

// relationWhenHolds — одно звено условия связи.
//
// Служебный оператор отличается ведущим `$` и потому с путём тела не
// сталкивается. Неизвестный оператор считается НЕвыполненным: реестр вправе
// уехать вперёд кода, и правило, которого исполнитель не знает, не должно
// ставить код наугад.
func (s *sanitizer) relationWhenHolds(key string, want interface{}) bool {
	if strings.HasPrefix(key, "$") {
		if key == "$range_width" {
			return s.rangeWidthHolds(want)
		}
		return false
	}
	v, ok := lookupPath(s.cleanRoot, strings.Split(key, "."))
	if !ok {
		return false
	}
	// Сравнение по печатной форме скаляра, как в absent_when: тело приезжает
	// и из JSON, и от маппера, где булев флаг бывает строкой.
	return fmt.Sprintf("%v", v) == fmt.Sprintf("%v", want)
}

// rangeWidthHolds — `{paths: [...], gt: N}`: ХОТЯ БЫ у одного из полей
// значение записано диапазоном «lo-hi» и hi-lo > N.
//
// Поле-ЧИСЛО ширины не имеет и условие не выполняет: у AmneziaWG одиночный
// magic-заголовок — это ровно одно значение, и ложных срабатываний
// классификатора он не даёт.
func (s *sanitizer) rangeWidthHolds(want interface{}) bool {
	spec, ok := want.(map[string]interface{})
	if !ok {
		return false
	}
	gt, ok := numericValue(spec["gt"])
	if !ok {
		return false
	}
	paths, ok := spec["paths"].([]interface{})
	if !ok {
		return false
	}
	for _, p := range paths {
		name, ok := p.(string)
		if !ok {
			continue
		}
		v, ok := lookupPath(s.cleanRoot, strings.Split(name, "."))
		if !ok {
			continue
		}
		// Диапазоном считается только запись «lo-hi»: rangeBounds отдаёт
		// lo==hi и для одиночного числа, а у него ширины нет.
		str, isStr := v.(string)
		if !isStr || !strings.Contains(str, "-") {
			continue
		}
		lo, hi, parsed := rangeBounds(v)
		if !parsed || hi < lo {
			continue
		}
		if hi-lo > gt {
			return true
		}
	}
	return false
}

// rangesDisjoint — попарно непересекающиеся диапазоны перечисленных полей.
//
// Смысл у AmneziaWG: h1..h4 — это magic-заголовки, по которым ядро РАЗЛИЧАЕТ
// типы сообщений. Пересечение двух диапазонов оставляет его без способа
// различать, и оно отвергает endpoint на конфигурировании устройства
// («headers must not overlap», submodules/wireguard-go/device/uapi.go) — то
// есть падает ВЕСЬ конфиг, а не один узел.
//
// Незаданное поле участвует своим дефолтом ядра (h1=1 … h4=4): «ключа нет»
// здесь не значит «участника нет», иначе h1=2 рядом с незаданным h2 прошло бы
// проверку и уронило конфиг на старте.
func (s *sanitizer) rangesDisjoint(rel *registry.Relation2) {
	type span struct {
		name   string
		lo, hi float64
		known  bool
	}
	spans := make([]span, 0, len(rel.Paths))
	for i, p := range rel.Paths {
		sp := span{name: p}
		if i < len(rel.Defaults) {
			sp.lo, sp.hi, sp.known = rel.Defaults[i], rel.Defaults[i], true
		}
		// Читаем ТОЛЬКО чистую карту. Заглядывать в исходную тут нельзя:
		// поле, которое санитайзер уже снял за негодное значение, в тело не
		// поедет, и ядро прочтёт вместо него свой дефолт. Пока связь читала
		// исходник, снятый h1=«1-4294967296» продолжал «пересекаться» с
		// соседями и хоронил узел кодом awg_headers_overlap вместо честного
		// awg_header_invalid на самом поле — вина уезжала не на того.
		parts := strings.Split(p, ".")
		if v, ok := lookupPath(s.cleanRoot, parts); ok {
			if lo, hi, parsed := rangeBounds(v); parsed {
				sp.lo, sp.hi, sp.known = lo, hi, true
			}
		}
		if sp.known {
			spans = append(spans, sp)
		}
	}
	for i := 0; i < len(spans); i++ {
		for j := i + 1; j < len(spans); j++ {
			if spans[i].lo > spans[j].hi || spans[j].lo > spans[i].hi {
				continue
			}
			params := map[string]string{"a": spans[i].name, "b": spans[j].name}
			if rel.Action == "drop_node" {
				s.dropNode(rel.Code, spans[i].name, nil, false, params)
			} else {
				s.warn(rel.Code, spans[i].name, nil, false, params)
			}
			return
		}
	}
}

// hardOverlap — пересечение диапазонов в готовом теле, с которым ядро не
// запустит весь конфиг; nil — нет.
func hardOverlap(reg *registry.Registry, relations []registry.Relation2, body map[string]interface{}) *Warning {
	for i := range relations {
		rel := &relations[i]
		if rel.Kind != "ranges_disjoint" || rel.Action != "drop_node" || !rel.CoreRejects {
			continue
		}
		set := false
		for _, p := range rel.Paths {
			_, ok := lookupPath(body, strings.Split(p, "."))
			set = set || ok
		}
		if !set {
			continue
		}
		s := &sanitizer{reg: reg, seen: map[string]bool{}, srcRoot: body, cleanRoot: body}
		if s.rangesDisjoint(rel); s.res.Drop != nil {
			return s.res.Drop
		}
	}
	return nil
}

// rangeBounds — границы значения типа awg_range: число даёт [n,n], строка
// "lo-hi" — свои границы, голое число строкой — [n,n].
func rangeBounds(v interface{}) (float64, float64, bool) {
	if n, ok := numericValue(v); ok {
		return n, n, true
	}
	str, ok := v.(string)
	if !ok {
		return 0, 0, false
	}
	str = strings.TrimSpace(str)
	loStr, hiStr, isRange := strings.Cut(str, "-")
	if !isRange {
		n, err := strconv.ParseFloat(str, 64)
		if err != nil {
			return 0, 0, false
		}
		return n, n, true
	}
	lo, errLo := strconv.ParseFloat(strings.TrimSpace(loStr), 64)
	hi, errHi := strconv.ParseFloat(strings.TrimSpace(hiStr), 64)
	if errLo != nil || errHi != nil {
		return 0, 0, false
	}
	if hi < lo {
		lo, hi = hi, lo
	}
	return lo, hi, true
}

// sourceExcepted — входит ли текущий вход в список исключений правила.
//
// Пустой вход («неизвестно, откуда тело») исключением НЕ считается: молчать
// про завышенный MTU только потому, что вход не назвали, значит терять
// правило на каждом месте, куда его забыли протянуть.
func (s *sanitizer) sourceExcepted(sources []string) bool {
	if s.source == "" {
		return false
	}
	for _, src := range sources {
		if src == s.source {
			return true
		}
	}
	return false
}

// conditionHolds — выполнено ли условие применимости правила.
//
// nil-условие = правило безусловно (так работает default_when у hysteria
// up_mbps). `any_set` — задан любой из перечисленных КЛЮЧЕЙ; пути читаются от
// КОРНЯ тела, как и у conflicts/requires.
//
// Считается НАЛИЧИЕ ключа, а не непустота значения (в отличие от
// conflicts/requires, где ядро судит по значению). Разница не косметическая:
// `jc: 0` — законная запись «мусорные пакеты выключены» у настоящего
// AmneziaWG-узла (кейс корпуса awg_jc_zero_explicit), и прочитать её как
// «поля нет» значило бы снять с такого узла потолок MTU и вернуть ему ровно
// ту тихую поломку, от которой правило заведено.
func (s *sanitizer) conditionHolds(c *registry.Condition) bool {
	if c == nil {
		return true
	}
	// Предикаты по значению путей (Condition.Values) — И между собой и И с
	// ветками ниже: правило «дописать mode=packet-up» действует только при
	// uplink_data_placement ∈ {header, cookie}.
	for path, want := range c.Values {
		if !s.valuePredicateHolds(path, want) {
			return false
		}
	}
	if len(c.AnySet) == 0 && len(c.SourceKind) == 0 {
		return true
	}
	// Род узла объявил ВХОД, и это ИЛИ-ветка условия, а не отдельное правило:
	// ссылка `awg://` с негодными awg-значениями оставляет тело, неотличимое
	// от обычного WireGuard, и any_set по телу здесь бессилен по построению.
	// Пустой род (вход `singbox`, старое состояние) ветку просто не проходит —
	// решает парный any_set ниже.
	if s.kind != "" {
		for _, k := range c.SourceKind {
			if k == s.kind {
				return true
			}
		}
	}
	for _, p := range c.AnySet {
		if s.gone(p) {
			// Поле снято запретом по схеме либо лежит в объекте, который
			// реестр объявил незаданным, — для условий его нет.
			continue
		}
		parts := strings.Split(p, ".")
		if _, ok := s.lookupClean(parts); ok {
			return true
		}
		if s.final {
			continue
		}
		if v, ok := lookupPath(s.srcRoot, parts); ok {
			// Пустая строка — не значение, а «не задано» (omitAsUnset):
			// `uplink_data_placement: ""` не должен будить default_when у
			// mode. Число 0 остаётся значением (jc: 0).
			if str, isStr := v.(string); isStr && str == "" {
				continue
			}
			return true
		}
	}
	return false
}

// valuePredicateHolds — предикат по значению пути (Condition.Values):
// скаляр = равенство по печатной форме, объект = оператор `in` / `not_in`
// (грамматика `when` маппера). Значение берётся из чистой карты, включая
// объект, обход которого ещё идёт, иначе из исходной; снятое поле и пустая
// строка — «не задано»: `in` ложен, `not_in` истинен, равенство ложно.
func (s *sanitizer) valuePredicateHolds(path string, want interface{}) bool {
	// «Любой элемент массива» (контракт 1.1.251): `servers[].network`.
	if head, tail, ok := strings.Cut(path, "[]."); ok {
		return s.anyItemHolds(head, tail, want)
	}
	var got interface{}
	present := false
	if !s.gone(path) {
		parts := strings.Split(path, ".")
		if v, ok := s.lookupClean(parts); ok {
			got, present = v, true
		} else if s.final {
			// Суд по готовому телу: чего нет в чистой карте, того нет.
		} else if v, ok := lookupPath(s.srcRoot, parts); ok {
			got, present = v, true
		}
		if str, isStr := got.(string); present && isStr && str == "" {
			present = false
		}
	}
	if op, ok := want.(map[string]interface{}); ok {
		if list, ok := op["in"].([]interface{}); ok {
			return present && inValues(list, got)
		}
		if list, ok := op["not_in"].([]interface{}); ok {
			return !present || !inValues(list, got)
		}
		if pattern, ok := op["matches"].(string); ok {
			re, err := regexp.Compile(pattern)
			return err == nil && present && re.MatchString(fmt.Sprintf("%v", got))
		}
		if pattern, ok := op["not_matches"].(string); ok {
			return !present || registry.NoneMatches(pattern, got)
		}
		// Неизвестный оператор — реестр вправе уехать вперёд кода; правило
		// с опечаткой не должно ронять узлы.
		return false
	}
	return present && sameValue(want, got)
}

// numericValue — число из приведённого значения, если оно число.
func numericValue(v interface{}) (float64, bool) {
	switch vv := v.(type) {
	case int:
		return float64(vv), true
	case int64:
		return float64(vv), true
	case float64:
		return vv, true
	}
	return 0, false
}

// relationsOK проверяет conflicts / requires.
//
// Конфликт снимает ТЕКУЩЕЕ поле (младшее по order): к моменту проверки
// старший сосед уже прошёл обход и лежит в clean.
func (s *sanitizer) relationsOK(path, prefix string, f *registry.Field) bool {
	for _, c := range f.Conflicts {
		if c.With == "" || !s.conditionHolds(c.When) {
			continue
		}
		if !s.pathPresent(c.With, prefix) || s.anyPresent(c.UnlessSet, prefix) {
			continue
		}
		s.warn(codeOr(c.Code, "field_conflict"), path, nil, false,
			map[string]string{"path": path, "with": c.With})
		return false
	}
	for _, rq := range f.Requires {
		// `when` связи: требование действует только при условии — у
		// uplink_data_placement mode=packet-up нужен лишь header/cookie.
		if rq.Path == "" || s.anyPresent(rq.UnlessSet, prefix) || !s.conditionHolds(rq.When) {
			continue
		}
		if rq.Equals != nil {
			// Требование по ЗНАЧЕНИЮ соседа: поле осмыслено только при
			// таком-то варианте (границы размера пакета — только у gecko).
			// Ядро лишнее поле молча игнорирует, но в теле узла оно ломает
			// сравнение с тем же узлом, пришедшим другим входом.
			if s.pathEquals(rq.Path, prefix, rq.Equals) {
				continue
			}
		} else if s.pathPresent(rq.Path, prefix) && !s.droppedByValue(rq.Path, prefix) {
			continue // сосед, снятый своим правилом значения, — не сосед
		}
		if rq.Set != nil && rq.Equals == nil && !s.schemeRemoved(rq.Path) {
			// `set`: требуемого соседа нет — поле остаётся, соседа
			// дописывает отложенное правило по готовому телу.
			s.deferImply(path, rq)
			continue
		}
		if s.doomedWith(rq.Path, prefix) {
			// Требуемый сосед — ОБЯЗАТЕЛЬНОЕ поле объекта, и его сняло своё
			// правило значения: объект уходит целиком (requiredFailed), и
			// поле уходит вместе с ним. Второго кода не ставим: причину уже
			// назвал код на соседе (REALITY с негодным public_key — short_id
			// и key_share снимаются не сами, а всем блоком).
			return false
		}
		s.warn(codeOr(rq.Code, "field_requires"), path, nil, false,
			map[string]string{"path": path, "requires": rq.Path})
		return false
	}
	// Ветка forbidden_when снята вместе с атрибутом (контракт 1.1.4): его не
	// несло ни одно поле реестра и не знала схема. Обратная связь («поле
	// запрещено, когда сосед задан») выражается `conflicts` у того же поля.
	return true
}

// doomedWith — путь (от корня либо относительно текущего объекта) снят своим
// правилом значения (dropped) И был обязательным полем своего объекта, то
// есть объект, в котором он лежал, уже обречён (missingRequired).
func (s *sanitizer) doomedWith(path, prefix string) bool {
	for _, p := range relationPaths(path, prefix) {
		if !s.dropped[p] {
			continue
		}
		for _, m := range s.missingRequired {
			if m.Path == p {
				return true
			}
		}
	}
	return false
}

// droppedByValue — сосед уже обойдён и снят своим правилом значения.
func (s *sanitizer) droppedByValue(path, prefix string) bool {
	for _, p := range relationPaths(path, prefix) {
		if s.dropped[p] {
			return true
		}
	}
	return false
}

// relationPaths — чем путь связи может быть от корня тела (см. pathPresent).
func relationPaths(path, prefix string) []string {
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
	return candidates
}

// anyPresent — задан ли хоть один из путей (Relation.UnlessSet). Наличие
// судится тем же pathPresent, что и сама связь: непустое значение, не снятое
// схемой и не литерал-выключатель — `encryption: none` слоя не задаёт.
func (s *sanitizer) anyPresent(paths []string, prefix string) bool {
	for _, p := range paths {
		if p != "" && s.pathPresent(p, prefix) {
			return true
		}
	}
	return false
}

// pathPresent — есть ли по пути непустое значение.
//
// Путь реестра пишется от корня тела ("tls.reality.public_key"); ищем его в
// исходной карте и в уже собранной чистой (второе важно для requires: к
// моменту проверки старшее поле обхода уже приведено). Запасной вариант —
// путь относительно текущего объекта: так в реестре записаны связи внутри
// вариантов транспорта ("transport.xmux.max_connections" при обходе
// transport.xmux).
func (s *sanitizer) pathPresent(path, prefix string) bool {
	if s.lookupNonEmpty(path) {
		return true
	}
	if prefix != "" {
		// "transport.mode" при обходе внутри transport — тот же ключ.
		if i := strings.Index(path, "."); i >= 0 {
			head := path[:i]
			if head == prefix || strings.HasSuffix(prefix, "."+head) {
				return s.lookupNonEmpty(joinPath(prefix, path[i+1:]))
			}
		}
		return s.lookupNonEmpty(joinPath(prefix, path))
	}
	return false
}

// pathEquals — равно ли значение по пути ожидаемому.
//
// Читается из ЧИСТОЙ карты, если поле уже обошли, иначе из исходной: у
// дискриминатора объекта (obfs.type) обход идёт раньше зависимых полей, и
// его приведённое значение уже готово.
func (s *sanitizer) pathEquals(path, prefix string, want interface{}) bool {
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
			return sameValue(want, v)
		}
		if v, ok := lookupPath(s.srcRoot, parts); ok {
			return sameValue(want, v)
		}
	}
	return false
}

// lookupClean — значение по пути в ЧИСТОЙ карте: в собранной части
// (cleanRoot) либо в объекте, обход которого ещё идёт (building). Второе
// нужно связям и условиям между соседями одного вложенного объекта: сосед,
// приведённый или материализованный по ходу обхода, в cleanRoot появится
// только вместе со всем объектом.
func (s *sanitizer) lookupClean(parts []string) (interface{}, bool) {
	if v, ok := lookupPath(s.cleanRoot, parts); ok {
		return v, true
	}
	for i := len(parts) - 1; i > 0; i-- {
		if m, ok := s.building[strings.Join(parts[:i], ".")]; ok {
			return lookupPath(m, parts[i:])
		}
	}
	return nil, false
}

func (s *sanitizer) lookupNonEmpty(path string) bool {
	if s.gone(path) {
		// Поле снято запретом по схеме, своим правилом или объявлено
		// незаданным (`absent_when`) — для связей его нет.
		return false
	}
	parts := strings.Split(path, ".")
	set := func(v interface{}) bool {
		if !isEmptyValue(v) {
			return true
		}
		// Указательное поле ядра: 0 и false — тоже заданное значение.
		f, ok := s.reg.Field(s.scheme, path)
		return v != nil && ok && f.Tristate
	}
	if v, ok := s.lookupClean(parts); ok {
		return set(v)
	}
	if v, ok := lookupPath(s.srcRoot, parts); ok {
		return set(v)
	}
	return false
}

// gone — «для проверок наличия этого пути в теле нет».
//
// Три источника: поле, снятое запретом по схеме (`removed`), поле, снятое
// правилом значения или связи (`dropped`, контракт 1.1.63), и объект,
// объявленный незаданным правилом `absent_when` (`absent`). Объект забирает с
// собой и ВСЁ, что внутри: у выключенного блока `tls` пути
// `tls.reality.enabled` для связей не существует — иначе `tls.ech.enabled`
// продолжал бы конфликтовать с REALITY, которого в теле не будет.
//
// Префикс сверяется по сегменту пути, а не подстрокой: иначе `tls_fragment`
// исчезал бы вместе с `tls`.
func (s *sanitizer) gone(path string) bool {
	if s.removed[path] || s.absent[path] || s.dropped[path] {
		return true
	}
	for p := range s.absent {
		if strings.HasPrefix(path, p+".") {
			return true
		}
	}
	// Объект, снятый правилом целиком (obfs без обязательного типа), забирает
	// с собой всё, что внутри, — как и объект по absent_when.
	for p := range s.dropped {
		if strings.HasPrefix(path, p+".") {
			return true
		}
	}
	return false
}

func lookupPath(m map[string]interface{}, parts []string) (interface{}, bool) {
	cur := interface{}(m)
	for _, p := range parts {
		obj, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		cur, ok = obj[p]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// anyItemHolds — предикат держится хотя бы у одного объекта массива head.
func (s *sanitizer) anyItemHolds(head, tail string, want interface{}) bool {
	if s.gone(head) {
		return false
	}
	parts := strings.Split(head, ".")
	raw, ok := s.lookupClean(parts)
	if !ok && !s.final {
		raw, ok = lookupPath(s.srcRoot, parts)
	}
	list, isList := asSlice(raw)
	if !ok || !isList {
		return false
	}
	for _, item := range list {
		m, isObj := asObject(item)
		if !isObj {
			continue
		}
		got, present := lookupPath(m, strings.Split(tail, "."))
		if op, isOp := want.(map[string]interface{}); isOp {
			if in, hasIn := op["in"].([]interface{}); hasIn && present && inValues(in, got) {
				return true
			}
			continue
		}
		if present && sameValue(want, got) {
			return true
		}
	}
	return false
}

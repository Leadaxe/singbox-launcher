package nodeflow

import (
	"bytes"
	"encoding/json"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/locale"
)

// CoreInfo — ядро, под которое собирается config.json.
type CoreInfo struct {
	// Version — версия ядра форка, "1.14.1-lx.4"; пустая = гейт по версии
	// не применяется (не деградируем по догадке — та же политика, что у
	// проб возможностей ядра).
	Version string
	// GOOS — целевая ОС сборки; пустая = runtime.GOOS текущего процесса.
	GOOS string
	// Tags — теги сборки ядра (строка `Tags:` вывода `sing-box version`);
	// nil = теги неизвестны, гейт по тегу не применяется (та же политика:
	// не деградируем по догадке).
	Tags []string
	// TagIssues — тег в сборке есть, но возможность им не даётся: причина
	// по тегу (purego-сборка без библиотеки рядом с бинарём). Для гейта
	// такой тег равен отсутствующему, с этой причиной.
	TagIssues map[string]string
}

// CoreRefusal — почему узел этому ядру не по силам (контракт 1.1.60).
type CoreRefusal struct {
	// Code — код реестра из `on_core_unsupported.code`.
	Code string
	// Path — "" для протокола целиком, иначе путь поля тела
	// ("peers[].persistent_keepalive_interval").
	Path string
	// Reason — причина словами (лог сборки, отчёт, статус обновления).
	Reason string
	// Params — подстановки кода, когда о каждом узле говорит своя запись отчёта
	// (связь набора полей); nil — узлы считаются вместе.
	Params map[string]string
}

// NodeCoreRefusal — годится ли узел схемы scheme с телом body ядру core.
// Узел не годится, когда требование с `on_core_unsupported: drop_node` не
// выполнено: у тела протокола (`build_tag`/`min_core` схемы), у заданного
// поля (его `build_tag`/`min_core`) или у значения, записанного
// формой-диапазоном (`range_form`). Не годится и узел, которому ядро знает
// только новую форму, а ею его не выразить (`successor.on_unsupported`). nil —
// годится.
//
// Это узловой гейт: он выбрасывает узел целиком, до эмиссии. Полевой гейт
// (GateForCore) — другой класс: снимает ключ, узел остаётся.
func NodeCoreRefusal(scheme string, body map[string]interface{}, core CoreInfo) *CoreRefusal {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	schema, ok := reg.Body(scheme)
	if !ok {
		return nil
	}
	if dropsNode(schema.OnCoreUnsupported) {
		reason := core.unmet(schema.BuildTag, schema.MinCore, scheme)
		if reason == "" && schema.OnCoreUnsupported.UnknownVersion && strings.TrimSpace(core.Version) == "" {
			reason = locale.Tf("the version of the sing-box core is unknown, %s needs %s or newer", scheme, schema.MinCore)
		}
		if reason != "" {
			return &CoreRefusal{Code: schema.OnCoreUnsupported.Code, Reason: reason}
		}
	}
	if refusal := successorRefusal(schema.Successor, body, core.Version); refusal != nil {
		return refusal
	}
	// Связь, которую ядро проверяет при запуске, судится и на сборке (контракт
	// 1.1.271): тело могло быть записано раньше правила.
	if w := hardOverlap(reg, schema.Relations, body); w != nil {
		text := w.Code
		if _, t, ok := reg.WarningText(w.Code, locale.GetLang(), w.Params); ok {
			text = t
		}
		return &CoreRefusal{Code: w.Code, Path: w.Path, Reason: text, Params: w.Params}
	}
	var refusal *CoreRefusal
	reg.WalkPresent(scheme, body, func(path string, f *registry.Field, v interface{}) {
		if refusal != nil {
			return
		}
		what := scheme + "." + path
		if dropsNode(f.OnCoreUnsupported) {
			reason := core.unmet(f.BuildTag, f.MinCore, what)
			if reason == "" && strings.TrimSpace(core.Version) == "" && onlyInSuccessor(schema.Successor, f) {
				reason = locale.Tf("the version of the sing-box core is unknown, %s needs %s or newer", what, f.MinCore)
			}
			if reason != "" {
				refusal = &CoreRefusal{Code: f.OnCoreUnsupported.Code, Path: path, Reason: reason}
				return
			}
		}
		if rf := f.RangeForm; rf != nil && dropsNode(rf.OnCoreUnsupported) && registry.IsRangeValue(v) {
			if reason := core.unmet(rf.BuildTag, rf.MinCore, what+" as a range"); reason != "" {
				refusal = &CoreRefusal{Code: rf.OnCoreUnsupported.Code, Path: path, Reason: reason}
			}
		}
	})
	return refusal
}

// onlyInSuccessor — поле появилось в ядре не раньше новой формы узла, то есть
// старая форма его не знает (контракт 1.1.261). При неизвестной версии ядра
// сборка пишет старую форму, и такое поле отвергло бы весь конфиг.
func onlyInSuccessor(s *registry.Successor, f *registry.Field) bool {
	return s != nil && f.MinCore != "" && compareCoreVersions(f.MinCore, s.MinCore) >= 0
}

// newLine — первая сборка ядра с полями, которых может не знать ещё стоящее ядро:
// линия 1.15 и перенесённое из неё в 1.14 (отпечаток сертификата, контракт
// 1.1.302). Ядро неизвестной версии считается ядром старше неё: лишний ключ не
// даёт запуститься всему VPN.
const newLine = "1.14.12-lx.65"

// onlyInNewLine — поле знают только ядра новой линии, а узел без него работает.
func onlyInNewLine(f *registry.Field) bool {
	return f.MinCore != "" && !dropsNode(f.OnCoreUnsupported) && CoreAtLeast(f.MinCore, newLine)
}

func dropsNode(a *registry.OnCoreUnsupported) bool {
	return a != nil && a.Action == registry.CoreUnsupportedDropNode
}

// unmet — причина, по которой ядро не выполняет требование (тег сборки и
// минимальная версия), или "" — выполняет либо судить не по чему.
func (c CoreInfo) unmet(buildTag, minCore, what string) string {
	if buildTag != "" && c.Tags != nil {
		has := false
		for _, t := range c.Tags {
			if strings.TrimSpace(t) == buildTag {
				has = true
				break
			}
		}
		if !has {
			return locale.Tf("sing-box core is built without %s", buildTag)
		}
		if issue := c.TagIssues[buildTag]; issue != "" {
			return issue
		}
	}
	if minCore != "" && c.Version != "" && compareCoreVersions(c.Version, minCore) < 0 {
		return locale.Tf("sing-box core %s does not support %s (need %s or newer) — update the core on the Local tab", c.Version, what, minCore)
	}
	return ""
}

// GateForCore снимает из готового тела ключи, которых это ядро не знает
// (min_core выше его версии) или которые на этой ОС не работают (platform).
//
// Тело узла в state заморожено и от запущенного ядра не зависит — гейт живёт
// только на сборке (SPEC 131 §3.4). ⚠ на узле от него НЕ ставится: тело
// верное, ограничен рантайм; снятые пути возвращаются для WARN-строки в лог
// сборки.
func GateForCore(scheme string, body []byte, core CoreInfo) (out []byte, dropped []string, err error) {
	reg, err := registry.Get()
	if err != nil {
		return nil, nil, err
	}
	schema, ok := reg.Body(scheme)
	if !ok {
		return body, nil, nil
	}
	var m map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&m); err != nil {
		return nil, nil, err
	}
	if core.GOOS == "" {
		core.GOOS = runtime.GOOS
	}
	g := &gate{core: core, successor: schema.Successor}
	g.object("", schema.Order, schema.Fields, m)
	if len(g.dropped) == 0 {
		return body, nil, nil
	}
	// Пересобираем ИСХОДНОЕ тело без снятых путей, а не эмитим карту заново
	// по схеме: в теле живут ключи, которых в body.order нет и быть не может
	// — `type` (его пишет сборка), а на пути сборки ещё и `tag` с `detour`.
	// Эмиссия по схеме вычёркивала бы их молча, и узел приезжал в конфиг с
	// пустым типом: «unknown outbound type: ».
	out, err = deleteJSONPaths(body, g.dropped)
	if err != nil {
		return nil, nil, err
	}
	return out, g.dropped, nil
}

// deleteJSONPaths удаляет из тела перечисленные пути ("tls.reality.key_share"),
// оставляя всё остальное — включая порядок ключей — нетронутым.
func deleteJSONPaths(body []byte, paths []string) ([]byte, error) {
	var m map[string]interface{}
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, err
	}
	for _, p := range paths {
		deleteJSONPath(m, strings.Split(p, "."))
	}
	out, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func deleteJSONPath(m map[string]interface{}, parts []string) {
	if len(parts) == 0 || m == nil {
		return
	}
	if len(parts) == 1 {
		delete(m, parts[0])
		return
	}
	inner, ok := m[parts[0]].(map[string]interface{})
	if !ok {
		return
	}
	deleteJSONPath(inner, parts[1:])
	if len(inner) == 0 {
		// Блок, у которого гейт снял всё содержимое, в теле не оставляем:
		// пустой tls или reality для ядра не то же самое, что их отсутствие.
		delete(m, parts[0])
	}
}

type gate struct {
	core      CoreInfo
	successor *registry.Successor
	dropped   []string
}

func (g *gate) object(prefix string, order []string, fields map[string]*registry.Field, m map[string]interface{}) {
	for _, name := range order {
		f := fields[name]
		if f == nil || f.Wildcard {
			// Сквозные ключи wildcard гейт не судит: у них нет атрибутов.
			continue
		}
		if _, ok := m[name]; !ok {
			continue
		}
		path := joinPath(prefix, name)
		if !g.supported(f) || !valueReached(f, m[name], g.core.Version) {
			delete(m, name)
			g.dropped = append(g.dropped, path)
			continue
		}
		if f.LineTags != nil {
			if _, ok := badLineTag(f.LineTags, m[name], &g.core); !ok {
				delete(m, name)
				g.dropped = append(g.dropped, path)
				continue
			}
		}
		inner, ok := m[name].(map[string]interface{})
		if !ok {
			continue
		}
		subOrder, subFields := emitShape(f, inner)
		if subOrder == nil {
			continue
		}
		g.object(path, subOrder, subFields, inner)
	}
}

// valueReached — пишется ли значение ядру версии version: слово «не задано»
// другого типа (`absent_values`: "auto" у логического поля) — никакому, значение со
// своим порогом (`value_min_core`) — не младше него; неизвестной версии — нет.
func valueReached(f *registry.Field, raw interface{}, version string) bool {
	if _, typed := coerce(f, raw); !typed && isAbsentValue(f, raw) {
		return false
	}
	for _, r := range f.ValueMinCore {
		if raw == r.Value && !CoreReached(version)(r.MinCore) {
			return false
		}
	}
	return true
}

// supported — умеет ли целевое ядро это поле.
func (g *gate) supported(f *registry.Field) bool {
	if f.Platform != "" && g.core.GOOS != "" && f.Platform != g.core.GOOS {
		return false
	}
	if f.MinCore != "" && g.core.Version != "" {
		if compareCoreVersions(g.core.Version, f.MinCore) < 0 {
			return false
		}
	}
	// Версия неизвестна — пишется старая форма узла, а она такого поля не знает
	// (контракт 1.1.277). Поле новой линии неизвестному ядру не пишется тоже.
	return KnownVersion(g.core.Version) != "" || !onlyInSuccessor(g.successor, f) && !onlyInNewLine(f)
}

// ReportedDrop — снятое поле, о котором говорится человеку.
type ReportedDrop struct{ Code, Path, Target string }

// ReportedDrops — заданные поля тела с `on_core_unsupported: drop`, которые ядру
// core не пишутся (снимает их GateForCore). Target — значение соседа `with`.
func ReportedDrops(scheme string, body map[string]interface{}, core CoreInfo) []ReportedDrop {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	schema, ok := reg.Body(scheme)
	if !ok {
		return nil
	}
	var out []ReportedDrop
	for _, name := range schema.Order {
		f := schema.Fields[name]
		if f == nil || f.OnCoreUnsupported == nil || f.OnCoreUnsupported.Action != registry.CoreUnsupportedDrop {
			continue
		}
		v, set := body[name]
		if !set || v == nil || v == "" || isAbsentValue(f, v) || CoreReached(core.Version)(f.MinCore) {
			continue
		}
		target := ""
		if with := f.OnCoreUnsupported.With; with != "" {
			if target, _ = body[with].(string); target == "" {
				continue
			}
		}
		out = append(out, ReportedDrop{Code: f.OnCoreUnsupported.Code, Path: name, Target: target})
	}
	return out
}

// StripNewFormFields снимает у узлов готового конфига поля новой формы, которых
// ядро версии version не знает (или версия неизвестна), а узел без них работает
// (контракт 1.1.277). Поле с `on_core_unsupported` сюда не относится: без него узел
// блокируется (BlockUnsupported). У типа без новой формы так же снимаются поля новой
// линии (`profile` у wireguard, 1.1.280). Возвращает снятое, «тег: поле».
func StripNewFormFields(root map[string]json.RawMessage, version string) []string {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	version = KnownVersion(version)
	strip := map[string][]string{}
	byValue := map[string]map[string]*registry.Field{} // тип → поля с value_min_core
	for _, scheme := range reg.Schemes() {
		schema, ok := reg.Body(scheme)
		if !ok {
			continue
		}
		for name, f := range schema.Fields {
			if f != nil && len(f.ValueMinCore) > 0 {
				typ := reg.SingboxType(scheme)
				if byValue[typ] == nil {
					byValue[typ] = map[string]*registry.Field{}
				}
				byValue[typ][name] = f
			}
		}
		if schema.Successor == nil {
			if schema.MinCore != "" && CoreAtLeast(schema.MinCore, newLine) {
				continue // о типе целиком судит BlockUnsupported
			}
			var paths []string
			for name, f := range schema.Fields {
				if f != nil && onlyInNewLine(f) && (version == "" || !CoreAtLeast(version, f.MinCore)) {
					paths = append(paths, name)
				}
			}
			paths = append(paths, newLineSubFields("", schema.Fields, version)...)
			sort.Strings(paths)
			if len(paths) > 0 {
				strip[reg.SingboxType(scheme)] = paths
			}
			continue
		}
		var paths []string
		for name, f := range schema.Fields {
			rule := schema.Successor.Fields[name]
			if f == nil || dropsNode(f.OnCoreUnsupported) || !onlyInSuccessor(schema.Successor, f) ||
				!reflect.DeepEqual(rule, &registry.SuccessorField{}) || version != "" && CoreAtLeast(version, f.MinCore) {
				continue // судятся поля, которые переходят под тем же именем
			}
			paths = append(paths, name)
		}
		paths = append(paths, newLineSubFields("", schema.Fields, version)...)
		sort.Strings(paths)
		strip[schema.Successor.Type], strip[reg.SingboxType(scheme)] = paths, paths
	}
	var notes []string
	for _, section := range []string{"endpoints", "outbounds"} {
		list := rawList(root[section])
		changed := false
		for i, raw := range list {
			body, ok := decodeObject(raw)
			if !ok {
				continue
			}
			typ, _ := body["type"].(string)
			tag, _ := body["tag"].(string)
			hit := false
			for name, f := range byValue[typ] {
				if raw, has := body[name]; has && !valueReached(f, raw, version) {
					delete(body, name)
					notes = append(notes, tag+": "+name)
					hit = true
				}
			}
			for _, name := range strip[typ] {
				path := strings.Split(name, ".")
				if hasJSONPath(body, path) {
					deleteJSONPath(body, path)
					notes = append(notes, tag+": "+name)
					hit = true
				}
			}
			if !hit {
				continue
			}
			if out, err := json.Marshal(body); err == nil {
				list[i], changed = out, true
			}
		}
		if changed {
			setList(root, section, list)
		}
	}
	return notes
}

// newLineSubFields — пути вложенных полей новой линии (`tls.…`), которых ядро
// version не знает: ключ внутри блока роняет старое ядро так же, как верхний.
func newLineSubFields(prefix string, fields map[string]*registry.Field, version string) []string {
	var out []string
	for name, f := range fields {
		if f == nil || f.Wildcard {
			continue
		}
		path := joinPath(prefix, name)
		if prefix != "" && onlyInNewLine(f) && (version == "" || !CoreAtLeast(version, f.MinCore)) {
			out = append(out, path)
			continue
		}
		out = append(out, newLineSubFields(path, f.Fields, version)...)
		for _, v := range f.Variants {
			if v != nil {
				out = append(out, newLineSubFields(path, v.Fields, version)...)
			}
		}
	}
	return out
}

func hasJSONPath(m map[string]interface{}, parts []string) bool {
	for i, p := range parts {
		v, ok := m[p]
		if !ok {
			return false
		}
		if i == len(parts)-1 {
			return true
		}
		if m, ok = v.(map[string]interface{}); !ok {
			return false
		}
	}
	return false
}

// compareCoreVersions сравнивает версии ядра форка вида
// MAJOR.MINOR.PATCH-lx.N[-rc.K].
//
// Своя функция, а не core.CompareVersions: тот живёт в пакете core, который
// импортирует core/config, — обратная ссылка дала бы цикл. И правило тут
// другое: суффикс -lx.N значим (lx.4 > lx.3 на одной базе), а не просто
// «есть суффикс = новее». Ядро без -lx (апстрим) на равной базе считается
// младше форковой сборки: lx-поля в нём появиться не могли.
//
// Пре-релиз значим (контракт 1.1.150): lx.30-rc.1 < lx.30-rc.2 < lx.30. Поле
// с min_core на rc.2 в ядро rc.1 не уходит — там его нет, и ядро отвергло
// бы весь конфиг. Сборка после пре-релиза (`git describe`:
// rc.9-55-g3b33ace3b) равна своему rc.9: чего в rc.10 добавили, в ней может и
// не быть (контракт 1.1.261). Прочие суффиксы (-dev, -test128) — сборка вне
// нумерации, сравнивается как релиз своего lx.N, как прежде.
// CoreAtLeast — версия ядра have не младше want (те же правила сравнения).
func CoreAtLeast(have, want string) bool {
	return compareCoreVersions(have, want) >= 0
}

// CoreReached — не младше ли ядро version названной версии; неизвестная версия
// («» и не число) не дошла ни до какой.
func CoreReached(version string) func(want string) bool {
	version = KnownVersion(version)
	return func(want string) bool { return version != "" && CoreAtLeast(version, want) }
}

func compareCoreVersions(have, want string) int {
	haveBase, haveLx, havePre := splitCoreVersion(have)
	wantBase, wantLx, wantPre := splitCoreVersion(want)
	if c := compareNumericParts(haveBase, wantBase); c != 0 {
		return c
	}
	if haveLx != wantLx {
		if haveLx < wantLx {
			return -1
		}
		return 1
	}
	// Релиз — pre = -1, выше любого своего пре-релиза.
	switch {
	case havePre == wantPre:
		return 0
	case havePre == -1:
		return 1
	case wantPre == -1:
		return -1
	case havePre < wantPre:
		return -1
	}
	return 1
}

// splitCoreVersion разбирает "1.14.1-lx.4-rc.2" на базу, номер релиза форка
// и номер пре-релиза. lx -1 — форкового суффикса нет; pre -1 — не пре-релиз.
func splitCoreVersion(v string) (base []int, lx, pre int) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	lx, pre = -1, -1
	rest := v
	if i := strings.Index(v, "-"); i >= 0 {
		rest = v[:i]
		if j := strings.Index(v[i:], "lx."); j >= 0 {
			tail := v[i+j+len("lx."):]
			end := 0
			for end < len(tail) && tail[end] >= '0' && tail[end] <= '9' {
				end++
			}
			if end > 0 {
				if n, err := strconv.Atoi(tail[:end]); err == nil {
					lx = n
				}
			}
			pre = preReleaseNumber(tail[end:])
		}
	}
	for _, p := range strings.Split(rest, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		base = append(base, n)
	}
	return base, lx, pre
}

// preReleaseNumber — K из хвоста "-rc.K" / "-rcK", в том числе с продолжением
// через дефис ("-rc.9-55-g3b33ace3b"); иначе -1.
func preReleaseNumber(tail string) int {
	if !strings.HasPrefix(tail, "-rc") {
		return -1
	}
	num := strings.TrimPrefix(strings.TrimPrefix(tail, "-rc"), ".")
	if i := strings.IndexByte(num, '-'); i >= 0 {
		num = num[:i]
	}
	if num == "" {
		return -1
	}
	for _, r := range num {
		if r < '0' || r > '9' {
			return -1
		}
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		return -1
	}
	return n
}

func compareNumericParts(a, b []int) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

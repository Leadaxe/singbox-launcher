package registry

// Вопросы к загруженному реестру.

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Body возвращает разрешённую схему тела схемы протокола.
func (r *Registry) Body(scheme string) (*BodySchema, bool) {
	b, ok := r.bodies[scheme]
	return b, ok
}

// SingboxType — значение ключа "type" в config.json для этой схемы
// ("ss" → "shadowsocks"). Пустая строка = схема реестру неизвестна либо у
// неё несколько типов (группы: selector|urltest).
func (r *Registry) SingboxType(scheme string) string {
	return r.singboxTypes[scheme]
}

// SchemeForSingboxType — обратное направление, для входа «ручной
// JSON-объект»: схемы у него нет, есть только "type" в теле.
func (r *Registry) SchemeForSingboxType(t string) (string, bool) {
	s, ok := r.schemeByType[strings.ToLower(strings.TrimSpace(t))]
	return s, ok
}

// SourceSingbox — имя входа «тело в форме ядра» в `sources` протокола
// (импорт sing-box JSON, ручной JSON, тело из состояния или бэкапа).
const SourceSingbox = "singbox"

// NodeSchemeForSingboxType — схема УЗЛА по типу тела ядра: обратная карта
// `singbox_type`, суженная до схем, которые принимают вход "singbox"
// (`sources`). Тип, известный ядру, но не приходящий узлом (chain — тело
// рождается в форме, `sources` у схемы нет), узлом не становится: false.
func (r *Registry) NodeSchemeForSingboxType(t string) (string, bool) {
	s, ok := r.SchemeForSingboxType(t)
	if !ok || !r.AcceptsSource(s, SourceSingbox) {
		return "", false
	}
	return s, true
}

// InternalType — тип, который ядро создаёт себе само и в конфиге отвергает
// (`internal_types`, контракт 1.1.272).
func (r *Registry) InternalType(t string) bool { return r.internalTypes[t] }

// AcceptsSource — приходит ли узел схемы входом source (`sources`).
func (r *Registry) AcceptsSource(scheme, source string) bool {
	for _, v := range r.sources[scheme] {
		if v == source {
			return true
		}
	}
	return false
}

// KindEndpoint — `kind` протокола, чьи узлы живут в endpoints[] config.json.
const KindEndpoint = "endpoint"

// ProtocolKind — `kind` протокола: "outbound", "endpoint" или "group";
// пустая строка — схема реестру неизвестна.
func (r *Registry) ProtocolKind(scheme string) string {
	return r.kinds[scheme]
}

// Schemes — схемы реестра в порядке загрузки (алфавитном).
func (r *Registry) Schemes() []string {
	out := make([]string, len(r.schemes))
	copy(out, r.schemes)
	return out
}

// Order — порядок полей тела схемы (порядок структур ядра).
func (r *Registry) Order(scheme string) []string {
	b, ok := r.bodies[scheme]
	if !ok {
		return nil
	}
	out := make([]string, len(b.Order))
	copy(out, b.Order)
	return out
}

// Field ищет поле по пути в теле ("tls.reality.short_id"). У вариантного
// узла (transport) имя варианта пишется отдельным сегментом:
// "transport.xhttp.mode".
func (r *Registry) Field(scheme, path string) (*Field, bool) {
	b, ok := r.bodies[scheme]
	if !ok {
		return nil, false
	}
	parts := strings.Split(path, ".")
	fields := b.Fields
	var variants map[string]*Field
	var cur *Field
	for _, p := range parts {
		if p == WildcardKey {
			// Wildcard — не поле: путь через "*" не адресует ничего.
			return nil, false
		}
		if cur != nil && cur.Type == "array" && isIndexSegment(p) {
			// Элемент массива ("peers.0.address", контракт 1.1.123): поля
			// элемента уже в fields (Items).
			continue
		}
		var next *Field
		if fields != nil {
			next = fields[p]
		}
		if next == nil && variants != nil {
			next = variants[p]
		}
		if next == nil {
			return nil, false
		}
		cur = next
		fields, variants = next.Fields, next.Variants
		if fields == nil && next.Items != nil {
			fields = next.Items.Fields
		}
	}
	return cur, cur != nil
}

// AllowedForScheme — разрешено ли поле схеме по `allowed_for`/`forbidden_for`.
// Единственная трактовка пары атрибутов: ею пользуются и санитайзер, и
// сборка (глобальные трансформы), и формы, — своего списка схем нигде нет.
func (f *Field) AllowedForScheme(scheme string) bool {
	if f == nil {
		return false
	}
	for _, sc := range f.ForbiddenFor {
		if sc == scheme {
			return false
		}
	}
	if len(f.AllowedFor) == 0 {
		return true
	}
	for _, sc := range f.AllowedFor {
		if sc == scheme {
			return true
		}
	}
	return false
}

// FieldAllowed — есть ли у схемы поле по пути и разрешено ли оно ей.
func (r *Registry) FieldAllowed(scheme, path string) bool {
	f, ok := r.Field(scheme, path)
	return ok && f.AllowedForScheme(scheme)
}

// FieldAllowedOn — оставил бы санитайзер поле path в ГОТОВОМ теле body схемы:
// поле разрешено схеме (FieldAllowed) и ни одна его связь `conflicts` при
// этом теле не действует — условие `when` связи верно, сосед `with` задан, и
// не задан ни один путь `unless_set`. Вопрос того, кто дописывает поле в тело
// после санитайзера (глобальные анти-DPI трансформы сборки): ответ реестра по
// ТЕЛУ, а не по схеме — у masque tls.fragment разрешён, но при vhttp = h3
// снимается связью (контракт 1.1.64). Пути связей — от корня тела.
func (r *Registry) FieldAllowedOn(scheme, path string, body map[string]interface{}) bool {
	f, ok := r.Field(scheme, path)
	if !ok || !f.AllowedForScheme(scheme) {
		return false
	}
	for _, c := range f.Conflicts {
		if c.With == "" || !c.When.HoldsOn(body) {
			continue
		}
		if _, present := bodyValue(body, c.With); !present {
			continue
		}
		unless := false
		for _, u := range c.UnlessSet {
			if _, present := bodyValue(body, u); present {
				unless = true
				break
			}
		}
		if !unless {
			return false
		}
	}
	return true
}

// BodyYield — поле готового тела, которое санитайзер снял бы связью
// `conflicts` с соседом, дописанным в тело уже после санитайзера.
type BodyYield struct {
	// Path — путь уступающего поля от корня тела.
	Path string
	// With — сосед, которому поле уступает.
	With string
	// Code — код связи (пусто — связь кода не назвала).
	Code string
}

// YieldsTo — поля готового тела body схемы, которые санитайзер снял бы
// связью `conflicts {with}`, будь сосед with в теле уже при обходе. Вопрос
// того, кто дописывает managed-поле после санитайзера: detour пишет сборка,
// в теле состояния его нет, и связь при санитайзе не срабатывает никогда.
// Трактовка связи — та же, что у FieldAllowedOn (`when` верно, сосед задан,
// не задан ни один путь `unless_set`); пути — от корня тела. Порядок —
// порядок обхода тела.
func (r *Registry) YieldsTo(scheme, with string, body map[string]interface{}) []BodyYield {
	if with == "" {
		return nil
	}
	if _, present := bodyValue(body, with); !present {
		return nil
	}
	var out []BodyYield
	r.WalkPresent(scheme, body, func(path string, f *Field, _ interface{}) {
		if !f.AllowedForScheme(scheme) {
			return
		}
		for _, c := range f.Conflicts {
			if c.With != with || !c.When.HoldsOn(body) {
				continue
			}
			unless := false
			for _, u := range c.UnlessSet {
				if _, present := bodyValue(body, u); present {
					unless = true
					break
				}
			}
			if unless {
				continue
			}
			out = append(out, BodyYield{Path: path, With: with, Code: c.Code})
			return
		}
	})
	return out
}

// ManagedConflict — связь `conflicts` с `action: drop_node` (контракт
// 1.1.261) у поля path, которое пишет сборка, действующая при этом теле: такая
// пара снимает узел. body — тело с проставленными ссылками (сам path, detour).
// reached — не младше ли ядро, которое исполнит конфиг, названной версии:
// связь с MaxCore на таком ядре не действует. nil — поле в теле не задано или
// пары нет. Трактовка связи — как у YieldsTo.
func (r *Registry) ManagedConflict(scheme, path string, body map[string]interface{}, reached func(version string) bool) *Relation {
	f, ok := r.Field(scheme, path)
	if !ok || !f.Managed {
		return nil
	}
	if _, present := bodyValue(body, path); !present {
		return nil
	}
	for i := range f.Conflicts {
		c := &f.Conflicts[i]
		if c.Action != CoreUnsupportedDropNode || !c.When.HoldsOn(body) {
			continue
		}
		if c.MaxCore != "" && reached(c.MaxCore) {
			continue
		}
		if _, present := bodyValue(body, c.With); !present {
			continue
		}
		unless := false
		for _, u := range c.UnlessSet {
			if _, present := bodyValue(body, u); present {
				unless = true
				break
			}
		}
		if !unless {
			return c
		}
	}
	return nil
}

// OwnOnlyFields — имена корневых полей с own_only у всех схем: настройки,
// которые открывают компьютер (контракт 1.1.296).
func (r *Registry) OwnOnlyFields() []string {
	seen := map[string]bool{}
	for _, scheme := range r.Schemes() {
		b, ok := r.Body(scheme)
		if !ok {
			continue
		}
		for name, f := range b.Fields {
			if f != nil && f.OwnOnly != nil {
				seen[name] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// FieldsWithBuildTag — корневые поля тела схемы, которым нужна сборка ядра
// с тегом tag (`build_tag`), в порядке тела. Так форма узнаёт набор полей
// расширения (AmneziaWG: with_awg) из реестра, а не своим списком.
func (r *Registry) FieldsWithBuildTag(scheme, tag string) []string {
	b, ok := r.bodies[scheme]
	if !ok || tag == "" {
		return nil
	}
	var out []string
	for _, name := range b.Order {
		if f := b.Fields[name]; f != nil && !f.Wildcard && f.BuildTag == tag {
			out = append(out, name)
		}
	}
	return out
}

// WalkPresent обходит поля тела схемы, ЗАДАННЫЕ в body (ключ есть и не
// null), в порядке реестра: вложенные объекты, элементы массивов объектов
// (peers[]) и вариант по дискриминатору. path — путь поля ("tls.utls",
// "peers[].persistent_keepalive_interval"). Общий обход для вопросов «что
// в теле говорит о нужных ядру возможностях и об уровне протокола».
func (r *Registry) WalkPresent(scheme string, body map[string]interface{}, fn func(path string, f *Field, v interface{})) {
	b, ok := r.bodies[scheme]
	if !ok || body == nil {
		return
	}
	walkPresent("", b.Order, b.Fields, body, fn)
}

func walkPresent(prefix string, order []string, fields map[string]*Field, m map[string]interface{}, fn func(string, *Field, interface{})) {
	for _, name := range order {
		f := fields[name]
		if f == nil || f.Wildcard {
			continue
		}
		v, ok := m[name]
		if !ok || v == nil {
			continue
		}
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		fn(path, f, v)
		switch inner := v.(type) {
		case map[string]interface{}:
			if len(f.Variants) > 0 {
				disc, _ := inner[f.Discriminator].(string)
				if vf := f.Variants[strings.TrimSpace(disc)]; vf != nil {
					walkPresent(path, vf.Order, vf.Fields, inner, fn)
				}
				continue
			}
			if len(f.Fields) > 0 {
				walkPresent(path, f.Order, f.Fields, inner, fn)
			}
		case []interface{}:
			if f.Items == nil || len(f.Items.Fields) == 0 {
				continue
			}
			for _, it := range inner {
				if im, ok := it.(map[string]interface{}); ok {
					walkPresent(path+"[]", f.Items.Order, f.Items.Fields, im, fn)
				}
			}
		case []map[string]interface{}:
			if f.Items == nil || len(f.Items.Fields) == 0 {
				continue
			}
			for _, im := range inner {
				walkPresent(path+"[]", f.Items.Order, f.Items.Fields, im, fn)
			}
		}
	}
}

// Level — подпись уровня расширения протокола по полям тела (контракт
// 1.1.60): старший из уровней заданных полей (`level`) и их форм-диапазонов
// (`range_form.level`) по словарю `levels` схемы, плюс суффиксы
// `level_mark` заданных полей. Схема без `levels` или тело без размеченных
// полей — "".
func (r *Registry) Level(scheme string, body map[string]interface{}) string {
	b, ok := r.bodies[scheme]
	if !ok || len(b.Levels) == 0 {
		return ""
	}
	rank := make(map[string]int, len(b.Levels))
	for i, l := range b.Levels {
		rank[l] = i + 1
	}
	best := 0
	var marks []string
	raise := func(level string) {
		if n := rank[level]; n > best {
			best = n
		}
	}
	r.WalkPresent(scheme, body, func(_ string, f *Field, v interface{}) {
		raise(f.Level)
		if f.RangeForm != nil && IsRangeValue(v) {
			raise(f.RangeForm.Level)
		}
		if f.LevelMark != "" {
			for _, m := range marks {
				if m == f.LevelMark {
					return
				}
			}
			marks = append(marks, f.LevelMark)
		}
	})
	if best == 0 {
		return ""
	}
	return b.Levels[best-1] + strings.Join(marks, "")
}

// StripBuildTag снимает с тела всё, чему нужна сборка ядра с тегом tag
// (контракт 1.1.60): корневые поля с этим `build_tag` удаляются, а
// форма-диапазон awg_range, которой нужен этот тег (`range_form.build_tag`),
// схлопывается в свою нижнюю границу — само поле остаётся настройкой
// соединения, пропадает только расширение. Негодная граница — поле
// снимается.
func (r *Registry) StripBuildTag(scheme string, body map[string]interface{}, tag string) {
	for _, k := range r.FieldsWithBuildTag(scheme, tag) {
		delete(body, k)
	}
	b, ok := r.bodies[scheme]
	if !ok || tag == "" {
		return
	}
	collapseRangeForms(b.Order, b.Fields, body, tag)
}

// Роли полей тела (атрибут `role`, контракт 1.1.59).
const (
	// RoleCredential — учётные данные узла: поле учётной записи в слоте
	// userinfo ссылки (uuid, пароль, auth_str, имя пользователя). Шифр
	// ss/vmess учётными данными не считается.
	RoleCredential = "credential"
	// RolePrivateKey — приватный ключ, который уезжает в share-ссылку.
	RolePrivateKey = "private_key"
	// RoleVariant — разновидность протокола (контракт 1.1.122): значение
	// поля (после trim; иначе default; иначе пусто) — вторая часть подписи
	// узла, в слоте транспорта (openconnect flavor → «openconnect·fortinet»).
	RoleVariant = "variant"
)

// FieldWithRole — путь поля схемы с ролью role; false — у схемы такого поля
// нет. Схема адресуется и типом ядра ("shadowsocks"), как Body.
func (r *Registry) FieldWithRole(scheme, role string) (string, bool) {
	b, ok := r.bodies[scheme]
	if !ok || role == "" {
		return "", false
	}
	for _, name := range b.Order {
		if f := b.Fields[name]; f != nil && !f.Wildcard && f.Role == role {
			return name, true
		}
	}
	return "", false
}

// Form — раскладка формы схемы (секция body.form, контракт 1.1.122); nil —
// у схемы формы по реестру нет. Правила отдельных полей — Field.Form,
// вычисление состояния формы по телу — FormState.
func (r *Registry) Form(scheme string) *FormSection {
	b, ok := r.bodies[scheme]
	if !ok {
		return nil
	}
	return b.Form
}

// ExitCapable — годится ли узел схемы ВЫХОДОМ В ИНТЕРНЕТ, то есть кандидатом
// в состав Направления (контракт 1.1.63, атрибут тела `exit_capable_when`).
//
// Схема без атрибута (и схема, которой реестр не знает) годится всегда:
// обычный прокси-узел на то и заведён. С атрибутом решает условие по телу —
// у tailscale узел без `exit_node` открывает доступ в саму tailnet, а не
// выход наружу, и Направление, выбравшее его, отправило бы трафик в никуда.
func (r *Registry) ExitCapable(scheme string, body map[string]interface{}) bool {
	b, ok := r.bodies[scheme]
	if !ok || b.ExitCapableWhen == nil {
		return true
	}
	return b.ExitCapableWhen.HoldsOn(body)
}

// HoldsOn — выполнено ли условие на ГОТОВОМ теле (карта узла вне
// санитайзера: модель, пул Направлений).
//
// `any_set` — задано ли любое из полей: ключ есть, значение не nil и не
// пустая строка (для ядра пустая строка — отсутствие ключа, PARSING_PRINCIPLES §6.1).
// Предикаты путей — скаляр (равенство по печатной форме) или `in`/`not_in`,
// как у санитайзера. `source_kind` здесь не судится: рода входа у готового
// тела нет, и ветка просто не проходит.
func (c *Condition) HoldsOn(body map[string]interface{}) bool {
	if c == nil {
		return true
	}
	for path, want := range c.Values {
		got, present := bodyValue(body, path)
		if op, isOp := want.(map[string]interface{}); isOp {
			if list, ok := op["in"].([]interface{}); ok {
				if !present || !printedIn(list, got) {
					return false
				}
				continue
			}
			if list, ok := op["not_in"].([]interface{}); ok {
				if present && printedIn(list, got) {
					return false
				}
				continue
			}
			if pattern, ok := op["matches"].(string); ok {
				re, err := regexp.Compile(pattern)
				if err != nil || !present || !re.MatchString(fmt.Sprintf("%v", got)) {
					return false
				}
				continue
			}
			if pattern, ok := op["not_matches"].(string); ok {
				if present && !NoneMatches(pattern, got) {
					return false
				}
				continue
			}
			return false
		}
		if !present || fmt.Sprintf("%v", got) != fmt.Sprintf("%v", want) {
			return false
		}
	}
	if len(c.AnySet) == 0 {
		return len(c.Values) > 0 || len(c.SourceKind) == 0
	}
	for _, p := range c.AnySet {
		if _, present := bodyValue(body, p); present {
			return true
		}
	}
	return false
}

// NoneMatches — оператор `not_matches`: совпадения нет ни у значения, ни у
// одного элемента списка (контракт 1.1.278). Негодный шаблон — ложно: правило с
// опечаткой не должно ронять узлы.
func NoneMatches(pattern string, value interface{}) bool {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	items, isList := value.([]interface{})
	if !isList {
		items = []interface{}{value}
	}
	for _, v := range items {
		if re.MatchString(fmt.Sprintf("%v", v)) {
			return false
		}
	}
	return true
}

// bodyValue — значение по пути от корня тела; пустая (из пробелов) строка и
// nil — «не задано». Числовой сегмент у массива — индекс элемента
// ("peers.0.address", контракт 1.1.123).
func bodyValue(body map[string]interface{}, path string) (interface{}, bool) {
	var cur interface{} = body
	for _, part := range strings.Split(path, ".") {
		if list, isList := cur.([]interface{}); isList {
			i, err := strconv.Atoi(part)
			if err != nil || !isIndexSegment(part) || i >= len(list) {
				return nil, false
			}
			cur = list[i]
			continue
		}
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	if cur == nil {
		return nil, false
	}
	if s, ok := cur.(string); ok && strings.TrimSpace(s) == "" {
		return nil, false
	}
	return cur, true
}

func printedIn(list []interface{}, v interface{}) bool {
	got := fmt.Sprintf("%v", v)
	for _, w := range list {
		if fmt.Sprintf("%v", w) == got {
			return true
		}
	}
	return false
}

// FieldStrings — `values` поля строками (enum для выпадающих списков форм).
// Пустое значение "" (у реестра оно значит «не задано») пропускается.
func (r *Registry) FieldStrings(scheme, path string) []string {
	f, ok := r.Field(scheme, path)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(f.Values))
	for _, v := range f.Values {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Warning возвращает запись кода из warnings.json.
func (r *Registry) Warning(code string) (*WarningEntry, bool) {
	w, ok := r.warnings[code]
	return w, ok
}

// rowIndex — номер строки списка в пути поля: `peers[0].public_key`.
var rowIndex = regexp.MustCompile(`\[\d+\]`)

// WarningText отдаёт заголовок и текст кода на языке lang ("ru" — русский,
// всё прочее — английский), подставляя {path}, {value} и параметры. Подстановка, для
// которой значения нет, из текста уходит: {имя} человеку не показывается.
func (r *Registry) WarningText(code, lang string, params map[string]string) (title, text string, ok bool) {
	w, found := r.warnings[code]
	if !found {
		return "", "", false
	}
	if lang == "ru" {
		title, text = w.TitleRu, w.TextRu
	} else {
		title, text = w.TitleEn, w.TextEn
	}
	if t, own := w.TitlesByField[rowIndex.ReplaceAllString(params["field"], "[]")]; own {
		title = t.En
		if lang == "ru" {
			title = t.Ru
		}
	}
	return substitute(title, params), substitute(text, params), true
}

// WarningAdvice отдаёт причину и список действий на языке lang ("ru" —
// русский, всё прочее — английский). Подстановки здесь не делаются: причина и
// совет говорят о классе проблемы, а не о конкретном значении, и {path} в них
// не используется.
func (r *Registry) WarningAdvice(code, lang string) (cause string, fixes []string, ok bool) {
	w, found := r.warnings[code]
	if !found {
		return "", nil, false
	}
	if lang == "ru" {
		cause, fixes = w.CauseRu, w.FixRu
	} else {
		cause, fixes = w.CauseEn, w.FixEn
	}
	// Копия: список лежит в кэше реестра на весь процесс, и вызывающий не
	// должен иметь возможности его переписать.
	out := make([]string, len(fixes))
	copy(out, fixes)
	return cause, out, true
}

// TextParams — подстановки текста кода: параметры записи, её путь и значение. Код
// может ждать отвергнутое значение под своим именем ({method}): объявленный
// параметр, которого в записи нет, берёт его, если такой один.
func (r *Registry) TextParams(code, path, value string, params map[string]string) map[string]string {
	out := make(map[string]string, len(params)+2)
	for k, v := range params {
		out[k] = v
	}
	// Явный параметр записи сильнее неявного.
	if _, has := out["path"]; !has && path != "" {
		out["path"] = path
	}
	if _, has := out["value"]; !has && value != "" {
		out["value"] = value
	}
	w, ok := r.warnings[code]
	if !ok || value == "" {
		return out
	}
	missing := ""
	for _, name := range w.Params {
		if _, has := out[name]; has {
			continue
		}
		if missing != "" {
			return out
		}
		missing = name
	}
	if missing != "" {
		out[missing] = value
	}
	return out
}

var textPlaceholder = regexp.MustCompile(` ?\{([a-z][a-z0-9_]*)\}`)

func substitute(s string, params map[string]string) string {
	if !strings.Contains(s, "{") {
		return s
	}
	return strings.TrimSpace(textPlaceholder.ReplaceAllStringFunc(s, func(m string) string {
		space := strings.TrimSuffix(m, strings.TrimPrefix(m, " "))
		if v, ok := params[strings.Trim(m, " {}")]; ok {
			return space + v
		}
		return ""
	}))
}

// CoreConfigFields — ключи config.json вне тел узлов с границей версии ядра
// (registry/core_config.json): путь от корня через точку → запись.
func (r *Registry) CoreConfigFields() map[string]CoreConfigField {
	out := make(map[string]CoreConfigField, len(r.coreConfig))
	for k, v := range r.coreConfig {
		out[k] = v
	}
	return out
}

// Limits — лимиты контракта (registry/limits.json).
func (r *Registry) Limits() map[string]Limit {
	out := make(map[string]Limit, len(r.limits))
	for k, v := range r.limits {
		out[k] = v
	}
	return out
}

// LimitInt отдаёт числовой лимит по имени.
func (r *Registry) LimitInt(name string) (int, bool) {
	l, ok := r.limits[name]
	if !ok {
		return 0, false
	}
	f, ok := l.Value.(float64)
	if !ok {
		return 0, false
	}
	return int(f), true
}

// Allowlist — канонический список по имени (utls_fingerprints, ss_methods…).
func (r *Registry) Allowlist(name string) []string {
	l, ok := r.lists[name]
	if !ok {
		return nil
	}
	out := make([]string, len(l))
	copy(out, l)
	return out
}

// RuleCoreRejects — жёсткое ли правило, давшее код code на пути path тела
// схемы scheme (контракт 1.1.87, PARSING_PRINCIPLES §10.3): у правила или
// связи реестра стоит `core_rejects`, то есть нарушение роняет старт всего
// конфига. Правило без признака мягкое: на авторском теле оно только
// сообщает.
//
// Путь судится по телу без сегмента варианта ("transport.path"): поле ищется
// во всех вариантах объекта, индексы массивов пропускаются.
func (r *Registry) RuleCoreRejects(scheme, code, path string) bool {
	if code == "" {
		return false
	}
	b, ok := r.bodies[scheme]
	if !ok {
		return false
	}
	for i := range b.Relations {
		rel := &b.Relations[i]
		if !rel.CoreRejects || rel.Code != code {
			continue
		}
		if path == "" {
			return true
		}
		for _, p := range rel.Paths {
			if p == path {
				return true
			}
		}
	}
	if path == "" {
		return false
	}
	// Путь предупреждения пишет индекс элемента в скобках (`peers[0].port`,
	// `server_ports[1]`); поля реестра индекса не знают — скобки становятся
	// отдельным сегментом, который fieldsAtBodyPath пропускает.
	fieldPath := strings.NewReplacer("[", ".", "]", "").Replace(path)
	for _, f := range fieldsAtBodyPath(b.Fields, strings.Split(fieldPath, ".")) {
		if f.ruleCoreRejects(code) {
			return true
		}
	}
	return false
}

// RuleKeepsValue — код code на пути path тела схемы scheme дало правило
// `max_when` с `keep: true` (контракт 1.1.227): оно только сообщает, менять
// ему нечего и на авторском теле «не применено» о нём не говорят.
func (r *Registry) RuleKeepsValue(scheme, code, path string) bool {
	b, ok := r.bodies[scheme]
	if !ok || code == "" || path == "" {
		return false
	}
	fieldPath := strings.NewReplacer("[", ".", "]", "").Replace(path)
	for _, f := range fieldsAtBodyPath(b.Fields, strings.Split(fieldPath, ".")) {
		if mw := f.MaxWhen; mw != nil && mw.Keep && mw.Code == code {
			return true
		}
	}
	return false
}

// fieldsAtBodyPath — поля по пути тела: вариантный объект даёт по кандидату
// на каждый вариант, в котором есть следующий сегмент.
func fieldsAtBodyPath(fields map[string]*Field, parts []string) []*Field {
	if len(parts) == 0 || fields == nil || parts[0] == WildcardKey {
		return nil
	}
	f := fields[parts[0]]
	if f == nil || f.Wildcard {
		return nil
	}
	rest := parts[1:]
	for len(rest) > 0 && isIndexSegment(rest[0]) {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return []*Field{f}
	}
	var out []*Field
	next := f.Fields
	if next == nil && f.Items != nil {
		next = f.Items.Fields
	}
	out = append(out, fieldsAtBodyPath(next, rest)...)
	for _, v := range f.Variants {
		if v != nil {
			out = append(out, fieldsAtBodyPath(v.Fields, rest)...)
		}
	}
	return out
}

func isIndexSegment(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ruleCoreRejects — жёсткое ли правило поля с кодом code. Код правила со
// своим объектом решает признак этого объекта; код из forbidden_codes —
// мягкий; остальное (тип, values, format, pattern, required, forbidden_for)
// — признак самого поля.
func (f *Field) ruleCoreRejects(code string) bool {
	own, hard := false, false
	see := func(c string, flag bool) {
		if c != "" && c == code {
			own = true
			if flag {
				hard = true
			}
		}
	}
	if f.OnInvalid != nil {
		see(f.OnInvalid.Code, f.OnInvalid.CoreRejects)
		see(f.OnInvalid.ElseCode, f.OnInvalid.CoreRejects)
	}
	if f.OnItemFailure != nil {
		see(f.OnItemFailure.Code, f.OnItemFailure.CoreRejects)
	}
	if f.OnInput != nil {
		see(f.OnInput.Code, f.OnInput.CoreRejects)
	}
	if f.DefaultWhen != nil {
		see(f.DefaultWhen.Code, f.DefaultWhen.CoreRejects)
	}
	if f.MaxWhen != nil {
		see(f.MaxWhen.Code, f.MaxWhen.CoreRejects)
		see(f.MaxWhen.NoteCode, false)
	}
	if f.MinWhen != nil {
		see(f.MinWhen.Code, f.MinWhen.CoreRejects)
	}
	if f.IDSpace != nil {
		see(f.IDSpace.Code, f.IDSpace.CoreRejects)
		see(f.IDSpace.RaisedCode, f.IDSpace.CoreRejects)
	}
	if f.CoerceWhen != nil {
		see(f.CoerceWhen.Code, f.CoerceWhen.CoreRejects)
	}
	if f.LineTags != nil {
		see(f.LineTags.InvalidCode, true)
	}
	for i := range f.Conflicts {
		see(f.Conflicts[i].Code, f.Conflicts[i].CoreRejects)
	}
	for i := range f.Requires {
		see(f.Requires[i].Code, f.Requires[i].CoreRejects)
	}
	if hard {
		return true
	}
	if own {
		return false
	}
	for _, c := range f.ForbiddenCodes {
		if c == code {
			return false
		}
	}
	return f.CoreRejects
}

// DefaultWhenCoreRejects — тихий дефолт поля (default_when без кода) с
// признаком отказа ядра: без него ядро не поднимает узел, поэтому дефолт
// материализуется и в авторском теле.
func (f *Field) DefaultWhenCoreRejects() bool {
	return f != nil && f.DefaultWhen != nil && f.DefaultWhen.CoreRejects
}

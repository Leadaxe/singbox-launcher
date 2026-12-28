package stateedit

// Создать и изменить Направление, как окно Direction. Имена полей — записи
// (configtypes.Direction). Запись по ссылке на шаблон или пресет остаётся ссылкой:
// отличия от него ложатся правкой пользователя (build.EditDirection — та же
// функция, что у окна), и неприсланное поле в неё не попадает.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
)

// Поля правки Направления.
var (
	// directionBodyFields — тело; порядок — тот, в котором отказ из-за круга
	// выбирает своё поле.
	directionBodyFields  = []string{"addOutbounds", "filters", "preferredDefault", "auto", "options", "type", "comment"}
	DirectionAddFields   = append([]string{"tag", "enabled"}, directionBodyFields...)
	DirectionPatchFields = append([]string{"reset"}, DirectionAddFields...)
	// DirectionReadFields — ключи body из чтения, которых правка не меняет: с нынешним
	// значением они проходят, с другим — отказ.
	DirectionReadFields = []string{"required", "ref", "disabled", "prefer_block"}
)

// DirectionForm — что человек видит и меняет на вкладках Settings и Auto-select.
type DirectionForm struct {
	Tag     string
	Filter  string // тело регулярного выражения
	Invert  bool
	Default string // тело регулярного выражения
	Options []string
	Auto    *configtypes.DirectionAuto
}

// Body — тело Направления по форме. was — тело, с которым форма открыта (nil —
// новое): чего форма не показывает (тип, комментарий, выключение, options, прочие
// ключи отбора), остаётся его.
func (f DirectionForm) Body(was *configtypes.Direction) configtypes.Direction {
	d := build.DirectionFormBase(was)
	var filters, def map[string]interface{}
	if was != nil {
		filters, def = was.Filters, was.PreferredDefault
	}
	d.Tag, d.Auto, d.AddOutbounds = f.Tag, f.Auto, f.Options
	d.Filters = configtypes.SetDirectionFilterTag(filters, f.Filter, f.Invert)
	d.PreferredDefault = configtypes.SetDirectionFilterTag(def, f.Default, false)
	return d
}

// ResetDirection снимает правку пользователя: Направление шаблона или пресета
// возвращается к его живым умолчаниям. Поправки пресетов, выключатель и ссылки не
// меняются. false — снимать нечего: запись своя или не правлена.
func ResetDirection(d *configtypes.Direction) bool {
	if d.Ref == "" || !hasUserPatch(d) {
		return false
	}
	d.Updates = build.UpsertUserPatch(d.Updates, nil, false)
	return true
}

func hasUserPatch(d *configtypes.Direction) bool {
	for _, u := range d.Updates {
		if u.Ref == configtypes.RefUser {
			return true
		}
	}
	return false
}

// changedFields — какие поля записи по ссылке заменил человек.
func changedFields(d *configtypes.Direction) []string {
	var out []string
	if d.Ref == "" {
		return nil
	}
	for _, u := range d.Updates {
		if u.Ref == configtypes.RefUser {
			for name := range u.Patch {
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// sentFlag — Flag; неприсланное поле — nil.
func (f Fields) sentFlag(name string) (*bool, error) {
	if !f.has(name) {
		return nil, nil
	}
	return f.Flag(name)
}

func (f Fields) hasAny(names []string) string {
	for _, name := range names {
		if f.has(name) {
			return name
		}
	}
	return ""
}

// CheckAutoFields — в присланном auto нет незнакомых полей.
func CheckAutoFields(f Fields) error {
	if !f.has("auto") {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(f["auto"]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&AutoSelectRequest{}); err != nil {
		return fmt.Errorf("auto: %w", PlainJSON(err))
	}
	return nil
}

// directionEdit — правка тела одного Направления.
type directionEdit struct {
	f     Fields
	td    *template.TemplateData
	names RootNames
	at    int // место в списке: предлагать можно только тех, кто выше
	// def — к чему возвращает null: шаблон или пресет, у своего — новое Направление.
	def configtypes.Direction
}

// apply меняет присланные поля тела d.
func (e *directionEdit) apply(d *configtypes.Direction) error {
	f := e.f
	if f.has("type") {
		typ, err := f.Text("type")
		switch {
		case err != nil:
			return err
		case typ == "":
			typ = e.def.Type
		case typ != "selector" && typ != "urltest":
			return fieldErr("type", "type must be selector or urltest, got %q. Nothing was changed", typ)
		}
		d.Type = typ
	}
	if f.has("comment") {
		text, err := f.Text("comment")
		if err != nil {
			return err
		}
		if d.Comment = text; isNull(f["comment"]) {
			d.Comment = e.def.Comment
		}
	}
	var err error
	if d.Options, err = f.mergeObject("options", d.Options, e.def.Options, checkDirectionOption); err != nil {
		return err
	}
	if d.Filters, err = f.mergeObject("filters", d.Filters, e.def.Filters, checkNodePattern(d.Filters)); err != nil {
		return err
	}
	if d.PreferredDefault, err = f.mergeObject("preferredDefault", d.PreferredDefault, e.def.PreferredDefault, checkNodePattern(d.PreferredDefault)); err != nil {
		return err
	}
	if f.has("preferredDefault") && len(d.PreferredDefault) > 0 && d.Type == "urltest" {
		return fieldErr("preferredDefault", "preferredDefault is only for type selector: a urltest picks the server by itself. Nothing was changed")
	}
	if f.has("auto") {
		if err := e.auto(d); err != nil {
			return err
		}
	}
	if f.has("addOutbounds") {
		return e.options(d)
	}
	return nil
}

// mergeObject — поле-объект, слитое по ключам поверх cur: null у ключа убирает
// его, null вместо объекта возвращает def. Пустая строка — то же, что убрать.
func (f Fields) mergeObject(field string, cur, def map[string]interface{}, check func(name, key string, v interface{}) error) (map[string]interface{}, error) {
	if !f.has(field) {
		return cur, nil
	}
	base := cur
	var sent map[string]interface{}
	if isNull(f[field]) {
		base = def
	} else if err := f.read(field, &sent, "an object"); err != nil {
		return nil, err
	}
	out := make(map[string]interface{}, len(base)+len(sent))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range sent {
		if v == nil || v == "" {
			delete(out, k)
			continue
		}
		if err := check(field+"."+k, k, v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// checkDirectionOption — ключи options уходят в конфиг как есть; тип двух
// известных проверяется, остальные знает ядро.
func checkDirectionOption(name, key string, v interface{}) error {
	want := ""
	switch key {
	case "interrupt_exist_connections":
		if _, ok := v.(bool); !ok {
			want = "true or false"
		}
	case "default":
		if _, ok := v.(string); !ok {
			want = "a name"
		}
	}
	if want != "" {
		return fieldErr(name, "%s must be %s or null. Nothing was changed", name, want)
	}
	return nil
}

// badPatternText — отказ у API и у окна (ключ локали — английский текст).
const badPatternText = "%s: %q is not a valid regular expression. Nothing was changed"

// samePattern — то же ли выражение, без косых черт и `!`: смена одного «кроме» его не
// меняет.
func samePattern(a, b interface{}) bool {
	was, ok := a.(string)
	now, isText := b.(string)
	if !ok || !isText {
		return false
	}
	wasBody, _, _ := configtypes.DirectionFilterBody(was)
	body, _, _ := configtypes.DirectionFilterBody(now)
	return strings.TrimSpace(wasBody) == strings.TrimSpace(body)
}

// BadPatternText — отказ окна сохранить Направление d с выражением, которое не
// читается: сборка пропустила бы его и взяла все серверы. Пусто — можно. was — с чем
// окно открыли (nil — новое): прежнее выражение не судится. Поле названо, как в форме,
// выражение — как набрано.
func BadPatternText(d, was *configtypes.Direction) string {
	check := func(name string, patterns, had map[string]interface{}) string {
		keys := make([]string, 0, len(patterns))
		for key := range patterns {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if pattern, ok := patterns[key].(string); ok && !configtypes.PatternCompiles(pattern) && !samePattern(had[key], pattern) {
				body, _, _ := configtypes.DirectionFilterBody(pattern)
				return locale.Tf(badPatternText, name, body)
			}
		}
		return ""
	}
	if was == nil {
		was = &configtypes.Direction{}
	}
	if text := check(locale.T("Node filter"), d.Filters, was.Filters); text != "" || d.Type == "urltest" {
		return text // у urltest умолчания нет, поле в форме закрыто
	}
	return check(locale.T("Default node"), d.PreferredDefault, was.PreferredDefault)
}

// checkNodePattern — отбор узлов: `/выражение/i` или точное имя, с `!` впереди —
// все остальные. Негодное выражение сборка пропускает, как будто его нет. То, что уже
// стоит в cur, не судится.
func checkNodePattern(cur map[string]interface{}) func(name, key string, v interface{}) error {
	return func(name, key string, v interface{}) error {
		if config.IsNodeFilterKey(key) && samePattern(cur[key], v) {
			return nil
		}
		return nodePatternError(name, key, v)
	}
}

func nodePatternError(name, key string, v interface{}) error {
	if !config.IsNodeFilterKey(key) {
		return fieldErr(name, "%s: there is no such property of a server; use %s. Nothing was changed", name, strings.Join(config.NodeFilterKeys(), ", "))
	}
	pattern, ok := v.(string)
	if !ok {
		return fieldErr(name, "%s must be a string or null. Nothing was changed", name)
	}
	_, _, isRegex := configtypes.DirectionFilterBody(pattern)
	switch {
	case !isRegex && strings.HasPrefix(strings.TrimPrefix(pattern, "!"), "/"):
		return fieldErr(name, "%s: %q starts with / and must end with /i, for example \"/NL|DE/i\". Nothing was changed", name, pattern)
	case !configtypes.PatternCompiles(pattern):
		return fieldErr(name, badPatternText, name, pattern)
	}
	return nil
}

func (e *directionEdit) auto(d *configtypes.Direction) error {
	if isNull(e.f["auto"]) {
		d.Auto = nil
		return nil
	}
	var req AutoSelectRequest
	if err := e.f.read("auto", &req, "an object"); err != nil {
		return err
	}
	def := newAutoSelect("")
	cur := def
	if d.Auto != nil {
		cur = *d.Auto
	}
	next, err := req.merge(e.td, "auto.", def, cur)
	if err != nil {
		return err
	}
	d.Auto = &next
	return nil
}

// options — что предлагается кроме серверов. Уже стоявшее остаётся, даже если его
// имени больше нет: снять такое — дело человека.
func (e *directionEdit) options(d *configtypes.Direction) error {
	const field = "addOutbounds"
	if isNull(e.f[field]) {
		d.AddOutbounds = append([]string(nil), e.def.AddOutbounds...)
		return nil
	}
	var sent []string
	if err := e.f.read(field, &sent, "a list of names"); err != nil {
		return err
	}
	had, seen := nameSet{}, nameSet{}
	had.add(d.AddOutbounds...)
	below := map[string]bool{}
	for i := e.at + 1; i < len(e.names.Directions); i++ {
		below[e.names.Directions[i].Tag], below[e.names.Directions[i].AutoTag()] = true, true
	}
	var out, added []string
	for _, name := range sent {
		if name = strings.TrimSpace(name); name == "" || seen[name] {
			continue
		}
		seen.add(name)
		out = append(out, name)
		if had[name] {
			continue
		}
		if below[name] {
			return fieldErr(field, "%q stands below %q in the list of Directions, and a Direction offers only those above it: change the order first (POST /state/directions/reorder). Nothing was changed", name, d.Tag)
		}
		added = append(added, name)
	}
	if r := e.names.OptionRefusal(d.Tag, d.Auto != nil, added); r != nil {
		hint := "take names of GET /state/directions, direct-out, " + e.td.DirectionBlockTag() + " or the name of a folder shown as one server"
		if r.Node {
			hint = "send filters"
		}
		return fieldErr(field, "%s: %s. Nothing was changed", r.Text(false), hint)
	}
	d.AddOutbounds = out
	return nil
}

// watchDirection — проверка кругов для правки f. Поле отказа — первое из
// присланных; одно включение ссылок не ставит и судится мягче, как и в окне.
func watchDirection(st *state.State, td *template.TemplateData, f Fields) func(st *state.State) error {
	field, kind := f.hasAny(directionBodyFields), DetourField
	if field == "" {
		if field = f.hasAny([]string{"enabled", "reset"}); field == "enabled" {
			kind = ""
		}
	}
	if field == "" {
		return func(*state.State) error { return nil }
	}
	links := WatchLinks(st, td, kind)
	return func(st *state.State) error {
		if r := links.Refusal(st); r != nil {
			return fieldErr(field, "%s", r.Text(false))
		}
		return nil
	}
}

func directionTag(names RootNames, f Fields, except string) (string, error) {
	tag, err := f.Text("tag")
	switch {
	case err != nil:
		return "", err
	case tag == "":
		return "", fieldErr("tag", "a Direction needs a name: rules reference it. Nothing was changed")
	case AutoSelectOf(names.Directions, tag, except) != "":
		return "", fieldErr("tag", "%s", AutoNameText(names.Directions, tag, except, false))
	case names.DirectionTagTaken(tag, except):
		return "", fieldErr("tag", "tag %q is already taken — directions, nodes and service outbounds share one namespace. Nothing was changed", tag)
	}
	return tag, nil
}

// AddDirection заводит своё Направление в конце списка — запись та же, что у Add
// окна с теми же значениями. Без тега — первый свободный `vpn-N`. Круги проверяет
// сама.
func AddDirection(st *state.State, td *template.TemplateData, f Fields) (DirectionView, configtypes.Direction, error) {
	fail := func(err error) (DirectionView, configtypes.Direction, error) {
		return DirectionView{}, configtypes.Direction{}, err
	}
	names := RootNamesOf(st, td)
	fresh := build.DirectionFormBase(nil)
	d := build.DirectionFormBase(nil)
	if f.has("tag") && !isNull(f["tag"]) {
		tag, err := directionTag(names, f, "")
		if err != nil {
			return fail(err)
		}
		d.Tag = tag
	} else {
		var used []string
		for d.Tag == "" || names.DirectionTagTaken(d.Tag, "") {
			d.Tag = configtypes.NextDirectionTag(used)
			used = append(used, d.Tag)
		}
	}
	on, err := f.sentFlag("enabled")
	if err != nil {
		return fail(err)
	}
	d.Disabled = on != nil && !*on
	edit := directionEdit{f: f, td: td, names: names, at: len(st.Directions), def: fresh}
	if err := edit.apply(&d); err != nil {
		return fail(err)
	}
	if err := autoNameFree(names, d, nil, ""); err != nil {
		return fail(err)
	}
	// Новая запись всегда ставит ссылки: и без опций её отбор набирает серверы.
	links := WatchLinks(st, td, DetourField)
	st.Directions = append(st.Directions, d)
	if r := links.Refusal(st); r != nil {
		return fail(fieldErr(f.hasAny(directionBodyFields), "%s", r.Text(false)))
	}
	if err := refuseFolded(st, td, len(st.Directions)-1, f); err != nil {
		return fail(err)
	}
	return GetDirection(st, td, d.Tag)
}

// PatchedDirection — исход PatchDirection.
type PatchedDirection struct {
	View DirectionView
	Body configtypes.Direction
	// Affected — где переписаны ссылки на прежнее имя.
	Affected []string
	Changed  bool
}

// PatchDirection меняет присланные поля Направления tag. reset снимает прежнюю
// правку записи шаблона или пресета до остальных полей того же запроса. Круги
// проверяет сама — под прежним именем: переименование новых ссылок не создаёт.
func PatchDirection(st *state.State, td *template.TemplateData, tag string, f Fields) (*PatchedDirection, error) {
	i, err := findDirection(st, tag)
	if err != nil {
		return nil, err
	}
	was := st.Directions[i]
	before, err := json.Marshal(was)
	if err != nil {
		return nil, err
	}
	if f, err = changedDirectionFields(st, td, i, f); err != nil {
		return nil, err
	}
	names := RootNamesOf(st, td)
	refuse := watchDirection(st, td, f)

	reset, err := f.sentFlag("reset")
	if err != nil {
		return nil, err
	}
	if reset != nil && *reset {
		if was.Ref == "" {
			return nil, fieldErr("reset", "%q is a Direction of your own: there is no template to return to. Nothing was changed", was.Tag)
		}
		ResetDirection(&st.Directions[i])
	}
	if f.hasAny(directionBodyFields) != "" {
		if err := patchDirectionBody(st, td, i, names, f); err != nil {
			return nil, err
		}
		if err := refuseFolded(st, td, i, f); err != nil {
			return nil, err
		}
	}
	target := build.TargetSpecFromState(st)
	wasBody, body := build.MergeOutboundUpdates(was, td, target), build.MergeOutboundUpdates(st.Directions[i], td, target)
	if to, err := f.Text("tag"); err == nil && f.has("tag") && to != "" {
		body.Tag = to // имя автовыбора — от нового тега
	}
	if err := autoNameFree(names, body, &wasBody, was.Tag); err != nil {
		return nil, err
	}
	on, err := f.sentFlag("enabled")
	if err != nil {
		return nil, err
	}
	if on != nil {
		if _, _, err := SetDirectionEnabled(st, td, was.Tag, *on); err != nil {
			return nil, err
		}
	}
	if err := refuse(st); err != nil {
		return nil, err
	}
	res := &PatchedDirection{}
	if f.has("tag") && !isNull(f["tag"]) {
		to, err := directionTag(names, f, was.Tag)
		if err != nil {
			return nil, err
		}
		if to != was.Tag {
			// Тег ссылочной записи — связь с шаблоном, а не имя: в окне он
			// закрыт для правки.
			switch was.Ref {
			case "":
			case configtypes.RefTemplate:
				return nil, fieldErr("tag", "%q comes from the template, its name cannot be changed: add a Direction of your own with POST /state/directions. Nothing was changed", was.Tag)
			default:
				return nil, fieldErr("tag", "%q comes from preset rule %q, its name cannot be changed: add a Direction of your own with POST /state/directions. Nothing was changed", was.Tag, was.Ref)
			}
			renames := DirectionRenames(st.Sources, st.Directions, was.Tag, to)
			st.Directions[i].Tag = to
			res.Affected = state.RenameRootNames(st, renames)
		}
	}
	after, err := json.Marshal(st.Directions[i])
	if err != nil {
		return nil, err
	}
	res.Changed = string(before) != string(after)
	res.View, res.Body, err = GetDirection(st, td, st.Directions[i].Tag)
	return res, err
}

// changedDirectionFields — присланное без полей, равных тому, что показывает
// чтение: тело, прочитанное и присланное обратно, — не правка. С reset сравнивать не
// с чем: он сперва возвращает умолчания.
func changedDirectionFields(st *state.State, td *template.TemplateData, i int, f Fields) (Fields, error) {
	_, body := directionView(st, td, i)
	now := map[string]any{"required": body.Required, "ref": body.Ref, "disabled": st.Directions[i].Disabled, "prefer_block": body.PreferBlock}
	left := f.changedOnly(now)
	for _, name := range DirectionReadFields {
		if !left.has(name) {
			continue
		}
		hint := "it comes from the template or from a preset rule"
		switch name {
		case "disabled":
			hint = "send enabled"
		case "prefer_block":
			hint = "it is set when a direction is created"
		}
		return nil, fieldErr(name, "%s cannot be changed here: %s. Nothing was changed", name, hint)
	}
	if reset, err := f.sentFlag("reset"); err != nil || (reset != nil && *reset) {
		return left, err
	}
	next := left.changedOnly(body, "options", "filters", "preferredDefault", "auto")
	if next.has("type") && left.has("preferredDefault") {
		next["preferredDefault"] = left["preferredDefault"] // у другого вида его может не быть
	}
	return next, nil
}

// autoNameFree — отказ, если правка включила автовыбор, а его имя занято: группа не
// появилась бы. Автовыбор, который уже был, правке не мешает.
func autoNameFree(names RootNames, d configtypes.Direction, was *configtypes.Direction, tag string) error {
	if d.Auto == nil || (was != nil && was.Auto != nil && was.Tag == d.Tag) {
		return nil
	}
	if text := names.AutoTakenText(d.Tag, tag, false); text != "" {
		field := "auto"
		if was != nil && was.Auto != nil {
			field = "tag"
		}
		return fieldErr(field, "%s", text)
	}
	return nil
}

// refuseFolded — отказ, если присланный отбор или сервер по умолчанию называет
// сервер папки, показанной одной группой: в Направление такие по одному не идут.
func refuseFolded(st *state.State, td *template.TemplateData, i int, f Fields) error {
	if f.hasAny([]string{"filters", "preferredDefault"}) == "" {
		return nil
	}
	// Выключенное судится, как включённое: иначе отказ пришёл бы не к той правке.
	on := *st
	on.Directions = append([]configtypes.Direction(nil), st.Directions...)
	on.Directions[i].Disabled = false
	for _, issue := range build.DirectionIssues(&on, td)[st.Directions[i].Tag] {
		field := "filters"
		if issue.Kind == config.DirectionFoldedDefault {
			field = "preferredDefault"
		}
		if issue.Folded() && f.has(field) && !isNull(f[field]) {
			return fieldErr(field, "%s Nothing was changed", issue.Refusal())
		}
	}
	return nil
}

// patchDirectionBody — правка тела записи i тем же ходом, что Save окна: тело
// после слияния, присланные поля поверх, запись — build.EditDirection.
func patchDirectionBody(st *state.State, td *template.TemplateData, i int, names RootNames, f Fields) error {
	existing := st.Directions[i]
	if existing.Ref != "" && td == nil {
		return fmt.Errorf("direction %q: the template cannot be read, its fields are unknown", existing.Tag)
	}
	target := build.TargetSpecFromState(st)
	def := build.DirectionFormBase(nil)
	if existing.Ref != "" {
		clean := existing
		ResetDirection(&clean)
		def = build.MergeOutboundUpdates(clean, td, target)
	}
	body := build.MergeOutboundUpdates(existing, td, target)
	d := build.DirectionFormBase(&body)
	d.Tag, d.Disabled = existing.Tag, existing.Disabled
	d.Filters, d.PreferredDefault, d.Auto = body.Filters, body.PreferredDefault, body.Auto
	d.AddOutbounds = append([]string(nil), body.AddOutbounds...)
	edit := directionEdit{f: f, td: td, names: names, at: i, def: def}
	if err := edit.apply(&d); err != nil {
		return err
	}
	build.EditDirection(&d, existing, td, target)
	st.Directions[i] = d
	return nil
}

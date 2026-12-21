package linkmap

// Исполнитель таблицы маппера (SPEC 133, W1).
//
// Один движок на все схемы и все виды источника. В пакете НЕТ ни одного имени
// схемы, ни одного `if scheme == …`: всё, чем он оперирует, приезжает из
// реестра. Греп-страж — engine_no_scheme_names_test.go.
//
// Нормативный порядок исполнения — MAPPER_ENGINE.md §7: проход A (селекторы),
// проход B (остальные), внутри прохода — порядок объявления.
//
// go1.20-совместимо (Win7-джоба собирает весь модуль тулчейном go1.20): без
// slices/maps/min/max/clear.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
)

// Result — итог исполнения секции над одним элементом входа.
type Result struct {
	// Body — тело узла (карта sing-box), без служебных ключей tag/type.
	Body map[string]interface{}
	// Label — метка узла до фолбэка; пустая, если во входе метки не было.
	Label string
	// LabelFallback — шаблон фолбэка метки, если метки не нашлось.
	LabelFallback string
	// BodySource — как объявила секция (uri/xray/singbox/wgconf/amnezia).
	BodySource string
	// Kind — РОД узла, объявленный секцией через `kind_when` по условию на
	// ВХОД (у wireguard: "awg"/"awg3"). Пустая строка = род не объявлен.
	//
	// В тело не пишется: род нужен ПРАВИЛАМ ЗНАЧЕНИЯ санитайзера, которые
	// читают его оператором `when.source_kind`. Вызывающий обязан донести
	// его до Sanitize и сохранить рядом с телом там, где источник не
	// хранится (contract/docs/MAPPER_ENGINE.md).
	Kind string
	// FormID — форма, которую выбрал разбор. Нужна вызывающему там, где
	// свойство узла зависит от ФОРМЫ, а не от тела: у vmess userinfo есть
	// только у cleartext-формы, а у контейнера v2rayN его нет вовсе.
	FormID string
	// Query — параметры РАСПАКОВАННОГО входа, как справка вызывающему
	// (skip-фильтры, UI). Не вход разбора: его движок читает из
	// пространства сам.
	Query url.Values
	// Notes — коды, поставленные движком (uri_param_unknown и
	// объявленные записями on_*). Порядок = порядок появления.
	Notes []Note
	// Trace — трасса, если она была включена.
	Trace *Trace
}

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

// roundTripEmitOnly — значение `round_trip_only`, означающее «только эмит».
const roundTripEmitOnly = "emit"

// roundTripParseOnly — «только разбор».
const roundTripParseOnly = "parse"

// Note — код с параметрами; в узел их перекладывает вызывающий, потому что
// формат warning'а принадлежит подписке, а не движку.
type Note struct {
	Code string
	// Path — ЧЕГО именно касается код, если код касается одного имени
	// источника (параметра ссылки, ключа `.conf`, поля JSON-элемента).
	//
	// Нужен не для красоты: деградации узла дедуплицируются парой
	// (код, path) — `ParsedNode.addWarning`. Пока путь был пуст, ссылка с
	// двумя незнакомыми параметрами получала ОДИН `uri_param_unknown`, и
	// человек узнавал про первый из них, а второй исчезал молча — ровно
	// та потеря без слов, против которой код и заведён.
	Path   string
	Params map[string]string
}

// Коды ОТКАЗА разбора (PARSING_PRINCIPLES §4, D-088, контракт 1.1.49).
//
// Общие для всех схем: что именно обязательно и какие формы у секции есть,
// объявляет реестр, а движок называет только ВИД отказа. Тот же приём, что у
// санитайзера с `field_missing`/`type_invalid` по умолчанию.
const (
	// CodeFieldMissing — обязательное поле, запись или userinfo не
	// заполнены; параметр `field` — путь тела либо имя записи.
	CodeFieldMissing = "field_missing"
	// CodeFormUnrecognized — текст не прочитан ни одной формой секции:
	// оболочка не распаковалась, пейлоад не JSON/ini, схемы у строки нет.
	// Строке `xxx://` со схемой, которую не ведёт ни одна секция, ставится
	// не он, а `scheme_unsupported` слоя подписки (PARSING_PRINCIPLES §4.1).
	CodeFormUnrecognized = "form_unrecognized"
)

// RejectError — отказ разбора с машинным кодом причины.
//
// Текст остаётся человеческим — он едет в диагностику и в ненормативный
// `reason` отбраковки. Нормативен код: по нему две стороны сверяют, ПОЧЕМУ
// узел отброшен (`dropped[].code`). Пока отказ был голой строкой, отбраковка
// приезжала в результат разбора без кода вовсе (TASKS_LXBOX §32.5).
type RejectError struct {
	Code   string
	Params map[string]string
	Err    error
}

func (e *RejectError) Error() string { return e.Err.Error() }

// Unwrap отдаёт исходную ошибку: цепочка `%w` у вызывающих не рвётся.
func (e *RejectError) Unwrap() error { return e.Err }

// NewReject оборачивает ошибку кодом отказа.
func NewReject(code string, params map[string]string, err error) error {
	return &RejectError{Code: code, Params: params, Err: err}
}

// rejectValueParam — имя параметра кода, в который движок кладёт
// отвергнутое значение: первый параметр, объявленный кодом в warnings.json
// (`params`); у кода без объявленных — неявный `value`.
func rejectValueParam(code string) string {
	if reg, err := registry.Get(); err == nil {
		if w, ok := reg.Warning(code); ok && len(w.Params) > 0 {
			return w.Params[0]
		}
	}
	return "value"
}

// rejectText — диагностический текст отказа селектором. Нормативен код
// (`dropped[].code`), текст — только для лога и ненормативного `reason`, и
// строится одинаково для любого кода: ветка по имени кода в движке знала бы
// частный блок реестра (SPEC 142 B10). Заголовок кода из warnings.json сюда
// не берётся: у transport_unsupported он описывает замену транспорта
// (ветка Dart с fallback), а не отбраковку узла.
func rejectText(code string, params map[string]string) error {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%q", k, params[k]))
	}
	return fmt.Errorf("linkmap: узел отброшен селектором: %s (%s)", code, strings.Join(parts, ", "))
}

// RejectCode — код отказа из цепочки ошибок; "" — код не назначен.
func RejectCode(err error) string {
	var r *RejectError
	if errors.As(err, &r) {
		return r.Code
	}
	return ""
}

// rejectMissing — отказ «обязательное не заполнено» с именем поля.
func rejectMissing(field string, err error) error {
	return NewReject(CodeFieldMissing, map[string]string{"field": field}, err)
}

// rejectUnrecognized — отказ «ни одна форма не прочитала текст». Уже
// закодированную ошибку не перекрывает: её код точнее.
func rejectUnrecognized(err error) error {
	if RejectCode(err) != "" {
		return err
	}
	return NewReject(CodeFormUnrecognized, nil, err)
}

// userInfoField — имя поля, которое наполняет userinfo: первое объявленное
// в `into`/`single_into`. Им отказ «ссылка без userinfo» называет, ЧЕГО
// именно нет, — не зная схемы.
func userInfoField(ui *registry.UserInfo) string {
	for _, f := range ui.Into {
		if f = strings.TrimSpace(f); f != "" {
			return f
		}
	}
	if f := strings.TrimSpace(ui.SingleInto); f != "" {
		return f
	}
	return "userinfo"
}

// execState — рабочее состояние одного исполнения.
type execState struct {
	plan  *Plan
	space *Space
	form  registry.Form
	res   *Result
	trace *Trace
	// curParam — запись, которую исполняет applyEntry в данный момент: нужна
	// ключу `$value` условия `when` (собственное значение записи).
	curParam *registry.Param

	// writtenBy — какая запись заняла путь тела: нужно разрешению конфликта
	// (priority, затем порядок объявления) и трассе.
	writtenBy map[string]*writeMark
	// bodyType — тип тела (для maps_to по типу и when.$type).
	bodyType string
	// mapperName — "<схема>.<вид>[.<форма>]" для трассы.
	mapperName string
	// schemeVals — служебные ключи `scheme_sets`, начинающиеся с `$`: они НЕ
	// пишутся в тело, а питают записи таблицы (сегодня — `$default_port`,
	// PRIMITIVES §0.10). Дефолт порта бывает свойством НАПИСАНИЯ, а не схемы:
	// у одной схемы `http` написание `proxy-http` даёт 80, `proxy-https` — 443.
	schemeVals map[string]interface{}
	// dropCode / dropValue — узел снят СЕЛЕКТОРОМ по его `on_invalid: drop`.
	//
	// Решение ставится флагом, а не немедленным возвратом: оба прохода обязаны
	// договориться до конца, чтобы трасса осталась полной и остальные записи
	// успели поставить свои коды. Причину читает checkRequired — там же, где
	// отвергается узел без обязательного поля.
	dropCode  string
	dropValue string
}

// schemeValDefaultPort — имя служебного ключа `scheme_sets`, задающего порт по
// умолчанию для записи с `materialize_default`.
const schemeValDefaultPort = "$default_port"

type writeMark struct {
	entry    string
	priority int
	decl     int
}

// Exec исполняет план над распакованным пространством источников.
//
// bodyType — тип тела узла (singbox_type схемы): движок сам его не выводит,
// потому что «как называется тип» — свойство реестра, а не таблицы.
//
// Секция ini с `repeat: each` и несколькими экземплярами исполняется
// по экземплярам (execEach); иначе — один прогон таблицы.
func Exec(plan *Plan, space *Space, form registry.Form, bodyType string, trace *Trace) (*Result, error) {
	if plan == nil || plan.Mapper == nil {
		return nil, fmt.Errorf("linkmap: план не задан")
	}
	if section, rule, instances := eachSection(plan, space); len(instances) > 1 {
		return execEach(plan, space, form, bodyType, trace, section, rule, instances)
	}
	return execOne(plan, space, form, bodyType, trace)
}

// eachSection — секция ini с `repeat: each`, у которой во входе есть
// экземпляры. Таких секций у диалекта может быть объявлено несколько, но
// тело собирает одна: берётся первая по имени, порядок устойчивый.
func eachSection(plan *Plan, space *Space) (string, *registry.IniSection, []map[string]string) {
	d := plan.Mapper.IniDialect
	if d == nil || space == nil || len(space.iniInstances) == 0 {
		return "", nil, nil
	}
	names := make([]string, 0, len(space.iniInstances))
	for name := range space.iniInstances {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		rule := d.Section(name)
		if rule == nil || rule.Repeat != "each" || rule.Into == "" {
			continue
		}
		return name, rule, space.iniInstances[name]
	}
	return "", nil, nil
}

// execEach исполняет таблицу на каждом экземпляре секции и собирает узел
// (контракт 1.1.140, wg-quick с несколькими [Peer]).
//
// Каждый экземпляр — отдельный прогон над копией пространства, где секция
// — этот экземпляр. Тело узла — тело первого уцелевшего прогона, а массив
// `into` в нём — элементы всех уцелевших прогонов в порядке файла.
//
// Экземпляр без обязательного ключа своей секции снимается до прогона с
// кодом `on_drop` (параметры `index` и `missing`); экземпляр, чей прогон
// отказал по иной причине, — с кодом самого отказа и `index`. Не уцелел ни
// один — исполняется первый экземпляр, и узел получает ровно тот отказ,
// что и при единственной секции.
func execEach(plan *Plan, space *Space, form registry.Form, bodyType string, trace *Trace, section string, rule *registry.IniSection, instances []map[string]string) (*Result, error) {
	var kept []*Result
	var drops []Note
	for i, inst := range instances {
		index := strconv.Itoa(i + 1)
		path := section + "." + index
		if missing := missingINIKeys(plan, form, section, inst); len(missing) > 0 {
			if rule.OnDrop != nil && rule.OnDrop.Code != "" {
				drops = append(drops, Note{Code: rule.OnDrop.Code, Path: path, Params: map[string]string{
					"index": index, "missing": strings.Join(missing, ", "),
				}})
			}
			continue
		}
		res, err := execOne(plan, space.withINIInstance(section, inst), form, bodyType, trace)
		if err != nil {
			var rej *RejectError
			if errors.As(err, &rej) && rej.Code != "" {
				params := map[string]string{"index": index}
				for k, v := range rej.Params {
					params[k] = v
				}
				drops = append(drops, Note{Code: rej.Code, Path: path, Params: params})
			}
			continue
		}
		kept = append(kept, res)
	}
	if len(kept) == 0 {
		return execOne(plan, space.withINIInstance(section, instances[0]), form, bodyType, trace)
	}

	base := kept[0]
	arrPath := strings.TrimSuffix(rule.Into, "[]")
	elems := []interface{}{}
	for _, r := range kept {
		if v, ok := getPath(r.Body, arrPath); ok {
			if list, ok := v.([]interface{}); ok {
				elems = append(elems, list...)
			}
		}
	}
	setPath(base.Body, arrPath, elems)

	seen := map[string]bool{}
	notes := make([]Note, 0, len(base.Notes)+len(drops))
	for _, r := range kept {
		for _, n := range r.Notes {
			if key := noteKey(n); !seen[key] {
				seen[key] = true
				notes = append(notes, n)
			}
		}
	}
	base.Notes = append(notes, drops...)
	return base, nil
}

// missingINIKeys — обязательные ключи секции, которых нет в экземпляре.
//
// Обязательной считается запись с `required`, все источники которой —
// ключи этой секции (`ini.<Секция>.<Ключ>`): только о таких экземпляр
// судит сам. Имена — как их пишет реестр, в алфавитном порядке.
func missingINIKeys(plan *Plan, form registry.Form, section string, inst map[string]string) []string {
	prefix := "ini." + section + "."
	var missing []string
	seen := map[string]bool{}
	for _, list := range [][]Entry{plan.Selectors, plan.Rest} {
		for i := range list {
			p := list[i].Param
			if p == nil || !p.Required {
				continue
			}
			srcs := p.Source.ForForm(form.ID)
			if len(srcs) == 0 {
				continue
			}
			var keys []string
			for _, src := range srcs {
				if len(src) <= len(prefix) || !strings.EqualFold(src[:len(prefix)], prefix) {
					keys = nil
					break
				}
				keys = append(keys, src[len(prefix):])
			}
			if len(keys) == 0 {
				continue
			}
			present := false
			for _, k := range keys {
				if instanceHasKey(inst, k) {
					present = true
					break
				}
			}
			if !present && !seen[keys[0]] {
				seen[keys[0]] = true
				missing = append(missing, keys[0])
			}
		}
	}
	sort.Strings(missing)
	return missing
}

// instanceHasKey — задан ли ключ в экземпляре секции, без учёта регистра имени:
// регистр ключей решает диалект (`key_case`), а реестр пишет имя как wg-quick.
func instanceHasKey(inst map[string]string, key string) bool {
	if v, ok := inst[key]; ok && v != "" {
		return true
	}
	if v, ok := inst[strings.ToLower(key)]; ok && v != "" {
		return true
	}
	for k, v := range inst {
		if v != "" && strings.EqualFold(k, key) {
			return true
		}
	}
	return false
}

// noteKey — ключ дедупа кода: (код, путь, параметры).
func noteKey(n Note) string {
	keys := make([]string, 0, len(n.Params))
	for k := range n.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(n.Code + "\x00" + n.Path)
	for _, k := range keys {
		b.WriteString("\x00" + k + "=" + n.Params[k])
	}
	return b.String()
}

// execOne — один прогон таблицы над пространством.
func execOne(plan *Plan, space *Space, form registry.Form, bodyType string, trace *Trace) (*Result, error) {
	st := &execState{
		plan:       plan,
		space:      space,
		form:       form,
		trace:      trace,
		writtenBy:  map[string]*writeMark{},
		schemeVals: map[string]interface{}{},
		bodyType:   bodyType,
		res: &Result{
			Body:       map[string]interface{}{},
			BodySource: plan.Mapper.BodySource,
			FormID:     form.ID,
			Query:      space.QueryValues(),
			Trace:      trace,
		},
	}
	st.mapperName = plan.Mapper.Scheme() + "." + plan.Mapper.Kind()
	if form.ID != "" {
		st.mapperName += "." + form.ID
	}

	// Род узла судится по ВХОДУ и потому раньше всякой таблицы: к моменту,
	// когда записи начнут снимать негодные значения, судить уже не по чему —
	// в этом весь смысл примитива.
	st.res.Kind = resolveKind(plan.Mapper.KindWhen, space)

	// scheme_sets — написание схемы задаёт присваивания (socks4/socks4a).
	st.applySchemeSets()

	// userinfo — до таблицы: её записи могут ссылаться на userinfo.* как на
	// источник, а метка из userinfo не берётся вовсе.
	st.applyUserInfo()

	// Проход A: селекторы строят тело, по которому дальше проверяется when.
	for i := range plan.Selectors {
		st.applyEntry(&plan.Selectors[i])
	}
	// Проход B: остальные записи.
	for i := range plan.Rest {
		st.applyEntry(&plan.Rest[i])
	}

	// defaults секции — то, чего не написал никто.
	st.applyDefaults()

	st.applyLabel()
	st.noteUnknownParams()
	st.noteINIDropped()

	// Селектор снял узел своим `on_invalid: drop` — раньше required: у такого
	// узла обязательные поля как раз в порядке (адрес, порт и uuid на месте), и
	// отказ по ним назвал бы человеку не ту причину. Транспорт, которого ядро
	// не умеет, делает узел неработоспособным целиком, и сказать надо про него.
	if st.dropCode != "" {
		// Код едет МАШИННЫМ полем отказа, а не подстрокой текста: нормативен в
		// ожиданиях корпуса именно он (`dropped[].code`), а `reason` — текст
		// стороны, который раннеры не сравнивают.
		//
		// Причину называет КОД, а не ветка по его имени в движке; параметр,
		// в который едет отвергнутое значение, объявляет код (`params` в
		// warnings.json), а не движок (SPEC 142 B10).
		params := map[string]string{rejectValueParam(st.dropCode): st.dropValue}
		return nil, NewReject(st.dropCode, params, rejectText(st.dropCode, params))
	}

	// required — ПОСЛЕ обоих проходов и defaults: запись объявлена
	// обязательной в теле, а не во входе, и значение туда законно приходит
	// от materialize_default или defaults секции, а не только из источника.
	if err := st.checkRequired(); err != nil {
		return nil, err
	}

	if trace != nil {
		trace.ResultEvent(st.mapperName, st.res.Body, st.res.Label, st.res.BodySource)
	}
	return st.res, nil
}

// checkRequired отвергает узел, у которого пуст путь обязательной записи.
//
// Отказ разбора, а не код деградации: ссылка без пароля у anytls или без
// адреса — не узел, и отдавать её дальше значит отдать санитайзеру заведомый
// мусор. Прежний путь отвергал такие ссылки перед разбором, поимённо
// перечисляя схемы (node_parser_core.go); здесь это свойство ЗАПИСИ.
//
// ТЕКСТ отказа берётся из `desc_en` записи, когда она его объявила.
// Причина едет ЧЕЛОВЕКУ, и «обязательное поле "uuid" пусто» отвечает не на
// его вопрос: у пустого id в Xray-подписке смысл вполне определённый —
// сервер отдал заглушку, подписка скорее всего протухла, — и прежний
// конвертер это говорил (`xrayReasonEmptyUserID`). Держать такую фразу в
// коде движка нельзя (она про диалект), выдумывать под неё новый атрибут
// незачем: `desc_en` уже есть у каждой записи и означает ровно «что это
// поле значит человеку». Нет `desc_en` — остаётся прежний текст с путём.
func (st *execState) checkRequired() error {
	// userinfo целиком: поля, которые он наполняет, приходят ПОЗИЦИЯМИ into,
	// и записи под ними у части схем нет вовсе (uuid у vless объявлен null).
	// Проверять приходится сам userinfo, а не путь тела.
	if ui := st.plan.Mapper.UserInfo; ui != nil && ui.Required && st.space.UserInfo == "" {
		return rejectMissing(userInfoField(ui), fmt.Errorf("linkmap: ссылка без userinfo"))
	}
	for _, list := range [][]Entry{st.plan.Selectors, st.plan.Rest} {
		for i := range list {
			e := &list[i]
			if e.Param == nil || !e.Param.Required {
				continue
			}
			// Запись без своего maps_to всё равно бывает обязательной:
			// `split_into` раскладывает ОДИН источник по нескольким путям
			// тела, и «обязателен» значит «хоть один из них заполнен». У
			// masque это `address` → ip/ipv6: ссылка без единого годного
			// адреса не узел, и корпус ждёт parse_error
			// (missing_address_rejected).
			if st.pathOf(e.Param) == "" && len(e.Param.SplitInto) > 0 {
				filled := false
				for p := range e.Param.SplitInto {
					if v, ok := getPath(st.res.Body, p); ok && toString(v) != "" {
						filled = true
						break
					}
				}
				if !filled {
					return rejectMissing(e.Name, fmt.Errorf("linkmap: обязательная запись %q не заполнила ни одного пути", e.Name))
				}
				continue
			}
			// То же и у записи, раскладывающей значение ВЫЕМКОЙ: своего
			// `maps_to` у неё нет, пути называет `extract.into`, и
			// «обязательна» значит «хоть один из них заполнен».
			//
			// Без этой ветки `required` у такой записи не проверялся ВООБЩЕ:
			// `pathOf` отдавал пустую строку, и проверка молча пропускалась.
			// Ровно так блок `.conf` с `[Peer]` без `Endpoint` становился
			// «узлом» с пиром без адреса и порта — узлом, который никуда не
			// соединяется (регрессия поймана TestWGConfBrokenBlockBecomes-
			// UnsupportedRecord на переводе боевого пути, SPEC 133).
			if st.pathOf(e.Param) == "" && e.Param.Extract != nil {
				filled := false
				for _, spec := range e.Param.Extract.Into {
					p := ""
					switch t := spec.(type) {
					case string:
						p = t
					case map[string]interface{}:
						p, _ = t["path"].(string)
					}
					if p == "" || strings.HasPrefix(p, "$") {
						continue
					}
					if v, ok := getPath(st.res.Body, p); ok && !isEmptyValue(v) {
						filled = true
						break
					}
				}
				if !filled {
					if reason := strings.TrimSpace(e.Param.DescEN); reason != "" {
						return rejectMissing(e.Name, fmt.Errorf("%s", reason))
					}
					return rejectMissing(e.Name, fmt.Errorf("linkmap: обязательная запись %q не заполнила ни одного пути", e.Name))
				}
				continue
			}
			path := st.pathOf(e.Param)
			if path == "" {
				continue
			}
			v, ok := getPath(st.res.Body, path)
			if !ok || isEmptyValue(v) {
				if reason := strings.TrimSpace(e.Param.DescEN); reason != "" {
					return rejectMissing(path, fmt.Errorf("%s", reason))
				}
				return rejectMissing(path, fmt.Errorf("linkmap: обязательное поле %q пусто", path))
			}
		}
	}
	return nil
}

// applySchemeSets — присваивания по написанию схемы.
func (st *execState) applySchemeSets() {
	sets := st.plan.Mapper.SchemeSets
	if len(sets) == 0 {
		return
	}
	assigns, ok := sets[st.space.Scheme]
	if !ok {
		// "*" — присваивания, общие для ВСЕХ написаний схемы. Нужны там, где
		// свойство принадлежит протоколу, а не написанию: у hysteria2 TLS
		// включён всегда (транспорт QUIC, выключить его нельзя), и параметра
		// `security` в ссылке нет вовсе. Выразить это записью нечем —
		// источника у неё не будет, — а `defaults` секции пишет ТЕЛО узла
		// поверх всего и потому не годится для структурного признака.
		assigns, ok = sets["*"]
		if !ok {
			return
		}
	}
	// Служебные ключи (`$…`) отделяются ДО присваивания: в тело они не едут,
	// их читают записи таблицы. Иначе `$default_port` уезжал литеральным
	// ключом тела, и узел терял `server_port` (Q133-44).
	//
	// Карта присваиваний принадлежит РЕЕСТРУ и общая для всех узлов — правится
	// не она, а её копия.
	body := make(map[string]interface{}, len(assigns))
	for k, v := range assigns {
		if strings.HasPrefix(k, "$") {
			st.schemeVals[k] = v
			continue
		}
		body[k] = v
	}
	st.applyAssigns("$scheme_sets", body, 0, 0, "", "")
}

// applyUserInfo раскладывает userinfo по объявленным полям.
//
// Резка по разделителю — только когда секция её объявила: у trojan пароль это
// ВЕСЬ userinfo (D133-8), и резка по ':' молча теряла пароли с двоеточием.
func (st *execState) applyUserInfo() {
	ui := st.plan.Mapper.UserInfo
	if ui == nil {
		return
	}
	raw := st.space.UserInfo
	if raw == "" {
		return
	}
	// Конвейер декодеров САМОГО userinfo — область применения уже ATOM
	// грамматики (`userinfo.decode`), и форме ничего добавлять не нужно:
	// SIP002 кодирует в base64 именно userinfo, оставляя адрес и метку
	// открытыми. Порядок объявлен секцией: percent ДО base64, потому что
	// панели экранируют '='-паддинг как %3D.
	// Разделитель как ПРИЗНАК формы: `decode_requires_separator`.
	//
	// Развилка тут не про декодер, а про ФОРМУ, и объявлена данными, потому
	// что у socks base64 отличается от открытого текста ТОЛЬКО отсутствием
	// разделителя. Признак работает в обе стороны, и обе нужны:
	//
	//   1. Разделитель УЖЕ ЕСТЬ во входе — форма открытая, конвейер не
	//      применяется вовсе. `user:pass` двоеточие в алфавит base64 не
	//      пускает, так что его наличие ДОКАЗЫВАЕТ открытую форму.
	//   2. Разделителя нет — форма под вопросом, декодер пробуется, но его
	//      результат ПРИНИМАЕТСЯ лишь тогда, когда разделитель в нём
	//      появился. Иначе декодирование считается ложным срабатыванием и
	//      значение остаётся как было.
	//
	// Без второй половины `base64?` рушит открытое ОДИНОЧНОЕ имя:
	// `socks4://useridonly@host` — законный userid socks4 (пароля у версии 4
	// нет по протоколу), но "useridonly" проходит RawStdEncoding и уезжает
	// семью байтами мусора. Ровно этой парой условий читает и v2rayN,
	// который форму и пишет: он берёт раскодированное только тогда, когда
	// оно разделилось на ДВА компонента (SocksFmt.ResolveSocksNew).
	sep := ui.DecodeRequiresSeparator
	if sep == "" || !strings.Contains(raw, sep) {
		raw = st.decodeUserInfo(ui, raw, sep)
	}
	st.space.UserInfo = raw
	if i := strings.Index(raw, ":"); i >= 0 {
		st.space.UserName, st.space.UserPass = raw[:i], raw[i+1:]
	} else {
		st.space.UserName, st.space.UserPass = raw, ""
	}

	parts := []string{raw}
	if ui.Split != nil && ui.Split.Sep != "" {
		limit := ui.Split.Limit
		if limit <= 0 {
			limit = -1
		}
		parts = strings.SplitN(raw, ui.Split.Sep, limit)
	}
	targets := ui.Into
	if len(targets) == 0 && ui.SingleInto != "" {
		targets = []string{ui.SingleInto}
	}
	st.writeUserInfoParts(ui, parts, targets, raw)
}

// decodeUserInfo прогоняет объявленный конвейер декодеров userinfo.
//
// `sep` непустой — результат принимается ТОЛЬКО с разделителем внутри
// (см. applyUserInfo): декодер, не давший разделителя, сработал ложно, и
// открытое значение возвращается нетронутым.
func (st *execState) decodeUserInfo(ui *registry.UserInfo, raw, sep string) string {
	decoded := raw
	for i, dec := range ui.Decode {
		if i >= maxDecodeDepth {
			break
		}
		next, err := decodeNamed(dec, decoded)
		if err != nil {
			// Объявленный декодер не сработал — userinfo остаётся как есть.
			// Отказ разбора здесь был бы неверен: `base64?` у ss означает
			// «попробовать», и открытый SS2022 `method:key@host` законен.
			break
		}
		decoded = next
	}
	// Разделителя в результате нет — считаем декодирование ЛОЖНЫМ.
	//
	// Открытое одиночное имя проходит base64 «успешно» и превращается в
	// мусор, а отличить его от настоящей base64 больше нечем: у обеих форм
	// один алфавит и любая длина. Признак объявлен секцией, и без него
	// остаётся только выдумывать за автора ссылки.
	if sep != "" && !strings.Contains(decoded, sep) {
		return raw
	}
	return decoded
}

// writeUserInfoParts раскладывает компоненты userinfo по объявленным целям.
func (st *execState) writeUserInfoParts(ui *registry.UserInfo, parts, targets []string, raw string) {
	// Одиночный userinfo без разделителя при объявленном single_into едет
	// туда, а не в первый into (конвенция naive/hysteria2).
	//
	// Перенаправляется САМО ПРОСТРАНСТВО, а не только цель записи: лексер
	// кладёт беспарный userinfo в `userinfo.user`, и запись `username`, читая
	// свой источник напрямую, получала бы тот же текст — узел выходил бы и с
	// username, и с password (Q133-43). Источник обязан быть одной истиной
	// для всех записей.
	if ui.SingleInto != "" && len(parts) == 1 {
		targets = []string{ui.SingleInto}
		// Какой компонент пространства несёт значение, решает ПОЗИЦИЯ цели в
		// `into`, а не её имя: имена полей принадлежат схеме, а userinfo.0 /
		// userinfo.1 — пространству. Цель вне `into` пространство не трогает.
		for i, name := range ui.Into {
			if name != ui.SingleInto {
				continue
			}
			st.space.UserName, st.space.UserPass = "", ""
			if i == 0 {
				st.space.UserName = raw
			} else {
				st.space.UserPass = raw
			}
			break
		}
	}
	for i, target := range targets {
		if i >= len(parts) || target == "" {
			continue
		}
		v := parts[i]
		if v == "" {
			continue
		}
		src := "userinfo"
		if len(targets) > 1 {
			src = "userinfo." + strconv.Itoa(i)
		}
		st.write("$userinfo", src, v, v, target, 0, 0, "")
	}
}

// applyDefaults пишет объявленные секцией значения по умолчанию туда, где
// путь остался пустым.
func (st *execState) applyDefaults() {
	if len(st.plan.Mapper.Defaults) == 0 {
		return
	}
	keys := make([]string, 0, len(st.plan.Mapper.Defaults))
	for k := range st.plan.Mapper.Defaults {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, path := range keys {
		if isReservedAssignKey(path) {
			continue
		}
		if _, taken := st.writtenBy[path]; taken {
			continue
		}
		if _, exists := getPath(st.res.Body, path); exists {
			continue
		}
		v := st.plan.Mapper.Defaults[path]
		setPath(st.res.Body, path, v)
		st.writtenBy[path] = &writeMark{entry: "$defaults", priority: 1 << 30, decl: 1 << 30}
		st.trace.Add(Event{
			Stage: StageDefault, Mapper: st.mapperName, Entry: "$defaults",
			Src: "-", Raw: nil, Val: v, Path: path, Act: ActWrite, Why: WhyDefault,
		})
	}
}

// applyEntry исполняет одну запись таблицы.
func (st *execState) applyEntry(e *Entry) {
	p := e.Param
	if p == nil {
		return
	}
	// Запись, объявленная действующей ТОЛЬКО на выходе, разбором не
	// исполняется: значение, пришедшее по ссылке, указывало бы на тег чужого
	// конфига, которого у нас нет.
	if p.RoundTripOnly == roundTripEmitOnly {
		return
	}
	st.curParam = p
	defer func() { st.curParam = nil }()

	// `deref` — значение записи есть ссылка на соседа по документу: сосед
	// кладётся в пространство ДО условия, потому что условие записи о нём и
	// спрашивает (`ref.<as>.protocol`). Не нашёлся — слоя нет, условия по
	// нему ложны, запись молчит.
	if p.Deref != nil {
		if ref, _, found := st.lookupSource(p); found {
			st.space.bindRef(p.Deref.As, p.Deref.Key, strings.TrimSpace(ref))
		}
	}

	// `$value` — СЕЛЕКТОР записи, а не условие: он выбирает, какая из
	// записей с одним `maps_to` обслуживает это значение источника
	// (`uplink_data_placement`: header/cookie — запись с implies packet-up,
	// прочее — запись «как есть»). Промах селектора — молчаливый пропуск без
	// on_when_false: значение не подавлено, его пишет другая запись.
	if pred, ok := p.When["$value"]; ok && !st.oneWhen("$value", pred) {
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
			Src: "-", Raw: nil, Val: nil, Path: nil, Act: ActSkip, Why: WhyWhenFalse,
		})
		return
	}

	// when по телу / по источнику / по $type / по $form.
	if !st.whenHolds(p.When) {
		// Код за ПОДАВЛЕНИЕ значения условием: значение во входе было, но
		// структурное правило не дало ему доехать, и молчать об этом нельзя.
		// Так `uplink_data_placement=header` при несовместимом режиме
		// снимается с кодом xhttp_param_reset — иначе поле исчезало бы тихо.
		//
		// Код ставится только когда источник И ВПРАВДУ что-то дал: запись,
		// чьё условие ложно на узле без этого параметра, ни о чём не говорит.
		if code := codeOf(p.OnWhenFalse); code != "" {
			if _, _, found := st.lookupSource(p); found {
				st.note(code, paramsOf(p.OnWhenFalse))
			}
		}
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
			Src: "-", Raw: nil, Val: nil, Path: nil, Act: ActSkip, Why: WhyWhenFalse,
		})
		return
	}

	// fold — свёртка массива объектов в поля тела (§4b): своя ветка, значение
	// записи (dialerProxy) лишь ведёт к массиву через deref.
	if p.Fold != nil {
		st.applyFold(e)
		return
	}

	// on_len_gt — массив в источнике длиннее порога: первый элемент уже в
	// base формы, остальные отброшены; код называет запись и число элементов.
	st.applyOnLenGt(e)

	// Запись со СПИСКОМ и МАССИВОМ в источнике: элементы берутся как есть.
	//
	// `jsonScalar` на массиве молчит намеренно (§4: массив НЕ приводится к
	// строке — склейка через fmt.Sprint давала `host: ["[a.com b.com]"]`,
	// Q133-16). Но запись, объявившая `list`, скаляра и не ждёт: у Xray одно
	// и то же поле пишут обоими написаниями — `httpSettings.host` бывает
	// строкой и массивом, `wireguard settings.address` всегда массив. Без
	// этой ветки массивное написание не доезжало ВООВСЕ, и потеря была
	// молчаливой: узел с `host: ["a.com","b.com"]` уходил без host, а
	// `coerce_scalar` у той же записи покрывал лишь обратный случай.
	//
	// Значение массива не проходит decode_extra и форм-семантику `+`: они
	// определены на ТЕКСТЕ параметра, а здесь элементы уже разобраны JSON'ом.
	if p.List != nil && p.Extract == nil && len(p.SplitInto) == 0 {
		if items, src, ok := st.lookupSourceList(p); ok {
			st.applyRawList(e, src, items)
			return
		}
	}

	// Запись с `type: object` и КАРТОЙ в источнике: карта едет в тело как есть.
	//
	// У входа-ссылки карту собирает `extract` из строки «H1: V1\r\nH2: V2» —
	// там она пришла текстом. У JSON-элемента она УЖЕ карта (Xray пишет
	// `headers` объектом, и ядро ждёт того же — badoption.HTTPHeader), и
	// разбирать её нечем: `jsonScalar` на объекте молчит той же нормой §4, что
	// и на массиве, и без этой ветки запись не доезжала вовсе.
	if p.Type == "object" && p.Extract == nil {
		if m, src, ok := st.lookupSourceMap(p); ok {
			st.applyRawMap(e, src, m)
			return
		}
	}

	rawVal, src, found := st.lookupSource(p)
	if found && p.Substitute != nil {
		// Плейсхолдеры в значении разрешаются ДО всего остального: и код
		// on_present, и запись в тело видят уже подставленное значение.
		// Ничего не осталось — значения нет, как если бы источник молчал.
		rawVal, found = st.substitute(p.Substitute, rawVal)
	}
	if !found {
		// Запись, объявленная только ради on_len_gt / on_present, не несёт
		// скалярного источника — lookupSource на массиве молчит, и без
		// раннего выхода applyMissing звал бы лишнюю ветку.
		if p.MapsTo != nil && p.MapsTo.ExplicitNull {
			return
		}
		st.applyMissing(e)
		return
	}

	// Декодирование поверх декодера формы, потом форм-семантика `+`. ДО
	// on_present: `value` кода — то же значение, что увидела бы запись в
	// теле, а не сырой query-текст с `+` вместо пробела (MAPPER_ENGINE.md,
	// политика декодирования `+`).
	val := st.decodeValue(p, rawVal)

	// on_present — код за САМО наличие значения, независимо от того, едет оно
	// куда-нибудь или нет. Нужен записям с `maps_to: null`: значение осознанно
	// никуда не переводится, и без кода оно исчезало бы молча.
	if code := codeOf(p.OnPresent); code != "" {
		// `value` подставляется САМИМ значением, если объявление не задало
		// его дословно: текст такого кода про значение и говорит («в секции
		// [Interface] указан DNS {value}»), а объявить его в таблице нельзя
		// — оно приходит со входом. Прочие параметры берутся из объявления
		// как есть.
		params := paramsOf(p.OnPresent)
		if _, has := params["value"]; !has {
			if params == nil {
				params = map[string]string{}
			}
			params["value"] = val
		}
		// Путь — ИМЯ ЗАПИСИ, а не путь в теле: у записи с `maps_to: null`
		// тела нет по построению, и назвать место потери больше нечем.
		// Без него две таких записи на одном узле схлопывались бы в один
		// код (дедуп идёт по паре «код, path»), и вторая потеря осталась
		// бы молчаливой.
		st.notePath(code, e.Name, params)
	}

	// on_invalid: default_from — присутствующее значение, на котором
	// выполнено условие записи, уступает сперва СЛЕДУЮЩЕМУ источнику цепочки
	// с годным значением, и лишь потом источнику default_from.
	if st.onInvalidDefaultFrom(e, src, val) {
		return
	}

	// list + extract = СПИСОК ПАР в объект тела (PRIMITIVES §0.10).
	// Перехватывается до convert: иначе list резал значение в срез, а extract
	// применялся к его печати — регулярка ловила первую пару и клала её не
	// туда, а остальные заголовки пропадали (Q133-42).
	if p.List != nil && p.Extract != nil {
		st.applyPairList(e, src, rawVal, val)
		st.applySets(e, val)
		st.applyImplies(e)
		return
	}

	// split_into — ОДИН список входа раскладывается по нескольким путям тела
	// по условию на элемент.
	//
	// Нужен там, где ядро держит раздельно то, что ссылка пишет вместе:
	// локальные адреса туннеля у masque приезжают одним `address=`, а в теле
	// это два поля по семейству — `ip` и `ipv6`. Выразить это парой записей
	// нельзя: обе читали бы один источник и обе писали бы весь список.
	if p.List != nil && len(p.SplitInto) > 0 {
		st.applySplitInto(e, src, rawVal, val)
		st.applySets(e, val)
		st.applyImplies(e)
		return
	}

	// normalize / type / value_map — перевод диалекта, не суждение.
	typed, drop := st.convert(p, val)
	if drop {
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
			Src: src, Raw: rawVal, Val: nil, Path: nil, Act: ActSkip, Why: WhyEmpty,
		})
		// value_map → null означает «ключа нет»; но sets/implies по этому
		// значению всё равно могли быть объявлены.
		st.applySets(e, val)
		return
	}

	// extract раскладывает ОДНО значение по нескольким путям.
	if p.Extract != nil {
		st.applyExtract(e, src, rawVal, toString(typed))
		st.applySets(e, val)
		st.applyImplies(e)
		return
	}

	// split_into / list / coerce / flatten / lift / sort_keys.
	if p.Flatten != nil || (p.Coerce != nil && p.Coerce.ObjectToScalar != "") {
		st.applyFlatten(e, src)
	}

	path := st.pathOf(p)
	if path == "" {
		// Запись без maps_to (служебная или осознанно никуда): sets/implies
		// остаются её единственной работой.
		st.applySets(e, val)
		st.applyImplies(e)
		if p.MapsTo != nil && p.MapsTo.ExplicitNull {
			st.trace.Add(Event{
				Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
				Src: src, Raw: rawVal, Val: typed, Path: nil, Act: ActSkip, Why: WhyNone,
			})
		}
		return
	}

	// omit_default — значение, равное дефолту ЯДРА, в тело не пишется.
	//
	// Это не суждение о годности (маппер значений не судит), а отказ от
	// лишнего ключа: `aid=0` у vmess ядро понимает так же, как отсутствие
	// alter_id, но записанный ноль попадает в тело — то есть в identity
	// узла, — и тела двух проектов на одной ссылке разъезжаются. Правило
	// объявляет запись, потому что дефолт — свойство ПОЛЯ, а не схемы.
	//
	// sets/implies при этом остаются: узел значение НЕСЁТ, просто в теле оно
	// выражается отсутствием ключа.
	if matchesOmitDefault(p.OmitDefault, typed) {
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
			Src: src, Raw: rawVal, Val: typed, Path: nil, Act: ActSkip, Why: WhyOmitDefault,
		})
		st.applySets(e, val)
		st.applyImplies(e)
		return
	}

	st.writeMerge(e.Name, src, rawVal, typed, path, p.Priority, e.Decl, "", p.Merge)
	st.applySets(e, val)
	st.applyImplies(e)
}

// matchesOmitDefault — совпадает ли значение с объявленным дефолтом.
//
// Сравнение идёт по КАНОНУ JSON, а не по Go-типу: реестр разобран
// encoding/json и отдаёт 0 как float64, а движок уже привёл значение к int
// (Q133-48). Печать обоих через json.Marshal снимает эту разницу, заодно
// давая верное сравнение строк, булевых и чисел одним правилом.
func matchesOmitDefault(raw json.RawMessage, typed interface{}) bool {
	if len(raw) == 0 {
		return false
	}
	var want interface{}
	if err := json.Unmarshal(raw, &want); err != nil {
		return false
	}
	// Массив дефолтов — «любой из перечисленных». Форма emit.omit_default
	// (список ИМЁН полей) сюда не попадает: там другое место и другой тип.
	if list, ok := want.([]interface{}); ok {
		for _, w := range list {
			if sameJSON(w, typed) {
				return true
			}
		}
		return false
	}
	return sameJSON(want, typed)
}

func sameJSON(a, b interface{}) bool {
	ab, err1 := json.Marshal(a)
	bb, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(ab) == string(bb)
}

// defaultFromValue — значение, которое объявил `default_from` записи.
//
// Имя может называть не ИСТОЧНИК, а ПУТЬ ТЕЛА: SNI по умолчанию равен адресу
// сервера, а адрес у разных форм приезжает из разных источников (`host` у
// ссылки, `json.add` у контейнера v2rayN). Написать «host» значило бы назвать
// источник ОДНОЙ формы, и у другой дефолт молча не срабатывал — так терялся
// tls.server_name у vmess. Путь тела свободен от этого: к моменту чтения его
// уже заполнила запись `server`, чей источник объявлен по формам.
func (st *execState) defaultFromValue(p *registry.Param) (string, string, bool) {
	if len(p.DefaultFrom) == 0 {
		return "", "", false
	}
	name := rawString(p.DefaultFrom)
	if name == "" {
		return "", "", false
	}
	v, ok := st.space.Lookup(name)
	if !ok || v == "" {
		if bv, hit := getPath(st.res.Body, name); hit {
			if s := toString(bv); s != "" {
				v, ok = s, true
			}
		}
	}
	if !ok || v == "" {
		return "", "", false
	}
	return name, v, true
}

// applyDefaultFrom пишет значение `default_from` в путь записи. false —
// дефолта нет (источник и путь тела пусты) либо записи некуда писать.
// merge — как у обычной записи: "" (путь за владельцем) либо "overwrite".
func (st *execState) applyDefaultFrom(e *Entry, merge string) bool {
	p := e.Param
	name, v, ok := st.defaultFromValue(p)
	if !ok {
		return false
	}
	path := st.pathOf(p)
	if path == "" {
		return false
	}
	st.writeMerge(e.Name, name, v, v, path, p.Priority, e.Decl, WhyDefault, merge)
	st.applyImplies(e)
	return true
}

// onInvalidDefaultFrom — `on_invalid: {action: default_from, when: …}`:
// ПРИСУТСТВУЮЩЕЕ значение, на котором выполнено условие, уступает (правило
// выбирает ИСТОЧНИК поля, а не судит значение: метка вместо имени хоста в
// sni= берётся не из sni=):
//
//  1. СЛЕДУЮЩЕМУ источнику цепочки записи, чьё значение условию НЕ
//     подпадает (контракт 1.1.80: `sni=метка&servername=хост` берёт хост из
//     servername=, а не адрес сервера — автор ссылки имя назвал);
//  2. источнику `default_from` записи, если годного звена дальше нет.
//
// Условие `value` судит декодированное значение записи операторами
// matches / not_matches, прочие ключи — как обычное `when`. Код ставится,
// только если on_invalid его объявил. true — значение заменено.
func (st *execState) onInvalidDefaultFrom(e *Entry, src, val string) bool {
	p := e.Param
	if actionOf(p.OnInvalid) != "default_from" {
		return false
	}
	if !st.onInvalidHolds(p, val) {
		return false
	}
	// Негодное значение уже могла положить в тот же путь другая запись того
	// же поля (общий блок tls#uri читает sni= раньше записи секции, и их
	// цепочки источников различны, так что изъятия блочной нет). Отвергнутое
	// значение уходит из тела, где бы оно ни легло: путь, занятый РОВНО им,
	// переписывается. Путь с другим значением остаётся за владельцем.
	merge := ""
	if path := st.pathOf(p); path != "" {
		if cur, has := getPath(st.res.Body, path); has && toString(cur) == val {
			merge = "overwrite"
		}
	}
	if !st.applyNextValidSource(e, src, merge) && !st.applyDefaultFrom(e, merge) {
		return false
	}
	if code := codeOf(p.OnInvalid); code != "" {
		params := paramsOf(p.OnInvalid)
		if _, has := params["value"]; !has {
			if params == nil {
				params = map[string]string{}
			}
			params["value"] = val
		}
		st.notePath(code, st.pathOf(p), params)
	}
	return true
}

// onInvalidHolds — выполнено ли условие `on_invalid.when` на значении val:
// ключ `value` судит само значение операторами matches / not_matches,
// прочие ключи — как обычное `when`.
func (st *execState) onInvalidHolds(p *registry.Param, val string) bool {
	when, _ := p.OnInvalid["when"].(map[string]interface{})
	for key, want := range when {
		if key == "value" {
			cond, _ := want.(map[string]interface{})
			if !itemMatches(cond, val) {
				return false
			}
			continue
		}
		if !st.oneWhen(key, want) {
			return false
		}
	}
	return true
}

// applyNextValidSource — звенья цепочки источников записи ПОСЛЕ src, по
// порядку: первое присутствующее непустое значение, на котором условие
// on_invalid НЕ выполнено, пишется в путь записи тем же переводом
// (decode → convert), что и обычное значение. false — годного звена нет
// (src — последнее звено, либо дальше только пустые и негодные значения).
func (st *execState) applyNextValidSource(e *Entry, src, merge string) bool {
	p := e.Param
	path := st.pathOf(p)
	if path == "" || src == "" {
		return false
	}
	names := p.Source.ForForm(st.form.ID)
	after := false
	for _, name := range names {
		name = st.substituteBase(name)
		if !after {
			after = name == src
			continue
		}
		raw, ok := st.space.Lookup(name)
		if !ok || (strings.TrimSpace(raw) == "" && p.Empty != "significant") {
			continue
		}
		val := st.decodeValue(p, raw)
		if st.onInvalidHolds(p, val) {
			continue
		}
		typed, drop := st.convert(p, val)
		if drop {
			continue
		}
		st.writeMerge(e.Name, name, raw, typed, path, p.Priority, e.Decl, "", merge)
		st.applySets(e, val)
		st.applyImplies(e)
		return true
	}
	return false
}

// applyMissing — источник промолчал: materialize_default, default_from, sets по
// пустому значению.
func (st *execState) applyMissing(e *Entry) {
	p := e.Param

	// on_empty — код за ПУСТОЕ либо отсутствующее значение. Узел остаётся:
	// «поля нет» бывает и нормой, и признаком протухшей подписки, и
	// различить это может только человек — значит место кода, а не
	// отбраковки. Путь берётся из maps_to, иначе — имя записи: у записи без
	// пути назвать место потери больше нечем.
	if code := codeOf(p.OnEmpty); code != "" {
		path := st.pathOf(p)
		if path == "" {
			path = e.Name
		}
		st.notePath(code, path, paramsOf(p.OnEmpty))
	}

	// default_from — источник значения по умолчанию (эвристика SNI у trojan
	// выражается именно им, а не веткой кода).
	if st.applyDefaultFrom(e, "") {
		return
	}

	// default_when — дефолт с УСЛОВИЕМ. Сегодня условие одно: `absent:
	// true`, то есть «источник молчал», а мы как раз здесь. Значение берётся
	// из самого объявления, потому что это НЕ дефолт ядра, а конвенция обеих
	// сторон: у masque `profile: cloudflare`, `vhttp: h3` и `mtu: 1280`
	// входят в тела живых узлов и в их identity, и не написать их значило бы
	// переписать каждый такой узел.
	if len(p.DefaultWhen) > 0 && p.MaterializeDefault {
		if absent, _ := p.DefaultWhen["absent"].(bool); absent {
			if val, has := p.DefaultWhen["value"]; has {
				if path := st.pathOf(p); path != "" {
					// Дефолт ЗАПОЛНЯЕТ ПУСТОТУ, а не спорит за путь: схема
					// «маппер записывает дефолт, даже когда источник молчал»
					// про молчащий источник и говорит. Путь, который уже
					// занят НАСТОЯЩИМ значением, он не трогает — иначе
					// порядок объявления двух записей решал бы, доедет ли до
					// тела прочитанное значение. Так и было: у формы
					// `conf_b64` порт пира приезжает выемкой из `Endpoint`
					// («91.247.235.94:51821»), а объявленный выше `peer_port`
					// перебивал его своим 51820 — узел молча уходил на
					// дефолтный порт.
					if _, taken := getPath(st.res.Body, path); taken {
						by := "-"
						if mark := st.writtenBy[path]; mark != nil {
							by = mark.entry
						}
						st.trace.Add(Event{
							Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
							Src: "-", Val: val, Path: path, Act: ActSkip,
							Why: WhyLowerPriority(by),
						})
						return
					}
					out := val
					switch {
					case p.List != nil:
						// Дефолт записи со СПИСКОМ разбирается тем же
						// разделителем, что и значение источника: иначе
						// `allowed_ips` приезжал бы в тело одной строкой
						// "0.0.0.0/0,::/0", а ядро ждёт массив CIDR.
						out = st.buildList(p, toString(val))
					case p.Type != "":
						conv, drop := convertType(p.Type, toString(val))
						if drop {
							return
						}
						out = conv
					}
					st.write(e.Name, "-", "", out, path, p.Priority, e.Decl, WhyDefault)
					st.applyImplies(e)
					return
				}
			}
		}
	}

	if p.MaterializeDefault {
		// Значение дефолта берётся из sets[""] секции либо из value_map[""].
		if assigns, ok := p.Sets[""]; ok {
			st.applyAssigns(e.Name, assigns, p.Priority, e.Decl, WhyMaterializeDefault, p.Merge)
			return
		}
		// value_map[""] — перевод ПУСТОГО значения. Записи, у которой нет
		// sets, он и служит дефолтом: у vmess `security` объявлен
		// `value_map: {"": "auto", …}`, то есть «нет значения — auto», и
		// ключ обязан появиться в теле (у ядра поле без omitempty, а
		// санитайзер за его отсутствие валит узел кодом field_missing).
		// Прежде ветки не было, и материализация молча не происходила:
		// корпус видел field_missing на восьми кейсах формы v2rayN, где
		// панель ключ scy вовсе не пишет.
		if mapped, hit, isNull := applyValueMapCase(p.ValueMap, "", p.ValueMapCase != "sensitive"); hit && !isNull {
			if path := st.pathOf(p); path != "" {
				typed := interface{}(mapped)
				if p.Type != "" {
					conv, drop := convertType(p.Type, mapped)
					if drop {
						return
					}
					typed = conv
				}
				st.write(e.Name, "-", "", typed, path,
					p.Priority, e.Decl, WhyMaterializeDefault)
				st.applyImplies(e)
				return
			}
		}
		// Дефолт написания схемы (`$default_port` из scheme_sets) — там, где
		// одна схема несёт два написания с разными портами (Q133-44).
		if v, ok := st.schemeVals[schemeValDefaultPort]; ok {
			if path := st.pathOf(p); path != "" {
				typed := v
				if p.Type != "" {
					conv, drop := convertType(p.Type, toString(v))
					if drop {
						return
					}
					typed = conv
				}
				st.write(e.Name, schemeValDefaultPort, v, typed, path,
					p.Priority, e.Decl, WhyMaterializeDefault)
				st.applyImplies(e)
				return
			}
		}
	}

	// sets[""] — присваивания «источник молчал» (так security="" даёт
	// tls.enabled у trojan).
	if assigns, ok := p.Sets[""]; ok {
		st.applyAssigns(e.Name, assigns, p.Priority, e.Decl, "", p.Merge)
		return
	}

	st.trace.Add(Event{
		Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
		Src: "-", Raw: nil, Val: nil, Path: nil, Act: ActSkip, Why: WhyEmpty,
	})
}

// applySets — присваивания по ЗНАЧЕНИЮ.
func (st *execState) applySets(e *Entry, val string) {
	if len(e.Param.Sets) == 0 {
		return
	}
	assigns, ok := e.Param.Sets[val]
	if !ok {
		// Значение читается fold-case: `security=NONE` в живых списках.
		low := strings.ToLower(val)
		for k, v := range e.Param.Sets {
			if strings.ToLower(k) == low {
				assigns, ok = v, true
				break
			}
		}
	}
	if !ok {
		return
	}
	st.applyAssigns(e.Name, assigns, e.Param.Priority, e.Decl, "", e.Param.Merge)
}

// applyImplies — присваивания по НАЛИЧИЮ.
func (st *execState) applyImplies(e *Entry) {
	if len(e.Param.Implies) == 0 {
		return
	}
	code := codeOf(e.Param.OnImpliesWritten)
	if code == "" {
		st.applyAssigns(e.Name, e.Param.Implies, e.Param.Priority, e.Decl, "", e.Param.Merge)
		return
	}
	// Код ставится за ФАКТ дописывания, а не за наличие implies: при занятом
	// пути присваивание проигрывает владельцу, и сообщать не о чем. Так
	// xhttp_mode_forced_packet_up появляется только там, где режим сочинили
	// мы, а не назвала ссылка.
	before := st.snapshotPaths(e.Param.Implies)
	st.applyAssigns(e.Name, e.Param.Implies, e.Param.Priority, e.Decl, "", e.Param.Merge)
	if st.changedAny(e.Param.Implies, before) {
		st.note(code, paramsOf(e.Param.OnImpliesWritten))
	}
}

// snapshotPaths запоминает значения путей присваивания до записи.
func (st *execState) snapshotPaths(assigns map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(assigns))
	for path := range assigns {
		if v, ok := getPath(st.res.Body, path); ok {
			out[path] = v
		}
	}
	return out
}

// changedAny — хоть один путь присваивания изменился.
func (st *execState) changedAny(assigns map[string]interface{}, before map[string]interface{}) bool {
	for path := range assigns {
		now, ok := getPath(st.res.Body, path)
		was, had := before[path]
		if ok != had || toString(now) != toString(was) {
			return true
		}
	}
	return false
}

// applyAssigns кладёт набор присваиваний. null СНИМАЕТ путь — это отличается
// от «не писать» (MAPPER_ENGINE.md §7, G2).
// isReservedAssignKey — имя, которое присваивание НЕ пишет в тело.
//
// Два префикса, и оба означают «это не путь тела»: `$` — служебное значение
// для записей таблицы, `_` — прозаическая сноска автора реестра. Проверка
// одна на все приёмы присваивания, потому что вопрос про ИМЯ, а не про то,
// каким приёмом оно попало в карту.
func isReservedAssignKey(path string) bool {
	return strings.HasPrefix(path, "$") || strings.HasPrefix(path, "_")
}

func (st *execState) applyAssigns(entry string, assigns map[string]interface{}, priority, decl int, why, merge string) {
	paths := make([]string, 0, len(assigns))
	for k := range assigns {
		paths = append(paths, k)
	}
	sort.Strings(paths)
	for _, path := range paths {
		// СЛУЖЕБНОЕ ИМЯ В ТЕЛО НЕ ЕДЕТ — на любом уровне и у любого приёма
		// присваивания (`sets`, `implies`, `scheme_sets`, `defaults`).
		//
		// `$…` — значение для записей таблицы, а не путь тела (`$default_port`
		// у http); `_…` — прозаическая сноска рядом с присваиваниями, которую
		// сторона вправе положить где угодно (находка LxBox 21.09.2026).
		// Отсечение стояло ТОЛЬКО у scheme_sets, и ровно там оно однажды
		// понадобилось (Q133-44): ключ уезжал в тело литералом, и узел терял
		// server_port. Остальные приёмы шли той же дорогой и ждали своей
		// очереди — теперь правило общее для всех, потому что оно про ИМЯ, а
		// не про приём.
		if isReservedAssignKey(path) {
			continue
		}
		v := assigns[path]
		if v == nil {
			delPath(st.res.Body, path)
			delete(st.writtenBy, path)
			st.trace.Add(Event{
				Stage: StageSets, Mapper: st.mapperName, Entry: entry,
				Src: "-", Raw: nil, Val: nil, Path: path, Act: ActRemove, Why: why,
			})
			continue
		}
		// Вложенное объявление {value, implicit} — значение подставлено
		// конвенцией; на эмите оно не пишется.
		if obj, ok := v.(map[string]interface{}); ok {
			if inner, has := obj["value"]; has {
				v = inner
			}
		}
		// Ссылка на источник вместо литерала: "$host" означает «значение
		// источника host», а не строку из пяти символов. Нужна там, где
		// присваивание подставляет не константу, а часть самого входа
		// (SNI = адрес сервера у naive).
		if s, ok := v.(string); ok && strings.HasPrefix(s, "$") {
			if got, found := st.space.Lookup(strings.TrimPrefix(s, "$")); found {
				v = got
			} else {
				// Источник промолчал — писать литерал "$host" в тело нельзя:
				// это мусор, который уедет в конфиг.
				st.trace.Add(Event{
					Stage: StageSets, Mapper: st.mapperName, Entry: entry,
					Src: s, Raw: nil, Val: nil, Path: path, Act: ActSkip, Why: WhyEmpty,
				})
				continue
			}
		}
		st.writeAssign(entry, v, path, priority, decl, why, merge)
	}
}

// applyPairList собирает объект тела из СПИСКА ПАР одного параметра ссылки
// (PRIMITIVES §0.10): `list` режет значение на элементы, `extract` разбирает
// каждый, группы `$key` / `$value` строят пару.
//
// Годность пары решает сама РЕГУЛЯРКА записи, а не код движка: алфавит имени
// заголовка и запрет CR/LF/NUL в значении — свойства формата, и место им в
// объявлении (Q133-41). Не совпавший элемент пропускается, остальные живут;
// `on_item_invalid` ставит код ОДИН раз на узел, о первом отброшенном.
func (st *execState) applyPairList(e *Entry, src string, raw interface{}, val string) {
	p := e.Param
	path := st.pathOf(p)
	if path == "" {
		return
	}
	re, err := compileShared(p.Extract.Re)
	if err != nil {
		return
	}
	keyGroup, valGroup := "", ""
	for name, spec := range p.Extract.Into {
		switch spec {
		case "$key":
			keyGroup = name
		case "$value":
			valGroup = name
		}
	}
	if keyGroup == "" {
		return
	}

	sep := p.List.Sep
	if sep == "" {
		sep = ","
	}
	out := map[string]interface{}{}
	dropped := false
	for _, item := range strings.Split(val, sep) {
		if strings.TrimSpace(item) == "" {
			continue
		}
		m := re.FindStringSubmatch(item)
		if m == nil {
			dropped = true
			continue
		}
		key, value := "", ""
		for gi, name := range re.SubexpNames() {
			switch name {
			case keyGroup:
				key = strings.TrimSpace(m[gi])
			case valGroup:
				value = strings.TrimSpace(m[gi])
			}
		}
		if key == "" {
			dropped = true
			continue
		}
		out[key] = value
	}
	if dropped {
		if code := codeOf(p.OnItemInvalid); code != "" {
			st.note(code, paramsOf(p.OnItemInvalid))
		}
	}
	if len(out) == 0 {
		// Ни одной годной пары — ключа в теле нет вовсе (так вёл себя и
		// прежний путь: parseNaiveExtraHeaders возвращал nil).
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
			Src: src, Raw: raw, Val: nil, Path: path, Act: ActSkip, Why: WhyEmpty,
		})
		return
	}
	// `sort_keys` здесь не исполняется отдельным шагом: канон сериализации
	// (WriteCanonicalJSON) и так печатает ключи карты по порядку, и объект
	// пар доезжает до тела картой. Атрибут остаётся объявлением НОРМЫ для
	// эмита и для LxBox, где карта порядок несёт.
	st.write(e.Name, src, raw, out, path, p.Priority, e.Decl, "")
}

// applyExtract раскладывает значение регуляркой с именованными группами.
func (st *execState) applyExtract(e *Entry, src, raw, val string) {
	re, err := compileShared(e.Param.Extract.Re)
	if err != nil {
		return
	}
	m := re.FindStringSubmatch(val)
	if m == nil {
		// `take_all` — значение не разложилось, но выбрасывать его нельзя:
		// оно осмысленно ЦЕЛИКОМ. Так в wg-quick читается ГОЛЫЙ IPv6 в
		// Endpoint: несколько ':' без скобок, и отличить адрес от пары
		// «хост:порт» нечем, поэтому вся строка идёт адресом, а порт берётся
		// из `defaults` записи.
		if actionOf(e.Param.OnNoMatch) == "take_all" {
			st.applyExtractTakeAll(e, src, raw, val)
			return
		}
		if code := codeOf(e.Param.OnNoMatch); code != "" {
			st.note(code, nil)
		}
		return
	}
	names := re.SubexpNames()
	// Значения групп по ИМЕНИ: их читает prepend_group.
	byName := map[string]string{}
	for gi, name := range names {
		if gi > 0 && name != "" {
			byName[name] = m[gi]
		}
	}
	// Порядок групп = порядок в регулярке: он объявлен автором записи и
	// потому нормативен.
	for gi, name := range names {
		if gi == 0 || name == "" {
			continue
		}
		spec, ok := e.Param.Extract.Into[name]
		if !ok {
			continue
		}
		g := m[gi]
		if g == "" {
			continue
		}
		st.applyExtractGroup(e, src, raw, name, g, spec, byName)
	}
}

// applyExtractTakeAll кладёт НЕРАЗЛОЖИВШЕЕСЯ значение целиком.
//
// Случай один и он настоящий: голый IPv6 в `Endpoint` файла wg-quick.
// Несколько ':' без скобок, и отличить адрес от пары «хост:порт» нечем —
// значит вся строка есть адрес, а порт берётся из `defaults` записи.
// Выбросить её было бы хуже всего: узел с рабочим адресом просто исчез бы.
//
// `defaults` пишутся с приоритетом записи и потому проигрывают тому, что
// уже заняло путь: это ДОПОЛНЕНИЕ недостающего, а не переназначение.
func (st *execState) applyExtractTakeAll(e *Entry, src, raw, val string) {
	spec := e.Param.OnNoMatch
	path, _ := spec["into"].(string)
	if path == "" {
		return
	}
	st.write(e.Name, src, raw, val, path, e.Param.Priority, e.Decl, "")
	defs, _ := spec["defaults"].(map[string]interface{})
	for p, dv := range defs {
		st.write(e.Name+"."+p, src, raw, dv, p, e.Param.Priority, e.Decl, "")
	}
	if code := codeOf(spec); code != "" {
		st.note(code, nil)
	}
}

// applyExtractGroup кладёт одну группу: либо строкой-путём, либо объектом
// {path, type, implies}.
func (st *execState) applyExtractGroup(e *Entry, src, raw, group, val string, spec interface{}, groups map[string]string) {
	switch t := spec.(type) {
	case string:
		st.write(e.Name+"."+group, src, raw, val, t, e.Param.Priority, e.Decl, "")
	case map[string]interface{}:
		path, _ := t["path"].(string)
		if path == "" {
			return
		}
		// prepend_group — значение ДРУГОЙ группы приписывается спереди.
		//
		// Нужно там, где одна величина разрезана регуляркой на две части,
		// и вторая часть без первой бессмысленна: multi-port authority
		// `host:443,20000-30000` даёт `first=443` (он же `server_port`) и
		// `spec=,20000-30000`. Список портов узла — ОБЕ части вместе, то
		// есть «443,20000-30000». Без этого в тело уезжал бы хвост
		// `-50000` вместо пары `20000:50000` (корпус
		// authority_port_range).
		//
		// Склейка делается ДО нормализации и резки списка: приписывается
		// кусок ТЕКСТА, а не готовый элемент, и разделитель уже стоит в
		// самом хвосте (`,` или `-`), потому что его захватила регулярка.
		if from, _ := t["prepend_group"].(string); from != "" {
			if head, ok := groups[from]; ok && head != "" {
				val = head + val
			}
		}
		var out interface{} = val
		// normalize у группы — та же форма значения, что и у записи.
		if n, _ := t["normalize"].(string); n != "" {
			if ls := listSpecOf(t); ls != nil {
				out = st.buildListWith(ls, n, val)
			} else {
				val = normalizeValue(n, val)
				out = val
			}
		} else if ls := listSpecOf(t); ls != nil {
			out = st.buildListWith(ls, "", val)
		}
		if typ, _ := t["type"].(string); typ != "" {
			conv, drop := convertType(typ, val)
			if drop {
				if code := codeOf(mapOf(t["on_invalid"])); code != "" {
					st.note(code, nil)
				}
				return
			}
			out = conv
		}
		st.write(e.Name+"."+group, src, raw, out, path, e.Param.Priority, e.Decl, "")
		// Код за САМО срабатывание группы: узел описан иначе, чем во входе,
		// и человеку надо об этом сказать. Так `?ed=N` в пути ws становится
		// max_early_data + early_data_header_name (ws_early_data_converted).
		if code, _ := t["code"].(string); code != "" {
			st.note(code, nil)
		}
		if impl, ok := t["implies"].(map[string]interface{}); ok {
			st.applyAssigns(e.Name+"."+group, impl, e.Param.Priority, e.Decl, "", e.Param.Merge)
		}
	}
}

// applyFlatten разворачивает члены вложенного объекта в плоский слой
// пространства: дальше их читают обычные записи по своим source.
func (st *execState) applyFlatten(e *Entry, src string) {
	rawVal, ok := st.space.LookupRaw(src)
	if !ok {
		return
	}
	obj, ok := rawVal.(map[string]interface{})
	if !ok {
		return
	}
	for _, key := range e.Param.Flatten {
		inner, ok := obj[key].(map[string]interface{})
		if !ok {
			continue
		}
		for k, v := range inner {
			if _, exists := obj[k]; exists {
				continue
			}
			obj[k] = v
		}
	}
}

// lookupSource — значение по цепочке источников записи.
//
// Цепочка «первый НЕПУСТОЙ»: так читает и сегодняшний queryParam, и корпус на
// этом стоит (sni → peer → host). Возвращает (сырое значение, имя
// сработавшего источника, найдено ли).
func (st *execState) lookupSource(p *registry.Param) (string, string, bool) {
	names := p.Source.ForForm(st.form.ID)
	for _, name := range names {
		name = st.substituteBase(name)
		v, ok := st.space.Lookup(name)
		if !ok {
			continue
		}
		// «Пусто = отсутствует», опт-аут `empty: "significant"`.
		if strings.TrimSpace(v) == "" && p.Empty != "significant" {
			continue
		}
		return v, name, true
	}
	// Алиасы записи — те же источники под другими именами параметра.
	if len(p.Aliases) > 0 {
		for _, alias := range p.Aliases {
			for _, name := range names {
				if !strings.HasPrefix(name, "query.") {
					continue
				}
				v, ok := st.space.Lookup("query." + alias)
				if !ok {
					continue
				}
				if strings.TrimSpace(v) == "" && p.Empty != "significant" {
					continue
				}
				return v, "query." + alias, true
			}
		}
	}
	return "", "", false
}

// lookupSourceList — значение записи со `list`, когда источник МАССИВ.
//
// Цепочка та же, что у lookupSource, и правило то же: первый источник, который
// дал непустой массив. Скаляр здесь НЕ подхватывается — его ведёт lookupSource
// своим путём, и перехватить его тут значило бы обойти decode_extra.
//
// Пустой массив считается отсутствием значения, как пустая строка у скаляра:
// `allowedIPs: []` у Xray означает «поле не заполнено», а не «маршрутизировать
// нечего», и materialize_default обязан сработать по ветке applyMissing.
func (st *execState) lookupSourceList(p *registry.Param) ([]interface{}, string, bool) {
	for _, name := range p.Source.ForForm(st.form.ID) {
		name = st.substituteBase(name)
		raw, ok := st.space.LookupRaw(name)
		if !ok {
			continue
		}
		arr, ok := raw.([]interface{})
		if !ok || len(arr) == 0 {
			continue
		}
		return arr, name, true
	}
	return nil, "", false
}

// applyRawList пишет в тело список, пришедший МАССИВОМ, применяя к каждому
// элементу те же normalize/item, что buildList применяет к куску строки.
//
// `sep` к массиву не применяется: разделитель — свойство СТРОКОВОГО написания,
// и резать по нему уже разобранный элемент значило бы ломать значение, внутри
// которого запятая законна.
func (st *execState) applyRawList(e *Entry, src string, items []interface{}) {
	p := e.Param
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		s := toString(item)
		if strings.TrimSpace(s) == "" {
			continue
		}
		if p.Normalize != "" {
			s = normalizeValue(p.Normalize, s)
		}
		if p.List.Item != "" {
			conv, drop := convertType(p.List.Item, s)
			if drop {
				continue
			}
			out = append(out, conv)
			continue
		}
		out = append(out, s)
	}
	// Объявленная длина не сошлась — решает `on_invalid` записи, как у
	// строкового написания: `reserved` из двух элементов ядру не годится.
	if p.List.Len > 0 && len(out) != p.List.Len {
		if actionOf(p.OnInvalid) != "keep" {
			st.trace.Add(Event{
				Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
				Src: src, Raw: items, Val: nil, Path: nil, Act: ActSkip, Why: WhyEmpty,
			})
			return
		}
	}
	if len(out) == 0 {
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
			Src: src, Raw: items, Val: nil, Path: nil, Act: ActSkip, Why: WhyEmpty,
		})
		return
	}
	path := st.pathOf(p)
	if path == "" {
		st.applySets(e, toString(items))
		st.applyImplies(e)
		return
	}
	st.write(e.Name, src, items, out, path, p.Priority, e.Decl, "")
	st.applySets(e, toString(items))
	st.applyImplies(e)
}

// lookupSourceMap — значение записи с `type: object`, когда источник КАРТА.
// Правила цепочки те же, что у lookupSourceList; пустая карта = нет значения.
func (st *execState) lookupSourceMap(p *registry.Param) (map[string]interface{}, string, bool) {
	for _, name := range p.Source.ForForm(st.form.ID) {
		name = st.substituteBase(name)
		raw, ok := st.space.LookupRaw(name)
		if !ok {
			continue
		}
		m, ok := raw.(map[string]interface{})
		if !ok || len(m) == 0 {
			continue
		}
		return m, name, true
	}
	return nil, "", false
}

// applyRawMap пишет карту источника в тело.
//
// Значения НЕ приводятся к строке: у ядра `headers` — map[string]listable_string,
// то есть значением законны и строка, и массив строк, и Xray пишет оба. Привести
// их здесь значило бы решить за ядро, какую форму оно примет, — а `sort_keys`
// над картой обеспечивает сам сериализатор тела (порядок ключей входит в
// identity).
func (st *execState) applyRawMap(e *Entry, src string, m map[string]interface{}) {
	p := e.Param
	path := st.pathOf(p)
	if path == "" {
		st.applySets(e, "")
		st.applyImplies(e)
		return
	}
	out := withoutKeys(m, p.OmitKeys)
	if len(out) == 0 {
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: e.Name,
			Src: src, Raw: m, Val: nil, Path: nil, Act: ActSkip, Why: WhyEmpty,
		})
		return
	}
	st.write(e.Name, src, m, out, path, p.Priority, e.Decl, "")
	st.applySets(e, "")
	st.applyImplies(e)
}

// withoutKeys — копия карты без названных ключей (регистр не значим).
func withoutKeys(m map[string]interface{}, omit []string) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		if !containsFold(omit, k) {
			out[k] = v
		}
	}
	return out
}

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
	case "ini", "json":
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

// pathOf — целевой путь записи с учётом карты по типу тела.
func (st *execState) pathOf(p *registry.Param) string {
	if p.MapsTo == nil {
		return ""
	}
	if p.MapsTo.Path != "" {
		return p.MapsTo.Path
	}
	if len(p.MapsTo.ByType) > 0 {
		return p.MapsTo.ByType[st.bodyType]
	}
	return ""
}

// write кладёт значение в тело, разрешая конфликт двух записей в один путь.
func (st *execState) write(entry, src string, raw, val interface{}, path string, priority, decl int, why string) {
	st.writeMerge(entry, src, raw, val, path, priority, decl, why, "")
}

func (st *execState) writeMerge(entry, src string, raw, val interface{}, path string, priority, decl int, why, merge string) {
	if !st.claim(entry, path, priority, decl, merge) {
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: entry,
			Src: src, Raw: raw, Val: val, Path: path, Act: ActSkip,
			Why: WhyLowerPriority(st.writtenBy[path].entry),
		})
		return
	}
	val = st.mergeInto(path, val, merge)
	act := ActWrite
	if _, exists := getPath(st.res.Body, path); exists {
		act = ActOverride
	}
	setPath(st.res.Body, path, val)
	st.trace.Add(Event{
		Stage: StageField, Mapper: st.mapperName, Entry: entry,
		Src: src, Raw: raw, Val: val, Path: path, Act: act, Why: orDash(why),
	})
}

// writeAssign — то же для присваивания из sets/implies (стадия трассы иная).
func (st *execState) writeAssign(entry string, val interface{}, path string, priority, decl int, why, merge string) {
	if !st.claim(entry, path, priority, decl, merge) {
		st.trace.Add(Event{
			Stage: StageSets, Mapper: st.mapperName, Entry: entry,
			Src: "-", Raw: nil, Val: val, Path: path, Act: ActSkip,
			Why: WhyLowerPriority(st.writtenBy[path].entry),
		})
		return
	}
	val = st.mergeInto(path, val, merge)
	act := ActWrite
	if _, exists := getPath(st.res.Body, path); exists {
		act = ActOverride
	}
	setPath(st.res.Body, path, val)
	st.trace.Add(Event{
		Stage: StageSets, Mapper: st.mapperName, Entry: entry,
		Src: "-", Raw: nil, Val: val, Path: path, Act: act, Why: orDash(why),
	})
}

// mergeInto исполняет `merge: append`/`prepend` — слияние со ЗНАЧЕНИЕМ,
// которое уже лежит в пути, а не его замену.
//
// Норма MAPPER_ENGINE.md §7: `merge` решает, что делать с ЗАНЯТЫМ путём, и
// `append`/`prepend` отличаются от `overwrite` ровно тем, что старое значение
// остаётся. Без этого обе формы вели себя как `overwrite`: multi-port из
// authority (`host:443,20000-30000`) молча вытеснялся диапазонами `?mport=`,
// и port-hopping терял половину диапазонов без единого кода.
//
// Сливаются только СПИСКИ: путь-скаляр списком не становится (это была бы
// смена типа тела), и у него побеждает пришедшее значение, как при
// `overwrite` — merge разрешает спор за путь, а не меняет его форму.
func (st *execState) mergeInto(path string, val interface{}, merge string) interface{} {
	if merge != "append" && merge != "prepend" {
		return val
	}
	prev, ok := getPath(st.res.Body, path)
	if !ok {
		return val
	}
	pl, ok1 := asValueList(prev)
	vl, ok2 := asValueList(val)
	if !ok1 || !ok2 {
		return val
	}
	out := make([]interface{}, 0, len(pl)+len(vl))
	if merge == "prepend" {
		out = append(out, vl...)
		out = append(out, pl...)
	} else {
		out = append(out, pl...)
		out = append(out, vl...)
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

// claim решает, кто владеет путём.
//
// Норма MAPPER_ENGINE.md §7: `priority` (МЕНЬШЕ = раньше), при равном
// приоритете — порядок объявления, а что делать с ЗАНЯТЫМ путём, решает
// `merge` (`keep_first` по умолчанию). То есть первый писавший держит путь,
// пока пришедший позже явно не объявил `overwrite`.
//
// Правило «sets побеждает» неверно: побеждает не источник значения, а
// объявленный порядок.
func (st *execState) claim(entry, path string, priority, decl int, merge string) bool {
	prev, taken := st.writtenBy[path]
	if !taken {
		st.writtenBy[path] = &writeMark{entry: entry, priority: priority, decl: decl}
		return true
	}
	// Запись, которая по порядку ДОЛЖНА была идти раньше занявшей путь,
	// всё равно её перебивает: порядок исполнения и порядок объявления в
	// пределах одного прохода совпадают, поэтому сюда попадает только
	// селектор против записи прохода B — и он объявлен раньше.
	earlier := priority < prev.priority || (priority == prev.priority && decl < prev.decl)
	if earlier {
		st.writtenBy[path] = &writeMark{entry: entry, priority: priority, decl: decl}
		return true
	}
	switch merge {
	case "overwrite", "prepend", "append":
		st.writtenBy[path] = &writeMark{entry: entry, priority: priority, decl: decl}
		return true
	}
	return false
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
		return st.whenOperator(got, present, w)
	}
	return false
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

// whenOperator — операторы условия: in / not_in / present / absent / lt / gt.
func (st *execState) whenOperator(got interface{}, present bool, spec map[string]interface{}) bool {
	if list, ok := spec["in"].([]interface{}); ok {
		if !present {
			return false
		}
		return valueInList(got, list)
	}
	if list, ok := spec["not_in"].([]interface{}); ok {
		if !present {
			return true
		}
		return !valueInList(got, list)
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

// isSourceName — ключ адресует ВХОД, а не тело.
func isSourceName(key string) bool {
	for _, p := range []string{"query.", "json.", "ini.", "userinfo", "context.", "ref."} {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	switch key {
	case "scheme", "authority", "host", "port", "port_raw", "path", "fragment", "hint":
		return true
	}
	return false
}

// applyLabel собирает метку по цепочке источников.
func (st *execState) applyLabel() {
	spec := st.plan.Mapper.Label
	if spec == nil {
		return
	}
	// Звено цепочки считается ОТВЕТИВШИМ только после нормализации.
	//
	// Прежде нормализация шла ПОСЛЕ выбора, и звено занимало место сырым:
	// у tuic цепочка объявлена ["fragment", "path"], а ссылка
	// `tuic://…@host/?reduce_rtt=1` несёт путь «/» и не несёт фрагмента —
	// узел получал имя «/». То же и с пробельной подсказкой: она глушила
	// следующие звенья, ничего не дав взамен. Пусто после нормализации —
	// значит звено не ответило, и слово переходит дальше.
	for _, name := range spec.Source.ForForm(st.form.ID) {
		// Имя-НЕ-источник читается из УЖЕ ПОСТРОЕННОГО тела — тем же
		// правилом, по которому их различает `when` (isSourceName).
		//
		// Нужно там, где звено метки это не сырое значение входа, а его
		// РАЗОБРАННАЯ часть: у формы `.conf` имя безымянного узла берётся с
		// хоста Endpoint, а во входе `Endpoint` лежит целиком,
		// «91.247.235.94:51821». Сырое звено дало бы узлу имя с портом;
		// хост из него уже выделен выемкой в peers[].address, и читать надо
		// его, а не резать значение второй раз своим правилом.
		var v string
		var ok bool
		if isSourceName(name) {
			v, ok = st.space.Lookup(st.substituteBase(name))
		} else if raw, has := getPath(st.res.Body, name); has {
			v, ok = toString(raw), true
		}
		if !ok || v == "" {
			continue
		}
		cand := v
		for _, n := range spec.Normalize {
			cand = normalizeValue(n, cand)
		}
		// Путь «/» — не имя: это остаток синтаксиса ссылки. Отдельного
		// правила для него не нужно — его снимает та же чистка, что и
		// пробелы, если объявить её частью выбора.
		if strings.Trim(cand, "/") == "" {
			continue
		}
		st.res.Label = cand
		st.trace.Add(Event{
			Stage: StageLabel, Mapper: st.mapperName, Entry: "$label",
			Src: name, Raw: v, Val: cand, Path: nil, Act: ActWrite, Why: WhyNone,
		})
		break
	}
	if len(spec.ValueMap) > 0 {
		// Замены идут подстрокой и потому не независимы: при пересекающихся
		// ключах исход решает порядок, а обход Go-карты его не даёт вовсе.
		// Порядок тот же, что у префиксов value_map (длинный раньше
		// короткого), чтобы частный ключ не проигрывал своему началу; равные
		// длины разводятся алфавитом — лишь бы результат был один и тот же
		// от запуска к запуску.
		froms := make([]string, 0, len(spec.ValueMap))
		for from := range spec.ValueMap {
			froms = append(froms, from)
		}
		sort.Slice(froms, func(i, j int) bool {
			if len(froms[i]) != len(froms[j]) {
				return len(froms[i]) > len(froms[j])
			}
			return froms[i] < froms[j]
		})
		for _, from := range froms {
			if s, ok := spec.ValueMap[from].(string); ok {
				st.res.Label = strings.ReplaceAll(st.res.Label, from, s)
			}
		}
	}
	if spec.Fallback != nil {
		st.res.LabelFallback = spec.Fallback.Template
	}
}

// noteUnknownParams ставит код на каждый НЕобъявленный параметр ссылки.
//
// Объявленным считается имя из params секции, из любого include-блока
// (включая не применившиеся по when) и из aliases любого из них
// (MAPPER_ENGINE.md §8).
func (st *execState) noteUnknownParams() {
	uk := st.plan.Mapper.UnknownKey
	if uk == nil || uk.Code == "" {
		return
	}
	var ignored map[string]bool
	if len(uk.Ignore) > 0 {
		ignored = make(map[string]bool, len(uk.Ignore))
		for _, n := range uk.Ignore {
			ignored[strings.ToLower(strings.TrimSpace(n))] = true
		}
	}
	for _, name := range st.space.QueryNames() {
		if st.plan.Declared[strings.ToLower(name)] {
			continue
		}
		if ignored[strings.ToLower(name)] {
			continue
		}
		st.notePath(uk.Code, name, map[string]string{"query_name": name})
		st.trace.Add(Event{
			Stage: StageUnknown, Mapper: st.mapperName, Entry: "$unknown",
			Src: "query." + name, Raw: nil, Val: nil, Path: nil,
			Act: ActKeep, Why: WhyNotDeclared,
		})
	}

	st.noteUnknownJSONKeys(uk, ignored)

	// Ключи ДОКУМЕНТА ini — тот же вопрос, другой предмет.
	//
	// Незнакомый ключ `.conf` до тела не доходит по построению (тело строят
	// только объявленные записи), и потому он не «ломает узел» — он
	// исчезает МОЛЧА (Q133-58). Человек не узнаёт, что часть его файла не
	// прочитана: ни кода, ни строки в логе. Имя ключа несёт `query_name` —
	// параметр у кода один и означает «имя того, что не прочитано»,
	// заводить второй ради пространства незачем.
	for _, name := range st.space.INIKeys() {
		if st.plan.DeclaredINI[name] {
			continue
		}
		// Игнор-список сверяется и с полным «секция.ключ», и с голым
		// ключом: не-узловые ключи wg-quick (PostUp, Table) осмысленны
		// независимо от секции, а перечислять их дважды — лишний повод
		// разойтись.
		short := name
		if i := strings.Index(name, "."); i >= 0 {
			short = name[i+1:]
		}
		if ignored[name] || ignored[short] {
			continue
		}
		st.notePath(uk.Code, name, map[string]string{"query_name": name})
		st.trace.Add(Event{
			Stage: StageUnknown, Mapper: st.mapperName, Entry: "$unknown",
			Src: "ini." + name, Raw: nil, Val: nil, Path: nil,
			Act: ActKeep, Why: WhyNotDeclared,
		})
	}
}

// noteUnknownJSONKeys ставит код на каждый необъявленный ключ ВЕРХНЕГО
// УРОВНЯ JSON-элемента (MAPPER_ENGINE.md §8, парный код `json_field_unknown`).
//
// Почему только верхний уровень. Объявленность параметра считается по
// `source`, а вложенный путь (`json.a.b`) плоским слоем не выражается и
// параметром не является — то же правило, что в `plan.go` при сборке
// `Declared`. Спускаться глубже значило бы звать неизвестным лист
// контейнера, который секция читает своей записью: списки `ignore` у
// xray-секций для того и перечисляют `settings`/`streamSettings`.
//
// Пространство ссылки с КОНТЕЙНЕРОМ (v2rayN у vmess) сюда не попадает
// дважды: его ключи видны плоским слоем и уже сосчитаны как `query`.
func (st *execState) noteUnknownJSONKeys(uk *registry.UnknownKey, ignored map[string]bool) {
	if st.space == nil || len(st.space.QueryNames()) > 0 {
		return
	}
	for _, name := range st.space.JSONKeys() {
		if st.plan.Declared[strings.ToLower(name)] {
			continue
		}
		if ignored[strings.ToLower(name)] {
			continue
		}
		st.notePath(uk.Code, name, map[string]string{"query_name": name})
		st.trace.Add(Event{
			Stage: StageUnknown, Mapper: st.mapperName, Entry: "$unknown",
			Src: "json." + name, Raw: nil, Val: nil, Path: nil,
			Act: ActKeep, Why: WhyNotDeclared,
		})
	}
	st.noteUnknownNestedJSONKeys(uk, ignored)
}

// noteUnknownNestedJSONKeys ставит тот же код на необъявленный ключ ВНУТРИ
// объявленного контейнера (`settings.*`, `streamSettings.*`).
//
// Зачем вообще. Верхний уровень молчит про контейнеры намеренно: их листья
// читают записи таблицы, и `ignore` у xray-секций перечисляет
// `settings`/`streamSettings` ровно за этим. Но следствие было хуже болезни:
// ВСЁ, что лежит внутри контейнера и не названо ни одним `source`, терялось
// АБСОЛЮТНО МОЛЧА — ни кода, ни ноты, ни деградации (аудит outbound-параметров
// Xray-core 24.09.2026, §0). Человек не узнавал, что часть его конфига не
// прочитана, и отличить это от «прочитано и не нужно» было нечем.
//
// Отбраковки тут нет и быть не может: непрочитанный лист не ломает узел, он
// лишь не доезжает. Код — тот же info (`json_field_unknown`), путь — ПОЛНЫЙ
// (`streamSettings.xhttpSettings.foo`), чтобы человек нашёл место в своём
// конфиге, а не гадал, какой из вложенных объектов имелся в виду.
//
// Молчат (и это объявлено, а не случайно):
//   - объявленные пути, включая чтение-без-записи (`maps_to: null`) — секция
//     их назвала своей рукой, а «читаем и не пишем» есть прочитанное;
//   - `sockopt` целиком: объявлен ЧАСТИЧНО (`dialerProxy`, `tcpKeepAlive…`),
//     и остальные его поля серверные либо неприменимые — код на каждом узле
//     с sockopt был бы шумом;
//   - контейнеры-дороги: путь внутреннего объекта листом не считается.
func (st *execState) noteUnknownNestedJSONKeys(uk *registry.UnknownKey, ignored map[string]bool) {
	roots := make([]string, 0, len(uk.Ignore))
	for _, n := range uk.Ignore {
		roots = append(roots, n)
	}
	if len(roots) == 0 {
		return
	}
	quiet := make(map[string]bool, len(uk.NestedQuiet))
	for _, q := range uk.NestedQuiet {
		quiet[strings.ToLower(strings.TrimSpace(q))] = true
	}
	declared := st.declaredJSONPaths()
	for _, path := range st.space.JSONLeafPaths(roots) {
		low := strings.ToLower(path)
		if declared[low] {
			continue
		}
		// Объявленным считается и путь-РОДИТЕЛЬ: запись, читающая объект
		// целиком (`wsSettings.headers` с `type: object`), читает и каждый
		// его лист, а перечислить листья она не может — их имена принадлежат
		// подписке. Тем же правилом молчит ЧАСТИЧНО объявленный `sockopt`:
		// его поддерево названо записью `sockopt.dialerProxy`, и код на
		// каждом остальном его поле был бы шумом.
		if declaredByAncestor(declared, low) {
			continue
		}
		// Игнор-список верхнего уровня сюда НЕ переносится целиком: он
		// перечисляет сами КОНТЕЙНЕРЫ (`settings`, `streamSettings`), то есть
		// корни этого обхода, и сверка по префиксу заглушила бы ровно то, ради
		// чего обход затеян. Молчание ВНУТРИ контейнера объявляется путями
		// `source` либо отдельным списком `nested_quiet`.
		if ignored[low] || quietByPrefix(quiet, low) {
			continue
		}
		st.notePath(uk.Code, path, map[string]string{"query_name": path})
		st.trace.Add(Event{
			Stage: StageUnknown, Mapper: st.mapperName, Entry: "$unknown",
			Src: "json." + path, Raw: nil, Val: nil, Path: nil,
			Act: ActKeep, Why: WhyNotDeclared,
		})
	}
}

// declaredJSONPaths — пути `json.*`, названные планом, с подставленным $base.
//
// Собирается ЗДЕСЬ, а не в плане, потому что якорь формы ($base) известен
// только на исполнении: одна и та же запись у формы `vnext` и формы `servers`
// адресует разные пути.
//
// Объявленным считается и путь-РОДИТЕЛЬ: запись, читающая объект целиком
// (`wsSettings.headers` с `type: object`), читает и каждый его лист, а
// перечислить их она не может — их имена принадлежат подписке.
func (st *execState) declaredJSONPaths() map[string]bool {
	out := make(map[string]bool, 128)
	add := func(src string) {
		if !strings.HasPrefix(src, "json.") {
			return
		}
		name := st.substituteBase(strings.TrimPrefix(src, "json."))
		if name == "" {
			return
		}
		// Селектор элемента (`tcp[type=fragment]`) объявляет КАЖДЫЙ подходящий
		// элемент своим числовым путём: листья сверяются с индексом, а
		// элементы другого типа остаются необъявленными.
		for _, p := range expandSelectorPath(st.space.json, name) {
			out[strings.ToLower(p)] = true
		}
	}
	for _, e := range st.plan.Selectors {
		for _, s := range e.Param.Source.All() {
			add(s)
		}
	}
	for _, e := range st.plan.Rest {
		for _, s := range e.Param.Source.All() {
			add(s)
		}
	}
	for i := range st.plan.Mapper.Overlays {
		for _, s := range st.plan.Mapper.Overlays[i].Source.All() {
			add(s)
		}
	}
	if st.plan.Mapper.Label != nil {
		for _, s := range st.plan.Mapper.Label.Source.All() {
			add(s)
		}
	}
	return out
}

// declaredByAncestor — путь прочитан записью, объявившей его ПРЕДКА.
//
// Объект, объявленный целиком (`type: object` у `headers`), несёт листья,
// имена которых принадлежат подписке, а не реестру: перечислить их секция не
// может, и звать их неизвестными значило бы ругаться на прочитанное. Тем же
// правилом молчит частично объявленное поддерево `sockopt`.
// quietByPrefix — путь молчит, если он сам или любой его предок объявлен
// молчащим поддеревом (`nested_quiet`).
func quietByPrefix(quiet map[string]bool, path string) bool {
	if len(quiet) == 0 {
		return false
	}
	if quiet[path] {
		return true
	}
	for i := len(path) - 1; i > 0; i-- {
		if path[i] == '.' && quiet[path[:i]] {
			return true
		}
	}
	return false
}

func declaredByAncestor(declared map[string]bool, path string) bool {
	for i := len(path) - 1; i > 0; i-- {
		if path[i] != '.' {
			continue
		}
		if declared[path[:i]] {
			return true
		}
	}
	return false
}

// noteINIDropped ставит код на секции ini, чьи ПОВТОРЫ снял диалект.
//
// Решение «какая секция единственная» принимает разборщик (`repeat`), а
// КОД объявляет запись `on_extra` того же диалекта: потеря перестаёт быть
// молчаливой ровно тогда, когда автор секции назвал ей код. Без `on_extra`
// повтор снимается по-прежнему тихо — это тоже объявленный выбор.
//
// `count` — ОБЩЕЕ число секций этого имени, как их написал человек
// (две `[Peer]` → count=2), а не число отброшенных: текст кода говорит
// «в конфигурации {count} секций, узлом стала первая».
// applyOnLenGt ставит код, когда массив источника длиннее объявленного порога.
//
// Источник читается через LookupRaw: lookupSource на массиве молчит, а
// $extra_vnext/$extra_users существуют ровно ради этого примитива.
func (st *execState) applyOnLenGt(e *Entry) {
	p := e.Param
	if p == nil || p.OnLenGt == nil {
		return
	}
	if actionOf(p.OnLenGt) != "note" {
		return
	}
	code := codeOf(p.OnLenGt)
	if code == "" {
		return
	}
	n := thresholdFrom(p.OnLenGt)
	if n <= 0 {
		return
	}
	for _, name := range p.Source.ForForm(st.form.ID) {
		name = st.substituteBase(name)
		raw, ok := st.space.LookupRaw(name)
		if !ok {
			continue
		}
		arr, ok := raw.([]interface{})
		if !ok || len(arr) <= n {
			// Источник есть, но порог не превышен (или это вовсе не
			// массив) — цепочка источников на этом не кончается: `source`
			// перечисляет АЛЬТЕРНАТИВЫ, и следующая может оказаться тем
			// самым длинным массивом. Выход из цикла здесь гасил бы код
			// на всех именах после первого существующего.
			continue
		}
		count := strconv.Itoa(len(arr))
		params := paramsOf(p.OnLenGt)
		if params == nil {
			params = map[string]string{}
		}
		params["count"] = count
		params["value"] = count
		if _, has := params["query_name"]; !has {
			params["query_name"] = e.Name
		}
		st.notePath(code, e.Name, params)
		return
	}
}

func (st *execState) noteINIDropped() {
	d := st.plan.Mapper.IniDialect
	if d == nil || st.space == nil {
		return
	}
	for _, drop := range st.space.iniDropped {
		rule := d.Section(drop.Name)
		if rule == nil || rule.OnExtra == nil || rule.OnExtra.Code == "" {
			continue
		}
		st.note(rule.OnExtra.Code, map[string]string{"count": strconv.Itoa(drop.Count)})
	}
}

func (st *execState) note(code string, params map[string]string) {
	st.res.Notes = append(st.res.Notes, Note{Code: code, Params: params})
}

// notePath — код, который называет ОДНО имя источника.
//
// Отдельно от note, потому что путь тут не украшение: по паре (код, path)
// идёт дедуп деградаций узла, и без него второй незнакомый ключ той же
// ссылки терялся бы молча.
func (st *execState) notePath(code, path string, params map[string]string) {
	st.res.Notes = append(st.res.Notes, Note{Code: code, Path: path, Params: params})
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

func toString(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case float64:
		return formatNumber(t)
	}
	return ""
}

func orDash(why string) string {
	if why == "" {
		return WhyNone
	}
	return why
}

// thresholdFrom читает порог on_len_gt{n:…} из разобранного JSON.
func thresholdFrom(m map[string]interface{}) int {
	if m == nil {
		return 0
	}
	switch v := m["n"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		i, err := v.Int64()
		if err != nil {
			return 0
		}
		return int(i)
	default:
		return 0
	}
}

func codeOf(m map[string]interface{}) string {
	if m == nil {
		return ""
	}
	s, _ := m["code"].(string)
	return s
}

// actionOf читает объявленное действие (`keep` / `drop` / `skip`).
func actionOf(m map[string]interface{}) string {
	if m == nil {
		return ""
	}
	s, _ := m["action"].(string)
	return s
}

// paramsOf читает объявленные параметры кода ({"query_name": "ech"}).
func paramsOf(m map[string]interface{}) map[string]string {
	raw, ok := m["params"].(map[string]interface{})
	if !ok {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k] = toString(v)
	}
	return out
}

func mapOf(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

// rawString читает json.RawMessage как строку (default_from объявлен строкой).
func rawString(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) >= 2 && s[0] == '"' {
		return s[1 : len(s)-1]
	}
	return ""
}

// сохраняем ссылку на regexp, чтобы импорт не выпал при правках выше.
var _ = regexp.MustCompile

// BodyString / BodyInt — чтение готового тела по тому же точечному пути, что
// понимают записи секции, включая уровень-массив ("peers[].address").
//
// Нужны вызывающему за пределами движка: ParsedNode держит адрес и порт
// отдельными полями, а ГДЕ они лежат в теле, знает секция, не код.
func BodyString(body map[string]interface{}, path string) (string, bool) {
	v, ok := getPath(body, path)
	if !ok {
		return "", false
	}
	s, isStr := v.(string)
	return s, isStr
}

func BodyInt(body map[string]interface{}, path string) (int, bool) {
	v, ok := getPath(body, path)
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

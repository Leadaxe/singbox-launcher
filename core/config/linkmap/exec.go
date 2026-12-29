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
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/usererr"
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
	dropCode string
	// dropParams — параметры отказа, когда их даёт сама запись.
	dropParams map[string]string
	dropValue  string
}

// schemeValDefaultPort — имя служебного ключа `scheme_sets`, задающего порт по
// умолчанию для записи с `materialize_default`.
const schemeValDefaultPort = "$default_port"

// Exec исполняет план над распакованным пространством источников.
//
// bodyType — тип тела узла (singbox_type схемы): движок сам его не выводит,
// потому что «как называется тип» — свойство реестра, а не таблицы.
//
// Секция ini с `repeat: each` и несколькими экземплярами исполняется
// по экземплярам (execEach); иначе — один прогон таблицы.
func Exec(plan *Plan, space *Space, form registry.Form, bodyType string, trace *Trace) (*Result, error) {
	if plan == nil || plan.Mapper == nil {
		return nil, fmt.Errorf("linkmap: no plan")
	}
	if section, rule, instances := eachSection(plan, space); len(instances) > 1 {
		return execEach(plan, space, form, bodyType, trace, section, rule, instances)
	}
	return execOne(plan, space, form, bodyType, trace)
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
		if st.dropParams != nil {
			params = st.dropParams
		}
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
		return rejectMissing(userInfoField(ui), usererr.Userf("the link has no user part (the text before @)"))
	}
	for _, list := range [][]Entry{st.plan.Selectors, st.plan.Rest} {
		for i := range list {
			e := &list[i]
			if e.Param == nil || !paramRequired(e.Param, st.space) {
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
					return rejectMissing(e.Name, usererr.Userf("required field %q is missing or has no usable value", e.Name))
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
						return rejectMissing(e.Name, usererr.Pair(reason, strings.TrimSpace(e.Param.DescRU)))
					}
					return rejectMissing(e.Name, usererr.Userf("required field %q is missing or has no usable value", e.Name))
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
					return rejectMissing(path, usererr.Pair(reason, strings.TrimSpace(e.Param.DescRU)))
				}
				return rejectMissing(path, usererr.Userf("required field %q is empty", path))
			}
		}
	}
	return nil
}

// paramRequired — обязательна ли запись на этом входе: required задан и не снят
// источником из required_unless.
func paramRequired(p *registry.Param, space *Space) bool {
	if !p.Required || p.RequiredUnless == nil {
		return p.Required
	}
	for _, src := range p.RequiredUnless.Source {
		if v, ok := space.Lookup(src); ok && strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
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
	if p.Rows != nil {
		st.applyRows(e)
		return
	}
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
		if actionOf(p.OnPresent) == "reject" {
			// Само наличие значения делает узел невозможным (контракт
			// 1.1.251). Решает первая сработавшая запись.
			if st.dropCode == "" {
				st.dropCode, st.dropParams = code, params
			}
			return
		}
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

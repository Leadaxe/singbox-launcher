// Package nodeflow — ядро конвейера узла (SPEC 131 §3): санитайзер по
// реестру, тупой эмиттер и гейт сборки по версии ядра и платформе.
//
// Ни одного `if scheme == "..."`: все схемные различия живут в реестре
// контракта (contract/registry), код лишь исполняет его правила. Из этого
// следует и порядок warnings — он равен порядку обхода body.order, а значит
// детерминирован и сравним в корпусе (PARSING_PRINCIPLES §6).
//
// go1.20-совместимо (Win7-джоба): без slices/maps/min/max/clear.
package nodeflow

import (
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/registry"
)

// Warning — запись о снятом или приведённом поле (PARSING_PRINCIPLES §6).
type Warning = configtypes.Warning

// Result — исход санитайзера.
type Result struct {
	// Clean — карта с каноническими ключами и приведёнными типами. Эмиттер
	// работает только с ней, поэтому ассертов типов в нём быть не должно.
	Clean map[string]interface{}
	// Warnings — коды снятого и приведённого, в порядке обхода body.order.
	Warnings []Warning
	// Drop — узел не собирается (required / on_invalid drop_node). Остальные
	// поля Result при этом заполнены, но телу узла ходу нет.
	Drop *Warning
	// Implied — пути, которые санитайзер ДОПИСАЛ связью `requires` с `set`
	// (контракт 1.1.61): поле требовало соседа, соседа не было, и реестр
	// велел его материализовать, а не снимать поле. По нему общий код узнаёт,
	// что путь телу необходим, не зная имён схем.
	Implied []string
	// Repaired — пути, которые записали правила-починки по готовому телу
	// (`requires … set` и `coerce_when`), и RepairWarnings — их коды. По ним
	// Repairs переносит те же правки на тело, которое санитайзер не ведёт.
	Repaired       []string
	RepairWarnings []Warning
	// HardPaths — пути, которые правило с `core_rejects` записало МОЛЧА
	// (default_when без кода, контракт 1.1.87): их правку авторское тело
	// получает без кода (AuthoredResult).
	HardPaths []string
}

// maskedValue — то, что пишется в Warning.Value вместо секрета.
const maskedValue = "***"

// buildManagedKeys — ключи корня outbound'а, которые пишет СБОРКА конфига, а
// не тело узла: tag берётся из идентичности узла (SPEC 112), type — из его
// схемы. В body-секциях реестра их поэтому нет, и снимать их надо молча:
// unknown_key на них означал бы, что пользователю показывают ⚠ за работу
// самого лаунчера. detour управляется тем же правилом, но у него есть запись
// в реестре с managed:true, и его снимает общий обход.
var buildManagedKeys = map[string]bool{"tag": true, "type": true}

// Входы узла — имена из секции `sources` схемы реестра. Ими правила значений
// отличают тело, написанное в форме ядра (`singbox`), от тела, собранного
// маппером из ссылки или .conf. Словарь один на пакеты — он объявлен в
// configtypes, здесь только удобные имена.
const (
	SourceURI     = configtypes.NodeSourceURI
	SourceSingbox = configtypes.NodeSourceSingbox
	SourceXray    = configtypes.NodeSourceXray
	SourceWGConf  = configtypes.NodeSourceWGConf
	SourceOvpn    = configtypes.NodeSourceOvpn
	SourceAmnezia = configtypes.NodeSourceAmnezia
)

// sanitizer — состояние одного прохода. Хранит схему и накопители, чтобы не
// таскать их шестым аргументом через рекурсию.
type sanitizer struct {
	reg    *registry.Registry
	scheme string
	// source — вход, которым тело приехало (константы Source*). Пустая
	// строка = вход неизвестен; правила с except_sources тогда работают в
	// своей ОСНОВНОЙ форме (замена), потому что неизвестный вход — это не
	// «пользователь написал сам».
	source string
	// kind — РОД узла, объявленный входом (`kind_when` маппера: "awg",
	// "awg3", …). Пустая строка = род неизвестен, и правила опираются на
	// парный `any_set` по телу. Отдельно от source: тот отвечает «кто сочинил
	// тело», этот — «какой протокол вход просил».
	kind string
	res  Result
	seen map[string]bool // дедуп по (code, path)
	// srcRoot — исходная карта тела целиком, cleanRoot — уже собранная
	// чистая. Пути в conflicts/requires реестра пишутся ОТ КОРНЯ тела
	// ("tls.reality.public_key"), поэтому связи считаются по корню, а не по
	// соседям: поиск по последнему сегменту схлопнул бы tls.ech.enabled и
	// tls.reality.enabled в один «enabled» и снимал бы reality на ровном месте.
	srcRoot   map[string]interface{}
	cleanRoot map[string]interface{}
	// building — чистые карты вложенных объектов, обход которых ещё идёт,
	// по префиксу пути ("transport"). Вложенный объект попадает в cleanRoot
	// только когда его обход закончен, а связи и условия соседей
	// (requires/conflicts/any_set) судятся ПО ХОДУ обхода. Без этого поле,
	// которое реестр материализовал внутри объекта (`default_when` у
	// transport.mode), для соседа по тому же объекту не существовало бы:
	// в cleanRoot его ещё нет, в srcRoot не было никогда — и
	// `requires … equals: packet-up` снимал бы placement у узла, которому
	// сам же только что дописал packet-up. Карта живёт ровно на время обхода
	// объекта: если объект потом не будет принят, его следов здесь нет.
	building map[string]map[string]interface{}
	// removed — пути, снятые запретом по схеме (allowed_for/forbidden_for).
	//
	// Связи (conflicts/requires) обязаны считать такое поле
	// ОТСУТСТВУЮЩИМ: оно уже снято, и конфликтовать с ним не с чем. Иначе у
	// naive снятый запретом certificate_public_key_sha256 продолжал бы
	// «конфликтовать» с certificate_path — и узел терял бы СВОЙ сертификат
	// из-за поля, которого в теле не будет (ровно LxBox #140, только с
	// другой стороны).
	removed map[string]bool
	// absent — пути объектов, снятых правилом `absent_when` реестра.
	//
	// Отдельный набор, а не общий с `removed`: смысл разный и его стоит
	// различать при чтении. `removed` — «поле схеме запрещено, о нём сообщили
	// кодом», `absent` — «настройки нет вовсе, и сказать тут нечего». Для
	// связей и условий оба означают отсутствие, поэтому проверяются парой.
	absent map[string]bool
	// dropped — пути, снятые ПРАВИЛОМ ЗНАЧЕНИЯ или СВЯЗИ по ходу обхода и
	// после него (on_invalid, requires/conflicts, min_when, связь набора
	// `ordered`), контракт 1.1.63.
	//
	// Снятое поле для последующих связей и условий — ОТСУТСТВУЮЩЕЕ, как и
	// снятое запретом по схеме: в теле его не будет. Прежде такое поле
	// оставалось видно соседям в исходной карте, и связь судила по значению,
	// которого в теле нет: `ip` снят за пустой `id`, а `ib`, требующий `ip`,
	// оставался. Набор отдельный от `removed`, потому что тот размечается ДО
	// обхода (запрет по схеме известен заранее), а этот копится по ходу.
	// Материализация связью `requires … set` снимает пометку с пути.
	dropped map[string]bool
	// missingRequired — обязательные поля, не пережившие обход текущего
	// объекта. Накопитель, а не флаг: один объект может недосчитаться
	// нескольких полей, и сообщить надо про каждое.
	missingRequired []missingRequired
	// deferred — правила, которые судятся по ГОТОВОМУ телу, после обхода
	// (`requires … set`, `coerce_when`). Судить их по ходу нельзя: условие
	// смотрит на соседа, который ещё не обойдён и может не пережить своих
	// правил (REALITY с негодным ключом снимается позже uTLS). Каждое помнит
	// место в warnings[], где встал бы его код при обходе, — порядок кодов
	// по body.order нормативен (PARSING_PRINCIPLES §6).
	deferred []deferredRule
	// final — идёт суд отложенных правил: условия читают только чистое тело.
	// Исходная карта им не годится — в ней лежит и то, что правила уже сняли.
	final bool
}

// Sanitize приводит карту тела узла к правилам реестра для схемы scheme.
//
// Вход при этом считается НЕизвестным — см. SanitizeFrom. Звать так можно
// там, где тело действительно ниоткуда не приехало (форма редактора правит
// уже готовый узел), и нельзя на входах импорта: правило с `except_sources`
// сработает основной формой.
func Sanitize(scheme string, m map[string]interface{}) Result {
	return SanitizeFrom(scheme, "", m)
}

// SanitizeFrom — то же с явным ВХОДОМ (константы Source*).
//
// Вход — часть условия у правил, которые различают, кто сочинил значение:
// тело в форме ядра (`singbox`) писал человек или подписка напрямую, и
// переписывать его молча лаунчер не вправе — он предупреждает. Значение из
// ссылки или .conf собрал генератор провайдера, и там правило работает
// заменой (решение владельца 18.09.2026, wireguard.mtu у AmneziaWG).
//
// Неизвестная схема — не повод молча пропустить мусор: тело возвращается
// пустым с кодом уровня узла protocol_unsupported.
func SanitizeFrom(scheme, source string, m map[string]interface{}) Result {
	return SanitizeFromKind(scheme, source, "", m)
}

// SanitizeFromKind — то же с явным РОДОМ узла (`kind_when` маппера).
//
// Род отвечает на вопрос «какой протокол просил ВХОД», а не «что уцелело в
// теле», и нужен правилам, чей `any_set` по телу бессилен по построению:
// ссылка `awg://` с негодными awg-значениями оставляет тело, неотличимое от
// обычного WireGuard, — а потолок MTU есть свойство запрошенного протокола
// (contract/docs/MAPPER_ENGINE.md, «Контекст санитайзера: body_source + kind»).
//
// Пустой род — законное «неизвестен»: у входа `singbox` рода от входа нет
// вовсе, у старого состояния он не сохранён. Правило тогда работает своим
// парным `any_set`, и поведение остаётся прежним.
func SanitizeFromKind(scheme, source, kind string, m map[string]interface{}) Result {
	reg, err := registry.Get()
	if err != nil {
		return Result{
			Clean: map[string]interface{}{},
			Drop:  &Warning{Code: "parse_error", Params: map[string]string{"error": err.Error()}},
		}
	}
	body, ok := reg.Body(scheme)
	if !ok {
		return Result{
			Clean: map[string]interface{}{},
			Drop: &Warning{
				Code:   "protocol_unsupported",
				Params: map[string]string{"scheme": scheme},
			},
		}
	}
	s := &sanitizer{reg: reg, scheme: scheme, source: source, kind: kind, seen: map[string]bool{}, srcRoot: m, removed: map[string]bool{}, absent: map[string]bool{}, dropped: map[string]bool{}, building: map[string]map[string]interface{}{}}
	s.cleanRoot = map[string]interface{}{}
	s.res.Clean = s.cleanRoot
	// Запреты по схеме размечаются ДО обхода, а не по ходу: связи
	// (conflicts/requires) читают исходную карту, а поле, запрещённое схеме,
	// может стоять в body.order ПОЗЖЕ того, с кем оно конфликтует. У naive
	// так и вышло: certificate_path (order 11) конфликтовал с
	// certificate_public_key_sha256 (order 12), который сам запрещён naive и
	// до тела не доедет, — и узел терял собственный сертификат из-за поля,
	// которого в теле не будет.
	s.markSchemeForbidden("", body.Order, body.Fields, m)
	// «Объект не задан» размечается тем же предварительным проходом и по той
	// же причине: tls:{enabled:false} для ядра значит «TLS нет», и объекта,
	// которого нет, не должны видеть НИ правила его полей, НИ связи соседей
	// (PARSING_PRINCIPLES §6.1). Проход идёт после запретов по схеме: поле, запрещённое
	// схеме, снято раньше и внутрь него заглядывать незачем.
	s.markAbsentObjects("", body.Order, body.Fields, m)
	s.object("", body.Order, body.Fields, m)
	// Связи МЕЖДУ НЕСКОЛЬКИМИ полями считаются после обхода: они смотрят на
	// готовое тело целиком, а не на соседей одного поля, и до конца обхода
	// половина участников ещё не приведена к типу.
	s.relations(body.Relations)
	// Обязательное поле КОРНЯ, не пережившее обход, — это отсутствующий узел:
	// ядро отвергнет такое тело фаталом на весь конфиг. Вложенные объекты
	// свои отметки уже разобрали сами (objectField), поэтому здесь остаются
	// только корневые.
	if len(s.missingRequired) > 0 && s.res.Drop == nil {
		first := s.missingRequired[0]
		// Код отказа — тот, которым о поле УЖЕ сообщили: если значение снял
		// ss_method_invalid, отказ по узлу зовут так же. Иначе пользователь
		// прочёл бы в списке один код, а в причине отбраковки другой.
		if w := s.warningFor(first.Path); w != nil {
			d := *w
			s.res.Drop = &d
		} else {
			s.res.Drop = &Warning{
				Code:   first.Code,
				Path:   first.Path,
				Params: s.declaredParams(first.Code, map[string]string{"field": first.Path, "path": first.Path}),
			}
		}
	}
	// Правила, которые судятся по готовому телу (`requires … set`,
	// `coerce_when`), — после всех снятий и после решения об отказе по узлу:
	// иначе они дописывали бы или меняли тело по соседу, которого в нём уже
	// нет, или вешали коды на узел, которому ходу нет.
	s.applyDeferred()
	return s.res
}

// markSchemeForbidden помечает снятыми все пути, запрещённые текущей схеме,
// чтобы связи полей их не видели. Коды при этом НЕ ставятся — их поставит
// обход, в своём порядке.
func (s *sanitizer) markSchemeForbidden(prefix string, order []string, fields map[string]*registry.Field, src map[string]interface{}) {
	if src == nil {
		return
	}
	for _, name := range order {
		f := fields[name]
		if f == nil || f.Wildcard {
			continue
		}
		raw, present := src[name]
		if !present {
			continue
		}
		path := joinPath(prefix, name)
		if !s.allowedForScheme(f) {
			s.removed[path] = true
			continue
		}
		inner, ok := asObject(raw)
		if !ok {
			continue
		}
		subOrder, subFields := emitShape(f, inner)
		if subOrder == nil {
			continue
		}
		s.markSchemeForbidden(path, subOrder, subFields, inner)
	}
}

// markAbsentObjects помечает объекты, которые реестр велит считать НЕ
// ЗАДАННЫМИ (`absent_when`), и делает это ДО обхода.
//
// Смысл правила — у ядра: `tls: {enabled: false}` значит «TLS не задан»
// (конструктор возвращает (nil, nil)), а не «TLS с выключенным флагом»; тем же
// атрибутом описаны вложенные utls / reality / ech со своим `enabled: false`.
// Объект снимается ЦЕЛИКОМ и ТИХО: это запись «настройки нет», а не деградация,
// и сообщать человеку нечего.
//
// Почему проход отдельный и предварительный (норма порядка, PARSING_PRINCIPLES §6.1):
// объекта, которого нет, не должны видеть ни правила его собственных полей, ни
// связи соседей. Иначе `tls: {enabled: false, reality: {…}}` дал бы коды на
// поля несуществующего блока, а сосед потерял бы своё значение из-за конфликта
// с блоком, которого в теле не будет.
//
// Проход рекурсивный и общий: имён протоколов и секций он не знает — обходит
// то, что описал реестр, и снимает то, на что реестр поставил атрибут.
func (s *sanitizer) markAbsentObjects(prefix string, order []string, fields map[string]*registry.Field, src map[string]interface{}) {
	if src == nil {
		return
	}
	for _, name := range order {
		f := fields[name]
		if f == nil || f.Wildcard {
			continue
		}
		raw, present := src[name]
		if !present {
			continue
		}
		path := joinPath(prefix, name)
		if f.Managed {
			// Managed-поле (detour) тело не несёт: обход снимает его молча, и
			// для связей соседей его нет. Иначе `conflicts {with: detour}`
			// срабатывал бы на detour ВХОДА, который до ядра не доедет, и
			// снимал бы поле зря; связь с detour сборки проверяет сборка
			// (контракт 1.1.84).
			s.absent[path] = true
			continue
		}
		if s.removed[path] {
			// Поле уже снято запретом по схеме — заглядывать внутрь незачем.
			continue
		}
		if len(f.AbsentValues) > 0 && f.Type != "object" && f.Type != "array" {
			// Литерал-выключатель (`encryption: none`) — та же запись
			// «настройки нет»: связи соседей не должны видеть его в исходном
			// теле, иначе поле, идущее по order раньше, приняло бы
			// выключатель за значение. Обход снимет его сам (isAbsentValue).
			// Слово другого типа ("auto" у логического поля) приведения не
			// проходит и сверяется как пришло (контракт 1.1.304).
			if v, ok := coerce(f, raw); ok && isAbsentValue(f, v) || !ok && isAbsentValue(f, raw) {
				s.absent[path] = true
			}
			continue
		}
		inner, ok := asObject(raw)
		if !ok {
			continue
		}
		if objectIsAbsent(f, inner) {
			s.absent[path] = true
			// Внутрь снятого объекта не спускаемся: его вложенные блоки для
			// тела узла уже не существуют, и отмечать их по отдельности
			// нечего — проверки наличия остановятся на самом объекте.
			continue
		}
		subOrder, subFields := emitShape(f, inner)
		if subOrder == nil {
			continue
		}
		s.markAbsentObjects(path, subOrder, subFields, inner)
	}
}

// objectIsAbsent — совпал ли объект с условием `absent_when` своего поля.
//
// Совпасть обязаны ВСЕ перечисленные ключи: условие описывает форму записи
// «настройки нет», а не набор подозрительных признаков.
//
// Сравнение — по печатной форме скаляра (как у `values` и `advisory`): тело
// приезжает и разбором JSON, и от маппера, где булев флаг бывает строкой, и
// `false` с `"false"` здесь одно и то же. Приведение типов тут ещё не
// делалось — до него дело не дойдёт вовсе, объект снимается раньше.
func objectIsAbsent(f *registry.Field, m map[string]interface{}) bool {
	if len(f.AbsentWhen) == 0 {
		return false
	}
	for key, want := range f.AbsentWhen {
		got, ok := m[key]
		if !ok || !sameValue(want, got) {
			return false
		}
	}
	return true
}

// warn кладёт код в накопитель, снимая дубли по (code, path).
func (s *sanitizer) warn(code, path string, value interface{}, secret bool, params map[string]string) {
	if code == "" {
		return
	}
	key := code + "\x00" + path
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	w := Warning{Code: code, Path: path, Params: s.declaredParams(code, params)}
	if secret {
		w.Value = maskedValue
	} else if value != nil {
		w.Value = configtypes.TruncateWarningValue(displayValue(value))
	}
	s.res.Warnings = append(s.res.Warnings, w)
}

// declaredParams оставляет только те подстановки, которые код объявил в
// реестре (`params` в warnings.json).
//
// Параметры существуют ради шаблона текста (`{path}`, `{value}`, `{with}`) —
// всё сверх него шум, а этот шум пишется в state.json и в бэкап каждого узла.
// Живой пример: field_missing объявляет один `field`, а звался с парой
// field+path, где path дословно повторял поле рядом.
//
// Код, которого в реестре нет (его ещё не завели), параметры сохраняет: терять
// данные из-за неполноты словаря нельзя.
func (s *sanitizer) declaredParams(code string, params map[string]string) map[string]string {
	if len(params) == 0 {
		return nil
	}
	entry, ok := s.reg.Warning(code)
	if !ok || entry == nil || len(entry.Params) == 0 {
		return params
	}
	out := make(map[string]string, len(entry.Params))
	for _, name := range entry.Params {
		if v, has := params[name]; has {
			out[name] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// dropNode фиксирует отказ по узлу. Первый отказ побеждает: дальнейший обход
// нужен только чтобы собрать остальные коды для диагностики.
func (s *sanitizer) dropNode(code, path string, value interface{}, secret bool, params map[string]string) {
	s.warn(code, path, value, secret, params)
	if s.res.Drop != nil {
		return
	}
	d := Warning{Code: code, Path: path, Params: s.declaredParams(code, params)}
	if secret {
		d.Value = maskedValue
	} else if value != nil {
		d.Value = configtypes.TruncateWarningValue(displayValue(value))
	}
	s.res.Drop = &d
}

// nodeName — как назвать узел в тексте отказа: тег тела, а без него — адрес.
func (s *sanitizer) nodeName() string {
	for _, key := range []string{"tag", "server"} {
		if v, _ := s.srcRoot[key].(string); strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return s.scheme
}

// requiredFailed фиксирует, что обязательное поле по пути path не собралось.
//
// Кого при этом хоронить, решает НЕ это место, а уровень объекта, которому
// поле принадлежит:
//
//   - поле корня тела (server, uuid, method) — узла нет, ядро отвергнет его
//     фаталом; отказ по узлу;
//   - поле внутри НЕОБЯЗАТЕЛЬНОГО объекта (obfs.type, obfs.password) — «если
//     obfs задан, в нём обязан быть тип». Узел без обфускации работает, и
//     хоронить его за неё нельзя: коды obfs_unknown и obfs_password_missing
//     объявлены в реестре с severity `warning`, а warning на отброшенном узле
//     стоять не может (PARSING_PRINCIPLES §4, ловушка Л11). Такой объект снимается целиком,
//     узел живёт.
//
// Поэтому здесь только отметка, а разбирает её objectField (для вложенного
// объекта) либо Sanitize (для корня).
func (s *sanitizer) requiredFailed(path, code string) {
	s.warn(code, path, nil, false, map[string]string{"field": path, "path": path})
	s.missingRequired = append(s.missingRequired, missingRequired{Path: path, Code: code})
}

// warningFor — уже поставленный код по этому пути, если он есть.
func (s *sanitizer) warningFor(path string) *Warning {
	for i := range s.res.Warnings {
		if s.res.Warnings[i].Path == path {
			return &s.res.Warnings[i]
		}
	}
	return nil
}

// requiredLifted — снимает ли `required_unless` обязательность
// отсутствующего поля path (контракт 1.1.110).
//
// Set — пути от корня тела; Absent — соседи по тому же объекту: их ищем в
// уже собранной чистой карте out, а не обойдённых ещё — в исходной src
// (поле, снятое своим правилом, для связи отсутствует). Снятие с кодом
// говорит о себе этим кодом.
func (s *sanitizer) requiredLifted(path string, f *registry.Field, out, src map[string]interface{}) bool {
	ru := f.RequiredUnless
	if ru == nil {
		return false
	}
	lifted := false
	for _, p := range ru.Set {
		if s.lookupNonEmpty(p) {
			lifted = true
			break
		}
	}
	if !lifted {
		prefix := ""
		if i := strings.LastIndex(path, "."); i >= 0 {
			prefix = path[:i]
		}
		for _, name := range ru.Absent {
			if !s.siblingPresent(prefix, name, out, src) {
				lifted = true
				break
			}
		}
	}
	if lifted && ru.Code != "" {
		s.warn(ru.Code, path, nil, false, map[string]string{"path": path})
	}
	return lifted
}

// siblingPresent — задан ли сосед name в объекте prefix: в чистой карте, если
// его уже обошли, иначе в исходной (и не снят своим правилом).
func (s *sanitizer) siblingPresent(prefix, name string, out, src map[string]interface{}) bool {
	if v, ok := out[name]; ok {
		return !isEmptyValue(v)
	}
	if s.gone(joinPath(prefix, name)) {
		return false
	}
	v, ok := src[name]
	return ok && !isEmptyValue(v)
}

// requiredFailedQuiet — то же для поля, которое УЖЕ получило код от правила
// значения: отметка ставится, второй код — нет.
func (s *sanitizer) requiredFailedQuiet(path, code string) {
	s.missingRequired = append(s.missingRequired, missingRequired{Path: path, Code: code})
}

// missingRequired — незаполненное обязательное поле и код, которым о нём
// сообщать.
type missingRequired struct {
	Path string
	Code string
}

// object обходит один уровень карты по order реестра и возвращает чистую
// карту этого уровня.
func (s *sanitizer) object(prefix string, order []string, fields map[string]*registry.Field, src map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	if prefix == "" && s.cleanRoot != nil {
		out = s.cleanRoot
	} else if prefix != "" {
		// Пока объект строится, его чистая карта видна связям и условиям
		// соседей (см. поле building).
		s.building[prefix] = out
		defer delete(s.building, prefix)
	}
	if src == nil {
		src = map[string]interface{}{}
	}
	known := make(map[string]bool, len(fields))
	for name := range fields {
		known[name] = true
	}

	for _, name := range order {
		f := fields[name]
		if f == nil || f.Wildcard {
			// Запись "*" — не поле: её ключи разбирает хвост обхода ниже.
			continue
		}
		path := joinPath(prefix, name)
		raw, present := src[name]

		// Поля, которые пишет сборка конфига, в теле узла не живут: detour
		// вычисляется из Направлений и цепочек. Снимаем молча — это не
		// ошибка источника (SPEC 131 §3.2).
		//
		// Кроме поля, чей смысл без него теряется (`on_input`): тогда
		// снимается узел (контракт 1.1.261).
		if f.Managed {
			if in := f.OnInput; in != nil && in.Action == registry.CoreUnsupportedDropNode && present && !s.omitAsUnset(f, raw) && raw != nil {
				s.dropNode(in.Code, path, nil, false, map[string]string{"tag": s.nodeName(), "target": displayValue(raw)})
			}
			continue
		}
		// Объект, помеченный `absent_when`: реестр велел считать его НЕ
		// ЗАДАННЫМ. Снимаем молча и до всего остального — это запись «настройки
		// нет», а не ошибка источника. Разметку сделал предварительный проход
		// (markAbsentObjects), чтобы связи соседей тоже не видели объекта.
		if present && s.absent[path] {
			if f.Type == "object" || f.Type == "array" {
				continue
			}
			// Скаляр с литералом-выключателем (`absent_values`:
			// `encryption: none`) — та же запись «не задано», что и
			// отсутствие ключа: дальше он судится как отсутствующий, и
			// `default_when` у такого поля срабатывает так же, как при
			// пропущенном ключе. Снимается молча — это не ошибка источника.
			present, raw = false, nil
		}
		if present && s.omitAsUnset(f, raw) {
			// Пустая строка у обычного поля — «не задано» (см. omitAsUnset
			// ниже): для ядра ключ с "" и отсутствие ключа одно и то же,
			// поэтому и `default_when` обязан сработать на `mode: ""` так
			// же, как на пропущенный mode. Required/tristate сюда не
			// попадают — у них пустое значимо.
			present, raw = false, nil
		}
		if !s.allowedForScheme(f) {
			if present {
				s.warn(s.forbiddenCode(f), path, raw, f.Secret, map[string]string{"path": path})
				s.removed[path] = true
			}
			continue
		}
		if !present {
			// Дефолт, который реестр велит МАТЕРИАЛИЗОВАТЬ (default_when).
			// Обычный `default` сюда не попадает: дефолты ядра в тело не
			// пишутся (PARSING_PRINCIPLES §2.4). Сюда попадают только поля, без которых
			// ядро не собирает outbound вовсе — у hysteria v1 отсутствующий
			// up_mbps даёт «missing upload speed» фаталом на весь конфиг.
			if dw := f.DefaultWhen; dw != nil && dw.Absent && dw.Value != nil && s.conditionHolds(dw.When) {
				if v, ok := coerce(f, dw.Value); ok {
					out[name] = v
					// Поле снова ЗАДАНО: если сюда привёл литерал-выключатель
					// (`mode: ""`), пометка предпрохода снимается, иначе
					// связи соседей не увидели бы материализованное значение.
					delete(s.absent, path)
					if dw.Code != "" {
						s.warn(dw.Code, path, nil, false, map[string]string{"path": path})
					} else if dw.CoreRejects {
						// Тихий дефолт, без которого ядро не поднимает узел:
						// кода нет, но авторское тело обязано его получить
						// (контракт 1.1.87, PARSING_PRINCIPLES §10.3).
						s.res.HardPaths = append(s.res.HardPaths, path)
					}
					continue
				}
			}
			if f.Required && !s.requiredLifted(path, f, out, src) {
				s.requiredFailed(path, codeOr(f.Code, "field_missing"))
			}
			continue
		}
		v, ok := s.value(path, prefix, f, raw)
		if ok {
			if s.omitAsUnset(f, v) {
				// Пустая строка у обычного (не tristate) поля — это «не
				// задано», а не значение: ядро пишет такие поля с omitempty
				// и трактует пустое как отсутствующее (tls.server_name →
				// адрес сервера). Ключ с "" и отсутствие ключа для ядра
				// одно и то же, а в теле узла они дают РАЗНЫЕ байты — и
				// разошлись бы с эталонами корпуса на ровном месте.
				// У tristate-полей (packet_encoding, strip_evasion) пустое
				// значимо, и там ключ остаётся (SPEC 131 §4).
				continue
			}
			out[name] = v
			continue
		}
		// Поле было, но не пережило проверки: для последующих связей и
		// условий его больше нет (см. dropped).
		s.dropped[path] = true
		// Обязательное поле без
		// значения означает, что объект, которому оно принадлежит, собрать
		// нельзя; КАКОЙ объект при этом гибнет — тело узла или необязательная
		// секция внутри него, — решает вызывающий уровень (requiredFailed).
		//
		// Второго кода на том же пути не ставим: причину снятия уже назвало
		// правило значения (ss_method_invalid, obfs_unknown), и «а ещё поля
		// нет» добавило бы к ней шум, а не смысл.
		if f.Required && !s.requiredLifted(path, f, out, src) {
			s.requiredFailedQuiet(path, codeOr(f.Code, "field_missing"))
		}
	}

	// Поле, не прошедшее условный минимум ОТСУТСТВИЕМ: ядро читает его как 0
	// (см. minWhenAbsent). Проход отдельный и ПОСЛЕ основного — условие
	// правила читает соседей, а они к этому моменту уже приведены.
	s.minWhenAbsent(order, fields, src)

	// Всё, чего нет в fields, — вне схемы: ядро отвергнет ключ и не запустит
	// весь конфиг, поэтому снимаем с кодом. Исключение — wildcard "*" в
	// fields ЭТОГО объекта (контракт 1.1.122): неописанный ключ копируется
	// как есть, без проверки и без кода. Wildcard не наследуется: вложенный
	// описанный объект без своего "*" остаётся строгим.
	wildcard := registry.HasWildcard(fields)
	for _, name := range sortedKeys(src) {
		if known[name] || (prefix == "" && buildManagedKeys[name]) {
			continue
		}
		if wildcard {
			out[name] = deepCopyValue(src[name])
			continue
		}
		path := joinPath(prefix, name)
		s.warn("unknown_key", path, src[name], false, map[string]string{"path": path})
	}
	return out
}

// omitAsUnset — пишем ли ключ с этим значением в тело.
//
// Пустая строка = «не задано» для всех полей, КРОМЕ двух видов:
//   - tristate: там пустое значение значимо (vless.packet_encoding "" —
//     «без инкапсуляции», а отсутствие ключа — дефолт xudp);
//   - required: ядро пишет такое поле всегда (server без omitempty), и
//     молчаливое исчезновение ключа сменило бы форму тела.
func (s *sanitizer) omitAsUnset(f *registry.Field, v interface{}) bool {
	if f.Tristate || f.Required {
		return false
	}
	str, ok := v.(string)
	return ok && str == ""
}

// forbiddenCode — код, которым сообщать о поле, снятом запретом по схеме.
//
// Один запрет, но разный ИСХОД для пользователя, и код обязан это разделять:
// у naive снятое TLS-поле — настройка, которой узел лишился (warning), а на
// QUIC-протоколах uTLS/REALITY не применились бы в принципе (ядро зовёт
// STDConfig(), а у uTLS- и REALITY-конфигов он возвращает ошибку) — снята
// бессмыслица, узел не пострадал, и код там info. Поэтому у поля кроме общего
// `code` есть `forbidden_codes` — словарь «схема → код»; схема без записи
// берёт общий.
func (s *sanitizer) forbiddenCode(f *registry.Field) string {
	if c, ok := f.ForbiddenCodes[s.scheme]; ok && c != "" {
		return c
	}
	return codeOr(f.Code, "unknown_key")
}

// allowedForScheme — разрешено ли поле текущей схеме (allowed_for/forbidden_for).
func (s *sanitizer) allowedForScheme(f *registry.Field) bool {
	return f.AllowedForScheme(s.scheme)
}

// value обрабатывает одно поле: связи с соседями, приведение типа, проверки
// значения. Второй результат false — поле снято.
//
// siblings — исходная карта уровня (для conflicts/requires по
// относительным путям), clean — уже собранная чистая карта того же уровня.
func (s *sanitizer) value(path, prefix string, f *registry.Field, raw interface{}) (interface{}, bool) {
	// Связи полей считаются до приведения типа: снятое поле не должно
	// тратить коды на собственный формат.
	if !s.relationsOK(path, prefix, f) {
		return nil, false
	}

	switch f.Type {
	case "object":
		return s.objectField(path, f, raw)
	case "array":
		return s.arrayField(path, f, raw)
	}

	v, ok := coerce(f, raw)
	if !ok {
		return s.onInvalid(path, f, raw)
	}
	// Литерал, означающий «этого нет»: проверяется ПОСЛЕ normalize и ДО
	// ограничений — иначе правило значения судило бы слово-выключатель как
	// значение и хоронило узел за выключенную настройку (vless.encryption:
	// `none` — собственный литерал ядра, выключающий слой, а не строка
	// грамматики). Ключ при этом не пишется вовсе, кода нет: сказать тут
	// нечего, «нет слоя» — это не деградация.
	if isAbsentValue(f, v) {
		return nil, false
	}
	// Формат ЭЛЕМЕНТА судится ДО ограничений поля: негодный элемент обязан
	// уйти сам, не забирая с собой годных соседей.
	// Элемент НЕСТРОКОВОГО типа снят приведением (listableItems) — код о нём
	// ставится здесь, рядом с кодом за формат элемента: путь и дедуп у них
	// общие, а самому приведению судить значения не положено.
	s.noteNonStringItems(path, f, raw)
	v, keep := s.filterItems(path, f, v)
	if !keep {
		return nil, false
	}
	// Список, из которого приведение сняло ВСЕ элементы, — отсутствие
	// значения, а не негодный тип: причину уже назвал код на каждом снятом
	// элементе, и `type_invalid` поверх него говорил бы человеку про
	// негодность списка, которого он не писал.
	if items, ok := v.([]string); ok && len(items) == 0 {
		return nil, false
	}
	if !s.constraintsOK(f, v) {
		return s.onInvalid(path, f, raw)
	}
	if !s.applyMinWhen(path, f, v) {
		return nil, false
	}
	if v, ok = s.applyIDSpace(path, prefix, f, v); !ok {
		return nil, false
	}
	v = s.applyMaxWhen(path, f, v)
	s.noteNormalized(path, f, raw, v)
	s.advisory(path, prefix, f, v)
	if f.LineTags != nil {
		if tag, ok := badLineTag(f.LineTags, v, nil); !ok {
			s.warn(f.LineTags.InvalidCode, path, v, f.Secret, map[string]string{"path": path, "value": tag})
		}
	}
	s.deferCoerce(path, f, v)
	return v, true
}

// noteNonStringItems ставит код на элементы listable-списка, снятые за ТИП.
//
// Парная половина к filterItems: та судит ФОРМУ строки (`item_pattern`), эта —
// то, что элемент вовсе не строка (`alpn: [443, "h2"]`). Обе снимают элемент, а
// не поле, и обе называют путь элементом (`alpn[0]`), чтобы человек увидел,
// что именно выброшено. Код берётся тот же — `on_item_invalid` поля, иначе
// `type_invalid`: причина у элемента одна («ядру такой элемент не годится»), и
// второе имя для неё завело бы второй словарь на одно правило.
//
// Индекс считается по СЫРОМУ значению: приведение годные элементы уже
// переупаковало, и после него номер снятого не восстановить.
func (s *sanitizer) noteNonStringItems(path string, f *registry.Field, raw interface{}) {
	if f.Type != "listable_string" && f.Type != "string_array" {
		return
	}
	items, ok := raw.([]interface{})
	if !ok {
		return
	}
	code := "type_invalid"
	if f.OnItemInvalid != nil && f.OnItemInvalid.Code != "" {
		code = f.OnItemInvalid.Code
	}
	for i, item := range items {
		if _, isStr := item.(string); isStr {
			continue
		}
		itemPath := path + "[" + strconv.Itoa(i) + "]"
		shown := fmt.Sprintf("%v", item)
		params := map[string]string{"path": itemPath}
		if !f.Secret {
			params["value"] = shown
		}
		s.warn(code, itemPath, shown, f.Secret, params)
	}
}

// filterItems выбрасывает ЭЛЕМЕНТЫ списка, не подходящие под `item_pattern`.
//
// Зачем отдельно от `pattern`/`format`: те судят значение ЦЕЛИКОМ, и провал
// одного элемента снимает список со всеми остальными. Ядру же одного негодного
// элемента довольно, чтобы отвергнуть ВЕСЬ конфиг — у hysteria2 элемент
// `198.51.100.24:443` в `server_ports` даёт «bad port range», и человек
// остаётся без VPN, а не без одного узла (запрос LxBox 19.09.2026).
//
// Проверяется только форма МАССИВА. У скалярной записи listable-поля элемент и
// есть всё значение, и судит его `pattern`: двух имён для одной операции быть
// не должно.
//
// Не осталось ни одного годного элемента — поля нет, и второго кода на это не
// ставится: причину уже назвал код на каждом выброшенном элементе.
func (s *sanitizer) filterItems(path string, f *registry.Field, v interface{}) (interface{}, bool) {
	forbidden := f.ItemForbidden != nil && len(f.ItemForbidden.Values) > 0
	if f.ItemPattern == "" && !forbidden {
		return v, true
	}
	items, ok := v.([]string)
	if !ok {
		return v, true
	}
	code := "type_invalid"
	if f.OnItemInvalid != nil && f.OnItemInvalid.Code != "" {
		code = f.OnItemInvalid.Code
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		// Запрещённое ЗНАЧЕНИЕ элемента (`item_forbidden`, контракт 1.1.63):
		// форма годная, но ядро такой элемент не примет — у tailscale
		// дефолтный маршрут в advertise_routes означает «быть выходом», и
		// ядро требует для этого advertise_exit_node. Сверяется значение
		// ПОСЛЕ normalize (`1.2.3.4/0` маскируется в `0.0.0.0/0`), свой код.
		if forbidden && inValues(f.ItemForbidden.Values, item) {
			itemPath := path + "[" + strconv.Itoa(i) + "]"
			params := map[string]string{"path": itemPath}
			if !f.Secret {
				params["value"] = item
			}
			s.warn(codeOr(f.ItemForbidden.Code, "type_invalid"), itemPath, item, f.Secret, params)
			continue
		}
		if f.ItemPattern == "" || patternOK(f.ItemPattern, item) {
			out = append(out, item)
			continue
		}
		// Путь — ЭЛЕМЕНТ, а не поле: человеку надо увидеть, что именно
		// выброшено, а дедуп по (code, path) иначе схлопнул бы два разных
		// негодных элемента одного списка в одно сообщение.
		itemPath := path + "[" + strconv.Itoa(i) + "]"
		params := map[string]string{"path": itemPath}
		if !f.Secret {
			params["value"] = item
		}
		s.warn(code, itemPath, item, f.Secret, params)
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// objectField обрабатывает вложенный объект: по варианту дискриминатора
// (transport), по описанным полям или как свободную карту (headers).
func (s *sanitizer) objectField(path string, f *registry.Field, raw interface{}) (interface{}, bool) {
	raw, _ = f.LongForm(raw)
	m, ok := asObject(raw)
	if !ok {
		return s.onInvalid(path, f, raw)
	}
	if len(f.Variants) > 0 {
		return s.variantObject(path, f, m)
	}
	if len(f.Fields) == 0 {
		// Свободная карта (headers, extra_headers): значения не описаны,
		// решать нечего — отдаём как есть.
		return m, true
	}
	mark := len(s.missingRequired)
	out := s.object(path, f.Order, f.Fields, m)
	if missing := s.missingRequired[mark:]; len(missing) > 0 {
		// Внутри объекта не собралось обязательное поле. Объект снимается
		// ЦЕЛИКОМ, а узел живёт: «obfs без типа» означает «узел без
		// обфускации», а не «узла нет» (см. requiredFailed). Коды уже
		// поставлены, второй раз о том же не сообщаем.
		s.missingRequired = s.missingRequired[:mark]
		return nil, false
	}
	// Атрибут all_or_nothing санитайзер НЕ отрабатывает: ядро при частично
	// заданной секции оставляет незаданные поля нулями (= без лимита), и
	// дописывать дефолты соседей нельзя — это меняет поведение живого узла
	// (случай transport.xmux, SPEC 131 DRIFT §7). Атрибут остаётся в реестре
	// как документация о поведении ядра.
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// variantObject выбирает вариант по значению дискриминатора и обходит его
// поля. Неизвестное значение = ядро не стартует, поэтому блок снимается
// целиком с кодом на самом дискриминаторе.
func (s *sanitizer) variantObject(path string, f *registry.Field, m map[string]interface{}) (interface{}, bool) {
	discPath := joinPath(path, f.Discriminator)
	rawDisc, present := m[f.Discriminator]
	if !present {
		s.warn("field_missing", discPath, nil, false, map[string]string{"field": discPath})
		return nil, false
	}
	disc, ok := rawDisc.(string)
	if !ok {
		s.warn("type_invalid", discPath, rawDisc, false, map[string]string{"path": discPath})
		return nil, false
	}
	variant := f.Variants[strings.TrimSpace(disc)]
	if variant == nil {
		s.warn("type_invalid", discPath, disc, false, map[string]string{"path": discPath})
		return nil, false
	}
	rest := make(map[string]interface{}, len(m))
	for k, v := range m {
		if k == f.Discriminator {
			continue
		}
		rest[k] = v
	}
	out := s.object(path, variant.Order, variant.Fields, rest)
	out[f.Discriminator] = strings.TrimSpace(disc)
	return out, true
}

// arrayField обходит массив объектов (wireguard.peers).
//
// С `on_item_failure: drop_item` (контракт 1.1.140) отказ внутри элемента
// снимает элемент, а не узел: его следы в накопителях откатываются, и
// вместо них встаёт один код поля с номером элемента и кодом отказа. Не
// уцелел ни один элемент — массив обходится заново без изоляции, и узел
// получает ровно тот отказ, что и без правила.
func (s *sanitizer) arrayField(path string, f *registry.Field, raw interface{}) (interface{}, bool) {
	list, ok := asSlice(raw)
	if !ok || f.Items == nil {
		return s.onInvalid(path, f, raw)
	}
	if fail := f.OnItemFailure; fail != nil && fail.Action == "drop_item" && len(f.Items.Fields) > 0 && len(list) > 1 {
		if out, ok := s.arrayItemsIsolated(path, f, list); ok {
			return out, true
		}
	}
	out := make([]interface{}, 0, len(list))
	for i, item := range list {
		itemPath := path + "[" + strconv.Itoa(i) + "]"
		if len(f.Items.Fields) == 0 {
			out = append(out, item)
			continue
		}
		m, ok := asObject(item)
		if !ok {
			s.warn("type_invalid", itemPath, item, false, map[string]string{"path": itemPath})
			continue
		}
		out = append(out, s.object(itemPath, f.Items.Order, f.Items.Fields, m))
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// arrayItemsIsolated обходит элементы так, что отказ элемента снимает его
// одного. false — не уцелел ни один, и следов обхода не осталось.
func (s *sanitizer) arrayItemsIsolated(path string, f *registry.Field, list []interface{}) (interface{}, bool) {
	out := make([]interface{}, 0, len(list))
	var notes []Warning
	for i, item := range list {
		itemPath := path + "[" + strconv.Itoa(i) + "]"
		m, ok := asObject(item)
		if !ok {
			s.warn("type_invalid", itemPath, item, false, map[string]string{"path": itemPath})
			continue
		}
		mark := s.mark()
		clean := s.object(itemPath, f.Items.Order, f.Items.Fields, m)
		reason := s.failureSince(mark)
		if reason == "" {
			out = append(out, clean)
			continue
		}
		s.rollback(mark)
		params := map[string]string{"path": itemPath, "index": strconv.Itoa(i + 1), "reason": reason}
		notes = append(notes, Warning{Code: f.OnItemFailure.Code, Path: itemPath, Params: params})
		// Код встаёт на место элемента: порядок кодов — порядок обхода.
		s.warn(f.OnItemFailure.Code, itemPath, nil, false, params)
	}
	if len(out) > 0 {
		return out, true
	}
	// Ни одного элемента: коды снятия убираются, обход повторит вызывающий.
	for _, n := range notes {
		s.unwarn(n.Code, n.Path)
	}
	return nil, false
}

// sanitizerMark — длины накопителей перед обходом элемента массива.
type sanitizerMark struct {
	warnings, missing, deferred, implied, repaired, repairWarnings, hard int
	drop                                                                 bool
}

func (s *sanitizer) mark() sanitizerMark {
	return sanitizerMark{
		warnings: len(s.res.Warnings), missing: len(s.missingRequired), deferred: len(s.deferred),
		implied: len(s.res.Implied), repaired: len(s.res.Repaired), repairWarnings: len(s.res.RepairWarnings),
		hard: len(s.res.HardPaths), drop: s.res.Drop != nil,
	}
}

// failureSince — код отказа узла, случившегося после отметки: отказ по
// значению (`drop_node`) или незаполненное обязательное поле.
func (s *sanitizer) failureSince(m sanitizerMark) string {
	if !m.drop && s.res.Drop != nil {
		return s.res.Drop.Code
	}
	if len(s.missingRequired) > m.missing {
		return s.missingRequired[m.missing].Code
	}
	return ""
}

// rollback снимает следы обхода элемента: его коды, отказ и отметки.
func (s *sanitizer) rollback(m sanitizerMark) {
	for _, w := range s.res.Warnings[m.warnings:] {
		delete(s.seen, w.Code+"\x00"+w.Path)
	}
	s.res.Warnings = s.res.Warnings[:m.warnings]
	s.missingRequired = s.missingRequired[:m.missing]
	s.deferred = s.deferred[:m.deferred]
	s.res.Implied = s.res.Implied[:m.implied]
	s.res.Repaired = s.res.Repaired[:m.repaired]
	s.res.RepairWarnings = s.res.RepairWarnings[:m.repairWarnings]
	s.res.HardPaths = s.res.HardPaths[:m.hard]
	if !m.drop {
		s.res.Drop = nil
	}
}

// unwarn убирает поставленный код (code, path).
func (s *sanitizer) unwarn(code, path string) {
	for i := range s.res.Warnings {
		if s.res.Warnings[i].Code == code && s.res.Warnings[i].Path == path {
			s.res.Warnings = append(s.res.Warnings[:i], s.res.Warnings[i+1:]...)
			delete(s.seen, code+"\x00"+path)
			return
		}
	}
}

// schemeRemoved — снят ли путь (или объект, в котором он лежит) запретом по
// схеме. Такой путь материализовать нельзя: ядро отвергло бы его у этой
// схемы так же, как исходное значение.
func (s *sanitizer) schemeRemoved(path string) bool {
	parts := strings.Split(path, ".")
	for i := 1; i <= len(parts); i++ {
		if s.removed[strings.Join(parts[:i], ".")] {
			return true
		}
	}
	return false
}

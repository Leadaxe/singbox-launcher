package linkmap

// Значения, которых во входе нет, и следствия записи: defaults,
// default_from, missing, sets, implies, assigns.

import (
	"encoding/json"
	"sort"
	"strings"

	"singbox-launcher/core/config/registry"
)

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

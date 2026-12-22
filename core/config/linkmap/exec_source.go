package linkmap

// Откуда запись берёт значение: userinfo, список и карта источников,
// пары, extract, flatten.

import (
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
)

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
			src := s
			if s = normalizeValue(p.Normalize, s); strings.TrimSpace(s) == "" {
				if code := codeOf(p.OnItemInvalid); code != "" {
					st.notePath(code, e.Name, map[string]string{"value": src})
				}
				continue
			}
		}
		if set, ok := p.List.ItemMap[s]; ok {
			for _, it := range set {
				out = append(out, it)
			}
			continue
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
	// С политикой записи: два списка в один путь складываются `merge: append`
	// (маршруты IPv4 и IPv6), а не вытесняют друг друга молча.
	st.writeMerge(e.Name, src, items, out, path, p.Priority, e.Decl, "", p.Merge)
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

// rawString читает json.RawMessage как строку (default_from объявлен строкой).
func rawString(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) >= 2 && s[0] == '"' {
		return s[1 : len(s)-1]
	}
	return ""
}

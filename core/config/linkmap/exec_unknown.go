package linkmap

// Незнакомые параметры ссылки и ключи JSON — предупреждения.

import (
	"strings"

	"singbox-launcher/core/config/registry"
)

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
	directives := st.form.Space == "directives"
	roots := map[string]bool{}
	if directives {
		// У директив узел дерева — вся директива: объявлена она любой
		// записью, которая читает хоть один его ключ.
		for path := range st.declaredJSONPaths() {
			roots[strings.SplitN(path, ".", 2)[0]] = true
		}
	}
	for _, name := range st.space.JSONKeys() {
		if roots[strings.ToLower(name)] || st.space.optionalKeys[name] {
			continue
		}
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
	if directives {
		return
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

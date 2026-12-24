package backup

// Слияние источников при импорте (контракт 0.12.5, D-095).
//
// Импорт бэкапа — НЕ замена состояния, а слияние по идентичности: локальное,
// чего в файле нет, остаётся жить; совпавшее по идентичности получает
// настройки файла, не теряя истории; несовпавшее дописывается. Это логика
// LxBox, и лаунчер её повторяет — у пользователя с двумя приложениями один
// файл обязан давать один и тот же итог (D-095 перекрывает D-089).
//
// Идентичность у каждого вида своя, и это не косметика:
//
//   - подписка — URL: он и есть договор с провайдером, а тег/имя у неё
//     локальные и правятся руками;
//   - одиночный сервер — ТЕЛО (uri либо config_json): тег у него локальное
//     имя, и сравнивать по тегу значило бы плодить копии одного сервера,
//     переименованного на другой машине;
//   - цепочка и Направление — тег: они ссылочные сущности, на их имя метят
//     правила, и второго владельца у имени быть не может (§4).
//
// Полной замене подлежит РОВНО ОДНА секция — rules[] (§9 п. 7): ось порядка
// правил у сторон своя, и «долить» чужие номера в неё нечем. DNS сливается
// «своё сильнее» (importDNS), warp[] добавляется, vars и route.final живут по
// своим правилам — подробности в §9 нормы.

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/jsonfmt"
)

// mergeCounters — что сделало слияние, по видам записей.
//
// Считаем отдельно «добавлено» и «обновлено»: пользователю после импорта надо
// понимать, дописал он себе чужое или переписал своё, а одним числом
// «применено» эти два события неразличимы.
type mergeCounters struct {
	AddedSubscriptions   int
	UpdatedSubscriptions int
	AddedServers         int
	SkippedServers       int
	AddedFolders         int
	UpdatedFolders       int
	AddedChains          int
}

// applyFolderSettings переносит собственные настройки приехавшей папки на
// совпавшую локальную, оставляя ей идентичность и состав.
//
// Что НЕ трогается: ID (на него ссылаются NodeLink членов, detour и hops
// цепочек — переписать его значило бы осиротить ссылки ЭТОЙ машины), Name
// (он и есть ключ совпадения) и Nodes (состав сливается по телу отдельно).
//
// Что применяется — ровно то, что схема 1.0 у папки объявляет: включённость,
// политика тегов, свёртка и общий detour. Замещение целиком, а не по
// непустым: снятая на другой машине политика тегов обязана доехать снятой,
// иначе «слить» превратилось бы в «только добавить», и настройку нельзя было
// бы отменить переносом.
func applyFolderSettings(dst *state.Source, src state.Source) {
	dst.Enabled = src.Enabled
	dst.TagPolicy = src.TagPolicy
	dst.Replace = src.Replace
	dst.Detour = src.Detour
}

// applySubscriptionSettings переносит настройки приехавшей подписки на
// локальную, оставляя ей идентичность и историю.
//
// Что НЕ трогается: ID (на него ссылаются NodeLink и каталоги профилей),
// Nodes (состав с отметками включения — он живёт от fetch к fetch, а в файл
// не едет вовсе), UpdateStatus и Meta (диагностика ЭТОЙ машины: чужая история
// обновлений здесь врала бы).
//
// Что применяется — ровно то, что сторона умеет и что файл несёт: имя,
// включённость, политика тегов, интервал обновления, кап, фильтры отсева,
// свёртка, detour и слепок identity.
//
// fullSettings — несёт ли формат настройки, которых в схеме 0.12 нет
// (сегодня это одна `relays_in_directions`). У 1.0 дом им есть (§6.0), и у
// совпавшей подписки значение файла замещает локальное; у 0.12 поля в файле
// нет вовсе, и применить его «ноль» значило бы снять галку пользователя
// импортом старого файла — там оно не трогается, как и раньше.
func applySubscriptionSettings(dst *state.Source, src state.Source, fullSettings bool) {
	// Имя — только НЕПУСТОЕ: `label` в схеме необязателен, и запись без него
	// значит «эта сторона имени не носит», а не «сотри своё». Пустая строка
	// затёрла бы подпись, которой пользователь называет источник в списке.
	if src.Name != "" {
		dst.Name = src.Name
	}
	dst.Enabled = src.Enabled
	dst.TagPolicy = src.TagPolicy
	dst.Update = src.Update
	dst.MaxNodes = src.MaxNodes
	dst.Skip = src.Skip
	dst.Replace = src.Replace
	dst.Detour = src.Detour
	if fullSettings {
		dst.RelaysInDirections = src.RelaysInDirections
	}

	// Identity — СЛЕПОК целиком, а не поле за полем: отсутствие объекта
	// identity в файле значит «как в системе», и оставить здесь прежний UA
	// значило бы сохранить настройку, которую пользователь на той машине
	// снял. Слепок ставится тем, что уже разобрал importSourceIdentity: при
	// отсутствии объекта поля пусты — то самое «как в системе».
	dst.Identity = src.Identity.Clone()

	// Правила импорта (SPEC 213): один список, по одному не сливаются. Ключа
	// в файле нет — свои остаются (BACKUP.md §2).
	if src.ImportRules != nil {
		dst.ImportRules = src.ImportRules
	}
	if src.ImportRulesEnabled != nil {
		dst.ImportRulesEnabled = src.ImportRulesEnabled
	}

	mergeDisabledMarks(dst, src.PendingDisabled)
}

// mergeDisabledMarks ОБЪЕДИНЯЕТ отметки выключения: свои не перетираются,
// приехавшие доливаются.
//
// Объединение, а не замена, потому что отметка «этот узел мне не нужен» —
// решение пользователя, принятое на КОНКРЕТНОЙ машине, и файл с другой машины
// не знает, что здесь выключали. Включить обратно узел, снятый вручную,
// импорт настроек не должен.
//
// Тег, который есть среди уже загруженных узлов, применяется сразу
// (Enabled=false); остальные ждут первого достоверного fetch в
// PendingDisabled — тот же вердикт O2, что у чистого импорта.
func mergeDisabledMarks(dst *state.Source, incoming []string) {
	if len(incoming) == 0 {
		return
	}
	have := map[string]bool{}
	for _, tag := range dst.PendingDisabled {
		have[tag] = true
	}
	byTag := map[string]int{}
	for i := range dst.Nodes {
		byTag[dst.Nodes[i].Tag] = i
	}
	for _, tag := range incoming {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if at, ok := byTag[tag]; ok {
			dst.Nodes[at].Enabled = false
			dst.Nodes[at].DisabledByRule = false
			continue
		}
		if !have[tag] {
			have[tag] = true
			dst.PendingDisabled = append(dst.PendingDisabled, tag)
		}
	}
	sort.Strings(dst.PendingDisabled)
}

// serverMatcher узнаёт сервер файла среди уже стоящих (BACKUP.md §9 п. 2): по
// телу, а сервер с handshake_detour — ещё и по цели (контракт 1.1.261). WARP
// одного аккаунта, открытый через Германию, через Италию и напрямую, — три разных
// узла с одним телом: схлопнутые, они молча теряли бы страну.
type serverMatcher struct {
	s        *state.State
	folderAt *folderIndex
	// servers, folders — серверы файла по адресу в файле и имена его папок.
	servers map[state.NodeLink]*state.Node
	folders map[string]string
	// added — узлы, которые добавил этот импорт: их ссылки до переписи ещё в
	// адресах файла.
	added map[nodeAddr]bool
	// keys — ключи уже виденных узлов: разбирать тела на каждую запись файла
	// дорого. Тело узла за импорт не меняется, адреса не сдвигаются.
	keys map[nodeAddr]string
	// heal — узнанные узлы, чья ссылка здесь ведёт в исчезнувшую папку: им
	// достаётся ссылка файла.
	heal map[nodeAddr]state.NodeLink
}

func newServerMatcher(s *state.State, items []decodedSource, folderAt *folderIndex) *serverMatcher {
	m := &serverMatcher{s: s, folderAt: folderAt, servers: map[state.NodeLink]*state.Node{}, folders: map[string]string{},
		added: map[nodeAddr]bool{}, keys: map[nodeAddr]string{}, heal: map[nodeAddr]state.NodeLink{}}
	for i := range items {
		src := &items[i].Src
		switch src.Kind {
		case state.SourceKindServer:
			m.servers[state.NodeLink{Tag: src.NodeTagOrLabel()}] = &src.Node
		case state.SourceKindFolder:
			m.folders[items[i].FileFolderID] = src.Name
			for j := range src.Nodes {
				if n := &src.Nodes[j]; n.Kind == state.SourceKindServer {
					m.servers[state.NodeLink{FolderID: items[i].FileFolderID, Tag: n.Tag}] = n
				}
			}
		}
	}
	return m
}

// find — тот же узел в корне (folder < 0) или в папке folder; false — нет.
//
// Дедуп папки идёт в её пределах, а не по всему состоянию: один и тот же сервер в
// двух разных папках — законная раскладка (одна «рабочая», другая «запасная»), и
// схлопывать её импорт не вправе.
func (m *serverMatcher) find(n *state.Node, folder int) (nodeAddr, bool) {
	return m.findDepth(n, folder, 0)
}

func (m *serverMatcher) findDepth(n *state.Node, folder, depth int) (nodeAddr, bool) {
	key := folderMemberKey(n)
	if key == "" || depth > 8 {
		return nodeAddr{}, false
	}
	best, rank := nodeAddr{}, 0
	try := func(at nodeAddr, here *state.Node) bool {
		have, seen := m.keys[at]
		if !seen {
			have = folderMemberKey(here)
			m.keys[at] = have
		}
		if have != key || (here.HandshakeDetour == nil) != (n.HandshakeDetour == nil) {
			return false
		}
		r := 4
		if n.HandshakeDetour != nil {
			r = m.sameTarget(*n.HandshakeDetour, *here.HandshakeDetour, m.added[at], depth)
		}
		if r > rank {
			best, rank = at, r
		}
		return r == 4
	}
	if folder >= 0 {
		nodes := m.s.Sources[folder].Nodes
		for i := range nodes {
			if try(nodeAddr{src: folder, node: i}, &nodes[i]) {
				break
			}
		}
		return best, rank > 0
	}
	for i := range m.s.Sources {
		if m.s.Sources[i].Kind == state.SourceKindServer && try(nodeAddr{src: i, node: -1}, &m.s.Sources[i].Node) {
			break
		}
	}
	return best, rank > 0
}

// sameTarget — насколько ссылка файла и здешняя называют одного помощника; 0 —
// разных. Сильнее всего совпадение после слияния: помощник файла узнан в сервере,
// на который ведёт здешняя ссылка. Дальше — то же имя в той же папке, даже если
// помощник файла удалён здесь, отсутствует в файле или изменился: повторный импорт
// и восстановление из своего бэкапа не плодят копий.
func (m *serverMatcher) sameTarget(file, here state.NodeLink, added bool, depth int) int {
	same := func(a, b state.NodeLink) bool { return a.FolderID == b.FolderID && a.Tag == b.Tag }
	if added {
		if same(file, here) {
			return 4
		}
		return 0
	}
	mapped, folder, known := file, -1, file.FolderID == ""
	if !known {
		if name, inFile := m.folders[file.FolderID]; inFile {
			if at, ok := m.folderAt.lookup(file.FolderID, name); ok {
				folder, known = at, true
				mapped.FolderID = m.s.Sources[at].ID
			}
		}
	}
	if helper := m.servers[state.NodeLink{FolderID: file.FolderID, Tag: file.Tag}]; helper != nil && known {
		if at, ok := m.findDepth(helper, folder, depth+1); ok {
			landed := state.NodeLink{Tag: at.resolve(m.s).Tag}
			if at.node < 0 {
				landed.Tag = m.s.Sources[at.src].NodeTagOrLabel()
			} else {
				landed.FolderID = m.s.Sources[at.src].ID
			}
			if same(landed, here) {
				return 4
			}
		}
	}
	switch {
	case known && same(mapped, here):
		return 3
	case same(file, here):
		return 2
	}
	return 0
}

// skipped — узел файла узнан в узле at: его ссылка достаётся здешнему, если тот
// ведёт в папку, которой больше нет.
func (m *serverMatcher) skipped(at nodeAddr, incoming *state.Node) {
	here := at.resolve(m.s)
	if here == nil || here.HandshakeDetour == nil || incoming.HandshakeDetour == nil || m.added[at] {
		return
	}
	id := here.HandshakeDetour.FolderID
	if id == "" {
		return
	}
	for i := range m.s.Sources {
		if m.s.Sources[i].ID == id {
			return
		}
	}
	m.heal[at] = *incoming.HandshakeDetour
}

// folderMemberKey — ключ идентичности члена папки, по ВИДУ узла.
//
// У сервера идентичность — ТЕЛО (§9 п. 2): тег одиночного узла локальное имя,
// и переименованный на другой машине сервер обязан узнаться. У цепочки и
// провайдерской группы тела нет вовсе — их состав живёт в hops/group, а
// адресуются они ТЕГОМ, и в корне слияние их так и ключует (mergeChainItem по
// тегу). Внутри папки ключ обязан быть тем же: пока его не было, ключ выходил
// пустым, «сравнивать нечем» означало «не дубль», и каждый повторный импорт
// одного файла дописывал ещё одну копию (auto-eu, auto-eu-2, auto-eu-3…) —
// лишняя urltest-группа в конфиге и безграничный рост состояния.
func folderMemberKey(n *state.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case state.SourceKindChain, state.SourceKindAuto:
		tag := strings.TrimSpace(n.Tag)
		if tag == "" {
			// Безымянная ссылочная запись: адресоваться ей нечем, и отличить
			// её от второй такой же тоже. Пустой ключ = «не дубль».
			return ""
		}
		return string(n.Kind) + "\x00" + tag
	default:
		return nodeBodyKey(n)
	}
}

// nodeBodyKey — ключ дедупа одиночного узла: его ТЕЛО, без имени.
//
// Ключ строится от ORIGIN, а Body берётся ТОЛЬКО когда origin'а нет. Порядок
// здесь не вкусовой, а единственно работающий: origin — это исходник записи в
// той же форме, в какой она едет в файле (`uri` либо `config_json`), и он есть
// у обеих сторон всегда. Body же появляется у локального узла ПОСЛЕ
// материализации (сборка, fetch, правка JSON), а у только что приехавшего из
// файла uri-узла его ещё нет вовсе.
//
// Раньше первым проверялся Body — и дедуп разваливался ровно на живом
// состоянии: материализованный локальный сервер давал ключ по телу
// ("json\x00…"), приехавший с тем же `uri` — ключ по исходнику ("raw\x00…"),
// один и тот же сервер не совпадал, и каждый повторный импорт удваивал его.
// В корпусе это не ловилось, потому что там обе стороны не материализованы.
//
// Формы ключа:
//
//   - origin.kind=uri: `TrimSpace` и БЕЗ фрагмента `#имя` — у share-URI это
//     имя узла, а не часть тела;
//   - origin.kind=singbox|xray и wg_ini: тело = сам текст исходника; JSON
//     идёт в нормальную форму (см. canonicalJSONKey; §9 контракта 1.1.165),
//     wg-quick сравнивается текстом —
//     разбирать INI ради ключа нечем, а `#` там начинает комментарий строки и
//     отрезать по нему нельзя;
//   - origin нет → Body в нормальной форме: узел, созданный руками с нуля,
//     исходника не имеет, и тело — единственное, что у него есть.
//
// Пустой ключ означает «сравнивать нечем»: такая запись никогда не считается
// дублем — молча проглотить её значило бы потерять запись, о которой
// пользователь ничего не узнает.
func nodeBodyKey(n *state.Node) string {
	if n == nil {
		return ""
	}
	if n.Origin != nil {
		raw := strings.TrimSpace(n.Origin.Raw)
		if raw == "" {
			return ""
		}
		switch n.Origin.Kind {
		case state.OriginKindURI:
			if at := strings.Index(raw, "#"); at >= 0 {
				raw = strings.TrimSpace(raw[:at])
			}
			if raw == "" {
				return ""
			}
			return "raw\x00" + raw
		case state.OriginKindSingbox, state.OriginKindXray:
			// Префикс общий с телом записи без исходника: узел, созданный
			// руками с нуля, и тот же узел, приехавший sing-box источником,
			// обязаны узнаться. Xray-текст каноническому sing-box телу не
			// равен по построению — отдельный префикс диалекту не нужен.
			// Комментарии исходника (контракт 1.1.172) в тело не входят:
			// тот же узел с пометками и без них — одна запись.
			if key := canonicalJSONKey(json.RawMessage(jsonfmt.StripComments(raw))); key != "" {
				return "json\x00" + key
			}
			// Исходник объявлен JSON'ом, но не разбирается: сравниваем
			// текстом — это лучше, чем не сравнивать вовсе.
			return "raw\x00" + raw
		default:
			// wg_ini и всякий будущий вид: тело = текст исходника как есть.
			return "raw\x00" + raw
		}
	}
	if len(n.Body) > 0 {
		if key := canonicalJSONKey(n.Body); key != "" {
			return "json\x00" + key
		}
	}
	return ""
}

// canonicalJSONKey — тело в НОРМАЛЬНОЙ ФОРМЕ: ключи объектов отсортированы
// рекурсивно, пробелов нет, текст — сырой UTF-8 без HTML- и юникод-экранирования.
//
// Форма ровно та же, что у identity-хэша (D-007, marshalCanonicalJSON в
// core/config): два приложения обязаны получить один ключ из одного тела, а
// «то же тело с переставленными ключами» — это одно тело, а не второй сервер.
// SetEscapeHTML(false) здесь не косметика: с ним `&` в пути или пароле даёт
// `&`, и то же тело, прошедшее через эмиттер с другими настройками
// экранирования, перестало бы узнаваться.
//
// Пустая строка = разобрать не удалось (тогда сравнивают сырой текст).
func canonicalJSONKey(raw json.RawMessage) string {
	var v interface{}
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	// Верхнеуровневые `tag` и `detour` снимаются — ровно та же форма, что у
	// identity-хэша (D-007), и симметрично отрезанному у uri фрагменту:
	// `tag` это ИМЯ узла, а `detour` — путь дозвона к нему, и ни то, ни
	// другое телом сервера не является. Тот же сервер с другим "tag" в
	// JSON — та же запись, иначе дедуп по телу ловил бы переименование у
	// uri-узлов и пропускал у json-узлов.
	if obj, ok := v.(map[string]interface{}); ok {
		delete(obj, "tag")
		delete(obj, "detour")
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(canonicalJSONValue(v)) != nil {
		return ""
	}
	// Encode дописывает "\n" — он в ключе лишний.
	return strings.TrimRight(buf.String(), "\n")
}

// canonicalJSONValue рекурсивно сортирует ключи объектов; порядок элементов
// массивов сохраняется — в alpn и allowed_ips он значим.
func canonicalJSONValue(v interface{}) interface{} {
	switch x := v.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make(map[string]interface{}, len(x))
		for _, k := range keys {
			out[k] = canonicalJSONValue(x[k])
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i := range x {
			out[i] = canonicalJSONValue(x[i])
		}
		return out
	default:
		return v
	}
}

// takenSourceIDs — занятые ULID источников.
func takenSourceIDs(sources []state.Source) map[string]bool {
	out := map[string]bool{}
	for i := range sources {
		if sources[i].ID != "" {
			out[sources[i].ID] = true
		}
	}
	return out
}

// freshIDIfTaken — id из файла, а при коллизии свежий ULID (§9 п.7).
func freshIDIfTaken(id string, taken map[string]bool) string {
	if id == "" || taken[id] {
		return state.MakeULID()
	}
	return id
}

// nodeAddr — адрес узла в состоянии: индекс источника и индекс внутри его
// состава (-1 = сам источник, то есть корневой узел).
//
// Адрес, а не указатель: слияние ДОПИСЫВАЕТ в s.Sources, и срез при росте
// переезжает в памяти — указатель, взятый до append'а, указывал бы в
// освобождённый массив. Ошибка тихая: правки уходили бы в никуда, и ось
// правил узла «иногда» оставалась бы неперенумерованной.
type nodeAddr struct {
	src  int
	node int
}

func (a nodeAddr) resolve(s *state.State) *state.Node {
	if a.src < 0 || a.src >= len(s.Sources) {
		return nil
	}
	if a.node < 0 {
		return &s.Sources[a.src].Node
	}
	if a.node >= len(s.Sources[a.src].Nodes) {
		return nil
	}
	return &s.Sources[a.src].Nodes[a.node]
}

// mergedInfo — что слияние обязано рассказать вызывающему.
//
// Факты, которых по самому состоянию уже не восстановить: какие узлы ПРИЕХАЛИ
// этим файлом (их секции участвуют в перенумерации оси), как переехали id
// контейнеров и куда легли узлы файла (по ним переписываются ссылки).
type mergedInfo struct {
	// folderIDs — карта «id контейнера в файле → id здесь»: папки и
	// подписки. Совпавший контейнер держит СВОЙ id, новый — id из файла или
	// свежий ULID при коллизии, поэтому ссылки файла обязаны переехать.
	folderIDs map[string]string
	// linked — записи, чьи ссылки приехали файлом и подлежат переписи.
	linked []linkedNode
	// landed — где легли узлы файла, если слияние дало им другой адрес.
	landed landings
	// match — узнавание серверов.
	match *serverMatcher
}

// linkedNode — запись со ссылками из файла.
type linkedNode struct {
	at nodeAddr
	// fileContainer — id контейнера-владельца В ФАЙЛЕ у члена папки 1.0.
	// Член группы без folder_id адресует свой контейнер (NODE_LINK.md §5.1
	// № 8), и за переименованием, которое сделало слияние, он может пойти
	// только по ключу файла. Пусто у корневых записей и у членов папки 0.x.
	fileContainer string
}

// landings — куда легли узлы файла, когда слияние дало им ДРУГОЙ адрес, чем в
// файле (NODE_LINK.md §7.2).
//
// Член папки, легший в совпавшую папку, уникализируется (`X` → `X-2`) или
// узнаётся по телу в уже стоящем узле под его тегом; корневой узел
// уникализируется в корневом пространстве или узнаётся по телу. Ссылки файла
// написаны адресами ФАЙЛА, и оставить их как есть значило бы молча увести
// ссылку на тёзку — узел приёмника с тем же тегом — или повесить её, а ссылка
// никогда не переуказывается на другой узел (§6 правило 3).
type landings struct {
	// members — член контейнера файла 1.0: (id контейнера в файле, сырой тег
	// в файле) → сырой тег здесь. Контейнер переписывается картой folderIDs.
	members map[memberKey]string
	// roots — корневой узел файла: тег в файле → тег здесь.
	roots map[string]string
	// legacyIDs — запись файла 0.x по своему id (`servers[].id`,
	// `chains[].id`) → адрес узла здесь. В 0.12 `detour_node_source_id`
	// адресовал источник-цель, а сервер там сам себе источник; в модели 1.0
	// корневой узел адресуется `{tag}`, член папки — парой (§7.4).
	legacyIDs map[string]state.NodeLink
	// fileFinals — член папки файла 1.0 по ФИНАЛЬНОМУ тегу в файле (политика
	// папки файла + сырой тег файла) → адреса здесь. Терпимость §7.3: ссылка
	// `{tag: финальный}` называет узел именем из файла.
	fileFinals map[string][]state.NodeLink
	// legacyTags — член папки файла 0.x по сырому тегу в файле → адреса
	// здесь (строковые позиции цепочек 0.x, resolveImportedHops).
	legacyTags map[string][]state.NodeLink
	// renamed — адреса здесь у членов, которых файл ДОБАВИЛ под другим тегом:
	// здешнее имя такому члену дало слияние, и ссылка по этому имени называла
	// кого-то другого.
	renamed map[state.NodeLink]bool
	// renamedRoots — то же для корневых узлов: имена, которые дало слияние.
	renamedRoots map[string]bool
	// added — серверы, которые файл ДОБАВИЛ: только им импорт вправе дать
	// другое имя (uniqueImportedNames).
	added []nodeAddr
	// folderServers — серверы папок файла 1.0 в его порядке: имена, под
	// которыми их могла назвать цель правила, и адрес здесь (BACKUP.md §3).
	folderServers []landedFolderServer
}

// memberKey — член контейнера адресом ФАЙЛА.
type memberKey struct {
	folderID string
	tag      string
}

func newLandings() landings {
	return landings{
		members:    map[memberKey]string{},
		roots:      map[string]string{},
		legacyIDs:  map[string]state.NodeLink{},
		fileFinals: map[string][]state.NodeLink{},
		legacyTags: map[string][]state.NodeLink{},
		renamed:    map[state.NodeLink]bool{},

		renamedRoots: map[string]bool{},
	}
}

// root — корневой узел файла с тегом fileTag лёг здесь под тегом here.
// Первая запись побеждает: два корневых узла файла с одним тегом — файл, в
// котором ссылка по этому тегу и так неоднозначна.
func (l *landings) root(fileTag, here string) {
	if fileTag == "" {
		return
	}
	if _, dup := l.roots[fileTag]; !dup {
		l.roots[fileTag] = here
	}
}

// member — член контейнера файла лёг здесь по адресу here. added — член
// ДОБАВЛЕН этим импортом (а не узнан по телу в уже стоящем узле).
func (l *landings) member(fileContainer, fileTag, fileFinal string, here state.NodeLink, added bool) {
	if fileContainer != "" {
		key := memberKey{folderID: fileContainer, tag: fileTag}
		if _, dup := l.members[key]; !dup {
			l.members[key] = here.Tag
		}
	}
	if fileFinal != "" {
		l.fileFinals[fileFinal] = append(l.fileFinals[fileFinal], here)
	}
	if added && here.Tag != fileTag {
		l.renamed[here] = true
	}
}

// rewriteLinks переписывает ссылки, приехавшие файлом, с адресов ФАЙЛА на
// адреса здесь (NODE_LINK.md §7.2, §7.4): detour узлов, общий detour
// контейнеров, `hops[]`, `group.members[]` и умолчание группы.
//
// Ссылка, чьей цели в файле не было, остаётся КАК ЕСТЬ: импорт не выдумывает
// адрес, а сборка скажет о недостижимой цели сама (fail-closed). Молча снять
// ссылку было бы хуже: узел тихо пошёл бы напрямую.
func (m *mergedInfo) rewriteLinks(s *state.State) {
	for _, ln := range m.linked {
		n := ln.at.resolve(s)
		if n == nil {
			continue
		}
		if n.Detour != nil {
			*n.Detour = m.fileLinkHere(*n.Detour)
		}
		if n.HandshakeDetour != nil {
			*n.HandshakeDetour = m.fileLinkHere(*n.HandshakeDetour)
		}
		for i := range n.Hops {
			n.Hops[i] = m.fileLinkHere(n.Hops[i])
		}
		if n.Group != nil {
			m.rewriteGroup(n.Group, ln.at.node >= 0, ln.fileContainer)
		}
	}
	for at, link := range m.match.heal {
		here := m.fileLinkHere(link)
		at.resolve(s).HandshakeDetour = &here
	}
}

// fileLinkHere — адрес здесь для ссылки, записанной адресом файла.
//
// Ссылка без folder_id — корневое имя: переписывается, только если это
// корневой узел файла, легший под другим тегом. Ссылка с folder_id — сперва
// запись 0.x по своему id (сервер или цепочка как источник-цель), затем
// контейнер по карте id и член контейнера по тегу, под которым он лёг.
func (m *mergedInfo) fileLinkHere(link state.NodeLink) state.NodeLink {
	if link.FolderID == "" {
		if here, ok := m.landed.roots[link.Tag]; ok {
			link.Tag = here
		}
		return link
	}
	if here, ok := m.landed.legacyIDs[link.FolderID]; ok {
		return here
	}
	local, ok := m.folderIDs[link.FolderID]
	if !ok {
		return link
	}
	if here, ok := m.landed.members[memberKey{folderID: link.FolderID, tag: link.Tag}]; ok {
		link.Tag = here
	}
	link.FolderID = local
	return link
}

// rewriteGroup — состав и умолчание группы, приехавшей файлом.
//
// Умолчание — такая же ссылка NodeLink, как член, и переписывается тем же
// правилом: контейнер по карте id, тег — за переименованием слиянием. Ссылка
// без folder_id внутри контейнера адресует свой контейнер, а не корень
// (§5.1 № 8): её форма остаётся прежней, а тег идёт за переименованием по
// ключу контейнера файла; до пары её доводит нормализация ссылок импорта.
func (m *mergedInfo) rewriteGroup(g *state.AutoGroup, inContainer bool, fileContainer string) {
	rewrite := func(link *state.NodeLink) {
		switch {
		case link.FolderID != "" || !inContainer:
			*link = m.fileLinkHere(*link)
		case fileContainer != "":
			if here, ok := m.landed.members[memberKey{folderID: fileContainer, tag: link.Tag}]; ok {
				link.Tag = here
			}
		}
	}
	for i := range g.Members {
		rewrite(&g.Members[i])
	}
	if g.Default != nil {
		// Новый экземпляр: указатель мог прийти общим с разобранным файлом.
		def := *g.Default
		rewrite(&def)
		g.Default = &def
	}
}

// folderIndex — локальные папки, разложенные по обоим ключам сопоставления:
// по `id` (ULID) и по имени.
//
// Имя — норма §9 п. 3 («одно имя = одна папка»), и для файла 0.12 она
// единственно возможная: у папки там нет собственной записи, а значит и id.
// В форме 1.0 у папки id есть, и он строже имени: UI допускает ДВЕ папки с
// одним именем (это законная раскладка), а карта «имя → папка» видит из них
// только первую. Импорт собственного экспорта 1.0 в то же состояние из-за
// этого матчил вторую папку файла в ПЕРВУЮ локальную и дописывал её состав
// туда (дедуп по телу не спасал — тела разные): состояние росло на каждом
// импорте, идемпотентность ломалась.
//
// Поэтому порядок: сперва id, потом имя. Совпадение по id — это «та же самая
// папка, файл с этой машины»; совпадение по имени — «папка с тем же именем на
// ЧУЖОЙ машине», и это по-прежнему норма §9 (id совпавшей остаётся локальным,
// у новой берётся из файла). Первая победившая в обеих картах: второй ключ на
// ту же папку размножил бы настройки файла.
type folderIndex struct {
	byID   map[string]int
	byName map[string]int
	// freshByName — имена, под которыми в индексе стоит папка, ЗАВЕДЁННАЯ
	// этим же импортом из записи 1.0 с собственным id. По имени такие не
	// находятся: см. lookup.
	freshByName map[string]bool
}

func newFolderIndex() *folderIndex {
	return &folderIndex{byID: map[string]int{}, byName: map[string]int{}, freshByName: map[string]bool{}}
}

// addExisting — папка, которая была в состоянии ДО импорта. Находится обоими
// ключами.
func (f *folderIndex) addExisting(id, name string, at int) {
	f.put(id, name, at, false)
}

// addCreated — папка, заведённая ЭТИМ импортом из записи `sources[]` формата
// 1.0. Находится по своему id (повторная запись с тем же id в одном файле —
// это одна папка) и НЕ находится по имени.
func (f *folderIndex) addCreated(id, name string, at int) {
	f.put(id, name, at, true)
}

// addCreated0x — папка, заведённая этим импортом из плоского `servers[]`
// формата 0.x (`ensureFolderAt`). Находится ПО ИМЕНИ — иначе каждая
// следующая запись с тем же `folder:` заводила бы ещё одну папку: имя там
// единственный ключ, которым записи файла связаны между собой.
func (f *folderIndex) addCreated0x(id, name string, at int) {
	f.put(id, name, at, false)
}

func (f *folderIndex) put(id, name string, at int, fresh bool) {
	if id != "" {
		if _, dup := f.byID[id]; !dup {
			f.byID[id] = at
		}
	}
	if _, dup := f.byName[name]; !dup {
		f.byName[name] = at
		f.freshByName[name] = fresh
	}
}

// lookup — папка файла среди локальных: сначала по id (если он у входа
// есть), затем по имени. Пустой fileID = вход без id (0.x) — там остаётся
// ровно сегодняшнее сопоставление по имени.
//
// По имени находятся только папки, которые существовали в состоянии ДО этого
// импорта. Папка, заведённая этим же импортом из ДРУГОГО id, по имени не
// матчится — заводится ещё одна. Иначе импорт файла-близнеца в ПУСТОЕ
// состояние терял структуру самого файла: первая «Folder 1» (id A) заводилась,
// вторая (id B) по id не находилась, по имени попадала в только что
// заведённую A, и 18 источников превращались в 17 с составом обеих папок в
// первой. «Одно имя = одна папка» (§9 п. 3) — правило про СОСТОЯНИЕ
// приёмника, а не про содержимое файла: в файле папок две, и схлопывать их
// импорт не вправе.
func (f *folderIndex) lookup(fileID, name string) (int, bool) {
	if fileID != "" {
		if at, ok := f.byID[fileID]; ok {
			return at, true
		}
	}
	if f.freshByName[name] {
		return 0, false
	}
	at, ok := f.byName[name]
	return at, ok
}

// mergeSources — ОДИН проход слияния источников по §9, в порядке файла.
//
// Порядок нормативен («новые встают в конец, в порядке файла», §9 п. 8), и
// проход поэтому один на все виды записей: разложи его на «сперва подписки,
// потом серверы, потом цепочки» — и состав s.Sources после импорта зависел бы
// от вида записи, а не от файла; обратный экспорт переставлял бы записи
// местами, и круг «экспорт → импорт → экспорт» перестал бы быть тождеством.
//
// rootTags — занятые имена корневого пространства, снятые ВЫЗЫВАЮЩИМ до
// импорта Направлений (см. applyDecoded): считать их здесь значило бы
// уникализировать приехавший узел против Направления из того же файла.
func mergeSources(s *state.State, items []decodedSource, rootTags map[string]bool, warns *[]Warning, cnt *mergeCounters) mergedInfo {
	info := mergedInfo{folderIDs: map[string]string{}, landed: newLandings()}

	// Индексы идентичности строятся ОДИН раз на проход и поддерживаются по
	// ходу: пересобирать их на каждой записи значило бы не увидеть только что
	// добавленную (второй сервер с тем же телом удвоился бы).
	byURL := map[string]int{}
	for i := range s.Sources {
		if s.Sources[i].Kind != state.SourceKindSubscription {
			continue
		}
		// Первая победившая: два локальных источника на один URL — состояние,
		// которое лаунчер сам не создаёт, но в чужом файле встретиться может;
		// сливать в обе значило бы размножить настройки файла.
		if url := s.Sources[i].URL; url != "" {
			if _, dup := byURL[url]; !dup {
				byURL[url] = i
			}
		}
	}
	folderAt := newFolderIndex()
	info.match = newServerMatcher(s, items, folderAt)
	for i := range s.Sources {
		switch s.Sources[i].Kind {
		case state.SourceKindFolder:
			folderAt.addExisting(s.Sources[i].ID, s.Sources[i].Name, i)
		}
	}
	existingChains := map[string]bool{}
	for i := range s.Sources {
		// Корневая группа (контракт 1.1.191) сливается тем же правилом, что
		// цепочка: ссылочная запись, ключ — тег.
		if s.Sources[i].Kind == state.SourceKindChain || s.Sources[i].Kind == state.SourceKindAuto {
			existingChains[s.Sources[i].NodeTagOrLabel()] = true
		}
	}
	takenIDs := takenSourceIDs(s.Sources)

	for _, item := range items {
		switch item.Kind {
		case decodedSubscription:
			mergeSubscriptionItem(s, item, byURL, takenIDs, cnt, &info)
		case decodedServer:
			mergeServerItem(s, item, folderAt, rootTags, takenIDs, cnt, &info)
		case decodedFolder:
			mergeFolderItem(s, item, folderAt, takenIDs, cnt, &info)
		case decodedChain:
			mergeChainItem(s, item, existingChains, takenIDs, warns, cnt, &info)
		}
	}
	return info
}

// mergeSubscriptionItem — подписка по URL (§9 п. 1).
//
// Совпала → локальная запись ОСТАЁТСЯ (её id, nodes[] с историей,
// UpdateStatus), а настройки берутся из файла. Не совпала → добавляется в
// конец. Ключ — `url` БАЙТ В БАЙТ, без всякой нормализации: любая нормализация
// обязана совпасть у двух реализаций посимвольно, иначе одна сторона сольёт
// записи, а вторая заведёт вторую подписку на тот же адрес.
func mergeSubscriptionItem(s *state.State, item decodedSource, byURL map[string]int, takenIDs map[string]bool, cnt *mergeCounters, info *mergedInfo) {
	incoming := item.Src
	// id подписки В ФАЙЛЕ: им адресованы ссылки файла на её узлы
	// (`{folder_id, tag}`), и он же ключ карты id — и у совпавшей по URL
	// подписки (она держит свой id), и у новой (коллизия даёт свежий ULID).
	fileID := incoming.ID
	url := incoming.URL
	at, hit := byURL[url]
	if url == "" || !hit {
		// Новая подписка: id из файла, а при коллизии — свежий ULID.
		// Совпавший id у РАЗНЫХ подписок означал бы два владельца одной
		// адресации (NodeLink.folderId, каталоги профилей, отчёты).
		incoming.ID = freshIDIfTaken(incoming.ID, takenIDs)
		takenIDs[incoming.ID] = true
		s.Sources = append(s.Sources, incoming)
		at = len(s.Sources) - 1
		if url != "" {
			byURL[url] = at
		}
		// Общий detour подписки — такая же ссылка на папку, как у узла, и
		// переписки по карте id она требует ровно так же.
		info.linked = append(info.linked, linkedNode{at: nodeAddr{src: at, node: -1}})
		cnt.AddedSubscriptions++
	} else {
		applySubscriptionSettings(&s.Sources[at], incoming, item.FullSettings)
		// Настройки файла заместили detour локальной записи — значит ссылка
		// теперь ИЗ ФАЙЛА, и её id тоже надо переписать.
		info.linked = append(info.linked, linkedNode{at: nodeAddr{src: at, node: -1}})
		cnt.UpdatedSubscriptions++
	}
	// Узлы подписки в файл не едут, а сырые теги у обеих сторон одни и те же
	// (IDENTITY.md §1) — ссылке на член подписки достаточно переписать id.
	if fileID != "" {
		info.folderIDs[fileID] = s.Sources[at].ID
	}
}

// mergeServerItem — одиночный узел по ТЕЛУ (§9 пп. 2–3).
//
// Тег у одиночного узла — локальное имя, и один и тот же сервер,
// переименованный на другой машине, обязан узнаться, иначе каждый импорт
// плодил бы его копию. Совпавшее тело — пропуск БЕЗ warning: это не потеря, а
// «у тебя уже есть».
//
// Имя папки (item.Folder) сравнивается КАК ЕСТЬ — без подрезки и с учётом
// регистра: «DE» и «de » — две разные папки.
func mergeServerItem(s *state.State, item decodedSource, folderAt *folderIndex, rootTags map[string]bool, takenIDs map[string]bool, cnt *mergeCounters, info *mergedInfo) {
	incoming := item.Src
	// Имя и id узла В ФАЙЛЕ: ими его адресуют ссылки файла, а слияние вправе
	// дать узлу другое имя (уникализация, узнавание по телу).
	fileTag, fileID := incoming.NodeTagOrLabel(), incoming.ID
	if item.Folder == "" {
		if hit, dup := info.match.find(&incoming.Node, -1); dup {
			at := hit.src
			info.match.skipped(hit, &incoming.Node)
			// Узел уже есть: тело то же. Поля записи из файла — только true:
			// отсутствие поля неотличимо от false и своё не сбрасывает (D-134).
			s.Sources[at].NodeRecordFlags.MergeTrue(incoming.NodeRecordFlags)
			// Каталог совпавшего узла свой: чужое имя увело бы его в новый
			// каталог и новое устройство tailnet.
			if incoming.TaildropDoubleCopy != nil {
				s.Sources[at].TaildropDoubleCopy = incoming.TaildropDoubleCopy
			}
			info.landedRoot(fileTag, fileID, s.Sources[at].NodeTagOrLabel(), item.FullSettings)
			cnt.SkippedServers++
			return
		}
		incoming.Tag = state.UniqueTag(rootTags, incoming.Tag)
		if s.StateDirIDTaken(incoming.StateDirID) {
			incoming.StateDirID = state.NewStateDirID()
		}
		incoming.ID = freshIDIfTaken(incoming.ID, takenIDs)
		takenIDs[incoming.ID] = true
		if incoming.Tag != "" {
			rootTags[incoming.Tag] = true
		}
		s.Sources = append(s.Sources, incoming)
		at := len(s.Sources) - 1
		info.match.added[nodeAddr{src: at, node: -1}] = true
		if here := s.Sources[at].NodeTagOrLabel(); here != fileTag {
			info.landed.renamedRoots[here] = true
		}
		info.linked = append(info.linked, linkedNode{at: nodeAddr{src: at, node: -1}})
		info.landed.added = append(info.landed.added, nodeAddr{src: at, node: -1})
		info.landedRoot(fileTag, fileID, s.Sources[at].NodeTagOrLabel(), item.FullSettings)
		cnt.AddedServers++
		return
	}

	folder := ensureFolderAt(s, item.Folder, folderAt, cnt)
	here, added := addFolderMember(s, folder, incoming.Node, "", cnt, info)
	// Член папки 0.x: в файле у папки нет ни записи, ни id, и ссылки файла
	// адресуют сам сервер — id записи (`detour_node_source_id`) или сырым
	// тегом (строковые позиции цепочек).
	if !item.FullSettings && here.Tag != "" {
		if fileID != "" {
			info.landed.legacyIDs[fileID] = here
		}
		key := strings.TrimSpace(fileTag)
		info.landed.legacyTags[key] = append(info.landed.legacyTags[key], here)
		info.landed.member("", fileTag, "", here, added)
	}
}

// landedRoot — корневой узел файла (тег fileTag, id записи fileID) лёг здесь
// под тегом here.
//
// id записи запоминается только у формата 0.x (fullSettings == false): лишь
// там id сервера бывает адресом ссылки (`detour_node_source_id`); в 1.0 id
// корневого узла адресом не является (NODE_LINK.md §2 п. 5).
func (m *mergedInfo) landedRoot(fileTag, fileID, here string, fullSettings bool) {
	if here == "" {
		return
	}
	m.landed.root(fileTag, here)
	if !fullSettings && fileID != "" {
		m.landed.legacyIDs[fileID] = state.NodeLink{Tag: here}
	}
}

// mergeFolderItem — папка формата 1.0: сама папка по ID, затем по ИМЕНИ, её
// состав по телу.
//
// Настройки самой папки (политика тегов, свёртка, общий detour) едут только в
// 1.0 — в 0.12 у папки дома не было вовсе. Совпавшая по имени папка держит
// СВОЙ id: на него ссылаются NodeLink и каталоги профилей, и переписать его
// значило бы осиротить ссылки этой машины. Поэтому id файла запоминается в
// карте — по ней переедут ссылки приехавших записей.
//
// Настройки СОВПАВШЕЙ папки берутся из файла ровно так же, как у совпавшей
// подписки (§9 п. 1): у записи из файла своя идентичность — имя, и держать
// локальные настройки значило бы применить полписи. Раньше настройки
// применялись только к новой папке, и главный сценарий переноса (на приёмнике
// папка с тем же именем уже есть) терял их молча — при том что §6.0 завёл им
// дом в 1.0 именно ради переноса.
//
// Сопоставление — folderIndex.lookup: id файла сильнее имени. Нормы §9 это не
// меняет (совпавшая держит локальный id, новая берёт из файла) — это
// уточнение для формата, у которого id папки вообще есть.
func mergeFolderItem(s *state.State, item decodedSource, folderAt *folderIndex, takenIDs map[string]bool, cnt *mergeCounters, info *mergedInfo) {
	at, existed := folderAt.lookup(item.FileFolderID, item.Src.Name)
	if !existed {
		incoming := item.Src
		incoming.Nodes = nil
		incoming.ID = freshIDIfTaken(incoming.ID, takenIDs)
		takenIDs[incoming.ID] = true
		at = len(s.Sources)
		folderAt.addCreated(incoming.ID, incoming.Name, at)
		s.Sources = append(s.Sources, incoming)
		info.linked = append(info.linked, linkedNode{at: nodeAddr{src: at, node: -1}})
		cnt.AddedFolders++
	} else if item.FullSettings {
		// Состав не трогаем: он сливается ниже по телу (§9 п. 3). Заменяются
		// ровно собственные настройки контейнера — те, что 1.0 везёт, а 0.12
		// не выражала вовсе (поэтому под флагом: у 0.x папки отдельной записи
		// нет, она собирается из членов, и «пустых настроек» там не бывает).
		applyFolderSettings(&s.Sources[at], item.Src)
		info.linked = append(info.linked, linkedNode{at: nodeAddr{src: at, node: -1}})
		cnt.UpdatedFolders++
	}
	if item.FileFolderID != "" {
		info.folderIDs[item.FileFolderID] = s.Sources[at].ID
	}
	for _, n := range item.Src.Nodes {
		fileTag := n.Tag
		here, added := addFolderMember(s, at, n, item.FileFolderID, cnt, info)
		if here.Tag == "" {
			continue
		}
		// Финальный тег в файле — с политикой ПАПКИ ФАЙЛА: ссылка без
		// folder_id называет член тем именем, которое он носил там.
		fileFinal, _ := state.NodeLinkFinalTag(item.Src.TagPolicy, fileTag)
		info.landed.member(item.FileFolderID, fileTag, fileFinal, here, added)
		if n.Kind == state.SourceKindServer {
			info.landed.folderServers = append(info.landed.folderServers, landedFolderServer{
				forms: fileFinalForms(item.Src.TagPolicy, fileTag),
				here:  here,
				on:    item.Src.Enabled && n.Enabled,
			})
		}
	}
}

// ensureFolder — папка по имени: найденная или заведённая (0.x-вход, где
// отдельной записи у папки нет и она собирается из членов).
//
// Пустое имя сюда не доходит: оно означает корень, а не папку без имени — у
// безымянной папки не было бы способа адресовать её членов.
//
// Ключ здесь ТОЛЬКО имя: у 0.x папка — это поле `folder` записи servers[], id
// у неё нет вовсе, и сопоставлять по нему нечем.
func ensureFolderAt(s *state.State, name string, folderAt *folderIndex, cnt *mergeCounters) int {
	at, ok := folderAt.lookup("", name)
	if !ok {
		at = len(s.Sources)
		id := state.MakeULID()
		folderAt.addCreated0x(id, name, at)
		s.Sources = append(s.Sources, state.Source{
			Node: state.Node{Kind: state.SourceKindFolder, Enabled: true},
			ID:   id,
			Name: name,
		})
		cnt.AddedFolders++
	}
	return at
}

// addFolderMember — член папки: дедуп по телу В ПРЕДЕЛАХ ЭТОЙ папки.
//
// Один и тот же сервер в двух разных папках — законная раскладка (одна
// «рабочая», другая «запасная»), и схлопывать её импорт не вправе.
// Существующие члены остаются на местах, новые дописываются в конец в порядке
// файла, тег уникализируется внутри папки.
//
// Возвращает адрес, под которым член лёг здесь (узнанный по телу — адрес уже
// стоящего узла), и признак «добавлен»: по ним ссылки файла идут за членом,
// которого слияние переименовало (NODE_LINK.md §7.2). fileContainer — id папки
// в файле (1.0), им ключуются члены групп без folder_id.
func addFolderMember(s *state.State, folderAt int, node state.Node, fileContainer string, cnt *mergeCounters, info *mergedInfo) (state.NodeLink, bool) {
	folder := &s.Sources[folderAt]
	if at, dup := info.match.find(&node, folderAt); dup {
		hit := at.node
		info.match.skipped(at, &node)
		folder.Nodes[hit].NodeRecordFlags.MergeTrue(node.NodeRecordFlags) // только true
		if node.TaildropDoubleCopy != nil {
			folder.Nodes[hit].TaildropDoubleCopy = node.TaildropDoubleCopy
		}
		cnt.SkippedServers++
		return state.NodeLink{FolderID: folder.ID, Tag: folder.Nodes[hit].Tag}, false
	}
	if s.StateDirIDTaken(node.StateDirID) {
		node.StateDirID = state.NewStateDirID()
	}
	taken := map[string]bool{}
	for i := range folder.Nodes {
		taken[folder.Nodes[i].Tag] = true
	}
	node.Tag = state.UniqueTag(taken, node.Tag)
	folder.Nodes = append(folder.Nodes, node)
	at := len(folder.Nodes) - 1
	info.match.added[nodeAddr{src: folderAt, node: at}] = true
	info.linked = append(info.linked, linkedNode{at: nodeAddr{src: folderAt, node: at}, fileContainer: fileContainer})
	if node.Kind == state.SourceKindServer {
		info.landed.added = append(info.landed.added, nodeAddr{src: folderAt, node: at})
	}
	cnt.AddedServers++
	return state.NodeLink{FolderID: folder.ID, Tag: node.Tag}, true
}

// mergeChainItem — цепочка по ТЕГУ (§9 п. 4).
//
// Занятый тег → приехавшая запись НЕ применяется: цепочка — ссылочная
// сущность, на её имя метят правила, и второго владельца у имени быть не
// может. Warning ставится ВСЕГДА, даже когда «своя победила», — молчание
// скрыло бы случайных тёзок.
//
// Достижимость hops здесь не проверяется: хоп — чаще всего узел подписки,
// которого до её обновления не существует; рубеж у обеих сторон один — сборка
// (chain_hop_missing).
func mergeChainItem(s *state.State, item decodedSource, existingChains map[string]bool, takenIDs map[string]bool, warns *[]Warning, cnt *mergeCounters, info *mergedInfo) {
	tag := item.Src.NodeTagOrLabel()
	if tag == "" {
		// Безымянная цепочка — запись, которой нечем адресоваться: на её имя
		// метят правила, а имени нет. Применить её означало бы завести в
		// состоянии сущность, на которую нельзя сослаться и которую нельзя
		// отличить от второй такой же.
		return
	}
	// Цепочка адресуется тегом, и тег у неё один на обе стороны: ссылка 0.x
	// по id записи (`detour_node_source_id`) ведёт к цепочке с этим тегом —
	// приехавшей или своей (§9 п. 4).
	if !item.FullSettings && item.Src.ID != "" {
		info.landed.legacyIDs[item.Src.ID] = state.NodeLink{Tag: tag}
	}
	if existingChains[tag] {
		*warns = append(*warns, Warning{Code: WarnBackupChainExists, Detail: tag})
		return
	}
	incoming := item.Src
	// id из файла держится, пока он свободен: при коллизии с уже живущим
	// источником — свежий ULID (§9 п. 8). Два источника с одним id дали бы
	// двух владельцев одной адресации.
	incoming.ID = freshIDIfTaken(incoming.ID, takenIDs)
	takenIDs[incoming.ID] = true
	s.Sources = append(s.Sources, incoming)
	info.linked = append(info.linked, linkedNode{at: nodeAddr{src: len(s.Sources) - 1, node: -1}})
	existingChains[tag] = true
	cnt.AddedChains++
}

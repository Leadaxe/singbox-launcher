package registry

// Типы схемы тела: поле, его условия и связи, коды, лимиты.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Field — поле схемы тела. Атрибуты — словарь contract/schema/registry_body.schema.json;
// неизвестные атрибуты молча игнорируются (реестр может уехать вперёд кода).
type Field struct {
	Type   string `json:"type"`
	Ref    string `json:"ref"`
	Inline bool   `json:"inline"`

	// Вложенность.
	Items  *Field            `json:"items"`
	Order  []string          `json:"order"`
	Fields map[string]*Field `json:"fields"`

	// Ограничения значения.
	Values []interface{} `json:"values"`
	Format string        `json:"format"`
	// Pattern — регулярное выражение, которому обязано соответствовать
	// строковое значение. Заводится там, где форма значения ЕСТЬ, но именем
	// формата не выражается: закрытого enum нет, а произвольную строку ядро
	// всё же разбирает по своей грамматике (vless.encryption).
	//
	// Проверяется ПОСЛЕ normalize, то есть по тому значению, которое реально
	// уедет в тело. Значение `on_invalid` при провале — общее с остальными
	// ограничениями.
	//
	// Диалект — общее подмножество Go RE2 и ECMAScript/Dart: без lookaround,
	// без обратных ссылок, без inline-флагов. Совпадение по ВСЕЙ строке
	// задаётся якорями в самом выражении (`^…$`), а не режимом проверки:
	// иначе одно и то же выражение значило бы у сторон разное.
	Pattern string `json:"pattern"`
	// ItemPattern — выражение, которому обязан соответствовать ЭЛЕМЕНТ списка.
	//
	// Формат элемента и формат поля — разные вещи, и `pattern` второго не
	// выражает: он судит значение ЦЕЛИКОМ, то есть провал одного элемента
	// снимает список со всеми остальными. Ядру же одного негодного элемента
	// достаточно, чтобы отвергнуть ВЕСЬ конфиг: `server_ports` с элементом
	// `198.51.100.24:443` даёт «bad port range», и пользователь остаётся без
	// VPN, а не без одного узла.
	//
	// Проверяется только форма МАССИВА: у скалярной записи listable-поля
	// элемент и есть всё значение, и судит его `pattern` — двух имён для
	// одного и того же не заводим. Диалект выражения и место якорей — те же,
	// что у `pattern`.
	ItemPattern string `json:"item_pattern"`
	// OnItemInvalid — что делать с элементом, не прошедшим `item_pattern`.
	// Имя то же, что у одноимённого оператора маппера (`extract` по элементам
	// списка): операция одна, словарей два.
	OnItemInvalid *OnItemInvalid `json:"on_item_invalid"`
	// OnItemFailure — что делать с ЭЛЕМЕНТОМ массива объектов, внутри
	// которого сработал отказ узла (`on_invalid: drop_node` или незаполненное
	// `required`), контракт 1.1.140. `drop_item` снимает элемент с кодом
	// `code` (параметры `index` — номер элемента с 1, `reason` — код отказа);
	// не осталось ни одного элемента — отказ узла прежний, первым отказом.
	OnItemFailure *OnItemFailure `json:"on_item_failure"`
	// ItemForbidden — ЗНАЧЕНИЯ элемента списка, которых ядро не примет, хотя
	// форма у них годная (контракт 1.1.63). У tailscale дефолтный маршрут
	// `0.0.0.0/0` / `::/0` в advertise_routes — это «быть выходом», и ядро
	// требует для него advertise_exit_node. `item_pattern` запрет конкретных
	// значений не выражает (общее подмножество RE2 и ECMAScript без
	// lookaround). Сверка — после normalize, элемент снимается со своим кодом.
	ItemForbidden *ItemForbidden `json:"item_forbidden"`
	// AbsentValues — литералы, которые означают «этого нет»: значение
	// признаётся эквивалентом отсутствия ключа, поле в тело не пишется, кода
	// нет. Проверяется ПОСЛЕ normalize и ДО остальных ограничений.
	//
	// Нужен там, где выключатель настройки записан СЛОВОМ внутри того же
	// поля, что и значение: у vless.encryption `none` — собственный литерал
	// ядра, выключающий постквантовый слой, и без этого атрибута правило
	// значения судило бы его как строку грамматики и хоронило узел за
	// выключенную настройку.
	//
	// Сравнение ТОЧНОЕ и только строковое — атрибут повторяет литерал ядра
	// буква в букву. Ядро сличает свой `none` с учётом регистра, поэтому
	// `None` сюда не попадает и уходит на общие правила: это не выключатель,
	// а негодное значение.
	AbsentValues []interface{} `json:"absent_values"`
	// AbsentWhen — условие, при котором ОБЪЕКТ считается НЕ ЗАДАННЫМ: если
	// перечисленные ключи объекта равны указанным значениям, объект снимается
	// ЦЕЛИКОМ и ТИХО. Это запись «настройки нет», а не ошибка.
	//
	// Нужен там, где выключатель секции лежит ВНУТРИ неё самой: `tls:
	// {enabled: false}` у ядра значит «TLS не задан» — конструктор возвращает
	// (nil, nil), — а не «TLS с выключенным флагом». Тем же атрибутом
	// описываются вложенные utls / reality / ech со своим `enabled: false`;
	// особого случая ни у одного из них нет. `AbsentValues` это не выражает:
	// он про значение САМОГО поля и только строковый.
	//
	// Порядок исполнения нормативен (PARSING_PRINCIPLES §6): объект снимается ДО правил
	// своих полей и ДО связей соседей (conflicts/requires/forbidden_for), для
	// которых он после этого «не задан».
	//
	// Сравнение — по печатной форме скаляра, как у `values` и `advisory`:
	// `false` и `"false"` совпадают, потому что тело приезжает и разбором
	// JSON, и от маппера, где булев флаг бывает строкой. Несколько ключей =
	// объект снимается, только когда совпали ВСЕ.
	AbsentWhen map[string]interface{} `json:"absent_when"`
	Min        *float64               `json:"min"`
	Max        *float64               `json:"max"`
	Len        *int                   `json:"len"`
	LenParity  string                 `json:"len_parity"`
	Normalize  string                 `json:"normalize"`
	// NormalizeCode — код, который ставится, когда normalize РЕАЛЬНО изменил
	// значение (не просто обрезал пробелы или регистр). Нужен чистке, которая
	// теряет данные: hex_only выбрасывает не-hex руны, и `0x1a2` становится
	// `01a2` — другим short_id. Сказать об этом обязаны все входы, а не
	// только URI-путь (DRIFT §2(b), «код ставить на всех путях»).
	NormalizeCode string `json:"normalize_code"`

	// Поведение.
	Required bool `json:"required"`
	// RequiredUnless — когда обязательность отсутствующего поля снимается
	// (контракт 1.1.110). Без него required безусловен.
	RequiredUnless *RequiredUnless `json:"required_unless"`
	Secret         bool            `json:"secret"`
	Tristate       bool            `json:"tristate"`
	AllOrNothing   bool            `json:"all_or_nothing"`
	// BoolAs — ядро принимает этот объект и коротко, одним true/false; здесь
	// имя члена, который такое значение задаёт (контракт 1.1.303).
	BoolAs     string      `json:"bool_as"`
	Managed    bool        `json:"managed"`
	Deprecated bool        `json:"deprecated"`
	Skip       string      `json:"skip"`
	Default    interface{} `json:"default"`
	OnInvalid  *OnInvalid  `json:"on_invalid"`
	Advisory   []Advisory  `json:"advisory"`
	DropAlways bool        `json:"drop_always"`
	Aliases    interface{} `json:"aliases"`

	// Role — роль поля в узле (контракт 1.1.59): по ней общий код находит
	// поле, не зная имени схемы. Только у поля верхнего уровня тела
	// протокола, каждая роль — не больше одного поля на схему (линтер
	// реестра). Словарь — RoleCredential, RolePrivateKey, RoleVariant.
	Role string `json:"role"`
	// Form — правила ФОРМЫ поля (контракт 1.1.122): блок, видимость,
	// обязательность и диапазон формы. Санитайзер, эмиттер и гейт атрибут не
	// читают — только формы (см. FormState).
	Form *FieldForm `json:"form"`
	// DefaultWhen — дефолт, который реестр велит МАТЕРИАЛИЗОВАТЬ явно
	// (SPEC §3.2). Обычные `default` в тело не пишутся: дефолты ядра не
	// материализуются. Исключение — поля, без которых ядро не собирает
	// outbound вовсе: у hysteria v1 отсутствующий up_mbps даёт «missing
	// upload speed» ФАТАЛОМ НА ВЕСЬ config.json, и ссылки сплошь и рядом
	// скорость не несут.
	DefaultWhen *DefaultWhen `json:"default_when"`
	// MaxWhen — УСЛОВНЫЙ потолок значения: обычные `min`/`max` действуют на
	// поле всегда, а этот — только когда выполнено `when`.
	//
	// Нужен ровно там, где порог диктует не поле, а РОД узла: у AmneziaWG
	// накладные расходы на пакет (junk/padding) при большом mtu дают «sendmsg:
	// message too long» — рукопожатие проходит, а данные не идут. У plain
	// WireGuard того же поля порога нет, и обычный `max` тут не годится.
	MaxWhen *MaxWhen `json:"max_when"`
	// MinWhen — УСЛОВНЫЙ минимум значения, зеркало MaxWhen без исключения по
	// входу: у AWG 3.x паддинг s1..s4 обязан быть не ниже 12 ТОЛЬКО когда
	// задан header_protection_key (nonce шифра заголовка берётся из первых 12
	// байт паддинга). Обычным `min` это не записать — он снял бы паддинг у
	// каждого обычного AmneziaWG-узла, где порога нет вовсе.
	//
	// Исключения по входу тут нет и быть не может: ядро отвергает такую пару
	// на загрузке ВСЕГО конфига, а не одного узла, и «сохранить как написал
	// человек» означало бы оставить пользователя без VPN (в отличие от
	// потолка MTU, где узел собирается и работает хуже).
	MinWhen *MinWhen `json:"min_when"`
	// IDSpace — ёмкость пространства идентификаторов (контракт 1.1.248):
	// поле — диапазон длины, сосед IDSpace.Alphabet — алфавит. Ядро xhttp
	// отвергает ВЕСЬ конфиг, если len(alphabet)^min_length < Min, алфавит не
	// ASCII или длина не разбирается; узел уходит в dropped.
	IDSpace *IDSpace `json:"id_space"`
	// CoerceWhen — УСЛОВНАЯ замена годного значения (контракт 1.1.61):
	// значение из `values` при выполненном `when` заменяется на `value` с
	// кодом. Условие судится по ГОТОВОМУ телу, после обхода: сосед, снятый
	// своим правилом (REALITY с негодным ключом), условия не выполняет.
	CoerceWhen *CoerceWhen `json:"coerce_when"`
	// OnHopRequired — у ключа каталога `strip` цепочки (контракт 1.1.61):
	// что делать, когда ключ снял бы с тела хопа на позиции ≥ 1 путь, который
	// тело само требует (связь `requires` с `set` вернула бы его обратно).
	OnHopRequired *OnHopRequired `json:"on_hop_required"`
	// СНЯТО (контракт 1.1.4): ForbiddenWhen. Атрибут `forbidden_when` был
	// объявлен в SPEC 131 §3.2 и реализован в трёх местах (здесь, в
	// санитайзере, в генераторе доков), но НИ ОДНО поле реестра его так и не
	// понесло, и в `schema/registry_body.schema.json` он не попал вовсе —
	// значит валидатор отверг бы файл, который его использует. Единственный
	// случай, ради которого он задумывался (vless.flow при заданном
	// transport), выражен обычным `conflicts`. Мёртвый атрибут в структуре
	// читается как «так тоже можно» и зовёт написать правило, которое схема
	// не примет.

	// Связи со схемой и другими полями.
	AllowedFor   []string `json:"allowed_for"`
	ForbiddenFor []string `json:"forbidden_for"`
	Code         string   `json:"code"`
	// ForbiddenCodes — код запрета ДЛЯ КОНКРЕТНОЙ СХЕМЫ, когда общий `code`
	// поля не годится по исходу. Один запрет, но два разных смысла: у naive
	// снятое TLS-поле — деградация настройки, о которой стоит знать
	// (severity warning), а на QUIC uTLS/REALITY не применились бы в принципе
	// — узел не пострадал, и код там info. Ключ — имя схемы из forbidden_for;
	// схема без записи берёт общий `code`.
	ForbiddenCodes map[string]string `json:"forbidden_codes"`
	// CoreRejects — признак отказа ядра у правил поля без своего объекта
	// (тип, values, format, pattern, required, forbidden_for с кодом Code),
	// контракт 1.1.87: нарушение роняет старт всего конфига, правило жёсткое
	// и применяется и к авторскому телу. Правила со своим объектом
	// (on_invalid, conflicts…) несут признак сами.
	CoreRejects bool       `json:"core_rejects"`
	Conflicts   []Relation `json:"conflicts"`
	Requires    []Relation `json:"requires"`

	// OwnOnly — поле действует только у своего сервера; с узла подписки ключ
	// снимается с кодом (контракт 1.1.296). Только у полей корня тела.
	OwnOnly *OwnOnly `json:"own_only"`

	// Гейты сборки.
	MinCore string `json:"min_core"`
	// ValueMinCore — у отдельного ЗНАЧЕНИЯ порог выше, чем у поля (контракт
	// 1.1.304): ядру младше него такое значение не пишется, узел остаётся.
	ValueMinCore []ValueMinCore `json:"value_min_core"`
	Platform     string         `json:"platform"`
	LxOnly       bool           `json:"lx_only"`
	BuildTag     string         `json:"build_tag"`
	// OnCoreUnsupported — что делать, когда заданное поле не по силам
	// текущему ядру (его `build_tag`/`min_core` не выполнены), контракт
	// 1.1.60. Без атрибута поле снимается полевым гейтом (min_core/platform),
	// узел остаётся. С `drop_node` снимается УЗЕЛ с кодом: поле, без которого
	// узел с сервером не договорится, а ядро конфиг с ним не примет.
	OnCoreUnsupported *OnCoreUnsupported `json:"on_core_unsupported"`
	// RangeForm — свои требования ФОРМЫ-ДИАПАЗОНА значения типа awg_range
	// («N-M»), когда они отличаются от числовой формы (контракт 1.1.60).
	RangeForm *RangeForm `json:"range_form"`
	// LineTags — значение есть строка из тегов `<имя аргумент>` (контракт
	// 1.1.271): какие теги какому ядру знакомы. Строку, которую ядро не
	// прочтёт, сборка не пишет; запись узла не меняется.
	LineTags *LineTags `json:"line_tags"`
	// Level — уровень расширения протокола, о котором говорит наличие поля
	// (подпись узла); словарь и порядок — `levels` тела схемы. LevelMark —
	// суффикс подписи, который поле добавляет к итоговому уровню.
	Level     string `json:"level"`
	LevelMark string `json:"level_mark"`
	// OnInput — поле пишет сборка (Managed), а оно пришло в теле со входа
	// (контракт 1.1.261). Без атрибута такой ключ снимается молча; с
	// `drop_node` снимается УЗЕЛ с кодом: без этого ключа узел работал бы не
	// так, как записано, а цель ключа — тег чужого списка.
	OnInput *OnInput `json:"on_input"`

	// Тексты.
	DescEn string `json:"desc_en"`
	DescRu string `json:"desc_ru"`
	Impl   string `json:"impl"`

	// Variants заполняется при разрешении ref на вариантную секцию
	// (transports): выбор варианта — по значению дискриминатора в карте.
	Variants      map[string]*Field `json:"-"`
	Discriminator string            `json:"-"`
	// VariantValues — имена вариантов в порядке `values` секции (карта
	// Variants порядка не держит, а форма рисует выбор по нему).
	VariantValues []string `json:"-"`
	// DiscriminatorField — поле-дискриминатор для формы (контракт 1.1.123):
	// enum из "" (вариант не задан, объект не пишется) и VariantValues без
	// `form.exclude_variants` ref-поля. Строится только у ref-поля с `form`.
	DiscriminatorField *Field `json:"-"`

	// Wildcard — это запись "*" в fields объекта (контракт 1.1.122), а не
	// поле: неописанные ключи ЭТОГО объекта проходят насквозь. Ставится при
	// загрузке по имени ключа; все обходы полей такую запись пропускают.
	Wildcard bool `json:"-"`
}

// LineTags — словарь тегов строки и коды о строке, которую сборка не пишет:
// InvalidCode — на узле, когда её не примет ни одно ядро, RemovedCode — в отчёте
// сборки под ядро, которое её не примет.
type LineTags struct {
	Tags      map[string]LineTag `json:"tags"`
	MaxLength int                `json:"max_length"`
	// OldCores — у ядер младше Below предел длины ниже: ОС → предел.
	OldCores struct {
		Below     string         `json:"below"`
		MaxLength map[string]int `json:"max_length"`
	} `json:"old_cores"`
	InvalidCode string `json:"invalid_code"`
	RemovedCode string `json:"removed_code"`
}

// LineTag — аргумент тега: "hex" (байты, `0x` по желанию), "length" (число от 0 до
// предела), "none" (не бывает), пусто — ядро его не читает. Since — линия ядра
// («1.15») → первая версия, которая тег знает; пусто — знает любая.
type LineTag struct {
	Arg   string            `json:"arg"`
	Since map[string]string `json:"since"`
}

// WildcardKey — имя записи wildcard в fields и её слот в order.
const WildcardKey = "*"

// HasWildcard — стоит ли в fields объекта запись "*": неописанные ключи
// этого объекта проходят как есть (не наследуется вложенными объектами).
func HasWildcard(fields map[string]*Field) bool {
	f := fields[WildcardKey]
	return f != nil && f.Wildcard
}

// FieldForm — атрибут `form` поля (контракт 1.1.122, REGISTRY_DESIGN §3).
type FieldForm struct {
	// Block — id блока из body.form.blocks; пусто у поля, которое рисует
	// группа выбора (choices).
	Block string `json:"block"`
	// VisibleWhen — условие видимости (грамматика condition без
	// source_kind), считается по текущему состоянию формы.
	VisibleWhen *Condition `json:"visible_when"`
	// Required — форма не сохраняет, пока видимое поле пусто.
	Required bool `json:"required"`
	// RequiredUnless — когда обязательность формы снимается.
	RequiredUnless *RequiredUnless `json:"required_unless"`
	// Min/Max — диапазон формы; пустое поле ключ не пишет.
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
	// ExcludeVariants — у ref-поля на вариантную секцию (transport,
	// контракт 1.1.123): варианты, которых форма схемы не предлагает.
	ExcludeVariants []string `json:"exclude_variants"`
	// ExcludeFields — у ref-поля на общую секцию (контракт 1.1.123): пути
	// внутри секции (от её корня), которые форма схемы не рисует, хотя
	// схеме они разрешены (у http нет REALITY и uTLS в форме).
	ExcludeFields []string `json:"exclude_fields"`
	// Implies — путь от корня тела → значение (контракт 1.1.123): форма,
	// записав поле непустым, пишет и эти пути; очистив поле — снимает их
	// (uTLS: ядро не читает fingerprint без utls.enabled). ApplyFormImplies.
	Implies map[string]interface{} `json:"implies"`
	// Multiline — список строк правится многострочным полем: строка поля —
	// элемент списка (контракт 1.1.251).
	Multiline bool `json:"multiline"`
	// Rows — массив объектов правится многострочным полем: строка — элемент,
	// слова строки — его поля (контракт 1.1.251).
	Rows *FormRows `json:"rows"`
}

// FormRows — раскладка массива объектов в строки формы. Первый элемент
// массива форма показывает полями корня `head`, строки — остальные. Строк
// нет — пишутся поля корня, есть — массив целиком, поля корня снимаются.
type FormRows struct {
	Head []string `json:"head"`
	Sep  string   `json:"sep"`
}

// FormSection — секция `form` тела протокола: блоки, группы выбора и
// значения, которые форма пишет всегда.
type FormSection struct {
	Blocks  []string     `json:"blocks"`
	Choices []FormChoice `json:"choices"`
	// Fixed — путь → значение (контракт 1.1.123): форма всегда пишет его в
	// тело и поле не рисует (tls.enabled у протоколов, где TLS обязателен).
	Fixed map[string]interface{} `json:"fixed"`
}

// FormChoice — группа взаимоисключающих вариантов формы.
type FormChoice struct {
	ID      string       `json:"id"`
	Block   string       `json:"block"`
	Options []FormOption `json:"options"`
}

// FormOption — вариант группы выбора: пути, которые он занимает, и
// значения, которые пишет при выборе.
type FormOption struct {
	ID    string                 `json:"id"`
	Paths []string               `json:"paths"`
	Set   map[string]interface{} `json:"set"`
}

// OnCoreUnsupported — действие, когда протокол, поле или форма значения не
// по силам текущему ядру (контракт 1.1.60). `drop_node`: узел
// снимается на сборке с кодом Code, конфиг собирается без него; исполняет
// nodeflow.NodeCoreRefusal по возможностям ядра (теги сборки + версия). `drop` —
// см. CoreUnsupportedDrop.
type OnCoreUnsupported struct {
	Action string `json:"action"`
	Code   string `json:"code"`
	// UnknownVersion — неизвестная версия ядра требованию min_core тоже не
	// отвечает (контракт 1.1.278, у тела протокола).
	UnknownVersion bool `json:"unknown_version"`
	// With — только у `drop`: о снятом поле говорится, когда рядом задано это.
	With string `json:"with"`
}

// OnInput — что делать с managed-полем, пришедшим в теле узла (контракт
// 1.1.261). Единственное действие — `drop_node`. Параметры кода: `target` —
// значение поля.
type OnInput struct {
	Action string `json:"action"`
	Code   string `json:"code"`
	// CoreRejects — правило жёсткое, действует и на авторском теле.
	CoreRejects bool `json:"core_rejects"`
}

// CoreUnsupportedDropNode — действие «снять узел» у OnCoreUnsupported,
// OnInput и Relation.Action.
const CoreUnsupportedDropNode = "drop_node"

// CoreUnsupportedDrop — «снять поле и сказать об этом», узел остаётся (контракт
// 1.1.308, только у поля).
const CoreUnsupportedDrop = "drop"

// RangeForm — требования формы-диапазона («N-M») значения awg_range, у
// которой своя граница ядра и свой уровень (контракт 1.1.60). Числовая форма
// того же поля живёт по атрибутам самого поля.
type RangeForm struct {
	MinCore           string             `json:"min_core"`
	BuildTag          string             `json:"build_tag"`
	Level             string             `json:"level"`
	OnCoreUnsupported *OnCoreUnsupported `json:"on_core_unsupported"`
}

// IsRangeValue — значение awg_range записано формой-диапазоном «N-M»
// (строкой с дефисом); число и голое число строкой — числовая форма.
func IsRangeValue(v interface{}) bool {
	s, ok := v.(string)
	return ok && strings.Contains(strings.TrimSpace(s), "-")
}

// OnInvalid — что делать со значением, не прошедшим ограничение поля.
//
// Action `unwrap` (контракт 1.1.57) — значение приехало ОБЁРТКОЙ соседнего
// диалекта: объектом там, где поле ждёт скаляр (у hysteria v1 obfs —
// строка-секрет, а у hysteria2 тот же ключ — объект {type, password}). Если
// значение — объект и его член `key` приводится к типу поля и проходит его
// ограничения, поле получает этот член и код `code`. Иначе поле снимается:
// объект без годного члена — с кодом `else_code` (параметры кода берутся из
// скалярных членов объекта, так `{type}` доезжает до текста), не объект — с
// `type_invalid`, как у поля без on_invalid.
type OnInvalid struct {
	Action      string      `json:"action"`
	Value       interface{} `json:"value"`
	Code        string      `json:"code"`
	Key         string      `json:"key"`
	ElseCode    string      `json:"else_code"`
	CoreRejects bool        `json:"core_rejects"`
	// Reason* — причина для параметра `reason` кода (контракт 1.1.272).
	ReasonEn string `json:"reason_en"`
	ReasonRu string `json:"reason_ru"`
}

// OnItemInvalid — что делать с ЭЛЕМЕНТОМ списка, не прошедшим `item_pattern`.
//
// Исход один — элемент выбрасывается, остальные остаются: списки существуют
// затем, чтобы годная часть доехала до ядра, а снять поле целиком умеет уже
// `pattern`. Поэтому `action` необязателен, а перечень значений закрыт одним
// `drop_item`: второе значение здесь означало бы «уронить то, что и так
// умеет уронить сосед».
type OnItemInvalid struct {
	Action string `json:"action"`
	Code   string `json:"code"`
}

// OnItemFailure — снятие элемента массива объектов, в котором случился отказ
// узла (Field.OnItemFailure). `core_rejects` — как у on_invalid: снятие
// жёсткое и для авторского тела.
type OnItemFailure struct {
	Action      string `json:"action"`
	Code        string `json:"code"`
	CoreRejects bool   `json:"core_rejects"`
}

// ItemForbidden — запрещённые значения элемента списка (Field.ItemForbidden).
type ItemForbidden struct {
	Values []interface{} `json:"values"`
	Code   string        `json:"code"`
}

// Advisory — значения, которые ядро принимает, но узел получает код.
//
// `except` — значения-исключения; `when` — условие по соседнему полю. Пара
// нужна правилам вида «отпечаток вне гибридного набора, НО только когда у
// узла есть reality» (reality_fp_not_chrome, D-119): перечислять в `values`
// весь остальной словарь значило бы дублировать enum, а без условия код
// вешался бы на каждый plain-TLS узел.
type Advisory struct {
	Values []interface{} `json:"values"`
	Except []interface{} `json:"except"`
	When   *Relation     `json:"when"`
	Code   string        `json:"code"`
}

// DefaultWhen — правило явной подстановки дефолта.
//
// `absent: true` — подставить, когда поля нет вовсе (единственная форма,
// которая сегодня нужна). `value` — что подставить; `code` — код, которым об
// этом сообщить, если сообщать стоит; `when` — условие, при котором правило
// вообще применяется (у wireguard.mtu дефолт 1360 — только для AmneziaWG,
// plain WG обходится дефолтом ядра и поля не получает вовсе).
type DefaultWhen struct {
	Absent      bool        `json:"absent"`
	Value       interface{} `json:"value"`
	Code        string      `json:"code"`
	When        *Condition  `json:"when"`
	CoreRejects bool        `json:"core_rejects"`
	// Omit — ядру не младше MinCore дефолт не пишется (nodeflow.OmitDefaults,
	// контракт 1.1.268); запись узла хранит его по-прежнему.
	Omit *OmitDefault `json:"omit"`
}

// OmitDefault — порог, с которого ядро само берёт дефолт поля.
type OmitDefault struct {
	MinCore string `json:"min_core"`
}

// MaxWhen — условный потолок значения (см. Field.MaxWhen).
//
// `except_sources` — входы, на которых потолок НЕ применяется: значение
// остаётся как пришло, а узел получает информационный код `note_code`.
// Основание не техническое, а по владению: тело в форме ядра (sing-box JSON)
// человек или подписка написали САМИ и сознательно, и переписывать его молча
// лаунчер не вправе — он предупреждает. Значение из ссылки/.conf сочинял
// генератор провайдера, там правило работает заменой (решение владельца
// 18.09.2026, DRIFT §7.23).
type MaxWhen struct {
	Max  float64    `json:"max"`
	Code string     `json:"code"`
	When *Condition `json:"when"`
	// Keep — значение выше потолка остаётся на любом входе, узел получает
	// только Code (контракт 1.1.227).
	Keep bool `json:"keep"`
	// ExceptSources — имена входов из `sources` схемы (uri|singbox|xray|
	// wgconf|amnezia).
	ExceptSources []string `json:"except_sources"`
	NoteCode      string   `json:"note_code"`
	CoreRejects   bool     `json:"core_rejects"`
}

// MinWhen — условный минимум значения (см. Field.MinWhen).
//
// `action` — что делать со значением ниже порога: "drop" снимает поле,
// "drop_node" хоронит узел. Второе нужно там, где ядро отвергает такую пару
// на загрузке всего конфига: снять поле значило бы отдать ядру узел, который
// оно всё равно не примет, — и уронить чужие узлы вместе с ним.
//
// Порог действует и на ОТСУТСТВУЮЩЕЕ поле, когда стоит `absent_is_zero`:
// ядро читает незаданный s2 как 0, то есть «паддинга нет», и пара
// «ключ заголовка + нет паддинга» так же фатальна, как «ключ + паддинг 5».
type MinWhen struct {
	Min          float64    `json:"min"`
	Code         string     `json:"code"`
	Action       string     `json:"action"`
	AbsentIsZero bool       `json:"absent_is_zero"`
	When         *Condition `json:"when"`
	CoreRejects  bool       `json:"core_rejects"`
}

// IDSpace — ёмкость пространства идентификаторов (см. Field.IDSpace).
//
// Named разворачивает имя алфавита в его символы (регистр значим, как в
// ядре); строка не из Named — литеральный алфавит. Action — только
// "drop_node": ядро отвергает пару на загрузке всего конфига.
//
// RaisedCode (контракт 1.1.305) — ядро считает по нижней границе длины, а Xray
// складывает все длины диапазона: «4-8» у Base62 он принимает. Если внутри
// диапазона есть длина, которой ядру хватает, нижняя граница поднимается до неё с
// этим кодом, узел остаётся; нет — Action.
type IDSpace struct {
	Alphabet    string            `json:"alphabet"`
	Named       map[string]string `json:"named"`
	Min         float64           `json:"min"`
	Code        string            `json:"code"`
	Action      string            `json:"action"`
	RaisedCode  string            `json:"raised_code"`
	CoreRejects bool              `json:"core_rejects"`
}

// CoerceWhen — условная замена значения (см. Field.CoerceWhen).
//
// Отличие от `on_invalid: coerce`: значение ГОДНОЕ (ядро его принимает), но
// при условии `when` ведёт себя не так, как обещает: `random` под REALITY
// выбирает при старте ядра один из пяти отпечатков, и два из них без
// гибридного шара. Отличие от `advisory`: значение меняется.
type CoerceWhen struct {
	Values      []interface{} `json:"values"`
	Value       interface{}   `json:"value"`
	Code        string        `json:"code"`
	When        *Condition    `json:"when"`
	CoreRejects bool          `json:"core_rejects"`
}

// OnHopRequired — действие у ключа каталога `strip` цепочки, когда тело хопа
// этот путь требует (контракт 1.1.61). Единственное действие — `unstrip`:
// ключ снимается с патча цепочки (ядро применяет каталог ко всем позициям
// разом, выборочно «не снимать у одной» оно не умеет), цепочка собирается,
// о снятом ключе сообщает Code.
type OnHopRequired struct {
	Action string `json:"action"`
	Code   string `json:"code"`
}

// HopRequiredUnstrip — действие OnHopRequired: не снимать ключ.
const HopRequiredUnstrip = "unstrip"

// Condition — условие применимости правила значения.
//
// `any_set` — «задано ЛЮБОЕ из перечисленных полей». Одного `Relation.Path`
// здесь мало: «узел AmneziaWG» — это не одно поле, а набор из двадцати с
// лишним, любого из которых достаточно. Пути — от корня тела, как и везде в
// реестре.
//
// `source_kind` — РОД узла, объявленный ВХОДОМ (маппер называет его
// атрибутом `kind_when` по написанию схемы и форме; в тело род не пишется).
// Нужен там, где `any_set` по телу бессилен ПО ПОСТРОЕНИЮ: вход попросил
// AmneziaWG, но ни одно awg-поле не уцелело (негодные значения сняло правило
// поля), и тело стало неотличимо от обычного WireGuard — а потолок MTU есть
// свойство ЗАПРОШЕННОГО протокола, без которого туннель поднимается и не
// несёт данных.
//
// Перечислены оба ключа — условие верно, когда верен ЛЮБОЙ (ИЛИ, не И):
// у входа `singbox` рода от входа нет вовсе, и судить там можно только по
// телу, поэтому `any_set` из правила не уходит никогда.
//
// Остальные ключи — ПУТИ тела с предикатом по ЗНАЧЕНИЮ (контракт 1.1.56):
// скаляр (равенство по печатной форме) либо оператор `{"in": […]}` /
// `{"not_in": […]}` — та же грамматика, что у `when` маппера (PRIMITIVES
// §0.13: второго имени для одной операции не заводится). Предикаты путей
// связаны И между собой и И с ветками any_set/source_kind: правило «дописать
// mode=packet-up» действует только при `uplink_data_placement ∈ {header,
// cookie}` — ядро отвергает вне packet-up только эти два размещения, а
// `body`/`auto` законны в любом режиме. Значение читается из чистой карты
// (в том числе объекта, обход которого ещё идёт), иначе из исходной;
// пустая строка и снятое поле — «не задано»: `in` ложен, `not_in` истинен.
type Condition struct {
	AnySet     []string `json:"any_set"`
	SourceKind []string `json:"source_kind"`
	// Values — предикаты по значению путей тела (см. выше). Ключи — пути от
	// корня, значения — скаляр либо объект-оператор.
	Values map[string]interface{} `json:"-"`
}

// UnmarshalJSON читает известные ключи в поля, остальные — как предикаты
// путей (Values). Отдельного имени для словаря предикатов не заводится: путь
// тела с точкой ни с `any_set`, ни с `source_kind` не столкнётся.
func (c *Condition) UnmarshalJSON(data []byte) error {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*c = Condition{}
	for key, val := range raw {
		switch key {
		case "any_set":
			if err := json.Unmarshal(val, &c.AnySet); err != nil {
				return fmt.Errorf("condition.any_set: %w", err)
			}
		case "source_kind":
			if err := json.Unmarshal(val, &c.SourceKind); err != nil {
				return fmt.Errorf("condition.source_kind: %w", err)
			}
		default:
			var v interface{}
			if err := json.Unmarshal(val, &v); err != nil {
				return fmt.Errorf("condition.%s: %w", key, err)
			}
			if c.Values == nil {
				c.Values = map[string]interface{}{}
			}
			c.Values[key] = v
		}
	}
	return nil
}

// ValueMinCore — см. Field.ValueMinCore.
type ValueMinCore struct {
	Value   interface{} `json:"value"`
	MinCore string      `json:"min_core"`
}

// OwnOnly — см. Field.OwnOnly.
type OwnOnly struct {
	Code string `json:"code"`
}

// RequiredUnless — условия, снимающие обязательность отсутствующего поля
// (контракт 1.1.110).
//
// Обязательность снимается, если задан любой путь из Set (от корня тела) или
// в том же объекте НЕ задан любой сосед из Absent (имя поля без префикса —
// сосед по элементу массива, путь с индексом связям недоступен). Code — код,
// которым сказать о снятии (без него снятие молчит).
//
// Пир WireGuard: адрес не нужен при listen_port (к узлу подключаются), а
// порт — без адреса (некуда подключаться).
type RequiredUnless struct {
	Set    []string `json:"set"`
	Absent []string `json:"absent"`
	Code   string   `json:"code"`
}

// Relation — связь поля с другим полем (conflicts / requires / advisory.when).
type Relation struct {
	With    string `json:"with"`
	Path    string `json:"path"`
	Present *bool  `json:"present"`
	// Equals — связь не по наличию соседа, а по его ЗНАЧЕНИЮ: поле осмыслено
	// только при таком-то варианте дискриминатора (obfs.min_packet_size есть
	// только у gecko). Без него такие пары описывались бы «наличием», а
	// дискриминатор присутствует всегда.
	Equals interface{} `json:"equals"`
	// UnlessSet — связь НЕ действует, если задан любой из этих путей (от
	// корня тела). Нужна там, где несовместимость снимает третье поле: Vision
	// поверх транспорта бессмыслен, но при слое VLESS Encryption он работает
	// поверх шифрования и транспорт ему не важен.
	UnlessSet []string `json:"unless_set"`
	// When — условие действия связи (контракт 1.1.56): та же Condition, что
	// у правил значения. Нужно там, где связь зависит от СОБСТВЕННОГО
	// значения поля: `uplink_data_placement` требует mode=packet-up только
	// при header/cookie, а body/auto ядро принимает в любом режиме.
	When *Condition `json:"when"`
	// Set — только у `requires` (контракт 1.1.61): требуемого пути нет —
	// поле НЕ снимается, а путь материализуется этим значением с кодом Code.
	// Исполняется по готовому телу: если поле само не пережило обход, дописывать
	// нечего. Путь, запрещённый схеме, не материализуется — связь работает
	// обычным снятием.
	Set  interface{} `json:"set"`
	Code string      `json:"code"`
	// CoreRejects — признак отказа ядра (контракт 1.1.87): связь жёсткая.
	CoreRejects bool `json:"core_rejects"`
	// Action — "drop_node" (контракт 1.1.261), только у `conflicts` поля,
	// которое пишет сборка (Managed): пара снимает УЗЕЛ с кодом Code. Судит
	// сборка по телу с проставленными ссылками (Registry.ManagedConflict).
	// Reason* — причина для параметра `reason` этого кода.
	Action   string `json:"action"`
	ReasonEn string `json:"reason_en"`
	ReasonRu string `json:"reason_ru"`
	// MaxCore — с этой версии ядра связи нет (контракт 1.1.272), только рядом с
	// Action; при неизвестной версии она действует.
	MaxCore string `json:"max_core"`
}

// section — секция body/common одного файла реестра, как она лежит на диске.
type section struct {
	Core   string            `json:"core"`
	Order  []string          `json:"order"`
	Fields map[string]*Field `json:"fields"`
	// Требования протокола к ядру (у тела протокола): тег сборки и версия.
	// Исполняются, только когда объявлено OnCoreUnsupported (контракт
	// 1.1.60): у прочих схем атрибуты описательные.
	MinCore           string             `json:"min_core"`
	BuildTag          string             `json:"build_tag"`
	OnCoreUnsupported *OnCoreUnsupported `json:"on_core_unsupported"`
	// OffInSubscription — новый узел подписки приходит выключенным (1.1.298).
	OffInSubscription bool `json:"off_in_subscription"`
	// Levels — словарь уровней расширения протокола по возрастанию (подпись
	// узла, контракт 1.1.60): поля и формы диапазона ссылаются на него
	// атрибутом `level`.
	Levels []string `json:"levels"`
	// Form — раскладка формы тела протокола (контракт 1.1.122).
	Form *FormSection `json:"form"`
	// ExitCapableWhen — условие, при котором узел схемы годится ВЫХОДОМ В
	// ИНТЕРНЕТ, то есть кандидатом в состав Направления (контракт 1.1.63).
	// Без атрибута — годится всегда.
	ExitCapableWhen *Condition `json:"exit_capable_when"`
	// Successor — новая форма того же узла для ядра не младше порога
	// (контракт 1.1.253).
	Successor *Successor `json:"successor"`
	// KeyBlocks — ключи, которые ядро не младше порога читает одним объектом
	// (контракт 1.1.308).
	KeyBlocks []KeyBlock `json:"key_blocks"`
	// AbsentWhen — условие «этой секции нет» для суб-схемы, которую схемы
	// подключают через `ref` (tls). Живёт у СЕКЦИИ, а не у ссылающегося поля:
	// «tls:{enabled:false} = TLS не задан» — правило самой секции, и повторять
	// его в каждом из полутора десятков протоколов значило бы завести ровно ту
	// копию, от которой кампания уходит. При разрешении ref условие переезжает
	// в поле-объект (refAsObject).
	AbsentWhen    map[string]interface{} `json:"absent_when"`
	Skipped       map[string]string      `json:"skipped"`
	Relations     []Relation2            `json:"relations"`
	Discriminator string                 `json:"discriminator"`
	Values        []string               `json:"values"`
	Variants      map[string]*struct {
		Order  []string          `json:"order"`
		Fields map[string]*Field `json:"fields"`
	} `json:"variants"`
}

// Relation2 — именованная связь МЕЖДУ НЕСКОЛЬКИМИ полями тела, которую
// атрибутами одного поля не записать.
//
// `conflicts`/`requires` живут у поля и говорят про пару «я и сосед». Есть
// связи другого рода: у AmneziaWG диапазоны magic-заголовков h1..h4 обязаны
// НЕ пересекаться попарно — это свойство всего набора, и повесить его на h1
// значило бы соврать (виноват может быть любой из четырёх, а снятие h1 пару
// не развело бы).
//
// Виды: `ranges_disjoint` (набор судится по ОДНОМУ свойству — попарной
// непересекаемости) и `cooccurrence` (разнородное условие `when` над разными
// полями: булев флаг и ширина диапазона в одной связи). Новый вид заводится
// вместе с его исполнением в санитайзере: неизвестный вид пропускается молча
// (реестр вправе уехать вперёд кода), и правило-опечатка не должна ронять
// узлы.
type Relation2 struct {
	Kind   string   `json:"kind"`
	Paths  []string `json:"paths"`
	Action string   `json:"action"`
	Code   string   `json:"code"`
	// When — условие срабатывания связи (обязательно у `cooccurrence`, где
	// само по себе сочетание полей ещё не повод для кода). Ключи — пути из
	// Paths, значения — скаляр либо служебный оператор с `$` в имени
	// (`$range_width`); служебное имя с путём тела не сталкивается.
	When map[string]interface{} `json:"when"`
	// Defaults — значение поля, когда ключа в теле нет: у h1..h4 незаданный
	// заголовок равен своему типу сообщения WireGuard (h1=1 … h4=4), и
	// «поля нет» здесь не значит «участника нет».
	Defaults []float64 `json:"defaults"`
	DescEn   string    `json:"desc_en"`
	DescRu   string    `json:"desc_ru"`
	Impl     string    `json:"impl"`
	// CoreRejects — признак отказа ядра (контракт 1.1.87): связь жёсткая.
	CoreRejects bool `json:"core_rejects"`
}

// file — файл реестра: секции body/common разбираются структурами, всё
// остальное остаётся сырым (оттуда берётся таблица maps_to).
type file struct {
	Body   *section
	Common *section
	Raw    map[string]json.RawMessage
}

func (f *file) UnmarshalJSON(data []byte) error {
	f.Raw = map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &f.Raw); err != nil {
		return err
	}
	if b, ok := f.Raw["body"]; ok {
		f.Body = &section{}
		if err := json.Unmarshal(b, f.Body); err != nil {
			return err
		}
	}
	if c, ok := f.Raw["common"]; ok {
		f.Common = &section{}
		if err := json.Unmarshal(c, f.Common); err != nil {
			return err
		}
	}
	return nil
}

// BodySchema — разрешённая схема тела одной схемы протокола.
type BodySchema struct {
	Scheme string
	Core   string
	Order  []string
	Fields map[string]*Field
	// Relations — связи между несколькими полями тела (см. Relation2).
	Relations []Relation2
	// Требования протокола к ядру и действие, когда они не выполнены
	// (контракт 1.1.60), — см. section.
	MinCore           string
	BuildTag          string
	OnCoreUnsupported *OnCoreUnsupported
	// OffInSubscription — см. section.
	OffInSubscription bool
	// Levels — словарь уровней расширения по возрастанию (см. section).
	Levels []string
	// Form — раскладка формы (см. section); nil — формы по реестру нет.
	Form *FormSection
	// Wildcard — в корне тела стоит "*": неописанные ключи корня проходят
	// насквозь (контракт 1.1.122).
	Wildcard bool
	// ExitCapableWhen — условие «узел годится выходом» (см. section).
	ExitCapableWhen *Condition
	// Successor — новая форма узла (см. section); nil — её нет.
	Successor *Successor
	// KeyBlocks — см. section.
	KeyBlocks []KeyBlock
}

// KeyBlock — объект Name с ключами Fields (ключ блока → плоский ключ тела) у ядра
// не младше MinCore.
type KeyBlock struct {
	Name    string            `json:"name"`
	MinCore string            `json:"min_core"`
	Fields  map[string]string `json:"fields"`
}

// Successor — тип и секция, под которыми сборка пишет узел ядру не младше
// MinCore: старого типа такое ядро не знает. Узел, который таблицей не
// выразить, в конфиг этого ядра не попадает (OnUnsupported). Запись
// пользователя остаётся в старой форме.
type Successor struct {
	Type    string `json:"type"`
	Kind    string `json:"kind"`
	MinCore string `json:"min_core"`
	// Set — путь нового тела → значение, которое пишется всегда.
	Set map[string]interface{} `json:"set"`
	// Require — пути нового тела, без которых ядро его не примет.
	Require []string `json:"require"`
	// Fields — путь старого тела → правило; пути без правила у узла быть не
	// может.
	Fields        map[string]*SuccessorField `json:"fields"`
	OnUnsupported *OnCoreUnsupported         `json:"on_unsupported"`
}

// SuccessorField — правило одного поля; пустое — значение переходит под тем же
// именем. Смысл ключей — contract/schema/registry_body.schema.json.
type SuccessorField struct {
	To       string                            `json:"to"`
	AppendTo string                            `json:"append_to"`
	Family   int                               `json:"family"`
	Positive bool                              `json:"positive"`
	Values   map[string]map[string]interface{} `json:"values"`
	Drop     bool                              `json:"drop"`
	Code     string                            `json:"code"`
	AliasOf  string                            `json:"alias_of"`
	Config   string                            `json:"config"`
	URI      *SuccessorURI                     `json:"uri"`
	Unless   *SuccessorUnless                  `json:"unless"`
}

// SuccessorURI — адрес запроса, который новая форма хранит частями.
type SuccessorURI struct {
	Authority string `json:"authority"`
	Path      string `json:"path"`
	// Default — адрес, который новая форма подставляет сама: не пишется.
	Default string `json:"default"`
}

// SuccessorUnless — при значении Value поля Path правило не действует: поле
// снимается (Action "drop"), узел не переводится ("refuse") либо поле переходит
// под тем же именем ("keep").
type SuccessorUnless struct {
	Path   string `json:"path"`
	Value  string `json:"value"`
	Action string `json:"action"`
}

// WarningEntry — запись кода из registry/warnings.json.
//
// Пара «текст / причина / что делать» — три разных вопроса, и путать их
// нельзя: TextEn говорит, ЧТО случилось с узлом, CauseEn — откуда такое
// значение обычно берётся (кривая подписка, чужой диалект, старое ядро), а
// FixEn — что человек может сделать. У info-кодов честный Fix — «ничего не
// нужно».
type WarningEntry struct {
	Severity string   `json:"severity"`
	Params   []string `json:"params"`
	TitleEn  string   `json:"title_en"`
	TitleRu  string   `json:"title_ru"`
	// TitlesByField — свой заголовок для названного поля (параметр `field`,
	// путь тела с пустым индексом: `peers[].public_key`). Нет поля в карте —
	// общий заголовок.
	TitlesByField map[string]FieldTitle `json:"titles_by_field"`

	TextEn  string   `json:"text_en"`
	TextRu  string   `json:"text_ru"`
	CauseEn string   `json:"cause_en"`
	CauseRu string   `json:"cause_ru"`
	FixEn   []string `json:"fix_en"`
	FixRu   []string `json:"fix_ru"`
	Desc    string   `json:"desc"`
	Doc     string   `json:"doc"`
}

// FieldTitle — заголовок кода для одного поля.
type FieldTitle struct {
	En string `json:"en"`
	Ru string `json:"ru"`
}

// Limit — запись из registry/limits.json.
type Limit struct {
	Value interface{} `json:"value"`
	Note  string      `json:"note"`
	Impl  string      `json:"impl"`
}

// CoreConfigField — запись из registry/core_config.json: ключ config.json вне
// тел узлов и версия ядра, с которой он существует. Forbidden — ключ снят из
// ядра и из реестра (контракт 1.1.164): снимается при любой версии ядра.
// MaxCore — первая версия ядра, где ключа уже нет и он валит загрузку
// (контракт 1.1.184): снимается у ядра этой версии и новее, а при неизвестной
// версии — тоже, как у Forbidden.
type CoreConfigField struct {
	MinCore   string `json:"min_core"`
	MaxCore   string `json:"max_core"`
	Forbidden bool   `json:"forbidden"`
	// NoEffectSince — с этой версии ядро ключ принимает, но не исполняет и
	// предупреждает (контракт 1.1.268). Снимается у ядра этой версии и новее;
	// при неизвестной версии остаётся: старому ядру он нужен, новому не вредит.
	NoEffectSince string `json:"no_effect_since"`
	Note          string `json:"note"`
}

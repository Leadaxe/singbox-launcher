// File sources_v7.go — канонические типы дерева источников схемы v7
// (SPEC 118, этап 2; формы — PLAN §1.2, нормативный каркас).
//
// Принят плоский юнион с дискриминатором `kind` (PLAN §1.1в): один Go-struct
// на уровень, поля чужих kind'ов пустые/omitempty — ровно паттерн rules[] и
// dns_options (SPEC 053/056). Нелегальные комбинации полей закрывает
// normalizeSourceShape на Load и конструкторы.
//
// SPEC 118 W5: моста больше нет. Легаси-поля v6 (disabled_nodes, fold,
// exclude/expose, detour-тройня, локальные Направления, tag.mask, uri/
// config_json/chain-строки) в этом типе не существуют: их читает ТОЛЬКО вход
// миграции (legacySourceV6, migration_legacy_source.go) и выбрасывает шаг 8.
package state

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/importrules"
)

// SourceKind — дискриминатор элемента sources[] (и узла внутри папки).
type SourceKind string

const (
	SourceKindServer       SourceKind = "server"
	SourceKindChain        SourceKind = "chain"
	SourceKindAuto         SourceKind = "auto"
	SourceKindFolder       SourceKind = "folder"
	SourceKindSubscription SourceKind = "subscription"
	// SourceKindUnsupported — запись тела, которую разобрать не удалось
	// (SPEC 116 W11). Живёт ТОЛЬКО внутри контейнера: корневым источником
	// такой узел не бывает — в корень его класть неоткуда.
	SourceKindUnsupported SourceKind = "unsupported"
)

// NodeLink — единая ссылка «через кого» (features/directions.md §6).
type NodeLink struct {
	// Type — вид цели у ЧЛЕНА группы (SPEC 201, контракт 1.1.191): node |
	// direction | folder | subscription (configtypes.LinkType*). Обязателен у
	// членов `group.members[]`: писатель пишет его всегда, чтение без него
	// выводит вид нормализацией (NormalizeNodeLinks). У detour, позиций
	// цепочки и умолчания группы поля нет.
	Type string `json:"type,omitempty"`
	// FolderID: "" → корневое пространство финальных тегов.
	FolderID string `json:"folder_id,omitempty"`
	// Tag — сырой тег узла папки (folderId задан) | финальный тег корня. У
	// ссылки на весь контейнер (type folder | subscription) пуст.
	Tag string `json:"tag,omitempty"`
	// Filter — ТЕЛО регулярки по итоговому тегу узла (без учёта регистра) у
	// члена вида folder | subscription (контракт 1.1.201): после раскрытия
	// контейнера остаются совпавшие узлы. Пусто — весь контейнер. У других
	// видов и у detour, позиций цепочки, умолчания группы поля нет.
	Filter string `json:"filter,omitempty"`
	// Invert — «кроме совпавших»; имеет смысл только при непустом Filter.
	Invert bool `json:"invert,omitempty"`
}

// IsContainerLink — ссылка члена группы на весь контейнер, а не на узел.
func (l NodeLink) IsContainerLink() bool {
	return configtypes.IsContainerLinkType(l.Type)
}

// ClearFilter снимает фильтр члена-контейнера (контракт 1.1.201): у
// detour, позиции цепочки и умолчания группы его нет.
func (l *NodeLink) ClearFilter() {
	l.Filter = ""
	l.Invert = false
}

// NormalizeFilter — фильтр живёт только у члена folder | subscription и
// только непустым: у остальных видов он снимается, Invert без Filter тоже.
// Тело хранится как набрано (без обрезки): его байты — часть ключа члена.
func (l *NodeLink) NormalizeFilter() {
	if !l.IsContainerLink() || strings.TrimSpace(l.Filter) == "" {
		l.ClearFilter()
	}
}

// AddressesNode — ссылка адресует УЗЕЛ (или корневое имя-группу), а не
// Направление и не контейнер целиком: только такие ссылки правит реестр
// переноса, переименования и удаления узлов.
func (l NodeLink) AddressesNode() bool {
	return l.Type == "" || l.Type == configtypes.LinkTypeNode
}

// Origin — происхождение узла. nil = создан руками с нуля.
type Origin struct {
	// Kind — ДИАЛЕКТ текста Raw (контракт 1.1.165, PARSING_PRINCIPLES §11):
	// "singbox" | "xray" | "uri" | "wg_ini" | "ovpn". Определяется движком по реестру
	// (source_kinds.json, mapper вида) один раз — когда текст приходит
	// снаружи; хранимый текст заново не классифицируется. Форма текста
	// (голое тело / документ) в вид не входит. kind=warp НЕ существует
	// (warp-К1). Старое "json" (до 1.1.165) читается миграцией
	// (MigrateLegacyOriginKinds) и в состоянии не живёт.
	Kind string `json:"kind"`
	// Raw — байт в байт; правится только явным Regen и merge-освежением.
	Raw string `json:"raw"`
	// SubURL — URL родной подписки. ВНУТРИ своей подписки пуст (контейнер и
	// есть связь); штампуется при копировании узла наружу (механика — этап 3).
	SubURL string `json:"sub_url,omitempty"`
}

const (
	OriginKindURI     = "uri"
	OriginKindWGIni   = "wg_ini"
	OriginKindSingbox = "singbox"
	OriginKindXray    = "xray"
	// OriginKindOvpn — текст профиля OpenVPN байт в байт (контракт 1.1.251).
	OriginKindOvpn = "ovpn"
	// LegacyOriginKindJSON — вид "json" контрактов ≤ 1.1.164: JSON любого
	// диалекта. Читается только миграцией, писать его нельзя.
	LegacyOriginKindJSON = "json"
)

// IsJSONOriginKind — вид источника есть JSON-диалект (singbox или xray).
func IsJSONOriginKind(kind string) bool {
	return kind == OriginKindSingbox || kind == OriginKindXray
}

// IsJSON — текст источника есть JSON (вид singbox или xray).
func (o *Origin) IsJSON() bool {
	return o != nil && IsJSONOriginKind(o.Kind)
}

// TagPolicy — косметика эмиссии: финальный тег = prefix + сырой тег + postfix.
// Переменные {$tag} {$scheme} {$protocol} {$server} {$port} {$label}
// {$comment} {$num} в prefix/postfix живут (RECON).
type TagPolicy struct {
	Prefix  string `json:"prefix,omitempty"`
	Postfix string `json:"postfix,omitempty"`
}

// IsZero — нечего применять (все поля пустые).
func (t *TagPolicy) IsZero() bool {
	if t == nil {
		return true
	}
	return t.Prefix == "" && t.Postfix == ""
}

// FinalTag — финальный тег узла контейнера с этой политикой: prefix + сырой
// тег + postfix; nil-политика отдаёт сырой тег как есть.
//
// Формула одна на всех, кому финальный тег нужен ВНЕ эмиссии: каталог
// состояния Tailscale (вызывающие core/config и ui/configurator/business) и
// импорт бэкапа, где ссылку без folder_id сопоставляют с членом папки
// (core/backup/import10.go). Суффикса уникализации и раскрытия переменных
// ({$num} и прочих) здесь нет и быть не может: их даёт только сборка —
// глобальный счётчик и порядок эмиссии, которых у этих мест нет.
func (t *TagPolicy) FinalTag(raw string) string {
	if t == nil {
		return raw
	}
	return t.Prefix + raw + t.Postfix
}

// AutoStrategy = configtypes.DirectionAuto — перенос, не изобретение
// (strategy-К1): 9 полей, включая TemplateInt-tolerance и трёхзначный
// interrupt.
type AutoStrategy = configtypes.DirectionAuto

// AutoGroup — провайдерская группа (kind=auto); groups-К2/К3 закрыты полями.
type AutoGroup struct {
	// GroupType: "selector" | "urltest"; импортированный selector остаётся
	// selector'ом.
	GroupType string `json:"group_type"`
	// Default — selector only; ссылка NodeLink на член группы, обязана
	// входить в состав (NODE_LINK.md §4.1). Ссылкой, а не сырым тегом: члены
	// группы вправе лежать в разных контейнерах, и тег без адреса называл
	// узел в контейнере первого члена — перенос одного члена молча снимал
	// умолчание со второго. Живёт здесь, а не в AutoStrategy: default
	// member-зависим (strategy-К2), а AutoStrategy переиспользуется
	// твинами/replace, где default'а нет.
	//
	// Чтение терпит строку (сырой тег) — форму сборок 1.6.0 до выпуска
	// (UnmarshalJSON); до пары её доводит NormalizeNodeLinks (правило S2).
	Default  *NodeLink    `json:"default,omitempty"`
	Members  []NodeLink   `json:"members"`
	Strategy AutoStrategy `json:"strategy,omitempty"`
}

// UnmarshalJSON читает группу, терпя `default` строкой: сырой тег члена
// становится корневой формой `{tag}`, адрес ей выдаёт нормализация ссылок по
// составу (NodeLink S2). Пустая строка и null — умолчания нет. Значение
// другого типа — ошибка типа, как у любого поля модели.
func (g *AutoGroup) UnmarshalJSON(data []byte) error {
	type autoGroupAlias AutoGroup
	var in struct {
		autoGroupAlias
		// Default перекрывает одноимённое поле алиаса: у внешнего поля
		// глубина меньше, и декодер кладёт значение сюда как есть.
		Default json.RawMessage `json:"default,omitempty"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	def, err := decodeGroupDefault(in.Default)
	if err != nil {
		return err
	}
	*g = AutoGroup(in.autoGroupAlias)
	g.Default = def
	return nil
}

// MarshalJSON пишет состав списком и тогда, когда он пуст: схема бэкапа
// требует массив, а null в `members` писали прежние сборки.
func (g AutoGroup) MarshalJSON() ([]byte, error) {
	type autoGroupAlias AutoGroup
	if g.Members == nil {
		g.Members = []NodeLink{}
	}
	// Без экранирования HTML: это решает внешний кодировщик (state.json и файл
	// бэкапа), и вложенный не вправе решить за него.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(autoGroupAlias(g)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// decodeGroupDefault — `default` группы: объект NodeLink или строка сырого
// тега (dev-форма).
func decodeGroupDefault(raw json.RawMessage) (*NodeLink, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	switch trimmed[0] {
	case '"':
		var tag string
		if err := json.Unmarshal(raw, &tag); err != nil {
			return nil, err
		}
		if tag = strings.TrimSpace(tag); tag == "" {
			return nil, nil
		}
		return &NodeLink{Tag: tag}, nil
	case '{':
		var link NodeLink
		if err := json.Unmarshal(raw, &link); err != nil {
			return nil, err
		}
		if strings.TrimSpace(link.Tag) == "" {
			return nil, nil
		}
		return &link, nil
	}
	return nil, &json.UnmarshalTypeError{
		Value: "default " + trimmed,
		Type:  reflect.TypeOf(NodeLink{}),
		Field: "default",
	}
}

const (
	AutoGroupSelector = "selector"
	AutoGroupURLTest  = "urltest"
)

// TaildropPeer — устройство tailnet в настройке узла: ключ — stable ID пира,
// имя — только подпись на случай, когда статуса нет.
type TaildropPeer struct {
	PeerID   string `json:"peer_id"`
	PeerName string `json:"peer_name,omitempty"`
}

// NewStateDirID — случайное имя каталога tailnet для нового узла.
func NewStateDirID() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// Без случайности поле не ставится вызывающим: каталог останется по тегу.
		return ""
	}
	out := make([]byte, len(raw))
	for i, b := range raw {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return "ts-" + string(out)
}

// StateDirIDTaken — занято ли имя каталога другим узлом состояния.
func (s *State) StateDirIDTaken(id string) bool {
	if s == nil || id == "" {
		return false
	}
	for i := range s.Sources {
		if s.Sources[i].StateDirID == id {
			return true
		}
		for j := range s.Sources[i].Nodes {
			if s.Sources[i].Nodes[j].StateDirID == id {
				return true
			}
		}
	}
	return false
}

// Node — узел: kind ∈ {server, chain, auto, unsupported}. Живёт в корне
// sources[] (через embedded в Source) и в Folder.Nodes; kind=unsupported —
// только в контейнере.
//
// # Unsupported (SPEC 116 W11)
//
// Отбракованная запись тела не исчезает, а материализуется узлом
// kind=unsupported: он занимает СВОЮ позицию в nodes[], несёт `reason`
// (почему не разобрали) и ОБЯЗАТЕЛЬНЫЙ origin (raw = запись как пришла).
// Тела у него нет, detour неприменим, `enabled` всегда false и включение
// запрещено — собирать из него нечего. Эмиссия пропускает его ДО тег-машины
// (не потребляет ни {$num}, ни слот уникализации — старый движок такую запись
// узлом не считал вовсе), поэтому появление такого узла НЕ двигает финальные
// теги соседей. Целью NodeLink он быть не может — его просто нет среди узлов
// сборки.
type Node struct {
	Kind SourceKind `json:"kind"`
	// Tag — СЫРОЙ тег: идентичность в рамках контейнера, снятый ДО
	// тег-политики. На нём живут merge-ключ, enabled, detour и ссылки
	// NodeLink. У корневых узлов политики нет — финальный тег = сырой.
	Tag     string  `json:"tag"`
	Enabled bool    `json:"enabled"`
	Origin  *Origin `json:"origin,omitempty"`

	// Body — готовый sing-box outbound, чист от detour (никакого запекания
	// Outbound["detour"]).
	//
	//   - server: тело узла целиком (минус tag/detour);
	//   - chain:  настройки маршрута БЕЗ позиций — `type`,
	//     `interrupt_exist_connections`, `rewrite` (idle_timeout, strip_evasion,
	//     strip сняты SPEC 189). Позиции живут отдельным полем
	//     Hops: они ссылки (NodeLink), а не значения, и в теле им делать
	//     нечего — сборка подставляет их резолвом, как и всякую ссылку.
	//
	// У auto тела нет: группа целиком описана Group.
	Body json.RawMessage `json:"body,omitempty"`
	// Detour — server only; у kind=folder тем же ключом едет ОБЩИЙ detour
	// папки (одна json-точка на оба смысла — семантика по kind, как всё в
	// юнионе). У Chain и Auto detour не существует типом.
	Detour *NodeLink `json:"detour,omitempty"`
	// HandshakeDetour — server only (контракт 1.1.261, у WARP по MASQUE): узел,
	// через который открывается туннель; дальше трафик идёт напрямую, а сайты
	// видят страну этого узла. Пропала цель — ссылка ОСТАЁТСЯ, узел выпадает из
	// конфига: без неё он молча вышел бы со своей страной.
	HandshakeDetour *NodeLink `json:"handshake_detour,omitempty"`
	// Hops — chain only: ближний хоп первым.
	Hops []NodeLink `json:"hops,omitempty"`
	// Group — auto only.
	Group *AutoGroup `json:"group,omitempty"`
	// Service — узел приехал СЛУЖЕБНОЙ частью чужой записи, а не отдельной
	// позицией списка (SPEC 120).
	//
	// Так рождаются релеи BYPASS-конфигов: провайдер прислал их не как
	// «страну для выбора», а как дозвонщика внутри конфига другого узла
	// (`sockopt.dialerProxy` у Xray). Своего имени в записи у них нет —
	// отсюда и признак служебности: узел появился довеском.
	//
	// Метка НЕ про то, что на узел кто-то ссылается: обычный сервер,
	// выбранный целью detour, остаётся обычным. Она про происхождение, и
	// ставит её импорт — там, где видно, что запись была одна, а узлов из
	// неё вышло несколько.
	//
	// Что даёт: в списке состава такой узел помечен шестерёнкой и не
	// предлагается в выборе Направлений. В конфиг он попадает как всякий
	// другой — иначе detour на него повис бы.
	Service bool `json:"service,omitempty"`
	// NodeRecordFlags — поля записи, видимые пресетам как @node.<поле>
	// (контракт 1.1.126, D-134): skip_tailscale_presets (пресет `tailscale`
	// узел не обслуживает, LxBox §578), allow_local / allow_lan /
	// allow_gateway (что пиру клиентского туннеля разрешает пресет
	// `tunnel-ingress`). Носитель — свой сервер в корне и член папки; у узла
	// подписки поля не ставятся и не читаются. Хранится только true
	// (omitempty): отсутствие равно false.
	configtypes.NodeRecordFlags
	// StateDirID — имя каталога состояния tailnet (контракт 1.1.160, SPEC 179).
	// Пусто — каталог по финальному тегу: так живут узлы, заведённые раньше,
	// пока их не переименуют.
	StateDirID string `json:"state_dir_id,omitempty"`
	// TaildropDoubleCopy — устройство, куда уходит двойное копирование (контракт
	// 1.1.160, SPEC 179). nil — никуда.
	TaildropDoubleCopy *TaildropPeer `json:"taildrop_double_copy,omitempty"`
	// LegacySkipPresets — ключ `skip_presets` до 1.1.126. Только чтение:
	// загрузка состояния и импорт бэкапа переносят true в
	// SkipTailscalePresets и обнуляют поле (LiftLegacyRecordFlags), поэтому
	// запись его никогда не пишет.
	LegacySkipPresets bool `json:"skip_presets,omitempty"`
	// Reason — unsupported only: почему запись не разобралась. Текст
	// парсера (английский, как и прочие per-record деградации): он же едет
	// в диагностику fetch, и переводить его на месте значило бы завести две
	// формулировки одной причины.
	Reason string `json:"reason,omitempty"`
	// Warnings — коды деградаций, применённых к узлу конвейером разбора
	// (SPEC 131, контракт 1.1.0, PARSING_PRINCIPLES §6): что именно у узла сняли или
	// привели, с путём поля в теле. Рисуются как ⚠ на строке узла и
	// расшифровываются по contract/registry/warnings.json.
	//
	// С Reason не сливать (Л20): Reason — английский ТЕКСТ парсера у
	// неразобранной записи (kind=unsupported), он же едет в диагностику
	// fetch; Warnings — КОДЫ выжившего узла, которые UI переводит. Одно поле
	// на два смысла заставило бы либо переводить диагностику, либо
	// показывать пользователю английский текст парсера.
	//
	// Данные производные: пересчитываются из Origin.Raw любым повторным
	// разбором и не авторитетны при переносе (бэкап, обмен с LxBox).
	// Поэтому nil = «не считали» (узел из state до SPEC 131 — разовую
	// миграцию делает загрузка), а пустой список = «считали, чисто».
	// Различие живёт в памяти: omitempty стирает пустой список из JSON, и
	// после round-trip «чисто» читается как «не считали» — повторный счёт
	// на том же теле даёт тот же результат, так что цена ошибки нулевая.
	//
	// Порядок = порядок обхода разбора (Л14), дубли по (Code, Path) сняты.
	// SchemaVersion полем не двигается: оно аддитивное.
	Warnings []NodeWarning `json:"warnings,omitempty"`

	// NodeRuleMarks — след правил импорта подписки (SPEC 213). Осмыслен
	// только у узла подписки и переписывается каждым её обновлением.
	NodeRuleMarks
}

// NodeRuleMarks — что с узлом подписки сделали её правила импорта.
type NodeRuleMarks struct {
	// RuleTag — имя, данное правилом: уходит в конфиг и списки вместо Tag.
	// Идентичность (merge, ссылки NodeLink, отметки) остаётся за Tag.
	RuleTag string `json:"rule_tag,omitempty"`
	// RuleChanges — следы замен «путь: было → стало».
	RuleChanges []string `json:"rule_changes,omitempty"`
	// DisabledByRule — узел выключило правило, а не человек: правило сняли —
	// следующее обновление включит узел обратно.
	DisabledByRule bool `json:"disabled_by_rule,omitempty"`
}

// NodeWarning — запись деградации узла в состоянии (PARSING_PRINCIPLES §6, контракт
// 1.1.0): код из contract/registry/warnings.json, путь поля в теле sing-box
// (`tls.reality.short_id`), исходное значение до деградации (≤64 символов; у
// secret-полей реестра — "***") и подстановки шаблона текста кода.
//
// Path пуст у кодов уровня узла (весь узел, а не поле).
//
// Своя структура, а не configtypes.Warning: state не импортирует config —
// направление импорта обратное, и общий тип завёл бы цикл. Конвертеры пары
// живут на стороне config (core/config/migrate_materialize.go).
type NodeWarning struct {
	Code   string            `json:"code"`
	Path   string            `json:"path,omitempty"`
	Value  string            `json:"value,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	// Applied — false: мягкое правило реестра не применено к авторскому телу
	// (контракт 1.1.87). nil = применено; пишется только false.
	Applied *bool `json:"applied,omitempty"`
}

// LiftLegacyRecordFlags переносит легаси-ключ `skip_presets` (до контракта
// 1.1.126) в `skip_tailscale_presets` и обнуляет его. true — узел изменён.
func (n *Node) LiftLegacyRecordFlags() bool {
	if n == nil || !n.LegacySkipPresets {
		return false
	}
	n.SkipTailscalePresets = true
	n.LegacySkipPresets = false
	return true
}

// IsUnsupported — узел является нематериализованной записью тела.
func (n *Node) IsUnsupported() bool {
	return n != nil && n.Kind == SourceKindUnsupported
}

// NewUnsupportedNode — отбракованная запись тела как узел контейнера
// (SPEC 116 W11). Origin обязателен: без исходника пользователю не по чему
// узнать запись, а починить её — тем более.
func NewUnsupportedNode(tag, reason, originKind, originRaw string) Node {
	return Node{
		Kind:    SourceKindUnsupported,
		Tag:     tag,
		Enabled: false,
		Origin:  &Origin{Kind: originKind, Raw: originRaw},
		Reason:  reason,
	}
}

// FolderReplace — свёртка папки или подписки: объект, не узел.
//
// Форма ОДНА в состоянии, в файле бэкапа 1.0 и у LxBox (контракт 1.1.78,
// BACKUP.md §2 «`replace` — свёртка источника»): `{mode, tag, auto?}`.
// Отсутствие объекта = источник не свёрнут.
type FolderReplace struct {
	// Mode: "manual" | "auto" | "both"; both → селектор + двойник "<tag>-auto".
	Mode string `json:"mode"`
	// Tag — явный тег замены (материализуется миграцией/пользователем).
	Tag string `json:"tag"`
	// Strategy — параметры авто-половины (форма direction.schema.json#/$defs/auto);
	// nil при manual. JSON-ключ `auto`; до контракта 1.1.78 состояние писало
	// его под именем `strategy` — такой ключ читается (UnmarshalJSON).
	Strategy *AutoStrategy `json:"auto,omitempty"`
}

// UnmarshalJSON читает свёртку, терпя прежнее имя ключа авто-половины:
// `strategy` (state.json до контракта 1.1.78). При обоих ключах главнее
// `auto` — его пишет текущий писатель. Save пишет только `auto`, так что
// старый ключ живёт до первого сохранения.
func (r *FolderReplace) UnmarshalJSON(data []byte) error {
	type folderReplaceAlias FolderReplace
	var in struct {
		folderReplaceAlias
		LegacyStrategy *AutoStrategy `json:"strategy,omitempty"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	*r = FolderReplace(in.folderReplaceAlias)
	if r.Strategy == nil && in.LegacyStrategy != nil {
		r.Strategy = in.LegacyStrategy
	}
	return nil
}

const (
	FolderReplaceManual = "manual"
	FolderReplaceAuto   = "auto"
	FolderReplaceBoth   = "both"
)

// Source — элемент sources[]: узел ИЛИ папка/подписка. Node встроен — его
// поля инлайнятся в JSON (у kind=folder заняты kind/enabled/detour).
type Source struct {
	Node

	// === folder | subscription ===

	// ID — ULID; ЕДИНСТВЕННАЯ идентификация папки/подписки (NodeLink.folderId,
	// имена профильных директорий, адресация отчётов).
	//
	// У узловых kind'ов (server/chain/auto) ULID тоже живёт: на него
	// ссылаются бэкап (SourceRef 0.11) и адресация UI-операций; ссылок на
	// узлы по нему в модели v7 больше нет — их место занял NodeLink.
	ID        string         `json:"id,omitempty"`
	Name      string         `json:"name,omitempty"`
	TagPolicy *TagPolicy     `json:"tag_policy,omitempty"`
	Nodes     []Node         `json:"nodes,omitempty"`
	Replace   *FolderReplace `json:"replace,omitempty"`

	// === subscription only ===

	URL string `json:"url,omitempty"`
	// Identity — чем ЭТА подписка представляется провайдеру: UA, HWID и
	// режим их отправки (SPEC 127 §6.0). Один объект вместо четырёх плоских
	// ключей: это одна настройка из нескольких частей, и в состоянии, и в
	// бэкапе 1.0 она хранится одинаково, поэтому файл бэкапа — сериализация
	// состояния без маппера. nil = ничего не переопределено.
	//
	// Переопределение нужно потому, что провайдеры ВЕТВЯТ выдачу по UA: одна
	// и та же ссылка отдаёт разным клиентам разные тела (у Liberty под UA
	// лаунчера приезжает протухшая sing-box-ветка на 40 прямых узлов, под UA
	// Happ — 292 Xray-конфига, включая рабочие BYPASS через socks5-релей).
	// Глобальной настройки для этого мало: подменять UA всем подпискам ради
	// одной значит сломать выдачу остальным, которые под нашим UA отвечают
	// правильно. То же у HWID: провайдеры привязывают подписку к устройству
	// и считают лимит, и свой HWID на подписку разводит устройства между
	// разными провайдерами.
	//
	// Поля-указатели внутри объекта различают «не задано» и «задано пустым»
	// (см. SubscriptionIdentity); читать их удобнее через хелперы
	// IdentityUserAgent/IdentityHWID/IdentitySendHWID/IdentityHashDeviceModel.
	Identity *SubscriptionIdentity `json:"identity,omitempty"`

	// RelaysInDirections — предлагать ли служебные узлы подписки (релеи BYPASS) в
	// выборе НАПРАВЛЕНИЙ.
	//
	// Сам релей материализуется ВСЕГДА — он часть маршрута, и без него узел
	// пошёл бы напрямую, то есть в блокировку (ровно это и происходило, пока
	// хопы отбрасывались на материализации). Галка про другое: релей это
	// дозвонщик, а не «страна», и в списке целей Направления ему по умолчанию
	// не место. Кому нужно — включает и выбирает его как обычный узел.
	//
	// В составе подписки и в хопах цепочки релей виден при любом значении
	// галки: там он и должен быть виден.
	RelaysInDirections bool `json:"relays_in_directions,omitempty"`

	Skip     []map[string]string `json:"skip,omitempty"`
	MaxNodes int                 `json:"max_nodes,omitempty"`
	// ImportRules — правила правки узлов при каждом обновлении (SPEC 213),
	// форма контракта. Срез не правится на месте: правка кладёт новый.
	ImportRules []importrules.Rule `json:"import_rules,omitempty"`
	// ImportRulesEnabled — общий тумблер набора; nil = включён.
	ImportRulesEnabled *bool `json:"import_rules_enabled,omitempty"`

	Update       *UpdateSpec      `json:"update,omitempty"`
	Meta         *SubMeta         `json:"meta,omitempty"`
	UpdateStatus *SubUpdateStatus `json:"update_status,omitempty"`
	// PendingDisabled — одноразовые отметки выключения по сырым тегам
	// (вердикт O2, SPEC 118): их пишет импорт бэкапа и миграция, когда
	// nodes[] ещё пусты и применять отметку не к чему.
	// Применяются на первом ДОСТОВЕРНОМ
	// fetch (MergeSubscriptionNodes) и стираются; при truncated-разборе
	// несматченные теги переживают fetch — узел мог остаться за капом.
	// Это не TTL-карта: поле живёт только между импортом и первым fetch.
	PendingDisabled []string `json:"pending_disabled,omitempty"`

	// Label — LEGACY-ВХОД, только на чтение (обкатка заход 3).
	//
	// Раньше это было второе имя узловых kind'ов рядом с тегом; поле формы
	// снято, новой записи поле не получает, и в канон v7 оно не пишется —
	// `json:"-"`, чтобы не уезжать обратно на диск. Читается там, где ещё
	// приходит: миграция v6→v7 (переносит его в Node.Tag / Name), загрузка
	// старых состояний и импорт бэкапов до канонизации W7.
	//
	// Имя узла в каноне — его ТЕГ (SPEC 112, [[node-identity-is-tag]]).
	Label string `json:"-"`
}

// NodeTagOrLabel — системный тег узла источника (server / chain / auto).
//
// В каноне v7 тег живёт в Node.Tag; откат на Label оставлен для узлов,
// у которых тег не проставлен вовсе (импорт бэкапа до канонизации W7,
// состояния до разделения ролей — там тег лежал именно в Label).
func (s Source) NodeTagOrLabel() string {
	if s.Tag != "" {
		return s.Tag
	}
	return s.Label
}

// SubMeta — метаданные подписки: заголовки провайдера, userinfo, announce.
//
// Канон v7 = прежний SubscriptionMeta МИНУС fetch-история и превью: история
// живёт в SubUpdateStatus (единственный дом диагностики), превью узлов
// упразднено вместе с ленивым кэшем — UI читает nodes[].
type SubMeta struct {
	// headers (HTTP response + inline #-comments в body первой строкой)
	ProfileTitle               string    `json:"profile_title,omitempty"`
	ProfileUpdateIntervalHours int       `json:"profile_update_interval_hours,omitempty"`
	SupportURL                 string    `json:"support_url,omitempty"`
	ProfileWebPageURL          string    `json:"profile_web_page_url,omitempty"`
	ContentDispositionFilename string    `json:"content_disposition_filename,omitempty"`
	UserInfo                   *UserInfo `json:"userinfo,omitempty"`

	// SPEC 061: provider announce headers (success **or** failure).
	ProviderAnnounce *ProviderAnnounce `json:"provider_announce,omitempty"`
}

// FetchWarning — per-record деградация fetch (skip-счётчики, битые записи,
// потерянные группы-члены). Источник данных отчёта сборки вместо parse-стадии
// (jsontab-К4); наполняется fetch-конвейером волны W3.
type FetchWarning struct {
	// Kind — вид деградации ("skip", "bad_record", "lost_group_member", ...).
	Kind string `json:"kind"`
	// Tag — сырой тег затронутого узла, если применимо.
	Tag string `json:"tag,omitempty"`
	// Message — человекочитаемая причина.
	Message string `json:"message,omitempty"`
	// Count — счётчик для агрегируемых видов (skip).
	Count int `json:"count,omitempty"`
	// Code / Params — машинный код из contract/registry/warnings.json и его
	// подстановки, если деградации код назначен. UI переводит по коду;
	// Message остаётся запасным текстом. updateStatus — состояние машины,
	// в бэкап не едет: поля аддитивны и контракта не касаются.
	Code   string            `json:"code,omitempty"`
	Params map[string]string `json:"params,omitempty"`
}

// SubUpdateStatus — диагностика fetch подписки (SPEC Т2). UI и отчёт сборки
// читают её из состояния — ничего не перепарсивается. Наполняется
// fetch-конвейером W3; миграция W2 переносит сюда историю из SubMeta.
type SubUpdateStatus struct {
	URLAtFetch        string         `json:"url_at_fetch,omitempty"`
	LastAttemptAt     string         `json:"last_attempt_at,omitempty"` // RFC3339 UTC
	LastSuccessAt     string         `json:"last_success_at,omitempty"` // RFC3339 UTC
	LastStatus        string         `json:"last_status,omitempty"`     // "ok" | "err"
	ErrorCount        int            `json:"error_count,omitempty"`
	LastErrorMsg      string         `json:"last_error_msg,omitempty"`
	LastErrorURL      string         `json:"last_error_url,omitempty"`
	HTTPStatusCode    int            `json:"http_status_code,omitempty"`
	RawBodyBytes      int64          `json:"raw_body_bytes,omitempty"`
	NodesCountFetched int            `json:"nodes_count_fetched,omitempty"`
	Truncated         bool           `json:"truncated,omitempty"`
	Warnings          []FetchWarning `json:"warnings,omitempty"`
	// ImportRulesApplied — отпечаток правил импорта, с которыми получены
	// живые nodes[] (Source.ImportRulesStale).
	ImportRulesApplied string `json:"import_rules_applied,omitempty"`
}

// ── Конструкторы ─────────────────────────────────────────────────

// NewServerSource — корневой server-узел с готовым body.
func NewServerSource(tag string, body json.RawMessage) Source {
	return Source{Node: Node{Kind: SourceKindServer, Tag: tag, Enabled: true, Body: body}}
}

// NewChainSource — корневая цепочка (ближний хоп первым).
func NewChainSource(tag string, hops []NodeLink) Source {
	return Source{Node: Node{Kind: SourceKindChain, Tag: tag, Enabled: true, Hops: hops}}
}

// NewFolderSource — пустая папка; ULID минтится сразу (единственная
// идентификация — SPEC Т2).
func NewFolderSource(name string) Source {
	return Source{
		Node: Node{Kind: SourceKindFolder, Enabled: true},
		ID:   MakeULID(),
		Name: name,
	}
}

// NewSubscriptionSource — подписка (папка с внешним владельцем состава).
func NewSubscriptionSource(name, url string) Source {
	return Source{
		Node: Node{Kind: SourceKindSubscription, Enabled: true},
		ID:   MakeULID(),
		Name: name,
		URL:  url,
	}
}

// ── Валидация формы ──────────────────────────────────────────────

// normalizeSourceShape — инварианты формы юниона на Load (PLAN §1.3):
// по kind обнуляет нелегальные КАНОНИЧЕСКИЕ поля (с warning), проверяет
// обязательные. Неизвестный (или пустой) kind — внятный отказ загрузки:
// файл от более нового мажора не должен сюда попасть, но защита обязана быть.
func normalizeSourceShape(s *Source) ([]string, error) {
	if s == nil {
		return nil, nil
	}
	// След правил импорта бывает только у узла подписки (SPEC 213).
	s.NodeRuleMarks = NodeRuleMarks{}
	if s.Kind != SourceKindSubscription {
		for i := range s.Nodes {
			s.Nodes[i].NodeRuleMarks = NodeRuleMarks{}
		}
	}
	var warns []string
	drop := func(field string) {
		warns = append(warns, fmt.Sprintf("source %s (kind=%s): field %q is not legal for this kind — dropped", sourceShapeName(s), s.Kind, field))
	}

	switch s.Kind {
	case SourceKindServer, SourceKindChain, SourceKindAuto:
		// Узловые kind'ы: папочно-подписочных полей нет.
		if s.Name != "" {
			drop("name")
			s.Name = ""
		}
		if s.TagPolicy != nil {
			drop("tag_policy")
			s.TagPolicy = nil
		}
		if len(s.Nodes) > 0 {
			drop("nodes")
			s.Nodes = nil
		}
		if s.Replace != nil {
			drop("replace")
			s.Replace = nil
		}
		if s.URL != "" || !s.Identity.IsEmpty() || len(s.Skip) > 0 || s.MaxNodes != 0 || s.Update != nil || s.Meta != nil || s.UpdateStatus != nil || len(s.PendingDisabled) > 0 || s.ImportRules != nil || s.ImportRulesEnabled != nil {
			drop("url/identity/skip/max_nodes/update/meta/update_status/pending_disabled/import_rules")
			s.URL, s.Identity = "", nil
			s.Skip, s.MaxNodes, s.Update, s.Meta, s.UpdateStatus, s.PendingDisabled = nil, 0, nil, nil, nil, nil
			s.ImportRules, s.ImportRulesEnabled = nil, nil
		}
		if ws := normalizeNodeShape(&s.Node, sourceShapeName(s)); len(ws) > 0 {
			warns = append(warns, ws...)
		}

	case SourceKindFolder, SourceKindSubscription:
		// Папка/подписка: узловые поля Node заняты только kind/enabled/detour
		// (общий detour папки); tag у контейнера пуст.
		if s.Tag != "" {
			drop("tag")
			s.Tag = ""
		}
		if s.Origin != nil {
			drop("origin")
			s.Origin = nil
		}
		if len(s.Body) > 0 {
			drop("body")
			s.Body = nil
		}
		if len(s.Hops) > 0 {
			drop("hops")
			s.Hops = nil
		}
		if s.Group != nil {
			drop("group")
			s.Group = nil
		}
		if s.Kind == SourceKindFolder {
			if s.URL != "" || !s.Identity.IsEmpty() || len(s.Skip) > 0 || s.MaxNodes != 0 || s.Update != nil || s.Meta != nil || s.UpdateStatus != nil || len(s.PendingDisabled) > 0 || s.ImportRules != nil || s.ImportRulesEnabled != nil {
				drop("url/identity/skip/max_nodes/update/meta/update_status/pending_disabled/import_rules")
				s.URL, s.Identity = "", nil
				s.Skip, s.MaxNodes, s.Update, s.Meta, s.UpdateStatus, s.PendingDisabled = nil, 0, nil, nil, nil, nil
				s.ImportRules, s.ImportRulesEnabled = nil, nil
			}
		}
		for i := range s.Nodes {
			n := &s.Nodes[i]
			switch n.Kind {
			case SourceKindServer, SourceKindChain, SourceKindAuto, SourceKindUnsupported:
				if ws := normalizeNodeShape(n, fmt.Sprintf("%s/nodes[%d]", sourceShapeName(s), i)); len(ws) > 0 {
					warns = append(warns, ws...)
				}
			default:
				return warns, fmt.Errorf("state: source %s: node %q carries an unknown kind %q — the file comes from a newer schema, update the app", sourceShapeName(s), n.Tag, n.Kind)
			}
		}

	case SourceKindUnsupported:
		// Неразобранная запись живёт только внутри контейнера: её родил разбор
		// тела, а у корневого источника тела нет. В корне она бы ничего не
		// значила — и никакой fetch её оттуда не починил бы.
		return warns, fmt.Errorf("state: source %s: kind=unsupported is legal only inside a container", sourceShapeName(s))

	default:
		return warns, fmt.Errorf("state: source %s carries an unknown kind %q — the file comes from a newer schema, update the app", sourceShapeName(s), s.Kind)
	}
	return warns, nil
}

// chainBodyRemovedKeys — ключи тела цепочки, снятые из ядра (SPEC 165
// форка), которые лежат в body.
func chainBodyRemovedKeys(body json.RawMessage) []string {
	if len(body) == 0 {
		return nil
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(body, &keys) != nil {
		return nil
	}
	var out []string
	for _, k := range []string{"idle_timeout", "strip_evasion", "strip"} {
		if _, has := keys[k]; has {
			out = append(out, k)
		}
	}
	return out
}

// normalizeNodeShape — та же проверка формы на уровне Node (узловые kind'ы).
// Server без body здесь НЕ деградируется: подписка, которую ещё ни разу не
// обновляли, легально приезжает с пустыми nodes[] (warning отчёта сборки —
// не отказ загрузки).
func normalizeNodeShape(n *Node, name string) []string {
	var warns []string
	drop := func(field string) {
		warns = append(warns, fmt.Sprintf("node %s (kind=%s): field %q is not legal for this kind — dropped", name, n.Kind, field))
	}
	// Причина живёт только у неразобранной записи: у собравшегося узла ей
	// нечего объяснять, а показанная строкой «⚠ …» она соврала бы.
	if n.Kind != SourceKindUnsupported && n.Reason != "" {
		drop("reason")
		n.Reason = ""
	}
	switch n.Kind {
	case SourceKindServer:
		if len(n.Hops) > 0 {
			drop("hops")
			n.Hops = nil
		}
		if n.Group != nil {
			drop("group")
			n.Group = nil
		}
	case SourceKindChain:
		// Body у цепочки легален: там живут её настройки без позиций
		// (interrupt_exist_connections / rewrite) — см. комментарий у Node.Body.
		//
		// SPEC 189: idle_timeout, strip_evasion, strip сняты из ядра (SPEC 165
		// форка, контракт 1.1.184) — тело, сохранённое раньше или пришедшее
		// из бэкапа, переписывается без них, чтобы их не вернул экспорт.
		if removed := chainBodyRemovedKeys(n.Body); len(removed) > 0 {
			for _, k := range removed {
				warns = append(warns, fmt.Sprintf("node %s (kind=chain): body key %q is removed from the core — dropped", name, k))
			}
			n.Body = configtypes.ChainBody(configtypes.ChainFromBody(n.Body, nil))
		}
		if n.Detour != nil { // detour у Chain не существует (типом — SPEC Т2)
			drop("detour")
			n.Detour = nil
		}
		if n.HandshakeDetour != nil {
			drop("handshake_detour")
			n.HandshakeDetour = nil
		}
		if n.Group != nil {
			drop("group")
			n.Group = nil
		}
	case SourceKindAuto:
		if len(n.Body) > 0 {
			drop("body")
			n.Body = nil
		}
		if n.Detour != nil { // detour у Auto не существует (типом — SPEC Т2)
			drop("detour")
			n.Detour = nil
		}
		if n.HandshakeDetour != nil {
			drop("handshake_detour")
			n.HandshakeDetour = nil
		}
		if len(n.Hops) > 0 {
			drop("hops")
			n.Hops = nil
		}
		if n.Group == nil {
			warns = append(warns, fmt.Sprintf("node %s: kind=auto without group — the group is not emitted", name))
		}
	case SourceKindUnsupported:
		// Собирать из неразобранной записи нечего: тела, маршрута и состава у
		// неё не существует типом. Включённой она тоже не бывает — иначе
		// «включено» обещало бы узел в конфиге, которого нет.
		if len(n.Body) > 0 {
			drop("body")
			n.Body = nil
		}
		if n.Detour != nil {
			drop("detour")
			n.Detour = nil
		}
		if n.HandshakeDetour != nil {
			drop("handshake_detour")
			n.HandshakeDetour = nil
		}
		if len(n.Hops) > 0 {
			drop("hops")
			n.Hops = nil
		}
		if n.Group != nil {
			drop("group")
			n.Group = nil
		}
		if n.Enabled {
			drop("enabled")
			n.Enabled = false
		}
		if n.Origin == nil {
			// Исходник — единственное, что у такой записи есть. Без него узел
			// не рассказывает ни что это было, ни как это чинить.
			warns = append(warns, fmt.Sprintf("node %s: kind=unsupported without origin — the record source is lost", name))
		}
	}
	return warns
}

// sourceShapeName — адрес источника для текстов warning'ов.
func sourceShapeName(s *Source) string {
	if s.ID != "" {
		return s.ID
	}
	if s.Tag != "" {
		return s.Tag
	}
	if s.Name != "" {
		return s.Name
	}
	return "<unnamed>"
}

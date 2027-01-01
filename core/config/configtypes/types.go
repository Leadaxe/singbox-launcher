// Package configtypes contains shared data types for configuration parsing.
// Extracted to its own package to break the circular dependency between
// core/config and core/config/subscription: both packages import configtypes
// for shared types, while core/config can now safely import subscription.
package configtypes

import (
	"encoding/json"
	"fmt"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/constants"
)

// ParserConfigVersion is the current version of ParserConfig format
const ParserConfigVersion = 4

// canonicalGOOSName returns the canonical-case OS name used in our
// subscription request headers (`X-Device-OS`) and User-Agent.
//
// Form is `macOS` / `windows` / `linux` to match the Remnawave HWID docs
// (https://docs.rw/docs/features/hwid-device-limit/), which is the panel
// generation that actually parses these fields. Unknown GOOS (rare:
// `freebsd`, `netbsd`, …) falls through unchanged — better than masking
// it as "linux" and breaking eventual support if those builds ship.
func canonicalGOOSName(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	default:
		return goos
	}
}

// BuildSubscriptionUserAgent returns the User-Agent string sent on every
// subscription fetch. Format follows the de-facto product/version (platform)
// convention used by Mozilla / v2rayNG / hiddify and required by HWID-binding
// panels (Remnawave / Marzneshin) which reject unknown clients like our
// previous `SubscriptionParserClient` and return 0-byte bodies.
//
// Examples:
//
//	LxBox/1.1.4 (desktop; macOS)
//	LxBox/1.1.4 (desktop; windows)
//	LxBox/1.1.4 (desktop; linux)
//
// Product brand token is "LxBox" with a "desktop" variant tag (distinguishes
// from the Android LxBox build). The UA must NOT contain a bare "singbox" (no
// hyphen): some subscription panels (Remnawave/Marzban-style) route the
// response body by a substring match on the User-Agent, and a bare "singbox"
// is matched as a non-sing-box client — the panel then serves a full
// client-config JSON instead of the base64/URI subscription list the launcher
// can ingest. The regression test in useragent_test.go guards against it.
//
// See SPEC 061-F-N §"Request headers" §1.
func BuildSubscriptionUserAgent() string {
	ver := strings.TrimSpace(constants.AppVersion)
	ver = strings.TrimPrefix(ver, "v")
	if ver == "" {
		ver = "unknown"
	}
	return fmt.Sprintf("LxBox/%s (desktop; %s)", ver, canonicalGOOSName(runtime.GOOS))
}

// MaxNodesPerSubscription limits the maximum number of nodes parsed from a single subscription
// This prevents memory issues with very large subscriptions
const MaxNodesPerSubscription = 3000

// ParserConfig represents the configuration structure from @ParserConfig block
// Clean structure for version 4 (legacy versions are migrated automatically)
type ParserConfig struct {
	ParserConfig struct {
		Version   int           `json:"version,omitempty"`
		Proxies   []ProxySource `json:"proxies"`
		Outbounds []Direction   `json:"outbounds"`
		Parser    struct {
			Reload      string `json:"reload,omitempty"`       // Интервал автоматического обновления
			LastUpdated string `json:"last_updated,omitempty"` // Время последнего обновления (RFC3339, UTC)
		} `json:"parser,omitempty"`
	} `json:"ParserConfig"`

	// TailscaleRemoteStateDirRoot — корень каталогов состояния tailnet НА
	// МАШИНЕ-ИСПОЛНИТЕЛЕ (`<state_dir>/tailscale` её демона, SPEC 122), когда
	// сборка идёт для чужой машины. Пусто = своя машина, локальный корень.
	//
	// Поле сборочной проекции, не данные: не сериализуется и ставится только
	// разбором окна машины (ParseAndPreview по model.Target). Раньше корень жил
	// в глобале пакета config «с момента открытия окна», и с двумя открытыми
	// Конфигураторами (SPEC 178) последний открытый диктовал путь обоим.
	TailscaleRemoteStateDirRoot string `json:"-"`

	// BuildTarget — машина-исполнитель, когда сборка идёт для чужой машины
	// (SPEC 186). nil = своя машина: гейт узлов считает по локальному ядру,
	// `@vars` берутся из локального состояния. Поле сборочной проекции, как
	// TailscaleRemoteStateDirRoot: не сериализуется, ставится разбором окна
	// машины.
	BuildTarget *BuildTarget `json:"-"`
}

// BuildTarget — входы сборки узлов, которые принадлежат машине-цели, а не
// компьютеру лаунчера (SPEC 186).
type BuildTarget struct {
	// GOOS — ОС машины (платформенный гейт полей узла).
	GOOS string
	// CoreVersion — версия ядра машины из кэша паспорта её демона; пусто —
	// неизвестна, гейт по версии не применяется. Теги сборки её ядра паспорт
	// не несёт: гейт по тегу и проба цепочек для машины не применяются.
	CoreVersion string
}

// ProxySource represents a proxy subscription source
type ProxySource struct {
	// ID — ULID источника (state.Source.ID), провезённый в сборочную форму.
	//
	// SPEC 112-A: ссылка на узел адресуется парой «source_id + identity-тег»,
	// поэтому генератору нужно соответствие «источник в ParserConfig → ULID».
	// Поле деривное: канонический владелец — Connections.Sources; сюда его
	// кладут ToProxySourceV4 / syncLegacyFromConnections (прямая проекция;
	// обратного синка нет — SPEC 117).
	//
	// Пусто у конфигов, собранных не из состояния (тесты, ручной JSON) —
	// резолв ссылок обязан это переживать (глобальный поиск по тегу).
	ID string `json:"id,omitempty"`
	// Label — подпись источника (state.Source.Label), провезённая в сборочную
	// форму ТОЛЬКО ради текстов диагностики.
	//
	// SPEC 112-A требует, чтобы сообщение о непойманной ссылке называло обе
	// стороны человеческими именами: «в подписке "AL: Liberty" не нашлось узла
	// …». До этого у сборки на руках был лишь URL подписки, и предупреждение
	// приходилось читать по адресу — а подпись пользователь как раз и правит,
	// чтобы источник узнавать. Ни на что, кроме сообщений, поле не влияет:
	// именем узла остаётся тег (SPEC 112).
	Label string `json:"label,omitempty"`
	// ProviderAnnounce — сообщение провайдера (заголовок `announce`) из
	// метаданных последнего фетча, провезённое в сборочную форму ТОЛЬКО ради
	// текстов диагностики — ровно как Label.
	//
	// SPEC 115: когда подписка отдаёт ноль узлов, лучший диагноз обычно уже
	// написан самим провайдером («⚠️ Произошла ошибка при получении подписки»);
	// наши синтезированные причины идут после него. Без этого поля разбор о
	// сообщении не знает: метаданные живут в state.Source.Meta, а разбору
	// достаётся только сборочная форма.
	//
	// ГРАНИЦА ДОВЕРИЯ: чужой текст. Он показывается как ДАННЫЕ, не
	// интерпретируется и ни на что в сборке не влияет; длина ограничена при
	// заполнении (state.ProviderAnnounce.AnnounceMessage).
	ProviderAnnounce string              `json:"-"`
	Source           string              `json:"source,omitempty"`
	Connections      []string            `json:"connections,omitempty"`
	Skip             []map[string]string `json:"skip,omitempty"`
	TagPrefix        string              `json:"tag_prefix,omitempty"`  // Prefix to add to all node tags from this source
	TagPostfix       string              `json:"tag_postfix,omitempty"` // Postfix to add to all node tags from this source
	// Disabled: quick on/off toggle exposed in the wizard Sources list.
	// When true, the parser pipeline skips this source entirely (no fetch,
	// no parse, no nodes generated). The source stays in the file so the
	// user can re-enable it without re-entering its URL / skip rules / etc.
	Disabled bool `json:"disabled,omitempty"`
	// ConfigJSON: ручной sing-box outbound/endpoint объект.
	//
	// SPEC 118 W5: это ВХОД ПАРСЕРА, а не поле состояния — в каноне v7 тело
	// узла живёт в `Node.Body`. Заполняется только теми, кто зовёт парсер
	// напрямую: fetch-сервис, «Regen from raw» и превью фрагмента (SPEC §4.A).
	ConfigJSON json.RawMessage `json:"config_json,omitempty"`

	// Canonical — ГОТОВЫЕ узлы канона v7 (state.Source.nodes[] либо body
	// корневого узла), спроецированные для сборки (SPEC 118 W4).
	//
	// Конвейер сборки НЕ зовёт парсер тела: узлы уже материализованы (fetch
	// либо миграция), эмиссия идёт из body, тег-политика применяется на
	// эмиссии. nil бывает только у источника, которому нечего эмитить
	// (узел без тела) — такой источник в конфиг не едет.
	//
	// `json:"-"`: проекция сборки, на диск не едет.
	Canonical *CanonicalSource `json:"-"`

	// Chains — цепочки источника, СОБРАННЫЕ НА ЛЕТУ проходом 2
	// (config.ResolveCanonicalChainHops): по записи на каждый включённый
	// узел kind=chain — настройки маршрута из тела узла плюс позиции с уже
	// разрешёнными финальными тегами.
	//
	// Список, а не одно поле: у корневой цепочки запись одна, у папки — по
	// записи на каждую цепочку её состава. Одно поле на источник склеивало
	// две цепочки папки в один outbound — тег первой, позиции последней, а
	// вторая пропадала без предупреждения (NODE_LINK.md §9.3 п. 2).
	//
	// Хранением это не является: в состоянии цепочка лежит узлом
	// (`kind=chain`, body + hops []NodeLink). Поле существует потому, что
	// эмиттер цепочек (chain_generator.go) говорит формой ядра, а позиции
	// становятся известны только после загрузки всех источников.
	//
	// `json:"-"`: дериват сборки, на диск не едет.
	Chains []BuiltChain `json:"-"`

	// LocalGroups — группы ЗАМЕНЫ свёрнутой папки, развёрнутые проходом 0
	// (config.PrepareFolderReplaces).
	//
	// SPEC 118 W5: локальных Направлений источника в модели больше НЕТ —
	// пользователь их не заводит и в состоянии их не существует. Осталась
	// одна порождающая их сущность — `FolderReplace`, и она разворачивается
	// на каждой сборке заново. Поэтому поле build-only: писать эти записи
	// некуда, а читать их — только генератору селекторов.
	//
	// `json:"-"`: дериват сборки, на диск не едет.
	LocalGroups []Direction `json:"-"`
}

// CanonicalSource — проекция канонического источника v7 в сборочную форму
// (SPEC 118 W4, PLAN §4).
//
// Держит ровно то, что нужно эмиссии: готовые узлы, тег-политику папки и
// свёртку. Ссылки NodeLink уже здесь — их резолвит единый резолв
// (nodelink_resolve.go), а не частные поиски по тегам.
type CanonicalSource struct {
	// FolderID — ULID папки/подписки (адресат NodeLink.FolderID). Пусто у
	// корневого узла: его пространство тегов — корневое.
	FolderID string
	// IsContainer — источник является папкой/подпиской (у корневого узла
	// тег-политики нет, финальный тег = сырой).
	IsContainer bool
	// ContainerKind — вид контейнера: "folder" | "subscription" (значения
	// state.SourceKind). Сверяется со ссылкой члена группы на весь контейнер
	// (SPEC 201).
	ContainerKind string
	// TagPrefix / TagPostfix — тег-политика контейнера (переменные живут).
	TagPrefix  string
	TagPostfix string
	// Nodes — узлы в порядке модели.
	Nodes []CanonicalNode
	// FolderDetour — общий detour папки: применяется к Server-узлам БЕЗ
	// личного, пропуская Chain и Auto (features/directions.md §7).
	FolderDetour *NodeLink
	// Replace — свёртка папки; nil = папка развёрнута поузлово.
	Replace *FolderReplace
	// RelaysInDirections — предлагать ли служебные узлы (релеи BYPASS,
	// SPEC 120) в составе Направлений.
	//
	// Выключено по умолчанию: релей — дозвонщик внутри чужого маршрута, а не
	// «страна», которую выбирают. Флаг живёт здесь, а не только в UI, потому
	// что состав Направления собирается ДВАЖДЫ — пикером формы и сборкой
	// конфига по фильтрам, — и знать про служебность узла обязаны оба. Пока
	// его тут не было, галка правила лишь то, что человек видит в списке, а
	// Направление с фильтром `scheme` тихо забирало релеи и на сборке.
	//
	// Пула кандидатов это касается и только его: в outbounds релей едет
	// всегда (иначе detour владельца повис бы), позицией цепочки и целью
	// detour остаётся законным.
	RelaysInDirections bool
}

// NodeRecordFlags — поля ЗАПИСИ узла, видимые пресетам шаблона как
// `@node.<поле>` (TEMPLATE_LANG §6.6, контракт 1.1.126, D-134). Носитель —
// свой сервер в корне и член папки; у узла подписки записи нет, флаги всегда
// ложь. В состоянии и в бэкапе хранится только true (omitempty).
//
// Один тип на весь путь «состояние → эмиссия → кэш сборки → обход пресета»:
// новое поле записи добавляется сюда и в PresetNodeRecordFields, а не
// параллельной картой на каждом шаге. Поля Taildrop живут здесь же по тем же
// правилам хранения и слияния, но пресетам не видны и в Any не входят.
type NodeRecordFlags struct {
	// SkipTailscalePresets — пресет `tailscale` узел не обслуживает
	// (до 1.1.126 — `skip_presets`, читается терпимо; LxBox §578).
	SkipTailscalePresets bool `json:"skip_tailscale_presets,omitempty"`
	// AllowLocal — пир клиентского туннеля этого узла достаёт сервисы на
	// нашем туннельном адресе (пресет `tunnel-ingress`).
	AllowLocal bool `json:"allow_local,omitempty"`
	// AllowLan — пир видит наши частные сети.
	AllowLan bool `json:"allow_lan,omitempty"`
	// AllowGateway — пир ходит через нас куда угодно.
	AllowGateway bool `json:"allow_gateway,omitempty"`
	// OwnRoutes — в клиентский туннель этого узла идут только его собственные
	// сети: allowed_ips пиров WireGuard, маршруты и домены, присланные
	// сервером OpenVPN / OpenConnect (пресет `tunnel-routes`, контракт
	// 1.1.161, D-144). Работает на включение.
	OwnRoutes bool `json:"own_routes,omitempty"`
	// DisableTaildropCommands — не принимать буфер и ссылки от своих устройств
	// (контракт 1.1.159, SERVICE_FILES.md §5). В конфиг не идёт.
	DisableTaildropCommands bool `json:"disable_taildrop_commands,omitempty"`
	// DisableTaildropAutosave — не сохранять принятые файлы без вопроса
	// (контракт 1.1.159). В конфиг не идёт.
	DisableTaildropAutosave bool `json:"disable_taildrop_autosave,omitempty"`
	// WarpProfile — официальный формат у сервера WARP по WireGuard (контракт
	// 1.1.280). Три состояния: nil — человек не выбирал, действует тело; хранится
	// и false.
	WarpProfile *bool `json:"warp_profile,omitempty"`
	// DirectViaDetour — у узла Tailscale прямые соединения между устройствами идут
	// через его detour (контракт 1.1.306). Ключ ядра пишет сборка.
	DirectViaDetour bool `json:"direct_via_detour,omitempty"`
}

// Any — поднят хотя бы один флаг, видимый пресетам.
func (f NodeRecordFlags) Any() bool {
	return f.SkipTailscalePresets || f.AllowLocal || f.AllowLan || f.AllowGateway || f.OwnRoutes
}

// MergeTrue — слияние импорта: флаг из файла переносится, только если он
// true; отсутствие поля неотличимо от false и своё значение не сбрасывает.
// WarpProfile замещается любым значением файла, false тоже
// (BACKUP.md, норма поля записи).
func (f *NodeRecordFlags) MergeTrue(in NodeRecordFlags) {
	f.SkipTailscalePresets = f.SkipTailscalePresets || in.SkipTailscalePresets
	f.AllowLocal = f.AllowLocal || in.AllowLocal
	f.AllowLan = f.AllowLan || in.AllowLan
	f.AllowGateway = f.AllowGateway || in.AllowGateway
	f.OwnRoutes = f.OwnRoutes || in.OwnRoutes
	f.DisableTaildropCommands = f.DisableTaildropCommands || in.DisableTaildropCommands
	f.DisableTaildropAutosave = f.DisableTaildropAutosave || in.DisableTaildropAutosave
	f.DirectViaDetour = f.DirectViaDetour || in.DirectViaDetour
	if in.WarpProfile != nil {
		f.WarpProfile = in.WarpProfile
	}
}

// CanonicalNode — один готовый узел канона в сборочной форме.
type CanonicalNode struct {
	// Kind: "server" | "chain" | "auto" (значения state.SourceKind).
	Kind string
	// Tag — СЫРОЙ тег: идентичность в контейнере, вход тег-политики.
	Tag     string
	Enabled bool
	// RuleTag — имя от правила импорта подписки (SPEC 213): входит в
	// тег-политику вместо Tag; идентичность остаётся за Tag.
	RuleTag string
	// Body — готовый sing-box outbound, чист от tag/detour (server only).
	Body json.RawMessage
	// OriginRaw / OriginKind — происхождение записи (диагностика, {$label}).
	OriginRaw  string
	OriginKind string
	// Detour — личный detour узла (server only).
	Detour *NodeLink
	// HandshakeDetour — через кого открывается туннель узла (server only,
	// контракт 1.1.261): дальше трафик идёт напрямую. Цель недоступна — узел
	// в конфиг не идёт.
	HandshakeDetour *NodeLink
	// Hops — позиции цепочки, ближний первым (chain only).
	Hops []NodeLink
	// Group — провайдерская группа (auto only).
	Group *CanonicalAutoGroup
	// Service — узел служебный (релей BYPASS, SPEC 120): в конфиг идёт, в
	// пользовательский выбор — нет.
	Service bool
	// Record — поля записи узла (D-134); у узла подписки всегда нули.
	Record NodeRecordFlags
	// StateDirID — имя каталога tailnet из записи узла (контракт 1.1.160); у
	// узла подписки пусто.
	StateDirID string
	// Authored — тело авторское (контракт 1.1.87, PARSING_PRINCIPLES
	// §10.1). Считает state (state.Node.Authored): контейнер известен
	// только ему.
	Authored bool
}

// CanonicalAutoGroup — провайдерская группа канона в сборочной форме.
type CanonicalAutoGroup struct {
	// GroupType: "selector" | "urltest".
	GroupType string
	// Default — ссылка на член (selector only); nil — умолчания нет.
	Default *NodeLink
	Members []NodeLink
	// Options — опции группы (url/interval/tolerance/…), уже раскрытые из
	// AutoStrategy в форму sing-box.
	Options map[string]interface{}
}

// NodeLink — ссылка «через кого» в сборочной форме (зеркало state.NodeLink;
// state сюда импортировать нельзя — цикл).
type NodeLink struct {
	// Type — вид цели у ЧЛЕНА группы (SPEC 201): LinkTypeNode |
	// LinkTypeDirection | LinkTypeFolder | LinkTypeSubscription. У detour,
	// позиций цепочки и умолчания группы пуст.
	Type string `json:"type,omitempty"`
	// FolderID: "" → корневое пространство ФИНАЛЬНЫХ тегов.
	FolderID string `json:"folder_id,omitempty"`
	// Tag — сырой тег узла папки | финальный тег корня. У ссылки на весь
	// контейнер (folder, subscription) пуст.
	Tag string `json:"tag,omitempty"`
	// Filter — ТЕЛО регулярки по итоговому тегу узла (без учёта регистра) у
	// члена вида folder | subscription (контракт 1.1.201): после раскрытия
	// контейнера остаются совпавшие узлы. Пусто — весь контейнер. У других
	// видов и у detour, позиций цепочки, умолчания группы поля нет.
	Filter string `json:"filter,omitempty"`
	// Invert — «кроме совпавших»; имеет смысл только при непустом Filter.
	Invert bool `json:"invert,omitempty"`
}

// Виды цели члена группы (SPEC 201, контракт 1.1.191). Ссылка разрешается
// только среди сущностей своего вида: подмены по совпавшему имени нет.
const (
	// LinkTypeNode — один узел: сервер, эндпоинт, цепочка, другая группа; в
	// корне также тег свёртки и системный тег шаблона.
	LinkTypeNode = "node"
	// LinkTypeDirection — Направление или его двойник `<tag>-auto`.
	LinkTypeDirection = "direction"
	// LinkTypeFolder / LinkTypeSubscription — весь контейнер: его включённые
	// узлы на момент сборки. Адрес — FolderID, Tag пуст.
	LinkTypeFolder       = "folder"
	LinkTypeSubscription = "subscription"
)

// IsContainerLinkType — ссылка на весь контейнер, а не на один узел.
func IsContainerLinkType(t string) bool {
	return t == LinkTypeFolder || t == LinkTypeSubscription
}

// FolderReplace — свёртка папки в сборочной форме (зеркало
// state.FolderReplace).
type FolderReplace struct {
	// Mode: "manual" | "auto" | "both".
	Mode string
	// Tag — явный тег замены; both → двойник "<Tag>-auto".
	Tag string
	// Strategy — параметры авто-половины; nil при manual.
	Strategy *DirectionAuto
}

// Режимы FolderReplace (зеркало state.FolderReplace*).
const (
	FolderReplaceManual = "manual"
	FolderReplaceAuto   = "auto"
	FolderReplaceBoth   = "both"
)

// Sentinel ref values for Direction (SPEC 058-R-N STATE_AS_TEMPLATE_DIFF).
//
// Outbound entries в state.connections.outbounds[] делятся на два класса:
//   - **Direct (прямые):** self-contained body. `Ref` пустой (поле отсутствует в JSON).
//   - **Referenced (ссылочные):** body живёт в template или preset, в state только tag + ref.
//
// Для ссылочных entries `Ref` принимает одно из двух значений:
//   - `RefTemplate` — body из `template.parser_config.outbounds[tag]`.
//   - `<preset_id>` — body из `template.presets[id].outbounds` (mode=add).
//
// Update-level (`OutboundUpdate.Ref`) — `<preset_id>` для preset patch'ей либо
// `RefUser` для пользовательского field-level diff поверх referenced body.
//
// Validation: preset.id regex `^[a-z0-9_-]+$` не пересекается с этими константами
// (UPPERCASE + `#`) by construction — collision невозможна.
const (
	RefTemplate = "#TEMPLATE#" // только в state.outbounds[].ref — referenced template entry
	RefUser     = "#USER#"     // только в state.outbounds[].updates[].ref — user patch
)

// Direction represents an outbound selector configuration.
//
// **Origin class (SPEC 058-R-N):**
//   - `Ref == ""` (поле отсутствует) — direct entry, body inline в state. Full ownership.
//   - `Ref == RefTemplate` — referenced template entry. Body live из
//     `template.parser_config.outbounds[tag]`; body-поля в state НЕ хранятся
//     (omitempty). USER edit становится field-level diff в `Updates[]` с ref=RefUser.
//   - `Ref == "<preset_id>"` — referenced preset add entry. Body live из
//     `template.presets[id].outbounds` (mode=add). USER edit аналогично через USER patch.
//
// **Updates stack (SPEC 057-R-N):** стек patches от `preset.outbounds[mode=update]`
// + опциональный USER patch. Merged body для emit вычисляется через ResolveOutbound /
// MergeOutboundUpdatesInPlace (base + apply updates в order; USER patch всегда последний).
//
// **Required:** template-only flag — указывает что outbound обязателен и
// не должен быть полностью удалён (UI блокирует Del, но Edit + Reset OK).
// В state.json приходит из миграции wizard.required (legacy) → required.
// В template — `required: true` на уровне outbound.
type Direction struct {
	Tag              string                 `json:"tag"`
	Type             string                 `json:"type,omitempty"`
	Options          map[string]interface{} `json:"options,omitempty"`
	Filters          map[string]interface{} `json:"filters,omitempty"`
	AddOutbounds     []string               `json:"addOutbounds,omitempty"`
	PreferredDefault map[string]interface{} `json:"preferredDefault,omitempty"`
	Comment          string                 `json:"comment,omitempty"`
	Required         bool                   `json:"required,omitempty"` // template-only marker (см. RequiredOutboundTags)

	// SPEC 104: поля Направления.
	//
	// Отображаемого имени у Направления НЕТ — имя ровно одно, Tag
	// (контракт 0.9.0). Прежнее поле Label снято намеренно: на тег
	// ссылаются правила, и второе имя означало, что в списке видно одно,
	// а в выпадашке целей — другое. Переименование = смена Tag вместе со
	// ссылками. Не возвращать; у узлов и пресетов Label законен — там
	// ссылочного тега в паре нет.

	// Disabled — направление не материализуется и не предлагается целью
	// правил. Именно Disabled, а не Enabled: нулевое значение bool должно
	// означать «включено», иначе запись без явного ключа читалась бы
	// выключенной (на этом уже спотыкалась первая реализация каналов,
	// которой пришлось заводить собственный UnmarshalJSON).
	Disabled bool `json:"disabled,omitempty"`

	// Auto — параметры парного `<tag>-auto` (urltest по узлам направления).
	// nil = двойника нет. Сам двойник в состоянии НЕ хранится: он
	// разворачивается на сборке, чтобы имя и состав не разъезжались с
	// родителем.
	Auto *DirectionAuto `json:"auto,omitempty"`

	// PreferBlock — без иного выбора действует блокировка, а не прямой выход
	// (контракт 1.1.282). Значит что-то, только когда в Направлении есть оба
	// выхода, нет автогруппы и preferredDefault никого не поймал. Ставится при
	// создании Направления; у остальных поля нет, и ядро берёт первую опцию.
	PreferBlock bool `json:"prefer_block,omitempty"`

	// BlockDefaultTag — тег блокировки, который PreferBlock даёт умолчанием.
	// Живёт только во время сборки, как TwinTag.
	BlockDefaultTag string `json:"-"`

	// TwinOf / TwinTag — служебная связь Направления и его парной
	// urltest-группы (SPEC 104). Оба поля живут ТОЛЬКО во время сборки
	// (`json:"-"`): двойник разворачивается из Auto на каждом билде, и
	// хранить его в состоянии значило бы завести вторую сущность, которую
	// пришлось бы вручную держать синхронной с родителем.
	//
	// TwinOf непуст у самой auto-группы и указывает на родителя; TwinTag
	// непуст у родителя и указывает на группу.
	TwinOf  string `json:"-"`
	TwinTag string `json:"-"`

	// NoGroupMembers — запись НЕ принимает в состав групповые узлы
	// (selector/urltest из импортированного конфига).
	//
	// Живёт только во время сборки (`json:"-"`), как TwinOf/TwinTag. Причина
	// та же, что у твинов Направлений: авто-измеритель поверх чужой группы
	// мерил бы её текущий выбор, а не скорость сервера. Отдельный флаг, а не
	// переиспользование TwinOf: TwinOf меняет обработку записи в проходах
	// 1–3 целиком (исключение из пула, отказ от expose-кредита), а
	// авто-половина свёртки папки — самостоятельная локальная группа
	// (SPEC 118 W4, features/directions.md §5).
	NoGroupMembers bool `json:"-"`

	// SPEC 057/058-R-N: preset/template binding.
	Ref     string           `json:"ref,omitempty"`     // "" (direct) | "#TEMPLATE#" | "<preset_id>"
	Updates []OutboundUpdate `json:"updates,omitempty"` // стек patches: preset patches в rule order + опц. USER patch (всегда последний)
}

// Режимы автовыбора в `DirectionAuto.Mode` (SPEC 195, контракт 1.1.190;
// решение владельца 30.11.2026 — «как в ядре + hold»).
//
// Пусто = AutoModeFastest (умолчание ядра; в состояние не пишется, mode в
// конфиг не идёт — группа остаётся апстримным urltest).
//   - fastest  — самый быстрый с допуском tolerance;
//   - balancer — соединения по пулу из N лучших (`balancer{}`);
//   - hold     — держать узел до отказа, потом самый быстрый; в конфиг —
//     `"mode": "fastest", "tolerance": false`;
//   - failover — первый живой по порядку списка с возвратом наверх
//     (ядро lx.40, SPEC 168 форка).
//
// Прежние значения состояния (до state v10 / lx_backup 4) — LegacyAutoMode*:
// least_test → fastest, round_robin → balancer, failover → hold
// (MigrateLegacyAutoMode). Старый `failover` значил «держать», поэтому
// читать его как новый нельзя — их различает версия формата.
const (
	AutoModeFastest  = "fastest"
	AutoModeBalancer = "balancer"
	AutoModeHold     = "hold"
	AutoModeFailover = "failover"
)

// Значения `auto.mode` старых форматов (state ≤ v9, lx_backup ≤ 3).
const (
	LegacyAutoModeLeastTest  = "least_test"
	LegacyAutoModeRoundRobin = "round_robin"
	LegacyAutoModeFailover   = "failover" // = hold
)

// Имена режимов urltest в config.json ядра с lx.40 (SPEC 168 форка).
const (
	CoreGroupModeFastest  = "fastest"
	CoreGroupModeBalancer = "balancer"
	CoreGroupModeFailover = "failover"
)

// MigrateLegacyAutoMode — значение старого формата → новое. Пустое и
// незнакомое возвращаются как есть.
func MigrateLegacyAutoMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case LegacyAutoModeLeastTest:
		return ""
	case LegacyAutoModeRoundRobin:
		return AutoModeBalancer
	case LegacyAutoModeFailover:
		return AutoModeHold
	}
	return mode
}

// NormalizeAutoMode — значение нового формата к форме хранения: fastest
// пишется отсутствием ключа. Однозначные старые имена (least_test,
// round_robin) терпятся — у них нет второго смысла; `failover` остаётся
// новым (по порядку).
func NormalizeAutoMode(mode string) string {
	switch m := strings.TrimSpace(mode); m {
	case AutoModeFastest, LegacyAutoModeLeastTest:
		return ""
	case LegacyAutoModeRoundRobin:
		return AutoModeBalancer
	default:
		return m
	}
}

// ApplyAutoModeOptions дописывает в опции urltest-группы режим автовыбора —
// одно правило для двойника Направления, авто-свёртки и узла-группы
// `kind: auto` (SPEC 195, SPEC 201).
//
// SPEC 088: balancer — тот же wire-тип urltest плюс `mode` и `balancer{}`.
// При fastest не пишется ничего: конфиг остаётся бит-в-бит апстримным.
// SPEC 195 (ядро lx.40, SPEC 168 форка): имена режимов в конфиге — fastest /
// balancer / failover; ядру старше lx.40 их понижает
// nodeflow.GateGroupModesForCore. `tolerance` ядро читает только в fastest —
// у balancer и упорядоченного failover ключ снимается, иначе предупреждение
// на старте.
func ApplyAutoModeOptions(options map[string]interface{}, a *DirectionAuto) {
	if options == nil || a == nil {
		return
	}
	switch NormalizeAutoMode(a.Mode) {
	case AutoModeHold:
		// «Держать до отказа» = fastest без переключений по скорости.
		options["mode"] = CoreGroupModeFastest
		options["tolerance"] = false
	case AutoModeFailover:
		options["mode"] = CoreGroupModeFailover
		delete(options, "tolerance")
	case AutoModeBalancer:
		options["mode"] = CoreGroupModeBalancer
		delete(options, "tolerance")
		sticky := a.StickyHash
		if len(sticky) == 0 {
			// Контракт ядра: пустой список неотличим от отсутствия поля и
			// схлопывается в умолчание ядра (до 1.14.10-lx.58 ["process","domain"],
			// с lx.58 и 1.15.0-lx.1-rc.7 — по сайту). Чтобы ВЫКЛЮЧИТЬ
			// липкость, нужен sentinel ["none"].
			sticky = []string{"none"}
		}
		balancer := map[string]interface{}{
			"pool":        a.Pool,
			"sticky_hash": sticky,
		}
		if v := a.PoolTolerance.Value(); v != nil {
			balancer["pool_tolerance"] = v
		} else {
			balancer["pool_tolerance"] = 0
		}
		options["balancer"] = balancer
	}
}

// DirectionAuto — параметры парной urltest-группы направления.
//
// Пустые поля означают «берём из шаблона» (`group_templates.auto.options`),
// а не «ноль»: подстановка @urltest_* — задача движка шаблонов, и дублировать
// её значениями по умолчанию здесь значило бы завести вторую реализацию.
type DirectionAuto struct {
	Mode        string `json:"mode,omitempty"` // "" (= fastest) | balancer | hold | failover
	URL         string `json:"url,omitempty"`
	Interval    string `json:"interval,omitempty"`
	IdleTimeout string `json:"idle_timeout,omitempty"`

	// Tolerance — число миллисекунд ЛИБО ссылка на переменную шаблона
	// ("@urltest_tolerance"): подстановка идёт после разворачивания
	// двойника, и до неё здесь лежит строка. Поэтому json.RawMessage, а не
	// int — иначе шаблон с `auto` просто не читался бы.
	// Указатель по той же причине, что PoolTolerance ниже.
	Tolerance *TemplateInt `json:"tolerance,omitempty"`

	// InterruptExistConnections — рвать ли живые соединения при смене лидера.
	// Указатель, потому что здесь важна ТРЁХЗНАЧНОСТЬ: nil = «шаблон решает»,
	// false = «пользователь выключил явно». Обычный bool не отличил бы
	// осознанное выключение от отсутствия настройки и всегда перебивал бы
	// шаблон.
	InterruptExistConnections *bool `json:"interrupt_exist_connections,omitempty"`

	// Поля пула (только Mode == balancer, SPEC 088).
	Pool int `json:"pool,omitempty"`
	// Указатель, а не значение: `omitempty` на СТРУКТУРЕ Go не действует —
	// опускаются только нулевые скаляры, — и пустой TemplateInt уезжал в
	// патч как `"pool_tolerance": null`, читаясь как правка, которой
	// пользователь не делал. У указателя omitempty работает.
	PoolTolerance *TemplateInt `json:"pool_tolerance,omitempty"`
	StickyHash    []string     `json:"sticky_hash,omitempty"`
}

// Умолчания автовыбора новой группы — одни у форм и у Debug API. Имена —
// переменные шаблона: поле, которого человек не трогал, берёт значение из Settings.
const (
	AutoVarURL       = "urltest_url"
	AutoVarInterval  = "urltest_interval"
	AutoVarTolerance = "urltest_tolerance"
	// DefaultAutoPool — размер пула balancer.
	DefaultAutoPool = 3
)

// DefaultAutoStickyHash — липкость новой группы: программа и сайт, а без сайта
// программа или адрес («domain+» формы), как в L×Box.
func DefaultAutoStickyHash() []string {
	return []string{"process", "base_domain|process|dest_ip"}
}

// MergeStickyHash собирает balancer.sticky_hash из галок формы и сохраняет то,
// чего форма не показывает. shown — компоненты, у которых есть галка; checked
// говорит, отмечена ли она. Элементы original вне shown (компонент, которого
// форма не знает, например base_domain ядра lx.58, или цепочка «a|b») остаются
// на своих местах как есть и уходят ядру; сентинел "none" не переносится — его
// заново ставит эмит, когда список пуст. Отмеченные галки, которых в original
// не было, дописываются в конце в порядке shown. Пустой итог — nil.
func MergeStickyHash(original, shown []string, checked func(string) bool) []string {
	isShown := make(map[string]bool, len(shown))
	for _, k := range shown {
		isShown[k] = true
	}
	var out []string
	seen := make(map[string]bool, len(original)+len(shown))
	for _, e := range original {
		if e == "" || e == "none" || seen[e] {
			continue
		}
		if isShown[e] && !checked(e) {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	for _, k := range shown {
		if !seen[k] && checked(k) {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// Clone — глубокая копия (SPEC 118, хвост ревью W1): указатели
// Tolerance/PoolTolerance/InterruptExistConnections и слайс StickyHash не
// разделяются с оригиналом — рабочие буферы форм и материализация миграции
// обязаны владеть своими экземплярами. Без slices./maps. (go1.20-гард).
func (a *DirectionAuto) Clone() *DirectionAuto {
	if a == nil {
		return nil
	}
	c := *a
	c.Tolerance = a.Tolerance.Clone()
	c.PoolTolerance = a.PoolTolerance.Clone()
	if a.InterruptExistConnections != nil {
		b := *a.InterruptExistConnections
		c.InterruptExistConnections = &b
	}
	c.StickyHash = append([]string(nil), a.StickyHash...)
	return &c
}

// TemplateInt — целое число ЛИБО ссылка на переменную шаблона ("@name").
//
// Нужен там, где значение приходит из шаблона до подстановки переменных:
// в JSON это либо 100, либо "@urltest_tolerance", и обычный int спотыкается
// о вторую форму. Пустое значение означает «не задано».
type TemplateInt struct {
	raw json.RawMessage
}

// Clone — независимая копия (SPEC 118, хвост ревью W1): raw — слайс, и
// копия структуры по значению разделяла бы backing-массив с оригиналом;
// deep-copy рабочих буферов форм обязана владеть своими байтами.
func (t *TemplateInt) Clone() *TemplateInt {
	if t == nil {
		return nil
	}
	return &TemplateInt{raw: append(json.RawMessage(nil), t.raw...)}
}

// NewTemplateInt — значение из числа (форма редактора).
func NewTemplateInt(v int) *TemplateInt {
	if v == 0 {
		return nil
	}
	return &TemplateInt{raw: json.RawMessage(strconv.Itoa(v))}
}

// NewTemplateVar — значение-ссылка на переменную ("@urltest_tolerance").
func NewTemplateVar(name string) *TemplateInt {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	// Ссылка на переменную обязана нести «@»: без неё подстановка видит
	// обычную строку и оставляет её в конфиге как есть, а ядро бракует
	// «urltest_tolerance» на месте числа. Принимаем имя в любом виде —
	// вызывающие передают и «@urltest_tolerance», и «urltest_tolerance».
	// Голая «@» без имени — ссылка в никуда: подставлять нечего, а в конфиг
	// уехало бы «@». Пустое значение честнее: поле просто опустится.
	if strings.TrimPrefix(name, "@") == "" {
		return nil
	}
	if !strings.HasPrefix(name, "@") {
		name = "@" + name
	}
	quoted, err := json.Marshal(name)
	if err != nil {
		return nil
	}
	return &TemplateInt{raw: quoted}
}

// IsZero — значение не задано (поле опускается при сериализации).
func (t *TemplateInt) IsZero() bool { return t == nil || len(t.raw) == 0 }

// Int возвращает число; ok == false для ссылки на переменную или пустого
// значения. Вызывающий обязан различать: подставлять переменную здесь
// значило бы завести вторую реализацию движка шаблонов.
func (t *TemplateInt) Int() (int, bool) {
	if t == nil || len(t.raw) == 0 {
		return 0, false
	}
	var n int
	if err := json.Unmarshal(t.raw, &n); err != nil {
		return 0, false
	}
	return n, true
}

// Value возвращает значение как оно уедет в конфиг: число или строка-ссылка.
func (t *TemplateInt) Value() interface{} {
	if t == nil || len(t.raw) == 0 {
		return nil
	}
	var v interface{}
	if err := json.Unmarshal(t.raw, &v); err != nil {
		return nil
	}
	return v
}

func (t *TemplateInt) MarshalJSON() ([]byte, error) {
	if t == nil || len(t.raw) == 0 {
		return []byte("null"), nil
	}
	return t.raw, nil
}

func (t *TemplateInt) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		t.raw = nil
		return nil
	}
	t.raw = append(json.RawMessage(nil), data...)
	return nil
}

// AutoTag — тег парной urltest-группы направления.
//
// Формула зеркалит `group_templates.magic_nodes.auto.tpl`
// (`{parent_tag}-auto`) и LxBox `Channel.autoTag`; менять её нельзя — на
// совпадении держится поиск двойников в фильтрах и сортировках.
func (d Direction) AutoTag() string {
	if d.Tag == "" {
		return ""
	}
	return d.Tag + "-auto"
}

// DisplayName — имя для интерфейса. У Направления оно одно — Tag
// (контракт 0.9.0); метод оставлен точкой смысла «как показать
// Направление», чтобы вызовы не разъезжались по прямым d.Tag.
func (d Direction) DisplayName() string {
	return d.Tag
}

// IsEnabled — участвует ли направление в сборке и предлагается ли целью
// правил.
func (d Direction) IsEnabled() bool { return !d.Disabled }

// OutboundUpdate — одна запись в стеке `Direction.Updates` (SPEC 057/058-R-N).
//
// `Ref` принимает:
//   - `<preset_id>` — patch от активного preset'а (mode=update). Stale → drop через sync.
//   - `RefUser` — пользовательский field-level diff от merged_base. Один на outbound,
//     replace при каждом Save, всегда последний в order.
//
// Merged body вычисляется через ResolveOutbound:
// `merged = base; for each u in Updates: merged = applyOutboundUpdatePatch(merged, u.Patch)`.
type OutboundUpdate struct {
	Ref   string                 `json:"ref"`   // <preset_id> | RefUser
	Patch map[string]interface{} `json:"patch"` // patch fields (filters, options, addOutbounds, ...)

	// Explicit — патч записан формой ОСОЗНАННО: пользователь стёр поле, и
	// пустое значение здесь означает «убрать», а не «правки нет».
	//
	// Нужен, чтобы отличить очистку от артефакта. До SPEC 058 форма
	// отдавала пустыми поля, которых пользователь не трогал, и такой патч
	// затирал пресетные значения (russian → `!/(🇷🇺)/i` на proxy-out
	// выпускал российский трафик через российский узел). Оба рубежа защиты
	// судили по признаку «значение пустое» — и заодно съедали ЗАКОННУЮ
	// очистку: убранное умолчание не сохранялось, форма показывала
	// шаблонное значение снова.
	//
	// Различить по содержимому патча нельзя — оно у обоих случаев
	// одинаковое. Различает происхождение: этот флаг ставит только сегодняшняя
	// форма, а legacy-патчи его не имеют и чистятся как прежде.
	//
	// Ключ options со значением null в таком патче — удалённый человеком.
	// Такой патч без полей у собственной записи — MarkOwnBody.
	//
	// omitempty: патчи без очистки поля пишутся как раньше, байт-в-байт.
	Explicit bool `json:"explicit,omitempty"`
}

// IsReferenced возвращает true если entry — referenced (#TEMPLATE# или preset_id),
// false для direct (пустой Ref). Body для referenced live из template/preset.
func (oc *Direction) IsReferenced() bool {
	return oc.Ref != ""
}

// IsTemplateRef возвращает true если entry ссылается на template global outbound.
func (oc *Direction) IsTemplateRef() bool {
	return oc.Ref == RefTemplate
}

// IsPresetRef возвращает true если entry ссылается на preset add outbound.
func (oc *Direction) IsPresetRef() bool {
	return oc.Ref != "" && oc.Ref != RefTemplate
}

// HasOwnBody — собственная запись говорит о своём теле: в ней есть хоть одно
// поле или осознанная правка. Без этого {tag, type} — одно имя: так лаунчер до
// v1.6.0 писал в бэкап ссылочное Направление, и пустое там значит «не задано».
func (d *Direction) HasOwnBody() bool {
	return !d.bodyEmpty() || d.IsSetEmpty()
}

// bodyEmpty — в записи нет ни одного поля тела, кроме type и comment.
func (d *Direction) bodyEmpty() bool {
	return len(d.Filters) == 0 && len(d.AddOutbounds) == 0 && len(d.Options) == 0 && len(d.PreferredDefault) == 0 && d.Auto == nil
}

// IsSetEmpty — собственная запись без единого поля задана такой человеком:
// ничего из пресета, options тоже, она не берёт.
func (d *Direction) IsSetEmpty() bool {
	if !d.bodyEmpty() {
		return false
	}
	for _, u := range d.Updates {
		if u.Ref == RefUser && u.Explicit {
			return true
		}
	}
	return false
}

// MarkOwnBody отмечает собственную запись без единого поля как заданную такой:
// все узлы, без включений. Отметка — осознанная правка без полей: на тело она не
// действует, а включённый пресет с этим тегом не примет запись за одно имя.
func (d *Direction) MarkOwnBody() {
	if d.Ref == "" && !d.HasOwnBody() {
		d.Updates = append(append([]OutboundUpdate(nil), d.Updates...), OutboundUpdate{Ref: RefUser, Patch: map[string]interface{}{}, Explicit: true})
	}
}

// UnsetSourceIndex means SourceIndex was not assigned; exclude_from_global must not apply.
const UnsetSourceIndex = -1

// Входы узла (ParsedNode.Source) — имена из секции `sources` схем реестра.
//
// Их читают правила значений, которым важно, КТО сочинил значение: тело в
// форме ядра (NodeSourceSingbox) написано человеком или подпиской напрямую,
// остальное собрал маппер из ссылки, .conf или профиля. Список намеренно
// повторяет словарь реестра, а не заводит свой: правило пишется в контракте
// именами оттуда, и второй словарь разъехался бы с первым.
const (
	NodeSourceURI     = "uri"
	NodeSourceSingbox = "singbox"
	NodeSourceXray    = "xray"
	NodeSourceWGConf  = "wgconf"
	NodeSourceAmnezia = "amnezia"
	NodeSourceOvpn    = "ovpn"
	// NodeSourceOther — вход, которому правила по входу не делают
	// исключений (контракт 1.1.87, PARSING_PRINCIPLES §10.4): sing-box JSON
	// узла подписки. Вход `singbox` получает ТОЛЬКО авторское тело (свой
	// сервер или член папки с голым телом узла в источнике).
	NodeSourceOther = "other"
)

// SchemeGroup marks a ParsedNode that is an outbound group (selector/urltest)
// imported from a sing-box config (SPEC 094 A5).
//
// Such a node is an ORDINARY entry in the subscription's node list with no
// privileges: it does not appear in the wizard's Outbounds tab, routing rules
// never reference it, and the user does not configure its membership. That tab
// stays reserved for the launcher's own channels, which do drive routing.
//
// For sing-box it emits as a real selector/urltest inside the outbounds array;
// for the launcher it is just another node the user can pick.
const SchemeGroup = "group"

// GroupMembersKey is the ParsedNode.Outbound field holding the group's member
// tags. Mirrors sing-box's own "outbounds" field on selector/urltest.
const GroupMembersKey = "outbounds"

// ParsedJump is an optional first hop for Xray dialerProxy → sing-box detour (SOCKS, VLESS, …).
// Scheme empty means "socks" (backward compatibility). Flow is set for vless hops.
type ParsedJump struct {
	Tag      string
	Scheme   string // socks, vless, …
	Server   string
	Port     int
	Flow     string
	Outbound map[string]interface{}
}

// ParsedNode represents a parsed proxy node with all extracted information.
// It contains protocol-specific fields (Flow, etc.) and the generated
// outbound configuration ready for JSON serialization.
type ParsedNode struct {
	// BuildTarget — машина-цель сборки (SPEC 186); nil = своя машина. Ставит
	// генератор перед эмиссией: полевой гейт ядра считает по ней.
	BuildTarget *BuildTarget `json:"-"`

	Tag      string
	Scheme   string
	Server   string
	Port     int
	Flow     string
	Label    string
	Comment  string
	Query    url.Values
	Outbound map[string]interface{}
	// Jump is set when the subscription node uses a chain (e.g. Xray dialerProxy → SOCKS before main outbound).
	//
	// Deprecated (SPEC 094 B1): holds only the first hop. Use Chain, which
	// carries the full path. Jump stays in sync with Chain[0] so existing
	// readers and state.json files written before SPEC 094 keep working.
	Jump *ParsedJump
	// Source — ВХОД, которым узел приехал: имя из секции `sources` схемы
	// реестра (nodeflow.SourceURI / SourceSingbox / …). Пусто = вход не
	// назван.
	//
	// Нужен правилам значений, которые различают, КТО сочинил значение.
	// Сегодня такое правило одно — потолок MTU у AmneziaWG: тело в форме
	// ядра (`singbox`) писал человек или подписка напрямую, и переписывать
	// его молча лаунчер не вправе (он предупреждает), а значение из ссылки
	// или .conf собрал генератор провайдера, и там правило работает заменой
	// (решение владельца 18.09.2026).
	//
	// Поле обязано совпадать с Origin.Kind сохранённого узла: пересчёт кодов
	// на загрузке state идёт по origin, и разъехавшаяся пара означала бы, что
	// узел меняет правила после перезапуска.
	Source string
	// SourceTag is the node's tag exactly as it appeared in an imported
	// sing-box config, before prefix/mask/uniquification (SPEC 094 A5).
	//
	// Imported selector/urltest groups list their members by that original
	// tag, so rebinding them to the final tags needs this untouched copy.
	// Empty for nodes that did not come from a sing-box config.
	SourceTag string
	// IdentityTag — идентичность узла (SPEC 112): сырой провайдерский тег,
	// уникализированный В ПРЕДЕЛАХ ИСТОЧНИКА, снятый ДО применения
	// tag_prefix / tag_postfix / tag_mask.
	//
	// Именно она держит идентичность узла (SPEC 112) и
	// принадлежность узла между элементами Xray-массива. Содержимое узла
	// (server, port, ключи, SNI, транспорт) в идентичность НЕ входит:
	// провайдер вправе поменять сервер под тем же именем — это тот же узел.
	//
	// Пустая строка = «идентичности нет» (узел собран не парсером источника):
	// вызывающий обязан считать это отсутствием, а не общим ключом "".
	IdentityTag string
	// Service — узел служебный: приехал довеском чужой записи (релей
	// BYPASS, SPEC 120). Несётся до потребителей эмиссии, чтобы список
	// показал его шестерёнкой, а выбор Направлений не предлагал.
	// В конфиг попадает как всякий другой — detour на него иначе повис бы.
	Service bool
	// Record — поля записи узла (skip_tailscale_presets, allow_*; D-134),
	// которые пресеты с for_each_node* читают как @node.<поле>.
	Record NodeRecordFlags
	// StateDirID — имя каталога tailnet из записи узла (контракт 1.1.160); у
	// узла подписки пусто.
	StateDirID string
	// Chain is the ordered detour path from the nearest hop outwards
	// (SPEC 094 B1). Empty means the node dials directly.
	//
	// A node reaches its server through Chain[0] → Chain[1] → … → node, i.e.
	// the emitted outbound carries detour=Chain[0].Tag, and each hop carries
	// detour of the next one. Depth is capped at 8 hops.
	Chain []*ParsedNode
	// SourceIndex is the index into ParserConfig.proxies for this node; UnsetSourceIndex if unknown.
	SourceIndex int
	// EmitRaw marks a node built from a manual config_json (ProxySource.
	// ConfigJSON): the generator serializes Outbound as-is (tag/detour
	// restamped) instead of reassembling fields through the per-scheme
	// emitter — the whole point is carrying types and fields the emitter
	// does not know about.
	EmitRaw bool
	// Authored — тело АВТОРСКОЕ (контракт 1.1.87, PARSING_PRINCIPLES §10.1):
	// свой сервер в корне или член папки, не группа, источник — голое тело
	// узла sing-box (`singbox_outbound`). Реестр на таком теле сообщает, но
	// правит только жёсткими правилами (nodeflow.Decide).
	Authored bool
	// EmitBody — ГОТОВОЕ тело узла из канона v7 (state.Node.Body): сборка
	// эмитит его как есть, только возвращая на места ключи tag и detour
	// (SPEC 118 W4, Т5 «сборка не читает тел подписок и не зовёт парсеры»).
	//
	// Порядок ключей внутри сохраняется байт-в-байт — это и есть то, что
	// эмиттер лаунчера написал в момент материализации; поэтому эмиссия из
	// nodes[] совпадает со старым движком, парсившим тело на каждой сборке.
	//
	// Приоритетнее EmitRaw и per-scheme-ветки: непусто → узел эмитится
	// отсюда. Outbound при этом ЗАПОЛНЕН (разбор тела в map) — его читают
	// фильтры Направлений, санитайзер и проверки цепочек.
	EmitBody json.RawMessage
	// ImportConfig — номер конфига в массиве вставленных sing-box конфигов: теги
	// detour и handshake_detour принадлежат своему конфигу.
	ImportConfig int
	// CanonicalDetour — личный detour узла из канона v7 (NodeLink).
	// Резолвится единым резолвом на проходе 2; в body не запекается.
	CanonicalDetour *NodeLink
	// CanonicalHandshakeDetour — ссылка handshake_detour записи узла; тем же
	// резолвом и на тех же условиях, что CanonicalDetour.
	CanonicalHandshakeDetour *NodeLink
	// HandshakePath — теги, через которые идёт открытие туннеля; пишет резолв
	// ссылок вместе с handshake_detour.
	HandshakePath []string
	// CanonicalLink — та же идентичность, но у КАЖДОГО узла канона, а не
	// только у носителя секций (SPEC 132).
	//
	// Нужна обратному пути «финальный тег из ошибки ядра → узел состояния»:
	// ядро называет тег собранного конфига, а выключать надо запись в
	// state.json, адресуемую {FolderID, СЫРОЙ тег}. Пересчитать этот путь
	// снаружи нельзя — тег-политика с переменными ({$num}) раскрывается
	// только здесь, а глобальную уникализацию (суффикс при столкновении)
	// знает только эмиссия.
	//
	// Пустой Tag = узел собран не из канона (служебная запись, WARP): такой
	// тег узлу не сопоставляется, и страховка на него не действует
	// (PARSING_PRINCIPLES §9.3).
	CanonicalLink NodeLink
	// CanonicalGroupMembers / CanonicalGroupDefault — состав провайдерской
	// Auto-группы канона и её умолчание по ссылкам NodeLink. Резолв на
	// проходе 2 переписывает их в финальные теги членов.
	CanonicalGroupMembers []NodeLink
	CanonicalGroupDefault *NodeLink
	// Warnings — записи деградаций, применённых к узлу при разборе
	// (SPEC 103 фаза 2, расширены путём и значением в SPEC 131 W2b).
	// Словарь кодов — contract/registry/warnings.json.
	//
	// До этого деградация уходила только в debuglog: пользователь видел
	// «нода есть», но не знал, что у неё срезали обфускацию или заменили
	// отпечаток. Коды позволяют показать это в UI и сверять поведение
	// обоих приложений по общему корпусу, а не по тексту лога.
	//
	// Порядок = порядок вызовов AddWarning/AddFieldWarning (PARSING_PRINCIPLES §6, Л14):
	// сортировать его при записи в state нельзя — сверка с корпусом идёт по
	// последовательности слоёв разбора. Дубли по паре (Code, Path) не
	// хранятся: запись отвечает на вопрос «что случилось с этим полем», а не
	// «сколько раз».
	Warnings []Warning
}

// AddWarning помечает узел кодом деградации уровня узла (Path пуст),
// не создавая дублей.
func (n *ParsedNode) AddWarning(code string) {
	n.addWarning(Warning{Code: code})
}

// AddWarningWithParams — код уровня узла с подстановками для текста
// (`{query_name}` у ech_ignored): сам код о поле в теле не говорит, но
// пользователю надо назвать ПАРАМЕТР ССЫЛКИ, из-за которого он появился.
func (n *ParsedNode) AddWarningWithParams(code string, params map[string]string) {
	n.addWarning(Warning{Code: code, Params: params})
}

// AddSourceWarning — код, который называет ИМЯ ИСТОЧНИКА: параметр ссылки,
// ключ `.conf`, поле JSON-элемента (`uri_param_unknown` и родня).
//
// Отличие от AddFieldWarning ровно в предмете пути: там путь в ТЕЛЕ
// sing-box (`tls.reality.short_id`), здесь — имя во ВХОДЕ, тела не
// достигшее. Дедуп идёт по паре (Code, Path), поэтому путь тут
// обязателен: без него ссылка с двумя незнакомыми параметрами оставила бы
// один код, и про второй человек не узнал бы.
func (n *ParsedNode) AddSourceWarning(code, path string, params map[string]string) {
	n.addWarning(Warning{Code: code, Path: path, Params: params})
}

// AddFieldWarning помечает узел кодом деградации уровня поля: путь в теле
// sing-box (`tls.reality.short_id`) и исходное значение до деградации,
// обрезанное до WarningValueMax (PARSING_PRINCIPLES §6).
//
// Маскировать секреты здесь нечем: реестр протоколов (какие поля объявлены
// `secret: true`) читает санитайзер — он и подменяет значение на "***".
// Парсеры зовут этот метод на полях, значение которых и так уходит в warning
// как мусор.
func (n *ParsedNode) AddFieldWarning(code, path, value string) {
	n.addWarning(Warning{Code: code, Path: path, Value: TruncateWarningValue(value)})
}

// addWarning — общая запись с дедупом по паре (Code, Path).
//
// Дедуп именно по паре, а не по коду: один и тот же код законно возникает на
// разных полях узла (например неизвестный ключ в tls и в transport), и
// дедуп по коду потерял бы второе место.
func (n *ParsedNode) addWarning(w Warning) {
	if n == nil || w.Code == "" {
		return
	}
	for _, existing := range n.Warnings {
		if existing.Code == w.Code && existing.Path == w.Path {
			return
		}
	}
	n.Warnings = append(n.Warnings, w)
}

// HasWarning — узлу проставлен код деградации (на любом поле).
func (n *ParsedNode) HasWarning(code string) bool {
	if n == nil {
		return false
	}
	for _, w := range n.Warnings {
		if w.Code == code {
			return true
		}
	}
	return false
}

// Warning — запись деградации узла (PARSING_PRINCIPLES §6, контракт 1.1.0, SPEC 131):
// код из contract/registry/warnings.json плюс путь поля в теле sing-box
// (`tls.reality.short_id`), исходное значение (≤64 символов; у secret-полей
// реестра — "***") и подстановки шаблона text_* кода. Path пуст у кодов
// уровня узла. Тип общий для санитайзера (core/config/nodeflow), парсеров и
// материализации; в state он копируется в state.NodeWarning (state не
// импортирует config).
type Warning struct {
	Code   string            `json:"code"`
	Path   string            `json:"path,omitempty"`
	Value  string            `json:"value,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	// Applied — применено ли правило к телу (контракт 1.1.87,
	// PARSING_PRINCIPLES §10). nil = true; false — тело авторское, правило
	// мягкое, тело НЕ изменено. Пишется только false.
	Applied *bool `json:"applied,omitempty"`
}

// IsApplied — правило, давшее код, применено к телу (по умолчанию да).
func (w Warning) IsApplied() bool { return w.Applied == nil || *w.Applied }

// NotApplied — та же запись с признаком «не применено».
func (w Warning) NotApplied() Warning {
	f := false
	w.Applied = &f
	return w
}

// WarningValueMax — предел длины Warning.Value (PARSING_PRINCIPLES §6).
const WarningValueMax = 64

// TruncateWarningValue обрезает исходное значение до WarningValueMax рун.
func TruncateWarningValue(v string) string {
	r := []rune(v)
	if len(r) <= WarningValueMax {
		return v
	}
	return string(r[:WarningValueMax]) + "…"
}

// SchemeTailscale — схема узла tailnet (contract/registry/protocols/tailscale.json).
//
// Объявлена здесь, а не рядом с config.IsEndpointScheme: configtypes —
// leaf-пакет, импортировать config он не может. config.SchemeTailscale
// ссылается на ту же строку — расхождение поймал бы любой из тестов SPEC 122.
const SchemeTailscale = "tailscale"

// SchemeImpair — тестовый outbound ядра `impair` (SPEC 164 форка): «плохой
// канал» для проверок. В UI его нет, создаётся только debug API (SPEC 190).
const SchemeImpair = "impair"

// protocolDisplayNames — принятое написание протоколов (решение владельца
// 03.12.2026: «как протоколы — OpenConnect, MASQUE»). Неизвестный тип
// показывается как есть.
var protocolDisplayNames = map[string]string{
	"anytls":         "AnyTLS",
	"http":           "HTTP",
	"hysteria":       "Hysteria",
	"hysteria2":      "Hysteria2",
	"masque":         "MASQUE",
	"masque-client":  "MASQUE",
	"naive":          "Naive",
	"openconnect":    "OpenConnect",
	"openvpn":        "OpenVPN",
	"openvpn-client": "OpenVPN",
	"shadowsocks":    "Shadowsocks",
	"shadowtls":      "ShadowTLS",
	"socks":          "SOCKS",
	"ssh":            "SSH",
	"tailscale":      "Tailscale",
	"trojan":         "Trojan",
	"trusttunnel":    "TrustTunnel",
	"tuic":           "TUIC",
	"vless":          "VLESS",
	"vmess":          "VMess",
	"wireguard":      "WireGuard",
	"awg":            "AmneziaWG",
	"amneziawg":      "AmneziaWG",
}

// ProtocolDisplay — подпись протокола узла для показа: принятое написание
// (VLESS, OpenConnect, MASQUE…); у impair — «☠ impair» (решение владельца
// 26.11, как в LxBox), чтобы тестовый канал сразу отличался от настоящих
// узлов. Тег узла не меняется никогда.
func ProtocolDisplay(typ string) string {
	t := strings.ToLower(strings.TrimSpace(typ))
	if t == SchemeImpair {
		return "☠ " + SchemeImpair
	}
	if name, ok := protocolDisplayNames[t]; ok {
		return name
	}
	return typ
}

// BodyProtocolDisplay — ProtocolDisplay узла с телом body: HTTP-прокси, к
// которому подключаются по TLS, — «HTTPS» (решение владельца 25.12.2026, как в
// L×Box). Только показ: тип в теле и ключи фильтров остаются `http`.
func BodyProtocolDisplay(typ string, body map[string]interface{}) string {
	if strings.EqualFold(strings.TrimSpace(typ), "http") {
		tls, _ := body["tls"].(map[string]interface{})
		if enabled, _ := tls["enabled"].(bool); enabled {
			return "HTTPS"
		}
	}
	return ProtocolDisplay(typ)
}

// IsExitCapable — годится ли узел ВЫХОДОМ В ИНТЕРНЕТ, то есть кандидатом в
// состав Направления (SPEC 122 §2.3).
//
// Решает реестр атрибутом тела `exit_capable_when` (контракт 1.1.63, SPEC 142
// C7): схема без атрибута годится всегда — обычный прокси-узел на то и
// заведён; у tailscale условие — непустой `exit_node`. Без него узел tailnet
// открывает доступ в САМУ tailnet (100.64.0.0/10 и MagicDNS), а не выход
// наружу, и Направление, выбравшее такой узел, отправило бы трафик в никуда.
// `advertise_exit_node` в условие не входит: это противоположная роль (узел
// служит выходом ДЛЯ ДРУГИХ участников tailnet).
//
// Реестр не прочитался — узел годится: отказ сборки реестра не повод
// выкидывать узлы из пулов.
//
// Detour на такой узел предикат не запрещает: гнать чужой трафик через
// tailnet — законный осознанный выбор, и запретов на цели detour здесь нет.
func (n *ParsedNode) IsExitCapable() bool {
	if n == nil {
		return false
	}
	reg, err := registry.Get()
	if err != nil {
		return true
	}
	return reg.ExitCapable(n.Scheme, n.Outbound)
}

// SyncJumpFromChain refreshes the deprecated Jump field from Chain[0].
//
// SPEC 094 B1: Chain is the source of truth; Jump is kept alive so code paths
// and persisted state predating the chain model keep reading a valid first hop.
func (n *ParsedNode) SyncJumpFromChain() {
	if n == nil {
		return
	}
	if len(n.Chain) == 0 {
		n.Jump = nil
		return
	}
	hop := n.Chain[0]
	if hop == nil {
		n.Jump = nil
		return
	}
	n.Jump = &ParsedJump{
		Tag:      hop.Tag,
		Scheme:   hop.Scheme,
		Server:   hop.Server,
		Port:     hop.Port,
		Flow:     hop.Flow,
		Outbound: hop.Outbound,
	}
}

// AdoptLegacyJump rebuilds Chain from a legacy single-hop Jump.
//
// SPEC 094 B1 migration: state.json written before the chain model carries only
// Jump. Reading it must not lose the hop, so an empty Chain plus a non-nil Jump
// is promoted to a one-element Chain. No-op when Chain is already populated.
func (n *ParsedNode) AdoptLegacyJump() {
	if n == nil || len(n.Chain) > 0 || n.Jump == nil {
		return
	}
	n.Chain = []*ParsedNode{{
		Tag:         n.Jump.Tag,
		Scheme:      n.Jump.Scheme,
		Server:      n.Jump.Server,
		Port:        n.Jump.Port,
		Flow:        n.Jump.Flow,
		Outbound:    n.Jump.Outbound,
		SourceIndex: UnsetSourceIndex,
	}}
}

// NormalizeParserConfig normalizes ParserConfig structure:
// - Ensures version is set to ParserConfigVersion
// - Sets default reload to "4h" if not specified
// - Optionally updates last_updated timestamp (if updateLastUpdated is true)
func NormalizeParserConfig(parserConfig *ParserConfig, updateLastUpdated bool) {
	if parserConfig == nil {
		return
	}

	parserConfig.ParserConfig.Version = ParserConfigVersion

	if parserConfig.ParserConfig.Parser.Reload == "" {
		parserConfig.ParserConfig.Parser.Reload = "4h"
	}

	if updateLastUpdated {
		parserConfig.ParserConfig.Parser.LastUpdated = time.Now().UTC().Format(time.RFC3339)
	}
}

// SourceChain — параметры источника-цепочки (SPEC 110).
//
// Цепочка — это МАРШРУТ, а не точка выбора между маршрутами, поэтому она
// живёт источником рядом с подпиской и сервером, а не Направлением. Для
// остального лаунчера она узел: попадает в пул, отбирается фильтрами
// Направлений, переключается в Clash API.
//
// Соответствует `option.ChainOutboundOptions` форка ядра
// (`option/chain_lx.go`). Поля названы как в ядре везде, кроме Hops: рядом
// в состоянии лежат составы групп, и второе поле со словом «outbounds» и
// другим смыслом читалось бы как то же самое. В конфиг Hops эмитится под
// ключом `outbounds` — форма ядра неизменна.
type SourceChain struct {
	// Hops — позиции В ПОРЯДКЕ ПАКЕТА: [0] — первый хоп от клиента,
	// последний — тот, чей адрес видит цель. НЕ «кто через кого»: в detour
	// стрелка смотрит в обратную сторону, и перепутать их — значит собрать
	// работающий, но не тот маршрут (SPEC 110 T3).
	//
	// Ядро требует минимум двух позиций, непустых, без самоссылки и без
	// дублей (`protocol/chain/chain.go:85-100`) — нарушение любого условия
	// не даёт стартовать всему конфигу, а не одной цепочке.
	Hops []string `json:"hops,omitempty"`

	// SPEC 165 ядра (SPEC 189): `idle_timeout`, `strip_evasion` и `strip`
	// цепочки сняты — звеньев больше нет, фильтры живут в lx.detour.strip.
	// Из сохранённых тел они не читаются.

	// InterruptExistConnections — рвать ли ВНЕШНИЕ (пользовательские)
	// соединения цепочки при переключении позиции тумблером (SPEC 075
	// ядра). Внутренние соединения ядро рвёт всегда; без флага живые потоки
	// пользователя доживают старым маршрутом, новым идут только новые
	// дозвоны. Обычный bool, а не указатель: дефолт ядра false, и «не
	// задано» от «выключено» здесь неотличимо. В конфиг и тело уезжает
	// только true.
	InterruptExistConnections bool `json:"interrupt_exist_connections,omitempty"`

	// Rewrite — JSON merge-patch поверх опций узла, по типу outbound'а.
	// Правится на вкладке JSON: форму для произвольного патча по всем типам
	// протоколов не построить, а урезанная форма молча потеряла бы ключи,
	// которых не знает.
	Rewrite map[string]interface{} `json:"rewrite,omitempty"`
}

// BuiltChain — одна цепочка источника в сборочной форме: тег её узла и
// маршрут с разрешёнными позициями (ProxySource.Chains, дериват прохода 2).
type BuiltChain struct {
	// Tag — сырой тег узла-цепочки, он же финальный: тег-политика контейнера
	// к цепочке не применяется. Пусто — сборка даст запасное `chain-<N>`.
	Tag string
	// Chain — настройки маршрута и позиции финальными тегами.
	Chain *SourceChain
	// Link — идентичность узла-цепочки в состоянии ({FolderID, сырой тег}),
	// та же роль, что у ParsedNode.CanonicalLink (SPEC 132). Пусто у
	// сборочной формы, положенной вызывающим напрямую (минуя канон).
	Link NodeLink
}

// ChainOutboundType — значение поля `type` в конфиге ядра.
const ChainOutboundType = "chain"

// ChainHopOutboundType — тип внутреннего хопа цепочки `<цепочка>#<i>`
// (SPEC 165 ядра). Его создаёт только перезапись цепочки при загрузке: в
// конфиге пользователя такой тип — ошибка, в списках ядра UI его не показывает.
const ChainHopOutboundType = "chain-hop"

// HopsOrNil — позиции цепочки, безопасно для nil-приёмника.
//
// Нужен там, где Direction уже опознан цепочкой по типу, но Chain может
// оказаться пустым: тип и содержимое приходят из разных мест (тип — из
// шаблона или формы, содержимое — из состояния), и рассинхрон обязан
// кончаться нулём позиций, а не паникой на сборке конфига.
func (c *SourceChain) HopsOrNil() []string {
	if c == nil {
		return nil
	}
	return c.Hops
}

// Виды режима группы urltest для показа (SPEC 195) — по телу группы в
// config.json, с именами ядра до и после lx.40.
const (
	GroupModeKindFastest  = "fastest"
	GroupModeKindBalancer = "balancer"
	GroupModeKindHold     = "hold"
	GroupModeKindOrdered  = "ordered"
)

// URLTestGroupModeKind — вид режима по полям `mode` и `tolerance` тела
// urltest. Принимает обе пары имён: least_test/round_robin (ядро до lx.40)
// и fastest/balancer (lx.40). `failover` читается по смыслу lx.40 — «по
// порядку»; «держать до отказа» там пишется fastest + tolerance:false.
// Незнакомое имя возвращается как есть.
func URLTestGroupModeKind(mode string, tolerance interface{}) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", LegacyAutoModeLeastTest, CoreGroupModeFastest:
		if b, ok := tolerance.(bool); ok && !b {
			return GroupModeKindHold
		}
		return GroupModeKindFastest
	case LegacyAutoModeRoundRobin, CoreGroupModeBalancer:
		return GroupModeKindBalancer
	case CoreGroupModeFailover:
		return GroupModeKindOrdered
	}
	return mode
}

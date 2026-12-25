// Package state — модель декларативного состояния Configurator (бывшего
// Wizard) без UI-зависимостей.
//
// SPEC 118 (этап 2): на диск пишется v7-схема — плоский корень
// sources[]/directions[]/rules[]/vars[]/dns_options/warp_accounts/meta.
// Canonical-поля State (Sources/Directions/...) — единственный источник
// истины; поверхностная legacy-форма (ParserConfig.ParserConfig.Proxies) —
// read-only Load-проекция для build-путей (SPEC 117), наполняется только на
// Load (syncLegacyFromCanonical); Save сериализует только canonical.
//
// SPEC 060: v5/ и v6/ subpackages collapsed в единый core/state/. Wire format
// не меняется. Историческое имя поля RulesV6 сохранено в Phase 2/3/4 и
// переименовано в Rules на Phase 5.
//
// Этот пакет НЕ:
//   - не зависит от UI / Fyne;
//   - не делает ParseAndPreview / fetch подписок (это слой parser);
//   - не пишет config.json (это слой build);
//   - не реактивен сам по себе.
package state

import (
	"time"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/mixin"
)

// SchemaVersion — версия on-disk-формата state.json, которую пишет Save.
//
// История:
//   - v2 — самый ранний формат;
//   - v3 — rules library: единый custom_rules + rules_library_merged;
//   - v4 — SPEC 032 (vars + literals + if/if_or в params);
//   - v5 — SPEC 052: top-level meta + connections, per-source meta/raw cache.
//   - v6 — SPEC 053/056: rules[] kind discriminator, dns_options flat shape.
//   - v7 — SPEC 118: плоский корень sources[]/directions[], юнион по kind,
//     материализованные узлы подписок.
//   - v8 — SPEC 127: одно пространство имён — запись = метаданные + `body`
//     (правило sing-box как есть), `num`/`name`/`refs`/`vars` снаружи, корень
//     `dns`/`warp`.
//   - v9 — SPEC 188: `refs` правила — ключ простого правила внутри `body`
//     (дерево условий), `kind` выводится из дерева.
//   - v10 — SPEC 195: новые имена режимов автовыбора (`auto.mode`).
//
// Load принимает v2–v10 (с авто-миграцией); Save всегда пишет v10.
const SchemaVersion = SchemaVersionV10

// ── State ────────────────────────────────────────────────────────

// State — корневая декларативная модель.
//
// Изменения этого типа должны быть JSON-обратно совместимы с v5/v6.
// Top-level legacy-поля (ID, RulesLibraryMerged, SelectableRuleStates) не
// сериализуются в v5 — оставлены в памяти только для backward-compat
// callsite'ов и одноразовой миграции с v3/v4.
type State struct {
	// === Identity / Meta ===

	// Version — версия формата файла, прочитанная при Load (или текущая
	// SchemaVersion при создании в памяти). Save всегда пишет SchemaVersion.
	Version int

	// ID — legacy (v2-v4). Snapshot-имя теперь живёт в имени файла
	// bin/wizard_states/<name>.json. Не сериализуется в v5; сохраняется
	// в памяти для callsite'ов которые ещё его читают (state_store, dialogs).
	ID string

	// Comment — пользовательский комментарий, сериализуется в meta.comment.
	Comment string

	// CreatedAt / UpdatedAt — время создания / последней записи.
	// Сериализуются как RFC3339-строки в meta.{created_at,updated_at}.
	CreatedAt time.Time
	UpdatedAt time.Time

	// Target / TargetPlatform / TargetArch (SPEC 097) — для какой машины
	// этот state готовит конфиг. Target: "local" | "remote"; пусто == local.
	// Platform/Arch значимы только для remote (GOOS/GOARCH целевой машины).
	// Сериализуются в meta.{target,target_platform,target_arch}.
	Target         string
	TargetPlatform string
	TargetArch     string

	// LatePresetsSeeded — id поздних дефолтных пресетов, уже засеянных
	// (LxBox §578, SeedLateDefaultRules); meta.late_presets_seeded.
	LatePresetsSeeded []string

	// Migrations — one-time migrations recorded in meta.migrations of the
	// file this state was read from (vars_migrate.go). Read-only input of
	// the load step; Save always writes the full known list.
	Migrations []string

	// === Legacy proxies-view (UI / dashboard / parser callsite'ы) ===

	// ParserConfig — proxies (sources) + global outbounds в legacy-форме
	// (configtypes.ParserConfig.ParserConfig.{Proxies,Outbounds,Parser}).
	//
	// SPEC 117: read-only Load-проекция. Наполняется ТОЛЬКО на Load
	// (syncLegacyFromCanonical) для build-путей core, перечитывающих state
	// с диска на каждую операцию (loadParserConfigForUpdate, rebuild).
	// Писать в неё запрещено; Save её не читает. Код, мутирующий
	// canonical-поля (s.Sources/...) в памяти, не имеет права читать
	// s.ParserConfig того же экземпляра, не позвав RefreshParserConfig, —
	// проекция строится один раз на Load и после мутаций врёт.
	ParserConfig configtypes.ParserConfig

	// === Canonical v7 (SPEC 118): плоский корень ===

	// Sources — дерево источников v7 (юнион по kind: server / chain / auto /
	// folder / subscription). Источник истины; на диск уезжает ключом
	// `sources`. Было Connections.Sources.
	Sources []Source

	// Directions — глобальные Направления (SPEC 104); ключ `directions`.
	// Было Connections.Outbounds.
	Directions []configtypes.Direction

	// Mixins — правки собранного конфига в порядке применения; ключ `mixins`.
	Mixins []mixin.Mixin

	// Defaults — умолчания подключений, ПРОЧИТАННЫЕ из легаси-состояния
	// (v2–v6) и живущие ровно до шага 8 миграции, который перекладывает их в
	// настройки приложения (bin/settings.json). В каноне v7 умолчаний в
	// состоянии нет (SPEC Т1): Save их не пишет, v7-файл их не несёт, и
	// прод-код читает умолчания только из настроек.
	Defaults Defaults

	// === Common (template / rules) ===

	// ConfigParams — параметры маршрутизации (route.final и т.п.).
	ConfigParams []ConfigParam

	// Vars — переопределения переменных шаблона (vars из вкладки Settings).
	Vars []SettingVar

	// SelectableRuleStates — снимок выбора пользователя для template-rules.
	// Legacy (v2-v4); в v5 не сериализуется (rules library полностью в
	// CustomRules после SPEC 027). Поле остаётся для одноразовой миграции
	// и для UI-кода, который ещё на него ссылается.
	SelectableRuleStates []SelectableRuleState

	// CustomRules — пользовательские правила.
	CustomRules []CustomRule

	// RulesLibraryMerged — флаг SPEC 027: rules library уже мигрирована.
	// Legacy; в v5 не сериализуется (всегда true). В памяти сохраняется
	// чтобы UI-код не ре-запускал миграцию каждый Load.
	RulesLibraryMerged bool

	// DNSOptions — снимок вкладки DNS визарда (v5 legacy shape).
	// Приватный тип LegacyDNSOptionsV5 — оставлен для backward-compat с UI
	// кодом который ещё работает через legacy view. В v6 path обычно nil.
	DNSOptions *LegacyDNSOptionsV5

	// === SPEC 053: v6 preset bundles ===

	// Rules — новая модель правил (kind discriminator: preset/inline/srs).
	// SPEC 053: thin-ref preset bundles. Заполняется при load v6 файлов;
	// при load v5 — derived из CustomRules через migrateV5ToV6.
	//
	// SPEC 060 Phase 5: rename RulesV6 → Rules. JSON tag всё ещё "rules".
	Rules []Rule

	// DNS — новая DNS-секция (SPEC 056-R-N: flat kind discriminator
	// template/preset/user для servers и preset/user для rules).
	// Параллельно DNSOptions (legacy v5) для одностороннего sync на Save.
	// JSON-ключ на диске: "dns_options" (см. state.marshalDisk).
	// Историческое имя поля было DNSV6 (когда v5/v6 co-existed); после
	// SPEC 056-R-N оба формата это v6 internally, суффикс выкинут.
	DNS DNSOptions

	// === WARP account cache ===

	// WarpAccounts — кеш выданных Cloudflare регистраций WARP (nil = ни одной).
	// Повторный «Add WARP» переиспользует запись вместо новой регистрации, так
	// что MASQUE H2/H3 ложатся на один ключ (как в LxBox). Галочка «создать
	// новые ключи» в визарде сбрасывает соответствующую запись.
	WarpAccounts *WarpAccountsSection

	// Migration — отчёт миграции v6→v7 (SPEC 118 Т7), если ЭТА загрузка
	// мигрировала легаси-схему; nil у v7-файлов. Живёт только в памяти:
	// Save его не сериализует, презентер показывает один раз и пишет в лог.
	Migration *MigrationReport
}

// SelectableRuleState — выбор пользователя для правила, определённого в шаблоне.
// Legacy v2-v4; в v5 не сериализуется (см. SPEC 027).
type SelectableRuleState struct {
	Label            string `json:"label"`
	Enabled          bool   `json:"enabled"`
	SelectedOutbound string `json:"selected_outbound"`
}

// New создаёт новый State с актуальной SchemaVersion и текущим UTC-временем.
func New() *State {
	now := time.Now().UTC()
	return &State{
		Version:      SchemaVersion,
		CreatedAt:    now,
		UpdatedAt:    now,
		ConfigParams: []ConfigParam{},
		CustomRules:  []CustomRule{},
	}
}

// GetSubscriptionSources возвращает только source'ы вида subscription
// из Sources (для parser adapter и UI).
func (s *State) GetSubscriptionSources() []Source {
	if s == nil {
		return nil
	}
	out := make([]Source, 0, len(s.Sources))
	for _, src := range s.Sources {
		if src.Kind == SourceKindSubscription {
			out = append(out, src)
		}
	}
	return out
}

// GetServerSources возвращает только source'ы вида server.
func (s *State) GetServerSources() []Source {
	if s == nil {
		return nil
	}
	out := make([]Source, 0, len(s.Sources))
	for _, src := range s.Sources {
		if src.Kind == SourceKindServer {
			out = append(out, src)
		}
	}
	return out
}

// FindSource ищет Source по ID. Возвращает nil если не найден.
func (s *State) FindSource(id string) *Source {
	if s == nil {
		return nil
	}
	for i := range s.Sources {
		if s.Sources[i].ID == id {
			return &s.Sources[i]
		}
	}
	return nil
}

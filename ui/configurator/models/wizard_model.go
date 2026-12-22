// Package models содержит модели данных визарда конфигурации.
//
// Файл wizard_model.go определяет WizardModel — чистую модель данных визарда без GUI зависимостей.
//
// WizardModel содержит только бизнес-данные (без Fyne виджетов):
//   - Sources + GlobalOutbounds + Defaults — canonical источник истины (SPEC 117)
//   - SourceURLs — поле ввода для добавления новых URL (кнопка Add); не источник истины для существующих источников
//   - Сгенерированные outbounds (GeneratedOutbounds, OutboundStats)
//   - Template данные (TemplateData)
//   - Правила маршрута: CustomRules (единый список); SelectedFinalOutbound; SelectableRuleStates не используется (027)
//   - Флаги состояния бизнес-операций (AutoParseInProgress)
//
// GUI-состояние (виджеты Fyne, UI-флаги) находится в presentation/GUIState.
//
// Используется в:
//   - presentation/presenter.go — WizardPresenter хранит модель и синхронизирует её с GUI
//   - business/*.go — все функции бизнес-логики работают с WizardModel
package models

import (
	"encoding/json"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
)

// Константы, связанные с бизнес-логикой визарда.
const (
	// DefaultOutboundTag — тег outbound по умолчанию для правил маршрутизации.
	DefaultOutboundTag = "direct-out"
	// RejectActionName — название действия reject в правилах маршрутизации.
	RejectActionName = "reject"
	// RejectActionMethod — метод действия reject (drop).
	RejectActionMethod = "drop"
)

// OutboundStats содержит статистику по outbounds и endpoints для preview.
type OutboundStats struct {
	NodesCount           int
	EndpointsCount       int // WireGuard endpoint nodes
	LocalSelectorsCount  int
	GlobalSelectorsCount int
}

// WizardModel — модель данных визарда конфигурации.
//
// SPEC 117: канонический источник истины — `Sources []corestate.Source` +
// `GlobalOutbounds` + `Defaults`. Legacy-форма `*config.ParserConfig` в
// модели НЕ хранится: `AsParserConfig()` собирает её одноразовой проекцией
// непосредственно на входе parse/generate/валидации, и проекция
// выбрасывается. Stale-detection и мемо-кэши привязаны к `Revision`.
//
// SourceNodeCount — счёт узлов одного источника для списка Sources.
type SourceNodeCount struct {
	// Total — сколько узлов дал парсер.
	Total int
	// Enabled — сколько из них попадёт в конфиг: без снятых пользователем
	// галок. Меньше Total означает, что часть выключена вручную, и
	// показывать надо оба числа — иначе «47» читается как потеря трёх.
	Enabled int
}

// RuleTargetReset — правило и его прежняя цель, которой нет среди допустимых.
type RuleTargetReset struct {
	Rule   *RuleState
	Target string // прежняя цель
	To     string // цель, поставленная вместо неё
}

// NoteRuleTargetReset запоминает замену цели правила: одно правило — одна
// запись, последняя.
func (m *WizardModel) NoteRuleTargetReset(rule *RuleState, target, to string) {
	reset := RuleTargetReset{Rule: rule, Target: target, To: to}
	for i := range m.RuleTargetResets {
		if m.RuleTargetResets[i].Rule == rule {
			m.RuleTargetResets[i] = reset
			return
		}
	}
	m.RuleTargetResets = append(m.RuleTargetResets, reset)
}

type WizardModel struct {
	// Sources — v5-canonical источники подписок и серверов (subscription/server).
	// Editing UI напрямую мутирует этот слайс; на Save переезжает в
	// state.connections.sources через corestate.Save.
	Sources []corestate.Source

	// GlobalOutbounds — глобальные группы (selector / urltest), которые
	// рендерятся в config.json `outbounds[]`. Источник истины для
	// outbounds-конфигуратора и парсера. Зеркалит state.connections.outbounds.
	GlobalOutbounds []configtypes.Direction

	// WarpAccounts — кеш выданных Cloudflare регистраций WARP (nil = пусто).
	// Зеркалит state.warp_accounts. Диалог Add WARP переиспользует запись
	// вместо новой регистрации, поэтому MASQUE H2/H3 ложатся на один ключ.
	WarpAccounts *corestate.WarpAccountsSection

	// LatePresetsSeeded — отметки разового засева поздних дефолтных пресетов
	// (LxBox §578): читаются из состояния, дополняются при загрузке и
	// сохраняются обратно — удалённый пользователем пресет не возвращается.
	LatePresetsSeeded []string

	// SourceURLs — текст в поле "Subscription URL or Direct Links" (ввод для кнопки Add); не используется для замены Proxies
	SourceURLs string

	// Сгенерированные outbounds и endpoints (WireGuard)
	GeneratedOutbounds []string
	GeneratedEndpoints []string
	OutboundStats      OutboundStats
	// NodeLinks — финальный тег → узел черновика с последней эмиссии.
	// Карту строит ParseAndPreview; цикл страховки на Final / remote-Save
	// выключает по ней, а не угадывает тег-политику.
	NodeLinks map[string]corestate.NodeLink
	// GeneratedRecordFlags — финальный тег → поля записи узла
	// (skip_tailscale_presets, allow_*; D-134) с последней эмиссии (SPEC 145
	// §7). Кэш превью несёт их так же, как кэш боевой сборки: иначе превью
	// обходило бы узлы с другими флагами, чем сборка.
	GeneratedRecordFlags map[string]configtypes.NodeRecordFlags
	// GeneratedNodeOrigins — финальный тег → источник узла с последней эмиссии.
	// По нему сборка снимает правило, нацеленное на узел подписки, и называет
	// источник в отчёте — так же, как боевая.
	GeneratedNodeOrigins map[string]build.NodeOrigin
	// RuleTargetResets — правила, чью цель заменила загрузка или правка в окне:
	// отчёт «Итога» называет причину. В файл не пишется.
	RuleTargetResets []RuleTargetReset
	// FinalTargetReset — то же для route.final: прежняя цель; пусто — замены не было.
	FinalTargetReset string

	// Template данные
	TemplateData *wizardtemplate.TemplateData

	// Target (SPEC 097) — для какой машины готовится конфиг: local (эта
	// машина) или remote (сервер/роутер/другой mac) + платформа целевой
	// машины. Выбирается на шаге 0 визарда, сериализуется в state.meta.
	//
	// Zero value = «эта машина, local»: модель, созданная кодом, не знающим
	// о таргетах, ведёт себя ровно как до SPEC 097.
	Target wizardtemplate.TargetSpec

	// Правила (маршрут — только CustomRules; SelectableRuleStates не используется после 027)
	SelectableRuleStates  []*RuleState
	CustomRules           []*RuleState
	RulesLibraryMerged    bool // true после миграции/засева; сериализуется в state.json
	SelectedFinalOutbound string

	// PresetRefs — preset-ref правила (kind=preset). Хранятся параллельно
	// CustomRules (которые держат kind=inline/srs). При Save копируются в
	// state.Rules; на Load восстанавливаются из state.Rules.
	// Каждый элемент — {Ref, Enabled, Vars}.
	PresetRefs []*PresetRefState

	// DNSTemplateOverrides — overrides для template-defined DNS-серверов.
	// Map tag → enabled. Только tag'и где юзер изменил default_enabled.
	DNSTemplateOverrides map[string]bool

	// DNSTemplateVars — значения переменных шаблонных DNS-серверов (SPEC 129):
	// тег → имя переменной сервера → значение, как в записи состояния
	// `dns.servers[kind=template].vars`. Только выбранное пользователем:
	// значения, равного умолчанию, здесь нет (Н4) — отсутствие ключа и есть
	// «следовать шаблону». Пишет окно сервера (dns_template_vars.go),
	// читают подпись строки, сборка превью и сохранение.
	DNSTemplateVars map[string]map[string]string

	// DNSTemplateListed — теги шаблонных DNS-серверов, которые есть в списке
	// загруженного состояния (SPEC 173): по ним сверка с шаблоном
	// (ApplyWizardDNSTemplate) строит строки серверов каталога. nil —
	// состояния нет, список = каталог целиком. Дальше строки модели и есть
	// список: удаление и «Add from template» меняют их, а не эту карту.
	DNSTemplateListed map[string]bool

	// SPEC 057-R-N: preset outbound binding live в state.connections.outbounds[]
	// напрямую через `ref` field (см. configtypes.Direction.Ref + .Updates).
	// Display order = natural slice order — больше нет вспомогательной in-memory
	// карты OutboundDisplayOrder. Up/Down работают через swap в slice
	// (перетаскиванием), reorder автоматически персистится при сохранении.

	// SPEC 056-R-N follow-up: per-server toggle для preset-bundled DNS-серверов
	// и dns_rule живут внутри PresetRefState (DNSServerEnabled + DNSRuleEnabled).
	// Раньше были отдельные карты в model; теперь scope естественно привязан
	// к preset-ref instance — lifecycle автоматический.

	// RuleOrder — единый упорядоченный список slot'ов, определяющий порядок
	// отображения правил в Rules tab и порядок эмита в config.json::route.rules[].
	// См. rule_slot.go для подробностей.
	RuleOrder []RuleSlot

	// DNSUserRules — типизированный список user-defined DNS rules
	// (SPEC 062-F-N). Replaces JSON-string `DNSRulesText` для primary editing.
	// `DNSRulesText` остаётся для raw-JSON editor toggle (см. DNSUserRulesFromText
	// / DNSUserRulesToText в dns_user_rule.go).
	DNSUserRules []DNSUserRule

	// DNSRuleOrder — упорядоченный список slot'ов для DNS Rules секции в DNS tab
	// (SPEC 062-F-N). Зеркало RuleOrder для route rules. Каждый slot ссылается
	// либо на DNSUserRules[i], либо на PresetRefs[i].dns_rule. Определяет порядок
	// отображения и порядок эмита в state.DNS.Rules[].
	// См. dns_rule_slot.go.
	DNSRuleOrder []DNSRuleSlot

	// SettingsVars — переопределения вкладки Settings (name → value); пустое значение ключа = дефолт шаблона.
	SettingsVars map[string]string `json:"-"`

	// Флаги состояния бизнес-операций
	PreviewNeedsParse   bool
	AutoParseInProgress bool

	// BuildReportGen — номер попытки сборки (core/config), открытой парсерной
	// стадией Мастера (SPEC 115). Конвейер «Итога» состоит из двух половин,
	// идущих в разное время: разбор подписок кладёт свои причины
	// (source_excluded, chain_failed, naive_degraded), последний рубеж —
	// свои. Обе обязаны попасть в ОДНУ попытку, иначе отчёт покажет половину
	// причин; номер и есть то, чем вторая половина опознаёт первую.
	//
	// Ноль — «парсерной стадии не было»: с ним не совпадает ни одна живая
	// попытка, и сборка «Итога» на таком номере отчёта не соберёт.
	BuildReportGen config.BuildGeneration `json:"-"`

	// NodePool — пул узлов, который увидит сборка: результат ЭМИССИИ из
	// материализованных nodes[] (SPEC 118 W5), а не разбора тел.
	//
	// Прежний «кэш превью» умер вместе с ленивым разбором подписок: узлы
	// разобраны один раз при fetch и лежат в состоянии, поэтому здесь
	// остаётся только применить тег-политику и собрать цепочки — ровно то
	// же, что делает сборка, и теми же функциями.
	NodePool         []*config.ParsedNode
	NodePoolBySource map[int][]*config.ParsedNode

	// SourceNodeCounts — сколько узлов даст каждый источник (по индексу в
	// Sources): всего в составе и сколько из них пойдёт в конфиг после
	// снятых галок.
	SourceNodeCounts map[int]SourceNodeCount

	// NodePoolGeneration растёт на каждую инвалидацию пула. Сборка пула
	// (business.SnapshotNodePool) снимает значение на входе, запись
	// (NodePoolBuild.Apply) сверяет: если источники менялись, пока шла
	// сборка, результат относится к СТАРОМУ списку (ключи — индексы!) и
	// выбрасывается. Счётчики (EnsureSourceNodeCounts) считаются в UI-потоке,
	// и сверка им не нужна.
	NodePoolGeneration int

	// Revision — монотонная ревизия модели (features/state.md «Ревизия
	// модели»). Растёт при каждой мутации Sources/GlobalOutbounds/Defaults и
	// прочих полей, влияющих на сборку. Не сериализуется. Заменяет прежний
	// строковый fingerprint сериализованной модели: производный результат
	// (генерация, мемо-кэши) привязывается к ревизии на старте и
	// выбрасывается, если модель успела уйти вперёд.
	Revision uint64 `json:"-"`

	// Мемо для GetAvailableOutbounds; ключ — ревизия модели на момент счёта
	// (0 = пусто); сброс в InvalidateNodePool.
	AvailableOutboundsMemoRev  uint64   `json:"-"`
	AvailableOutboundsMemoTags []string `json:"-"`

	// Мемо business.finalTagHolders, пока пул узлов не построен; ключ —
	// ревизия и системные теги, сброс тот же.
	FinalTagHoldersMemoRev    uint64                         `json:"-"`
	FinalTagHoldersMemoSystem string                         `json:"-"`
	FinalTagHoldersMemo       map[string]config.FinalNodeTag `json:"-"`

	// DataDir — корень данных лаунчера (SPEC 135): пути к SRS, settings.json и т.д.
	DataDir paths.DataDir

	// ResourceDir — каталог ресурсов машины, для которой собирается конфиг:
	// `<state_dir>/resources` её демона (SPEC 063). Пусто для local.
	//
	// Путь резолвит ядро НА ТОЙ СТОРОНЕ, поэтому в rule_set[].path для
	// удалённой машины должен уезжать он, а не DataDir лаунчера: своего пути
	// на роутере нет, и ядро не нашло бы набор.
	ResourceDir string

	// MachineID — ID машины, для которой собирается конфиг (пусто для local).
	// Нужен, чтобы знать, в чей каталог .srs качать наборы.
	MachineID string

	// DNS tab (sing-box config.dns + route.default_domain_resolver)
	DNSServers []json.RawMessage
	// DNSLockedTags — УДАЛЕНО в SPEC unify. Lock-channel живёт в template
	// через `required: true` в dns_options.servers[]. См. wizardbusiness.DNSTagLocked.
	DNSRulesText string
	DNSFinal     string
	DNSStrategy  string
	// DNSIndependentCache — УДАЛЕНО: independent_cache deprecated в sing-box
	// 1.14.0 (кэш всегда per-transport). Поле снято из UI/model/emit.
	DefaultDomainResolver      string
	DefaultDomainResolverUnset bool // resolver explicitly omitted; omit route.default_domain_resolver in output
}

// NewWizardModel создает новую модель визарда с начальными значениями.
func NewWizardModel() *WizardModel {
	return &WizardModel{
		PreviewNeedsParse:    true,
		SettingsVars:         make(map[string]string),
		SelectableRuleStates: make([]*RuleState, 0),
		CustomRules:          make([]*RuleState, 0),
		GeneratedOutbounds:   make([]string, 0),
		GeneratedEndpoints:   make([]string, 0),
		Sources:              make([]corestate.Source, 0),
		GlobalOutbounds:      make([]configtypes.Direction, 0),
	}
}

// AsParserConfig собирает сборочную форму parser config из канонических
// Sources + GlobalOutbounds.
//
// Каждый Source конвертится через (*Source).ToProxySourceV4(): узлы едут
// каноном (Canonical), а в самой ProxySource остаётся вход fetch и тексты
// диагностики (SPEC 118 W5).
//
// Возвращаемый pointer указывает на свежий объект — caller может его
// мутировать (substitute placeholders) без побочных эффектов на модель.
//
// Индексный инвариант (SPEC 117, риск Р1): Proxies[i] строится из Sources[i]
// один к одному, и это ЕДИНСТВЕННЫЙ производитель проекции. На инварианте
// висят карты пула NodePoolBySource / SourceNodeCounts (map[int] по
// индексу источника) — не переупорядочивать
// и не фильтровать элементы при построении.
func (m *WizardModel) AsParserConfig() *config.ParserConfig {
	if m == nil {
		return &config.ParserConfig{}
	}
	pc := &config.ParserConfig{}
	pc.ParserConfig.Version = configtypes.ParserConfigVersion
	pc.ParserConfig.Proxies = make([]configtypes.ProxySource, 0, len(m.Sources))
	for i := range m.Sources {
		pc.ParserConfig.Proxies = append(pc.ParserConfig.Proxies, m.Sources[i].ToProxySourceV4())
	}
	if len(m.GlobalOutbounds) > 0 {
		pc.ParserConfig.Outbounds = append([]configtypes.Direction(nil), m.GlobalOutbounds...)
	} else {
		pc.ParserConfig.Outbounds = []configtypes.Direction{}
	}
	return pc
}

// BumpRevision — пометить модель изменённой (features/state.md «Ревизия
// модели»). Зовётся после каждой canonical-мутации. Только UI-поток, без
// атомиков: у модели нет внутренней синхронизации, как и у остальных полей
// WizardModel; фоновые конвейеры снимают снапшот ревизии до старта и
// сверяют после через существующие UI-обёртки.
func (m *WizardModel) BumpRevision() {
	if m == nil {
		return
	}
	m.Revision++
}

// SrsDir — каталог, куда качать .srs для текущего таргета (SPEC 098 §2.3).
// Пусто для local: там путь исторический, bin/rule-sets/.
func (m *WizardModel) SrsDir() string {
	if m == nil || m.MachineID == "" {
		return ""
	}
	return platform.GetRuleSetsDirFor(m.DataDir, constants.ConfigTargetRemote, m.MachineID)
}

// SyncTemplateToTarget — пресеты шаблона под ОС цели модели (SPEC 186).
// Зовётся после каждой установки Target: загрузчик отбирает пресеты под ОС
// лаунчера, а конфиг машины собирается под её ОС.
func (m *WizardModel) SyncTemplateToTarget() {
	if m == nil || m.TemplateData == nil {
		return
	}
	m.TemplateData = m.TemplateData.ForTarget(m.Target)
}

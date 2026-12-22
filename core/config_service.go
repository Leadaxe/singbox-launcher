// Package core provides core application logic including process management,
// configuration parsing, and service orchestration.
package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// ConfigService encapsulates configuration parsing and update routines.
// It handles fetching subscriptions, parsing proxy nodes, generating JSON outbounds,
// and updating the configuration file. The service maintains separation of concerns
// by isolating all configuration-related operations from the main controller.
type ConfigService struct {
	ac *AppController
}

// NewConfigService constructs a ConfigService bound to the controller.
// The service requires an initialized AppController with valid ConfigPath.
func NewConfigService(ac *AppController) *ConfigService {
	subscription.CreateHTTPClientFunc = CreateHTTPClient
	subscription.IsNetworkErrorFunc = IsNetworkError
	subscription.GetNetworkErrorMessageFunc = GetNetworkErrorMessage
	// SPEC 061 Phase 2: wire HWID-family request headers. fetcher.go can't
	// import internal/locale (settings live there but subscription is a leaf
	// package), so we surface a thin snapshot via a function variable. Hook
	// lazily-generates + persists HWID on the first fetch after install so
	// users don't get a "Settings tab → Save" detour before first Update.
	subscription.LoadSubscriptionSettingsFunc = func() subscription.SubscriptionRequestSettings {
		if ac == nil || ac.FileService == nil {
			return subscription.SubscriptionRequestSettings{}
		}
		binDir := ac.FileService.Layout.Data.Bin()
		s := locale.LoadSettings(binDir)
		// Generate-and-persist HWID on first use so subsequent fetches
		// (and the Settings tab when the user opens it) see the same ID.
		// Failure to persist is non-fatal — we just regenerate next time;
		// nothing depends on stability across restarts until the user opts in.
		if s.HWID == "" {
			if err := locale.UpdateSettings(binDir, func(cur *locale.Settings) {
				cur.EnsureHWID()
				s = *cur
			}); err != nil {
				debuglog.WarnLog("ConfigService: persist generated HWID: %v", err)
			}
		}
		return subscription.SubscriptionRequestSettings{
			HWID:              s.HWID,
			SendHWID:          s.ShouldSendHWID(),
			DeviceModelHashed: s.SubscriptionDeviceModelHashed,
			UserAgent:         s.SubscriptionUserAgent, // "" → fetcher uses default
		}
	}
	services.CreateHTTPClientFunc = CreateHTTPClient
	// SPEC 185 §2.3: перед Deploy наборы машины обновляются.
	services.PreDeployFunc = ac.RefreshMachineRuleSets
	return &ConfigService{ac: ac}
}

// RunParserProcess starts the internal configuration update process.
// Logic migrated from controller-level function without behavior changes.
func (svc *ConfigService) RunParserProcess() {
	ac := svc.ac
	// Проверяем, не запущен ли уже парсинг
	ac.ParserMutex.Lock()
	if ac.ParserRunning {
		ac.ParserMutex.Unlock()
		if ac.UIService != nil && ac.UIService.Application != nil && ac.UIService.MainWindow != nil {
			dialogs.ShowAutoHideInfo(ac.UIService.Application, ac.UIService.MainWindow, locale.T("Parser Info"), locale.T("Configuration update is already in progress."))
		}
		return
	}
	ac.ParserRunning = true
	ac.ParserMutex.Unlock()

	debuglog.InfoLog("RunParser: Starting internal configuration update...")
	// Ensure flag is reset after completion, even if there's an error
	defer func() {
		ac.ParserMutex.Lock()
		ac.ParserRunning = false
		ac.ParserMutex.Unlock()
	}()

	// Call internal parser to update configuration
	_, err := svc.UpdateConfigFromSubscriptions()

	// SPEC 045 фаза 9: финальный success-toast эмитит сам
	// UpdateConfigFromSubscriptions (после rebuild). Здесь обрабатываем
	// только ошибку — fallback popup для случая когда новый callback не
	// зарегистрирован.
	if err != nil {
		debuglog.ErrorLog("RunParser: subscriptions refresh failed: %v", err)
		if ac.UIService != nil && ac.UIService.ShowSubsResultFunc != nil {
			if !updateResultShown(err) {
				ac.UIService.ShowSubsResultFunc(false, err.Error())
			}
		} else if !IsConfigRejected(err) { // отказ ядра уже показан диалогом
			ac.ShowParserError(fmt.Errorf("refresh subscriptions: %w", err))
		}
		return
	}
	debuglog.InfoLog("RunParser: cache refreshed; config.json rebuilt by UpdateConfigFromSubscriptions")
}

// SubscriptionsNotRefreshedError — ни одна подписка не обновилась: узлы
// остались прежними. Итог уже показан через ShowSubsResultFunc.
type SubscriptionsNotRefreshedError struct {
	Failed int
	Reason string // ошибка последней неудачной загрузки
}

func (e *SubscriptionsNotRefreshedError) Error() string {
	return fmt.Sprintf("subscriptions were not refreshed, %d failed, last error: %s", e.Failed, e.Reason)
}

// ConfigNotRebuiltError — подписки обновились, но config.json из них не
// собрался: на диске прежний. Итог уже показан через ShowSubsResultFunc.
type ConfigNotRebuiltError struct {
	Err error // ошибка RebuildConfigIfDirty
}

func (e *ConfigNotRebuiltError) Error() string {
	return fmt.Sprintf("subscriptions were refreshed, but the config was not rebuilt: %v", e.Err)
}

func (e *ConfigNotRebuiltError) Unwrap() error { return e.Err }

// updateResultShown — итог с этой ошибкой Update показал сам.
func updateResultShown(err error) bool {
	var notRefreshed *SubscriptionsNotRefreshedError
	var notRebuilt *ConfigNotRebuiltError
	return errors.As(err, &notRefreshed) || errors.As(err, &notRebuilt)
}

// subscriptionsResultMessage — итог обновления для пользователя и признак
// успеха. Счётчики — из статусов подписок (refresh), узлы и пометки — из
// генератора; rebuildErr — исход сборки config.json после обновления.
func subscriptionsResultMessage(refresh subscriptionsRefresh, result *config.OutboundGenerationResult, rebuildErr error) (string, bool) {
	var notReplaced *ConfigRejectedError
	rejected := errors.As(rebuildErr, &notReplaced)
	var msg string
	switch {
	case refresh.NoneRefreshed():
		msg = locale.Tf("Subscriptions were not refreshed: 0/%d sources OK (%d failed). Last error: %s",
			refresh.Total(), refresh.Failed, refresh.LastError)
	case refresh.Total() == 0 || result == nil:
		msg = locale.T("Subscriptions refreshed.")
	case refresh.Failed == 0:
		msg = locale.Tf("Subscriptions refreshed (%d sources, %d nodes).", refresh.OK, result.NodesCount)
	default:
		msg = locale.Tf("Subscriptions partially refreshed: %d/%d sources OK (%d failed).",
			refresh.OK, refresh.Total(), refresh.Failed)
	}
	if !refresh.NoneRefreshed() && !rejected {
		msg += " " + locale.T("Press Rebuild or Restart to apply.")
	}
	msg += generationNotes(result)
	switch {
	case rejected && !notReplaced.byCore():
		msg += "\n" + locale.T("config.json was not replaced: the previous one is still in use.")
	case rejected:
		// Причину уже показал диалог сборки.
		msg += "\n" + locale.T("The core did not accept the new config, the previous one stays in use.")
	case rebuildErr != nil:
		msg += " " + locale.Tf("(rebuild failed: %v)", rebuildErr)
	}
	return msg, rebuildErr == nil && !refresh.NoneRefreshed()
}

// generationNotes — что генератор не взял в конфиг: дописывается к итогу.
func generationNotes(result *config.OutboundGenerationResult) string {
	if result == nil {
		return ""
	}
	var msg string
	// Узловой гейт ядра: пользователь должен узнать, ПОЧЕМУ узлы пропали из
	// списка — молчание читается как баг парсера.
	for _, skip := range result.CoreSkips {
		msg += " " + skip.Summary() + "."
	}
	// SPEC 110: то же правило для цепочек. Настроенный маршрут, молча
	// выпавший из конфига, читается как потерянная настройка — пользователь
	// должен узнать, что именно и почему не собралось.
	for _, c := range result.BrokenChains {
		msg += fmt.Sprintf(" Chain %q is not built: %s.", c.Name, c.Reason)
	}
	// SPEC 115 §3: хвоста про исключённые источники здесь больше НЕТ (решение
	// пользователя). Тост живёт секунды и вмещает одну строку, а список
	// исключений на конфиге с десятком зависимых подписок в неё не влезал —
	// сообщение, которое не успевали дочитать. Роль забрали отчёт вкладки
	// «Итог» и стойкие пометки в строках Wizard → Sources.
	return msg
}

// updateParserProgress safely calls UpdateParserProgressFunc if it's not nil
func updateParserProgress(ac *AppController, progress float64, status string) {
	if ac.UIService != nil && ac.UIService.UpdateParserProgressFunc != nil {
		ac.UIService.UpdateParserProgressFunc(progress, status)
	}
}

// GenerateNodeJSON delegates to config.GenerateNodeJSON
func (svc *ConfigService) GenerateNodeJSON(node *config.ParsedNode) (string, error) {
	return config.GenerateNodeJSON(node)
}

// GenerateOutboundsFromParserConfig delegates to config.GenerateOutboundsFromParserConfig.
// Hotfix v0.8.8.1: resolves `@varname` placeholders in parser_config.outbounds[]
// options (template defaults from wizard_template.json + user overrides from
// state.json settings_vars) before generation. See core/config/varsubst.go.
func (svc *ConfigService) GenerateOutboundsFromParserConfig(
	parserConfig *config.ParserConfig,
	tagCounts map[string]int,
	progressCallback func(float64, string),
) (*config.OutboundGenerationResult, error) {
	layout := svc.ac.FileService.Layout
	target := template.LocalTarget()
	var settingsVars map[string]string
	if parserConfig != nil && parserConfig.BuildTarget != nil {
		// SPEC 186: сборка для чужой машины подставляет `@vars` её профиля, а не
		// локального state.json.
		target = template.TargetSpec{GOOS: parserConfig.BuildTarget.GOOS, Target: template.TargetRemote}
		settingsVars = parserConfig.BuildTarget.SettingsVars
	} else if parserConfig != nil && parserConfig.SettingsVars != nil {
		settingsVars = parserConfig.SettingsVars
	} else {
		settingsVars = config.LoadStateSettingsVars(layout.Data)
	}
	td, err := template.LoadTemplateData(layout)
	if err != nil {
		config.SubstituteParserConfigPlaceholders(parserConfig, config.BuildVarSubstituterFor(layout, settingsVars, target))
	} else {
		config.SubstituteParserConfigPlaceholders(parserConfig, config.NewVarSubstituter(td.Vars, td.RawTemplate, settingsVars, target))
	}
	return config.GenerateOutboundsFromParserConfig(parserConfig, tagCounts, progressCallback,
		directionBuildOptionsFrom(td))
}

// UpdateConfigFromSubscriptions — **pure cache-refresh pipeline**.
//
// SPEC 045 cleanup invariant: Update НЕ пишет config.json. Единственный
// writer config.json — RebuildConfigIfDirty. Update только обновляет
// per-source кэши `bin/subscriptions/<id>.raw` свежими нодами из подписок.
//
//	parser_config (из state.json)
//	  → SubstituteParserConfigPlaceholders (resolve @vars)
//	  → GenerateOutboundsFromParserConfig (network → []ParsedNode → []OutboundJSON)
//	  → bin/subscriptions/<id>.raw (per-source raw body на диск)
//	  → MarkConfigStale (config stale, нужен Rebuild)
//
// Coarse resilience: если ВСЕ источники упали (network down, etc.) И на
// диске уже есть ненулевой cache — оставляем старый cache как есть, чтобы
// Rebuild мог продолжать работать на последних известных нодах.
// Per-source merge (preserve nodes from failed sources, refresh succeeded
// ones) — отдельный TODO; пока — all-or-nothing.
//
// Не обновилась ни одна подписка — *SubscriptionsNotRefreshedError; обновились,
// но config.json не собрался — *ConfigNotRebuiltError.
func (svc *ConfigService) UpdateConfigFromSubscriptions() (*config.OutboundGenerationResult, error) {
	return svc.updateConfigFromSubscriptions(true)
}

// updateConfigFromSubscriptions — тело Update. triggerRebuild=false обязателен
// при вызове ИЗ RebuildConfigIfDirty (fallback «кэш неполный → Update»):
// хвостовой rebuild здесь замыкал взаимную рекурсию Update → Rebuild →
// «cache incomplete» → Update → … — стоило одному источнику стабильно падать
// при fetch (нет .raw), и лаунчер бесконечно перефетчивал все подписки,
// а config.json так и не появлялся.
func (svc *ConfigService) updateConfigFromSubscriptions(triggerRebuild bool) (*config.OutboundGenerationResult, error) {
	ac := svc.ac
	layout := ac.FileService.Layout

	refresh, err := svc.fetchAllSubscriptions()
	if err != nil {
		updateParserProgress(ac, -1, locale.Tf("Error: %s", err.Error()))
		return nil, err
	}
	debuglog.InfoLog("UpdateConfigFromSubscriptions: %d subscription(s) refreshed, %d failed", refresh.OK, refresh.Failed)
	// Все источники только что опрошены: ждущие повторы — лишние запросы.
	ac.autoUpdate.sources.cancelAll()
	// Ни подписка не ответила, ни прежних узлов у подписок нет — собирать
	// нечего: Rebuild снова пошёл бы за ними в сеть.
	nothingToBuild := refresh.NoneRefreshed() && !refresh.HasNodes
	showResult := func(result *config.OutboundGenerationResult, rebuildErr error) {
		if ac.UIService != nil && ac.UIService.ShowSubsResultFunc != nil {
			msg, ok := subscriptionsResultMessage(refresh, result, rebuildErr)
			ac.UIService.ShowSubsResultFunc(ok, msg)
		}
	}

	// Проекция parser_config снимается в state.Load, поэтому состояние
	// читается заново: в прежней проекции узлы — те, что были до загрузки.
	parserConfig, stateRef, err := svc.loadParserConfigForUpdate()
	if err != nil {
		updateParserProgress(ac, -1, locale.Tf("Error: %s", err.Error()))
		return nil, err
	}

	td, terr := template.LoadTemplateData(layout)
	if terr != nil {
		td = nil
	}
	config.SubstituteParserConfigPlaceholders(parserConfig, varSubstituterFor(layout, td, stateRef))

	// SPEC 057-R-N: ensure parser_config.outbounds в правильном shape:
	//   Sync — приводит slice в соответствие с active preset refs
	//          (template might have changed since last UI save).
	//   Merge — flatten Updates[] стеки в финальное body для generator'а.
	// На failure LoadTemplateData (template missing) — warning + skip;
	// Update должен работать даже без template'а (legacy юзеры).
	if td != nil {
		// SPEC 058-R-N: migration legacy direct→referenced. Idempotent.
		tgt := build.TargetSpecFromState(stateRef)
		_ = build.MigrateOutboundsToReferencedShape(&parserConfig.ParserConfig.Outbounds, stateRef.Rules, td, tgt)
		build.SyncOutboundsWithTemplate(stateRef.Rules, &parserConfig.ParserConfig.Outbounds, td.Presets, build.TemplateOutboundTags(td), tgt)
		build.MergeOutboundUpdatesInPlace(parserConfig, td, tgt)
	} else {
		debuglog.WarnLog("UpdateConfigFromSubscriptions: LoadTemplateData failed (skip preset.outbounds sync): %v", terr)
	}

	updateParserProgress(ac, 5, locale.T("Parsed ParserConfig block"))

	progressCallback := func(p float64, s string) {
		updateParserProgress(ac, p, s)
	}

	// SPEC 118 Т5: сборка идёт из МАТЕРИАЛИЗОВАННЫХ nodes[] — тела подписок
	// здесь не читаются и не парсятся, поэтому и подставлять их некуда.
	tagCounts := make(map[string]int)
	result, err := config.GenerateOutboundsFromParserConfig(parserConfig, tagCounts, progressCallback,
		directionBuildOptionsFrom(td))
	if err != nil {
		progressCallback(-1, locale.Tf("Error: %s", err.Error()))
		// Причины по источникам приезжают вместе с ошибкой (генератор отдаёт
		// диагностический результат, когда узлов не набралось ни одного).
		// Иначе обновление единственной сломанной подписки снимало бы прежние
		// пометки и не ставило новых — источник выглядел бы здоровым.
		feedParserDiagnosticsOnFailure(result)
		if refresh.NoneRefreshed() {
			showResult(nil, nil)
			return result, refresh.Err()
		}
		return result, fmt.Errorf("failed to generate outbounds: %w", err)
	}
	subscription.LogDuplicateTagStatistics(tagCounts, "Parser")

	// SPEC 112-B часть B / SPEC 115: отчёт сборки — итог ПОСЛЕДНЕЙ попытки.
	// Переписывается и пустым списком: чистая сборка снимает прежние ⚠.
	//
	// Finish здесь НЕ зовётся: обновление подписок — парсерная стадия, до
	// последнего рубежа она не доходила. Открытая тут попытка закрывает гейт
	// Save, и это верно: пока конвейер не пройден целиком, сохранять нечего.
	FeedBuildReportFromParser(config.StartBuildReport(), result)

	// SPEC 052 phase 6: bin/outbounds.cache.json больше не пишем.
	// Per-source resilience приходит из bin/subscriptions/<id>.raw —
	// failed-fetch source'ы оставляют свой старый .raw нетронутым
	// (см. refreshSubscriptionsMetaAndCache).
	if len(result.OutboundsJSON) == 0 && len(result.EndpointsJSON) == 0 {
		progressCallback(-1, locale.Tf("Error: %s", locale.T("no nodes parsed from any source")))
		return result, fmt.Errorf("no nodes parsed (all sources empty or failed)")
	}

	if !refresh.NoneRefreshed() {
		progressCallback(100, locale.T("Subscriptions refreshed; press Rebuild or Restart to apply"))
	}

	// Update success → cache свежий относительно state.proxies →
	//   ClearCacheStale (✓ источники только что обновились);
	//   MarkConfigStale (config.json теперь lag за кэшем — нужен Rebuild).
	// UI окрасит 🔄 в синий, кнопка-↻ Update вернётся в нейтральный.
	// Не обновилось ничего, но прежние узлы есть — кэш свежим не стал, а
	// конфиг всё равно собирается: в отчёт сборки попадают причины неудач.
	if ac.StateService != nil {
		if !refresh.NoneRefreshed() {
			ac.StateService.ClearCacheStale()
			ac.StateService.RecordUpdateSuccess()
		}
		if !nothingToBuild {
			ac.StateService.MarkConfigStale()
		}
	}
	// SPEC 047 phase 6 (SPEC 070): config-status refresh теперь приходит через
	// events.ConfigBuilt — RebuildConfigIfDirty ниже его публикует (ConfigStale
	// только что помечен ⇒ rebuild не no-op'нется), а dashboard-подписчик зовёт
	// updateConfigInfo. Финальный ShowSubsResultFunc-toast тоже рефрешит метку
	// (safety-net, если rebuild упал до публикации). Прямой UpdateConfigStatusFunc
	// здесь убран. UpdateCoreStatusFunc оставлен (VpnState-канал, вне scope).
	if ac.UIService != nil {
		if ac.UIService.UpdateCoreStatusFunc != nil {
			ac.UIService.UpdateCoreStatusFunc()
		}
	}

	// SPEC 045 фаза 9: убрали условный AutoRebuildOnChange — Update всегда
	// сопровождается rebuild'ом, чтобы config.json не отставал от свежего
	// cache. Ошибка rebuild'а не отменяет загрузку (узлы уже на диске): она в
	// финальном toast'е и возвращается вызывающему.
	var rebuildErr error
	if triggerRebuild && !nothingToBuild {
		rebuildErr = ac.RebuildConfigIfDirty()
		if rebuildErr != nil {
			debuglog.WarnLog("UpdateConfigFromSubscriptions: auto-rebuild after refresh failed: %v", rebuildErr)
		}
	}

	// SPEC 045 фаза 9: финальный toast эмитим ЗДЕСЬ, не в RunParser-обёртке.
	// Иначе при auto-update fallback'е (RebuildConfigIfDirty → Update) UI
	// зависает на in-progress 100% — RunParser в этом пути не задействован.
	showResult(result, rebuildErr)
	switch {
	case refresh.NoneRefreshed() && rebuildErr != nil:
		return result, fmt.Errorf("%w; the config was not rebuilt: %v", refresh.Err(), rebuildErr)
	case refresh.NoneRefreshed():
		return result, refresh.Err()
	case rebuildErr != nil:
		return result, &ConfigNotRebuiltError{Err: rebuildErr}
	}

	ac.resumeAutoUpdate()
	return result, nil
}

// fetchAllSubscriptions — загрузка всех подписок локального профиля. Снимок
// состояния берётся под очередью: пока она ждала, его могли сменить.
func (svc *ConfigService) fetchAllSubscriptions() (subscriptionsRefresh, error) {
	svc.ac.subscriptionFetchMu.Lock()
	defer svc.ac.subscriptionFetchMu.Unlock()
	_, snapshot, err := svc.loadParserConfigForUpdate()
	if err != nil {
		return subscriptionsRefresh{}, err
	}
	return refreshSubscriptionsMetaAndCache(snapshot, svc.ac.FileService.Layout.Data)
}

// loadParserConfigForUpdate берёт parser_config из state.json — canonical
// и единственный источник с SPEC 045 cleanup'а. Если state.json нет (или
// в нём нет proxies) — это явная ошибка пользовательского flow: надо
// сначала открыть Wizard, заполнить и Save'нуть.
//
// Раньше тут был fallback на `parser.ExtractParserConfig(configPath)` для
// чтения `/** @ParserConfig */` блока из старого config.json (legacy
// migration v0.8.8.x → SPEC 045). Удалён вместе с самим блоком в build.go:
// теперь нет места откуда читать в обход state.
//
// Возвращает копию parser_config (Substitute мутирует in-place — не хочется
// чтобы он касался state.ParserConfig) и *state.State для DNS/Route/Vars
// в BuildContext.
func (svc *ConfigService) loadParserConfigForUpdate() (*config.ParserConfig, *state.State, error) {
	statePath := platform.GetWizardStatePath(svc.ac.FileService.Layout.Data)
	s, err := state.Load(statePath)
	if err != nil {
		return nil, nil, fmt.Errorf("update requires state.json — open Wizard, fill in subscriptions and Save first (load state failed: %w)", err)
	}
	if s.ParserConfig.ParserConfig.Proxies == nil {
		return nil, nil, fmt.Errorf("update requires state.json with proxies — open Wizard, add subscription URL and Save first")
	}
	pcCopy := s.ParserConfig
	return &pcCopy, s, nil
}

// collectAllStageRuleSetTags возвращает объединение rule-set tags из ВСЕХ
// state-файлов в `bin/wizard_states/`. Источники tag'ов:
//   - CustomRule[i].RuleSet[].tag (legacy / user inline/srs правила; и enabled,
//     и disabled — пользователь может перетоггнуть, лишний download раздражает)
//   - RulesV6[i] Kind=preset → lookup template preset → для каждого
//     rule_set type=remote → content-addressed tag (SRSTagFromURL). Без
//     if/if_or-фильтрации (consciously keep more — лучше держать .srs который
//     потенциально нужен под другим var-комбо, чем потом качать снова).
//
// Используется для orphan GC каталога .srs после Rebuild: live множество
// = это объединение, всё за пределами — orphan.
//
// SPEC 098: множество считается В ГРАНИЦАХ ОДНОЙ МАШИНЫ. target/machineID
// выбирают, чьи состояния сканировать и чей каталог .srs потом чистится:
//
//	local          → bin/wizard_states/*.json          → bin/rule-sets/
//	remote + <id>  → …/remote/<id>/*.json              → …/remote/<id>/srs/
//
// До SPEC 098 .srs лежали в одном общем каталоге, поэтому функция была
// обязана обходить ВСЕ уровни wizard_states/: пропустив чужое состояние, GC
// снёс бы файл, которым владеет только оно. Теперь каталоги раздельные, и
// union по чужим машинам не только не нужен, но и вреден — он удерживал бы
// от удаления .srs, который в этой машине уже никем не упомянут.
//
// Multi-stage safety внутри машины сохраняется: union по её state.json и её
// именованным снапшотам. Без него Rebuild активного stage'а сметёт .srs,
// нужные другому (неактивному) stage'у той же машины.
//
// td (nil-safe) — TemplateData для resolve preset.Ref → rule_set[]. Если nil
// или preset не найден — preset-теги пропускаются (тот же fallback что для
// broken preset-ref'а в UI).
//
// Read-only: errors per-file логируются и пропускаются.
func collectAllStageRuleSetTags(dataDir paths.DataDir, target, machineID string, td *template.TemplateData) []string {
	statesDir := platform.GetWizardStatesDirFor(dataDir, target, machineID)
	entries, err := os.ReadDir(statesDir)
	if err != nil {
		// Машина без единого сохранённого состояния — обычное дело сразу после
		// добавления. Не warn: чистить всё равно нечего.
		if os.IsNotExist(err) {
			return nil
		}
		debuglog.WarnLog("collectAllStageRuleSetTags: readdir %s: %v", statesDir, err)
		return nil
	}

	// Pre-build preset lookup map by ID для быстрого resolve.
	var presetByID map[string]*template.Preset
	if td != nil {
		presetByID = make(map[string]*template.Preset, len(td.Presets))
		for i := range td.Presets {
			presetByID[td.Presets[i].ID] = &td.Presets[i]
		}
	}

	tagSet := make(map[string]struct{})
	addTag := func(tag string) {
		if tag != "" {
			tagSet[tag] = struct{}{}
		}
	}

	collectFromState := func(path string) {
		s, loadErr := state.Load(path)
		if loadErr != nil {
			debuglog.DebugLog("collectAllStageRuleSetTags: skip %s: %v", path, loadErr)
			return
		}
		// Legacy CustomRule rule_set tags.
		for i := range s.CustomRules {
			for _, rs := range s.CustomRules[i].RuleSet {
				var m map[string]interface{}
				if err := json.Unmarshal(rs, &m); err != nil {
					continue
				}
				if tag, ok := m["tag"].(string); ok {
					addTag(tag)
				}
			}
		}
		// SPEC 053: preset-ref bundled remote rule_set'ы. content-addressed tag'и.
		if presetByID != nil {
			for _, r := range s.Rules {
				if r.Kind != "preset" || r.Ref == "" {
					continue
				}
				tpl, ok := presetByID[r.Ref]
				if !ok {
					continue
				}
				for _, rs := range tpl.RuleSet {
					if rs.Type != "remote" || rs.URL == "" {
						continue
					}
					addTag(build.SRSTagFromURL(rs.URL))
				}
			}
		}
		// Issue #77: user-defined kind=srs rule'ы тоже keep'аются. Файл
		// сохраняется downloader'ом под `build.SRSTagFromURL(ref)`;
		// без этой ветки orphan GC удалял бы реально-скачанный файл при
		// каждом save, ломая user-SRS правила.
		//
		// SPEC 188: ссылки правила — state.RuleRefs (обход дерева тела, а для
		// записи старой формы — её поле refs), без валидации вида. Это
		// keep-лист: запись с незаполненным именем всё равно ссылается на
		// файл, и удалять его нельзя.
		for _, r := range s.Rules {
			if r.Kind != state.RuleKindSrs {
				continue
			}
			// Все наборы правила, не только первый (репорт 1.5.5).
			for _, u := range state.RuleRefs(r) {
				addTag(build.SRSTagFromURL(u))
			}
		}
	}

	// SPEC 098: сканируется ТОЛЬКО свой уровень. Поддиректории пропускаются:
	// для local это папки машин (remote/<id>/), для машины — ничего.
	// Спуск внутрь означал бы, что состояния одной машины удерживают .srs
	// в каталоге другой — ровно та связность, которую §5.7 запрещает.
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		collectFromState(filepath.Join(statesDir, e.Name()))
	}

	out := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		out = append(out, tag)
	}
	return out
}

// jsonStringsToRawMessages конвертирует []string (как возвращает
// config.OutboundGenerationResult) в []json.RawMessage для build.ParsedCache.
//
// На входе — legacy-формат:
//
//	"\t// <human-readable label>\n\t{...JSON...},"
//
// (см. core/config/node_emit.go::GenerateNodeJSON). Нужно отрезать:
//  1. ведущий `\t` отступ;
//  2. line-comment `// label\n` (его не парсит strict JSON);
//  3. хвостовую `,` (разделитель в массиве outbounds в config.json).
//
// Простой `TrimSpace` не справится с `// ...` посредине. Используем
// `jsonc.ToJSON` — он стрипит комментарии, оставляя чистый JSON-объект.
func jsonStringsToRawMessages(in []string) []json.RawMessage {
	if len(in) == 0 {
		return nil
	}
	out := make([]json.RawMessage, 0, len(in))
	for _, s := range in {
		// 1. Снять трейлинг-комму и whitespace.
		cleaned := strings.TrimSpace(strings.TrimRight(s, ",\n\r\t "))
		if cleaned == "" {
			continue
		}
		// 2. Прогнать через jsonc → снимутся `//` и `/* */` комментарии.
		canonical := jsonc.ToJSON([]byte(cleaned))
		canonical = []byte(strings.TrimSpace(string(canonical)))
		if len(canonical) == 0 {
			continue
		}
		// 3. Strict-валидация: гарантия что в кэш попадает только валидный JSON.
		if !json.Valid(canonical) {
			debuglog.WarnLog("jsonStringsToRawMessages: skipping invalid JSON: %.80q", cleaned)
			continue
		}
		out = append(out, json.RawMessage(canonical))
	}
	return out
}

// varSubstituterFor — подстановщик `@name` для сборки этого компьютера из уже
// загруженных шаблона и состояния. Шаблона нет — читается с диска.
func varSubstituterFor(l paths.Layout, td *template.TemplateData, s *state.State) config.VarSubstituter {
	vars := make(map[string]string, len(s.Vars))
	for _, v := range s.Vars {
		vars[v.Name] = v.Value
	}
	target := build.TargetSpecFromState(s)
	if td == nil {
		return config.BuildVarSubstituterFor(l, vars, target)
	}
	return config.NewVarSubstituter(td.Vars, td.RawTemplate, vars, target)
}

// directionBuildOptionsFrom — то же для уже загруженного шаблона.
//
// nil-safe: часть путей сборки (тесты, legacy-фолбэк кэша) работает без
// шаблона вовсе.
func directionBuildOptionsFrom(td *template.TemplateData) config.DirectionBuildOptions {
	if td == nil {
		return config.DirectionBuildOptions{}
	}
	return config.DirectionBuildOptions{
		TwinOptions: td.DirectionTwinOptions(),
		BlockTag:    td.DirectionMagicTag("block", ""),
		DirectTag:   td.DirectionMagicTag("direct", ""),
		// Системная часть объявленных корневых имён: законные цели ссылок и
		// опции Направлений без узла за ними (NODE_LINK.md §8).
		SystemTags: td.SystemOutboundTags(),
	}
}

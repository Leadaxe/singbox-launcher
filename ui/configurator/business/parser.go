// Package business содержит бизнес-логику визарда конфигурации.
//
// Файл parser.go является оркестратором/координатором, который вызывает реальные парсеры
// из core-модулей, но сам не содержит логику парсинга. Его функции:
//   - ParseAndPreview - координирует генерацию outbounds через ConfigService.GenerateOutboundsFromParserConfig
//   - ApplyURLToParserConfig - применяет URL к ParserConfig (работает со структурами config.ParserConfig)
//   - SerializeParserConfig - сериализует через config.NormalizeParserConfig
//
// Файл работает в контексте визарда (использует WizardModel и UIUpdater для обновления GUI).
// Координирует вызовы реальных парсеров из core/config/subscription и core/config.
// Интегрирован с GUI через UIUpdater (статусы/preview шаблона, текст кнопки Save; без отдельного прогресс-бара парсинга на вкладке Outbounds).
//
// Реальная логика парсинга находится в:
//   - core/config/parser - парсинг @ParserConfig блоков из файлов
//   - core/config/subscription - парсинг URL подписок и прямых ссылок
//   - core/config - генерация outbounds из ParserConfig
package business

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	corepkg "singbox-launcher/core"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardutils "singbox-launcher/ui/configurator/utils"
)

// ErrParseOutdated — модель сменилась, пока шёл разбор: результат выброшен.
var ErrParseOutdated = errors.New("model changed during the parse")

// ParseAndPreview — ParseAndPreviewOn, когда моделью владеет вызывающий поток;
// выброшенный результат ошибкой не считается.
func ParseAndPreview(ctx UIUpdater, configService ConfigService) error {
	err := ParseAndPreviewOn(ctx, configService, func(fn func()) { fn() })
	if errors.Is(err, ErrParseOutdated) {
		return nil
	}
	return err
}

// ParseAndPreviewOn собирает узлы модели и пишет в неё результат.
//
// onModel выполняет функцию в потоке, который владеет моделью, и ждёт её: в
// нём снимается вход и применяется результат. Сама генерация идёт по снимку в
// потоке вызывающего.
func ParseAndPreviewOn(ctx UIUpdater, configService ConfigService, onModel func(func())) error {
	live := ctx.Model()
	updater := ctx
	// Снапшот ревизии модели на старте: результат генерации применим, только
	// если модель не мутировала, пока шла работа (features/state.md
	// «Ревизия модели»).
	var model *wizardmodels.WizardModel
	onModel(func() {
		if live.TemplateData != nil {
			wizardmodels.ReconcileRuleOrder(live)
		}
		model = live.Snapshot()
	})
	revAtStart := model.Revision
	timing := debuglog.StartTiming("parseAndPreview")
	defer func() {
		timing.End()
		onModel(func() { live.AutoParseInProgress = false })
	}()

	// Save остаётся доступной; при сохранении presenter_save.ensureOutboundsParsed ждёт AutoParseInProgress и при необходимости вызывает ParseAndPreview.

	// SPEC 117: одноразовая проекция canonical → legacy-форма парсера.
	// Строится непосредственно на входе и выбрасывается после генерации —
	// двойная конвертация canonical→строка→legacy умерла вместе со строковым
	// транспортом ParserConfigJSON.
	parseStartTime := time.Now()
	if len(model.Sources) == 0 && len(model.GlobalOutbounds) == 0 {
		debuglog.DebugLog("parseAndPreview: model has no sources/outbounds, returning early")
		updater.UpdateSaveButtonText("Save")
		return fmt.Errorf("parserConfig is empty")
	}
	parserConfigForGen, err := generatorParserConfig(model)
	if err != nil {
		debuglog.DebugLog("parseAndPreview: ParserConfig validation failed: %v", err)
		updater.UpdateSaveButtonText("Save")
		return err
	}
	timing.LogTiming("parse ParserConfig", time.Since(parseStartTime))
	debuglog.DebugLog("parseAndPreview: Parsed ParserConfig (sources: %d, outbounds: %d)",
		len(parserConfigForGen.ParserConfig.Proxies), len(parserConfigForGen.ParserConfig.Outbounds))

	// Generate outbounds from current ParserConfig only. Do not apply SourceURLs here:
	// applying would replace all proxies with the URL field content and drop other sources
	// (e.g. after reopening wizard and editing prefixes, switching to Preview would overwrite).

	// Generate all outbounds using unified function
	// This eliminates code duplication and adds support for local outbounds
	generateStartTime := time.Now()
	debuglog.DebugLog("parseAndPreview: Starting outbound generation using unified function")

	tagCounts := make(map[string]int)
	debuglog.DebugLog("parseAndPreview: Initializing tag deduplication tracker")

	var lastProgressUpdate time.Time
	progressCallback := func(p float64, s string) {
		now := time.Now()
		if now.Sub(lastProgressUpdate) < wizardutils.ProgressUpdateInterval {
			return
		}
		lastProgressUpdate = now
		// Колбэк прогресса от генератора не выводится отдельным UI на вкладке Outbounds (только throttling по времени).
		_ = s
	}

	result, err := configService.GenerateOutboundsFromParserConfig(
		&parserConfigForGen, tagCounts, progressCallback, generatorOptions(model))
	if err != nil {
		timing.LogTiming("generate outbounds", time.Since(generateStartTime))
		debuglog.DebugLog("parseAndPreview: Failed to generate outbounds: %v", err)
		// Конфига не будет, но причины по источникам — есть: генератор отдаёт
		// их вместе с ошибкой, когда ни один источник не дал узлов. Без этой
		// ветки единственная подписка, ответившая «подписка неактивна»,
		// оставалась в списке без пометки: Preview причину показывал (он
		// разбирает источник сам), а строку красит отчёт сборки, до которого
		// управление не доходило.
		if result != nil {
			onModel(func() {
				gen := config.StartBuildReportFor(live.MachineID)
				live.BuildReportGen = gen
				corepkg.FeedBuildReportFromParser(gen, result)
			})
		}
		updater.UpdateSaveButtonText("Save")
		return fmt.Errorf("failed to generate outbounds: %w", err)
	}

	// Риск: пока шла генерация, пользователь мог изменить модель (любая
	// canonical-мутация поднимает ревизию). Запись outbounds от старого
	// снимка при новой модели даёт несогласованный config при Save
	// (ensureOutboundsParsed увидит непустые outbounds и не перепарсит).
	// Сверка и запись — одним заходом: между ними правке не вклиниться.
	nodeLinks := nodeLinksFromEmit(result.NodeLinks)
	nodeOrigins := corepkg.NodeOriginsForBuild(result, model.Sources)
	ruleTargets := ruleTargetsOfParse(model, result, nodeOrigins)
	groupNames := modelGroupNames(model)
	applied := false
	onModel(func() {
		applied = live.Revision == revAtStart
		if applied {
			applyParseResult(live, model.Sources, result, nodeLinks, nodeOrigins)
			live.GeneratedRuleTargets, live.GeneratedRevision = ruleTargets, revAtStart
			live.GeneratedGroupNames = groupNames
		} else {
			discardParseResult(live)
		}
	})
	updater.UpdateSaveButtonText("Save")
	if !applied {
		debuglog.InfoLog("parseAndPreview: model revision changed during generation, outbound results discarded")
		return ErrParseOutdated
	}

	subscription.LogDuplicateTagStatistics(tagCounts, "ConfigWizard")
	timing.LogTiming("total outbound generation", time.Since(generateStartTime))
	return nil
}

// ruleTargetsOfParse — какие цели правил снимет сборка этих узлов. model —
// снимок разбора: входы сборки доводят его на месте.
func ruleTargetsOfParse(model *wizardmodels.WizardModel, result *config.OutboundGenerationResult, origins map[string]build.NodeOrigin) *build.RuleTargets {
	if model.TemplateData == nil {
		return nil
	}
	model.GeneratedOutbounds, model.GeneratedEndpoints = result.OutboundsJSON, result.EndpointsJSON
	model.GeneratedRecordFlags, model.GeneratedNodeOrigins = result.RecordFlags, origins
	SyncDNSModelToSettingsVars(model)
	return build.CollectRuleTargets(modelGraphInputs(model))
}

// discardParseResult — модель ушла вперёд, результат разбора к ней не относится.
// Прошлый ответ сборки о целях (GeneratedRuleTargets) остаётся: пометки держатся
// на нём до следующего разбора (lostRuleTarget).
func discardParseResult(model *wizardmodels.WizardModel) {
	model.GeneratedOutbounds = nil
	model.GeneratedEndpoints = nil
	model.NodeLinks = nil
	model.GeneratedRecordFlags = nil
	model.GeneratedNodeOrigins = nil
	model.PreviewNeedsParse = true
	// Попытки не было: результат выброшен, и оставленный номер разрешил бы
	// сборке «Итога» дописать санитайзерные записи в чужую попытку.
	model.BuildReportGen = 0
}

// applyParseResult пишет результат разбора в модель и открывает попытку
// отчёта. sources — источники, по которым шёл разбор.
func applyParseResult(
	model *wizardmodels.WizardModel,
	sources []corestate.Source,
	result *config.OutboundGenerationResult,
	nodeLinks map[string]corestate.NodeLink,
	nodeOrigins map[string]build.NodeOrigin,
) {
	// SPEC 113-B (M3) / SPEC 115: отчёт сборки переписывается КАЖДОЙ сборкой,
	// и preview-сборка Мастера — сборка. Пока этот путь результат выбрасывал,
	// ⚠ в списке источников показывал итог чужой, предыдущей сборки: починил
	// хоп, нажал Preview — узлы вернулись, а пометка осталась висеть до
	// полного Rebuild. Пустой список тут так же обязателен, как непустой.
	//
	// Признак «отчёт готов» здесь НЕ ставится: парсерная стадия — половина
	// конвейера, последнего рубежа она не проходила. Его ставит тот, кто
	// довёл сборку до конца (вкладка «Итог», боевой rebuild).
	//
	// Номер открытой попытки уезжает в модель: вторая половина конвейера
	// (сборка «Итога») доливает свои записи и ставит «готов» ИМЕННО этой
	// попытке. Без номера её Finish объявил бы готовым чужой отчёт, если между
	// половинами успел вклиниться другой писатель — например, фоновое
	// авто-обновление подписок.
	model.BuildReportGen = corepkg.StartBuildReportFromNodes(model.MachineID, result, sources)

	model.OutboundStats.NodesCount = result.NodesCount
	model.OutboundStats.EndpointsCount = result.EndpointsCount
	model.OutboundStats.LocalSelectorsCount = result.LocalSelectorsCount
	model.OutboundStats.GlobalSelectorsCount = result.GlobalSelectorsCount
	model.GeneratedOutbounds = result.OutboundsJSON
	model.GeneratedEndpoints = result.EndpointsJSON
	model.NodeLinks = nodeLinks
	model.GeneratedRecordFlags = result.RecordFlags
	model.GeneratedNodeOrigins = nodeOrigins
	model.PreviewNeedsParse = false
}

// classifyInputLines классифицирует входные строки на подписки и прямые ссылки.
//
// rawOf — исходник строки connections[i], когда он ОТЛИЧАЕТСЯ от самой строки.
// Пуст у обычных ссылок (там исходник и есть строка) и несёт блок
// `[Interface]`…`[Peer]` у вставленного конфига wg-quick: узел разбирается из
// выведенного нами URI, а происхождением обязан стать блок провайдера
// (SPEC 119). Без этой пары вставка руками теряла комментарии блока ровно
// так же, как их терял разбор тела подписки.
func classifyInputLines(input string, timing interface{ LogTiming(string, time.Duration) }) (subscriptions []string, connections []string, rawOf []string) {
	c := classifyInput(input, timing)
	return c.subscriptions, c.connections, c.rawOf
}

// classifiedInput — строки ввода по видам.
type classifiedInput struct {
	subscriptions, connections, rawOf []string
	// lineOf — номер строки ввода у connections[i]; у блока .conf — его начала.
	lineOf []int
	// skipped — строки и блоки, которые ничем не стали.
	skipped []SkippedInput
}

func classifyInput(input string, timing interface{ LogTiming(string, time.Duration) }) classifiedInput {
	var c classifiedInput
	var starts []int // начала блоков .conf: тот же признак, что у ExtractWGConfBlocks
	for i, line := range strings.Split(input, "\n") {
		if strings.EqualFold(strings.TrimSpace(line), "[interface]") {
			starts = append(starts, i+1)
		}
	}
	splitStartTime := time.Now()

	// SPEC 076: pasted [Interface]/[Peer] conf text (WireGuard/AmneziaWG .conf)
	// is multi-line and would be destroyed by the per-line loop — carve the
	// blocks out first and convert each to a canonical wireguard:// URI. A bad
	// block is skipped with a warning (same policy as a broken subscription
	// line); the remaining text still classifies line-by-line, so links and
	// conf text can be pasted together.
	input, confBlocks := subscription.ExtractWGConfBlocks(input)
	confURIs := make([]string, 0, len(confBlocks))
	confRaws := make([]string, 0, len(confBlocks))
	confLines := make([]int, 0, len(confBlocks))
	for i, block := range confBlocks {
		at := 0
		if i < len(starts) {
			at = starts[i]
		}
		uri, err := subscription.ConvertWGConfText(block)
		if err != nil {
			debuglog.WarnLog("Parser: skipping pasted [Interface]/[Peer] block: %v", err)
			c.skipped = append(c.skipped, SkippedInput{Line: at, Err: err})
			continue
		}
		confURIs = append(confURIs, uri)
		confRaws = append(confRaws, block)
		confLines = append(confLines, at)
	}

	lines := strings.Split(input, "\n")
	debuglog.DebugLog("applyURLToParserConfig: Split input into %d lines", len(lines))

	subscriptions := make([]string, 0)
	connections := make([]string, 0)
	rawOf := make([]string, 0)
	var unknown []SkippedInput

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if subscription.IsSubscriptionURL(line) {
			subscriptions = append(subscriptions, line)
		} else if u, ok := subscription.SubscriptionURLOfLink(line); ok {
			// Ссылка-указатель на подписку (узла в ней нет): источником
			// становится адрес, который она несёт.
			subscriptions = append(subscriptions, u)
		} else if subscription.IsDirectLink(line) {
			connections = append(connections, line)
			// Исходник ссылки — она сама; отдельного raw у неё нет.
			rawOf = append(rawOf, "")
			c.lineOf = append(c.lineOf, i+1)
		} else if !strings.HasPrefix(line, "#") {
			unknown = append(unknown, SkippedInput{Line: i + 1, Scheme: linkScheme(line), Err: unrecognized(line)})
		}
	}
	connections = append(connections, confURIs...)
	rawOf = append(rawOf, confRaws...)
	c.lineOf = append(c.lineOf, confLines...)
	c.skipped = append(unknown, c.skipped...)

	timing.LogTiming("classify lines", time.Since(splitStartTime))
	debuglog.DebugLog("applyURLToParserConfig: Classified lines: %d subscriptions, %d connections",
		len(subscriptions), len(connections))
	c.subscriptions, c.connections, c.rawOf = subscriptions, connections, rawOf
	return c
}

// SerializeParserConfig serializes ParserConfig to JSON string.
func SerializeParserConfig(parserConfig *config.ParserConfig) (string, error) {
	if parserConfig == nil {
		return "", fmt.Errorf("parserConfig is nil")
	}

	// Normalize ParserConfig (migrate version, set defaults, but don't update last_updated)
	config.NormalizeParserConfig(parserConfig, false)

	// Serialize in version 2 format (version inside ParserConfig, not at top level)
	configToSerialize := map[string]interface{}{
		"ParserConfig": parserConfig.ParserConfig,
	}
	data, err := json.MarshalIndent(configToSerialize, "", build.IndentBase)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// GenerateTagPrefix returns tag prefix by common 1-based index: 1:, 2:, 3:, ...
// Index is shared across all sources (subscriptions then connection-only blocks).
func GenerateTagPrefix(index int) string {
	return fmt.Sprintf("%d:", index)
}

// nodeLinksFromEmit копирует карту эмиссии в форму состояния.
func nodeLinksFromEmit(in map[string]configtypes.NodeLink) map[string]corestate.NodeLink {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]corestate.NodeLink, len(in))
	for tag, link := range in {
		out[tag] = corestate.NodeLink{FolderID: link.FolderID, Tag: link.Tag}
	}
	return out
}

// TailscaleRemoteRootOf — корень состояния tailnet НА МАШИНЕ цели модели
// (SPEC 122) для эмиссии узлов: у Local всегда пусто (локальный корень), у
// машины — её TailscaleStateDir. Единая точка для сборки (ParseAndPreview) и
// превью окна (вкладка JSON источника, выгрузка папки, Add server), чтобы
// они не разошлись. SPEC 178: раньше корень жил в глобале с момента открытия
// окна и протекал в сборку другой цели.
func TailscaleRemoteRootOf(model *wizardmodels.WizardModel) string {
	if model == nil || !model.Target.IsRemote() {
		return ""
	}
	return model.Target.TailscaleStateDir
}

// BuildTargetOf — машина-цель сборки узлов (SPEC 186): её ОС и версия её ядра
// из кэша паспорта демона. У Local — nil: работают локальные пробы ядра.
// Единая точка для
// сборки (ParseAndPreview) и пула узлов окна.
func BuildTargetOf(model *wizardmodels.WizardModel) *config.BuildTarget {
	if model == nil || !model.Target.IsRemote() {
		return nil
	}
	target := model.Target.Normalized()
	bt := &config.BuildTarget{GOOS: target.GOOS}
	if build.CoreVersionForTarget != nil {
		bt.CoreVersion = build.CoreVersionForTarget(target)
	}
	return bt
}

// generatorOptions — шаблон и Settings окна для генератора узлов: правка
// вкладки Settings действует до сохранения, шаблон — уже под ОС цели.
func generatorOptions(model *wizardmodels.WizardModel) config.DirectionBuildOptions {
	return config.NewDirectionBuildOptions(model.TemplateData, model.SettingsVars, model.Target)
}

// generatorParserConfig — одноразовая проекция модели в вход генератора
// outbound'ов (SPEC 117): ровно то, что видит ParseAndPreview. Вынесена
// отдельно, чтобы проверка сохранения detour на главное Направление
// (main_direction_guard.go) судила по тому же входу, что и сборка.
func generatorParserConfig(model *wizardmodels.WizardModel) (config.ParserConfig, error) {
	parserConfig := *model.AsParserConfig()

	// Validate ParserConfig structure
	if err := ValidateParserConfig(&parserConfig); err != nil {
		return config.ParserConfig{}, err
	}

	// SPEC 178: корень состояния tailnet — свойство цели этого окна, а не
	// глобал: у Local пусто (локальный корень), у машины — путь на ней.
	parserConfig.TailscaleRemoteStateDirRoot = TailscaleRemoteRootOf(model)
	// SPEC 186: гейт узлов — по машине цели, а не по этому компьютеру.
	parserConfig.BuildTarget = BuildTargetOf(model)
	if model.TemplateData != nil {
		wizardmodels.ReconcileRuleOrder(model)
		rules := wizardmodels.EmitStateRulesInAxisOrder(model.RuleOrder, model.PresetRefs, model.CustomRules)
		build.PrepareOutboundsForGenerator(&parserConfig, rules, model.TemplateData, model.Target)
	}

	return parserConfig, nil
}

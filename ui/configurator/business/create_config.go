// Package business содержит бизнес-логику визарда конфигурации.
//
// Файл create_config.go генерирует финальную конфигурацию sing-box из единого шаблона и модели визарда.
//
// BuildTemplateConfig собирает конфигурацию:
//  1. Нормализует ParserConfig (версия, last_updated)
//  2. Для каждой секции config из шаблона:
//     - outbounds: вставляет сгенерированные outbounds перед статическими
//     - route: база из шаблона (статические rules/rule_set, final из шаблона), затем правила и rule_set из custom_rules модели
//     - остальные секции: форматирует как есть
//  3. Оборачивает всё в JSONC с блоком @ParserConfig
//
// Используется в:
//   - presenter_save.go — для генерации конфигурации при сохранении
//   - presenter_async.go — для генерации preview конфигурации
package business

import (
	"encoding/json"
	"fmt"
	"strings"

	corepkg "singbox-launcher/core"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// PresetGlobalVars — глобальные переменные для тела пресета в визарде:
// сохранённые значения SettingsVars плюс дефолты шаблона для имён, которых
// пользователь не трогал.
//
// Правило одно со сборкой (build.PresetMergeContext, template.VarValuesFor):
// превью пресета, строки DNS-вкладки и «конвертировать в свои правила»
// обязаны видеть те же значения, что уйдут в config.json. Иначе у модели без
// `tun` превью показывало sniff с `inbound: []`, а конвертация навсегда
// вписывала его в пользовательское правило.
func PresetGlobalVars(model *wizardmodels.WizardModel) map[string]string {
	if model == nil {
		return nil
	}
	if model.TemplateData == nil {
		return model.SettingsVars
	}
	td := model.TemplateData
	return wizardtemplate.VarValuesFor(td.Vars, model.SettingsVars, td.RawTemplate, model.Target)
}

// PresetGlobalDecls — объявления переменных шаблона для тела пресета
// (SPEC 143 Т2): обходчику объявляются все они, чтобы пустая глобаль давала
// Dropped ключа, а не литерал "@name". nil — шаблона нет.
func PresetGlobalDecls(model *wizardmodels.WizardModel) []wizardtemplate.TemplateVar {
	if model == nil || model.TemplateData == nil {
		return nil
	}
	return model.TemplateData.Vars
}

// MaterializeSecretsIfNeeded гарантирует SettingsVars непустую map'у и
// делегирует материализацию всех type:"secret" var в `core/build`. Тонкая
// обёртка для двух callsites — preview build + EffectiveConfigSection.
func MaterializeSecretsIfNeeded(model *wizardmodels.WizardModel) {
	if model == nil {
		return
	}
	if model.SettingsVars == nil {
		model.SettingsVars = make(map[string]string)
	}
	build.MaterializeSecretsInVars(model.TemplateData, model.SettingsVars)
}

// BuildPreviewConfig собирает config.json для preview-вкладки визарда.
//
// Wizard-only API: конвертит `WizardModel` → `build.BuildContext` и зовёт
// `core/build.BuildConfig` с `ForPreview=true` (включает preview-truncation
// для больших подписок: >30 нод рендерится сводным комментарием вместо inline).
//
// Единственный продуктивный callsite — `presenter_async.UpdateTemplatePreviewAsync`.
// Save / Update / Restart pre-rebuild идут напрямую через `core/build.BuildConfig`
// без участия этой функции (см. SPEC 045 фазы 5.A/5.B/5.C).
func BuildPreviewConfig(model *wizardmodels.WizardModel) (string, error) {
	return buildConfigFromModel(model, true)
}

// buildConfigFromModel — общее тело preview/remote-сборки. forPreview
// управляет только truncation'ом больших подписок; всё остальное (таргет,
// пресеты, DNS-порядок) одинаково, поэтому экспортируемый конфиг гарантированно
// совпадает с тем, что показано в превью.
func buildConfigFromModel(model *wizardmodels.WizardModel, forPreview bool) (string, error) {
	res, err := buildConfigWithExclusions(model, forPreview)
	return string(res.ConfigJSON), err
}

// SnapshotForBuild — снимок модели для сборки конфига в фоне. Только UI-поток.
//
// Скаляры DNS, секреты и порядок правил доводятся в самой модели, до копии:
// секрет, придуманный лишь в снимке, следующая сборка придумала бы заново.
func SnapshotForBuild(model *wizardmodels.WizardModel) *wizardmodels.WizardModel {
	if model != nil && model.TemplateData != nil {
		SyncDNSModelToSettingsVars(model)
		MaterializeSecretsIfNeeded(model)
		wizardmodels.ReconcileRuleOrder(model)
		wizardmodels.ReconcileDNSRuleOrder(model)
	}
	return model.Snapshot()
}

// buildConfigWithExclusions — то же тело, но отдаёт весь build.Result: потери
// последнего рубежа (SPEC 115) и предупреждения шаблона (SPEC 143). Отдельная
// функция, а не лишний возврат у всех вызывающих: они нужны ровно одному
// пути — сборке для отчёта «Итога», и навязывать их превью с remote-экспортом
// значило бы заставить их молча их выбрасывать.
func buildConfigWithExclusions(model *wizardmodels.WizardModel, forPreview bool) (build.Result, error) {
	if model == nil || model.TemplateData == nil {
		return build.Result{}, fmt.Errorf("template data not available")
	}

	// Mutates model.SettingsVars: материализует dns_* + секреты.
	SyncDNSModelToSettingsVars(model)
	MaterializeSecretsIfNeeded(model)

	// Гейт «нечего собирать» — по canonical-модели, не по строковому кэшу
	// (SPEC 117 C6).
	if len(model.Sources) == 0 {
		return build.Result{}, fmt.Errorf("ParserConfig is empty and no template available")
	}

	ctx := build.BuildContext{
		Template: model.TemplateData,
		// SPEC 097: без Target превью remote-модели рендерило бы LOCAL-конфиг
		// (clash_api на месте, find_process=true, singbox-tun0) — ровно то,
		// чего пользователь не увидит после деплоя. Preview обязан совпадать
		// с тем, что реально соберётся для таргета.
		Target: model.Target,
		Vars:   model.SettingsVars,
		Cache:  inMemoryCacheFromModel(model),
		Stats: build.PreviewStats{
			NodesCount:           model.OutboundStats.NodesCount,
			LocalSelectorsCount:  model.OutboundStats.LocalSelectorsCount,
			GlobalSelectorsCount: model.OutboundStats.GlobalSelectorsCount,
			EndpointsCount:       model.OutboundStats.EndpointsCount,
		},
		ForPreview: forPreview,
		DNS: build.DNSConfig{
			Servers: model.DNSServers,
			// SPEC 062: user DNS rules now flow through ctx.Preset.DNS.Rules
			// (populated below via SyncDNSByOrderToState) so they emit in
			// DNSRuleOrder, NOT before preset rules.
			Final:    model.DNSFinal,
			Strategy: model.DNSStrategy,
			// SPEC: IndependentCache removed (sing-box 1.14 deprecation).
		},
		Route: routeConfigFromModel(model),
	}

	// SPEC 053/055: Preview tab must show the SAME config that Save/Apply
	// would produce — preset-refs (Block Ads, Russian, etc) need to appear
	// in route.rules. Previously ctx.Preset was zero-value → presets ignored
	// in preview → user thought config was broken.
	// Reconcile model.RuleOrder → v6.Rule[] via same Sync helpers that
	// CreateStateFromModel uses on Save.
	wizardmodels.ReconcileRuleOrder(model)
	rulesV6 := wizardmodels.EmitStateRulesInAxisOrder(
		model.RuleOrder, model.PresetRefs, model.CustomRules,
	)
	templateDNSTags := ExtractTemplateDNSTags(model.TemplateData)
	// SPEC 062-F-N: same order-aware DNS sync as CreateStateFromModel so
	// preview matches what Save would emit (preset + user rules interleaved
	// per DNSRuleOrder).
	wizardmodels.ReconcileDNSRuleOrder(model)
	dnsV6 := wizardmodels.SyncDNSByOrderToState(
		model.DNSRuleOrder,
		model.PresetRefs,
		model.DNSUserRules,
		model.DNSServers,
		model.DNSRulesText,
		model.DNSTemplateOverrides,
		templateDNSTags,
	)
	// SPEC 129: значения переменных шаблонных серверов — полем записи, как
	// у сохранения: превью обязано собрать то же, что уйдёт в config.json.
	wizardmodels.ApplyDNSTemplateVarsToState(&dnsV6, model.DNSTemplateVars)
	// Зеркало Save-пути (core/config_service.go::dnsConfigForUpdate): при
	// активном v6 servers/rules идут ТОЛЬКО через ctx.Preset.DNS →
	// ResolveDNS, где template-серверы получают подстановку своих
	// переменных. Прежний код дублировал их и в ctx.DNS.Servers: сырое тело
	// с плейсхолдерами эмитилось первым, дедуп по тегу выбрасывал
	// подставленную версию — и превью с remote-деплоем уносили literal
	// `@dns_ip`, на котором удалённое ядро отвергало конфиг.
	if len(dnsV6.Servers) > 0 || len(dnsV6.Rules) > 0 || len(rulesV6) > 0 {
		ctx.DNS.Servers = nil
	}
	ctx.Preset = build.PresetMergeContext{
		Target:              model.Target,
		Presets:             model.TemplateData.Presets,
		Rules:               rulesV6,
		DNS:                 dnsV6,
		DataDir:             model.DataDir,
		TemplateDNSDefaults: ParseTemplateDNSDefaults(model.TemplateData),
		// SPEC 106 (G3): тело пресета видит глобальные переменные шаблона для
		// имён, которых не объявило у себя — настройка со вкладки Settings
		// (@tun, @resolve_strategy) не дублируется в каждом пресете.
		GlobalVars: ctx.Vars,
		// SPEC 109: ОБЪЯВЛЕНИЯ переменных — из них подстановка в теле
		// DNS-сервера берёт тип и дефолт. GlobalVars выше несёт только значения.
		TemplateVars: model.TemplateData.Vars,
		// SPEC 129: объявления переменных шаблонных DNS-серверов по тегу.
		DNSServerVars: model.TemplateData.DNSServerVars,
	}
	// Как в боевом пути: правило, чей набор не скачан, в конфиг не попадает.
	// Файл ищется у нас, путь пишется тот, что увидит ядро цели.
	ctx.Preset.SrsCachedPaths = build.DropUncachedSrsPaths(
		build.CollectSrsCachedPaths(rulesV6, model.DataDir, model.ResourceDir), ctx.Preset.RuleSetFileDir())

	return build.BuildConfig(ctx)
}

// BuildFinalReportConfig — сборка В ПАМЯТИ для вкладки «Итог» (SPEC 115 §1).
//
// Полный конвейер БЕЗ записи config.json и без перезапуска ядра: тот же
// build.BuildConfig, что у боевой сборки, ForPreview=false. Именно
// ForPreview=false здесь принципиален — preview-режим пропускает
// граф-санитайзер (последний рубеж), а половина записей отчёта родом как раз
// оттуда: «Итог» с усечённым конвейером обещал бы чистую сборку там, где
// боевая снимает узлы. Параллельной реализации конвейера тут нет и быть не
// может (память проекта: расхождение превью и боевой сборки — свой класс
// багов).
//
// Записи отчёта доливаются здесь же: парсерная стадия свои уже положила
// (ParseAndPreview), последний рубеж отдаёт исключения только сейчас. Признак
// «отчёт готов» ставится в самом конце — сборка, упавшая по дороге, отчёта не
// даёт, и Save на «Итоге» остаётся закрытой.
//
// Обе половины конвейера пишут в ОДНУ попытку — ту, что открыла парсерная
// стадия (model.BuildReportGen). Своей попытки здесь не открывается: она
// стёрла бы парсерные записи (source_excluded, chain_failed, naive_degraded), и
// отчёт объявил бы готовой свою половину причин. Нулевой номер — признак того,
// что парсерной стадии не было вовсе; сборка на нём отказывается, а не молча
// показывает половинчатый отчёт.
//
// Возвращает номер попытки: гейт Save обязан сверять его с реестром, иначе
// «готов» может относиться уже к чужой сборке (фоновое авто-обновление
// подписок — параллельный писатель того же реестра).
//
// Функция ходит по всему конвейеру и на большой подписке занимает секунды —
// звать её с UI-потока нельзя, а из фона — только со снимком (SnapshotForBuild).
func BuildFinalReportConfig(model *wizardmodels.WizardModel) (string, config.BuildGeneration, error) {
	if model == nil {
		return "", 0, fmt.Errorf("no wizard model")
	}
	gen := model.BuildReportGen
	if gen == 0 {
		return "", 0, fmt.Errorf("subscriptions were not parsed for this build attempt")
	}
	res, err := buildConfigWithExclusions(model, false)
	if err != nil {
		return "", gen, err
	}
	corepkg.FeedBuildReportFromBuild(gen, res)
	feedRuleTargetResets(gen, model)
	text := string(res.ConfigJSON)
	if !config.FinishBuildReport(gen) {
		// Попытку обогнали, пока шла сборка: правка модели (инвалидация) или
		// другой писатель реестра. Показывать её отчёт нельзя — в реестре лежит
		// уже не он.
		return "", gen, fmt.Errorf("build report superseded by a newer attempt")
	}
	return text, gen, nil
}

// feedRuleTargetResets — в отчёт: route.final и правило, чью цель загрузка
// заменила на прямой выход. Сборка такой потери не видит: в модели уже новая цель. Правило, которому
// выбрали другую цель, выключенное или удалённое не называется.
func feedRuleTargetResets(gen config.BuildGeneration, model *wizardmodels.WizardModel) {
	var entries []config.BuildReportEntry
	if old := model.FinalTargetReset; old != "" && model.SelectedFinalOutbound == wizardmodels.DefaultOutboundTag {
		entries = append(entries, config.BuildReportEntry{
			Kind: config.BuildReportEmitDegraded,
			Reason: locale.Tf("Default direction is now \"%s\": its target \"%s\" is not a Direction. Choose another one on the Rules tab.",
				wizardmodels.DefaultOutboundTag, old),
		})
	}
	for _, r := range model.RuleTargetResets {
		if !r.Rule.Enabled || r.Rule.SelectedOutbound != wizardmodels.DefaultOutboundTag || !containsRule(model.CustomRules, r.Rule) {
			continue
		}
		name := r.Rule.Rule.Label
		if name == "" {
			name = locale.T("(unnamed rule)")
		}
		entries = append(entries, config.BuildReportEntry{
			Kind: config.BuildReportEmitDegraded,
			Reason: locale.Tf("Rule \"%s\" now goes to \"%s\": its target \"%s\" is not a Direction or one of your servers. Choose a target on the Rules tab.",
				name, wizardmodels.DefaultOutboundTag, r.Target),
		})
	}
	config.AddBuildReportEntries(gen, entries)
}

func containsRule(rules []*wizardmodels.RuleState, rule *wizardmodels.RuleState) bool {
	for _, r := range rules {
		if r == rule {
			return true
		}
	}
	return false
}

// BuildRemoteConfig собирает config.json для УДАЛЁННОЙ машины (SPEC 097).
//
// Отличие от BuildPreviewConfig — ForPreview=false: без preview-truncation
// больших подписок, то есть на выходе полный конфиг, годный для деплоя.
// Вызывающий (presenter_save) пишет результат в bin/remote-config.json.
//
// Потери сборки идут в попытку отчёта, которую открыл разбор узлов, как у
// «Итога». Попытку обогнали — конфиг от этого не хуже: показать нечего, и только.
//
// Из фона — только со снимком (SnapshotForBuild).
func BuildRemoteConfig(model *wizardmodels.WizardModel) (string, error) {
	res, err := buildConfigWithExclusions(model, false)
	if err != nil {
		return "", err
	}
	corepkg.FeedBuildReportFromBuild(model.BuildReportGen, res)
	feedRuleTargetResets(model.BuildReportGen, model)
	config.FinishBuildReport(model.BuildReportGen)
	return string(res.ConfigJSON), nil
}

// inMemoryCacheFromModel конвертит model.GeneratedOutbounds/.GeneratedEndpoints
// (legacy []string format с `\t`-префиксом и trailing `,`) в build.ParsedCache.
// Используется только preview-путём (Save не строит config из этих полей).
func inMemoryCacheFromModel(model *wizardmodels.WizardModel) *build.ParsedCache {
	// Поля записи узлов (D-134) и происхождение — как у кэша боевой сборки
	// (rebuild_snapshot). Без первых превью раскрыло бы обход узлов с другими
	// флагами; без второго сборка не отличает узел подписки от своего сервера.
	pc := &build.ParsedCache{RecordFlags: model.GeneratedRecordFlags, NodeOrigins: model.GeneratedNodeOrigins}
	for _, s := range model.GeneratedOutbounds {
		cleaned := strings.TrimSpace(strings.TrimRight(s, ",\n\r\t "))
		if cleaned == "" {
			continue
		}
		pc.Outbounds = append(pc.Outbounds, json.RawMessage(cleaned))
	}
	for _, s := range model.GeneratedEndpoints {
		cleaned := strings.TrimSpace(strings.TrimRight(s, ",\n\r\t "))
		if cleaned == "" {
			continue
		}
		pc.Endpoints = append(pc.Endpoints, json.RawMessage(cleaned))
	}
	return pc
}

// routeConfigFromModel — выбранные в окне route.final и резолвер по умолчанию.
// Правила сюда не входят: их эмитит MergePresetsIntoRoute из ctx.Preset.Rules.
func routeConfigFromModel(model *wizardmodels.WizardModel) build.RouteConfig {
	return build.RouteConfig{
		FinalOutbound:             model.SelectedFinalOutbound,
		DefaultDomainResolver:     model.DefaultDomainResolver,
		OmitDefaultDomainResolver: model.DefaultDomainResolverUnset,
	}
}

// EffectiveConfigSection returns merged template JSON for one top-level
// config key (e.g. "experimental"). Используется UI-кодом, которому нужно
// прочитать конкретную секцию шаблона с применёнными vars (но без
// перестроения всего config'а через BuildConfig).
func EffectiveConfigSection(model *wizardmodels.WizardModel, sectionKey string) (json.RawMessage, bool, error) {
	if model == nil || model.TemplateData == nil {
		return nil, false, fmt.Errorf("no template data")
	}
	MaterializeSecretsIfNeeded(model)
	// secrets уже материализованы выше — effectiveTemplate(..., false).
	config, _ := effectiveTemplate(model, false)
	raw, ok := config[sectionKey]
	return raw, ok, nil
}

// Package business содержит бизнес-логику визарда конфигурации.
//
// Файл create_config.go готовит входы сборки config.json из модели визарда.
// Саму сборку ведёт core/build, запись потерь в отчёт — core.
package business

import (
	"encoding/json"
	"fmt"

	corepkg "singbox-launcher/core"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/mixin"
	wizardtemplate "singbox-launcher/core/template"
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
// делегирует материализацию всех type:"secret" var в `core/build`. Зовётся на
// живой модели — при загрузке состояния, перед снимком для сборки и перед
// чтением секций шаблона: придуманный секрет обязан остаться в ней.
func MaterializeSecretsIfNeeded(model *wizardmodels.WizardModel) {
	if model == nil {
		return
	}
	if model.SettingsVars == nil {
		model.SettingsVars = make(map[string]string)
	}
	build.MaterializeSecretsInVars(model.TemplateData, model.SettingsVars)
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

// buildModelConfig собирает конфиг модели и пишет потери сборки в попытку
// отчёта, которую открыл разбор узлов (model.BuildReportGen).
func buildModelConfig(model *wizardmodels.WizardModel) (build.Result, error) {
	if model == nil || model.TemplateData == nil {
		return build.Result{}, fmt.Errorf("template data not available")
	}
	// Гейт «нечего собирать» — по canonical-модели, не по строковому кэшу
	// (SPEC 117 C6).
	if len(model.Sources) == 0 {
		return build.Result{}, fmt.Errorf("ParserConfig is empty and no template available")
	}
	res, err := corepkg.BuildConfigReported(model.BuildReportGen, modelBuildInputs(model))
	model.MixinChangedTags = res.MixinChangedTags
	return res, err
}

// BuildBeforeMixins — конфиг модели до миксинов: по нему окно считает
// совпадения, подсказки и предпросмотр. В отчёт сборки не пишет. Из фона —
// только со снимком (SnapshotForBuild).
func BuildBeforeMixins(model *wizardmodels.WizardModel) (*mixin.Config, error) {
	if model == nil || model.TemplateData == nil || len(model.Sources) == 0 {
		return nil, fmt.Errorf("nothing to build yet")
	}
	text, err := build.BuildBeforeMixins(modelBuildInputs(model))
	if err != nil {
		return nil, err
	}
	return mixin.ParseConfig(text)
}

// modelBuildInputs — входы сборки из модели окна: вкладка Final и конфиг
// машины. Парный переходник файла состояния — core.stateBuildInputs; что
// из входов выводится, считает build.Inputs.
//
// Правила и DNS переводятся в форму состояния теми же функциями, что у Save
// (CreateStateFromModel). Скаляры DNS, секреты и порядок правил доводятся в
// самой модели; из фона — только со снимком.
func modelBuildInputs(model *wizardmodels.WizardModel) build.Inputs {
	SyncDNSModelToSettingsVars(model)
	wizardmodels.ReconcileRuleOrder(model)
	wizardmodels.ReconcileDNSRuleOrder(model)
	dns := wizardmodels.SyncDNSByOrderToState(
		model.DNSRuleOrder,
		model.PresetRefs,
		model.DNSUserRules,
		model.DNSServers,
		model.DNSRulesText,
		model.DNSTemplateOverrides,
		ExtractTemplateDNSTags(model.TemplateData),
	)
	// SPEC 129: значения переменных шаблонных серверов — полем записи.
	wizardmodels.ApplyDNSTemplateVarsToState(&dns, model.DNSTemplateVars)
	in := modelGraphInputs(model)
	in.Rules = wizardmodels.EmitStateRulesInAxisOrder(model.RuleOrder, model.PresetRefs, model.CustomRules)
	in.DNS = dns
	in.DNSFinal, in.DNSStrategy = model.DNSFinal, model.DNSStrategy
	in.DataDir, in.ResourceDir = model.DataDir, model.ResourceDir
	in.Mixins = model.Mixins
	return in
}

// modelGraphInputs — часть входов, от которой зависят теги и группы конфига:
// шаблон, Settings, узлы, конечное направление. Её хватает пометкам целей
// (build.CollectRuleTargets), которые считаются на каждый разбор.
func modelGraphInputs(model *wizardmodels.WizardModel) build.Inputs {
	return build.Inputs{
		Template: model.TemplateData,
		Target:   model.Target,
		Vars:     model.SettingsVars,
		Nodes:    inMemoryCacheFromModel(model),
		Route: build.RouteConfig{
			FinalOutbound:         model.SelectedFinalOutbound,
			DefaultDomainResolver: model.DefaultDomainResolver,
		},
		Directions: model.GlobalOutbounds,
	}
}

// BuildFinalReportConfig — сборка В ПАМЯТИ для вкладки «Итог» (SPEC 115 §1).
//
// Полный конвейер БЕЗ записи config.json и без перезапуска ядра: та же
// BuildConfigReported, что у боевой сборки. Режим ForPreview здесь не годится:
// он пропускает граф-санитайзер (последний рубеж), а половина записей отчёта
// родом как раз оттуда: «Итог» с усечённым конвейером обещал бы чистую сборку
// там, где боевая снимает узлы.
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
	res, err := buildModelConfig(model)
	if err != nil {
		return "", gen, err
	}
	text := string(res.ConfigJSON)
	if !config.FinishBuildReport(gen) {
		// Попытку обогнали, пока шла сборка: правка модели (инвалидация) или
		// другой писатель реестра. Показывать её отчёт нельзя — в реестре лежит
		// уже не он.
		return "", gen, fmt.Errorf("build report superseded by a newer attempt")
	}
	return text, gen, nil
}

// BuildRemoteConfig собирает config.json для УДАЛЁННОЙ машины (SPEC 097).
//
// На выходе полный конфиг, годный для деплоя. Вызывающий (presenter_save) пишет результат в bin/remote-config.json.
//
// Потери сборки идут в попытку отчёта, которую открыл разбор узлов, как у
// «Итога». Попытку обогнали — конфиг от этого не хуже: показать нечего, и только.
//
// Из фона — только со снимком (SnapshotForBuild).
func BuildRemoteConfig(model *wizardmodels.WizardModel) (string, error) {
	res, err := buildModelConfig(model)
	if err != nil {
		return "", err
	}
	config.FinishBuildReport(model.BuildReportGen)
	return string(res.ConfigJSON), nil
}

// inMemoryCacheFromModel — узлы последнего разбора модели для сборки и для
// обхода узлов в экранах. Подпись узла остаётся комментарием.
func inMemoryCacheFromModel(model *wizardmodels.WizardModel) *build.ParsedCache {
	return build.NewParsedCache(model.GeneratedOutbounds, model.GeneratedEndpoints,
		model.GeneratedNodeOrigins, model.GeneratedRecordFlags, true)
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

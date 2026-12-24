// File inputs.go — входы сборки config.json: одна функция собирает из них
// BuildContext и для этого компьютера, и для окна Конфигуратора с машинами.
package build

import (
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/mixin"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// Inputs — то, чем источники сборки отличаются друг от друга: файл состояния
// (core.stateBuildInputs) и модель окна (business.modelBuildInputs). Всё, что
// из этих данных выводится, считает Context — по сторонам этого не писать.
type Inputs struct {
	Template *template.TemplateData
	Target   template.TargetSpec

	// Vars — значения Settings. Context дописывает сюда недостающие секреты:
	// у модели окна значение обязано пережить сборку, иначе следующая придумает
	// новое.
	Vars map[string]string

	// Nodes — узлы и группы эмиссии (NewParsedCache). nil — без узлов.
	Nodes *ParsedCache

	// Rules — правила маршрута в порядке оси, DNS — серверы и правила DNS.
	Rules []state.Rule
	DNS   state.DNSOptions

	// DNSFinal, DNSStrategy — скаляры DNS поверх шаблона; пусто — см.
	// MergeDNSSection.
	DNSFinal    string
	DNSStrategy string

	// Route — конечное направление и резолвер поверх шаблона. Состояние поле не
	// заполняет: его значения приходят переменными (`@route_final`,
	// `@dns_default_domain_resolver`). SwitchedOff заполняет Context.
	Route RouteConfig

	// Directions — Направления профиля: выключенное называется причиной в
	// отчёте.
	Directions []configtypes.Direction

	// Mixins — правки готового конфига, в порядке применения.
	Mixins []mixin.Mixin

	// DataDir — где лаунчер держит файлы наборов; ResourceDir — их каталог на
	// удалённой машине, у этого компьютера пусто.
	DataDir     paths.DataDir
	ResourceDir string
}

// Build собирает config.json из входов.
func Build(in Inputs) (Result, error) { return BuildConfig(in.Context()) }

// graphContext — часть BuildContext, которой хватает тегам, группам и конечному
// направлению: без правил, DNS и обращений к диску.
func (in Inputs) graphContext() BuildContext {
	route := in.Route
	route.SwitchedOff = SwitchedOffDirections(in.Directions)
	return BuildContext{
		Template: in.Template.ForTarget(in.Target),
		Target:   in.Target,
		Vars:     in.Vars,
		Cache:    in.Nodes,
		Route:    route,
	}
}

// Context готовит BuildContext: пресеты под ОС цели, секреты, объявления
// переменных, библиотеку DNS шаблона и скачанные наборы правил.
func (in Inputs) Context() BuildContext {
	ctx := in.graphContext()
	td := ctx.Template
	MaterializeSecretsInVars(td, in.Vars)

	preset := PresetMergeContext{
		Target:              in.Target,
		Rules:               in.Rules,
		DNS:                 in.DNS,
		DataDir:             in.DataDir,
		TemplateDNSDefaults: TemplateDNSLibrary(td),
		// Тело пресета видит глобальные переменные для имён, которых не
		// объявило у себя (SPEC 106).
		GlobalVars: in.Vars,
	}
	if td != nil {
		preset.Presets = td.Presets
		// Объявления, а не значения: из них подстановка берёт тип и умолчание
		// (SPEC 109, SPEC 129).
		preset.TemplateVars = td.Vars
		preset.DNSServerVars = td.DNSServerVars
	}
	// Правило, чей набор не скачан, в конфиг не попадает (SPEC 185 §2.2). Файл
	// ищется у лаунчера, путь пишется тот, что увидит ядро цели.
	preset.SrsCachedPaths = DropUncachedSrsPaths(
		CollectSrsCachedPaths(in.Rules, in.DataDir, in.ResourceDir), preset.RuleSetFileDir())

	ctx.DNS = DNSConfig{Final: in.DNSFinal, Strategy: in.DNSStrategy}
	ctx.Preset = preset
	ctx.Mixins = in.Mixins
	return ctx
}

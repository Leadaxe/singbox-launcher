// Package template содержит функциональность загрузки и парсинга шаблонов конфигурации.
//
// Файл loader.go загружает единый шаблон конфигурации (wizard_template.json) и преобразует
// его в TemplateData для использования визардом.
//
// Шаблон содержит секции:
//   - parser_config — конфигурация парсера подписок (JSON-объект)
//   - config — основной конфиг sing-box (после применения params)
//   - dns_options (опционально) — дефолты вкладки DNS во визарде (не sing-box)
//   - selectable_rules — правила маршрутизации для визарда (с platforms и rule_set)
//   - params — платформозависимые параметры (применяются по runtime.GOOS)
//
// LoadTemplateData выполняет:
//  1. Чтение и валидацию JSON файла шаблона
//  2. Применение params для текущей платформы (replace/prepend/append)
//  3. Фильтрацию selectable_rules по platforms
//  4. Извлечение defaultFinal из config.route.final; default_domain_resolver из dns_options (default_domain_resolver или route.default_domain_resolver) или config.route
//  5. Парсинг config в упорядоченные секции для генератора
//
// Используется в:
//   - business/template_loader.go — DefaultTemplateLoader использует LoadTemplateData
//   - business/create_config.go — TemplateData используется при генерации финальной конфигурации
package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
)

// TemplateFileName — единственный файл шаблона для всех платформ.
// Re-export of constants.WizardTemplateFileName so callers in ui/wizard
// don't have to import internal/constants directly.
const TemplateFileName = constants.WizardTemplateFileName

// TemplateData — данные шаблона, подготовленные для визарда.
type TemplateData struct {
	// ParserConfig — JSON-текст блока parser_config (обернут в ParserConfig) для отображения и редактирования в визарде.
	//
	// Хранится как строка по следующим причинам:
	//   - Используется в UI (текстовое поле) — нужна строка для отображения и редактирования
	//   - Используется в бизнес-логике — парсится в структуру config.ParserConfig при необходимости
	//   - Хранение строки эффективнее, чем сериализация структуры каждый раз для UI
	//   - Строка уже содержит валидный JSON с оберткой {"ParserConfig": {...}}, готовый для парсинга
	ParserConfig string

	// Config — секции основного конфига (после применения params), сохраняя порядок из шаблона.
	Config map[string]json.RawMessage

	// ConfigOrder — порядок секций конфига (log, dns, inbounds, ...).
	ConfigOrder []string

	// RawConfig и Params — исходный config и params из шаблона; при сборке применяются заново с учётом vars / Settings.
	RawConfig json.RawMessage
	Params    []TemplateParam
	// Vars — объявления переменных шаблона; RawTemplate — полный JSON файла для default_node и ResolveTemplateVars.
	Vars []TemplateVar
	// Sections — разделы объявлений (SPEC 183): заголовки групп строк
	// Settings. nil у шаблона в плоской форме vars[]; связь с переменной —
	// TemplateVar.Section.
	Sections    []TemplateSection
	RawTemplate json.RawMessage `json:"-"`

	// Presets — параметризованные preset bundles (SPEC 053). Единственный источник
	// rule-библиотеки. Старая параллельная секция SelectableRules[] удалена
	// (SPEC 053): preset-ref правила хранятся в state.Rules (kind=preset),
	// custom (inline/srs) правила создаются юзером через +Add Rule.
	Presets []Preset

	// AllPresets — те же пресеты ДО платформенного фильтра. Presets отобраны
	// под ОС лаунчера; сборка для чужой машины берёт отбор под её ОС через
	// ForTarget (SPEC 186).
	AllPresets []Preset

	// PresetWarnings — non-fatal warnings от LoadPresets (validation issues).
	// Логируются callsite'ом через debuglog.
	PresetWarnings []PresetWarning

	// DefaultFinal — outbound по умолчанию из config.route.final.
	DefaultFinal string

	// DefaultDomainResolver — тег для route.default_domain_resolver: сначала из dns_options, иначе из config.route (после apply params).
	DefaultDomainResolver string

	// DNSOptionsRaw — секция dns_options из шаблона (не sing-box); визард читает отсюда список DNS-серверов и правила при наличии.
	DNSOptionsRaw json.RawMessage `json:"-"`

	// DNSServerVars — объявления переменных шаблонных DNS-серверов по тегу
	// (SPEC 129): локальные имена (`outbound`, `dns_ip`), как их объявила
	// вложенная запись `dns_options.servers`. Значения живут в записи
	// состояния `dns.servers[kind=template].vars`; тело сервера держит
	// локальные `@name`. У плоской записи объявлений нет — ключа тоже.
	DNSServerVars map[string][]TemplateVar `json:"-"`

	// PresetNodes — узлы конфига для раскрытия for_each_node* (LxBox §578): не
	// часть шаблона, а вход сборки. Заполняет сборка (PresetMergeContext),
	// когда состав узлов окончателен и финальные теги назначены; nil —
	// пресеты с for_each_node* ничего не выдают.
	PresetNodes []PresetNode `json:"-"`
}

// GlobalOutbounds возвращает типизированный slice template's global outbounds
// (template.parser_config.outbounds[]). Decodes lazily из ParserConfig JSON
// строки. Используется resolver'ом для lookup body referenced template entries
// (SPEC 058-R-N), а также UI код'ом для seed/restore.
//
// Возвращает nil если ParserConfig пуст или не парсится.
func (td *TemplateData) GlobalOutbounds() []configtypes.Direction {
	if td == nil || td.ParserConfig == "" {
		return nil
	}
	var pc configtypes.ParserConfig
	if err := json.Unmarshal([]byte(td.ParserConfig), &pc); err != nil {
		return nil
	}
	return pc.ParserConfig.Outbounds
}

// RequiredOutboundTags возвращает set tag'ов с `required: true` в
// template.parser_config.outbounds[]. Читает через типизированный
// GlobalOutbounds() — Direction имеет top-level Required field.
//
// Legacy fallback: если в template'е остались entries с устаревшим
// `wizard.required: 1` (до wizard wrapper cleanup'а), парсим их через
// raw map'у в fallback.
func (td *TemplateData) RequiredOutboundTags() map[string]bool {
	if td == nil || td.ParserConfig == "" {
		return nil
	}
	out := make(map[string]bool)
	// Primary path — typed Required field.
	for _, ob := range td.GlobalOutbounds() {
		if ob.Required && ob.Tag != "" {
			out[ob.Tag] = true
		}
	}
	// Legacy fallback — wizard.required:1 (только для tag'ов которых ещё нет в out).
	var raw struct {
		ParserConfig struct {
			Outbounds []map[string]interface{} `json:"outbounds"`
		} `json:"ParserConfig"`
	}
	if err := json.Unmarshal([]byte(td.ParserConfig), &raw); err != nil {
		return out
	}
	for _, ob := range raw.ParserConfig.Outbounds {
		tag, _ := ob["tag"].(string)
		if tag == "" || out[tag] {
			continue
		}
		wiz, _ := ob["wizard"].(map[string]interface{})
		if wiz == nil {
			continue
		}
		// wizard.required может быть bool true ИЛИ числовая 1 (legacy template'ы).
		isReq := false
		switch v := wiz["required"].(type) {
		case bool:
			isReq = v
		case float64:
			isReq = v != 0
		}
		if isReq {
			out[tag] = true
		}
	}
	return out
}

// MainDirectionTag — основное Направление шаблона: первое обязательное
// (`required: true`). На него сборка ведёт route.final с негодной целью. Пусто —
// шаблон такого не объявляет.
func (td *TemplateData) MainDirectionTag() string {
	required := td.RequiredOutboundTags()
	for _, ob := range td.GlobalOutbounds() {
		if required[ob.Tag] {
			return ob.Tag
		}
	}
	return ""
}

// TemplateSelectableRule — правило маршрутизации, управляемое пользователем в визарде.
type TemplateSelectableRule struct {
	// Label — название правила для отображения в UI.
	Label string

	// Description — описание правила (tooltip в визарде).
	Description string

	// IsDefault — включено по умолчанию при первом запуске визарда.
	IsDefault bool

	// Platforms — платформы, на которых правило доступно. Пустой = все.
	Platforms []string

	// RuleSets — определения rule_set, необходимые для работы правила.
	// Добавляются в config.route.rule_set только если правило включено.
	RuleSets []json.RawMessage

	// Rule — одиночное правило маршрутизации sing-box (map для модификации outbound).
	Rule map[string]interface{}

	// Rules — несколько правил маршрутизации (взаимоисключающее с Rule).
	Rules []map[string]interface{}

	// DefaultOutbound — outbound по умолчанию (извлекается из rule.outbound или action).
	DefaultOutbound string

	// HasOutbound — true если правило имеет outbound/action, который можно выбрать.
	HasOutbound bool

	// Params — состояние UI по типу правила (только для custom rules). Не сериализуется из шаблона.
	// Используется для сохранения/восстановления match_by_path, path_mode (processes), domain_regex (urls) и т.д.
	Params map[string]interface{}
}

// TemplateParam — платформозависимый параметр из секции params шаблона (name, platforms, value, mode).
type TemplateParam struct {
	Name      string          `json:"name"`
	Platforms []string        `json:"platforms"`
	Value     json.RawMessage `json:"value"`
	Mode      string          `json:"mode"` // "replace", "prepend", "append"
	If        []string        `json:"if,omitempty"`
	// IfOr: хотя бы одна перечисленная bool-переменная истинна на текущей ОС (см. scopeToPlatform).
	IfOr []string `json:"if_or,omitempty"`
	// Enable — гейт #enable (SPEC 107). false → блок params не применяется.
	Enable json.RawMessage `json:"#enable,omitempty"`
}

// Gate возвращает нормализованный гейт блока (#enable + легаси if/if_or).
func (p TemplateParam) Gate() *GateCond {
	var enableRaw interface{}
	if len(p.Enable) > 0 {
		if err := json.Unmarshal(p.Enable, &enableRaw); err != nil {
			return &GateCond{Invalid: true} // fail-closed
		}
	}
	return NormalizeGate(enableRaw, p.If, p.IfOr)
}

// GetTemplateFileName возвращает имя файла шаблона. Один файл для всех платформ.
func GetTemplateFileName() string {
	return TemplateFileName
}

// GetTemplateURL возвращает URL загрузки шаблона с GitHub.
//
// РЕЛИЗНАЯ сборка pin'ится на коммит, под который собрана
// (`constants.RequiredTemplateRef`, для CI инжектится через -ldflags =
// `git rev-parse HEAD`). Ветку здесь брать нельзя: лаунчер собран под одну
// версию формата шаблона и в runtime обязан получить именно её, иначе
// свежий шаблон с полями будущей версии приедет старому коду. См. SPEC 046.
//
// DEV-сборка берёт шаблон из своей ветки (`develop`). Причина запрета выше
// на неё не распространяется: она собрана из рабочего дерева, где формат
// шаблона и код меняются вместе, а pinned-ref указывает на посторонний
// старый коммит — то есть ровно на ту рассинхронизацию, от которой пин и
// защищает.
func GetTemplateURL() string {
	ref := constants.RequiredTemplateRef
	if constants.IsDevBuild() {
		ref = constants.GetMyBranch()
	}
	return fmt.Sprintf(
		"https://raw.githubusercontent.com/Leadaxe/singbox-launcher/%s/bin/%s",
		ref,
		TemplateFileName,
	)
}

// LoadTemplateData загружает и обрабатывает шаблон конфигурации.
// Применяет params для текущей платформы, фильтрует selectable_rules.
// Какой файл читать (поставляемый в App или скачанный в Data) решает
// ResolveTemplate (SPEC 135 §3.3).
func LoadTemplateData(l paths.Layout) (*TemplateData, error) {
	tr := ResolveTemplate(l)
	templatePath := tr.Path
	debuglog.InfoLog("TemplateLoader: loading template from: %s (source=%s)", templatePath, tr.Source)

	raw, err := os.ReadFile(templatePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", TemplateFileName, err)
	}
	return ParseTemplateData(raw)
}

// ParseTemplateData — разбор шаблона из байтов: вторая половина
// LoadTemplateData без чтения файла. Через неё DownloadTemplate проверяет
// скачанное ДО того, как оно заменит установленный шаблон: страница-заглушка
// провайдера с HTTP 200 не должна затереть рабочий файл.
func ParseTemplateData(raw []byte) (*TemplateData, error) {
	// Удаление UTF-8 BOM если присутствует
	raw = stripUTF8BOM(raw)

	// Десериализация корневой структуры шаблона.
	// selectable_rules[] удалено (SPEC 053): rules теперь только через presets[].
	// Старые шаблоны с этим полем — JSON unmarshaller просто игнорирует (no warning).
	var root struct {
		ParserConfig json.RawMessage `json:"parser_config"`
		Config       json.RawMessage `json:"config"`
		DNSOptions   json.RawMessage `json:"dns_options,omitempty"`
		Presets      json.RawMessage `json:"presets,omitempty"`
		Params       []TemplateParam `json:"params"`
		// Vars заполняет DecodeVarContainer: объявления лежат в sections[]
		// или в плоском vars[] (SPEC 183).
		Vars []TemplateVar `json:"-"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("invalid JSON in %s: %w", TemplateFileName, err)
	}
	declVars, sections, err := DecodeVarContainer(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", TemplateFileName, err)
	}
	root.Vars = declVars

	// SPEC 109: записи `dns_options.servers` бывают в двух формах — плоской
	// (наша) и вложенной `{vars, server}` (LxBox). Разворачиваем вложенные
	// в плоские ДО валидации и до подстановки.
	//
	// Результат применяется всегда, а не только при непустом списке
	// переменных: вложенная запись БЕЗ блока `vars` тоже требует
	// разворачивания, иначе она остаётся вложенной, читатели
	// верхнеуровневого `tag` её не видят — и сервер молча исчезает.
	//
	// SPEC 129: объявления переменных остаются при сервере
	// (TemplateData.DNSServerVars) и в общий список шаблона НЕ попадают —
	// значения живут в записи состояния, а не в корневых vars.
	normalizedDNS, dnsServerVars := NormalizeDNSOptions(root.DNSOptions)
	root.DNSOptions = normalizedDNS

	if err := ValidateWizardTemplate(root.Vars, root.Params, root.Config); err != nil {
		return nil, fmt.Errorf("%s: %w", TemplateFileName, err)
	}
	if err := validateDNSServerVars(root.DNSOptions, dnsServerVars, root.Vars); err != nil {
		return nil, fmt.Errorf("%s: %w", TemplateFileName, err)
	}

	// 1. ParserConfig → оборачиваем содержимое parser_config в объект ParserConfig и форматируем
	parserConfigStr := ""
	if len(root.ParserConfig) > 0 {
		// Оборачиваем содержимое parser_config в объект ParserConfig для совместимости с config.ParserConfig
		// Форматируем для удобного отображения в UI
		var buf bytes.Buffer
		buf.WriteString("{\n  \"ParserConfig\": ")
		if err := json.Indent(&buf, root.ParserConfig, "  ", "  "); err == nil {
			// Успешно отформатировали содержимое
			buf.WriteString("\n}")
			parserConfigStr = buf.String()
		} else {
			// Fallback: просто оборачиваем без форматирования
			parserConfigStr = fmt.Sprintf("{\n  \"ParserConfig\": %s\n}", string(root.ParserConfig))
		}
	}
	debuglog.DebugLog("TemplateLoader: ParserConfig length: %d", len(parserConfigStr))

	// 2. Сохраняем сырой config и params; применяем params + vars (дефолты шаблона, state пуст)
	rawConfig := root.Config
	rawFull := json.RawMessage(append([]byte(nil), raw...))
	configJSON, err := ApplyTemplateWithVars(root.Config, root.Params, runtime.GOOS, root.Vars, nil, rawFull)
	if err != nil {
		return nil, fmt.Errorf("error applying params: %w", err)
	}

	// 3. Парсинг config в упорядоченные секции
	configSections, configOrder, err := parseJSONWithOrder(configJSON)
	if err != nil {
		return nil, fmt.Errorf("error parsing config: %w", err)
	}
	debuglog.DebugLog("TemplateLoader: config sections: %v", configOrder)

	// 4. Извлечение defaultFinal; default_domain_resolver — dns_options, затем route
	defaultFinal := extractDefaultFinal(configSections)
	defaultDomainResolver := extractDefaultDomainResolverFromDNSOptions(root.DNSOptions)
	if defaultDomainResolver == "" {
		defaultDomainResolver = extractDefaultDomainResolver(configSections)
	}
	debuglog.DebugLog("TemplateLoader: defaultFinal: %s", defaultFinal)
	debuglog.DebugLog("TemplateLoader: defaultDomainResolver: %s", defaultDomainResolver)

	// 5. Parse presets[] section + filter by current platform.
	platform := runtime.GOOS
	globalVarNames := make(map[string]bool, len(root.Vars))
	for _, v := range root.Vars {
		globalVarNames[v.Name] = true
	}
	allPresets, presetWarns := LoadPresets(root.Presets, globalVarNames)
	for _, w := range presetWarns {
		debuglog.WarnLog("TemplateLoader: preset validation %s", w.String())
	}
	presets := filterPresetsByPlatform(allPresets, platform)
	debuglog.InfoLog("TemplateLoader: %d presets loaded (filtered %d → %d for %s)",
		len(presets), len(allPresets), len(presets), platform)

	return &TemplateData{
		ParserConfig:          parserConfigStr,
		Config:                configSections,
		ConfigOrder:           configOrder,
		RawConfig:             rawConfig,
		Params:                root.Params,
		Vars:                  root.Vars,
		Sections:              sections,
		RawTemplate:           rawFull,
		Presets:               presets,
		AllPresets:            allPresets,
		PresetWarnings:        presetWarns,
		DefaultFinal:          defaultFinal,
		DefaultDomainResolver: defaultDomainResolver,
		DNSOptionsRaw:         root.DNSOptions,
		DNSServerVars:         dnsServerVars,
	}, nil
}

// ApplyTemplateWithVars применяет params (платформа, if, if_or) и подставляет
// @name из vars для платформы goos на локальном таргете. Тонкая обёртка над
// ApplyTemplateWithVarsFor — сохранена для вызывающих без таргета.
func ApplyTemplateWithVars(configJSON json.RawMessage, params []TemplateParam, goos string, vars []TemplateVar, stateVars map[string]string, rawFull json.RawMessage) (json.RawMessage, error) {
	return ApplyTemplateWithVarsFor(configJSON, params, vars, stateVars, rawFull,
		TargetSpec{GOOS: goos, GOARCH: runtime.GOARCH, Target: TargetLocal}.Normalized())
}

// ApplyTemplateWithVarsFor — то же для произвольного таргета (SPEC 097).
// Таргет определяет и платформу фильтрации params, и значение @runtime.target
// в #if-ветках конфига. Предупреждения подстановки отбрасываются — нужны они
// только сборке (ApplyTemplateWithVarsForWarnings).
func ApplyTemplateWithVarsFor(configJSON json.RawMessage, params []TemplateParam, vars []TemplateVar, stateVars map[string]string, rawFull json.RawMessage, target TargetSpec) (json.RawMessage, error) {
	out, _, err := ApplyTemplateWithVarsForWarnings(configJSON, params, vars, stateVars, rawFull, target)
	return out, err
}

// ApplyTemplateWithVarsForWarnings — боевой путь главного конфига: params,
// затем подстановка каноническим обходчиком (TEMPLATE_LANG §5, SPEC 143).
// Предупреждения шаблона (коды warnings.json с параметрами) отдаются
// отсортированными — их сборка кладёт в отчёт как template_degraded.
func ApplyTemplateWithVarsForWarnings(configJSON json.RawMessage, params []TemplateParam, vars []TemplateVar, stateVars map[string]string, rawFull json.RawMessage, target TargetSpec) (json.RawMessage, []TemplateWarning, error) {
	target = target.Normalized()
	resolved := ResolveTemplateVarsFor(vars, stateVars, rawFull, target)
	MaybeGenerateSecrets(vars, resolved)
	return applyTemplateResolved(configJSON, params, vars, resolved, target)
}

// applyTemplateResolved — тело боевого пути по уже разрешённым значениям.
// Отдельной функцией ради стража корпуса: состояние desktop — строки, и
// optional-var без значения (null корпуса) через stateVars не выразить, а
// путь после резолва у сборки и у стража обязан быть один.
func applyTemplateResolved(configJSON json.RawMessage, params []TemplateParam, vars []TemplateVar, resolved map[string]ResolvedVar, target TargetSpec) (json.RawMessage, []TemplateWarning, error) {
	vi := VarIndex(vars)
	out, err := applyParamsFiltered(configJSON, params, target, vi, resolved)
	if err != nil {
		return nil, nil, err
	}
	// Канон и без объявленных vars: @runtime.* в значениях, #if и неизвестные
	// директивы обязаны раскрываться одинаково при любом списке переменных.
	subst, warnings, err := SubstituteVarsInJSONCanonWarnings(out, vars, resolved, target)
	if err != nil {
		return nil, nil, err
	}
	SortTemplateWarnings(warnings)
	return subst, warnings, nil
}

func applyParamsFiltered(configJSON json.RawMessage, params []TemplateParam, target TargetSpec, vi map[string]TemplateVar, resolved map[string]ResolvedVar) (json.RawMessage, error) {
	// Полный TargetSpec, а не только GOOS: гейт параметра может ссылаться на
	// @runtime.target/@runtime.arch (SPEC 097/107), и подмена реального
	// таргета на «local/арх лаунчера» применяла бы remote-параметры не туда.
	goos := target.GOOS
	if len(params) == 0 {
		return configJSON, nil
	}

	var config map[string]json.RawMessage
	if err := json.Unmarshal(configJSON, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	for _, param := range params {
		if !VarAppliesOnGOOS(param.Platforms, goos) {
			continue
		}
		if vi != nil && resolved != nil {
			// SPEC 107: #enable + легаси if/if_or — одно условие. Прежний
			// запрет «if и if_or одновременно» снят: части объединяются
			// через and, как и подразумевал автор такого шаблона.
			gate := param.Gate()
			if gate != nil {
				varTypes, scoped := scopeToPlatform(vi, resolved, target)
				if !gate.Satisfied(varTypes, scoped, target) {
					continue
				}
			}
		}
		mode := param.Mode
		if mode == "" {
			mode = "replace"
		}
		debuglog.DebugLog("TemplateLoader: applying param '%s' (mode=%s) for platform %s", param.Name, mode, goos)

		if err := applyParam(config, param.Name, param.Value, mode); err != nil {
			return nil, fmt.Errorf("error applying param '%s': %w", param.Name, err)
		}
	}

	return json.Marshal(config)
}

// applyParam применяет один параметр к config.
// Поддерживает dot notation для вложенных путей (например, "route.rules").
func applyParam(config map[string]json.RawMessage, name string, value json.RawMessage, mode string) error {
	parts := strings.SplitN(name, ".", 2)
	key := parts[0]

	if len(parts) == 1 {
		// Простой ключ верхнего уровня
		return applyValue(config, key, value, mode)
	}

	// Вложенный путь — рекурсия
	subKey := parts[1]
	existing, ok := config[key]
	if !ok {
		existing = []byte("{}")
	}

	var subConfig map[string]json.RawMessage
	if err := json.Unmarshal(existing, &subConfig); err != nil {
		return fmt.Errorf("section '%s' is not an object: %w", key, err)
	}

	if err := applyParam(subConfig, subKey, value, mode); err != nil {
		return err
	}

	updated, err := json.Marshal(subConfig)
	if err != nil {
		return err
	}
	config[key] = updated
	return nil
}

// applyValue применяет значение к конкретному ключу с указанным режимом.
func applyValue(config map[string]json.RawMessage, key string, value json.RawMessage, mode string) error {
	switch mode {
	case "replace":
		config[key] = value
		return nil

	case "prepend":
		existing, ok := config[key]
		if !ok {
			config[key] = value
			return nil
		}
		return mergeArrays(config, key, value, existing)

	case "append":
		existing, ok := config[key]
		if !ok {
			config[key] = value
			return nil
		}
		return mergeArrays(config, key, existing, value)

	default:
		return fmt.Errorf("unknown mode: %s", mode)
	}
}

// mergeArrays объединяет два JSON-массива: first + second.
func mergeArrays(config map[string]json.RawMessage, key string, first, second json.RawMessage) error {
	var arr1, arr2 []json.RawMessage
	if err := json.Unmarshal(first, &arr1); err != nil {
		return fmt.Errorf("'%s' first array invalid: %w", key, err)
	}
	if err := json.Unmarshal(second, &arr2); err != nil {
		return fmt.Errorf("'%s' second array invalid: %w", key, err)
	}
	merged := append(arr1, arr2...)
	result, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	config[key] = result
	return nil
}

// GetEffectiveConfig применяет params и vars к rawConfig и возвращает секции и порядок ключей.
func GetEffectiveConfig(rawConfig json.RawMessage, params []TemplateParam, goos string, vars []TemplateVar, stateVars map[string]string, rawFull json.RawMessage) (map[string]json.RawMessage, []string, error) {
	if len(rawConfig) == 0 {
		return nil, nil, fmt.Errorf("raw config is empty")
	}
	applied, err := ApplyTemplateWithVars(rawConfig, params, goos, vars, stateVars, rawFull)
	if err != nil {
		return nil, nil, err
	}
	return parseJSONWithOrder(applied)
}

// GetEffectiveConfigFor — то же для произвольного таргета (SPEC 097).
func GetEffectiveConfigFor(rawConfig json.RawMessage, params []TemplateParam, vars []TemplateVar, stateVars map[string]string, rawFull json.RawMessage, target TargetSpec) (map[string]json.RawMessage, []string, error) {
	sections, order, _, err := GetEffectiveConfigForWarnings(rawConfig, params, vars, stateVars, rawFull, target)
	return sections, order, err
}

// GetEffectiveConfigForWarnings — то же, плюс предупреждения подстановки
// шаблона (SPEC 143): сборка отдаёт их в отчёт, превью — нет.
func GetEffectiveConfigForWarnings(rawConfig json.RawMessage, params []TemplateParam, vars []TemplateVar, stateVars map[string]string, rawFull json.RawMessage, target TargetSpec) (map[string]json.RawMessage, []string, []TemplateWarning, error) {
	if len(rawConfig) == 0 {
		return nil, nil, nil, fmt.Errorf("raw config is empty")
	}
	applied, warnings, err := ApplyTemplateWithVarsForWarnings(rawConfig, params, vars, stateVars, rawFull, target)
	if err != nil {
		return nil, nil, nil, err
	}
	sections, order, err := parseJSONWithOrder(applied)
	if err != nil {
		return nil, nil, nil, err
	}
	return sections, order, warnings, nil
}

// ForTarget — шаблон для цели сборки: копия, в которой Presets отобраны по ОС
// цели, а не лаунчера (SPEC 186). Пресет «только linux» обязан попасть в
// конфиг роутера и при сборке на macOS. Исходный шаблон не меняется; без
// AllPresets (шаблон собран не загрузчиком) возвращается он сам.
func (td *TemplateData) ForTarget(target TargetSpec) *TemplateData {
	if td == nil || td.AllPresets == nil {
		return td
	}
	cp := *td
	cp.Presets = filterPresetsByPlatform(td.AllPresets, target.Normalized().GOOS)
	return &cp
}

// filterPresetsByPlatform — отбирает presets совместимые с runtime ОС.
// Пустой Platforms list = доступно везде.
func filterPresetsByPlatform(presets []Preset, goos string) []Preset {
	out := make([]Preset, 0, len(presets))
	for _, p := range presets {
		if VarAppliesOnGOOS(p.Platforms, goos) {
			out = append(out, p)
		}
	}
	return out
}

// parseJSONWithOrder парсит JSON-объект с сохранением порядка ключей.
func parseJSONWithOrder(jsonBytes []byte) (map[string]json.RawMessage, []string, error) {
	sections := make(map[string]json.RawMessage)
	var order []string

	decoder := json.NewDecoder(bytes.NewReader(jsonBytes))

	token, err := decoder.Token()
	if err != nil {
		return nil, nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, nil, fmt.Errorf("expected '{', got %v", token)
	}

	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, nil, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, nil, fmt.Errorf("expected string key, got %v", keyToken)
		}

		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, nil, fmt.Errorf("error decoding value for '%s': %w", key, err)
		}

		sections[key] = value
		order = append(order, key)
	}

	token, err = decoder.Token()
	if err != nil {
		return nil, nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '}' {
		return nil, nil, fmt.Errorf("expected '}', got %v", token)
	}

	return sections, order, nil
}

// extractDefaultFinal извлекает route.final из секций конфига.
func extractDefaultFinal(sections map[string]json.RawMessage) string {
	raw, ok := sections["route"]
	if !ok || len(raw) == 0 {
		return ""
	}
	var route map[string]interface{}
	if err := json.Unmarshal(raw, &route); err != nil {
		return ""
	}
	if finalVal, ok := route["final"]; ok {
		if finalStr, ok := finalVal.(string); ok {
			return finalStr
		}
	}
	return ""
}

// extractDefaultDomainResolverFromDNSOptions reads dns_options (wizard-only): default_domain_resolver или route.default_domain_resolver.
func extractDefaultDomainResolverFromDNSOptions(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		debuglog.DebugLog("TemplateLoader: dns_options parse: %v", err)
		return ""
	}
	for _, key := range []string{"default_domain_resolver", "route.default_domain_resolver"} {
		if v, ok := m[key]; ok && len(v) > 0 {
			var s string
			if json.Unmarshal(v, &s) != nil {
				continue
			}
			if t := strings.TrimSpace(s); t != "" {
				return t
			}
		}
	}
	return ""
}

// extractDefaultDomainResolver reads route.default_domain_resolver from config sections (after params).
func extractDefaultDomainResolver(sections map[string]json.RawMessage) string {
	raw, ok := sections["route"]
	if !ok || len(raw) == 0 {
		return ""
	}
	var route map[string]interface{}
	if err := json.Unmarshal(raw, &route); err != nil {
		return ""
	}
	v, ok := route["default_domain_resolver"]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]interface{}:
		// Объектная форма ядра {server, disable_optimistic_cache, …}.
		s, _ := t["server"].(string)
		return strings.TrimSpace(s)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

// stripUTF8BOM удаляет UTF-8 BOM (EF BB BF) в начале файла, если присутствует.
func stripUTF8BOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

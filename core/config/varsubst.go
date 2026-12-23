package config

// Подстановка `@имя` в опции групп: Направлений, их двойников, свёрнутых папок и
// узлов-групп. Делает её генератор (GenerateOutboundsFromParserConfig), один раз,
// когда все группы развёрнуты и правки слиты.
//
//   1. Значение — из Settings, иначе умолчание шаблона (NewVarSubstituter).
//   2. Значение Settings, которое не подходит переменной, заменяется умолчанием;
//      строка об этом идёт в отчёт сборки (settingsVars.rejection).
//   3. Нет ни того, ни другого — встроенные умолчания трёх `@urltest_*`
//      (knownPlaceholderFallback).
//   4. Прочее неизвестное имя остаётся как есть: пусть ядро откажет громко, чем
//      конфиг молча соберётся не тем.
//
// В состоянии ссылка остаётся ссылкой: группа следует за Settings.

import (
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// VarSubstituter resolves a single `@name` placeholder. Returns the resolved
// value (string / int / bool) and ok=true on success. ok=false signals the
// caller to fall through to the hard-coded fallback table.
type VarSubstituter func(name string) (interface{}, bool)

// SubstituteParserConfigPlaceholders walks every `Options` map under
// `parserConfig` and replaces string values that look like `@name` with
// resolved values. Modifies the maps in place. Safe on nil parserConfig.
// Returns the names it met, sorted.
func SubstituteParserConfigPlaceholders(parserConfig *ParserConfig, subst VarSubstituter) []string {
	if parserConfig == nil {
		return nil
	}
	used := map[string]bool{}
	for i := range parserConfig.ParserConfig.Outbounds {
		substituteOptionsMap(parserConfig.ParserConfig.Outbounds[i].Options, subst, parserConfig.ParserConfig.Outbounds[i].Tag, used)
	}
	for pi := range parserConfig.ParserConfig.Proxies {
		for oi := range parserConfig.ParserConfig.Proxies[pi].LocalGroups {
			substituteOptionsMap(parserConfig.ParserConfig.Proxies[pi].LocalGroups[oi].Options, subst, parserConfig.ParserConfig.Proxies[pi].LocalGroups[oi].Tag, used)
		}
		// SPEC 201: узел-группа kind=auto настраивается той же формой, что
		// двойник Направления, и несёт те же ссылки `@urltest_*`.
		if cs := parserConfig.ParserConfig.Proxies[pi].Canonical; cs != nil {
			for ni := range cs.Nodes {
				if g := cs.Nodes[ni].Group; g != nil {
					substituteOptionsMap(g.Options, subst, cs.Nodes[ni].Tag, used)
				}
			}
		}
	}
	names := make([]string, 0, len(used))
	for name := range used {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func substituteOptionsMap(options map[string]interface{}, subst VarSubstituter, ownerTag string, used map[string]bool) {
	if options == nil {
		return
	}
	for k, v := range options {
		s, ok := v.(string)
		if !ok || !strings.HasPrefix(s, "@") {
			continue
		}
		name := strings.TrimPrefix(s, "@")
		if name == "" || strings.Contains(name, "@") {
			continue
		}
		used[name] = true
		if subst != nil {
			if val, ok := subst(name); ok {
				options[k] = val
				continue
			}
		}
		if val, ok := knownPlaceholderFallback(name); ok {
			options[k] = val
			debuglog.WarnLog("varsubst: outbound %q option %q: @%s resolved via built-in fallback", ownerTag, k, name)
			continue
		}
		debuglog.WarnLog("varsubst: outbound %q option %q: unresolved placeholder @%s left as literal — sing-box will likely reject this", ownerTag, k, name)
	}
}

// knownPlaceholderFallback returns hard-coded defaults for the three URLTest
// placeholders introduced in SPEC 040 (v0.8.7). These match v0.8.6 behavior
// before the placeholders were introduced, so users who upgraded from
// v0.8.6 with no other state changes get consistent behavior even if their
// state.json / template disappeared. Any other unknown placeholder returns
// ok=false — the caller leaves the literal in place and logs a warning.
func knownPlaceholderFallback(name string) (interface{}, bool) {
	switch name {
	case "urltest_url":
		return "https://cp.cloudflare.com/generate_204", true
	case "urltest_interval":
		return "5m", true
	case "urltest_tolerance":
		// sing-box expects a number for tolerance, not a string.
		return 100, true
	}
	return nil, false
}

// settingsVars — значения Settings и умолчания шаблона для target. Считает их
// template.VarValuesFor — та же функция, что у остальных секций конфига; пустое
// сохранённое значение — как отсутствующее.
type settingsVars struct {
	values, defaults, types, titles map[string]string
}

func newSettingsVars(vars []template.TemplateVar, rawTemplate json.RawMessage, settings map[string]string, target template.TargetSpec) settingsVars {
	sv := settingsVars{
		values:   template.VarValuesFor(vars, settings, rawTemplate, target),
		defaults: template.VarValuesFor(vars, nil, rawTemplate, target),
		types:    make(map[string]string, len(vars)),
		titles:   make(map[string]string, len(vars)),
	}
	for _, v := range vars {
		if !v.Separator {
			sv.types[v.Name], sv.titles[v.Name] = v.Type, template.VarDisplayTitle(v)
		}
	}
	return sv
}

// value — VarSubstituter по этим значениям. Имени нет ни в Settings, ни в
// шаблоне — ok=false: вызывающий идёт в knownPlaceholderFallback.
func (sv settingsVars) value(name string) (interface{}, bool) {
	value := sv.values[name]
	if value == "" {
		return nil, false
	}
	if val, ok := sv.fit(name, value); ok {
		return val, true
	}
	if def := sv.defaults[name]; def != "" {
		if val, ok := sv.fit(name, def); ok {
			return val, true
		}
	}
	if _, ok := knownPlaceholderFallback(name); ok {
		return nil, false
	}
	return value, true // заменить нечем
}

// rejection — строка отчёта о значении Settings, которое не подошло и
// заменено; "" — замены нет.
func (sv settingsVars) rejection(name string) string {
	value := sv.values[name]
	if value == "" {
		return ""
	}
	if _, ok := sv.fit(name, value); ok {
		return ""
	}
	used, ok := sv.value(name)
	if !ok {
		used, _ = knownPlaceholderFallback(name)
	}
	if used == value {
		return ""
	}
	title := sv.titles[name]
	if title == "" {
		title = name
	}
	return locale.Tf(settingValueRejectedText, title, value, used)
}

// settingValueRejectedText — строка отчёта сборки, перевод в bin/locale.
const settingValueRejectedText = "Setting %q: the value %q cannot be used — %v is used instead"

// fit приводит значение к типу переменной. `int` и `bool` — по объявлению
// шаблона. Длительность и адрес своего типа в шаблоне не имеют (`enum`, `text`),
// их выдаёт умолчание переменной: у `5m` замена — тоже длительность, у
// `https://…` — адрес http(s). Прочее — строка как есть.
func (sv settingsVars) fit(name, value string) (interface{}, bool) {
	varType := sv.types[name]
	if varType == "bool" {
		return strings.EqualFold(strings.TrimSpace(value), "true"), true
	}
	sample := sv.defaults[name]
	if sample == "" {
		builtin, _ := knownPlaceholderFallback(name)
		sample, _ = builtin.(string)
	}
	trimmed := strings.TrimSpace(value)
	switch {
	case template.IsIntVarType(varType):
		out, outcome := template.CastIntValue(value)
		if outcome == template.IntCastClamped {
			debuglog.WarnLog("varsubst: var %q = %q is out of [0, 65535] — clamped to %v", name, value, out)
		}
		return out, outcome != template.IntCastInvalid
	case isDurationValue(sample):
		return trimmed, isDurationValue(trimmed)
	case isHTTPURLValue(sample):
		return trimmed, isHTTPURLValue(trimmed)
	}
	return value, true
}

// isDurationValue — длительность ядра; отрицательная не годится: таймер ядра на
// ней падает.
func isDurationValue(s string) bool {
	return s != "" && !strings.HasPrefix(s, "-") && nodeflow.ValidDuration(s)
}

func isHTTPURLValue(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// NewVarSubstituter — подстановщик `@name` из объявлений шаблона vars и
// значений Settings. Тип значения — settingsVars.fit.
func NewVarSubstituter(vars []template.TemplateVar, rawTemplate json.RawMessage, settings map[string]string, target template.TargetSpec) VarSubstituter {
	return newSettingsVars(vars, rawTemplate, settings, target).value
}

// BuildVarSubstituterFromDisk — тот же подстановщик, когда ни шаблона, ни
// состояния на руках нет: шаблон (template.ResolveTemplate, SPEC 135 §3.3) и
// переменные локального состояния читаются с диска. Файл не прочитался —
// подстановщик ничего не знает, и работают встроенные умолчания URLTest.
func BuildVarSubstituterFromDisk(l paths.Layout) VarSubstituter {
	return BuildVarSubstituterFor(l, LoadStateSettingsVars(l.Data), template.LocalTarget())
}

// BuildVarSubstituterFor — шаблон с диска, переменные Settings — от
// вызывающего: сборка для чужой машины подставляет значения ЕЁ профиля
// (SPEC 186).
func BuildVarSubstituterFor(l paths.Layout, settingsVars map[string]string, target template.TargetSpec) VarSubstituter {
	path := template.ResolveTemplate(l).Path
	raw, err := os.ReadFile(path)
	if err != nil {
		debuglog.DebugLog("varsubst: cannot read %s: %v", path, err)
	}
	var vars []template.TemplateVar
	if err == nil {
		if vars, _, err = template.DecodeVarContainer(raw); err != nil {
			debuglog.DebugLog("varsubst: cannot parse %s: %v", path, err)
			raw = nil
		}
	}
	return NewVarSubstituter(vars, raw, settingsVars, target)
}

// LoadStateSettingsVars reads the `vars` field from the wizard state file.
// Layout matches WizardStateFile.Vars in ui/wizard/models/wizard_state_file.go:
//   - top-level JSON key is "vars" (NOT "settings_vars" — that was a
//     misreading on my part during v0.8.8.1/.2; the field is named Vars
//     in Go, but only because the wider docs talk about "settings vars" —
//     the on-disk key is "vars");
//   - value is an array of {name, value} objects (PersistedSettingVar).
//
// Path resolution: platform.GetWizardStatePath — the canonical
// <DataDir>/bin/wizard_states/state.json. Do not hard-code this.
//
// Robust to missing file / parse errors — returns empty map and lets the
// caller fall through to template defaults / hard-coded fallback.
func LoadStateSettingsVars(d paths.DataDir) map[string]string {
	out := map[string]string{}
	path := platform.GetWizardStatePath(d)
	raw, err := os.ReadFile(path)
	if err != nil {
		debuglog.DebugLog("varsubst: cannot read %s: %v", path, err)
		return out
	}
	var root struct {
		// "vars" is the on-disk key — see WizardStateFile.Vars in
		// ui/wizard/models/wizard_state_file.go (json:"vars"). No legacy
		// aliases: any other key would be a refactor mistake somewhere
		// upstream and deserves to fail loudly, not be silently absorbed.
		Vars []settingVarEntry `json:"vars"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		debuglog.DebugLog("varsubst: cannot parse %s: %v", path, err)
		return out
	}
	for _, e := range root.Vars {
		if e.Name == "" || e.Value == "" {
			continue
		}
		out[e.Name] = e.Value
	}
	return out
}

// settingVarEntry mirrors PersistedSettingVar in ui/wizard/models — kept
// local to avoid importing the ui-side package from core/config.
type settingVarEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

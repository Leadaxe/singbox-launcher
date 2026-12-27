// File preset_form.go — поля окна готового правила: что показано, что можно
// менять и из чего выбирать. Одни и те же ответы у окна и у Debug API.
package template

import (
	"sort"
	"strings"

	"singbox-launcher/core/state"
)

// FormValue — значение поля name: из записи, а пустое — умолчание шаблона.
func (p *Preset) FormValue(vars map[string]string, name string) string {
	if v := vars[name]; v != "" {
		return v
	}
	if v := p.presetVar(name); v != nil {
		return v.Default
	}
	return ""
}

// VarShown — поле показано при значениях vars (if / if_or). `#enable` поле не
// прячет, а гасит — VarEnabled.
func (p *Preset) VarShown(v *PresetVar, vars map[string]string) bool {
	own := make(map[string]string, len(p.Vars))
	for i := range p.Vars {
		own[p.Vars[i].Name] = p.FormValue(vars, p.Vars[i].Name)
	}
	return EvalIf(v.If, v.IfOr, own)
}

// VarEnabled — условие `#enable` поля выполнено; без условия — всегда.
// globals — переменные шаблона: своё имя пресета сильнее, как в сборке.
func (p *Preset) VarEnabled(v *PresetVar, vars, globals map[string]string, target TargetSpec) bool {
	gate := NormalizeGate(v.EnableRaw(), nil, nil)
	if gate == nil {
		return true
	}
	values := make(map[string]string, len(globals)+len(p.Vars))
	for name, value := range globals {
		values[name] = value
	}
	for i := range p.Vars {
		values[p.Vars[i].Name] = p.FormValue(vars, p.Vars[i].Name)
	}
	return gate.SatisfiedVars(values, target)
}

// DNSServerChoices — из чего выбирают поле dns_server: список шаблона, иначе
// серверы самого пресета, а без `select: local` ещё и known — все прочие.
func (p *Preset) DNSServerChoices(v *PresetVar, known []string) []string {
	if _, tags, ok := v.DecodeOptions(); ok && tags != nil {
		return append([]string(nil), tags...)
	}
	var out []string
	for _, ds := range p.DNSServers {
		out = append(out, ds.Tag)
	}
	if v.Select != "local" {
		out = UniqueStrings(append(out, known...))
	}
	sort.Strings(out)
	return out
}

// UniqueTextLists — дедуп значения text_list с `unique`: строки по одной,
// пустые отброшены, порядок первого появления (TEMPLATE_LANG §2.1). Прочие
// переменные не трогаются.
func (p *Preset) UniqueTextLists(vars map[string]string) {
	for _, v := range p.Vars {
		val, ok := vars[v.Name]
		if !ok || !v.Unique || v.Type != "text_list" {
			continue
		}
		var lines []string
		for _, line := range strings.Split(strings.ReplaceAll(val, "\r\n", "\n"), "\n") {
			if t := strings.TrimSpace(line); t != "" {
				lines = append(lines, t)
			}
		}
		vars[v.Name] = strings.Join(UniqueStrings(lines), "\n")
	}
}

// RemoteRuleSets — наборы пресета, которые качают: с URL и включённые при
// значениях vars. Настройки обновления наборов есть только у пресета с ними.
func (p *Preset) RemoteRuleSets(vars map[string]string) []PresetRuleSet {
	own := make(map[string]string, len(p.Vars))
	for i := range p.Vars {
		own[p.Vars[i].Name] = p.FormValue(vars, p.Vars[i].Name)
	}
	var out []PresetRuleSet
	for _, rs := range p.RuleSet {
		if rs.Type == "remote" && rs.URL != "" && EvalIf(rs.If, rs.IfOr, own) {
			out = append(out, rs)
		}
	}
	return out
}

// PresetByID — пресет шаблона; nil — такого нет.
func PresetByID(presets []Preset, id string) *Preset {
	for i := range presets {
		if presets[i].ID == id {
			return &presets[i]
		}
	}
	return nil
}

// RuleSortable — можно ли двигать правило и вытеснять его соседями. Закреплён
// только пресет с `sortable: false`, которому не разрешили двигаться.
func RuleSortable(presets []Preset, r state.Rule) bool {
	if r.Kind != state.RuleKindPreset {
		return true
	}
	p := PresetByID(presets, r.Ref)
	return p == nil || p.IsSortableWith(r.Vars)
}

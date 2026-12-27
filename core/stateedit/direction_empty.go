package stateedit

// Направление, которым пользуются, а серверов в нём не осталось: строке списка и
// Debug API. Ничего не запрещает.

import (
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// EmptyDirectionIssues — по тегу Направления: оно включено, на него что-то ведёт, а
// серверов и других групп в нём нет. Источников нет вовсе — говорить не о чем.
func EmptyDirectionIssues(st *state.State, td *template.TemplateData) map[string]config.DirectionIssue {
	empty := build.EmptyDirections(st, td)
	if len(empty) == 0 {
		return nil
	}
	used := usedDirections(st, td)
	out := map[string]config.DirectionIssue{}
	for tag, traffic := range empty {
		if used[tag] {
			out[tag] = config.DirectionIssue{Tag: tag, Kind: config.DirectionNoServers, Traffic: traffic}
		}
	}
	return out
}

// AddEmptyIssues дописывает empty к issues. Направление, о котором уже сказано, что
// серверов в нём нет из-за свёрнутой папки, второй строки не получает.
func AddEmptyIssues(issues map[string][]config.DirectionIssue, empty map[string]config.DirectionIssue) map[string][]config.DirectionIssue {
	if issues == nil {
		issues = map[string][]config.DirectionIssue{}
	}
	for tag, issue := range empty {
		said := false
		for _, have := range issues[tag] {
			said = said || have.Kind == config.DirectionFoldedFilter
		}
		if !said {
			issues[tag] = append(issues[tag], issue)
		}
	}
	return issues
}

// directionIssues — все замечания к Направлениям состояния.
func directionIssues(st *state.State, td *template.TemplateData) map[string][]config.DirectionIssue {
	return AddEmptyIssues(build.DirectionIssues(st, td), EmptyDirectionIssues(st, td))
}

// usedDirections — Направления, на которые ведёт что-то включённое: правило, выход
// по умолчанию, DNS-сервер, detour, цепочка, группа или другое используемое
// Направление.
func usedDirections(st *state.State, td *template.TemplateData) map[string]bool {
	on := *st
	on.Rules, on.Directions = nil, nil
	on.Sources = nil
	for i := range st.Sources {
		if st.Sources[i].Enabled {
			on.Sources = append(on.Sources, st.Sources[i])
		}
	}
	on.DNS.Servers = nil
	for i := range st.DNS.Servers {
		if st.DNS.Servers[i].Enabled {
			on.DNS.Servers = append(on.DNS.Servers, st.DNS.Servers[i])
		}
	}
	// Основное Направление — умолчание final и цель, на которую сборка уводит трафик.
	names := []string{td.MainDirectionTag()}
	for _, ref := range state.RootNameRefs(&on) {
		names = append(names, ref.Name)
	}
	for _, r := range ListRuleRows(st, td) {
		if r.Enabled {
			names = append(names, r.GoesTo...)
		}
	}
	dirs := build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st))
	used := map[string]bool{}
	for len(names) > 0 {
		name := names[0]
		names = names[1:]
		for i := range dirs {
			d := &dirs[i]
			if d.Disabled || used[d.Tag] || (d.Tag != name && d.AutoTag() != name) {
				continue
			}
			used[d.Tag] = true
			names = append(names, d.AddOutbounds...)
		}
	}
	return used
}

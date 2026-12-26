// File root_name_targets.go — перевод одиночных целей с корневого имени.
package state

import (
	"fmt"
	"strings"

	"singbox-launcher/core/config/configtypes"
)

// routeFinalVar — переменная состояния с маршрутом по умолчанию.
const routeFinalVar = "route_final"

// SwitchRootTargets переводит на target одиночные цели, которые называют одно
// из names: цели правил и переменные пресетов, route.final, detour
// DNS-серверов и переменные шаблонных. Это перечень удаления Направления в
// Конфигураторе (editDirectionTargets, SPEC 203); остальные ссылки по имени
// не трогаются. Пустой target — только назвать. Возвращает задетые места.
func SwitchRootTargets(st *State, names map[string]bool, target string) []string {
	rules, final, dns := EditTargetNames(st, true, func(name string) (string, RootRefAction) {
		switch {
		case !names[name]:
			return name, RootRefMiss
		case target == "":
			return name, RootRefName
		}
		return target, RootRefRename
	})
	hits := rules
	if final {
		hits = append(hits, "route.final")
	}
	return append(hits, dns...)
}

// EditTargetNames — обход одиночных целей состояния: цели правил и переменные
// пресетов, detour DNS-серверов и переменные шаблонных; routeFinal — ещё и
// маршрут по умолчанию. Возвращает задетые места.
func EditTargetNames(st *State, routeFinal bool, decide RootRefDecide) (rules []string, final bool, dns []string) {
	next := func(name string) (string, bool) {
		if name == "" {
			return name, false
		}
		to, act := decide(name)
		switch act {
		case RootRefMiss:
			return name, false
		case RootRefRename:
			return to, true
		}
		return name, true
	}
	vars := func(m map[string]string) (map[string]string, bool) {
		hit := false
		for k, v := range m {
			if to, ok := next(v); ok {
				m, hit = withVar(m, k, to), true
			}
		}
		return m, hit
	}
	for i := range st.Rules {
		r := &st.Rules[i]
		hit := false
		if r.Kind == RuleKindPreset {
			r.Vars, hit = vars(r.Vars)
			if hit {
				rules = append(rules, fmt.Sprintf("rule preset %q", r.Ref))
			}
			continue
		}
		note := func(tag string) (string, bool) {
			to, ok := next(tag)
			hit = hit || ok
			return to, ok
		}
		if r.IsMultiPart() {
			_, _ = r.RewritePartOutbounds(note) // ошибка невозможна: цель — строка
			if parts, ok := r.RuleParts(); ok && PartsUseOut(parts) {
				if to, ok := note(r.PartsOut()); ok {
					r.Vars = withVar(r.Vars, RulePartOutVar, to)
				}
			}
		} else {
			_, _ = r.RewritePartOutboundsIn(note, true) // то же
		}
		if hit {
			rules = append(rules, fmt.Sprintf("rule %q", r.Name))
		}
	}
	for i := range st.Vars {
		if v := &st.Vars[i]; routeFinal && v.Name == routeFinalVar {
			if to, ok := next(v.Value); ok {
				v.Value = to
				final = true
			}
		}
	}
	for i := range st.DNS.Servers {
		srv := &st.DNS.Servers[i]
		var hit bool
		srv.Vars, hit = vars(srv.Vars)
		if detour, _ := srv.Body["detour"].(string); detour != "" {
			if to, ok := next(strings.TrimSpace(detour)); ok {
				srv.Body = cloneJSONMap(srv.Body)
				srv.Body["detour"] = to
				hit = true
			}
		}
		if hit {
			dns = append(dns, fmt.Sprintf("dns server %q", srv.Tag))
		}
	}
	return rules, final, dns
}

// FoldRenames — какие корневые имена сменила правка свёртки: её тег, а с ним
// двойник `<tag>-auto`, если он есть и до, и после (режим both). У свёртки без
// него `<tag>-auto` может быть чужим именем, а у исчезнувшего двойника вести
// ссылку некуда. nil — имя прежнее.
func FoldRenames(before, after *FolderReplace) map[string]string {
	if before == nil || after == nil {
		return nil
	}
	oldTag, newTag := strings.TrimSpace(before.Tag), strings.TrimSpace(after.Tag)
	if oldTag == "" || newTag == "" || oldTag == newTag {
		return nil
	}
	renames := map[string]string{oldTag: newTag}
	if before.Mode == FolderReplaceBoth && after.Mode == FolderReplaceBoth {
		renames[oldTag+"-auto"] = newTag + "-auto"
	}
	return renames
}

// RenameRootNames ведёт все ссылки состояния за корневыми именами, которые
// сменились: renames — старое имя → новое. Перечень мест тот же, что у окна
// (ui/configurator/business, editRootNameRefs). Возвращает задетые места.
func RenameRootNames(st *State, renames map[string]string) []string {
	if len(renames) == 0 {
		return nil
	}
	decide := func(name string) (string, RootRefAction) {
		if to, ok := renames[name]; ok {
			return to, RootRefRename
		}
		return name, RootRefMiss
	}
	var hits []string
	last := ""
	note := func(place string) {
		if place != last {
			hits, last = append(hits, place), place
		}
	}
	for _, p := range EditNodeLinks(st.Sources, func(l NodeLink, space string) (NodeLink, LinkAction) {
		if to, ok := renames[l.Tag]; ok && strings.TrimSpace(l.FolderID) == "" && space == "" {
			return NodeLink{Tag: to}, LinkReplace
		}
		return l, LinkKeep
	}) {
		s := &st.Sources[p.Source]
		name := s.NodeTagOrLabel()
		if s.Kind == SourceKindFolder || s.Kind == SourceKindSubscription {
			name = s.Name
		}
		note(fmt.Sprintf("source %q", name))
	}
	rules, final, dns := EditTargetNames(st, true, decide)
	hits = append(hits, rules...)
	if final {
		hits = append(hits, "route.final")
	}
	hits = append(hits, dns...)
	EditDirectionNames(st.Directions, decide, func(tag string, _ int) {
		note(fmt.Sprintf("direction %q", tag))
	})
	for i := range st.Rules {
		r := &st.Rules[i]
		if to, ok := renames[r.DownloadDetour]; ok {
			r.DownloadDetour = to
			name := r.Name
			if r.Kind == RuleKindPreset {
				name = r.Ref
			}
			note(fmt.Sprintf("rule %q download_detour", name))
		}
	}
	for i := range st.Vars {
		if v := &st.Vars[i]; v.Name == VarSrsDownloadDetour {
			if to, ok := renames[v.Value]; ok {
				v.Value = to
				note("vars." + v.Name)
			}
		}
	}
	return hits
}

// RenameRootName ведёт все ссылки состояния с корневого имени from на to
// (RenameRootNames). Зовётся после того, как узел получил новое имя: если прежнее
// ещё кто-то носит, ссылки остаются у него (NODE_LINK.md §6 правило 3).
func RenameRootName(st *State, from, to string) []string {
	if from == "" || to == "" || from == to || RootNameOwned(st.Sources, st.Directions, from) {
		return nil
	}
	return RenameRootNames(st, map[string]string{from: to})
}

// RootNameOwned — носит ли имя кто-то в корне: верхний узел, Направление или его
// `-auto`, свёртка или её `-auto`. Спрашивает и обход окна.
func RootNameOwned(sources []Source, directions []configtypes.Direction, name string) bool {
	for i := range sources {
		s := &sources[i]
		switch s.Kind {
		case SourceKindServer, SourceKindChain, SourceKindAuto:
			if strings.TrimSpace(s.NodeTagOrLabel()) == name {
				return true
			}
		}
		if r := s.Replace; r != nil && strings.TrimSpace(r.Tag) != "" &&
			(r.Tag == name || (r.Mode == FolderReplaceBoth && r.Tag+"-auto" == name)) {
			return true
		}
	}
	for i := range directions {
		d := &directions[i]
		if d.Tag == name || (d.Auto != nil && d.Tag != "" && d.AutoTag() == name) {
			return true
		}
	}
	return false
}

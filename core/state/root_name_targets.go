// File root_name_targets.go — перевод одиночных целей с корневого имени.
package state

import (
	"fmt"
	"strings"
)

// routeFinalVar — переменная состояния с маршрутом по умолчанию.
const routeFinalVar = "route_final"

// SwitchRootTargets переводит на target одиночные цели, которые называют одно
// из names: цели правил и переменные пресетов, route.final, detour
// DNS-серверов и переменные шаблонных. Это перечень удаления Направления в
// Конфигураторе (editDirectionTargets, SPEC 203); остальные ссылки по имени
// не трогаются. Пустой target — только назвать. Возвращает задетые места.
func SwitchRootTargets(st *State, names map[string]bool, target string) []string {
	var hits []string
	next := func(name string) (string, bool) {
		if name == "" || !names[name] {
			return name, false
		}
		if target == "" {
			return name, true
		}
		return target, true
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
				hits = append(hits, fmt.Sprintf("rule preset %q", r.Ref))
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
			hits = append(hits, fmt.Sprintf("rule %q", r.Name))
		}
	}
	for i := range st.Vars {
		if v := &st.Vars[i]; v.Name == routeFinalVar {
			if to, ok := next(v.Value); ok {
				v.Value = to
				hits = append(hits, "route.final")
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
			hits = append(hits, fmt.Sprintf("dns server %q", srv.Tag))
		}
	}
	return hits
}

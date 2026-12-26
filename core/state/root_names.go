// File root_names.go — ссылки на КОРНЕВОЕ ИМЯ в состоянии (NODE_LINK.md §6).
//
// Что такое корневое имя и какие ссылки на него бывают —
// ui/configurator/business/root_name_refs.go: там обход модели окна, который
// ссылки переписывает и гасит. Здесь — правка имён в Направлениях, общая с ним,
// и чтение всех ссылок состояния (RootNameRefs) для тех, кому нужно знать, ведёт
// ли кто-то на имя: синхронизация групп пресетов (окно и Debug API) и списки
// `dangling` Debug API. Переименование узла в самом состоянии — RenameRootName
// (root_name_targets.go). Новое место ссылки добавляется во все эти обходы.
package state

import (
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config/configtypes"
)

// RootRefAction — что операция делает с найденной ссылкой на имя.
type RootRefAction int

const (
	// RootRefMiss — ссылка не на это имя.
	RootRefMiss RootRefAction = iota
	// RootRefRename — ссылка переписывается на новое имя.
	RootRefRename
	// RootRefClear — цели больше нет: NodeLink гаснет, элемент списка
	// addOutbounds уходит. Одиночная цель (правило, route.final, переменная
	// пресета, detour DNS, умолчание Направления) остаётся как есть и только
	// называется: удаление Направления оставляет такие цели висеть, и
	// удаление узла повторяет ровно это (решение владельца 15.09.2026) —
	// новую цель выбирает пользователь, а штатная загрузка чистит правило
	// без цели сама.
	RootRefClear
	// RootRefName — ссылка не трогается, только называется (перенос узла в
	// папку: адрес у ссылок по имени переписать нельзя).
	RootRefName
)

// RootRefDecide — решение операции по одному имени: действие и замена (для
// RootRefRename).
type RootRefDecide func(name string) (string, RootRefAction)

// RootLinkEdit — решение decide над ссылками EditNodeLinks: корневое
// пространство. Член группы ВНУТРИ контейнера без folder_id адресует свой
// контейнер, а не корень (NODE_LINK.md §5.1 № 8), и корневое имя его не касается.
func RootLinkEdit(decide RootRefDecide) func(link NodeLink, space string) (NodeLink, LinkAction) {
	return func(link NodeLink, space string) (NodeLink, LinkAction) {
		if strings.TrimSpace(link.FolderID) != "" || space != "" {
			return link, LinkKeep
		}
		next, act := decide(link.Tag)
		switch act {
		case RootRefRename:
			return NodeLink{Tag: next}, LinkReplace
		case RootRefClear:
			return NodeLink{}, LinkDrop
		}
		return link, LinkKeep
	}
}

// EditNameList — список имён (addOutbounds): переименование на месте,
// гашение выносит элемент, называние оставляет как есть. Возвращает список и
// число задетых элементов; незадетый список возвращается тем же срезом.
func EditNameList(list []string, decide RootRefDecide) ([]string, int) {
	hits := 0
	out := list[:0:0]
	for _, name := range list {
		next, act := decide(name)
		switch act {
		case RootRefMiss:
			out = append(out, name)
			continue
		case RootRefRename:
			out = append(out, next)
		case RootRefClear:
			// Элемент уходит вместе с целью: Направление живёт остальным
			// составом.
		default:
			out = append(out, name)
		}
		hits++
	}
	if hits == 0 {
		return list, 0
	}
	return out, hits
}

// editOptionsDefault — `options.default` селектора: одиночная цель по имени.
// Переписывается копией карты — карта могла делиться с буфером формы.
func editOptionsDefault(opts map[string]interface{}, decide RootRefDecide) (map[string]interface{}, int) {
	def, ok := opts["default"].(string)
	if !ok || def == "" {
		return opts, 0
	}
	next, act := decide(def)
	switch act {
	case RootRefMiss:
		return opts, 0
	case RootRefRename:
		out := copyStringKeyMap(opts)
		out["default"] = next
		return out, 1
	}
	return opts, 1
}

// editDefaultLiteral — литеральное умолчание отбора (см.
// directionDefaultLiteral): одиночная цель по имени.
func editDefaultLiteral(pd map[string]interface{}, decide RootRefDecide) (map[string]interface{}, int) {
	name, negated, ok := directionDefaultLiteral(pd)
	if !ok {
		return pd, 0
	}
	next, act := decide(name)
	switch act {
	case RootRefMiss:
		return pd, 0
	case RootRefRename:
		return withDirectionDefaultLiteral(pd, next, negated), 1
	}
	return pd, 1
}

// EditUserPatchNames — те же три места в USER-патче Направления: `addOutbounds`
// (после JSON — []interface{}), `options.default`, `preferredDefault`.
// Возвращает число задетых ссылок; изменённые поля патча заменяются новыми
// значениями, а не правятся на месте.
func EditUserPatchNames(up *configtypes.OutboundUpdate, decide RootRefDecide) int {
	hits := 0
	switch list := up.Patch["addOutbounds"].(type) {
	case []string:
		next, n := EditNameList(list, decide)
		if n > 0 {
			up.Patch["addOutbounds"] = next
			hits += n
		}
	case []interface{}:
		names := make([]string, 0, len(list))
		for _, item := range list {
			if name, ok := item.(string); ok {
				names = append(names, name)
			}
		}
		if len(names) == len(list) {
			next, n := EditNameList(names, decide)
			if n > 0 {
				arr := make([]interface{}, len(next))
				for k, name := range next {
					arr[k] = name
				}
				up.Patch["addOutbounds"] = arr
				hits += n
			}
		}
	}
	if opts, ok := up.Patch["options"].(map[string]interface{}); ok {
		if next, n := editOptionsDefault(opts, decide); n > 0 {
			up.Patch["options"] = next
			hits += n
		}
	}
	if pd, ok := up.Patch["preferredDefault"].(map[string]interface{}); ok {
		if next, n := editDefaultLiteral(pd, decide); n > 0 {
			up.Patch["preferredDefault"] = next
			hits += n
		}
	}
	return hits
}

// copyStringKeyMap — поверхностная копия карты.
func copyStringKeyMap(in map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// directionDefaultLiteral — имя, которое умолчание Направления называет
// ЛИТЕРАЛОМ: `X` или `!X` (язык паттернов, configtypes/matcher.go).
//
// Только литерал — ссылка на узел по имени. Регулярка `/…/` — отбор по
// финальному тегу, а не ссылка (NODE_LINK.md §4.3), и операции над именем её
// не трогают: правка регулярки поменяла бы выбор и для других узлов.
func directionDefaultLiteral(pd map[string]interface{}) (name string, negated bool, ok bool) {
	raw, _ := pd["tag"].(string)
	if raw == "" || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "!/") {
		return "", false, false
	}
	if strings.HasPrefix(raw, "!") {
		return strings.TrimPrefix(raw, "!"), true, true
	}
	return raw, false, true
}

// withDirectionDefaultLiteral — копия умолчания с литералом на новое имя.
// Копия, а не правка на месте: карта может делиться с буфером формы.
func withDirectionDefaultLiteral(pd map[string]interface{}, name string, negated bool) map[string]interface{} {
	out := copyStringKeyMap(pd)
	if negated {
		name = "!" + name
	}
	out["tag"] = name
	return out
}

// EditDirectionNames — имена в Направлениях: опции (addOutbounds), умолчание
// селектора (options.default) и литеральное умолчание отбора
// (preferredDefault) — в теле собственной записи и в USER-патче любой. Тело
// записи-ссылки живёт в шаблоне или пресете, патч пресета пересобирает
// синхронизация: их обход не трогает. hit получает тег и число задетых ссылок.
func EditDirectionNames(dirs []configtypes.Direction, decide RootRefDecide, hit func(tag string, hits int)) {
	for i := range dirs {
		d := &dirs[i]
		hits := 0
		if d.Ref == "" {
			var n int
			d.AddOutbounds, n = EditNameList(d.AddOutbounds, decide)
			hits += n
			d.Options, n = editOptionsDefault(d.Options, decide)
			hits += n
			d.PreferredDefault, n = editDefaultLiteral(d.PreferredDefault, decide)
			hits += n
		}
		for u := range d.Updates {
			up := &d.Updates[u]
			if up.Ref != configtypes.RefUser || up.Patch == nil {
				continue
			}
			hits += EditUserPatchNames(up, decide)
		}
		if hits > 0 {
			hit(d.Tag, hits)
		}
	}
}

// RootNameRef — ссылка состояния на корневое имя.
type RootNameRef struct {
	Name   string
	Holder string // место словами, для ответов Debug API
	Link   bool   // NodeLink, а не имя строкой
	Preset string // id пресета, если ссылается его переменная
}

// RootNameRefs — все ссылки состояния на корневые имена. Выключенные правила и
// Направления считаются тоже: включённые обратно, они ведут туда же.
func RootNameRefs(st *State) []RootNameRef {
	var out []RootNameRef
	add := func(name, holder string) {
		if name != "" {
			out = append(out, RootNameRef{Name: name, Holder: holder})
		}
	}
	vars := func(m map[string]string, holder, preset string) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if m[k] != "" {
				out = append(out, RootNameRef{Name: m[k], Holder: holder + " vars." + k, Preset: preset})
			}
		}
	}
	EditNodeLinks(st.Sources, func(l NodeLink, space string) (NodeLink, LinkAction) {
		if strings.TrimSpace(l.FolderID) == "" && space == "" {
			out = append(out, RootNameRef{Name: l.Tag, Link: true})
		}
		return l, LinkKeep
	})
	for i := range st.Rules {
		r := &st.Rules[i]
		num := 0
		if r.Num != nil {
			num = *r.Num
		}
		if r.Kind == RuleKindPreset {
			holder := fmt.Sprintf("rule preset %q (num %d)", r.Ref, num)
			vars(r.Vars, holder, r.Ref)
			add(r.RuleSetOptions().DownloadDetour, holder+" download_detour")
			continue
		}
		holder := fmt.Sprintf("rule %q (num %d)", r.Name, num)
		if r.IsMultiPart() {
			// Правило из частей: цель — у каждой части своя, место — одно.
			seen := map[string]bool{}
			for _, o := range r.RulePartOutbounds() {
				if !seen[o] {
					seen[o] = true
					add(o, holder+" outbound")
				}
			}
		} else if body, err := r.BodyMap(); err == nil {
			o, _ := body["outbound"].(string)
			add(o, holder+" outbound")
		}
		add(r.RuleSetOptions().DownloadDetour, holder+" download_detour")
	}
	for _, v := range st.Vars {
		add(v.Value, "vars."+v.Name)
	}
	for i := range st.DNS.Servers {
		srv := &st.DNS.Servers[i]
		name := srv.Tag
		if name == "" {
			name = srv.Ref
		}
		holder := fmt.Sprintf("dns server %q", name)
		d, _ := srv.Body["detour"].(string)
		add(d, holder+" detour")
		vars(srv.Vars, holder, "")
	}
	for i := range st.Directions {
		dirs := st.Directions[i : i+1 : i+1]
		seen := map[string]bool{}
		EditDirectionNames(dirs, func(name string) (string, RootRefAction) {
			if !seen[name] {
				seen[name] = true
				holder := fmt.Sprintf("direction %q", dirs[0].Tag)
				if def, _ := dirs[0].Options["default"].(string); def == name {
					holder += " options.default"
				}
				add(name, holder)
			}
			return name, RootRefMiss
		}, func(string, int) {})
	}
	return out
}

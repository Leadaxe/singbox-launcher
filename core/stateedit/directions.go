package stateedit

// Направления: список, чтение, включить и выключить, удалить с одной целью
// замены — по образцу вкладки Directions (SPEC 104, SPEC 203).

import (
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// DirectionView — строка списка Направлений.
type DirectionView struct {
	Tag     string `json:"tag"`
	Enabled bool   `json:"enabled"`
	Type    string `json:"type,omitempty"`
	// Source — own (своё), template (из шаблона) или preset (даёт правило-пресет).
	Source string `json:"source"`
	Preset string `json:"preset,omitempty"`
	// Main — основное Направление: не выключается и не удаляется.
	Main bool `json:"main,omitempty"`
	// Auto — есть парная группа автовыбора `<tag>-auto`.
	Auto bool `json:"auto"`
	// Include — что предлагается внутри, кроме узлов.
	Include []string `json:"include,omitempty"`
	// ChangedFields — поля Направления шаблона или пресета, которые заменил
	// человек; их снимает reset.
	ChangedFields []string `json:"changed_fields,omitempty"`
	// Warnings — какие настройки сборка не выполняет: выражение, которое не
	// читается, сервер папки, показанной одной группой.
	Warnings []string `json:"warnings,omitempty"`
	UsedBy   []UsedBy `json:"used_by"`
}

func directionView(st *state.State, td *template.TemplateData, i int) (DirectionView, configtypes.Direction) {
	d := st.Directions[i]
	body := build.ResolveDirections(st.Directions[i:i+1:i+1], td, build.TargetSpecFromState(st))[0]
	v := DirectionView{
		Tag: d.Tag, Enabled: !d.Disabled, Type: body.Type, Source: "own",
		Main: isMainDirection(td, d.Tag), Auto: body.Auto != nil, Include: body.AddOutbounds,
		ChangedFields: changedFields(&d),
	}
	switch d.Ref {
	case "":
	case configtypes.RefTemplate:
		v.Source = "template"
	default:
		v.Source, v.Preset = "preset", d.Ref
	}
	v.UsedBy = append(usedBy(st, state.NodeLink{Tag: d.Tag}, d.Tag), usedBy(st, state.NodeLink{Tag: d.AutoTag()}, d.AutoTag())...)
	body.Auto = autoView(body.Auto)
	return v, body
}

func isMainDirection(td *template.TemplateData, tag string) bool {
	return td != nil && tag != "" && td.MainDirectionTag() == tag
}

func findDirection(st *state.State, tag string) (int, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return -1, fieldErr("tag", "tag is required")
	}
	for i := range st.Directions {
		if st.Directions[i].Tag == tag {
			return i, nil
		}
	}
	return -1, fmt.Errorf("direction %q: %w", tag, ErrNotFound)
}

// ListDirections — Направления в порядке состояния.
func ListDirections(st *state.State, td *template.TemplateData) []DirectionView {
	out := make([]DirectionView, 0, len(st.Directions))
	issues := build.DirectionIssues(st, td)
	for i := range st.Directions {
		v, _ := directionView(st, td, i)
		v.Warnings = issueTexts(issues[v.Tag])
		out = append(out, v)
	}
	return out
}

// GetDirection — Направление и его тело после слияния с шаблоном и пресетами.
func GetDirection(st *state.State, td *template.TemplateData, tag string) (DirectionView, configtypes.Direction, error) {
	i, err := findDirection(st, tag)
	if err != nil {
		return DirectionView{}, configtypes.Direction{}, err
	}
	v, body := directionView(st, td, i)
	v.Warnings = issueTexts(build.DirectionIssues(st, td)[v.Tag])
	return v, body, nil
}

func issueTexts(issues []config.DirectionIssue) []string {
	var out []string
	for _, issue := range issues {
		out = append(out, issue.Text(false))
	}
	return out
}

// SetDirectionEnabled включает или выключает Направление; ссылки на него не
// меняются. Основное и единственное включённое не выключаются: на основное
// сборка переводит трафик, которому больше некуда идти.
func SetDirectionEnabled(st *state.State, td *template.TemplateData, tag string, enabled bool) (DirectionView, bool, error) {
	i, err := findDirection(st, tag)
	if err != nil {
		return DirectionView{}, false, err
	}
	changed := st.Directions[i].Disabled == enabled
	if changed && !enabled {
		if isMainDirection(td, st.Directions[i].Tag) {
			return DirectionView{}, false, conflictErr("%q is the main direction: it cannot be switched off", tag)
		}
		if !otherDirectionOn(st, i) {
			return DirectionView{}, false, conflictErr("%q is the only direction that is on: it cannot be switched off", tag)
		}
	}
	st.Directions[i].Disabled = !enabled
	v, _ := directionView(st, td, i)
	return v, changed, nil
}

func otherDirectionOn(st *state.State, except int) bool {
	for i := range st.Directions {
		if i != except && !st.Directions[i].Disabled {
			return true
		}
	}
	return false
}

// DeleteDirectionResult — исход удаления Направления.
type DeleteDirectionResult struct {
	Tag   string `json:"tag"`
	Moved *Moved `json:"moved,omitempty"`
	// LinksRemoved, DirectionsUpdated, Dangling — как у DeleteServerResult.
	LinksRemoved      []string `json:"links_removed"`
	DirectionsUpdated []string `json:"directions_updated"`
	Dangling          []string `json:"dangling"`
}

// DeleteDirection удаляет Направление вместе с его `-auto`, как корзина на
// вкладке Directions: одиночные цели переходят на target, detour, позиции
// цепочек, члены групп и опции других Направлений снимаются.
func DeleteDirection(st *state.State, td *template.TemplateData, tag, target string) (*DeleteDirectionResult, error) {
	i, err := findDirection(st, tag)
	if err != nil {
		return nil, err
	}
	d := st.Directions[i]
	switch {
	case isMainDirection(td, d.Tag):
		return nil, conflictErr("%q is the main direction: it cannot be deleted", d.Tag)
	case d.Ref == configtypes.RefTemplate && td.RequiredOutboundTags()[d.Tag]:
		return nil, conflictErr("%q is required by the template: it can only be switched off", d.Tag)
	case d.Ref != "" && d.Ref != configtypes.RefTemplate:
		return nil, conflictErr("%q comes from preset rule %q: switch the direction off, or switch off that rule (PATCH /state/rules/enabled?ref=%s)", d.Tag, d.Ref, d.Ref)
	case !otherDirectionOn(st, i):
		return nil, conflictErr("%q is the only direction that is on: it cannot be deleted", d.Tag)
	}
	names := map[string]bool{d.Tag: true, d.AutoTag(): true}
	moved, err := switchTargets(st, td, names, target)
	if err != nil {
		return nil, err
	}
	st.Directions = append(st.Directions[:i:i], st.Directions[i+1:]...)
	res := &DeleteDirectionResult{Tag: d.Tag, Moved: moved, LinksRemoved: []string{}, DirectionsUpdated: []string{}, Dangling: []string{}}
	drop := func(name string) (string, state.RootRefAction) {
		if names[name] {
			return name, state.RootRefClear
		}
		return name, state.RootRefMiss
	}
	for k := range st.Directions {
		other := &st.Directions[k]
		hits := 0
		if other.Ref == "" {
			other.AddOutbounds, hits = state.EditNameList(other.AddOutbounds, drop)
		}
		for u := range other.Updates {
			if up := &other.Updates[u]; up.Ref == configtypes.RefUser && up.Patch != nil {
				hits += state.EditUserPatchNames(up, drop)
			}
		}
		if hits > 0 {
			res.DirectionsUpdated = append(res.DirectionsUpdated, other.Tag)
		}
	}
	for _, name := range []string{d.Tag, d.AutoTag()} {
		links, dangling := dropNodeLinks(st, state.NodeLink{Tag: name})
		res.LinksRemoved = append(res.LinksRemoved, links...)
		res.Dangling = append(append(res.Dangling, dangling...), nameRefs(st, name)...)
	}
	return res, nil
}

// switchTargets переводит правила, route.final и DNS-серверы, называющие
// уходящие имена gone, на одну цель (state.SwitchRootTargets). Пустой target —
// основное Направление, а без него первая годная цель. Переводить нечего —
// nil.
func switchTargets(st *state.State, td *template.TemplateData, gone map[string]bool, target string) (*Moved, error) {
	var allowed []string
	for i := range st.Directions {
		if d := &st.Directions[i]; !d.Disabled && d.Tag != "" && !gone[d.Tag] {
			allowed = append(allowed, d.Tag)
		}
	}
	if !gone[directOutTag] {
		allowed = append(allowed, directOutTag)
	}
	target = strings.TrimSpace(target)
	known := false
	for _, t := range allowed {
		known = known || t == target
	}
	if target != "" && !known {
		return nil, fieldErr("target", "%q cannot replace it; choose one of: %s", target, strings.Join(allowed, ", "))
	}
	if len(state.SwitchRootTargets(st, gone, "")) == 0 {
		return nil, nil
	}
	if target == "" {
		if len(allowed) == 0 {
			return nil, conflictErr("nothing can take the place of the deleted target")
		}
		target = allowed[0]
		for _, t := range allowed {
			if isMainDirection(td, t) {
				target = t
			}
		}
	}
	return &Moved{Target: target, Refs: state.SwitchRootTargets(st, gone, target)}, nil
}

package stateedit

// Порядок источников, узлов папки и Направлений; возврат удалённых Направлений
// шаблона; маршрут по умолчанию.

import (
	"errors"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// SourceView — строка списка источников в его порядке.
type SourceView struct {
	ID      string           `json:"id"`
	Kind    state.SourceKind `json:"kind"`
	Name    string           `json:"name"`
	Enabled bool             `json:"enabled"`
}

// ListSources — все записи верхнего уровня по порядку.
func ListSources(st *state.State) []SourceView {
	out := make([]SourceView, 0, len(st.Sources))
	for i := range st.Sources {
		src := &st.Sources[i]
		name := src.NodeTagOrLabel()
		switch src.Kind {
		case state.SourceKindFolder:
			name = src.Name
		case state.SourceKindSubscription:
			name = SubscriptionName(src)
		}
		out = append(out, SourceView{ID: src.ID, Kind: src.Kind, Name: name, Enabled: src.Enabled})
	}
	return out
}

// permutation — откуда брать каждую позицию нового порядка. have — ключи в
// нынешнем порядке; order обязан назвать каждый ровно один раз.
func permutation(have, order []string, what string) (from []int, changed bool, err error) {
	bad := fieldErr("order", "order must contain %s, each exactly once (%d)", what, len(have))
	if len(order) != len(have) {
		return nil, false, bad
	}
	at := make(map[string][]int, len(have))
	for i, key := range have {
		at[key] = append(at[key], i)
	}
	for i, key := range order {
		list := at[key]
		if len(list) == 0 {
			return nil, false, bad
		}
		from, at[key] = append(from, list[0]), list[1:] // тёзки идут в прежнем порядке
		changed = changed || list[0] != i
	}
	return from, changed, nil
}

// ReorderSources ставит источники в порядке ids.
func ReorderSources(st *state.State, ids []string) (bool, error) {
	have := make([]string, len(st.Sources))
	for i := range st.Sources {
		have[i] = st.Sources[i].ID
	}
	from, changed, err := permutation(have, ids, "the ids of all the sources of GET /state/sources")
	if err != nil {
		return false, err
	}
	next := make([]state.Source, 0, len(from))
	for _, i := range from {
		next = append(next, st.Sources[i])
	}
	st.Sources = next
	return changed, nil
}

// ReorderFolderNodes ставит узлы папки в порядке tags.
func ReorderFolderNodes(st *state.State, ref string, tags []string) (string, bool, error) {
	at, err := FolderPlace(st, ref)
	if err != nil {
		return "", false, err
	}
	src := &st.Sources[at]
	have := make([]string, len(src.Nodes))
	for i := range src.Nodes {
		have[i] = src.Nodes[i].Tag
	}
	from, changed, err := permutation(have, tags, "the tags of all the members of the folder")
	if err != nil {
		return "", false, err
	}
	next := make([]state.Node, 0, len(from))
	for _, i := range from {
		next = append(next, src.Nodes[i])
	}
	src.Nodes = next
	return src.ID, changed, nil
}

// ReorderDirections ставит Направления в порядке tags.
func ReorderDirections(st *state.State, tags []string) (bool, error) {
	have := make([]string, len(st.Directions))
	for i := range st.Directions {
		have[i] = st.Directions[i].Tag
	}
	from, changed, err := permutation(have, tags, "the tags of all the Directions")
	if err != nil {
		return false, err
	}
	next := make([]configtypes.Direction, 0, len(from))
	for _, i := range from {
		next = append(next, st.Directions[i])
	}
	st.Directions = next
	return changed, nil
}

// MissingTemplateDirections — Направления шаблона, которых нет среди have: их
// удалили. Записи — ссылки на шаблон: тело живёт в нём.
func MissingTemplateDirections(have, fromTemplate []configtypes.Direction) []configtypes.Direction {
	existing := make(map[string]bool, len(have))
	for i := range have {
		existing[have[i].Tag] = true
	}
	var out []configtypes.Direction
	for i := range fromTemplate {
		tag := fromTemplate[i].Tag
		if tag == "" || existing[tag] {
			continue
		}
		existing[tag] = true
		out = append(out, configtypes.Direction{Tag: tag, Ref: configtypes.RefTemplate})
	}
	return out
}

// SkippedDirection — Направление, которое не вернулось, и почему.
type SkippedDirection struct {
	Tag    string `json:"tag"`
	Reason string `json:"reason"`
}

// RestoreDirections возвращает в конец списка удалённые Направления шаблона:
// одно, если назван tag, иначе все, кроме тех, чьё имя автовыбора занято. Возвращает
// теги вернувшихся и пропущенные.
func RestoreDirections(st *state.State, td *template.TemplateData, tag string) ([]string, []SkippedDirection, error) {
	missing := MissingTemplateDirections(st.Directions, td.GlobalOutbounds())
	tag = strings.TrimSpace(tag)
	names := RootNamesOf(st, td)
	restored := []string{}
	var skipped []SkippedDirection
	for _, d := range missing {
		if tag != "" && d.Tag != tag {
			continue
		}
		if err := autoNameFree(names, build.MergeOutboundUpdates(d, td, build.TargetSpecFromState(st)), nil, ""); err != nil {
			var fe *FieldError
			switch {
			case !errors.As(err, &fe):
				return nil, nil, err
			case tag != "":
				return nil, nil, fieldErr("tag", "%s", fe.Msg)
			}
			skipped = append(skipped, SkippedDirection{Tag: d.Tag, Reason: strings.TrimSuffix(fe.Msg, " Nothing was changed")})
			continue
		}
		restored = append(restored, d.Tag)
		st.Directions = append(st.Directions, d)
	}
	if tag != "" && len(restored) == 0 {
		names := make([]string, 0, len(missing))
		for _, d := range missing {
			names = append(names, d.Tag)
		}
		if len(names) == 0 {
			return nil, nil, fieldErr("tag", "nothing to restore: every Direction of the template is in the list")
		}
		return nil, nil, fieldErr("tag", "%q is not a deleted Direction of the template; deleted: %s", tag, strings.Join(names, ", "))
	}
	if len(restored) > 0 {
		// Патчи включённых пресетов — на вернувшиеся записи; правила — какими их
		// видит загрузка (см. SetRules).
		rules := st.Rules
		st.Rules = state.NormalizeRuleOrder(append([]state.Rule(nil), rules...), template.RuleOrderSpecs(td.Presets))
		build.SyncPresetGroups(st, td, build.TargetSpecFromState(st))
		st.Rules = rules
	}
	return restored, skipped, nil
}

// varRouteFinal — переменная состояния с маршрутом по умолчанию.
const varRouteFinal = "route_final"

// DefaultRoute — куда идёт трафик без своего правила: выбор человека, а без него
// — умолчание шаблона.
func DefaultRoute(st *state.State, td *template.TemplateData) string {
	for _, v := range st.Vars {
		if v.Name == varRouteFinal && v.Value != "" {
			return v.Value
		}
	}
	if td != nil && td.DefaultFinal != "" {
		return td.DefaultFinal
	}
	return directOutTag
}

// SetDefaultRoute ставит маршрут по умолчанию; allowed — цели, которые предлагает
// окно. Пустой tag — вернуть умолчание шаблона. Тот, что действует и сейчас, ничего не
// меняет.
func SetDefaultRoute(st *state.State, td *template.TemplateData, tag string, allowed []string) (bool, error) {
	tag = strings.TrimSpace(tag)
	if tag != "" && tag == DefaultRoute(st, td) {
		return false, nil
	}
	known := tag == ""
	for _, a := range allowed {
		known = known || a == tag
	}
	if !known {
		return false, fieldErr("final", "%q cannot be the default Direction; choose one of: %s", tag, strings.Join(allowed, ", "))
	}
	kept := make([]state.SettingVar, 0, len(st.Vars)+1)
	stored := ""
	for _, v := range st.Vars {
		if v.Name == varRouteFinal {
			stored = v.Value
			continue
		}
		kept = append(kept, v)
	}
	if tag != "" {
		kept = append(kept, state.SettingVar{Name: varRouteFinal, Value: tag})
	}
	st.Vars = kept
	return stored != tag, nil
}

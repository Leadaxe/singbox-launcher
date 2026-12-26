package stateedit

// Перенос и переименование узла: место и адресат, ссылки, оставшиеся на прежнем
// имени, и круги. Сам перенос — код Конфигуратора (ui/configurator/business).

import (
	"errors"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// NodePlace — индекс источника, в котором стоит узел любого вида: он сам, его
// папка или подписка.
func NodePlace(st *state.State, tag, folder string) (int, error) {
	at, err := ServerPlace(st, tag, folder)
	if err == nil || strings.TrimSpace(folder) != "" || !errors.Is(err, ErrNotFound) {
		return at, err
	}
	for _, kind := range []state.SourceKind{state.SourceKindChain, state.SourceKindAuto} {
		for i := range st.Sources {
			if st.Sources[i].Kind == kind && st.Sources[i].Tag == strings.TrimSpace(tag) {
				return i, nil
			}
		}
	}
	return -1, err
}

// DestinationFolder — индекс папки, в которую кладут узел; field — поле запроса,
// где она названа.
func DestinationFolder(st *state.State, ref, field string) (int, error) {
	at, err := FolderPlace(st, ref)
	var fe *FieldError
	switch {
	case err == nil:
		return at, nil
	case errors.Is(err, ErrNotFound):
		return -1, fieldErr(field, "there is no folder %q: GET /state/folders lists them, POST /state/folders creates one. Nothing was changed", ref)
	case errors.As(err, &fe):
		return -1, fieldErr(field, "%s. Choose a folder of yours. Nothing was changed", fe.Msg)
	}
	return -1, err
}

// ConfigTag — имя, под которым узел tag источника at называют правила; "" — его
// знает только сборка.
func ConfigTag(src *state.Source, tag string) string {
	if src.Kind != state.SourceKindFolder && src.Kind != state.SourceKindSubscription {
		return tag
	}
	final, ok := state.NodeLinkFinalTag(src.TagPolicy, tag)
	if !ok {
		return ""
	}
	return final
}

// LeftNames — ссылки по имени, оставшиеся на tag после ухода узла: пусто, если имя
// ещё кто-то носит. Сервер папки годится правилам и DNS-серверам, остальным ссылкам
// нужно имя корня.
func LeftNames(st *state.State, tag string) []string {
	if tag == "" || state.RootNameOwned(st.Sources, st.Directions, tag) {
		return nil
	}
	view := *st
	for _, o := range state.OwnServers(st.Sources) {
		if o.Tag != tag {
			continue
		}
		view.Rules = append([]state.Rule(nil), st.Rules...)
		view.DNS.Servers = append([]state.DNSServer(nil), st.DNS.Servers...)
		state.EditTargetNames(&view, false, func(name string) (string, state.RootRefAction) {
			if name == tag {
				return "", state.RootRefRename
			}
			return name, state.RootRefMiss
		})
		break
	}
	return nameRefs(&view, tag)
}

// RelinkGuard — проверка правки, после которой узлы носят другие имена или стоят в
// другом месте. Круг, который был до неё, под новыми именами читался бы новым,
// поэтому при нём отказа нет, как и у окна (business.RelinkRefusal).
type RelinkGuard struct {
	links  *LinkGuard
	broken bool
}

// WatchRelink запоминает st до правки; field — поле запроса, к которому относится
// отказ.
func WatchRelink(st *state.State, td *template.TemplateData, field string) *RelinkGuard {
	empty := *st
	empty.Sources, empty.Directions = nil, nil
	return &RelinkGuard{links: WatchLinks(st, td, field), broken: WatchLinks(&empty, td, field).Refusal(st) != nil}
}

// Check — отказ, если правка создала недопустимую ссылку.
func (g *RelinkGuard) Check(st *state.State) error {
	if g.broken {
		return nil
	}
	return g.links.Check(st)
}

package stateedit

// Перенос и переименование узла: место и адресат, ссылки, оставшиеся на прежнем
// имени, и круги. Сам перенос — код Конфигуратора (ui/configurator/business).

import (
	"errors"
	"fmt"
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

// FolderDetour — общий detour папки или подписки, через который ходит её сервер без
// своего; nil — такого нет.
func FolderDetour(src *state.Source, tag string) *state.NodeLink {
	if src.Kind != state.SourceKindFolder && src.Kind != state.SourceKindSubscription {
		return nil
	}
	for i := range src.Nodes {
		if n := &src.Nodes[i]; n.Tag == tag && n.Kind == state.SourceKindServer && n.Detour == nil && n.HandshakeDetour == nil {
			return src.Detour
		}
	}
	return nil
}

// DetourLostText — сервер без своего detour ушёл из-под общего: имя и прежний
// detour. Окно говорит то же переводом (ключ локали — английский текст).
const DetourLostText = "%q connected through %q, the detour of its old folder; in the new place it connects directly." // l10n-key

// PathChange — предупреждение, что с переносом сменился общий detour; "" — путь
// прежний.
func PathChange(tag string, before, after *state.NodeLink) string {
	switch {
	case after != nil && (before == nil || before.FolderID != after.FolderID || before.Tag != after.Tag):
		return fmt.Sprintf("%q has no detour of its own and now connects through %q, the detour of its new folder", tag, after.Tag)
	case before != nil && after == nil:
		return fmt.Sprintf(DetourLostText, tag, before.Tag) + " Set detour with PATCH /state/servers if it is needed"
	}
	return ""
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

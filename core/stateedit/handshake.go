package stateedit

import (
	"errors"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// SetHandshakeDetourResult — узел после смены jump-сервера.
type SetHandshakeDetourResult struct {
	Tag             string          `json:"tag"`
	FolderID        string          `json:"folder_id,omitempty"`
	HandshakeDetour *state.NodeLink `json:"handshake_detour,omitempty"`
	Previous        *state.NodeLink `json:"previous,omitempty"`
}

// SetHandshakeDetour ставит (ref != nil) или снимает (nil) jump-сервер узла WARP по
// MASQUE: через него открывается туннель, дальше трафик идёт напрямую. Судит та же
// проверка, что у окна сервера (config.JudgeHandshake); то, с чем узел выпал бы из
// конфига, не принимается. Снять можно всегда.
func SetHandshakeDetour(st *state.State, td *template.TemplateData, tag, folder string, ref *DetourRef) (*SetHandshakeDetourResult, error) {
	const what = "handshake_detour"
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, fieldErr("tag", "tag is required")
	}
	node, folderID, err := findServerNode(st, tag, folder, what)
	if err != nil {
		return nil, err
	}
	res := &SetHandshakeDetourResult{Tag: tag, FolderID: folderID, Previous: node.HandshakeDetour}
	if ref == nil {
		node.HandshakeDetour = nil
		return res, nil
	}

	detour := node.Detour != nil
	if folderID != "" && !detour {
		for i := range st.Sources {
			if st.Sources[i].ID == folderID {
				detour = st.Sources[i].Detour != nil
			}
		}
	}
	core := ""
	if build.CoreVersionForTarget != nil {
		core = strings.TrimSpace(build.CoreVersionForTarget(build.TargetSpecFromState(st)))
	}
	v := config.JudgeHandshake(node.Body, detour, core)
	switch {
	case !v.Applies:
		return nil, fieldErr(what, "%q is not a WARP server over MASQUE, handshake_detour does not apply to it. Nothing was changed", tag)
	case v.OldCore && core == "":
		return nil, fieldErr(what, "handshake_detour needs core %s or newer, and the version of the core is unknown. Nothing was changed", v.MinCore)
	case v.OldCore:
		return nil, fieldErr(what, "handshake_detour needs core %s or newer, installed: %s. Nothing was changed", v.MinCore, core)
	case v.Detour:
		return nil, fieldErr(what, "%q is connected through another server (detour); it cannot have both. Clear detour first. Nothing was changed", tag)
	case v.Conflict != "":
		return nil, fieldErr(what, "%q would be left out of the config: %s. Nothing was changed", tag, v.Conflict)
	}

	blockTag := template.DefaultDirectionBlockTag
	if td != nil {
		blockTag = td.DirectionBlockTag()
	}
	link, err := resolveDetour(st, KnownRuleTargets(st, td), blockTag, *ref)
	var refused *FieldError
	if errors.As(err, &refused) && refused.Field == DetourField {
		// Ту же цель ищет detour; поле и имя — этого запроса.
		return nil, fieldErr(HandshakeDetourField, "%s. Nothing was changed", strings.NewReplacer(
			DetourField, HandshakeDetourField, "unknown detour target", "unknown jump server").Replace(refused.Msg))
	}
	if err != nil {
		return nil, err
	}
	if link.Tag == tag && link.FolderID == folderID {
		return nil, fieldErr(HandshakeDetourField, "%q cannot be opened through itself. Nothing was changed", tag)
	}
	if why := jumpServerProblem(st, td, *link); why != "" {
		return nil, fieldErr(HandshakeDetourField, "%q cannot be a jump server: %s. Nothing was changed", link.Tag, why)
	}
	node.HandshakeDetour = link
	res.HandshakeDetour = link
	return res, nil
}

// jumpServerProblem — почему через цель туннель не открыть; "" — годится.
func jumpServerProblem(st *state.State, td *template.TemplateData, link state.NodeLink) string {
	const (
		off    = "it is switched off"
		chain  = "it is a chain"
		direct = "its traffic can go directly or be blocked"
	)
	judge := func(n *state.Node, on bool) string {
		switch {
		case !on || !n.Enabled:
			return off
		case n.Kind == state.SourceKindChain:
			return chain
		case config.IsTerminalBody(n.Body):
			return direct
		}
		return ""
	}
	if link.FolderID != "" {
		for i := range st.Sources {
			if st.Sources[i].ID != link.FolderID {
				continue
			}
			for j := range st.Sources[i].Nodes {
				if n := &st.Sources[i].Nodes[j]; n.Tag == link.Tag {
					return judge(n, st.Sources[i].Enabled)
				}
			}
		}
		return ""
	}
	terminals := []string{directOutTag, template.DefaultDirectionBlockTag}
	if td != nil {
		terminals = append(append(terminals, td.DirectionBlockTag()), td.SystemOutboundTags()...)
	}
	for i := range st.Sources {
		n := &st.Sources[i].Node
		if n.Kind != state.SourceKindServer && n.Kind != state.SourceKindChain && n.Kind != state.SourceKindAuto {
			continue
		}
		if n.Tag == link.Tag {
			return judge(n, true)
		}
		if n.Kind == state.SourceKindServer && config.IsTerminalBody(n.Body) {
			terminals = append(terminals, n.Tag)
		}
	}
	dirs := build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st))
	for _, d := range dirs {
		if d.Tag == link.Tag && d.Disabled {
			return off
		}
	}
	if config.DirectionsToTerminals(dirs, terminals)[link.Tag] {
		return direct
	}
	return ""
}

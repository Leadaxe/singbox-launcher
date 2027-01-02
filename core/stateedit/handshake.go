package stateedit

import (
	"errors"
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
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
	core := TargetCore(st)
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
		direct = "its traffic goes directly or is blocked"
		group  = "it can block the traffic, or it picks between servers and a direct connection by itself"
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
	terminals := td.SystemTerminals()
	if terminals[link.Tag] != "" {
		return direct
	}
	for i := range st.Sources {
		n := &st.Sources[i].Node
		if n.Kind != state.SourceKindServer && n.Kind != state.SourceKindChain && n.Kind != state.SourceKindAuto {
			continue
		}
		if n.Tag == link.Tag {
			return judge(n, true)
		}
		if typ := config.TerminalBodyType(n.Body); n.Kind == state.SourceKindServer && typ != "" {
			terminals[n.Tag] = typ
		}
	}
	dirs := build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st))
	for _, d := range dirs {
		if d.Tag == link.Tag && d.Disabled {
			return off
		}
	}
	if config.HandshakeUnfit(dirs, terminals)[link.Tag] {
		return group
	}
	return ""
}

// TargetCore — версия ядра, которое исполнит конфиг; "" — неизвестна.
func TargetCore(st *state.State) string {
	if build.CoreVersionForTarget == nil {
		return ""
	}
	return strings.TrimSpace(build.CoreVersionForTarget(build.TargetSpecFromState(st)))
}

const handshakeModeField = config.HandshakeModeField

// SetHandshakeMode пишет узлу WARP по MASQUE режим Handshake detour, остальное в теле
// прежнее.
func SetHandshakeMode(node *state.Node, mode config.HandshakeMode) error {
	ob, err := NodeBodyMap(node.Body)
	if err != nil {
		return err
	}
	nodeflow.UnfoldKeyBlocks(ob)
	config.SetHandshakeMode(ob, mode)
	return WriteBody(node, SchemeOfBody(ob), ob, nil)
}

// patchHandshakeMode — поле handshake_detour_mode из PATCH /state/servers; null — auto.
func patchHandshakeMode(node *state.Node, f Fields) error {
	if !f.has(handshakeModeField) {
		return nil
	}
	now := config.JudgeHandshake(node.Body, false, "")
	if !now.Applies {
		return fieldErr(handshakeModeField, "handshake_detour_mode applies to Cloudflare WARP servers over MASQUE, and %q is not one. Nothing was changed", node.Tag)
	}
	v, err := f.Text(handshakeModeField)
	if err != nil {
		return err
	}
	mode := config.HandshakeMode(strings.ToLower(strings.TrimSpace(v)))
	switch mode {
	case "":
		mode = config.HandshakeAuto
	case config.HandshakeAuto, config.HandshakeH3, config.HandshakeH2:
	default:
		return fieldErr(handshakeModeField, "handshake_detour_mode is auto, h3 or h2, got %q. Nothing was changed", v)
	}
	if mode == now.Mode {
		return nil
	}
	settled := node.Body
	if err := SetHandshakeMode(node, mode); err != nil {
		return refusedBody(err)
	}
	SourceAfterWrite(node, settled, true)
	return nil
}

// HandshakeModeWarning — почему режим сервера не подействует; "" — подействует.
func HandshakeModeWarning(st *state.State, tag, folder string) string {
	node, _, err := ownServer(st, tag, folder)
	if err != nil {
		return ""
	}
	switch v := config.JudgeHandshake(node.Body, false, TargetCore(st)); {
	case v.Mode == config.HandshakeAuto:
		return ""
	case v.ModeOldCore:
		return fmt.Sprintf("saved, but has no effect: needs VPN core %s or newer", v.ModeMinCore)
	case node.HandshakeDetour == nil:
		return "saved, but has no effect: the server has no jump server (handshake_detour)"
	}
	return ""
}

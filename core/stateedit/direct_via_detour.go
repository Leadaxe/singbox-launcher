package stateedit

// Прямые соединения Tailscale через detour (поле записи direct_via_detour): одно
// суждение у переключателя окна и у Debug API.

import (
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
)

// Почему переключатель не действует; окно переводит эти же тексты.
const (
	DirectDetourPortText = "Not available with a listening port"                                                                             // l10n-key
	DirectDetourOwnText  = "Set in JSON"                                                                                                     // l10n-key
	DirectDetourCoreText = "Not available: needs VPN core %s or newer. Devices connect to each other directly, bypassing the detour server." // l10n-key
)

// DirectDetourRow — переключатель узла.
type DirectDetourRow struct {
	// Visible — узел Tailscale, и detour у него есть, свой или папки.
	Visible bool
	// On — что показать; Why — почему не меняется, "" — меняется.
	On  bool
	Why string
	// MinCore — ядро, которого не хватает; подставляется в Why.
	MinCore string
}

// Text — причина по-английски.
func (r DirectDetourRow) Text() string {
	if r.MinCore != "" {
		return fmt.Sprintf(r.Why, r.MinCore)
	}
	return r.Why
}

// DirectDetourOf — переключатель узла node из папки folderID (у корневого пуст);
// core — версия ядра, которое исполнит конфиг.
func DirectDetourOf(sources []state.Source, node *state.Node, folderID, core string) DirectDetourRow {
	v := config.JudgeDirectViaDetour(node.Body, core)
	detour := detourInPlace(sources, node, folderID)
	r := DirectDetourRow{Visible: v.Applies && detour != nil && strings.TrimSpace(detour.Tag) != ""}
	switch {
	case v.OldCore:
		r.Why, r.MinCore = DirectDetourCoreText, v.MinCore
	case v.Own:
		r.Why, r.On = DirectDetourOwnText, true
	case v.Blocked != "":
		r.Why = DirectDetourPortText
	default:
		r.On = node.DirectViaDetour
	}
	return r
}

func coreVersionOf(st *state.State) string {
	if build.CoreVersionForTarget == nil {
		return ""
	}
	return build.CoreVersionForTarget(build.TargetSpecFromState(st))
}

// patchDirectViaDetour — поле direct_via_detour из PATCH /state/servers. Включить
// нельзя там, где переключатель недоступен из-за самого узла; старое ядро и узел без
// detour не мешают: поле подействует, когда они сменятся (DirectDetourWarning).
func patchDirectViaDetour(node *state.Node, f Fields) error {
	const field = "direct_via_detour"
	if !f.has(field) {
		return nil
	}
	on, err := f.Flag(field)
	if err != nil {
		return err
	}
	if on == nil || !*on {
		node.DirectViaDetour = false
		return nil
	}
	switch v := config.JudgeDirectViaDetour(node.Body, ""); {
	case !v.Applies:
		return fieldErr(field, "direct_via_detour applies to Tailscale servers, and %q is not one. Nothing was changed", node.Tag)
	case v.Own:
		return fieldErr(field, "%s: wireguard_dialer.detour of the body already names the server for direct connections. Nothing was changed", DirectDetourOwnText)
	case v.Blocked != "":
		return fieldErr(field, "%s: the body has %s. Nothing was changed", DirectDetourPortText, v.Blocked)
	}
	node.DirectViaDetour = true
	return nil
}

// DirectDetourWarning — почему включённое поле пока не действует; "" — действует или
// выключено.
func DirectDetourWarning(st *state.State, tag, folder string) string {
	node, src, err := ownServer(st, tag, folder)
	if err != nil || !node.DirectViaDetour {
		return ""
	}
	folderID := ""
	if src != nil {
		folderID = src.ID
	}
	switch r := DirectDetourOf(st.Sources, node, folderID, coreVersionOf(st)); {
	case !r.Visible:
		return "saved, but has no effect: the server has no detour"
	case r.MinCore != "":
		return "saved, but has no effect: needs VPN core " + r.MinCore + " or newer"
	}
	return ""
}

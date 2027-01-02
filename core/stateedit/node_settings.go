package stateedit

// Настройки своего сервера, которые меняются без правки остального тела: флаги
// записи, выход Tailscale, сертификат OpenConnect.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
)

// ServerSettingFields — поля PATCH /state/servers, кроме detour и
// handshake_detour: имена те же, что в записи узла; exit_node, server, port, vhttp и
// handshake_detour_mode — поля его тела.
var ServerSettingFields = []string{
	"allow_local", "allow_lan", "allow_gateway", "own_routes", "skip_tailscale_presets",
	"disable_taildrop_commands", "disable_taildrop_autosave", "taildrop_double_copy", "exit_node", "warp_profile",
	"server", "port", "vhttp", handshakeModeField, "direct_via_detour",
}

// TunnelIngressType — клиентский туннель, чей входящий поток ядро умеет
// выпускать к этому устройству: #filter пресета `tunnel-ingress`. MASQUE обеих
// форм: на ядре 1.15 старая становится новой при сборке.
func TunnelIngressType(typ string) bool {
	return TunnelRoutesType(typ) || typ == "masque" || typ == "masque-client"
}

// TunnelRoutesType — туннель, чьи собственные сети умеют пускаться отдельно:
// #filter пресета `tunnel-routes`.
func TunnelRoutesType(typ string) bool {
	switch typ {
	case "wireguard", "openvpn-client", "openconnect":
		return true
	}
	return false
}

// PatchServerSettings меняет присланные настройки своего сервера: корневого или
// члена папки. У узла подписки их нет: запись переписывает провайдер. Включить
// то, чего у сервера этого вида не бывает, нельзя, выключить можно.
func PatchServerSettings(st *state.State, tag, folder string, f Fields) (NodeDetail, bool, error) {
	node, src, err := ownServer(st, tag, folder)
	if err != nil {
		return NodeDetail{}, false, err
	}
	before, err := json.Marshal(node)
	if err != nil {
		return NodeDetail{}, false, err
	}
	typ := bodyType(node.Body)
	tunnel, tailscale := TunnelIngressType(typ), typ == config.SchemeTailscale
	const tunnels, tailnet = "WireGuard, OpenVPN and OpenConnect servers", "Tailscale servers"
	flags := []struct {
		name    string
		field   *bool
		applies bool
		to      string
	}{
		{"allow_local", &node.AllowLocal, tunnel, tunnels},
		{"allow_lan", &node.AllowLan, tunnel, tunnels},
		{"allow_gateway", &node.AllowGateway, tunnel, tunnels},
		{"own_routes", &node.OwnRoutes, tunnel, tunnels},
		{"skip_tailscale_presets", &node.SkipTailscalePresets, tailscale, tailnet},
		{"disable_taildrop_commands", &node.DisableTaildropCommands, tailscale, tailnet},
		{"disable_taildrop_autosave", &node.DisableTaildropAutosave, tailscale, tailnet},
	}
	for _, flag := range flags {
		if !f.has(flag.name) {
			continue
		}
		on, err := f.Flag(flag.name)
		if err != nil {
			return NodeDetail{}, false, err
		}
		if on != nil && *on && !flag.applies {
			return NodeDetail{}, false, fieldErr(flag.name, "%s applies to %s, and %q is of type %q. Nothing was changed", flag.name, flag.to, node.Tag, typ)
		}
		*flag.field = on != nil && *on
	}
	if f.has("warp_profile") {
		on, err := f.Flag("warp_profile")
		if err != nil {
			return NodeDetail{}, false, err
		}
		if on != nil && *on && !config.JudgeWarpProfile(node.Body, nil, "").Applies {
			return NodeDetail{}, false, fieldErr("warp_profile", "warp_profile applies to WARP servers over WireGuard, and %q is not one. Nothing was changed", node.Tag)
		}
		node.WarpProfile = on
	}
	if err := patchWarpServer(node, f); err != nil {
		return NodeDetail{}, false, err
	}
	if err := patchWarpHTTP(node, f); err != nil {
		return NodeDetail{}, false, err
	}
	if err := patchHandshakeMode(node, f); err != nil {
		return NodeDetail{}, false, err
	}
	if err := patchDirectViaDetour(node, f); err != nil {
		return NodeDetail{}, false, err
	}
	if f.has("taildrop_double_copy") {
		var peer *state.TaildropPeer
		if err := f.read("taildrop_double_copy", &peer, `{"peer_id":…, "peer_name"?:…}`); err != nil {
			return NodeDetail{}, false, err
		}
		if peer != nil {
			if !tailscale {
				return NodeDetail{}, false, fieldErr("taildrop_double_copy", "taildrop_double_copy applies to %s, and %q is of type %q. Nothing was changed", tailnet, node.Tag, typ)
			}
			if peer.PeerID = strings.TrimSpace(peer.PeerID); peer.PeerID == "" {
				return NodeDetail{}, false, fieldErr("taildrop_double_copy.peer_id", "peer_id is required: the id of a device of the tailnet; null — no double copy")
			}
		}
		node.TaildropDoubleCopy = peer
	}
	if f.has("exit_node") {
		value, err := f.Text("exit_node")
		if err != nil {
			return NodeDetail{}, false, err
		}
		if !tailscale {
			return NodeDetail{}, false, fieldErr("exit_node", "exit_node applies to %s, and %q is of type %q. Nothing was changed", tailnet, node.Tag, typ)
		}
		if err := SetExitNode(node, value); err != nil {
			return NodeDetail{}, false, fieldErr("exit_node", "%s", err.Error())
		}
	}
	after, err := json.Marshal(node)
	if err != nil {
		return NodeDetail{}, false, err
	}
	return nodeDetail(st, node, src), !bytes.Equal(before, after), nil
}

// WarpProfileWarning — почему включённый warp_profile сервера не подействует; "" —
// подействует, выключен или не про него.
func WarpProfileWarning(st *state.State, tag, folder string) string {
	node, _, err := ownServer(st, tag, folder)
	if err != nil || node.WarpProfile == nil || !*node.WarpProfile {
		return ""
	}
	core := ""
	if build.CoreVersionForTarget != nil {
		core = build.CoreVersionForTarget(build.TargetSpecFromState(st))
	}
	switch v := config.JudgeWarpProfile(node.Body, node.WarpProfile, core); {
	case !v.Applies:
		return ""
	case v.ForeignHeaders:
		return "saved, but has no effect: the server has AmneziaWG headers (S1–S4, H1–H4) that WARP does not understand"
	case v.OldCore:
		return fmt.Sprintf("saved, but has no effect: needs VPN core %s or newer", v.MinCore)
	}
	return ""
}

// ownServer — сервер корня или папки; у узла подписки — отказ.
func ownServer(st *state.State, tag, folder string) (*state.Node, *state.Source, error) {
	node, src, err := findNode(st, state.SourceKindServer, tag, folder)
	if err != nil {
		return nil, nil, err
	}
	if src != nil && src.Kind == state.SourceKindSubscription {
		return nil, nil, fieldErr("folder", "%q is a subscription: its nodes are managed by the provider. Copy the server to a folder of yours first", folder)
	}
	if node.Kind != state.SourceKindServer {
		return nil, nil, fieldErr("tag", "%q is a %s, not a server", tag, node.Kind)
	}
	return node, src, nil
}

// FixCertificate исправляет сертификат своего узла OpenConnect.
func FixCertificate(st *state.State, tag, folder string, fix TLSFix) (NodeDetail, bool, error) {
	node, src, err := ownServer(st, tag, folder)
	if err != nil {
		return NodeDetail{}, false, err
	}
	if typ := bodyType(node.Body); typ != "openconnect" {
		return NodeDetail{}, false, fieldErr("tag", "%q is of type %q, not openconnect", tag, typ)
	}
	before := node.Body
	if err := ApplyTLSFix(node, fix); err != nil {
		if errors.Is(err, ErrCertFixCAPath) {
			return NodeDetail{}, false, fieldErr("tls", "%q takes its certificates from the file in tls.certificate_authority_path: change that file. Nothing was changed", tag)
		}
		return NodeDetail{}, false, err
	}
	return nodeDetail(st, node, src), !sameJSON(before, node.Body), nil
}

func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	p, _ := json.Marshal(x) // разобранное собирается всегда
	q, _ := json.Marshal(y)
	return bytes.Equal(p, q)
}

// SetExitNode ставит `exit_node` тела узла Tailscale; пустое value убирает поле.
//
// У узла с источником-телом (`singbox_outbound`, вид json) правится текст
// источника, тело материализуется из него — тем же путём, что Apply вкладки
// JSON. У узла из ссылки или INI правится тело, происхождение не меняется.
func SetExitNode(node *state.Node, value string) error {
	const field = "exit_node"
	jsonOrigin := node.Origin == nil || node.Origin.IsJSON()
	src := []byte(node.Body)
	if jsonOrigin && node.Origin != nil && strings.TrimSpace(node.Origin.Raw) != "" {
		src = []byte(node.Origin.Raw)
	}
	edited, err := SetBodyTopLevelString(src, field, strings.TrimSpace(value))
	if err != nil {
		return fmt.Errorf("edit node body: %w", err)
	}
	var mat *config.ServerNodeMaterial
	if jsonOrigin {
		mat, err = config.MaterializeServerNode("", json.RawMessage(edited))
	} else {
		mat, err = config.MaterializeEditedBody(json.RawMessage(edited))
	}
	if err != nil {
		return err
	}
	before := node.Body
	node.Body = mat.Body
	node.ReplaceDerivedWarnings(mat.Warnings)
	node.RevalidateCoreVerdictAfterBodyChange(before)
	if jsonOrigin {
		o := state.Origin{}
		if node.Origin != nil {
			o = *node.Origin
		}
		o.Kind = mat.OriginKind
		o.Raw = mat.OriginRaw
		node.Origin = &o
	}
	return nil
}

// SetBodyTopLevelString ставит строковое поле верхнего уровня JSON-объекта,
// сохраняя порядок остальных ключей; пустое value убирает поле. Новое поле
// дописывается в конец. Результат компактный.
func SetBodyTopLevelString(body []byte, key, value string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("node body is not a JSON object")
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	first := true
	put := func(k string, v []byte) error {
		kb, err := json.Marshal(k)
		if err != nil {
			return err
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(v)
		return nil
	}
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	replaced := false
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, _ := kt.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if k == key {
			replaced = true
			if value == "" {
				continue
			}
			raw = valueJSON
		}
		if err := put(k, raw); err != nil {
			return nil, err
		}
	}
	if !replaced && value != "" {
		if err := put(key, valueJSON); err != nil {
			return nil, err
		}
	}
	buf.WriteByte('}')
	var out bytes.Buffer
	if err := json.Compact(&out, buf.Bytes()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// TLSFix — что пишется в `tls` узла OpenConnect. Заполнено одно поле.
type TLSFix struct {
	// TrustPEM — PEM сертификата строками: добавляется в
	// tls.certificate_authority (повтор не дублируется).
	TrustPEM []string
	// Pin — pin-sha256 листа: tls.peer_fingerprint = [Pin], insecure снят.
	Pin string
	// Insecure — tls.insecure = true.
	Insecure bool
	// ServerName — tls.server_name.
	ServerName string
}

// ErrCertFixCAPath — сертификаты узла лежат в файле, добавить к ним нельзя.
var ErrCertFixCAPath = errors.New("node uses tls.certificate_authority_path")

// NodeBodyMap — тело узла картой; пустое тело — пустая карта.
func NodeBodyMap(body json.RawMessage) (map[string]interface{}, error) {
	ob := map[string]interface{}{}
	if len(body) == 0 {
		return ob, nil
	}
	if err := json.Unmarshal(body, &ob); err != nil {
		return nil, fmt.Errorf("node body: %w", err)
	}
	return ob, nil
}

// ApplyTLSFix — правка тела; у узла с источником singbox источник
// переписывается тем же телом (как форма, SPEC 167).
func ApplyTLSFix(node *state.Node, fix TLSFix) error {
	ob, err := NodeBodyMap(node.Body)
	if err != nil {
		return err
	}
	tls, _ := ob["tls"].(map[string]interface{})
	if tls == nil {
		tls = map[string]interface{}{}
	}
	switch {
	case len(fix.TrustPEM) > 0:
		if p, _ := tls["certificate_authority_path"].(string); strings.TrimSpace(p) != "" {
			return ErrCertFixCAPath
		}
		tls["certificate_authority"] = appendPEM(tls["certificate_authority"], fix.TrustPEM)
	case fix.Pin != "":
		tls["peer_fingerprint"] = []interface{}{fix.Pin}
		delete(tls, "insecure")
	case fix.Insecure:
		tls["insecure"] = true
	case fix.ServerName != "":
		tls["server_name"] = fix.ServerName
	default:
		return errors.New("nothing to change")
	}
	ob["tls"] = tls
	body, err := json.Marshal(ob)
	if err != nil {
		return err
	}
	before := node.Body
	node.Body = body
	node.RevalidateCoreVerdictAfterBodyChange(before)
	if node.Origin != nil && node.Origin.Kind == state.OriginKindSingbox {
		node.Origin.Raw = string(body)
	}
	return nil
}

// appendPEM — строки PEM к имеющемуся listable-значению (строка или
// список); тот же сертификат второй раз не добавляется.
func appendPEM(cur interface{}, add []string) []interface{} {
	var out []interface{}
	switch v := cur.(type) {
	case string:
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	case []interface{}:
		out = append(out, v...)
	}
	joined := make([]string, 0, len(out))
	for _, x := range out {
		if s, ok := x.(string); ok {
			joined = append(joined, s)
		}
	}
	if strings.Contains(strings.Join(joined, "\n"), strings.Join(add, "\n")) {
		return out
	}
	for _, s := range add {
		out = append(out, s)
	}
	return out
}

package stateedit

// Адрес сервера WARP: смена адреса и порта и подсказка у Detour, когда сервер стоит
// за шлюзом NAT64 (SPEC 191 §6). Общее у окна сервера и Debug API.

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/warp"
)

// SetWarpServer пишет узлу адрес и порт одной правкой, остальное в теле прежнее.
func SetWarpServer(node *state.Node, host string, port int) error {
	ob, err := NodeBodyMap(node.Body)
	if err != nil {
		return err
	}
	config.SetWarpServer(ob, host, port)
	return WriteBody(node, SchemeOfBody(ob), ob, nil)
}

// SetWarpHTTP пишет узлу WARP по MASQUE версию HTTP, остальное в теле прежнее.
func SetWarpHTTP(node *state.Node, http config.WarpHTTP) error {
	ob, err := NodeBodyMap(node.Body)
	if err != nil {
		return err
	}
	config.SetWarpHTTP(ob, http)
	return WriteBody(node, SchemeOfBody(ob), ob, nil)
}

// ErrBadSNI — имя сайта записано неверно; узел прежний.
var ErrBadSNI = errors.New(BadSNIText)

// BadSNIText — текст ErrBadSNI, окно переводит его же.
const BadSNIText = "Not a valid domain name." // l10n-key

// SetWarpSNI пишет узлу WARP по MASQUE имя сайта, "" убирает его; остальное в теле
// прежнее.
func SetWarpSNI(node *state.Node, name string) error {
	if name = strings.TrimSpace(name); name != "" && !warp.ValidHost(strings.Replace(name, "_", "-", -1)) {
		return ErrBadSNI
	}
	ob, err := NodeBodyMap(node.Body)
	if err != nil {
		return err
	}
	config.SetWarpSNI(ob, name)
	next := node.Clone()
	if err := WriteBody(&next, SchemeOfBody(ob), ob, nil); err != nil {
		return err
	}
	if config.WarpSNI(next.Body) != name { // правило реестра сняло имя
		return ErrBadSNI
	}
	*node = next
	return nil
}

// patchWarpHTTP — поле vhttp из PATCH /state/servers; null — auto.
func patchWarpHTTP(node *state.Node, f Fields) error {
	const field = "vhttp"
	if !f.has(field) {
		return nil
	}
	now, ok := config.WarpServerOf(node.Body)
	if !ok || !now.Masque {
		return fieldErr(field, "vhttp applies to Cloudflare WARP servers over MASQUE, and %q is not one. Nothing was changed", node.Tag)
	}
	v, err := f.Text(field)
	if err != nil {
		return err
	}
	http := config.WarpHTTP(strings.ToLower(strings.TrimSpace(v)))
	switch http {
	case "":
		http = config.WarpHTTPAuto
	case config.WarpHTTPAuto, config.WarpHTTP3, config.WarpHTTP2:
	default:
		return fieldErr(field, "vhttp is auto, h3 or h2, got %q. Nothing was changed", v)
	}
	if http == now.HTTP {
		return nil
	}
	if http == config.WarpHTTP2 && node.HandshakeDetour != nil {
		return fieldErr(field, "h2 does not work with a handshake detour: it works only over HTTP/3. Clear handshake_detour first. Nothing was changed")
	}
	settled := node.Body
	if err := SetWarpHTTP(node, http); err != nil {
		return refusedBody(err)
	}
	SourceAfterWrite(node, settled, true)
	return nil
}

// patchWarpServer — поля server и port из PATCH /state/servers.
func patchWarpServer(node *state.Node, f Fields) error {
	if !f.has("server") && !f.has("port") {
		return nil
	}
	now, ok := config.WarpServerOf(node.Body)
	if !ok {
		field := "server"
		if !f.has(field) {
			field = "port"
		}
		return fieldErr(field, "%s applies to Cloudflare WARP servers, and %q is not one: change its address with body. Nothing was changed", field, node.Tag)
	}
	host, port := now.Host, now.Port
	if f.has("server") {
		v, err := f.Text("server")
		if err != nil {
			return err
		}
		host = warp.TrimHost(v)
		if picked := now.Lists("").RandomInBlock(host, nil); picked != "" {
			host = picked
		}
		if !warp.ValidHost(host) {
			return fieldErr("server", "server must be an IP address or a name without a port, got %q; the known ones and the blocks: GET /warp/servers. Nothing was changed", v)
		}
	}
	if f.has("port") {
		port = 0
		if err := f.read("port", &port, "a number from 1 to 65535"); err != nil {
			return err
		}
		if !warp.ValidPort(port) {
			return fieldErr("port", "port must be a number from 1 to 65535. Nothing was changed")
		}
	}
	if host == now.Host && port == now.Port {
		return nil
	}
	settled := node.Body
	if err := SetWarpServer(node, host, port); err != nil {
		return refusedBody(err)
	}
	SourceAfterWrite(node, settled, true)
	return nil
}

// Nat64HintKind — что сказать у Detour сервера за шлюзом; имена общие с L×Box,
// machine — свой.
type Nat64HintKind string

const (
	HintNetwork      Nat64HintKind = "network"      // Detour пуст, в сети есть IPv6
	HintNoIPv6       Nat64HintKind = "noIpv6"       // Detour пуст, IPv6 в сети нет
	HintMachine      Nat64HintKind = "machine"      // Detour пуст, о сети машины не известно
	HintDetour       Nat64HintKind = "detour"       // IPv6 даёт сервер в Detour
	HintDetourNoIPv6 Nat64HintKind = "detourNoIpv6" // у сервера в Detour нет IPv6-адреса
)

// Тексты подсказки: окно переводит их же.
const (
	HintNetworkText      = "The gateway is reached over IPv6."                                                     // l10n-key
	HintNoIPv6Text       = "Your network has no IPv6. Set a WARP server here."                                     // l10n-key
	HintMachineText      = "The gateway is reached over IPv6. If the machine has no IPv6, set a WARP server here." // l10n-key
	HintDetourText       = "IPv6 comes from %s."                                                                   // l10n-key
	HintDetourNoIPv6Text = "%s has no IPv6 address, the gateway will not answer. Choose another server."           // l10n-key
)

// Nat64Hint — подсказка у Detour.
type Nat64Hint struct {
	Kind Nat64HintKind
	// Server — имя сервера в Detour.
	Server string
	// Handshake — у сервера handshake detour: в Detour ничего не поставить.
	Handshake bool
	// Bridge — сервер WARP, который можно поставить в Detour; только у noIpv6 и
	// machine.
	Bridge *state.NodeLink
}

// Warning — без правки сервер не подключится.
func (h *Nat64Hint) Warning() bool { return h.Kind == HintNoIPv6 || h.Kind == HintDetourNoIPv6 }

// Text — подсказка по-английски.
func (h *Nat64Hint) Text() string {
	switch h.Kind {
	case HintNoIPv6:
		if h.Handshake {
			return NoIPv6HandshakeText
		}
		return HintNoIPv6Text
	case HintMachine:
		if h.Handshake {
			return HintNetworkText
		}
		return HintMachineText
	case HintDetour:
		return fmt.Sprintf(HintDetourText, h.Server)
	case HintDetourNoIPv6:
		return fmt.Sprintf(HintDetourNoIPv6Text, h.Server)
	}
	return HintNetworkText
}

// Nat64HintOf — подсказка узлу node; nil — он не за шлюзом. folderID и tag — его
// адрес среди sources (у корневого folderID пуст), machine — конфиг удалённой машины:
// о её сети ничего не известно. networkIPv6 — есть ли IPv6 в сети этого компьютера.
func Nat64HintOf(sources []state.Source, node *state.Node, folderID, tag string, machine bool, networkIPv6 func() bool) *Nat64Hint {
	at, ok := config.WarpServerOf(node.Body)
	if !ok || warp.Nat64Of(at.Host) == nil {
		return nil
	}
	detour := detourInPlace(sources, node, folderID)
	if detour != nil && strings.TrimSpace(detour.Tag) != "" {
		h := &Nat64Hint{Kind: HintDetour, Server: detour.Tag}
		if n := nodeByLink(sources, *detour); n != nil {
			if has, known := config.TunnelHasIPv6(n.Body); known && !has {
				h.Kind = HintDetourNoIPv6
			}
		}
		return h
	}
	h := &Nat64Hint{Kind: HintNoIPv6, Handshake: hasHandshakeDetour(node, at)}
	switch {
	case machine:
		h.Kind = HintMachine
	case networkIPv6():
		return &Nat64Hint{Kind: HintNetwork}
	}
	if node.HandshakeDetour == nil { // вместе с ним detour не бывает
		h.Bridge = nat64Bridge(sources, folderID, tag)
	}
	return h
}

// detourInPlace — detour узла или папки, где он лежит.
func detourInPlace(sources []state.Source, node *state.Node, folderID string) *state.NodeLink {
	if folderID != "" && node.Detour == nil {
		for i := range sources {
			if sources[i].ID == folderID {
				return sources[i].Detour
			}
		}
	}
	return node.Detour
}

// NoIPv6WarningText — предупреждение под адресом сервера WARP, которому нужен IPv6, а в
// сети его нет.
const NoIPv6WarningText = "No IPv6 on your network. Add an IPv4 WARP server in Detour to connect to this IPv6 server." // l10n-key

// NoIPv6HandshakeText — то же при handshake detour: Detour вместе с ним не бывает, а
// соединение после открытия идёт напрямую.
const NoIPv6HandshakeText = "No IPv6 on your network. This address will not open with a handshake detour." // l10n-key

// hasHandshakeDetour — у узла MASQUE выбран handshake detour, Detour недоступен.
func hasHandshakeDetour(node *state.Node, at config.WarpServer) bool {
	return at.Masque && node.HandshakeDetour != nil && strings.TrimSpace(node.HandshakeDetour.Tag) != ""
}

// NoIPv6Text — предупреждение об адресе host; "" — он не IPv6 или IPv6 в сети есть.
func NoIPv6Text(host string, networkIPv6 func() bool) string {
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() != nil || networkIPv6() {
		return ""
	}
	return NoIPv6WarningText
}

// WarpNoIPv6Of — то же для узла node. Через detour адрес открывает другой сервер, а о
// сети удалённой машины не известно: тогда предупреждения нет.
func WarpNoIPv6Of(sources []state.Source, node *state.Node, folderID string, machine bool, networkIPv6 func() bool) string {
	at, ok := config.WarpServerOf(node.Body)
	if !ok || machine {
		return ""
	}
	if d := detourInPlace(sources, node, folderID); d != nil && strings.TrimSpace(d.Tag) != "" {
		return ""
	}
	text := NoIPv6Text(at.Host, networkIPv6)
	if text != "" && hasHandshakeDetour(node, at) {
		return NoIPv6HandshakeText
	}
	return text
}

// WarpNoIPv6 — то же для сервера по имени и папке.
func WarpNoIPv6(st *state.State, tag, folder string, machine bool, networkIPv6 func() bool) string {
	node, src, err := findNode(st, state.SourceKindServer, tag, folder)
	if err != nil {
		return ""
	}
	folderID := ""
	if src != nil {
		folderID = src.ID
	}
	return WarpNoIPv6Of(st.Sources, node, folderID, machine, networkIPv6)
}

// nodeByLink — узел по ссылке; nil — группа, Направление или никого.
func nodeByLink(sources []state.Source, l state.NodeLink) *state.Node {
	for i := range sources {
		s := &sources[i]
		if s.Kind == state.SourceKindFolder || s.Kind == state.SourceKindSubscription {
			if l.FolderID != "" && s.ID == l.FolderID {
				return nodeInFolder(s, l.Tag)
			}
		} else if l.FolderID == "" && s.NodeTagOrLabel() == l.Tag {
			return &s.Node
		}
	}
	return nil
}

// nat64Bridge — первый включённый сервер WARP с прямым адресом, своим IPv6 и без
// чужих переходов: сначала в папке самого узла, потом в остальных своих.
func nat64Bridge(sources []state.Source, folderID, tag string) *state.NodeLink {
	fits := func(n *state.Node) bool {
		if n.Kind != state.SourceKindServer || !n.Enabled || n.Detour != nil || n.HandshakeDetour != nil {
			return false
		}
		at, ok := config.WarpServerOf(n.Body)
		has, _ := config.TunnelHasIPv6(n.Body)
		return ok && has && warp.Nat64Of(at.Host) == nil
	}
	in := func(s *state.Source) *state.NodeLink {
		switch s.Kind {
		case state.SourceKindFolder:
			if !s.Enabled || s.Detour != nil {
				return nil
			}
			for i := range s.Nodes {
				if n := &s.Nodes[i]; fits(n) && !(s.ID == folderID && n.Tag == tag) {
					return &state.NodeLink{FolderID: s.ID, Tag: n.Tag}
				}
			}
		case state.SourceKindServer:
			if name := s.NodeTagOrLabel(); fits(&s.Node) && !(folderID == "" && name == tag) {
				return &state.NodeLink{Tag: name}
			}
		}
		return nil
	}
	own := folderAt(sources, folderID)
	if own >= 0 {
		if l := in(&sources[own]); l != nil {
			return l
		}
	}
	for i := range sources {
		if i != own {
			if l := in(&sources[i]); l != nil {
				return l
			}
		}
	}
	return nil
}

// WarpServerFacts — сервер WARP по имени и папке и подсказка ему; для GET
// /warp/servers.
func WarpServerFacts(st *state.State, tag, folder string, machine bool, networkIPv6 func() bool) (config.WarpServer, *Nat64Hint, error) {
	node, src, err := findNode(st, state.SourceKindServer, tag, folder)
	if err != nil {
		return config.WarpServer{}, nil, err
	}
	at, ok := config.WarpServerOf(node.Body)
	if !ok {
		return at, nil, fieldErr("tag", "%q is not a Cloudflare WARP server", tag)
	}
	folderID := ""
	if src != nil {
		folderID = src.ID
	}
	return at, Nat64HintOf(st.Sources, node, folderID, tag, machine, networkIPv6), nil
}

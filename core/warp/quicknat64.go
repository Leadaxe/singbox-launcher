package warp

// quicknat64.go — серверы быстрого старта через шлюз NAT64 (SPEC 191 §6). Шлюз
// отвечает только по IPv6, и в любой сети его дают первые два сервера WARP;
// Cloudflare видит адрес шлюза, поэтому страна выхода — страна шлюза.

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// QuickServer — сервер полного набора быстрого старта; имена общие с L×Box.
type QuickServer string

const (
	ServerWireguard       QuickServer = "wireguard"
	ServerMasque          QuickServer = "masque"
	ServerWireguardNat64  QuickServer = "wireguardNat64"
	ServerMasqueNat64     QuickServer = "masqueNat64"
	ServerMasqueHandshake QuickServer = "masqueHandshake"
)

// quickNat64Servers — серверы через шлюз по порядку поиска.
var quickNat64Servers = []QuickServer{ServerWireguardNat64, ServerMasqueNat64, ServerMasqueHandshake}

// quickFolderOrder — порядок в папке: первым — тот, ради кого автовыбор.
var quickFolderOrder = []QuickServer{ServerMasqueHandshake, ServerWireguard, ServerMasque, ServerWireguardNat64, ServerMasqueNat64}

func directServer(t Transport) QuickServer {
	if t == TransportMasque {
		return ServerMasque
	}
	return ServerWireguard
}

// InAuto — берёт ли сервер автовыбор. Тот, чей весь трафик идёт через бесплатный
// публичный шлюз, включают только руками.
func (s QuickServer) InAuto() bool { return s != ServerWireguardNat64 && s != ServerMasqueNat64 }

// Name — имя в папке; loc — страна из ответа проверки, а не страна шлюза.
func (s QuickServer) Name(loc string) string {
	name := "WARP WireGuard"
	switch s {
	case ServerMasque, ServerMasqueHandshake:
		name = "WARP MASQUE"
	case ServerWireguardNat64:
		name = "WARP NAT64"
	case ServerMasqueNat64:
		name = "WARP MASQUE + NAT64"
	}
	if flag := CountryFlag(loc); flag != "" {
		return name + " " + flag
	}
	if s == ServerMasqueHandshake {
		return name + " (NAT64)" // без флага имя было бы как у прямого
	}
	return name
}

// QuickMiss — почему сервера нет в папке; значение — английский текст для API, окно
// переводит его же.
type QuickMiss string

const (
	MissNoAccount   QuickMiss = "there is no account for it"                                   // l10n-key
	MissNoBridge    QuickMiss = "no WARP server works on this network"                         // l10n-key
	MissSilent      QuickMiss = "no NAT64 gateway answered"                                    // l10n-key
	MissSameCountry QuickMiss = "the gateways answered, but the country did not change"        // l10n-key
	MissNoHelper    QuickMiss = "it connects through a NAT64 server, and none works"           // l10n-key
	MissInterrupted QuickMiss = "the server test was interrupted"                              // l10n-key
	MissOldCore     QuickMiss = "it needs core 1.15, chosen on the Local tab, in the Core row" // l10n-key
	MissOldMachine  QuickMiss = "it needs core 1.15 on the machine"                            // l10n-key
	MissLink        QuickMiss = "the server it goes through is no longer in the folder"        // l10n-key
)

// Trace — ответ cdn-cgi/trace через узел: страна и узел Cloudflare на выходе.
type Trace struct {
	Loc, Colo string
	Delay     time.Duration
	Err       error
}

func (t Trace) ok() bool { return t.Err == nil && t.Loc != "" }

// ParseTrace — страна и узел из тела cdn-cgi/trace.
func ParseTrace(body string) (loc, colo string) {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if v := strings.TrimPrefix(line, "loc="); v != line {
			loc = strings.ToUpper(v)
		}
		if v := strings.TrimPrefix(line, "colo="); v != line {
			colo = strings.ToUpper(v)
		}
	}
	return loc, colo
}

// NoLink — TraceNode ни через кого не идёт.
const NoLink = -1

// TraceNode — узел проверки; Detour и Handshake — место в списке узла, через
// который он идёт или открывается, NoLink — напрямую.
type TraceNode struct {
	URI               string
	Detour, Handshake int
}

// TraceFunc спрашивает страну через узлы targets, все сразу. Ошибка — проверка не
// состоялась вовсе; молчание узла — его Trace.Err.
type TraceFunc func(ctx context.Context, nodes []TraceNode, targets []int) (map[int]Trace, error)

// QuickNat64 — чем кончился один сервер через шлюз.
type QuickNat64 struct {
	Server QuickServer
	// Tried — «Amsterdam: timeout», строка на шлюз, который не подошёл.
	Tried []string
	// Trace — принятый ответ; nil — сервера нет, причина в Miss.
	Trace   *Trace
	Gateway string
	Miss    QuickMiss
	Message string
	// Tag — имя в папке; пусто, пока не добавлен.
	Tag string
}

// QuickNode — узел, который прогон кладёт в папку. Detour и Handshake — имя
// (Name) другого узла того же вызова либо тег уже лежащего в папке.
type QuickNode struct {
	Name, URI         string
	Detour, Handshake string
	InAuto            bool
}

// quickBuilt — работающий сервер прогона.
type quickBuilt struct {
	server            QuickServer
	uri               func(name string) (string, error)
	detour, handshake QuickServer
	trace             *Trace
	tag               string // имя в папке, когда он уже там
}

func (b *quickBuilt) name() string {
	if b.trace == nil {
		return b.server.Name("")
	}
	return b.server.Name(b.trace.Loc)
}

// MTU сервера внутри другого WARP и того, кто через него открывается: полный пакет
// обязан поместиться во внешний туннель.
const (
	nat64WireguardMTU = 1200
	nat64MasqueMTU    = 1150
)

// MTUInsideWarp — MTU сервера WARP, который идёт внутри другого WARP.
func MTUInsideWarp(masque bool) int {
	if masque {
		return nat64MasqueMTU
	}
	return nat64WireguardMTU
}

// nat64Attempts — попыток на шлюз: живой иногда молчит один раз.
const nat64Attempts = 2

type nat64Search struct {
	wg     *Account
	masque *MasqueAccount
	// have — работающие серверы прогона и папки.
	have  map[QuickServer]*quickBuilt
	trace TraceFunc
	// oldCore — почему открыть туннель через другой сервер нельзя: ядро старое; "" —
	// можно.
	oldCore QuickMiss
	// masqueHost и masqueSNI — сервер, который после открытия идёт напрямую: адрес
	// обязан отвечать по HTTP/2 и HTTP/3.
	masqueHost string
	masqueSNI  string
	onResult   func(QuickNat64)
}

func (s *nat64Search) miss(server QuickServer, why QuickMiss, message string, tried []string) {
	s.onResult(QuickNat64{Server: server, Miss: why, Message: message, Tried: tried})
}

// bridge — прямой сервер, который даёт IPv6: без своего адреса IPv6 шлюз через него
// молчит.
func (s *nat64Search) bridge(server QuickServer) *quickBuilt {
	if server == ServerWireguard && (s.wg == nil || s.wg.ClientV6 == "") ||
		server == ServerMasque && (s.masque == nil || s.masque.ClientV6 == "") {
		return nil
	}
	return s.have[server]
}

// chain — узлы проверки: каждый стоит после того, через кого идёт.
type chain struct {
	nodes []TraceNode
	at    map[QuickServer]int
}

func (c *chain) add(b *quickBuilt) error {
	uri, err := b.uri(b.name())
	if err != nil {
		return err
	}
	n := TraceNode{URI: uri, Detour: NoLink, Handshake: NoLink}
	if b.detour != "" {
		n.Detour = c.at[b.detour]
	}
	if b.handshake != "" {
		n.Handshake = c.at[b.handshake]
	}
	if c.at == nil {
		c.at = map[QuickServer]int{}
	}
	c.at[b.server] = len(c.nodes)
	c.nodes = append(c.nodes, n)
	return nil
}

// run ищет недостающие серверы; причины остальных уходят в onResult.
func (s *nat64Search) run(ctx context.Context) map[QuickServer]*quickBuilt {
	found := map[QuickServer]*quickBuilt{}
	var wanted []QuickServer
	for _, server := range quickNat64Servers {
		if s.have[server] == nil {
			wanted = append(wanted, server)
		}
	}
	if len(wanted) == 0 || len(nat64.Gateways) == 0 {
		return found
	}
	wg, mq := s.bridge(ServerWireguard), s.bridge(ServerMasque)
	if wg == nil && mq == nil {
		for _, server := range wanted {
			s.miss(server, MissNoBridge, "", nil)
		}
		return found
	}

	// Где выходят прямые серверы: шлюз обязан сменить и страну, и узел Cloudflare.
	var bridges chain
	var all []int
	for _, b := range []*quickBuilt{wg, mq} {
		if b != nil && bridges.add(b) == nil {
			all = append(all, len(bridges.nodes)-1)
		}
	}
	base := map[QuickServer]Trace{}
	if direct, err := s.trace(ctx, bridges.nodes, all); err == nil {
		for server, at := range bridges.at {
			if t := direct[at]; t.ok() {
				base[server] = t
			}
		}
	}
	moved := func(t Trace, via QuickServer, g *Nat64Gateway) bool {
		was, ok := base[via]
		if !ok {
			for _, was = range base {
				ok = true
			}
		}
		if !ok {
			return g != nil && t.Loc == g.Country
		}
		return t.Loc != was.Loc && t.Colo != was.Colo
	}

	s.throughGateways(ctx, wanted, wg, mq, bridges, moved, found)
	for _, server := range wanted {
		if server == ServerMasqueHandshake {
			s.openedThrough(ctx, moved, found)
		}
	}
	return found
}

// throughGateways — серверы 3 и 4: шлюзы по одному, оба сервера рядом.
func (s *nat64Search) throughGateways(ctx context.Context, wanted []QuickServer, wg, mq *quickBuilt, bridges chain, moved func(Trace, QuickServer, *Nat64Gateway) bool, found map[QuickServer]*quickBuilt) {
	var open []QuickServer
	for _, server := range wanted {
		if server == ServerMasqueHandshake {
			continue
		}
		masque := server == ServerMasqueNat64
		if v := nat64.server(masque); masque && s.masque == nil || !masque && s.wg == nil || v.Server == "" || len(v.Ports) == 0 {
			s.miss(server, MissNoAccount, "", nil)
			continue
		}
		open = append(open, server)
	}
	tried, answered, fatal := map[QuickServer][]string{}, map[QuickServer]bool{}, error(nil)
	for i := range nat64.Gateways {
		g := nat64.Gateways[i]
		if len(open) == 0 {
			break
		}
		if fatal = ctx.Err(); fatal != nil {
			break
		}
		c := chain{nodes: append([]TraceNode(nil), bridges.nodes...), at: map[QuickServer]int{}}
		for server, at := range bridges.at {
			c.at[server] = at
		}
		var round []*quickBuilt
		for _, server := range open {
			b := s.behind(server, g, wg, mq)
			if err := c.add(b); err != nil {
				tried[server] = append(tried[server], g.Name+": "+err.Error())
				continue
			}
			round = append(round, b)
		}
		answers := map[int]Trace{}
		for n := 0; n < nat64Attempts && fatal == nil; n++ {
			var ask []int
			for _, b := range round {
				if at := c.at[b.server]; !answers[at].ok() {
					ask = append(ask, at)
				}
			}
			if len(ask) == 0 {
				break
			}
			var got map[int]Trace
			got, fatal = s.trace(ctx, c.nodes, ask)
			for at, t := range got {
				answers[at] = t
			}
		}
		if fatal != nil {
			break
		}
		for _, b := range round {
			t := answers[c.at[b.server]]
			if !t.ok() {
				tried[b.server] = append(tried[b.server], fmt.Sprintf("%s: %s", g.Name, traceErr(t)))
				continue
			}
			if !moved(t, b.detour, &g) {
				answered[b.server] = true
				tried[b.server] = append(tried[b.server], fmt.Sprintf("%s: %s %s", g.Name, t.Loc, t.Colo))
				continue
			}
			b.trace = &t
			found[b.server] = b
			s.onResult(QuickNat64{Server: b.server, Trace: &t, Gateway: g.Name, Tried: tried[b.server]})
			var rest []QuickServer
			for _, server := range open {
				if server != b.server {
					rest = append(rest, server)
				}
			}
			open = rest
		}
	}
	for _, server := range open {
		switch {
		case fatal != nil:
			s.miss(server, MissInterrupted, fatal.Error(), tried[server])
		case answered[server]:
			s.miss(server, MissSameCountry, "", tried[server])
		default:
			s.miss(server, MissSilent, "", tried[server])
		}
	}
}

func traceErr(t Trace) string {
	if t.Err == nil {
		return "no result"
	}
	return t.Err.Error()
}

// behind — сервер за шлюзом: 3 идёт через 1, 4 через 2, молчащего заменяет другой.
func (s *nat64Search) behind(server QuickServer, g Nat64Gateway, wg, mq *quickBuilt) *quickBuilt {
	b := &quickBuilt{server: server}
	masque := server == ServerMasqueNat64
	v := nat64.server(masque)
	host, port := g.Address(v.Server), v.Ports[0]
	via := wg
	if masque && mq != nil || wg == nil {
		via = mq
	}
	b.detour = via.server
	b.uri = func(name string) (string, error) {
		if masque {
			return s.masqueURI(host, port, "auto", name)
		}
		a := *s.wg
		// Без маскировки: он идёт внутри моста, прятать нечего.
		a.AWG, a.KeepAlive, a.MTU, a.Name = nil, 25, nat64WireguardMTU, name
		a.Endpoint = net.JoinHostPort(host, strconv.Itoa(port))
		return a.ToWireguardURI()
	}
	return b
}

func (s *nat64Search) masqueURI(host string, port int, vhttp, name string) (string, error) {
	a := *s.masque
	a.Server, a.Port, a.MTU, a.Name = host, port, nat64MasqueMTU, name
	a.ApplyNodeOptions(vhttp, s.masqueSNI)
	return a.ToMasqueURI()
}

// openedThrough — сервер 5: открывается через 3, а без него через 4, дальше идёт
// напрямую и держит страну.
func (s *nat64Search) openedThrough(ctx context.Context, moved func(Trace, QuickServer, *Nat64Gateway) bool, found map[QuickServer]*quickBuilt) {
	const server = ServerMasqueHandshake
	switch {
	case s.masque == nil:
		s.miss(server, MissNoAccount, "", nil)
		return
	case s.oldCore != "":
		s.miss(server, s.oldCore, "", nil)
		return
	}
	var tried []string
	changed := true
	for _, helper := range []QuickServer{ServerWireguardNat64, ServerMasqueNat64} {
		h := found[helper]
		if h == nil {
			h = s.have[helper]
		}
		if h == nil || s.have[h.detour] == nil {
			continue
		}
		b := &quickBuilt{server: server, handshake: helper, uri: func(name string) (string, error) {
			return s.masqueURI(s.masqueHost, quickStart.Masque.Port, "h3", name)
		}}
		var c chain
		if c.add(s.have[h.detour]) != nil || c.add(h) != nil || c.add(b) != nil {
			continue
		}
		var t Trace
		for n := 0; n < nat64Attempts && !t.ok(); n++ {
			got, err := s.trace(ctx, c.nodes, []int{2})
			if err != nil {
				s.miss(server, MissInterrupted, err.Error(), tried)
				return
			}
			t = got[2]
		}
		if t.ok() && (moved(t, ServerMasque, nil) || h.trace != nil && t.Loc == h.trace.Loc) {
			b.trace = &t
			found[server] = b
			s.onResult(QuickNat64{Server: server, Trace: &t, Tried: tried})
			return
		}
		if t.ok() {
			changed = false
			tried = append(tried, fmt.Sprintf("%s: %s %s", h.name(), t.Loc, t.Colo))
		} else {
			tried = append(tried, fmt.Sprintf("%s: %s", h.name(), traceErr(t)))
		}
	}
	if !changed {
		s.miss(server, MissSameCountry, "", tried)
		return
	}
	s.miss(server, MissNoHelper, "", tried)
}

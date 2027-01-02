package warp

import (
	"context"
	"errors"
	"math/rand"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Серверы через шлюз NAT64: кто через кого идёт, когда шлюз годится, что говорится о
// тех, кого нет, и какие узлы ложатся в папку.

func trace(loc, colo string) Trace { return Trace{Loc: loc, Colo: colo, Delay: 90 * time.Millisecond} }

var silent = Trace{Err: errors.New("timeout")}

// net64 — сеть проверки: прямые серверы выходят в DE, остальных решают gateway (по
// городу и протоколу) и helper.
type net64 struct {
	gateway func(city string, masque bool) Trace
	helper  func(masque bool) Trace
	asked   []string
}

func isMasque(uri string) bool { return strings.HasPrefix(uri, "masque://") }

func (n *net64) trace(_ context.Context, nodes []TraceNode, targets []int) (map[int]Trace, error) {
	out := map[int]Trace{}
	pick := func(at int, masque, wg string) string {
		if isMasque(nodes[at].URI) {
			return masque
		}
		return wg
	}
	for _, at := range targets {
		t := nodes[at]
		switch {
		case t.Handshake != NoLink:
			n.asked = append(n.asked, "5>"+pick(t.Handshake, "4", "3")+">"+pick(nodes[t.Handshake].Detour, "2", "1"))
			out[at] = silent
			if n.helper != nil {
				out[at] = n.helper(isMasque(nodes[t.Handshake].URI))
			}
		case t.Detour != NoLink:
			n.asked = append(n.asked, pick(at, "4", "3")+">"+pick(t.Detour, "2", "1"))
			u, _ := url.Parse(t.URI)
			out[at] = n.gateway(Nat64Of(u.Hostname()).Name, isMasque(t.URI))
		default:
			out[at] = trace("DE", "FRA")
		}
	}
	return out, nil
}

type nat64Run struct {
	st    QuickState
	nodes []QuickNode
	asked string
}

func (r nat64Run) node(name string) *QuickNode {
	for i := range r.nodes {
		if r.nodes[i].Name == name {
			return &r.nodes[i]
		}
	}
	return nil
}

func (r nat64Run) miss(s QuickServer) QuickMiss {
	for _, n := range r.st.Nat64 {
		if n.Server == s {
			return n.Miss
		}
	}
	return "?"
}

func runNat64(t *testing.T, n *net64, wgDown, masqueDown, oldCore bool) nat64Run {
	t.Helper()
	priv, pub, _ := GenerateKeypair()
	mpriv, mpub, _ := GenerateECDSAKeypair()
	var r nat64Run
	q := NewQuickStart(map[Transport]bool{TransportAWG: true, TransportMasque: true}, QuickDeps{
		Accounts: Accounts{
			WG: func() *Account {
				return &Account{PrivateKey: priv, PeerPublic: pub, ClientV4: "172.16.0.2", ClientV6: "fd01::2"}
			},
			Masque: func() *MasqueAccount {
				return &MasqueAccount{PrivateKeyDER: mpriv, ServerPubDER: mpub, ClientV4: "172.16.0.2", ClientV6: "fd01::2"}
			},
		},
		VPNRunning: func() bool { return false },
		Probe: func(_ context.Context, uri string) (time.Duration, error) {
			if isMasque(uri) && masqueDown || !isMasque(uri) && wgDown {
				return 0, errors.New("timeout")
			}
			return time.Millisecond, nil
		},
		Trace: n.trace,
		OldCore: func() QuickMiss {
			if oldCore {
				return MissOldCore
			}
			return ""
		},
		Add: func(nodes []QuickNode) (tags []string, err error) {
			r.nodes = nodes
			for _, n := range nodes {
				tags = append(tags, n.Name)
			}
			return tags, nil
		},
	})
	r.st = q.Run(context.Background())
	r.asked = strings.Join(n.asked, " ")
	return r
}

func TestNat64QuickServers(t *testing.T) {
	nl, gb := trace("NL", "AMS"), trace("GB", "LHR")
	always := func(tr Trace) func(string, bool) Trace { return func(string, bool) Trace { return tr } }
	help := func(tr Trace) func(bool) Trace { return func(bool) Trace { return tr } }

	r := runNat64(t, &net64{gateway: always(nl), helper: help(nl)}, false, false, false)
	if r.asked != "3>1 4>2 5>3>1" || r.st.Outcome != OutcomeReady {
		t.Errorf("all work: asked %s, %s", r.asked, r.st.Outcome)
	}
	var names []string
	for _, n := range r.nodes {
		names = append(names, n.Name)
	}
	if got := strings.Join(names, "|"); got != "WARP MASQUE 🇳🇱|WARP WireGuard|WARP MASQUE|WARP NAT64 🇳🇱|WARP MASQUE + NAT64 🇳🇱" {
		t.Errorf("order: %s", got)
	}
	three, four, five := r.node("WARP NAT64 🇳🇱"), r.node("WARP MASQUE + NAT64 🇳🇱"), r.node("WARP MASQUE 🇳🇱")
	if three.Detour != "WARP WireGuard" || four.Detour != "WARP MASQUE" || five.Handshake != three.Name || five.Detour != "" {
		t.Errorf("links: %+v %+v %+v", three, four, five)
	}
	if three.InAuto || four.InAuto || !five.InAuto || !r.node("WARP MASQUE").InAuto {
		t.Error("auto-select takes the wrong servers")
	}
	for uri, want := range map[string]string{three.URI: "mtu=1200", four.URI: "mtu=1150", five.URI: "mtu=1150"} {
		if !strings.Contains(uri, want) {
			t.Errorf("no %s in the server", want)
		}
	}
	if strings.Contains(three.URI, "jc=") || !strings.Contains(three.URI, "fd01") {
		t.Error("the server behind the gateway is masked or has no IPv6")
	}

	// Шлюз, который не сменил страну, пропускается; флаг — из ответа.
	r = runNat64(t, &net64{gateway: func(city string, _ bool) Trace {
		if city == "Amsterdam" {
			return trace("DE", "AMS")
		}
		return gb
	}, helper: help(gb)}, false, false, false)
	if n := r.st.Nat64[0]; n.Gateway != "London" || strings.Join(n.Tried, "") != "Amsterdam: DE AMS" || n.Tag != "WARP NAT64 🇬🇧" {
		t.Errorf("a gateway that keeps the country: %+v", n)
	}

	// Замолчавший один раз спрашивается снова, и только он.
	first := true
	r = runNat64(t, &net64{gateway: func(_ string, masque bool) Trace {
		if !masque && first {
			first = false
			return silent
		}
		return nl
	}, helper: help(nl)}, false, false, false)
	if r.asked != "3>1 4>2 3>1 5>3>1" {
		t.Errorf("silent once: %s", r.asked)
	}

	// Молчащий прямой сервер заменяет другой.
	if r = runNat64(t, &net64{gateway: always(nl), helper: help(nl)}, true, false, false); r.asked != "3>2 4>2 5>3>2" {
		t.Errorf("no WireGuard: %s", r.asked)
	}
	if r = runNat64(t, &net64{gateway: always(nl), helper: help(nl)}, false, true, false); r.asked != "3>1 4>1 5>3>1" {
		t.Errorf("no MASQUE: %s", r.asked)
	}

	// Без 3 сервер 5 открывается через 4.
	r = runNat64(t, &net64{gateway: func(_ string, masque bool) Trace {
		if masque {
			return nl
		}
		return silent
	}, helper: help(nl)}, false, false, false)
	if five := r.node("WARP MASQUE 🇳🇱"); five == nil || five.Handshake != "WARP MASQUE + NAT64 🇳🇱" || r.miss(ServerWireguardNat64) != MissSilent {
		t.Errorf("without 3: %+v, %s", five, r.miss(ServerWireguardNat64))
	}

	// Ни одного через шлюз: первые два — всё равно успех, причина у каждого.
	r = runNat64(t, &net64{gateway: always(silent)}, false, false, false)
	if len(r.nodes) != 2 || r.st.Outcome != OutcomeReady || r.miss(ServerMasqueNat64) != MissSilent || r.miss(ServerMasqueHandshake) != MissNoHelper {
		t.Errorf("nothing through gateways: %d servers, %s, %+v", len(r.nodes), r.st.Outcome, r.st.Nat64)
	}
	// Старое ядро: четыре сервера, пятый назван.
	r = runNat64(t, &net64{gateway: always(nl), helper: help(nl)}, false, false, true)
	if len(r.nodes) != 4 || r.miss(ServerMasqueHandshake) != MissOldCore {
		t.Errorf("old core: %d servers, %q", len(r.nodes), r.miss(ServerMasqueHandshake))
	}
}

func TestWarpServerLists(t *testing.T) {
	was := systemTimeZone
	defer func() { systemTimeZone = was }()
	for zone, first := range map[string]string{"Europe/Moscow": "162.159.192.1", "Europe/Berlin": "engage.cloudflareclient.com"} {
		systemTimeZone = func() string { return zone }
		if l := (ServerLists{}).Direct(); l[0].Host != first || !l[0].Recommended || l[1].Recommended {
			t.Errorf("%s: %+v", zone, l)
		}
	}
	h3, h2 := ServerLists{Masque: true}.Direct(), ServerLists{Masque: true, HTTP: "h2"}.Direct()
	if len(h3) != 10 || len(h2) != 5 || !h2[1].Handshake || h3[2].Host != "162.159.198.1" || len(h3[2].HTTP) != 1 || h3[2].Handshake {
		t.Errorf("masque: %+v %+v", h3, h2)
	}
	// Ядро, которое открывает туннель и по UDP: .1 годятся, блоки HTTP/2 — нет.
	udp := ServerLists{Masque: true, Handshake: true, HandshakeUDP: true}
	if d := udp.Direct(); !d[2].Handshake || !d[2].HandshakeUDPOnly || !d[0].Handshake || d[0].HandshakeUDPOnly {
		t.Errorf("over UDP: %+v", d)
	}
	for _, b := range udp.Blocks() {
		if b.Handshake || b.HandshakeUDPOnly {
			t.Errorf("a block over UDP: %+v", b)
		}
	}
	got := map[string]bool{}
	for i := 0; i < 500; i++ {
		host, _ := udp.Random("", 443, nil)
		got[host] = true
	}
	if len(got) != 4 || !got["162.159.198.1"] || !got["162.159.199.1"] {
		t.Errorf("dice over UDP: %v", got)
	}
	for http, want := range map[string]int{"": 3, "auto": 3, "h2": 3, "h3": 0} {
		if b := (ServerLists{Masque: true, HTTP: http}).Blocks(); len(b) != want {
			t.Errorf("blocks %q: %+v", http, b)
		}
	}
	for at, want := range map[[2]string]string{
		{"h2", "162.159.198.1"}: "h3", {"h3", "162.159.199.77"}: "h2", {"auto", "162.159.198.1"}: "",
		{"h2", "162.159.199.2"}: "", {"h3", "162.159.198.2"}: "", {"h2", "warp.example"}: "",
	} {
		only, use := ServerLists{Masque: true, HTTP: at[0]}.Misfit(at[1])
		if only != want || (use == "162.159.198.2") != (want != "") {
			t.Errorf("misfit %v: %q %q", at, only, use)
		}
	}
	for i := 0; i < 2000; i++ {
		host, port, err := MasqueEndpoint("162.159.199.0/24:8443")
		if err != nil || port != 8443 || masqueLists.BlockOf(host) != "162.159.199.0/24" || net.ParseIP(host) == nil {
			t.Fatalf("block: %q %d %v", host, port, err)
		}
	}
	if _, _, err := MasqueEndpoint("10.0.0.0/24"); err == nil || masqueLists.RandomInBlock("162.159.192.0/24", nil) != "" {
		t.Errorf("a block that is not in the list")
	}
	wg := ServerLists{}
	if len(wg.Ports("162.159.192.1")) != 4 || len(wg.FallbackPorts("162.159.192.1")) != 50 {
		t.Errorf("ports: %v %v", wg.Ports(""), wg.FallbackPorts(""))
	}
	rng := rand.New(rand.NewSource(1))
	for _, l := range []ServerLists{{}, {Masque: true}, {Masque: true, HTTP: "h2"}, {Masque: true, Handshake: true}} {
		gates := l.Gateways()
		if len(gates) != 4 || Nat64Of(gates[1].Host).Name != "London" || len(l.FallbackPorts(gates[1].Host)) != 0 {
			t.Fatalf("gateways: %+v", gates)
		}
		for i := 0; i < 20; i++ {
			// За шлюзом кубик меняет только порт, у прямого — и адрес.
			if host, port := l.Random(gates[0].Host, 500, rng); host != gates[0].Host || port == 500 {
				t.Fatalf("dice behind a gateway: %s %d", host, port)
			}
			if host, port := l.Random("162.159.198.2", 500, rng); host == "162.159.198.2" || port == 500 || !ValidHost(host) ||
				(l.HTTP == "h2" || l.Handshake) && strings.HasSuffix(host, ".1") {
				t.Fatalf("dice: %s %d", host, port)
			}
			if host, _ := l.Random("162.159.199.2", 500, rng); l.Handshake && host != "162.159.198.2" {
				t.Fatalf("dice with a handshake detour: %s", host)
			}
		}
	}
	for s, ok := range map[string]bool{"162.159.192.1": true, "2a00::1": true, "warp.example": true, "1.2.3": false, "a b": false, "": false, "h:80": false} {
		if ValidHost(s) != ok {
			t.Errorf("ValidHost(%q) = %v", s, !ok)
		}
	}
}

// Списки по опубликованному отчёту об адресах: что в них есть, что берёт кубик и что
// остаётся выбором человека.
func TestWarpListsOfReport(t *testing.T) {
	wg, auto, h2 := ServerLists{}, ServerLists{Masque: true, HTTP: "auto"}, ServerLists{Masque: true, HTTP: "h2"}
	rows := wg.Rows()
	if last := rows[len(rows)-1]; last.Host != "162.159.193.0/24" || !last.ZeroTrust || len(rows) != 4+14 || !rows[len(rows)-2].IPv6 || rows[len(rows)-4].IPv6 {
		t.Errorf("WireGuard: %+v", rows)
	}
	if r := auto.Rows(); len(r) != 13 || !r[5].Block || r[6].Host != "2606:4700:103::2" || !r[7].IPv6 || r[7].ZeroTrust {
		t.Errorf("MASQUE: %+v", r)
	}
	zeroTrust := func(http string) (out string) {
		for _, o := range (ServerLists{Masque: true, HTTP: http, HandshakeUDP: true}).Rows() {
			if o.ZeroTrust {
				out += o.Host + "=" + strings.Join(o.HTTP, "+") + " "
			}
			if o.ZeroTrust && (o.Handshake || o.HandshakeUDPOnly) {
				t.Errorf("a handshake detour promised at %s", o.Host)
			}
		}
		return out
	}
	if a, b, c := zeroTrust("auto"), zeroTrust("h3"), zeroTrust("h2"); a != "162.159.197.2=h3+h2 162.159.197.1=h3 162.159.197.0/24=h2 2606:4700:102::2=h3+h2 2606:4700:102::1=h3 " ||
		b != "162.159.197.2=h3+h2 162.159.197.1=h3 2606:4700:102::2=h3+h2 2606:4700:102::1=h3 " || c != "162.159.197.2=h3+h2 162.159.197.0/24=h2 2606:4700:102::2=h3+h2 " {
		t.Errorf("Zero Trust: %s| %s| %s", a, b, c)
	}
	if only, use := h2.Misfit("162.159.197.1"); only != "h3" || use != "162.159.197.2" {
		t.Errorf("162.159.197.1 over HTTP/2: %s %s", only, use)
	}
	if _, use := h2.Misfit("2606:4700:102::1"); use != "2606:4700:102::2" {
		t.Errorf("2606:4700:102::1 over HTTP/2: %s", use)
	}
	if MasqueHTTPOf("162.159.197.3") != nil || len(MasqueHTTPOf("162.159.197.5")) != 1 {
		t.Error("the silent addresses of 162.159.197.0/24")
	}
	for _, o := range append(wg.Blocks(), auto.Blocks()...) {
		l := ServerLists{Masque: len(o.HTTP) > 0}
		if host := l.RandomInBlock(o.Host, nil); l.BlockOf(host) != o.Host && !(!l.Masque && strings.HasSuffix(host, ".1")) {
			t.Errorf("%s gives %q", o.Host, host)
		}
	}
	rng := rand.New(rand.NewSource(3))
	blocks, h2Ports := map[string]bool{}, map[int]bool{}
	for i := 0; i < 3000; i++ {
		if zt := net.ParseIP(h2.RandomInBlock("162.159.197.0/24", rng)).To4(); zt[3] < 5 || zt[3] == 255 {
			t.Fatalf("a random address of Zero Trust: %s", zt)
		}
		if host, _ := h2.Random("", 0, rng); h2.IsZeroTrust(host) {
			t.Fatalf("the dice takes %s", host)
		}
		host, _ := wg.Random("", 0, rng)
		if strings.HasPrefix(host, "162.159.193.") {
			t.Fatal("the dice takes 162.159.193.0/24")
		}
		blocks[host[:strings.LastIndex(host, ".")]] = true
		for _, zt := range []string{"162.159.193.1", "162.159.197.4", "2606:4700:102::2"} {
			if host, port := (ServerLists{Masque: zt != "162.159.193.1"}).Random(zt, 443, rng); host != zt || port == 443 {
				t.Fatalf("the dice at Zero Trust: %s %d", host, port)
			}
		}
		for _, l := range []ServerLists{auto, {Masque: true}, {Masque: true, HTTP: "h3"}, {Masque: true, Handshake: true}} {
			if host, port := l.Random("162.159.198.2", 500, rng); port != 443 && port != 8443 || strings.Contains(host, ":") {
				t.Fatalf("the dice over HTTP/3: %s %d", host, port)
			}
		}
		gate := auto.Gateways()[3].Host
		if _, port := auto.Random(gate, 500, rng); port != 443 && port != 8443 {
			t.Fatalf("the dice over HTTP/3 behind a gateway: %d", port)
		}
		_, port := h2.Random(gate, 0, rng)
		h2Ports[port] = true
	}
	if len(blocks) != 14 || len(h2Ports) != 7 {
		t.Errorf("the dice: %d blocks, %d ports over HTTP/2", len(blocks), len(h2Ports))
	}
	if auto.PortMark("162.159.198.2", 500) != PortNotEverywhere || h2.PortMark("162.159.198.2", 500) != "" ||
		h2.PortMark("162.159.198.2", 443) != PortMostReliable || auto.PortMark(auto.Gateways()[0].Host, 500) != "" || len(auto.Ports(auto.Gateways()[0].Host)) != 7 || wg.PortMark("162.159.192.1", 500) != "" {
		t.Error("marks of the ports")
	}
	if v := MasqueHTTPOf("2606:4700:0103::0002"); len(v) != 2 {
		t.Errorf("IPv6 written in full: %v", v)
	}
	if only, _ := h2.Misfit("2606:4700:103::1"); only != "h3" {
		t.Errorf("::1 over HTTP/2: %q", only)
	}
	for in, want := range map[string]string{
		"": "", "warp.example:1": "warp.example:1", "162.159.193.7:65535": "162.159.193.7:65535", "[2606:4700:d0::1]:500": "[2606:4700:d0::1]:500",
		"2606:4700:d0::1": "[2606:4700:d0::1]:2408", "10.0.0.0/24:2408": "!", "a:0": "!",
	} {
		got, err := WireguardEndpoint(in)
		if err != nil {
			got = "!"
		}
		if got != want {
			t.Errorf("WireguardEndpoint(%q) = %q, %v", in, got, err)
		}
	}
	// Блок без порта в готовом узле: окно Manual и POST /warp собирают его так же.
	priv, pub, _ := GenerateKeypair()
	node, err := GetWireguard(context.Background(), Accounts{WG: func() *Account {
		return &Account{PrivateKey: priv, PeerPublic: pub, ClientV4: "172.16.0.2"}
	}}, RegisterOptions{Endpoint: "162.159.195.0/24"}, false)
	if u, perr := url.Parse(node.URI); err != nil || perr != nil || u.Port() != "2408" || wg.BlockOf(u.Hostname()) != "162.159.195.0/24" {
		t.Errorf("a block without a port: %v %v", err, perr)
	}
	if got, err := WireguardEndpoint("8.47.69.0/24:500"); err != nil || !strings.HasPrefix(got, "8.47.69.") || !strings.HasSuffix(got, ":500") || strings.Contains(got, "/") {
		t.Errorf("a block: %q %v", got, err)
	}
}

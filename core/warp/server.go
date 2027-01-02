package warp

// server.go — адрес и порт сервера WARP: списки, из которых их выбирают в окне
// сервера, в Get WARP и через API, и кубик.

import (
	"math/rand"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// ServerOption — строка списка Server.
type ServerOption struct {
	Host        string // что пишется в узел
	Recommended bool
	// Gateway — шлюз NAT64; nil — прямой адрес.
	Gateway *Nat64Gateway
	// Shown — адрес для человека.
	Shown string
	// HTTP — версии HTTP, которые есть на адресе MASQUE: h3, h2. У WireGuard пусто.
	HTTP []string
	// Handshake — у MASQUE: адрес годится вместе с handshake detour (handshakeWorks).
	// HandshakeUDPOnly — только через jump-сервер, который пропускает UDP. У ZeroTrust
	// не проверяли, оба поля пусты.
	Handshake, HandshakeUDPOnly bool
	// Block — строка блока: в узел пишется случайный адрес из него.
	Block bool
	// IPv6 — прямой адрес IPv6: нужен IPv6 в сети или в Detour.
	IPv6 bool
	// ZeroTrust — блок или адрес клиента Zero Trust: обычной регистрации он не годится; в списке
	// последний.
	ZeroTrust bool
}

// ServerLists — списки Server и Port одного протокола. HTTP — версия, выбранная у
// MASQUE: h3, h2; auto или пусто — любая, видны все адреса.
type ServerLists struct {
	Masque bool
	HTTP   string
	// Handshake — у сервера выбран handshake detour: кубик берёт только адреса, где он
	// работает.
	Handshake bool
	// HandshakeUDP — ядро открывает туннель и по UDP jump-сервера, и режим узла это
	// позволяет (config.HandshakeOverUDP).
	HandshakeUDP bool
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Direct — прямые адреса, рекомендуемый первым; у MASQUE без тех, где нет выбранной
// версии HTTP.
func (l ServerLists) Direct() []ServerOption {
	hosts := append(append([]string(nil), masqueH3Hosts...), masqueV6Hosts...)
	if !l.Masque {
		hosts = wireguardHosts
		if local := wireguardHostsByCountry[Country()]; len(local) > 0 {
			hosts = local
		}
	}
	var out []ServerOption
	for _, h := range hosts {
		o := ServerOption{Host: h, Shown: h, Recommended: len(out) == 0, IPv6: strings.Contains(h, ":")}
		if l.Masque {
			if o.HTTP = MasqueHTTPOf(h); !l.fits(o.HTTP) {
				continue
			}
			o.Handshake, o.HandshakeUDPOnly = l.handshakeWorks(o.HTTP)
		}
		out = append(out, o)
	}
	if l.Masque {
		for _, h := range zeroTrustMasqueHosts {
			if o := (ServerOption{Host: h, Shown: h, HTTP: MasqueHTTPOf(h), IPv6: strings.Contains(h, ":"), ZeroTrust: true}); l.fits(o.HTTP) {
				out = append(out, o)
			}
		}
	}
	return out
}

// Rows — все прямые строки списка Server по порядку: IPv4, его блоки, IPv6, его блоки;
// за ними так же Zero Trust.
func (l ServerLists) Rows() []ServerOption {
	var parts [4][]ServerOption
	for _, o := range append(l.Direct(), l.Blocks()...) {
		i := 0
		if o.IPv6 {
			i++
		}
		if o.ZeroTrust {
			i += 2
		}
		parts[i] = append(parts[i], o)
	}
	var out []ServerOption
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// zeroTrust — /24 клиента Zero Trust, без последнего числа.
func (l ServerLists) zeroTrust() string {
	if l.Masque {
		return zeroTrustMasque
	}
	return zeroTrustWG
}

// IsZeroTrust — адрес или блок из сети клиента Zero Trust.
func (l ServerLists) IsZeroTrust(host string) bool {
	ip := net.ParseIP(host)
	return strings.HasPrefix(host, l.zeroTrust()) || l.Masque && ip != nil && zeroTrustMasqueV6.Contains(ip)
}

// Blocks — блоки адресов, последний — Zero Trust. У MASQUE в них есть только HTTP/2,
// при HTTP/3 их нет.
func (l ServerLists) Blocks() []ServerOption {
	out := l.ordinaryBlocks()
	zt := ServerOption{Host: l.zeroTrust() + blockSuffix, Shown: l.zeroTrust() + blockSuffix, Block: true, ZeroTrust: true}
	if l.Masque {
		zt.HTTP = masqueBlockHTTP
	}
	if !l.Masque || l.fits(zt.HTTP) {
		out = append(out, zt)
	}
	return out
}

func (l ServerLists) ordinaryBlocks() []ServerOption {
	var out []ServerOption
	if !l.Masque {
		for _, b := range wireguardBlocks {
			out = append(out, ServerOption{Host: b.String(), Shown: b.String(), Block: true, IPv6: b.IP.To4() == nil})
		}
		return out
	}
	if !l.fits(masqueBlockHTTP) {
		return nil
	}
	for _, p := range masqueH2Prefixes {
		out = append(out, ServerOption{Host: p + blockSuffix, Shown: p + blockSuffix, HTTP: masqueBlockHTTP, Block: true})
	}
	return out
}

// fits — есть ли выбранная версия среди known.
func (l ServerLists) fits(known []string) bool {
	return l.HTTP != "h3" && l.HTTP != "h2" || contains(known, l.HTTP)
}

const blockSuffix = "0/24"

var masqueBlockHTTP = []string{"h2"}

// MasqueHTTPOf — версии HTTP на прямом адресе MASQUE; nil — адрес не из известных.
func MasqueHTTPOf(host string) []string {
	if ip := net.ParseIP(host); ip != nil { // IPv6 пишут по-разному
		host = ip.String()
	}
	switch {
	case contains(masqueH3OnlyHosts, host):
		return []string{"h3"}
	case contains(masqueH3Hosts, host), contains(masqueV6Hosts, host), contains(zeroTrustMasqueHosts, host):
		return []string{"h3", "h2"}
	case masqueLists.BlockOf(host) != "":
		return masqueBlockHTTP
	}
	return nil
}

// BlockOf — блок, из которого адрес host; "" — он не из блока или стоит в списке сам.
func (l ServerLists) BlockOf(host string) string {
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	if l.IsZeroTrust(ip.String()) {
		v4 := ip.To4()
		if l.Masque && (v4 == nil || contains(zeroTrustMasqueHosts, v4.String()) || int(v4[3]) < zeroTrustMasqueFrom) {
			return ""
		}
		return l.zeroTrust() + blockSuffix
	}
	if !l.Masque {
		for _, o := range l.Direct() {
			if o.Host == host {
				return ""
			}
		}
		for _, b := range wireguardBlocks {
			if b.Contains(ip) {
				return b.String()
			}
		}
		return ""
	}
	if contains(masqueH3Hosts, host) {
		return ""
	}
	for _, p := range masqueH2Prefixes {
		if strings.HasPrefix(ip.String(), p) {
			return p + blockSuffix
		}
	}
	return ""
}

// RandomInBlock — случайный адрес блока, у MASQUE без .1 и .2, а в сети Zero Trust без
// всех до zeroTrustMasqueFrom; "" — block не из списка.
func (l ServerLists) RandomInBlock(block string, rng *rand.Rand) string {
	if !l.Masque && block == zeroTrustWG+blockSuffix {
		return randomHost([]string{zeroTrustWG}, rng)
	}
	if !l.Masque {
		for _, b := range wireguardBlocks {
			if b.String() != block {
				continue
			}
			if b.IP.To4() == nil {
				return randomHost([]string{strings.TrimSuffix(b.IP.String(), "::") + "::"}, rng)
			}
			var inside []string
			for _, p := range endpointPrefixes {
				if b.Contains(net.ParseIP(p + "1")) {
					inside = append(inside, p)
				}
			}
			return randomHost(inside, rng)
		}
		return ""
	}
	prefix := strings.TrimSuffix(block, blockSuffix)
	first := 3
	switch {
	case prefix == block:
		return ""
	case prefix == zeroTrustMasque:
		first = zeroTrustMasqueFrom
	case !contains(masqueH2Prefixes, prefix):
		return ""
	}
	pick := rand.Intn
	if rng != nil {
		pick = rng.Intn
	}
	return prefix + strconv.Itoa(first+pick(255-first))
}

// Misfit — адрес MASQUE, на котором нет выбранной версии HTTP: only — версия, которая
// там есть, use — адрес взамен, у Zero Trust тоже его и той же версии IP. Пусто — менять незачем.
func (l ServerLists) Misfit(host string) (only, use string) {
	known := MasqueHTTPOf(host)
	if !l.Masque || len(known) == 0 || l.fits(known) {
		return "", ""
	}
	zeroTrust := l.IsZeroTrust(host)
	for _, o := range l.Direct() {
		if o.ZeroTrust == zeroTrust && (!zeroTrust || o.IPv6 == strings.Contains(host, ":")) {
			return known[0], o.Host
		}
	}
	return known[0], ""
}

// Gateways — тот же сервер WARP за каждым шлюзом NAT64.
func (l ServerLists) Gateways() []ServerOption {
	v4 := nat64.server(l.Masque).Server
	var out []ServerOption
	for i := range nat64.Gateways {
		g := nat64.Gateways[i]
		if a := g.Address(v4); a != "" {
			out = append(out, ServerOption{Host: a, Shown: g.Shown(v4), Gateway: &g})
		}
	}
	return out
}

// Ports — основные порты для адреса host; за шлюзом — только проверенные через
// шлюзы.
func (l ServerLists) Ports(host string) []int {
	switch {
	case Nat64Of(host) != nil:
		return nat64.server(l.Masque).Ports
	case l.Masque:
		return masquePorts
	}
	return wireguardPorts
}

// ReliablePorts — порты, которые открываются надёжнее остальных, самый надёжный
// первым; за шлюзом не проверяли.
func (l ServerLists) ReliablePorts(host string) []int {
	if !l.Masque || Nat64Of(host) != nil {
		return nil
	}
	return masqueReliablePorts
}

// PortMark — что сказать о порте в списке.
type PortMark string

const (
	PortMostReliable PortMark = "most_reliable"
	PortReliable     PortMark = "reliable"
	// PortNotEverywhere — по HTTP/3 порт открывается не в каждой сети.
	PortNotEverywhere PortMark = "h3_not_everywhere"
)

// PortMark — пометка порта у адреса host; за шлюзом и у WireGuard их нет.
func (l ServerLists) PortMark(host string, port int) PortMark {
	reliable := l.ReliablePorts(host)
	for i, p := range reliable {
		switch {
		case p == port && i == 0:
			return PortMostReliable
		case p == port:
			return PortReliable
		}
	}
	if len(reliable) > 0 && l.HTTP != "h2" {
		return PortNotEverywhere
	}
	return ""
}

// FallbackPorts — запасные порты WireGuard; у MASQUE и за шлюзом их нет.
func (l ServerLists) FallbackPorts(host string) []int {
	if l.Masque || Nat64Of(host) != nil {
		return nil
	}
	main := map[int]bool{}
	for _, p := range wireguardPorts {
		main[p] = true
	}
	var out []int
	for _, p := range endpointPorts {
		if !main[p] {
			out = append(out, p)
		}
	}
	return out
}

// Random — кубик: у прямого сервера новые адрес и порт, за шлюзом и в сети
// Zero Trust только порт. У MASQUE,
// когда туннель идёт по HTTP/3, порт только из надёжных, и за шлюзом тоже: до него идёт
// тот же HTTP/3 из сети пользователя.
func (l ServerLists) Random(host string, port int, rng *rand.Rand) (string, int) {
	pick := func(n int) int {
		if rng != nil {
			return rng.Intn(n)
		}
		return rand.Intn(n)
	}
	if Nat64Of(host) == nil && !l.IsZeroTrust(host) {
		was := host
		for tries := 0; tries < 20 && host == was; tries++ {
			switch {
			case !l.Masque:
				host, _, _ = splitHostPort(RandomEndpoint(rng))
			case l.Handshake:
				host = l.randomHandshakeHost(pick)
			case l.HTTP == "h2":
				host = randomH2Host(pick)
			default:
				host = masqueH3Hosts[pick(len(masqueH3Hosts))]
			}
		}
	}
	ports := append(append([]int(nil), l.Ports(host)...), l.FallbackPorts(host)...)
	if l.Masque && l.HTTP != "h2" {
		ports = masqueReliablePorts
	}
	var other []int
	for _, p := range ports {
		if p != port {
			other = append(other, p)
		}
	}
	if len(other) == 0 {
		return host, port
	}
	return host, other[pick(len(other))]
}

// handshakeWorks — годится ли адрес MASQUE с такими версиями HTTP вместе с handshake
// detour; единственное место этого условия. Основной туннель идёт по HTTP/3, временный —
// по HTTP/2, и адресу нужны обе версии. Ядру, которое открывает туннель и по UDP
// jump-сервера, хватает HTTP/3: тогда udpOnly.
func (l ServerLists) handshakeWorks(http []string) (works, udpOnly bool) {
	h3, h2 := contains(http, "h3"), contains(http, "h2")
	return h3 && (h2 || l.HandshakeUDP), h3 && !h2 && l.HandshakeUDP
}

// randomHandshakeHost — адрес MASQUE, который годится вместе с handshake detour.
func (l ServerLists) randomHandshakeHost(pick func(int) int) string {
	var hosts []string
	for _, h := range masqueH3Hosts {
		if works, _ := l.handshakeWorks(MasqueHTTPOf(h)); works {
			hosts = append(hosts, h)
		}
	}
	return hosts[pick(len(hosts))]
}

// randomH2Host — адрес из блоков HTTP/2, без .1: там живёт только HTTP/3.
func randomH2Host(pick func(int) int) string {
	return masqueH2Prefixes[pick(len(masqueH2Prefixes))] + strconv.Itoa(2+pick(253))
}

var (
	hostNameRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?$`)
	digitsRe   = regexp.MustCompile(`^[0-9.]+$`)
)

// TrimHost — адрес без пробелов и скобок IPv6: их вставляют вместе с адресом.
func TrimHost(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	return s
}

// ValidHost — имя сервера или IP-адрес без порта и скобок.
func ValidHost(s string) bool {
	return net.ParseIP(s) != nil || !digitsRe.MatchString(s) && hostNameRe.MatchString(s)
}

// ValidPort — от 1 до 65535.
func ValidPort(p int) bool { return p >= 1 && p <= 65535 }

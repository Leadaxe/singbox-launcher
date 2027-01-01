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
	// HTTP — какие версии ответили на адресе MASQUE в наших замерах (h3, h2): не
	// ограничение. Пусто — у WireGuard и там, где ответил один HTTP/3.
	HTTP []string
}

// ServerLists — списки Server и Port одного протокола. HTTP2Only — у узла MASQUE
// выбран HTTP/2: меняет только кубик, в списке адреса те же.
type ServerLists struct {
	Masque    bool
	HTTP2Only bool
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Direct — прямые адреса, рекомендуемый первым.
func (l ServerLists) Direct() []ServerOption {
	hosts := masqueH3Hosts
	if !l.Masque {
		hosts = wireguardHosts
		if local := wireguardHostsByCountry[Country()]; len(local) > 0 {
			hosts = local
		}
	}
	var out []ServerOption
	for _, h := range hosts {
		o := ServerOption{Host: h, Shown: h, Recommended: len(out) == 0}
		if l.Masque {
			o.HTTP = []string{"h3", "h2"}
			if contains(masqueH3OnlyHosts, h) {
				o.HTTP = nil
			}
		}
		out = append(out, o)
	}
	return out
}

// OtherForHTTP2 — адрес MASQUE взамен host, у которого в наших замерах отвечал только
// HTTP/3; "" — менять незачем. Замер одной сети: совет, не запрет.
func (l ServerLists) OtherForHTTP2(host string) string {
	if !l.Masque || !contains(masqueH3OnlyHosts, host) {
		return ""
	}
	for _, o := range (ServerLists{Masque: true, HTTP2Only: true}).Direct() {
		return o.Host
	}
	return ""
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

// Random — кубик: у прямого сервера новые адрес и порт, за шлюзом только порт.
func (l ServerLists) Random(host string, port int, rng *rand.Rand) (string, int) {
	pick := func(n int) int {
		if rng != nil {
			return rng.Intn(n)
		}
		return rand.Intn(n)
	}
	if Nat64Of(host) == nil {
		was := host
		for tries := 0; tries < 20 && host == was; tries++ {
			switch {
			case !l.Masque:
				host, _, _ = splitHostPort(RandomEndpoint(rng))
			case l.HTTP2Only:
				host = randomH2Host(pick)
			default:
				host = masqueH3Hosts[pick(len(masqueH3Hosts))]
			}
		}
	}
	ports := append(append([]int(nil), l.Ports(host)...), l.FallbackPorts(host)...)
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

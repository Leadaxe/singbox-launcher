package aichat

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"

	"singbox-launcher/internal/debuglog"
)

// netInterface — a network interface as the system describes it.
type netInterface struct {
	Name      string
	MTU       int
	Addresses []string          // CIDR
	Gateways  map[string]string // "ipv4" / "ipv6" → the default gateway, "" — on-link
	DNS       []string
	VPN       bool
}

// networkFacts — the networks of the computer for the assistant. Public
// addresses of the person do not leave: only the beginning is left of them.
func networkFacts(ifaces []netInterface, systemDNS []string, vpnOn bool) map[string]any {
	own := map[netip.Prefix]bool{}
	for _, n := range ifaces {
		for _, a := range n.Addresses {
			if s, ok := siteOf(a); ok {
				own[s] = true
			}
		}
	}
	// DNS on the home router would give the prefix of the home away.
	dns := func(list []string) []string {
		out := []string{}
		for _, d := range list {
			if s, ok := siteOf(d); ok && own[s] {
				d = maskAddress(d)
			}
			out = append(out, d)
		}
		return out
	}
	list := []any{}
	ipv4, ipv6 := false, false
	for _, n := range ifaces {
		addresses := []string{}
		for _, a := range n.Addresses {
			addresses = append(addresses, maskAddress(a))
		}
		routes := map[string]any{}
		for family, gw := range n.Gateways {
			if gw == "" {
				gw = "on-link"
			}
			routes[family] = maskAddress(gw)
		}
		item := map[string]any{"name": n.Name, "mtu": n.MTU, "addresses": addresses, "default_routes": routes}
		if n.VPN {
			item["type"] = "vpn"
		}
		if len(n.DNS) > 0 {
			item["dns"] = dns(n.DNS)
		}
		list = append(list, item)
		if !n.VPN {
			ipv4 = ipv4 || reaches(n, "ipv4")
			ipv6 = ipv6 || reaches(n, "ipv6")
		}
	}
	out := map[string]any{"vpn": vpnOn, "ipv4": ipv4, "ipv6": ipv6, "interfaces": list}
	if len(systemDNS) > 0 {
		out["dns"] = dns(systemDNS)
	}
	return out
}

func parseAddress(cidr string) (netip.Addr, bool) {
	host := cidr
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	ip, err := netip.ParseAddr(host)
	return ip.Unmap(), err == nil
}

// siteOf — the first 48 bits of IPv6, the network of one home.
func siteOf(cidr string) (netip.Prefix, bool) {
	ip, ok := parseAddress(cidr)
	if !ok || !ip.Is6() {
		return netip.Prefix{}, false
	}
	p, err := ip.WithZone("").Prefix(48)
	return p, err == nil
}

// reaches — the network has a default route and an address to go out with.
func reaches(n netInterface, family string) bool {
	if _, ok := n.Gateways[family]; !ok {
		return false
	}
	for _, a := range n.Addresses {
		ip, ok := parseAddress(a)
		if !ok || ip.IsLinkLocalUnicast() || ip.IsLoopback() || ip.Is6() != (family == "ipv6") {
			continue
		}
		// fc00::/7 is an address of an inner network, no way out with it.
		if ip.Is4() || !ip.IsPrivate() {
			return true
		}
	}
	return false
}

var innerNets = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
}

// maskAddress — only the beginning of a public address with the prefix length;
// an address of an inner network stays. fe80:: may carry the MAC, hidden too.
func maskAddress(cidr string) string {
	ip, ok := parseAddress(cidr)
	if !ok {
		return cidr
	}
	tail := ""
	if i := strings.IndexByte(cidr, '/'); i >= 0 {
		tail = cidr[i:]
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() {
		return cidr
	}
	if ip.Is6() {
		if ip.IsLinkLocalUnicast() {
			return "fe80::…" + tail
		}
		b := ip.As16()
		return fmt.Sprintf("%x:%x:…%s (public)", uint16(b[0])<<8|uint16(b[1]), uint16(b[2])<<8|uint16(b[3]), tail)
	}
	if ip.IsLinkLocalUnicast() {
		return cidr
	}
	for _, p := range innerNets {
		if p.Contains(ip) {
			return cidr
		}
	}
	b := ip.As4()
	return fmt.Sprintf("%d.%d.…%s (public)", b[0], b[1], tail)
}

// readInterfaces — interfaces that are up and have an address, with their
// default routes.
func readInterfaces() []netInterface {
	list, err := net.Interfaces()
	if err != nil {
		debuglog.WarnLog("aichat: interfaces: %v", err)
		return nil
	}
	extra := readRoutes()
	var out []netInterface
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		n := netInterface{Name: i.Name, MTU: i.MTU, Gateways: extra[i.Index].gateways, DNS: extra[i.Index].dns}
		// A tunnel is a point-to-point link; sing-tun on Windows is not marked so.
		lower := strings.ToLower(i.Name)
		n.VPN = i.Flags&net.FlagPointToPoint != 0 || strings.HasPrefix(lower, "tun") || strings.HasPrefix(lower, "wg") ||
			strings.Contains(lower, "sing-box") || strings.Contains(lower, "singbox")
		for _, a := range addrs {
			n.Addresses = append(n.Addresses, a.String())
		}
		out = append(out, n)
	}
	return out
}

// routeFacts — what the system knows about an interface besides net.Interface.
type routeFacts struct {
	gateways map[string]string
	dns      []string
}

func addGateway(m map[int]routeFacts, index int, family, gateway string) {
	f := m[index]
	if f.gateways == nil {
		f.gateways = map[string]string{}
	}
	if _, ok := f.gateways[family]; !ok {
		f.gateways[family] = gateway
	}
	m[index] = f
}

// resolvConf — servers of /etc/resolv.conf.
func resolvConf() []string {
	data, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "nameserver" {
			out = append(out, f[1])
		}
	}
	return out
}

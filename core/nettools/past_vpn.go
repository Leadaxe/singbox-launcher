package nettools

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime"

	"singbox-launcher/core/services"
)

// PastVPN — which requests of this program leave past the VPN that is on: the
// provider sees the name of the site in them.
type PastVPN struct {
	// All — nothing takes the traffic of programs over: only the core's own
	// requests go through the VPN.
	All bool
	// SystemDNS — the DNS server of the system is asked past the VPN.
	SystemDNS bool
}

// RequestsPastVPN — on: the VPN works; tun: it takes the traffic of all programs.
func RequestsPastVPN(on, tun bool) PastVPN {
	switch {
	case !on:
		return PastVPN{}
	case !tun:
		return PastVPN{All: true, SystemDNS: true}
	}
	return PastVPN{SystemDNS: lanPastTUN(runtime.GOOS) && inLocalNetwork(systemDNSServer())}
}

// ErrAddressesNotAsked — the DNS of the system would be asked past the VPN.
var ErrAddressesNotAsked = errors.New("the addresses were not asked: that would go past the VPN; only the name was looked for")

// AddressesInside — like Addresses, but nothing leaves past the VPN: when the DNS
// of the system is asked past it, the core is asked, and with a core that cannot
// answer nobody.
func AddressesInside(past PastVPN, core services.ProxyTransport) Resolver {
	if !past.SystemDNS {
		return Addresses
	}
	src, ok := core.(services.ConnectionProbeSource)
	if !ok {
		return func(context.Context, string) ([]netip.Addr, error) { return nil, ErrAddressesNotAsked }
	}
	return func(ctx context.Context, name string) ([]netip.Addr, error) {
		ctx, cancel := context.WithTimeout(ctx, dnsAnswerTimeout)
		defer cancel()
		a := CoreDNS(src)(ctx, name, []string{"A", "AAAA"})
		if a.Outcome != OutcomeOK {
			return nil, errors.New(a.Error)
		}
		v4, v6, _ := addressesOf(a)
		var out []netip.Addr
		for _, ip := range append(v4, v6...) {
			if !isFakeIP(ip) {
				out = append(out, ip)
			}
		}
		if len(out) == 0 && len(v4)+len(v6) > 0 {
			return nil, ErrAddressesNotAsked // the core gives its own addresses
		}
		return out, nil
	}
}

// lanPastTUN — the route of the local network is narrower than those of TUN, and
// a DNS server there is asked past it. Linux sends port 53 to TUN by a rule of its
// own, Windows gives the adapters the DNS server of TUN.
func lanPastTUN(system string) bool { return system == "darwin" }

// inLocalNetwork — the address is in the network of a real interface.
func inLocalNetwork(address string) bool {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagPointToPoint|net.FlagLoopback) != 0 {
			continue
		}
		list, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range list {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Contains(ip.Unmap()) {
				return true
			}
		}
	}
	return false
}

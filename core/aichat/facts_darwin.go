package aichat

import (
	"net/netip"
	"syscall"

	"golang.org/x/net/route"

	"singbox-launcher/internal/debuglog"
)

func readSystemDNS() []string { return resolvConf() }

// readRoutes — default routes from the routing table of the kernel.
func readRoutes() map[int]routeFacts {
	out := map[int]routeFacts{}
	rib, err := route.FetchRIB(syscall.AF_UNSPEC, route.RIBTypeRoute, 0)
	if err != nil {
		debuglog.WarnLog("aichat: routes: %v", err)
		return out
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		debuglog.WarnLog("aichat: routes: %v", err)
		return out
	}
	for _, m := range messages {
		r, ok := m.(*route.RouteMessage)
		if !ok || r.Flags&syscall.RTF_UP == 0 || r.Flags&syscall.RTF_HOST != 0 || len(r.Addrs) <= syscall.RTAX_NETMASK {
			continue
		}
		// 0.0.0.0/1 of a tunnel has the same address and a mask of one bit.
		dst, ok := routeAddr(r.Addrs[syscall.RTAX_DST])
		if mask, has := routeAddr(r.Addrs[syscall.RTAX_NETMASK]); !ok || !dst.IsUnspecified() || (has && !mask.IsUnspecified()) {
			continue
		}
		family, gateway := "ipv4", ""
		if dst.Is6() {
			family = "ipv6"
		}
		if gw, ok := routeAddr(r.Addrs[syscall.RTAX_GATEWAY]); ok && r.Flags&syscall.RTF_GATEWAY != 0 {
			gateway = gw.String()
		}
		addGateway(out, r.Index, family, gateway)
	}
	return out
}

func routeAddr(a route.Addr) (netip.Addr, bool) {
	switch x := a.(type) {
	case *route.Inet4Addr:
		return netip.AddrFrom4(x.IP), true
	case *route.Inet6Addr:
		return netip.AddrFrom16(x.IP), true
	}
	return netip.Addr{}, false
}

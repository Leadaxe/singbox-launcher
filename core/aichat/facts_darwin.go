package aichat

import (
	"encoding/binary"
	"net/netip"
	"syscall"

	"singbox-launcher/internal/debuglog"
)

func readSystemDNS() []string { return resolvConf() }

// readRoutes — default routes from the routing table of the kernel. The dump is
// parsed here: syscall.ParseRoutingMessage reads it through misaligned
// pointers.
func readRoutes() map[int]routeFacts {
	out := map[int]routeFacts{}
	rib, err := syscall.RouteRIB(syscall.NET_RT_DUMP, 0)
	if err != nil {
		debuglog.WarnLog("aichat: routes: %v", err)
		return out
	}
	order := binary.LittleEndian // every Mac this build runs on
	for len(rib) >= syscall.SizeofRtMsghdr {
		size := int(order.Uint16(rib))
		if size < syscall.SizeofRtMsghdr || size > len(rib) {
			debuglog.WarnLog("aichat: routes: a broken message")
			return out
		}
		// struct rt_msghdr: index at 4, flags at 8, the set of addresses at 12.
		index, flags, present := order.Uint16(rib[4:]), order.Uint32(rib[8:]), order.Uint32(rib[12:])
		addrs := routeAddrs(rib[syscall.SizeofRtMsghdr:size], present)
		rib = rib[size:]
		dst := addrs[syscall.RTAX_DST]
		if flags&syscall.RTF_UP == 0 || flags&syscall.RTF_HOST != 0 || !dst.IsValid() || !dst.IsUnspecified() {
			continue
		}
		family, gateway := "ipv4", ""
		if dst.Is6() {
			family = "ipv6"
		}
		if gw := addrs[syscall.RTAX_GATEWAY]; gw.IsValid() && flags&syscall.RTF_GATEWAY != 0 {
			gateway = gw.String()
		}
		addGateway(out, int(index), family, gateway)
	}
	return out
}

// routeAddrs — destination and gateway of a message. A destination under a mask
// of its own, 0.0.0.0/1 of a tunnel, is not a default route: it is left out.
func routeAddrs(b []byte, present uint32) (out [syscall.RTAX_MAX]netip.Addr) {
	for i := 0; i < syscall.RTAX_MAX && len(b) > 0; i++ {
		if present&(1<<uint(i)) == 0 {
			continue
		}
		size := int(b[0])
		if size > len(b) {
			return out
		}
		sa := b[:size]
		if i == syscall.RTAX_NETMASK {
			// A mask is cut after its last byte that is not zero.
			for k := 4; k < len(sa); k++ {
				if sa[k] != 0 {
					out[syscall.RTAX_DST] = netip.Addr{}
				}
			}
		} else if len(sa) >= 8 && sa[1] == syscall.AF_INET {
			out[i] = netip.AddrFrom4([4]byte{sa[4], sa[5], sa[6], sa[7]})
		} else if len(sa) >= 24 && sa[1] == syscall.AF_INET6 {
			var a [16]byte
			copy(a[:], sa[8:24])
			out[i] = netip.AddrFrom16(a)
		}
		step := (size + 3) &^ 3
		if size == 0 {
			step = 4
		}
		if step > len(b) {
			return out
		}
		b = b[step:]
	}
	return out
}

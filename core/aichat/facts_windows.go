package aichat

import (
	"errors"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"

	"singbox-launcher/internal/debuglog"
)

// readSystemDNS — on Windows the servers belong to interfaces, see readRoutes.
func readSystemDNS() []string { return nil }

// gaaFlagIncludeGateways — GAA_FLAG_INCLUDE_GATEWAYS, not named in x/sys.
const gaaFlagIncludeGateways = 0x0080

// readRoutes — default gateways and DNS servers of the adapters.
func readRoutes() map[int]routeFacts {
	out := map[int]routeFacts{}
	size := uint32(16 << 10)
	var buf []byte
	for {
		buf = make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, gaaFlagIncludeGateways, 0, first, &size)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || size <= uint32(len(buf)) {
			debuglog.WarnLog("aichat: adapters: %v", err)
			return out
		}
	}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		index := int(a.IfIndex)
		if index == 0 {
			index = int(a.Ipv6IfIndex)
		}
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			if ip, ok := netip.AddrFromSlice(g.Address.IP()); ok {
				ip = ip.Unmap()
				family := "ipv4"
				if ip.Is6() {
					family = "ipv6"
				}
				addGateway(out, index, family, ip.String())
			}
		}
		f := out[index]
		for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
			if ip, ok := netip.AddrFromSlice(d.Address.IP()); ok {
				f.dns = append(f.dns, ip.Unmap().String())
			}
		}
		out[index] = f
	}
	return out
}

package nettools

import (
	"errors"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"

	"singbox-launcher/internal/debuglog"
)

// siteLocalDNS — addresses Windows lists for an adapter without DNS servers.
var siteLocalDNS = netip.MustParsePrefix("fec0:0:0:ffff::/64")

// systemDNSServer — the server of the working adapter with the lowest metric, the
// one Windows asks first; "" — not known.
func systemDNSServer() string {
	size := uint32(16 << 10)
	var buf []byte
	for {
		buf = make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, 0, 0, first, &size)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || size <= uint32(len(buf)) {
			debuglog.WarnLog("nettools: adapters: %v", err)
			return ""
		}
	}
	best, metric := "", ^uint32(0)
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.Ipv4Metric >= metric {
			continue
		}
		for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
			ip, ok := netip.AddrFromSlice(d.Address.IP())
			if ok = ok && !siteLocalDNS.Contains(ip) && !ip.IsLinkLocalUnicast(); ok {
				best, metric = ip.Unmap().String(), a.Ipv4Metric
				break
			}
		}
	}
	return best
}

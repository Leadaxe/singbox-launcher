package aichat

import (
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"strings"
)

func readSystemDNS() []string { return resolvConf() }

// readRoutes — default routes from /proc/net.
func readRoutes() map[int]routeFacts {
	out := map[int]routeFacts{}
	add := func(name, family, gateway string) {
		if i, err := net.InterfaceByName(name); err == nil {
			addGateway(out, i.Index, family, gateway)
		}
	}
	const zero6 = "00000000000000000000000000000000"
	for _, f := range procFields("/proc/net/route") {
		// Iface Destination Gateway Flags RefCnt Use Metric Mask
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		gateway := ""
		if b, err := hex.DecodeString(f[2]); err == nil && len(b) == 4 && f[2] != "00000000" {
			gateway = netip.AddrFrom4([4]byte{b[3], b[2], b[1], b[0]}).String() // little-endian
		}
		add(f[0], "ipv4", gateway)
	}
	for _, f := range procFields("/proc/net/ipv6_route") {
		// dest plen source plen nexthop metric refcnt use flags iface
		if len(f) < 10 || f[0] != zero6 || f[1] != "00" || f[9] == "lo" {
			continue
		}
		gateway := ""
		if b, err := hex.DecodeString(f[4]); err == nil && len(b) == 16 && f[4] != zero6 {
			var a [16]byte
			copy(a[:], b)
			gateway = netip.AddrFrom16(a).String()
		}
		add(f[9], "ipv6", gateway)
	}
	return out
}

func procFields(path string) [][]string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil // no IPv6 in the kernel, for one
	}
	var out [][]string
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			out = append(out, f)
		}
	}
	return out
}

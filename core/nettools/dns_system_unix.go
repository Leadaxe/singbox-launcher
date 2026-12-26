//go:build !windows

package nettools

import (
	"os"
	"strings"
)

// systemDNSServer — the first server of /etc/resolv.conf; "" — not known.
func systemDNSServer() string {
	data, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "nameserver" {
			if i := strings.IndexByte(f[1], '%'); i > 0 { // the zone of a local IPv6 address
				return ""
			}
			return f[1]
		}
	}
	return ""
}

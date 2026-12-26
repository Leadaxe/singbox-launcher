package nettools

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"

	"golang.org/x/net/idna"
)

// Kinds of a target.
const (
	KindDomain = "domain"
	KindIP     = "ip"
)

// ErrTarget — what was given is neither a domain nor an IP.
var ErrTarget = errors.New("a domain or an IP address is needed, for example example.com")

// Target — a domain in its ASCII form or an address.
type Target struct {
	Name string
	IP   netip.Addr
}

// Kind — domain or ip.
func (t Target) Kind() string {
	if t.IP.IsValid() {
		return KindIP
	}
	return KindDomain
}

func (t Target) String() string {
	if t.IP.IsValid() {
		return t.IP.String()
	}
	return t.Name
}

// ParseTarget takes a domain, an IP, host:port or the address of a site.
func ParseTarget(text string) (Target, error) {
	host := strings.TrimSpace(text)
	if strings.Contains(host, "://") {
		u, err := url.Parse(host)
		if err != nil {
			return Target{}, ErrTarget
		}
		host = u.Hostname()
	} else if ip, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return Target{IP: ip.Unmap().WithZone("")}, nil
	} else {
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
	}
	if ip, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return Target{IP: ip.Unmap().WithZone("")}, nil
	}
	name, err := idna.Punycode.ToASCII(strings.ToLower(strings.TrimSuffix(host, ".")))
	if err != nil || name == "" || len(name) > 253 || strings.ContainsAny(name, " \t\r\n:@\\\"'<>,;") {
		return Target{}, ErrTarget
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 {
			return Target{}, ErrTarget
		}
	}
	return Target{Name: name}, nil
}

var (
	fakeIP4 = netip.MustParsePrefix("198.18.0.0/15")
	fakeIP6 = netip.MustParsePrefix("fc00::/18")
	cgnat   = netip.MustParsePrefix("100.64.0.0/10")
)

// isFakeIP — an address the core gives out instead of the real one.
func isFakeIP(ip netip.Addr) bool { return fakeIP4.Contains(ip) || fakeIP6.Contains(ip) }

// isStub — an address nothing can be behind of: the way to close a name in DNS.
func isStub(ip netip.Addr) bool { return ip.IsUnspecified() || ip.IsLoopback() }

func isPrivate(ip netip.Addr) bool {
	return ip.IsPrivate() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip)
}

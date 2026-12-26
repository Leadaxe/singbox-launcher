package nettools

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"singbox-launcher/core/services"
)

// CoreDoH — a DNS over HTTPS server asked by the core of another machine: from
// there the answer may be different.
type CoreDoH struct {
	src    services.ConnectionProbeSource
	link   string
	places chan struct{}
}

// ErrMachineDNS — see NewCoreDoH.
var ErrMachineDNS = errors.New("a machine asks only servers of the form https://…")

// NewCoreDoH — server is of ParseDNSServer.
func NewCoreDoH(src services.ConnectionProbeSource, server *DNSServer) (*CoreDoH, error) {
	if server.network != "https" {
		return nil, ErrMachineDNS
	}
	// Two at once: the core runs four checks, one more of them is its own answer.
	return &CoreDoH{src: src, link: server.address, places: make(chan struct{}, 2)}, nil
}

// Exchange implements DNSExchanger (RFC 8484, GET).
func (c *CoreDoH) Exchange(ctx context.Context, name string, t dnsmessage.Type) ([]DNSRecord, error) {
	query, err := dnsQuery(name, t, 0)
	if err != nil {
		return nil, err
	}
	link := c.link + "?"
	if strings.Contains(c.link, "?") {
		link = c.link + "&"
	}
	link += "dns=" + base64.RawURLEncoding.EncodeToString(query)
	select {
	case c.places <- struct{}{}:
		defer func() { <-c.places }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	for {
		stages, res, err := runProbe(ctx, c.src, services.ConnectionProbe{
			URL: link, Headers: []services.HTTPHeader{{Name: "Accept", Value: "application/dns-message"}},
		})
		switch {
		case err != nil:
			return nil, ctxErr(ctx, err)
		case res.Error == coreBusy:
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
			continue
		case res.Error != "":
			return nil, errors.New(res.Error)
		case res.Status == 0:
			if cause := stages.byID[res.RootCause].Error; cause != "" {
				return nil, errors.New(cause)
			}
			return nil, errors.New("the DNS server did not answer")
		case res.Status != http.StatusOK:
			return nil, fmt.Errorf("the DNS server answered HTTP %d", res.Status)
		}
		return parseDNSAnswer(res.Body, 0)
	}
}

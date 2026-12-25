package nettools

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLive — the real servers of the network, by hand and in a temporary
// workflow: NET_TOOLS_LIVE=1.
func TestLive(t *testing.T) {
	if os.Getenv("NET_TOOLS_LIVE") == "" {
		t.Skip("set NET_TOOLS_LIVE=1 to ask the real servers")
	}
	show := func(t *testing.T, v any) {
		b, _ := json.MarshalIndent(v, "", " ")
		t.Logf("%s", b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	t.Run("ntp", func(t *testing.T) {
		got := ClockCheck{}.Run(ctx)
		show(t, got)
		if got.Outcome != OutcomeOK {
			t.Error("no exact time")
		}
	})
	// Every site by itself, with the certificates of this system.
	for _, site := range ClockSites {
		t.Run(site, func(t *testing.T) {
			got := ClockCheck{ntp: []string{}, sites: []string{site}, now: func() time.Time { return time.Now().Add(-20 * 365 * 24 * time.Hour) }}.Run(ctx)
			show(t, got)
			if got.Outcome != OutcomeOK || *got.WithinLimit {
				t.Error("no time from the site with a wrong device clock")
			}
		})
	}
	for _, server := range []string{DefaultDNSServer, "tls://dns.google", "8.8.8.8", "[2001:4860:4860::8888]:53"} {
		t.Run("dns "+server, func(t *testing.T) {
			srv, err := ParseDNSServer(server)
			if err != nil {
				t.Fatal(err)
			}
			defer srv.Close()
			target, _ := ParseTarget("cloudflare.com")
			got := DNSCheck{Target: target, Server: srv, ServerText: srv.Text, CoreOutcome: OutcomeVPNOff, CoreError: "off"}.Run(ctx)
			show(t, got)
			if got.Answers[2].Outcome != OutcomeOK && server[0] != '[' { // the runners have no IPv6
				t.Error("no answer")
			}
			if got.Verdict == VerdictSuspicious {
				t.Error("nobody replaces anything here")
			}
		})
	}
	t.Run("dns of an address", func(t *testing.T) {
		srv, _ := ParseDNSServer(DefaultDNSServer)
		target, _ := ParseTarget("8.8.8.8")
		got := DNSCheck{Target: target, Server: srv, ServerText: srv.Text, CoreOutcome: OutcomeVPNOff}.Run(ctx)
		show(t, got)
		if len(got.Answers[2].Records) == 0 || got.Answers[2].Records[0].Value != "dns.google" {
			t.Error("no name of the address")
		}
	})
	for _, text := range []string{"www.wikipedia.org", "yandex.ru", "bbc.co.uk", "heise.de", "github.io", "this-name-is-surely-free-7421.com", "this-name-is-surely-free-7421.ru", "8.8.8.8", "77.88.8.8", "2606:4700::1111"} {
		t.Run("whois "+text, func(t *testing.T) {
			target, _ := ParseTarget(text)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			got := Whois{}.Run(ctx, target)
			show(t, got)
			if got.Outcome != OutcomeOK {
				t.Error("no answer")
			}
		})
	}
	t.Run("direct", func(t *testing.T) {
		show(t, OpenDirect(ctx, "https://www.wikipedia.org"))
		show(t, OpenDirect(ctx, "https://wrong.host.badssl.com"))
		show(t, OpenDirect(ctx, "https://no-such-name.invalid"))
	})
}

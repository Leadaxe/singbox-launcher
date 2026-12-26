package nettools

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

// TestMatchRuleSet — a set answers about an address the way the core does, and
// says "with a condition" where the core alone would say no.
func TestMatchRuleSet(t *testing.T) {
	ip := func(s string) []netip.Addr { return []netip.Addr{netip.MustParseAddr(s)} }
	const cond = " conditional"
	cases := []struct {
		about, rules, name string
		ips                []netip.Addr
		want               string // "", domain, ip and " conditional"
	}{
		{"exact name", `{"domain":["example.com"]}`, "example.com", nil, "domain"},
		{"exact name is not its subdomain", `{"domain":"example.com"}`, "www.example.com", nil, ""},
		{"suffix, itself", `{"domain_suffix":"example.com"}`, "example.com", nil, "domain"},
		{"suffix, under it", `{"domain_suffix":["example.com"]}`, "a.b.example.com", nil, "domain"},
		{"suffix is not a tail of a word", `{"domain_suffix":"example.com"}`, "notexample.com", nil, ""},
		{"suffix with a dot, itself", `{"domain_suffix":".example.com"}`, "example.com", nil, ""},
		{"suffix with a dot, under it", `{"domain_suffix":".example.com"}`, "a.example.com", nil, "domain"},
		{"keyword", `{"domain_keyword":"ampl"}`, "example.com", nil, "domain"},
		{"regex", `{"domain_regex":"^ex.*\\.com$"}`, "example.com", nil, "domain"},
		{"networks know no names", `{"ip_cidr":["192.0.2.0/24"]}`, "example.com", nil, ""},
		{"by the address of the name", `{"ip_cidr":["192.0.2.0/24"]}`, "example.com", ip("192.0.2.7"), "ip"},
		{"an address by itself", `{"ip_cidr":["2001:db8::/32"]}`, "", ip("2001:db8::1"), "ip"},
		{"the name wins over the address", `{"domain":"example.com","ip_cidr":"192.0.2.0/24"}`, "example.com", ip("192.0.2.7"), "domain"},
		{"a port besides", `{"domain":"example.com","port":443}`, "example.com", nil, "domain" + cond},
		{"a port besides and a foreign name", `{"domain":"example.net","port":443}`, "example.com", nil, ""},
		{"only an app: nothing of the address", `{"process_name":"curl"}`, "example.com", ip("192.0.2.7"), ""},
		{"only apps, or", `{"type":"logical","mode":"or","rules":[{"process_name":"curl"},{"process_path":"/bin/curl"}]}`, "example.com", ip("192.0.2.7"), ""},
		{"only apps, and inside or, inverted", `{"type":"logical","mode":"or","rules":[{"type":"logical","mode":"and","rules":[{"process_name":"curl"},{"network":"udp"}]},{"package_name":"a","invert":true}]}`, "example.com", ip("192.0.2.7"), ""},
		{"an app besides the address, and", `{"type":"logical","mode":"and","rules":[{"ip_cidr":"192.0.2.0/24"},{"process_name":"curl"}]}`, "example.com", ip("192.0.2.7"), "ip" + cond},
		{"a sure rule wins over a condition", `{"domain":"example.com","port":443},{"domain_suffix":"com"}`, "example.com", nil, "domain"},
		{"a sure address wins over a condition by the name", `{"domain":"example.com","port":443},{"ip_cidr":"192.0.2.0/24"}`, "example.com", ip("192.0.2.7"), "ip"},
		{"everything but", `{"domain_suffix":"ru","invert":true}`, "example.com", nil, "domain"},
		{"and", `{"type":"logical","mode":"and","rules":[{"domain_suffix":"com"},{"network":"udp"}]}`, "example.com", nil, "domain" + cond},
		{"and, one says no", `{"type":"logical","mode":"and","rules":[{"domain_suffix":"net"},{"network":"udp"}]}`, "example.com", nil, ""},
		{"or", `{"type":"logical","mode":"or","rules":[{"domain_suffix":"com"},{"network":"udp"}]}`, "example.com", nil, "domain"},
	}
	for _, c := range cases {
		got, err := MatchRuleSetJSON(strings.NewReader(`{"version":3,"rules":[`+c.rules+`]}`), c.name, c.ips)
		text := got.By
		if got.Conditional {
			text += cond
		}
		if err != nil || text != c.want {
			t.Errorf("%s: got %q, %v, want %q", c.about, text, err, c.want)
		}
	}
	for _, broken := range []string{"", "{}", `{"rules":[{"domain":[1]}]}`, `{"rules":[{"domain":"a"}`} {
		if _, err := MatchRuleSetJSON(strings.NewReader(broken), "example.com", nil); err == nil {
			t.Errorf("%q must be an error, not a no", broken)
		}
	}
}

// TestFindRuleSets — a set without a copy and an unreadable one are named, not
// taken for a no; without DNS the name is still looked for.
func TestFindRuleSets(t *testing.T) {
	set := func(name, rules string) RuleSetSource {
		return RuleSetSource{Name: name, Match: func(_ context.Context, host string, ips []netip.Addr) (RuleSetHit, error) {
			return MatchRuleSetJSON(strings.NewReader(`{"rules":[`+rules+`]}`), host, ips)
		}}
	}
	sets := []RuleSetSource{
		set("names", `{"domain_suffix":"example.com"}`), set("nets", `{"ip_cidr":"192.0.2.0/24"}`),
		set("others", `{"domain":"example.org"}`), {Name: "absent", Missing: true}, set("broken", `{"domain":[1]}`),
	}
	dnsErr, resolved := error(nil), 0
	resolve := func(context.Context, string) ([]netip.Addr, error) {
		resolved++
		return []netip.Addr{netip.MustParseAddr("192.0.2.7")}, dnsErr
	}
	names := func(a RuleSetAnswer) string {
		var out []string
		for _, m := range a.Matches {
			out = append(out, m.RuleSet+":"+m.MatchedBy)
		}
		for _, m := range a.NotChecked {
			out = append(out, m.RuleSet+":"+m.Reason)
		}
		return strings.Join(out, " ")
	}
	target, err := ParseTarget("https://www.Example.com:8443/path?q=1")
	if err != nil || target.Name != "www.example.com" {
		t.Fatalf("target %+v, %v", target, err)
	}
	got := FindRuleSets(context.Background(), target, sets, resolve)
	if want := "names:domain nets:ip absent:not_downloaded broken:unreadable"; names(got) != want || got.Checked != 3 || resolved != 1 {
		t.Errorf("got %q, checked %d, %d DNS queries, want %q", names(got), got.Checked, resolved, want)
	}
	// Without networks where the name is not found the addresses are not asked.
	if got = FindRuleSets(context.Background(), target, append([]RuleSetSource{set("both", `{"domain_suffix":"example.com","ip_cidr":"192.0.2.0/24"}`)}, sets[0], sets[2]), resolve); names(got) != "both:domain names:domain" || resolved != 1 {
		t.Errorf("no networks: %q, %d DNS queries", names(got), resolved)
	}
	target.Name = "www.example.net"
	got = FindRuleSets(context.Background(), target, sets, resolve)
	if want := "nets:ip absent:not_downloaded broken:unreadable"; names(got) != want || got.Checked != 3 || resolved != 2 {
		t.Errorf("by the address: %q, checked %d, %d DNS queries, want %q", names(got), got.Checked, resolved, want)
	}
	dnsErr = errors.New("no answer")
	got = FindRuleSets(context.Background(), target, sets, resolve)
	if want := "absent:not_downloaded broken:unreadable"; names(got) != want || got.DNSError == "" || got.Checked != 3 {
		t.Errorf("without DNS: %q, %q", names(got), got.DNSError)
	}
	for _, bad := range []string{"", "a b", "..", "http://"} {
		if _, err := ParseTarget(bad); err == nil {
			t.Errorf("%q is not a target", bad)
		}
	}
}

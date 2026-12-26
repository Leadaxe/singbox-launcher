package nettools

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// DefaultDNSServer — asked for comparison when nothing is chosen. DNS over HTTPS:
// a working VPN takes over plain requests to port 53, and the core would answer
// instead of the server.
const DefaultDNSServer = "https://1.1.1.1/dns-query"

// Who gave an answer.
const (
	SourceSystem = "system" // the DNS of the system
	SourceCore   = "core"   // what a program gets through the VPN
	SourceServer = "server" // the chosen server
)

// Verdicts over the addresses of the answers.
const (
	VerdictSame       = "same"
	VerdictDifferent  = "different"
	VerdictSuspicious = "suspicious"
	VerdictIncomplete = "incomplete" // nothing to compare
)

// Signs of a replaced answer; SignFakeIP is not one.
const (
	SignPrivate     = "private_address"
	SignStub        = "stub_address"
	SignCertificate = "wrong_certificate"
	SignFakeIP      = "fakeip"
)

const (
	dnsAnswerTimeout = 6 * time.Second
	certTimeout      = 4 * time.Second
)

// DNSFailure — a type that was not answered.
type DNSFailure struct {
	Type  string `json:"type"`
	Error string `json:"error"`
}

// DNSAnswer — everything one source said.
type DNSAnswer struct {
	Source string `json:"source"`
	// Server — nil: not known.
	Server    *string `json:"server"`
	Outcome   string  `json:"outcome"`
	ElapsedMs *int64  `json:"elapsed_ms"`
	// Intercepted — the VPN takes over such requests: the core could answer
	// instead of the server.
	Intercepted bool         `json:"intercepted"`
	Records     []DNSRecord  `json:"records"`
	Empty       []string     `json:"empty"`
	Failed      []DNSFailure `json:"failed"`
	Error       string       `json:"error"`
}

// DNSSign — what is odd about an address.
type DNSSign struct {
	Code    string `json:"code"`
	Source  string `json:"source"`
	Address string `json:"address"`
}

// DNSReport — the answers side by side.
type DNSReport struct {
	Outcome string      `json:"outcome"`
	Name    string      `json:"name"`
	Verdict string      `json:"verdict"`
	Signs   []DNSSign   `json:"signs"`
	Answers []DNSAnswer `json:"answers"`
	Error   string      `json:"error"`
}

// DNSExchanger asks one server for one type.
type DNSExchanger interface {
	Exchange(ctx context.Context, name string, t dnsmessage.Type) ([]DNSRecord, error)
}

// NoDNS — a server that cannot be asked, with the reason.
type NoDNS string

// Exchange implements DNSExchanger.
func (e NoDNS) Exchange(context.Context, string, dnsmessage.Type) ([]DNSRecord, error) {
	return nil, errors.New(string(e))
}

// DNSCheck — whom to ask about a name.
type DNSCheck struct {
	Target Target
	// Types — nil: DefaultDNSTypes, for an address PTR.
	Types []string
	// Server — the chosen server; ServerText — its address as shown.
	Server      DNSExchanger
	ServerText  string
	ServerPlain bool
	// Core — the answer of the core, for the types it is able to; nil — there is
	// none, CoreOutcome and CoreError say why.
	Core        func(ctx context.Context, name string, types []string) DNSAnswer
	CoreOutcome string
	CoreError   string
	// NoSystem — another machine is checked: its system cannot be asked.
	NoSystem string
	// VPNTakesDNS — the VPN works and takes over port 53 of this computer.
	VPNTakesDNS bool
	// SystemPast — the VPN works, but the server of the system is asked past it.
	SystemPast bool
	// SkipSystem — do not ask the system; SkipCert — open no connection to the
	// site: both would show its name to the provider.
	SkipSystem, SkipCert bool

	system func(ctx context.Context, name string, types []string) DNSAnswer
	cert   func(ctx context.Context, name string, ip netip.Addr) certState
}

// ErrDNSType — an unknown type of a record.
var ErrDNSType = errors.New("types: A, AAAA, CNAME, MX, TXT, NS, SOA, HTTPS, CAA, PTR")

// CheckDNSTypes — the types in capitals, all of them known.
func CheckDNSTypes(types []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, t := range types {
		t = strings.ToUpper(strings.TrimSpace(t))
		if _, ok := dnsTypes[t]; !ok {
			return nil, ErrDNSType
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// Run asks all the sources at once.
func (c DNSCheck) Run(ctx context.Context) DNSReport {
	if c.system == nil {
		c.system = askSystem
	}
	if c.cert == nil {
		c.cert = certificateAt
	}
	name, types := c.Target.Name, c.Types
	if c.Target.Kind() == KindIP {
		name, types = reverseName(c.Target.IP), []string{"PTR"}
	} else if len(types) == 0 {
		types = DefaultDNSTypes
	}

	var system, core, server DNSAnswer
	var wait sync.WaitGroup
	run := func(ask func(context.Context) DNSAnswer, to *DNSAnswer) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			ctx, cancel := context.WithTimeout(ctx, dnsAnswerTimeout)
			defer cancel()
			*to = ask(ctx)
		}()
	}
	switch {
	case c.NoSystem != "":
		system = absentAnswer(OutcomeUnsupported, c.NoSystem)
	case c.SkipSystem:
		system = absentAnswer(OutcomeNotAsked, "")
	default:
		run(func(ctx context.Context) DNSAnswer {
			a := c.system(ctx, name, types)
			a.Intercepted = c.VPNTakesDNS && !c.SystemPast
			return a
		}, &system)
	}
	switch {
	case c.Core == nil:
		core = absentAnswer(c.CoreOutcome, c.CoreError)
	case c.Target.Kind() == KindIP:
		core = absentAnswer(OutcomeUnsupported, "the core answers only for names")
	default:
		run(func(ctx context.Context) DNSAnswer { return c.Core(ctx, name, types) }, &core)
	}
	run(func(ctx context.Context) DNSAnswer {
		a := askAll(ctx, c.Server, name, types)
		a.Server, a.Intercepted = &c.ServerText, c.VPNTakesDNS && c.ServerPlain
		return a
	}, &server)
	wait.Wait()

	system.Source, core.Source, server.Source = SourceSystem, SourceCore, SourceServer
	out := DNSReport{Outcome: OutcomeFailed, Name: c.Target.String(), Signs: []DNSSign{}, Answers: []DNSAnswer{system, core, server}}
	for _, a := range out.Answers {
		if a.Outcome == OutcomeOK {
			out.Outcome = OutcomeOK
		}
	}
	if out.Outcome != OutcomeOK {
		out.Error = server.Error
		for _, a := range out.Answers {
			if a.Outcome == OutcomeTimeout {
				out.Outcome = OutcomeTimeout
			}
		}
	}
	c.judge(ctx, &out)
	return out
}

func absentAnswer(outcome, reason string) DNSAnswer {
	return DNSAnswer{Outcome: outcome, Error: reason, Records: []DNSRecord{}, Empty: []string{}, Failed: []DNSFailure{}}
}

// askAll asks one server for every type at once.
func askAll(ctx context.Context, server DNSExchanger, name string, types []string) DNSAnswer {
	began := time.Now()
	records := make([][]DNSRecord, len(types))
	errs := make([]error, len(types))
	var wait sync.WaitGroup
	for i, t := range types {
		wait.Add(1)
		go func(i int, t dnsmessage.Type) {
			defer wait.Done()
			records[i], errs[i] = server.Exchange(ctx, name, t)
		}(i, dnsTypes[t])
	}
	wait.Wait()
	ms := time.Since(began).Milliseconds()
	return sumAnswer(ctx, types, records, errs, &ms)
}

// sumAnswer puts the answers for the types together. The alias records come with
// every type: they are shown once.
func sumAnswer(ctx context.Context, types []string, records [][]DNSRecord, errs []error, ms *int64) DNSAnswer {
	out := absentAnswer(OutcomeOK, "")
	out.ElapsedMs = ms
	seen := map[[3]string]bool{}
	answered := false
	var first error
	for i, t := range types {
		if err := errs[i]; err != nil {
			out.Failed = append(out.Failed, DNSFailure{t, err.Error()})
			if first == nil {
				first = err
			}
			continue
		}
		answered = true
		own := false
		for _, r := range records[i] {
			own = own || r.Type == t
			if key := [3]string{r.Type, r.Name, r.Value}; !seen[key] {
				seen[key] = true
				out.Records = append(out.Records, r)
			}
		}
		if !own {
			out.Empty = append(out.Empty, t)
		}
	}
	if !answered && first != nil {
		out.Outcome, out.Error = outcomeOf(ctx, first), first.Error()
	}
	return out
}

// askSystem asks the DNS server of the system; the addresses also by the system
// itself: it knows the hosts file and the domains with servers of their own.
func askSystem(ctx context.Context, name string, types []string) DNSAnswer {
	var out DNSAnswer
	address := systemDNSServer()
	server, err := ParseDNSServer(address)
	if err == nil {
		out = askAll(ctx, server, name, types)
		if out.Outcome == OutcomeOK || isRcode(out.Error) {
			out.Server = &address
		}
	}
	wantA, wantAAAA := false, false
	for _, t := range types {
		wantA, wantAAAA = wantA || t == "A", wantAAAA || t == "AAAA"
	}
	if !wantA && !wantAAAA {
		if err != nil {
			return absentAnswer(OutcomeUnsupported, "the DNS server of the system is not known")
		}
		return out
	}
	if err != nil {
		out = absentAnswer(OutcomeUnsupported, "the DNS server of the system is not known")
		for _, t := range types {
			out.Failed = append(out.Failed, DNSFailure{t, out.Error})
		}
	}
	known := map[string]bool{}
	for _, r := range out.Records {
		known[r.Value] = true
	}
	began := time.Now()
	ips, lookupErr := net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	if lookupErr != nil {
		if err != nil {
			out.Outcome, out.Error = outcomeOf(ctx, lookupErr), lookupErr.Error()
		}
		return out
	}
	if out.ElapsedMs == nil {
		ms := time.Since(began).Milliseconds()
		out.ElapsedMs = &ms
	}
	answered := map[string]bool{}
	for _, ip := range ips {
		ip = ip.Unmap()
		t := "AAAA"
		if ip.Is4() {
			t = "A"
		}
		answered[t] = true
		if (t == "A" && wantA || t == "AAAA" && wantAAAA) && !known[ip.String()] {
			out.Records = append(out.Records, DNSRecord{Type: t, Name: name, Value: ip.String()})
		}
	}
	// What the system itself has answered is neither empty nor failed.
	empty, failed := []string{}, []DNSFailure{}
	for _, t := range out.Empty {
		if !answered[t] {
			empty = append(empty, t)
		}
	}
	for _, f := range out.Failed {
		if !answered[f.Type] {
			failed = append(failed, f)
		}
	}
	out.Outcome, out.Error, out.Empty, out.Failed = OutcomeOK, "", empty, failed
	return out
}

func isRcode(text string) bool {
	for _, e := range rcodeNames {
		if text == string(e) {
			return true
		}
	}
	return strings.HasPrefix(text, "RCODE ")
}

// addressesOf — A and AAAA of an answer, and whether the source said anything
// certain about them.
func addressesOf(a DNSAnswer) (v4, v6 []netip.Addr, certain bool) {
	for _, r := range a.Records {
		if r.Type != "A" && r.Type != "AAAA" {
			continue
		}
		ip, err := netip.ParseAddr(r.Value)
		if err != nil {
			continue
		}
		if ip.Is4() {
			v4 = append(v4, ip)
		} else {
			v6 = append(v6, ip)
		}
	}
	certain = len(v4)+len(v6) > 0
	for _, t := range a.Empty {
		certain = certain || t == "A"
	}
	for _, f := range a.Failed {
		certain = certain || f.Type == "A" && f.Error == string(rcodeNXDomain)
	}
	return v4, v6, certain
}

func sameAddresses(a, b []netip.Addr) bool {
	text := func(list []netip.Addr) string {
		out := make([]string, 0, len(list))
		for _, ip := range list {
			out = append(out, ip.String())
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	return text(a) == text(b)
}

// judge compares the addresses. Different answers alone prove nothing: big sites
// answer differently every time.
func (c DNSCheck) judge(ctx context.Context, r *DNSReport) {
	type side struct {
		source string
		v4, v6 []netip.Addr
	}
	var sides []side
	for _, a := range r.Answers {
		v4, v6, certain := addressesOf(a)
		all := append(append([]netip.Addr{}, v4...), v6...)
		fake := false
		for _, ip := range all {
			if isFakeIP(ip) {
				fake = true
				r.Signs = append(r.Signs, DNSSign{SignFakeIP, a.Source, ip.String()})
			}
		}
		if certain && !fake {
			sides = append(sides, side{a.Source, v4, v6})
		}
	}
	r.Verdict = VerdictIncomplete
	if len(sides) < 2 {
		return
	}
	r.Verdict = VerdictSame
	for _, s := range sides[1:] {
		first := sides[0]
		none := func(s side) bool { return len(s.v4)+len(s.v6) == 0 }
		if none(first) != none(s) ||
			len(first.v4) > 0 && len(s.v4) > 0 && !sameAddresses(first.v4, s.v4) ||
			len(first.v6) > 0 && len(s.v6) > 0 && !sameAddresses(first.v6, s.v6) {
			r.Verdict = VerdictDifferent
		}
	}
	if r.Verdict == VerdictSame {
		return
	}

	// An address from inside is odd only when others give one from outside: names
	// of a home or an office network are known there and nowhere else.
	outside := map[string]bool{}
	for _, s := range sides {
		for _, ip := range append(append([]netip.Addr{}, s.v4...), s.v6...) {
			outside[s.source] = outside[s.source] || !isPrivate(ip) && !isStub(ip)
		}
	}
	type probed struct {
		source string
		ip     netip.Addr
		state  certState
	}
	var probes []probed
	for _, s := range sides {
		others := false
		for source, ok := range outside {
			others = others || ok && source != s.source
		}
		taken := 0
		for _, ip := range append(append([]netip.Addr{}, s.v4...), s.v6...) {
			switch {
			case isStub(ip) && others:
				r.Signs = append(r.Signs, DNSSign{SignStub, s.source, ip.String()})
			case isPrivate(ip) && others:
				r.Signs = append(r.Signs, DNSSign{SignPrivate, s.source, ip.String()})
			case !isStub(ip) && !isPrivate(ip) && taken == 0 && c.NoSystem == "" && !c.SkipCert:
				taken++
				probes = append(probes, probed{source: s.source, ip: ip})
			}
		}
	}
	var wait sync.WaitGroup
	for i := range probes {
		wait.Add(1)
		go func(p *probed) {
			defer wait.Done()
			p.state = c.cert(ctx, r.Name, p.ip)
		}(&probes[i])
	}
	wait.Wait()
	good := ""
	for _, p := range probes {
		if p.state == certGood {
			good = p.source
		}
	}
	for _, p := range probes {
		// The site itself may stand with a wrong certificate: it says something only
		// next to a right one.
		if p.state == certWrong && good != "" && good != p.source {
			r.Signs = append(r.Signs, DNSSign{SignCertificate, p.source, p.ip.String()})
		}
	}
	for _, s := range r.Signs {
		if s.Code != SignFakeIP {
			r.Verdict = VerdictSuspicious
		}
	}
}

type certState int

const (
	certUnknown certState = iota // no TLS there or no way to it
	certGood
	certWrong
)

// certificateAt — is it the site that answers at the address, by the certificate
// on port 443.
func certificateAt(ctx context.Context, name string, ip netip.Addr) certState {
	ctx, cancel := context.WithTimeout(ctx, certTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		return certUnknown
	}
	defer func() { _ = conn.Close() }()
	state := certUnknown
	c := tls.Client(conn, &tls.Config{
		ServerName: name, MinVersion: tls.VersionTLS12,
		InsecureSkipVerify: true, // looked at below: an error here says nothing of the reason
		VerifyConnection: func(cs tls.ConnectionState) error {
			state = certGood
			if verifyChain(cs.PeerCertificates, name, nil) != nil {
				state = certWrong
			}
			return nil
		},
	})
	if err := c.HandshakeContext(ctx); err != nil && state == certUnknown {
		return certUnknown
	}
	return state
}

// Addresses — A and AAAA of a name, the way programs get them. The addresses the
// core invents say nothing about the site: then DefaultDNSServer is asked.
func Addresses(ctx context.Context, name string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, dnsAnswerTimeout)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, ip := range ips {
		if ip = ip.Unmap(); !isFakeIP(ip) {
			out = append(out, ip)
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	server, err := ParseDNSServer(DefaultDNSServer)
	if err != nil {
		return nil, err
	}
	defer server.Close()
	a := askAll(ctx, server, name, []string{"A", "AAAA"})
	if a.Outcome != OutcomeOK {
		return nil, errors.New(a.Error)
	}
	v4, v6, _ := addressesOf(a)
	return append(v4, v6...), nil
}

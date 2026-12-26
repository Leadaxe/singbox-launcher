package nettools

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
)

// Stages a check breaks at, as in POST /assistant/check-url.
const (
	StageDNS     = "dns"
	StageRoute   = "route"
	StageTunnel  = "tunnel"
	StageConnect = "connect"
	StageTLS     = "tls"
	StageHTTP    = "http"
)

// ErrURL — the text is not an address of a site.
var ErrURL = errors.New("url must be an address: example.com, example.com:8443 or https://example.com/path")

// ParseURL — a link to check: without a scheme it is https.
func ParseURL(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ErrURL
	}
	if ip, err := netip.ParseAddr(text); err == nil && ip.Is6() {
		text = "[" + text + "]"
	}
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return "", ErrURL
	}
	target, err := ParseTarget(u.Hostname())
	if err != nil {
		return "", ErrURL
	}
	host := target.String()
	switch port := u.Port(); {
	case port != "":
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return "", ErrURL
		}
		host = net.JoinHostPort(host, port)
	case target.IP.Is6():
		host = "[" + host + "]"
	}
	u.Host = host
	return u.String(), nil
}

// RouteView — where a connection goes, as in POST /assistant/check-url.
type RouteView struct {
	Direction string `json:"direction"`
	Exit      string `json:"exit"`
	Direct    bool   `json:"direct"`
	Blocked   bool   `json:"blocked"`
}

// RouteDNS — how a program gets the addresses. Server nil — the system answered.
type RouteDNS struct {
	Server    *string  `json:"server"`
	Rule      *string  `json:"rule"`
	Addresses []string `json:"addresses"`
	Error     string   `json:"error"`
}

// RouteRule — the rule that decided. Index and Text nil — no rule fits or the
// place of the rule is not known.
type RouteRule struct {
	Index  *int    `json:"index"`
	Text   *string `json:"text"`
	Action string  `json:"action"`
	Final  bool    `json:"final"`
}

// PathStep — a Direction, a group, a chain or a server on the way.
type PathStep struct {
	Tag  string `json:"tag"`
	Type string `json:"type"`
}

// RouteReport — where an address goes. Rule and Route nil — only the core knows
// and it cannot be asked.
type RouteReport struct {
	Outcome string     `json:"outcome"`
	DNS     RouteDNS   `json:"dns"`
	Rule    *RouteRule `json:"rule"`
	Route   *RouteView `json:"route"`
	Path    []PathStep `json:"path"`
	// RuleSet — the set the rule fired by; nil — not by a set. RuleSets — all the
	// sets of the config that hold the address; nil — this core does not tell.
	RuleSet  *string  `json:"rule_set"`
	RuleSets []string `json:"rule_sets"`
	Findings []string `json:"findings"`
	Error    string   `json:"error"`
	Advice   string   `json:"advice"`
}

// RouteQuery — what goes and from whom.
type RouteQuery struct {
	URL      string // of ParseURL
	App      string // path of the program
	SourceIP string // a device behind the router
	UDP      bool
}

// RouteDecider answers where an address goes without opening it.
type RouteDecider func(ctx context.Context, q RouteQuery) RouteReport

func emptyRoute() RouteReport {
	return RouteReport{Outcome: OutcomeOK, DNS: RouteDNS{Addresses: []string{}}, Path: []PathStep{}, Findings: []string{}}
}

// RouteWithoutCore — what is known when the core cannot be asked: the addresses
// the system gives.
func RouteWithoutCore(ctx context.Context, q RouteQuery, outcome, reason, advice string) RouteReport {
	out := emptyRoute()
	out.Outcome, out.Error, out.Advice = outcome, reason, advice
	u, err := url.Parse(q.URL)
	if err != nil {
		return out
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil {
		out.DNS.Addresses = append(out.DNS.Addresses, ip.String())
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, dnsAnswerTimeout)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil {
		out.DNS.Error = err.Error()
	}
	for _, ip := range ips {
		out.DNS.Addresses = append(out.DNS.Addresses, ip.Unmap().String())
	}
	return out
}

// chainSource — a core that names the hops of a chain.
type chainSource interface {
	ChainStatus(tag string) (services.ChainInfo, error)
}

// NewRouteDecider asks the core by its own call for that, and by the connection
// test when the core does not have it. nil — this core cannot tell at all.
// tun — programs reach the core by TUN: then they resolve the name first and the
// core sees an address, the name comes back by sniffing or fakeip. Through the
// local proxy the core gets the name itself.
//
// types — the types of the servers by tag, from the running config: the core does
// not name the type of a server a rule leads to past the groups.
func NewRouteDecider(core services.ProxyTransport, tun bool, types map[string]string) RouteDecider {
	decide := newRouteDecider(core, tun)
	if decide == nil {
		return nil
	}
	return func(ctx context.Context, q RouteQuery) RouteReport {
		out := decide(ctx, q)
		nameTypes(out.Path, types)
		return out
	}
}

func newRouteDecider(core services.ProxyTransport, tun bool) RouteDecider {
	probe, ok := core.(services.ConnectionProbeSource)
	if !ok {
		return nil
	}
	lookup := services.GroupLookup(core)
	byTest := ProbeRoute(probe, lookup, tun)
	match, ok := core.(services.RouteMatchSource)
	if !ok {
		return byTest
	}
	return func(ctx context.Context, q RouteQuery) RouteReport {
		out, err := matchRoute(ctx, match, probe, lookup, tun, q)
		if errors.Is(err, services.ErrRouteMatchUnsupported) {
			return byTest(ctx, q)
		}
		return out
	}
}

// FindingNotEvaluated begins a finding about a rule the core could not decide on:
// the reason and then the rule. The reason goes first: the AI chat may hide the
// end of the line together with a name of a Wi-Fi network in the rule.
const FindingNotEvaluated = "rule_not_evaluated"

func matchRoute(ctx context.Context, src services.RouteMatchSource, probe services.ConnectionProbeSource, lookup GroupLookup, tun bool, q RouteQuery) (RouteReport, error) {
	out := emptyRoute()
	u, err := url.Parse(q.URL)
	if err != nil {
		out.Outcome, out.Error = OutcomeFailed, err.Error()
		return out, nil
	}
	port := uint64(443)
	if u.Scheme == "http" {
		port = 80
	}
	if n, err := strconv.ParseUint(u.Port(), 10, 16); err == nil {
		port = n
	}
	protocol := ""
	if q.UDP && port == 443 {
		protocol = "quic" // a site over UDP: the core reads the name from it
	}
	r, err := src.MatchRoute(ctx, services.RouteMatchQuery{
		Target: u.Hostname(), Port: uint32(port), UDP: q.UDP, Protocol: protocol, AppDNS: tun, ProcessPath: q.App, SourceIP: q.SourceIP,
	})
	if err != nil {
		out.Outcome, out.Error = outcomeOf(ctx, err), err.Error()
		return out, err
	}
	ip := hostIP(q.URL)
	switch {
	case ip != "":
		out.DNS.Addresses = append(out.DNS.Addresses, ip)
	case tun:
		out.DNS = RouteDNS{Server: known(r.DNSServer), Rule: known(r.DNSRule), Addresses: append([]string{}, r.Addresses...), Error: r.DNSError}
	default:
		out.DNS = probeDNS(ctx, probe, q)
	}
	for _, n := range r.NotEvaluated {
		out.Findings = append(out.Findings, fmt.Sprintf("%s: %s: %s", FindingNotEvaluated, n.Reason, n.Rule))
	}
	if r.Error != "" {
		out.Outcome, out.Error = OutcomeFailed, r.Error
		if r.Rule == "" { // the question itself is wrong
			return out, nil
		}
	}
	out.RuleSet, out.RuleSets = known(r.RuleSet), append([]string{}, r.RuleSets...)
	out.Rule = &RouteRule{Action: r.Action, Final: r.Index < 0}
	if !out.Rule.Final {
		out.Rule.Index, out.Rule.Text = &r.Index, &r.Rule
	}
	out.Route = &RouteView{}
	switch {
	case r.Action == "reject":
		out.Route.Blocked = true
		out.Advice = "A routing rule blocks this address."
	case r.Outbound == DirectOutbound:
		out.Route.Direct = true
		out.Path = append(out.Path, PathStep{r.Outbound, "direct"})
	case r.Outbound != "":
		first := PathStep{Tag: r.Outbound}
		if groups, ok := src.(services.GroupDetailSource); ok {
			if g, err := groups.GroupDetail(r.Outbound); err == nil { // not a group — a server
				first.Type = strings.ToLower(g.GetType())
			}
		}
		out.Path = pathFrom(first, lookup, src)
		out.Route.Direction, out.Route.Exit = r.Outbound, r.Outbound
		if n := len(r.Chain); n > 0 {
			out.Route.Exit = r.Chain[n-1]
		}
	}
	return out, nil
}

// known — nil for what the core does not say.
func known(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ProbeRoute — RouteDecider over the connection test, see NewRouteDecider.
func ProbeRoute(src services.ConnectionProbeSource, lookup GroupLookup, tun bool) RouteDecider {
	return func(ctx context.Context, q RouteQuery) RouteReport {
		out := emptyRoute()
		ip := hostIP(q.URL)
		// Without TUN the answer of DNS does not decide anything, it is only shown.
		var dns RouteDNS
		var wait sync.WaitGroup
		if !tun && ip == "" {
			wait.Add(1)
			go func() {
				defer wait.Done()
				dns = probeDNS(ctx, src, q)
			}()
		}
		stages, res, err := runProbe(ctx, src, services.ConnectionProbe{
			URL: q.URL, Depth: services.DepthRoute, AppDNS: tun, UDP: q.UDP, ProcessPath: q.App, SourceIP: q.SourceIP,
		})
		wait.Wait()
		switch {
		case errors.Is(err, services.ErrConnectionTestUnsupported):
			return RouteWithoutCore(ctx, q, OutcomeUnsupported, err.Error(), "Update the core.")
		case err != nil:
			out.Outcome, out.Error = outcomeOf(ctx, err), err.Error()
			return out
		case res.Error == coreBusy:
			out.Outcome, out.Error, out.Advice = OutcomeBusy, res.Error, "Other checks are running. Repeat in a few seconds."
			return out
		case res.Error != "":
			out.Outcome, out.Error = OutcomeFailed, res.Error
			return out
		}
		for _, f := range res.Findings {
			out.Findings = append(out.Findings, f.Code)
		}
		switch {
		case ip != "":
			out.DNS.Addresses = append(out.DNS.Addresses, ip)
		case tun:
			out.DNS = routeDNS(stages.list())
		default:
			out.DNS = dns
		}
		return routeOfStages(out, stages.list(), stages.byID[res.RootCause].Error, lookup, src)
	}
}

// routeOfStages — the way as the stages of a connection tell it, added to out.
func routeOfStages(out RouteReport, stages []services.ConnectionTestStage, failure string, lookup GroupLookup, src any) RouteReport {
	route := decidingRoute(stages)
	if route == nil {
		out.Outcome, out.Error = OutcomeFailed, "the core did not reach the routing rules"
		if failure != "" {
			out.Error = failure
		}
		return out
	}
	view := RouteOf(stages, "")
	out.Route = &view
	out.Rule = ruleOf(*route, src)
	if out.Rule.Text != nil {
		// Only a rule of one set tells which one it was.
		if m := oneRuleSetRe.FindStringSubmatch(*out.Rule.Text); m != nil {
			out.RuleSet = &m[1]
		}
	}
	switch {
	case view.Blocked:
		out.Advice = "A routing rule blocks this address."
		return out
	case view.Direct:
		out.Path = append(out.Path, PathStep{directTag(*route), "direct"})
		return out
	}
	out.Path = pathFrom(PathStep{view.Direction, route.Attrs["outbound_type"]}, lookup, src)
	if view.Exit = exitOfPath(out.Path); view.Exit == "" && !groupTypes[out.Path[0].Type] {
		view.Exit = view.Direction // the rule leads to a server, not to a group
	}
	return out
}

// probeDNS — what DNS of the core gives a program for the address.
func probeDNS(ctx context.Context, src services.ConnectionProbeSource, q RouteQuery) RouteDNS {
	stages, res, err := runProbe(ctx, src, services.ConnectionProbe{
		URL: q.URL, Depth: services.DepthDNS, AppDNS: true, ProcessPath: q.App, SourceIP: q.SourceIP,
	})
	out := routeDNS(stages.list())
	if err != nil {
		out.Error = err.Error()
	} else if res.Error != "" {
		out.Error = res.Error
	}
	return out
}

func hostIP(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil {
		return ip.String()
	}
	return ""
}

func directTag(route services.ConnectionTestStage) string {
	if tag := routeOutbound(route); tag != "" {
		return tag
	}
	return "direct"
}

// groupTypes — outbounds that only choose.
var groupTypes = map[string]bool{"selector": true, "urltest": true, "fallback": true, "loadbalance": true}

// exitOfPath — the last step that is not a group: before a chain comes apart into
// its hops the exit is the chain.
func exitOfPath(path []PathStep) string {
	for _, p := range path[1:] {
		if !groupTypes[strings.ToLower(p.Type)] {
			return p.Tag
		}
	}
	return ""
}

// pathFrom follows the choices of the groups from a Direction to a server.
func pathFrom(first PathStep, lookup GroupLookup, src any) []PathStep {
	path := []PathStep{first}
	seen := map[string]bool{first.Tag: true}
	for last := first; lookup != nil; {
		members, now, err := lookup(last.Tag)
		if err != nil || now == "" || seen[now] {
			break
		}
		seen[now] = true
		last = PathStep{Tag: now}
		if row := memberByName(members, now); row != nil {
			last.Type = strings.ToLower(strings.TrimSpace(row.ClashType))
		}
		path = append(path, last)
	}
	last := path[len(path)-1]
	chains, ok := src.(chainSource)
	if !ok || last.Type != "chain" {
		return path
	}
	info, err := chains.ChainStatus(last.Tag)
	if err != nil {
		debuglog.WarnLog("nettools: hops of the chain %q: %v", last.Tag, err)
		return path
	}
	for _, hop := range info.Positions {
		switch {
		case hop.Disabled:
		case hop.IsGroup && hop.Now != "":
			path = append(path, PathStep{hop.Tag, "group"}, PathStep{Tag: hop.Now})
		default: // the core does not name the type of a hop
			path = append(path, PathStep{Tag: hop.Tag})
		}
	}
	return path
}

func memberByName(list []api.ProxyInfo, name string) *api.ProxyInfo {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

// GroupLookup — the members of a group and its choice (services.GroupLookup).
type GroupLookup = func(group string) ([]api.ProxyInfo, string, error)

var oneRuleSetRe = regexp.MustCompile(`(?:^| )rule_set=([^\s\[\]]+)(?: |$)`)

var ruleIndexRe = regexp.MustCompile(`^route\[(\d+)\] ?(.*)$`)

// ruleOf — the rule of the route stage and its place in the running config.
func ruleOf(route services.ConnectionTestStage, src any) *RouteRule {
	action := route.Attrs["action"]
	if i := strings.IndexByte(action, '('); i > 0 { // route(proxy-out)
		action = action[:i]
	}
	text := route.Attrs["rule"]
	out := &RouteRule{Action: action, Final: text == "final"}
	if out.Final || text == "" {
		return out
	}
	// `route[3] rule_set=…`: a core of today names the place in the text.
	if m := ruleIndexRe.FindStringSubmatch(text); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			text = m[2]
			out.Index, out.Text = &n, &text
			return out
		}
	}
	out.Text = &text
	stats, ok := src.(services.RuleStatsSource)
	if !ok {
		return out
	}
	list, err := stats.RuleStats()
	if err != nil {
		return out // the text says it all, the place is an addition
	}
	found := 0
	for _, r := range list.Rules {
		if !r.IsDNS && r.Payload == text {
			index := r.Index
			out.Index = &index
			found++
		}
	}
	if found > 1 {
		out.Index = nil
	}
	return out
}

// routeDNS — the answer the program gets, over the queries of all types.
func routeDNS(stages []services.ConnectionTestStage) RouteDNS {
	out := RouteDNS{Addresses: []string{}}
	for _, st := range stages {
		if st.Kind != "app_dns" || st.Attrs["type"] == "HTTPS" {
			continue
		}
		if st.Error != "" && out.Error == "" {
			out.Error = st.Error
		}
		for _, line := range st.Answers {
			if r, ok := recordOfText(line, st.Subject); ok && (r.Type == "A" || r.Type == "AAAA") {
				out.Addresses = append(out.Addresses, r.Value)
			}
		}
		server, rule := dnsWay(stages, st)
		if server != "" && out.Server == nil {
			out.Server = &server
		}
		if rule != "" && out.Rule == nil {
			out.Rule = &rule
		}
	}
	if len(out.Addresses) > 0 {
		out.Error = "" // one family is enough
	}
	return out
}

// dnsWay — the server and the DNS rule of an app_dns stage: the last exchange
// under it is the one the answer came from.
func dnsWay(stages []services.ConnectionTestStage, query services.ConnectionTestStage) (server, rule string) {
	byID := make(map[uint32]services.ConnectionTestStage, len(stages))
	for _, st := range stages {
		byID[st.ID] = st
	}
	rule = query.Attrs["dns_rule"]
	for _, st := range stages {
		if st.Kind != "dns" && st.Kind != "dns_rules" {
			continue
		}
		// The DNS of the way to the DNS server itself is deeper: only what answers the
		// query, by itself or through the rules.
		parent := byID[st.Parent]
		if st.Parent != query.ID && (parent.Kind != "dns_rules" || parent.Parent != query.ID) {
			continue
		}
		if st.Kind == "dns" {
			server = st.Subject
		}
		if r := st.Attrs["dns_rule"]; r != "" {
			rule = r
		}
	}
	for _, family := range []string{" (A)", " (AAAA)"} {
		rule = strings.TrimSuffix(rule, family)
	}
	return server, rule
}

// recordOfText — a record as the core prints it: `A 300 192.0.2.1`, with the name
// in front when it is not the one asked for.
func recordOfText(line, name string) (DNSRecord, bool) {
	f := strings.SplitN(line, " ", 4)
	if len(f) < 3 {
		return DNSRecord{}, false
	}
	if _, err := strconv.ParseUint(f[1], 10, 32); err != nil {
		if len(f) < 4 {
			return DNSRecord{}, false
		}
		name, line = noDot(f[0]), line[len(f[0])+1:]
		f = strings.SplitN(line, " ", 3)
	}
	f = strings.SplitN(line, " ", 3)
	if len(f) < 3 {
		return DNSRecord{}, false
	}
	ttl, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return DNSRecord{}, false
	}
	value := f[2]
	if f[0] == "CNAME" || f[0] == "NS" || f[0] == "PTR" {
		value = noDot(value)
	}
	return DNSRecord{Type: f[0], Name: name, Value: value, TTL: &ttl}, true
}

// CoreDNS — DNSCheck.Core over the connection test: what a program gets.
func CoreDNS(src services.ConnectionProbeSource) func(ctx context.Context, name string, types []string) DNSAnswer {
	return func(ctx context.Context, name string, types []string) DNSAnswer {
		stages, res, err := runProbe(ctx, src, services.ConnectionProbe{URL: "https://" + name, Depth: services.DepthDNS, AppDNS: true})
		switch {
		case errors.Is(err, services.ErrConnectionTestUnsupported):
			return absentAnswer(OutcomeUnsupported, err.Error())
		case err != nil:
			return absentAnswer(outcomeOf(ctx, err), err.Error())
		case res.Error == coreBusy:
			return absentAnswer(OutcomeBusy, res.Error)
		case res.Error != "":
			return absentAnswer(OutcomeFailed, res.Error)
		}
		var asked []string
		var records [][]DNSRecord
		var errs []error
		server := ""
		for _, st := range stages.list() {
			t := st.Attrs["type"]
			if st.Kind != "app_dns" || !contains(types, t) {
				continue
			}
			var list []DNSRecord
			for _, line := range st.Answers {
				if r, ok := recordOfText(line, name); ok {
					list = append(list, r)
				}
			}
			var failed error
			if st.Result == services.StageFailed {
				failed = rcodeError(strings.TrimPrefix(st.Error, "rcode "))
			}
			asked, records, errs = append(asked, t), append(records, list), append(errs, failed)
			if s, _ := dnsWay(stages.list(), st); s != "" {
				server = s
			}
		}
		ms := res.Elapsed.Milliseconds()
		out := sumAnswer(ctx, asked, records, errs, &ms)
		if server != "" {
			out.Server = &server
		}
		if len(asked) == 0 {
			out.Outcome, out.Error = OutcomeUnsupported, "the core answers only for A, AAAA and HTTPS"
		}
		return out
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ProbeStages — the stages of a check: an event with a known ID is the end of the
// stage, the order is that of the beginnings.
type ProbeStages struct {
	byID  map[uint32]services.ConnectionTestStage
	order []uint32
}

func (s ProbeStages) list() []services.ConnectionTestStage {
	out := make([]services.ConnectionTestStage, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.byID[id])
	}
	return out
}

// coreBusy — the core runs four checks already.
const coreBusy = "busy"

func runProbe(ctx context.Context, src services.ConnectionProbeSource, probe services.ConnectionProbe) (ProbeStages, services.ConnectionTestResult, error) {
	var mu sync.Mutex
	stages := ProbeStages{byID: map[uint32]services.ConnectionTestStage{}}
	res, err := src.ConnectionProbe(ctx, probe, func(st services.ConnectionTestStage) {
		mu.Lock()
		defer mu.Unlock()
		if _, seen := stages.byID[st.ID]; !seen {
			stages.order = append(stages.order, st.ID)
		}
		stages.byID[st.ID] = st
	})
	mu.Lock()
	defer mu.Unlock()
	return stages, res, err
}

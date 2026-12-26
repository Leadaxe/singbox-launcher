package nettools

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
)

// fakeCore — a core run as a service: groups and the connection test. hook —
// what a check does; nil — the site opens.
type fakeCore struct {
	groups map[string][]api.ProxyInfo
	now    map[string]string
	hook   func(ctx context.Context, p services.ConnectionProbe, stage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error)

	mu            sync.Mutex
	running, most int
	switched      int
	asked         []string
	busyLeft      int
}

func (f *fakeCore) GroupProxies(group string) ([]api.ProxyInfo, string, error) {
	list, ok := f.groups[group]
	if !ok {
		return nil, "", fmt.Errorf("group %q not found", group)
	}
	return list, f.now[group], nil
}
func (f *fakeCore) SwitchProxy(string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.switched++
	return nil
}
func (f *fakeCore) Delay(string) (int64, error) { return 1, nil }
func (f *fakeCore) ConnectionProbe(ctx context.Context, p services.ConnectionProbe, stage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
	f.mu.Lock()
	if f.busyLeft > 0 {
		f.busyLeft--
		f.mu.Unlock()
		return services.ConnectionTestResult{Error: "busy"}, nil
	}
	f.asked = append(f.asked, p.Tag)
	f.running++
	if f.running > f.most {
		f.most = f.running
	}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.running--
		f.mu.Unlock()
	}()
	if f.hook == nil {
		return services.ConnectionTestResult{Status: 200, Elapsed: 10 * time.Millisecond}, nil
	}
	return f.hook(ctx, p, stage)
}

// matchingCore — a core that names the rule itself.
type matchingCore struct {
	*fakeCore
	asked  services.RouteMatchQuery
	answer services.RouteMatch
	err    error
}

func (m *matchingCore) MatchRoute(_ context.Context, q services.RouteMatchQuery) (services.RouteMatch, error) {
	m.asked = q
	return m.answer, m.err
}

func manyServers(n int) *fakeCore {
	f := &fakeCore{groups: map[string][]api.ProxyInfo{}, now: map[string]string{"proxy-out": "auto", "auto": "s07"}}
	for i := 0; i < n; i++ {
		f.groups["auto"] = append(f.groups["auto"], api.ProxyInfo{Name: fmt.Sprintf("s%02d", i), ClashType: "VLESS", Delay: int64(i%5) * 10})
	}
	f.groups["proxy-out"] = append([]api.ProxyInfo{{Name: "auto", ClashType: "URLTest", Now: "s07"}, {Name: "direct-out", ClashType: "Direct"}}, f.groups["auto"]...)
	return f
}

// TestExits — the limit, the order, no more checks at once than allowed, a place
// waited for when the core is busy, and no choice changed.
func TestExits(t *testing.T) {
	f := manyServers(30)
	f.busyLeft = 2
	f.hook = func(_ context.Context, p services.ConnectionProbe, stage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
		time.Sleep(5 * time.Millisecond)
		switch p.Tag {
		case "s07":
			return services.ConnectionTestResult{Status: 403, Elapsed: 50 * time.Millisecond}, nil
		case "s01":
			stage(services.ConnectionTestStage{ID: 1, Kind: "target_tls", Result: services.StageFailed, Error: "reset"})
			return services.ConnectionTestResult{RootCause: 1, Elapsed: time.Millisecond}, nil
		}
		return services.ConnectionTestResult{Status: 200, Elapsed: 20 * time.Millisecond}, nil
	}
	updates := 0
	got, err := ExitsCheck{URL: "https://site.example", Direction: "proxy-out", Limit: 8, Transport: f, OnUpdate: func(r ExitsReport) {
		updates++
		if r.Summary.Checked != len(r.Results) || r.Summary.Checked+r.Summary.NotChecked != 30 {
			t.Errorf("a partial answer does not add up: %+v", r.Summary)
		}
	}}.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (ExitsSummary{Total: 30, Checked: 8, Opened: 6, Refused: 1, Failed: 1, NotChecked: 22}); got.Summary != want || !got.Complete || updates != 9 {
		t.Errorf("%+v, complete %v, %d updates", got.Summary, got.Complete, updates)
	}
	if len(got.NotChecked) != notCheckedShown || got.Direct == nil || got.Direct.Outcome != OutcomeOK || got.Direct.Exit != "" {
		t.Errorf("not checked %v, direct %+v", got.NotChecked, got.Direct)
	}
	if last := got.Results[7]; last.Exit != "s01" || last.FailedStage != StageTLS || last.Error != "reset" || last.HTTPStatus != nil {
		t.Errorf("the failed one goes last: %+v", last)
	}
	if near := got.Results[6]; near.Exit != "s07" || *near.HTTPStatus != 403 {
		t.Errorf("a refusal of the site itself is an answer: %+v", near)
	}
	// The server in use, then by the known delay: those with 10 ms go next.
	if order := strings.Join(f.asked, " "); !strings.Contains(order, "s07") || strings.Contains(order, "s00") || !strings.Contains(order, "s26") {
		t.Errorf("order: %s", order)
	}
	if f.most > exitsAtOnce || f.switched != 0 {
		t.Errorf("%d at once, %d switches", f.most, f.switched)
	}

	f.asked = nil
	got, err = ExitsCheck{URL: "https://site.example", Exits: []string{"s03"}, Transport: f, SkipDirect: true}.Run(context.Background())
	if err != nil || !got.Complete || got.Direct == nil || got.Direct.Outcome != OutcomeNotAsked || strings.Join(f.asked, " ") != "s03" {
		t.Errorf("past the VPN: %+v, asked %v, %v", got, f.asked, err)
	}

	if got, err = (ExitsCheck{URL: "https://site.example", Exits: []string{"s03", "s03", " s04 "}, Transport: f}).Run(context.Background()); err != nil || got.Summary.Total != 2 {
		t.Errorf("chosen servers: %+v, %v", got.Summary, err)
	}
	if _, err = (ExitsCheck{URL: "https://site.example", Direction: "nope", Transport: f}).Run(context.Background()); !errors.Is(err, ErrNoGroup) {
		t.Errorf("no such group: %v", err)
	}
	f.hook = func(context.Context, services.ConnectionProbe, func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
		return services.ConnectionTestResult{Error: "outbound or endpoint not found: nope"}, nil
	}
	if _, err = (ExitsCheck{URL: "https://site.example", Exits: []string{"nope"}, Transport: f}).Run(context.Background()); !errors.Is(err, ErrNoGroup) {
		t.Errorf("no such server: %v", err)
	}
}

// TestExitsStopped — out of time or cancelled: what is ready is given, the rest is
// named and nothing goes on afterwards.
func TestExitsStopped(t *testing.T) {
	f := manyServers(10)
	f.hook = func(ctx context.Context, p services.ConnectionProbe, _ func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
		if p.Tag == "s07" || p.Tag == DirectOutbound {
			return services.ConnectionTestResult{Status: 200, Elapsed: time.Millisecond}, nil
		}
		<-ctx.Done()
		return services.ConnectionTestResult{}, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	got, err := ExitsCheck{URL: "https://site.example", Direction: "proxy-out", Transport: f}.Run(ctx)
	if err != nil || got.Complete || got.Error == "" || got.Summary.Checked != 1 || got.Summary.NotChecked != 9 || got.Results[0].Exit != "s07" {
		t.Errorf("%+v, %v", got, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running != 0 || len(f.asked) > 5 {
		t.Errorf("%d still running, asked %v", f.running, f.asked)
	}
}

// TestExitsStoppedDirect — a broken off direct way is no «does not open».
func TestExitsStoppedDirect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	got, err := ExitsCheck{URL: "https://site.example", direct: func(context.Context, string) ExitResult {
		cancel()
		return ExitResult{Outcome: OutcomeFailed, FailedStage: StageTLS, Error: "context canceled"}
	}}.Run(ctx)
	if err != nil || got.Complete || got.Direct != nil || got.Error == "" {
		t.Errorf("%+v, %v", got, err)
	}
}

// TestExitsWithoutService — the VPN is off and the classic engine.
func TestExitsWithoutService(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	defer site.Close()
	got, err := ExitsCheck{URL: site.URL, Direction: "proxy-out"}.Run(context.Background())
	if err != nil || got.Outcome != OutcomeVPNOff || got.Direct == nil || *got.Direct.HTTPStatus != http.StatusTeapot || got.Summary.Total != 0 {
		t.Errorf("VPN off: %+v, %v", got, err)
	}
	closed := site.URL
	site.Close()
	if r := OpenDirect(context.Background(), closed); r.Outcome != OutcomeFailed || r.FailedStage != StageConnect {
		t.Errorf("nobody listens: %+v", r)
	}

	clash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/proxies":
			_, _ = w.Write([]byte(`{"proxies":{"proxy-out":{"type":"Selector","now":"a","all":["a","b"]},"a":{"type":"VLESS"},"b":{"type":"Trojan"}}}`))
		case r.Method != http.MethodGet:
			t.Errorf("%s %s: nothing may change", r.Method, r.URL)
		case r.URL.Path == "/proxies/b/delay" && strings.Contains(r.URL.RawQuery, "site.example"):
			w.WriteHeader(http.StatusGatewayTimeout)
			_, _ = w.Write([]byte(`{"message":"Timeout"}`))
		default:
			_, _ = w.Write([]byte(`{"delay":42}`))
		}
	}))
	defer clash.Close()
	core := services.NewClashTransport(clash.URL, "token")
	got, err = ExitsCheck{URL: "https://site.example", Direction: "proxy-out", Transport: core}.Run(context.Background())
	if err != nil || !got.Complete || got.Summary.Opened != 1 || got.Summary.Failed != 1 || got.Advice == "" {
		t.Fatalf("classic: %+v, %v", got, err)
	}
	if a, b := got.Results[0], got.Results[1]; a.Exit != "a" || *a.ElapsedMs != 42 || a.HTTPStatus != nil || b.Outcome != OutcomeTimeout {
		t.Errorf("classic: %+v", got.Results)
	}
	if got, err = (ExitsCheck{URL: "http://site.example", Direction: "proxy-out", Transport: core}).Run(context.Background()); err != nil || got.Outcome != OutcomeUnsupported {
		t.Errorf("classic, http: %+v, %v", got, err)
	}
}

// TestRoute — the decision of the core read into an answer: the rule, the way
// through the groups, the DNS of the program.
func TestRoute(t *testing.T) {
	f := manyServers(10)
	var asked services.ConnectionProbe
	action, outbound, kind := "route(proxy-out)", "proxy-out", "selector"
	f.hook = func(_ context.Context, p services.ConnectionProbe, stage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
		asked = p
		stage(services.ConnectionTestStage{ID: 1, Kind: "app_dns", Subject: "site.example", Attrs: map[string]string{"type": "A", "dns_rule": "dns[2] domain=site.example => route(dns-remote) (A)"},
			Answers: []string{"CNAME 60 edge.example.", "edge.example. A 300 192.0.2.1"}, Result: services.StageOK})
		stage(services.ConnectionTestStage{ID: 2, Parent: 1, Kind: "dns", Subject: "dns-remote", Result: services.StageOK})
		stage(services.ConnectionTestStage{ID: 3, Parent: 2, Kind: "dns", Subject: "dns-of-the-server", Result: services.StageOK})
		stage(services.ConnectionTestStage{ID: 4, Parent: 2, Kind: "route", Attrs: map[string]string{"outbound": "wrong"}})
		stage(services.ConnectionTestStage{ID: 5, Kind: "route", Attrs: map[string]string{"rule": "route[4] rule_set=geosite-site", "action": action, "outbound": outbound, "outbound_type": kind}})
		return services.ConnectionTestResult{Findings: []services.ConnectionTestFinding{{Code: "ip_rules_not_evaluated"}}}, nil
	}
	link, err := ParseURL("site.example:8443")
	if err != nil || link != "https://site.example:8443" {
		t.Fatalf("%q, %v", link, err)
	}
	route := ProbeRoute(f, services.GroupLookup(f), true)
	got := route(context.Background(), RouteQuery{URL: link, App: "/usr/bin/curl", SourceIP: "192.168.1.9", UDP: true})
	if asked.Depth != services.DepthRoute || !asked.AppDNS || asked.ProcessPath != "/usr/bin/curl" || asked.SourceIP != "192.168.1.9" || !asked.UDP {
		t.Errorf("asked %+v", asked)
	}
	if got.Outcome != OutcomeOK || *got.DNS.Server != "dns-remote" || *got.DNS.Rule != "dns[2] domain=site.example => route(dns-remote)" || strings.Join(got.DNS.Addresses, " ") != "192.0.2.1" {
		t.Errorf("dns: %+v", got.DNS)
	}
	if got.Rule.Action != "route" || got.Rule.Final || *got.Rule.Text != "rule_set=geosite-site" || *got.Rule.Index != 4 || *got.RuleSet != "geosite-site" || got.RuleSets != nil {
		t.Errorf("rule: %+v", got.Rule)
	}
	if *got.Route != (RouteView{Direction: "proxy-out", Exit: "s07"}) || fmt.Sprint(got.Path) != "[{proxy-out selector} {auto urltest} {s07 vless}]" || len(got.Findings) != 1 {
		t.Errorf("way: %+v %v %v", got.Route, got.Path, got.Findings)
	}

	// Without TUN the core is given the name, DNS is asked beside.
	depths := map[string]bool{}
	withDNS := f.hook
	f.hook = func(ctx context.Context, p services.ConnectionProbe, stage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
		f.mu.Lock()
		depths[fmt.Sprint(p.Depth, p.AppDNS)] = true
		f.mu.Unlock()
		if p.AppDNS {
			return withDNS(ctx, p, stage)
		}
		stage(services.ConnectionTestStage{ID: 5, Kind: "route", Attrs: map[string]string{"rule": "final", "action": "route(s03)"}})
		return services.ConnectionTestResult{}, nil
	}
	got = ProbeRoute(f, services.GroupLookup(f), false)(context.Background(), RouteQuery{URL: link})
	if !depths["dnstrue"] || !depths["routefalse"] || len(got.DNS.Addresses) != 1 || !got.Rule.Final || got.Route.Exit != "s03" {
		t.Errorf("without TUN: %v %+v %+v", depths, got.DNS, got.Route)
	}
	f.hook = withDNS

	action, outbound, kind = "reject(default)", "", ""
	if got = route(context.Background(), RouteQuery{URL: link}); !got.Route.Blocked || got.Rule.Action != "reject" || len(got.Path) != 0 {
		t.Errorf("blocked: %+v", got)
	}
	action, outbound, kind = "route(direct-out)", "direct-out", "direct"
	if got = route(context.Background(), RouteQuery{URL: link}); !got.Route.Direct || fmt.Sprint(got.Path) != "[{direct-out direct}]" {
		t.Errorf("direct: %+v", got)
	}
	action, outbound, kind = "route(s03)", "s03", "vless"
	if got = route(context.Background(), RouteQuery{URL: link}); got.Route.Exit != "s03" {
		t.Errorf("a rule to a server: %+v", got.Route)
	}
	f.hook = func(context.Context, services.ConnectionProbe, func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
		return services.ConnectionTestResult{}, services.ErrConnectionTestUnsupported
	}
	if got = route(context.Background(), RouteQuery{URL: "https://127.0.0.1"}); got.Outcome != OutcomeUnsupported || got.Route != nil || got.Rule != nil || len(got.DNS.Addresses) != 1 {
		t.Errorf("an old core: %+v", got)
	}

	// A core with a call of its own for that is asked first.
	f.hook = nil
	m := &matchingCore{fakeCore: f, answer: services.RouteMatch{
		Index: 2, Rule: "domain=site.example", Action: "route", Outbound: "proxy-out", Chain: []string{"proxy-out", "auto", "s07"},
		RuleSet: "site", RuleSets: []string{"site", "all"},
		Addresses: []string{"192.0.2.1"}, DNSServer: "dns-remote", DNSRule: "final",
		NotEvaluated: []services.RouteRuleUnknown{{Index: 1, Rule: "ip_cidr=10.0.0.0/8", Reason: "the address is not known"}},
	}}
	got = NewRouteDecider(m, true, nil)(context.Background(), RouteQuery{URL: link, SourceIP: "192.168.1.9"})
	if m.asked.Target != "site.example" || m.asked.Port != 8443 || !m.asked.AppDNS || m.asked.SourceIP != "192.168.1.9" {
		t.Errorf("match asked %+v", m.asked)
	}
	if *got.Rule.Index != 2 || *got.Route != (RouteView{Direction: "proxy-out", Exit: "s07"}) || *got.DNS.Server != "dns-remote" || len(got.Path) != 3 ||
		fmt.Sprint(got.Findings) != "[rule_not_evaluated: the address is not known: ip_cidr=10.0.0.0/8]" || *got.RuleSet != "site" || len(got.RuleSets) != 2 {
		t.Errorf("match: %+v %+v %+v", got, got.Rule, got.Route)
	}
	m.answer = services.RouteMatch{Index: -1, Rule: "final", Action: "route", Outbound: DirectOutbound}
	if got = NewRouteDecider(m, true, nil)(context.Background(), RouteQuery{URL: link}); !got.Rule.Final || got.Rule.Index != nil || !got.Route.Direct {
		t.Errorf("match, no rule: %+v %+v", got.Rule, got.Route)
	}
	m.answer = services.RouteMatch{Index: -1, Error: "invalid target"}
	if got = NewRouteDecider(m, true, nil)(context.Background(), RouteQuery{URL: link}); got.Outcome != OutcomeFailed || got.Rule != nil {
		t.Errorf("match, a wrong question: %+v", got)
	}
	m.err = services.ErrRouteMatchUnsupported
	f.hook = withDNS
	action, outbound, kind = "route(s03)", "s03", "vless"
	if got = NewRouteDecider(m, true, nil)(context.Background(), RouteQuery{URL: link}); got.Outcome != OutcomeOK || got.Route.Exit != "s03" {
		t.Errorf("without the call the connection test answers: %+v", got)
	}

	// The same source gives the DNS answer of the core.
	f.hook = func(_ context.Context, p services.ConnectionProbe, stage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
		stage(services.ConnectionTestStage{ID: 1, Kind: "app_dns", Attrs: map[string]string{"type": "A"}, Answers: []string{"A 300 192.0.2.1"}, Result: services.StageOK})
		stage(services.ConnectionTestStage{ID: 2, Parent: 1, Kind: "dns", Subject: "dns-remote"})
		stage(services.ConnectionTestStage{ID: 3, Kind: "app_dns", Attrs: map[string]string{"type": "AAAA"}, Result: services.StageOK})
		stage(services.ConnectionTestStage{ID: 4, Kind: "app_dns", Attrs: map[string]string{"type": "HTTPS"}, Result: services.StageFailed, Error: "rcode REFUSED"})
		return services.ConnectionTestResult{Elapsed: 7 * time.Millisecond}, nil
	}
	a := CoreDNS(f)(context.Background(), "site.example", DefaultDNSTypes)
	if a.Outcome != OutcomeOK || *a.Server != "dns-remote" || valuesOf(a) != "A 192.0.2.1" || strings.Join(a.Empty, " ") != "AAAA" || fmt.Sprint(a.Failed) != "[{HTTPS REFUSED}]" {
		t.Errorf("core dns: %+v", a)
	}
}

// TestSiteAnswer — which statuses mean that the site has opened.
func TestSiteAnswer(t *testing.T) {
	for status, want := range map[int]SiteAnswer{0: SiteOpens, 200: SiteOpens, 301: SiteOpens, 401: SiteOpens, 404: SiteOpens,
		403: SiteRefuses, 407: SiteRefuses, 429: SiteRefuses, 451: SiteRefuses, 500: SiteFails, 502: SiteFails, 503: SiteFails} {
		if got := SiteAnswerOf(status); got != want {
			t.Errorf("%d: %v, want %v", status, got, want)
		}
	}
}

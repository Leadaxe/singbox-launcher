package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"singbox-launcher/api"
	configs "singbox-launcher/core/config"
	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	daemonpb "singbox-launcher/internal/daemonpb"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
)

// apiCore — a real core behind its API service, as the service of the launcher is.
type apiCore struct {
	t      *testing.T
	client daemonpb.StartedServiceClient
}

func (c apiCore) GroupProxies(group string) ([]api.ProxyInfo, string, error) {
	g, err := services.FetchGroup(context.Background(), c.client, group)
	if err != nil {
		return nil, "", err
	}
	var out []api.ProxyInfo
	for _, item := range g.GetItems() {
		p := api.ProxyInfo{Name: item.GetTag(), ClashType: item.GetType()}
		if nested, err := services.FetchGroup(context.Background(), c.client, item.GetTag()); err == nil {
			p.Now = nested.GetSelected()
		}
		out = append(out, p)
	}
	return out, g.GetSelected(), nil
}
func (c apiCore) SwitchProxy(string, string) error { return fmt.Errorf("a check must not switch") }
func (c apiCore) Delay(string) (int64, error)      { return 0, fmt.Errorf("a check must not ping") }
func (c apiCore) RuleStats() (services.RuleStatsSnapshot, error) {
	return services.RuleStatsRPC(context.Background(), c.client)
}
func (c apiCore) MatchRoute(ctx context.Context, q services.RouteMatchQuery) (services.RouteMatch, error) {
	r, err := services.MatchRouteRPC(ctx, c.client, q)
	c.t.Logf("MatchRoute: %+v, %v", r, err)
	return r, err
}
func (c apiCore) GroupDetail(tag string) (*daemonpb.Group, error) {
	return services.FetchGroup(context.Background(), c.client, tag)
}
func (c apiCore) ConnectionProbe(ctx context.Context, p services.ConnectionProbe, stage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
	return services.ConnectionProbeRPC(ctx, c.client, p, stage)
}

// writeRuleSet — a set as .srs, made by the core itself.
func writeRuleSet(t *testing.T, binary, path, rules string) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "source.json")
	if err := os.WriteFile(source, []byte(`{"version":3,"rules":[`+rules+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(binary, "rule-set", "compile", source, "-o", path).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
}

// TestRealCoreNetTools — the tools of Diagnostics with the core people have:
// what is in downloaded .srs files, where an address goes and through which
// servers it opens.
func TestRealCoreNetTools(t *testing.T) {
	requireRealCoreTest(t)
	l := newRealCoreLauncher(t)
	installRealCore(t, l.ac, "")
	binary := l.ac.FileService.SingboxPath

	t.Run("rule sets", func(t *testing.T) {
		dir := platform.GetRuleSetsDir(l.ac.FileService.Layout.Data)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		s := state.New()
		add := func(name, rules string, enabled bool) {
			link := "https://sets.example/" + name + ".srs"
			if rules != "" {
				writeRuleSet(t, binary, filepath.Join(dir, srstag.FileName(srstag.TagFromURL(link))), rules)
			}
			body, _ := json.Marshal(map[string]any{"refs": []string{link}, "outbound": "direct-out"})
			s.Rules = append(s.Rules, state.Rule{Kind: state.RuleKindSrs, Name: "rule " + name, Enabled: enabled, Body: body})
		}
		add("exact", `{"domain":"dns.google"}`, true)
		add("suffix", `{"domain_suffix":"google"}`, false)
		add("nets", `{"ip_cidr":["8.8.4.0/24","8.8.8.0/24"]}`, true)
		add("ports", `{"domain":"dns.google","port":853}`, true)
		add("wifi", `{"domain":"dns.google","wifi_ssid":"home"}`, true)
		add("other", `{"domain":"example.com"}`, true)
		add("absent", "", true)
		if err := s.Save(l.statePath); err != nil {
			t.Fatal(err)
		}
		find := func(text string) string {
			target, err := nettools.ParseTarget(text)
			if err != nil {
				t.Fatal(err)
			}
			got, err := l.ac.FindInRuleSets(context.Background(), "", target, nettools.Addresses)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, m := range got.Matches {
				if !strings.HasPrefix(m.Rules[0].Name, "rule ") {
					continue // the presets of the template
				}
				line := m.RuleSet + ":" + m.MatchedBy
				if m.Conditional {
					line += "?"
				}
				if !m.Rules[0].Enabled {
					line += " off"
				}
				if m.Rules[0].Direction == nil || *m.Rules[0].Direction != "direct-out" || m.UpdatedAt == nil {
					t.Errorf("%s: %+v", text, m)
				}
				out = append(out, line)
			}
			for _, n := range got.NotChecked {
				if strings.HasPrefix(n.Rules[0].Name, "rule ") {
					out = append(out, n.RuleSet+":"+n.Reason)
				}
			}
			return strings.Join(out, ", ")
		}
		for text, want := range map[string]string{
			"dns.google":        "exact:domain, suffix:domain off, nets:ip, ports:domain?, wifi:domain?, absent:not_downloaded",
			"no.such.google":    "suffix:domain off, absent:not_downloaded",
			"8.8.8.8":           "nets:ip, absent:not_downloaded",
			"notgoogle.invalid": "absent:not_downloaded",
		} {
			if got := find(text); got != want {
				t.Errorf("%s: %s\nwant %s", text, got, want)
			}
		}
	})

	t.Run("route and exits", func(t *testing.T) {
		set := filepath.Join(t.TempDir(), "set.srs")
		writeRuleSet(t, binary, set, `{"domain_suffix":"example"}`)
		port := freeRealCorePort(t)
		config := map[string]any{
			"log": map[string]any{"level": "warn"},
			"dns": map[string]any{
				"servers": []any{map[string]any{"type": "hosts", "tag": "dns-hosts", "predefined": map[string]any{
					"site.example": "192.0.2.7", "app.example": "192.0.2.8", "ads.example": "192.0.2.9", "home.example": "192.0.2.10", "plain.test": "192.0.2.11", "address.test": "192.0.2.50"}}},
				"final": "dns-hosts",
			},
			"outbounds": []any{
				map[string]any{"type": "selector", "tag": "proxy-out", "outbounds": []any{"node-a", "node-b", "node-c"}, "default": "node-a"},
				map[string]any{"type": "http", "tag": "node-a", "server": "127.0.0.1", "server_port": startNamedExit(t, "exit-a")},
				map[string]any{"type": "http", "tag": "node-b", "server": "127.0.0.1", "server_port": startNamedExit(t, "exit-b")},
				map[string]any{"type": "http", "tag": "node-c", "server": "127.0.0.1", "server_port": freeRealCorePort(t)},
				map[string]any{"type": "direct", "tag": "direct-out"},
			},
			"route": map[string]any{
				"default_domain_resolver": "dns-hosts",
				"rule_set":                []any{map[string]any{"type": "local", "tag": "set", "format": "binary", "path": set}},
				"rules": []any{
					map[string]any{"action": "sniff"},
					map[string]any{"domain": "ads.example", "action": "reject"},
					map[string]any{"process_path": "/opt/app", "outbound": "direct-out"},
					map[string]any{"source_ip_cidr": "192.168.1.9/32", "outbound": "node-b"},
					map[string]any{"rule_set": "set", "outbound": "proxy-out"},
					map[string]any{"ip_cidr": "192.0.2.50/32", "outbound": "node-b"},
				},
				"final": "direct-out",
			},
			"services": []any{map[string]any{"type": "api", "listen": "127.0.0.1", "listen_port": port}},
		}
		raw, _ := json.MarshalIndent(config, "", " ")
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		types, err := configs.OutboundTypes(path)
		if err != nil {
			t.Fatal(err)
		}
		startCoreConfig(t, binary, path)
		conn, err := grpc.NewClient(fmt.Sprintf("127.0.0.1:%d", port), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		core := apiCore{t, daemonpb.NewStartedServiceClient(conn)}
		waitRealCore(t, "the API of the core", 20*time.Second, func() bool {
			_, _, err := core.GroupProxies("proxy-out")
			if err != nil {
				t.Log(err)
			}
			return err == nil
		})

		show := func(v any) string { b, _ := json.Marshal(v); return string(b) }
		tun := false
		ask := func(q nettools.RouteQuery) nettools.RouteReport {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			q.URL, err = nettools.ParseURL(q.URL)
			if err != nil {
				t.Fatal(err)
			}
			r := nettools.NewRouteDecider(core, tun, types)(ctx, q)
			t.Logf("tun %v %s: %s", tun, q.URL, show(r))
			// A core that names the rule itself must agree with its connection test.
			if _, err := core.MatchRoute(ctx, services.RouteMatchQuery{Target: "site.example"}); err == nil {
				p := nettools.ProbeRoute(core, services.GroupLookup(core), tun)(ctx, q)
				if len(r.Path) == len(p.Path) { // the test does not name the type of a server it could not open
					for i := range p.Path {
						if p.Path[i].Type == "" {
							p.Path[i].Type = r.Path[i].Type
						}
					}
				}
				for _, x := range [][2]string{{show(r.Rule), show(p.Rule)}, {show(r.Route), show(p.Route)}, {show(r.Path), show(p.Path)},
					{show(r.DNS.Addresses), show(p.DNS.Addresses)}, {show(r.RuleSet), show(p.RuleSet)}} {
					if x[0] != x[1] {
						t.Errorf("tun %v, %+v: MatchRoute %s, the connection test %s", tun, q, x[0], x[1])
					}
				}
			}
			return r
		}
		for _, tun = range []bool{false, true} {
			r := ask(nettools.RouteQuery{URL: "site.example"})
			if r.Outcome != nettools.OutcomeOK || r.Route == nil || r.Route.Direction != "proxy-out" || r.Route.Exit != "node-a" ||
				r.Rule.Index == nil || *r.Rule.Index != 4 || r.DNS.Server == nil || *r.DNS.Server != "dns-hosts" || strings.Join(r.DNS.Addresses, " ") != "192.0.2.7" {
				t.Errorf("by a rule set: %s", show(r))
			}
			if fmt.Sprint(r.Path) != "[{proxy-out selector} {node-a http}]" {
				t.Errorf("path %v", r.Path)
			}
			if r = ask(nettools.RouteQuery{URL: "ads.example"}); r.Route == nil || !r.Route.Blocked || r.Rule.Action != "reject" {
				t.Errorf("blocked: %s", show(r))
			}
			if r = ask(nettools.RouteQuery{URL: "app.example", App: "/opt/app"}); r.Route == nil || !r.Route.Direct {
				t.Errorf("by a program: %s", show(r))
			}
			if r = ask(nettools.RouteQuery{URL: "home.example", SourceIP: "192.168.1.9", UDP: true}); r.Route == nil || r.Route.Exit != "node-b" ||
				(r.RuleSets != nil && (fmt.Sprint(r.RuleSets) != "[set]" || len(r.Findings) != 0)) {
				t.Errorf("by a device: %s", show(r))
			}
			if r = ask(nettools.RouteQuery{URL: "plain.test"}); r.Rule == nil || !r.Rule.Final || r.Route == nil || !r.Route.Direct {
				t.Errorf("a site without a rule: %s", show(r))
			}
			if r = ask(nettools.RouteQuery{URL: "https://192.0.2.50"}); r.Route == nil || r.Route.Exit != "node-b" {
				t.Errorf("a rule by IP: %s", show(r))
			}
			if r = ask(nettools.RouteQuery{URL: "address.test"}); tun && (r.Route == nil || r.Route.Exit != "node-b") {
				t.Errorf("a rule by the address of a site: %s", show(r))
			}
			if r = ask(nettools.RouteQuery{URL: "https://192.0.2.200"}); r.Rule == nil || !r.Rule.Final || r.Route == nil || !r.Route.Direct {
				t.Errorf("no rule: %s", show(r))
			}
		}

		// The connection itself goes the way that was named before it.
		types, _ = configs.OutboundTypes(path)
		for _, tun := range []bool{false, true} {
			q := nettools.RouteQuery{URL: "http://site.example"}
			said := nettools.NewRouteDecider(core, tun, types)(context.Background(), q)
			stages := map[uint32]services.ConnectionTestStage{}
			res, err := core.ConnectionProbe(context.Background(), services.ConnectionProbe{URL: q.URL, AppDNS: tun}, func(st services.ConnectionTestStage) { stages[st.ID] = st })
			way, differs := nettools.RealRoute(said, stages, core, types)
			t.Logf("full check, tun %v: %d, cause %d, %s", tun, res.Status, res.RootCause, show(way))
			if err != nil || res.Status != 200 || differs || way.Route.Exit != "node-a" {
				t.Errorf("full check, tun %v: %v, differs %v", tun, err, differs)
			}
		}

		a := nettools.CoreDNS(core)(context.Background(), "site.example", nettools.DefaultDNSTypes)
		t.Logf("dns: %s", show(a))
		if a.Outcome != nettools.OutcomeOK || len(a.Records) != 1 || a.Records[0].Value != "192.0.2.7" {
			t.Errorf("dns of the core: %s", show(a))
		}

		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		u := url.URL{Scheme: "http", Host: "site.example"}
		exits, err := nettools.ExitsCheck{URL: u.String(), Direction: "proxy-out", Transport: core}.Run(ctx)
		t.Logf("exits: %s", show(exits))
		if err != nil || !exits.Complete || exits.Summary.Opened != 2 || exits.Summary.Failed != 1 ||
			exits.Results[2].Exit != "node-c" || exits.Results[2].FailedStage == "" || *exits.Results[0].HTTPStatus != 200 {
			t.Errorf("exits: %v", err)
		}
		if _, now, _ := core.GroupProxies("proxy-out"); now != "node-a" {
			t.Errorf("the choice became %q", now)
		}
		if _, err = (nettools.ExitsCheck{URL: u.String(), Exits: []string{"nope"}, Transport: core}).Run(ctx); err == nil {
			t.Error("an unknown server is not named")
		}
	})
}

// File match_route_rpc.go — какое правило сработает для адреса (gRPC MatchRoute
// ядра, SPEC 139 §3.7 sing-box-lx): правило, действие, путь через группы и
// правила, которые решить не удалось. Соединения нет.
package services

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// ErrRouteMatchUnsupported — ядро не знает MatchRoute.
var ErrRouteMatchUnsupported = errors.New("core does not tell the rule of an address — update the core")

// RouteMatchQuery — соединение, о котором спрашивают.
type RouteMatchQuery struct {
	Target string // домен, адрес или URL
	Port   uint32
	UDP    bool
	// Protocol — что ядро увидело бы в первых пакетах ("quic", "tls"); "" — не
	// сказано, тогда у UDP имя для правил по домену неизвестно.
	Protocol string
	// AppDNS — сначала спросить DNS, как программа за TUN: без этого правила по
	// адресам не решаются.
	AppDNS      bool
	ProcessPath string
	SourceIP    string
}

// RouteRuleUnknown — правило, исход которого зависит от неизвестного.
type RouteRuleUnknown struct {
	Index  int
	Rule   string
	Reason string
}

// RouteMatch — ответ ядра.
type RouteMatch struct {
	// Error — неверный запрос (Index -1, Rule пуст) или почему ядро отказало бы
	// соединению на этом правиле. reject — не ошибка.
	Error string
	// Index — место в route.rules; -1 — ни одно правило не подошло.
	Index        int
	Rule         string
	Action       string
	Outbound     string
	Chain        []string // Outbound и путь через группы до узла
	RuleSet      string   // набор, по которому сработало правило
	RuleSets     []string // все наборы конфига с этой целью
	Addresses    []string
	DNSServer    string
	DNSRule      string
	DNSError     string
	NotEvaluated []RouteRuleUnknown
}

// RouteMatchSource — транспорт ядра, которое называет правило само.
type RouteMatchSource interface {
	MatchRoute(ctx context.Context, q RouteMatchQuery) (RouteMatch, error)
}

// MatchRouteRPC — вызов MatchRoute; нет его у ядра — ErrRouteMatchUnsupported.
func MatchRouteRPC(ctx context.Context, client daemonpb.StartedServiceClient, q RouteMatchQuery) (RouteMatch, error) {
	request := &daemonpb.MatchRouteRequest{Target: q.Target, Port: q.Port, AppDNS: q.AppDNS}
	if q.UDP {
		request.Network = "udp"
	}
	request.Protocol = q.Protocol
	if q.ProcessPath != "" || q.SourceIP != "" {
		request.Source = &daemonpb.ConnectionTestSource{ProcessPath: q.ProcessPath, SourceIP: q.SourceIP}
	}
	r, err := client.MatchRoute(ctx, request)
	if err != nil {
		if s, ok := status.FromError(err); ok {
			if s.Code() == codes.Unimplemented {
				return RouteMatch{}, ErrRouteMatchUnsupported
			}
			return RouteMatch{}, errors.New(s.Message())
		}
		return RouteMatch{}, err
	}
	out := RouteMatch{
		Error: r.GetError(), Index: int(r.GetRuleIndex()), Rule: r.GetRule(), Action: r.GetAction(),
		Outbound: r.GetOutbound(), Chain: r.GetChain(), RuleSet: r.GetRuleSet(), RuleSets: r.GetRuleSets(), Addresses: r.GetAddresses(),
		DNSServer: r.GetDnsServer(), DNSRule: r.GetDnsRule(), DNSError: r.GetDnsError(),
	}
	for _, n := range r.GetNotEvaluated() {
		out.NotEvaluated = append(out.NotEvaluated, RouteRuleUnknown{int(n.GetRuleIndex()), n.GetRule(), n.GetReason()})
	}
	return out, nil
}

// MatchRoute implements RouteMatchSource.
func (t *LxdRemoteTransport) MatchRoute(ctx context.Context, q RouteMatchQuery) (RouteMatch, error) {
	client, _, cancel, err := t.rpc()
	if err != nil {
		return RouteMatch{}, err
	}
	cancel()
	cctx, stop := context.WithTimeout(ctx, ConnectionTestTimeout)
	defer stop()
	return MatchRouteRPC(cctx, client, q)
}

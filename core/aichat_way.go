package core

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/traffic"
)

// aiChatWayTimeout — the core is on this computer; the request of the chat waits
// for the answer.
const aiChatWayTimeout = time.Second

// aiChatPort — the local port of the last connection of a request: by it the
// core tells this connection from the others, a pool gives each its own server.
type aiChatPort struct {
	mu   sync.Mutex
	port string
	past bool // the request goes past the VPN: there is nothing to ask the core about
}

type aiChatPortKey struct{}

func (p *aiChatPort) last() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.port
}

// goesPast — the request of this context goes directly, not by the local proxy.
func goesPast(ctx context.Context) {
	if p, ok := ctx.Value(aiChatPortKey{}).(*aiChatPort); ok {
		p.mu.Lock()
		p.past = true
		p.mu.Unlock()
	}
}

func (p *aiChatPort) isPast() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.past
}

// wayFinder — the way of the request from this local port; lost — no answer came.
// "" — not known.
type wayFinder func(port string, lost bool) (aichat.PathKind, *aichat.PathExit)

type dialFunc = func(ctx context.Context, network, address string) (net.Conn, error)

func aiChatDialer(dial dialFunc) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if p, ok := ctx.Value(aiChatPortKey{}).(*aiChatPort); ok && err == nil {
			if _, port, err := net.SplitHostPort(conn.LocalAddr().String()); err == nil {
				p.mu.Lock()
				p.port = port
				p.mu.Unlock()
			}
		}
		return conn, err
	}
}

// connectionsSource — a core that remembers closed connections too.
type connectionsSource interface {
	recentConnections(ctx context.Context) ([]traffic.ClashConn, error)
}

func (ac *AppController) aiChatConnections() ([]traffic.ClashConn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), aiChatWayTimeout)
	defer cancel()
	if src, ok := ac.Backend().(connectionsSource); ok {
		return src.recentConnections(ctx)
	}
	if ac.APIService == nil {
		return nil, nil
	}
	base, token, on := ac.APIService.GetClashAPIConfig()
	if !on || base == "" {
		return nil, nil
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	return traffic.FetchConnections(ctx, client, base, token)
}

// aiChatWay — by what a request to the address leaves the VPN, by the list of the
// connections the core has now. Not known: the VPN does not carry the request or
// the core does not name it.
func (ac *AppController) aiChatWay(address *url.URL) wayFinder {
	unknown := func(string, bool) (aichat.PathKind, *aichat.PathExit) { return "", nil }
	if ac.aiChatPath(address.String()) != aichat.PathVPN {
		return unknown
	}
	list, err := ac.aiChatConnections()
	if err != nil {
		debuglog.WarnLog("aichat: the way of a request: %T", err)
		return unknown
	}
	outbounds, err := config.OutboundsByTag(platform.GetConfigPath(ac.FileService.Layout.Data))
	if err != nil {
		debuglog.WarnLog("aichat: the way of a request: %v", err)
		return unknown
	}
	return func(port string, lost bool) (aichat.PathKind, *aichat.PathExit) {
		return wayOf(list, outbounds, port, lost)
	}
}

// wayOf — see aiChatWay. A port is used again: the newest connection counts.
func wayOf(list []traffic.ClashConn, outbounds map[string]config.OutboundInfo, port string, lost bool) (aichat.PathKind, *aichat.PathExit) {
	var found *traffic.ClashConn
	for i := range list {
		c := &list[i]
		if c.Metadata.SourcePort == port && c.Metadata.Network == "tcp" && len(c.Chains) > 0 && (found == nil || c.Start.After(found.Start)) {
			found = c
		}
	}
	if found == nil {
		return "", nil
	}
	chain := found.Chains // the server first, the Direction last
	if outbounds[chain[0]].Type == "direct" {
		return aichat.PathDirect, nil
	}
	exit := &aichat.PathExit{Server: chain[0]}
	if len(chain) > 1 {
		exit.Direction = chain[len(chain)-1]
	}
	for _, tag := range chain[1:] {
		group := outbounds[tag]
		if group.Pool > 0 && exit.Pool == 0 {
			exit.Pool = group.Pool
		}
		// Not chosen by the person: the core tries the next server in the same
		// connection by itself and keeps only the last one.
		if lost && group.Type != "selector" {
			exit.Server = ""
		}
	}
	return aichat.PathVPN, exit
}

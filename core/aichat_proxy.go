package core

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync/atomic"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// aiChatProxy — the proxy of the running core that a request of the chat to this
// address goes through; nil — none. With TUN the core takes the request by
// itself; without TUN programs reach the VPN through its local proxy, and so does
// the chat. A proxy of the environment comes first. This computer and the home
// network are reached directly: a model of the person may be there.
func (ac *AppController) aiChatProxy(address *url.URL) *url.URL {
	if proxy, err := http.ProxyFromEnvironment(&http.Request{URL: address}); err != nil || proxy != nil {
		return nil
	}
	if isHomeHost(address.Hostname()) || ac.RunningState == nil || !ac.RunningState.IsRunning() || ac.FileService == nil {
		return nil
	}
	path := platform.GetConfigPath(ac.FileService.Layout.Data)
	if tun, err := config.ConfigHasTun(path); err != nil || tun {
		return nil
	}
	proxy, err := config.LocalHTTPProxy(path)
	if err != nil {
		debuglog.WarnLog("aichat: the local proxy of the core: %v", err)
		return nil
	}
	return proxy
}

func (ac *AppController) hasAIChatProxy(address string) bool {
	u, err := url.Parse(address)
	return err == nil && ac.aiChatProxy(u) != nil
}

func isThisComputer(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback() || host == "localhost" || strings.HasSuffix(host, ".localhost")
}

func isHomeHost(host string) bool {
	host = strings.ToLower(host)
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan")
}

// aiChatRoundTripper sends a request through the local proxy of the core when
// there is one. The proxy not there — the request goes directly, as it did
// before. lastResort — it goes directly also when the proxy has no way to the
// address: the chat server must be reachable even through a dead VPN server.
type aiChatRoundTripper struct {
	direct     *http.Transport
	proxy      func(*url.URL) *url.URL
	lastResort bool
	// way — see aiChatWay; nil — nobody asks.
	way func(address *url.URL) wayFinder
}

type aiChatProxyKey struct{}

func newAIChatRoundTripper(direct *http.Transport, proxy func(*url.URL) *url.URL, lastResort bool) *aiChatRoundTripper {
	return &aiChatRoundTripper{direct: direct, proxy: proxy, lastResort: lastResort}
}

// aiChatProxied — the same transport with the proxy that comes with the request.
func aiChatProxied(direct *http.Transport) *http.Transport {
	t := direct.Clone()
	t.Proxy = func(r *http.Request) (*url.URL, error) {
		proxy, _ := r.Context().Value(aiChatProxyKey{}).(*url.URL)
		return proxy, nil
	}
	return t
}

func (t *aiChatRoundTripper) tellingWay(way func(*url.URL) wayFinder) *aiChatRoundTripper {
	t.way = way
	return t
}

// RoundTrip also tells the way of a request that is asked about, see
// aichat.Sent. The core is asked as soon as the request is sent: the connection
// ends with the answer, and a core forgets it at once.
func (t *aiChatRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	sent := aichat.SentOf(r.Context())
	if sent == nil || t.way == nil {
		resp, _, err := t.roundTrip(r)
		return resp, err
	}
	port := &aiChatPort{}
	var asked atomic.Bool
	early := make(chan wayFinder, 1)
	ctx := httptrace.WithClientTrace(context.WithValue(r.Context(), aiChatPortKey{}, port), &httptrace.ClientTrace{
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil && !port.isPast() && asked.CompareAndSwap(false, true) {
				go func() { early <- t.way(r.URL) }()
			}
		},
	})
	resp, past, err := t.roundTrip(r.WithContext(ctx))
	switch {
	case past:
		sent.Went(aichat.PathOutside, nil)
	case errors.Is(r.Context().Err(), context.Canceled): // nobody waits
	case err != nil || sent.Always || resp.StatusCode >= http.StatusBadRequest:
		var kind aichat.PathKind
		var exit *aichat.PathExit
		if asked.Load() {
			kind, exit = (<-early)(port.last(), err != nil)
		}
		if kind == "" && port.last() != "" { // not sent, or a core that remembers the closed ones
			kind, exit = t.way(r.URL)(port.last(), err != nil)
		}
		if kind != "" {
			sent.Went(kind, exit)
		}
	}
	return resp, err
}

// roundTrip — past: the local proxy did not take the request, it went directly.
func (t *aiChatRoundTripper) roundTrip(r *http.Request) (resp *http.Response, past bool, err error) {
	proxy := t.proxy(r.URL)
	if proxy == nil {
		resp, err = t.direct.RoundTrip(r)
		return resp, false, err
	}
	var sent atomic.Bool
	ctx := context.WithValue(r.Context(), aiChatProxyKey{}, proxy)
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }})
	first := r.Clone(ctx)
	if r.Body != nil && r.GetBody != nil {
		body, err := r.GetBody()
		if err != nil {
			return nil, false, err
		}
		first.Body = body
	}
	resp, err = aiChatProxied(t.direct).RoundTrip(first)
	if err == nil {
		return resp, false, nil
	}
	var op *net.OpError
	noProxy := errors.As(err, &op) && op.Op == "proxyconnect"
	// What has been sent is not sent twice.
	if sent.Load() || r.Context().Err() != nil || !noProxy && !t.lastResort || r.Body != nil && r.GetBody == nil {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, false, err
	}
	debuglog.WarnLog("aichat: %s through the local proxy of the core: %v; directly now", r.URL.Host, err)
	goesPast(r.Context())
	resp, err = t.direct.RoundTrip(r)
	return resp, true, err
}

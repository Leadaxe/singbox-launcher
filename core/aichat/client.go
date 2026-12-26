package aichat

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"singbox-launcher/internal/debuglog"
)

// builtinAddress — the address of the chat server and of the relay; the same
// file as in L×Box.
//
//go:embed ai_chat.json
var builtinAddress []byte

// addressURL — the fresh address: the server moves without a release.
const addressURL = "https://raw.githubusercontent.com/Leadaxe/LxBox/main/app/assets/ai_chat.json"

// address — the direct way to the server and the relay on Google.
type address struct {
	Server string `json:"server"`
	Relay  string `json:"relay"`
}

const (
	pathActivate   = "/v1/activate"
	pathChat       = "/v1/chat"
	pathDeactivate = "/v1/deactivate"
	pathHealth     = "/health"

	shortTimeout   = 30 * time.Second
	addressTimeout = 10 * time.Second
	pingTimeout    = 8 * time.Second
	// directGrace — how long the direct way is waited for when the relay has
	// already answered a probe.
	directGrace = 2 * time.Second

	maxReplyBytes    = 16 << 20
	maxRelayRedirect = 5
)

// route — how a conversation reaches the server. Guarded by the mutex of the
// controller.
type route struct {
	// relay — an answer came through the relay: the conversation stays on it to
	// its end, after a restart too. Only a new conversation tries the direct way.
	relay bool
}

// chatClient sends requests to the chat server. A nil reply means there is no
// connection.
type chatClient struct {
	http      *http.Client
	userAgent string

	// otherWayAfter — a step without an answer for so long goes through the relay
	// too, the first request is not dropped. The server does not count a repeat
	// as new: it waits for the first one and gives the same answer.
	otherWayAfter time.Duration
	// stepLimit — the time of a step by whatever ways and with all its repeats.
	// The answer is not lost: a repeat of the step returns it.
	stepLimit time.Duration
	// relayRetries — the relay was cut and there is no other way: in how long it
	// is asked again.
	relayRetries []time.Duration

	mu sync.Mutex
	// regionBlocked — the server does not serve this country directly: that it is
	// alive promises nothing then.
	regionBlocked bool
}

// newChatClient — transport nil means the default one.
func newChatClient(transport http.RoundTripper, version string) *chatClient {
	return &chatClient{
		http: &http.Client{
			Transport: transport,
			// A redirect would carry the token and the text to a foreign address;
			// only the relay is followed, by hand.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		userAgent:     "singbox-launcher/" + version,
		otherWayAfter: 60 * time.Second,
		stepLimit:     150 * time.Second,
		relayRetries:  []time.Duration{2 * time.Second, 5 * time.Second},
	}
}

func defaultAddress() address {
	var a address
	if err := json.Unmarshal(builtinAddress, &a); err != nil {
		debuglog.ErrorLog("aichat: built-in address: %v", err)
	}
	return a
}

// activate — no code: the chat is turned on with an own model.
func (c *chatClient) activate(at address, code, token string, app appInfo, relayFirst bool) *reply {
	body := map[string]any{"v": protocolVersion, "token": token, "app": app}
	if code == "" {
		body["own_model"] = true
	} else {
		body["code"] = code
	}
	return c.send(at, pathActivate, marshalText(body), "", relayFirst)
}

func (c *chatClient) deactivate(at address, token string, relayFirst bool) *reply {
	return c.send(at, pathDeactivate, []byte("{}"), token, relayFirst)
}

// send — a short request outside a conversation. It goes the direct way first;
// the relay — if the request did not get through or the server does not serve
// the country it came from. Other errors of the server are final: the other way
// would give the same.
func (c *chatClient) send(at address, path string, body []byte, token string, relayFirst bool) *reply {
	return c.sendWithin(at, path, body, token, relayFirst, shortTimeout, shortTimeout)
}

// sendWithin — direct and relay: how long each way is waited for.
func (c *chatClient) sendWithin(at address, path string, body []byte, token string, relayFirst bool, direct, relay time.Duration) *reply {
	var last *reply
	for _, viaRelay := range []bool{relayFirst, !relayFirst} {
		limit := direct
		if viaRelay {
			if at.Relay == "" {
				continue
			}
			limit = relay
		}
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		r := c.once(ctx, at, viaRelay, path, body, token)
		cancel()
		if r != nil && r.errorCode != errRegion {
			return r
		}
		if r != nil {
			last = r
		}
	}
	return last
}

// chat sends a step of a conversation. The relay is asked at once when the
// direct way did not get through, or after otherWayAfter when it is silent. The
// first answer wins, a refusal too; the other request is cut, nobody reads its
// late answer. onRelay — see route: both requests go through the relay then.
// limit — what is left of the time of the step; repeated — the caller repeats a
// cut by itself. viaRelay — the relay gave the answer. The end of parent drops
// the step at once.
func (c *chatClient) chat(parent context.Context, at address, token string, body []byte, onRelay bool, limit time.Duration, repeated bool) (r *reply, viaRelay bool) {
	began := time.Now()
	defer func() {
		way := "no answer"
		switch {
		case r != nil && viaRelay:
			way = "answered through the relay"
		case r != nil:
			way = "answered"
		}
		debuglog.InfoLog("aichat: step of %d KB: %s, waited for the server %d ms", len(body)>>10, way, time.Since(began).Milliseconds())
	}()
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	type answer struct {
		r     *reply
		relay bool
	}
	// Room for all of them: a late one does not hold its goroutine.
	answers := make(chan answer, 3+len(c.relayRetries))
	waiting := 0
	ask := func(relay bool, after time.Duration) {
		waiting++
		go func() {
			select {
			case <-ctx.Done():
				answers <- answer{nil, relay}
			case <-time.After(after):
				answers <- answer{c.once(ctx, at, relay, pathChat, body, token), relay}
			}
		}()
	}
	onRelay = onRelay && at.Relay != ""
	ask(onRelay, 0)
	var silence <-chan time.Time
	if at.Relay != "" {
		timer := time.NewTimer(c.otherWayAfter)
		defer timer.Stop()
		silence = timer.C
	}
	var region *reply // the refusal by country
	relayAsked, relayRefused, retries := onRelay, false, 0
	for {
		var a answer
		select {
		case <-ctx.Done():
			return nil, false
		case <-silence:
			debuglog.InfoLog("aichat: %s: no answer in %s, asking through the relay too", pathChat, c.otherWayAfter)
			silence, relayAsked = nil, true
			ask(true, 0)
			continue
		case a = <-answers:
			waiting--
		}
		if a.r != nil && a.r.errorCode != errRegion {
			return a.r, a.relay
		}
		if a.r != nil {
			region, relayRefused = a.r, relayRefused || a.relay
		}
		switch {
		case ctx.Err() != nil:
			return nil, false
		case !relayAsked && at.Relay != "":
			silence, relayAsked = nil, true
			ask(true, 0)
		case waiting > 0:
		case relayRefused || !relayAsked || !onRelay && region == nil:
			return region, false
		case onRelay && repeated:
			return nil, false
		case retries == len(c.relayRetries):
			return region, false
		default:
			// The relay is the only way left; one cut happens on a change of the
			// exit of the VPN.
			ask(true, c.relayRetries[retries])
			retries++
		}
	}
}

// once — one request by one way.
func (c *chatClient) once(ctx context.Context, at address, relay bool, path string, body []byte, token string) *reply {
	if relay {
		return c.viaRelayOnce(ctx, at.Relay, path, body, token)
	}
	r := c.direct(ctx, at.Server, path, body, token)
	if r != nil {
		c.mu.Lock()
		c.regionBlocked = r.errorCode == errRegion && !r.region
		c.mu.Unlock()
	}
	return r
}

func (c *chatClient) direct(ctx context.Context, server, path string, body []byte, token string) *reply {
	began := time.Now()
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	status, _, answer, err := c.do(ctx, http.MethodPost, server+path, body, header)
	if err != nil {
		debuglog.WarnLog("aichat: server %s: no answer (%s), %d ms", path, errKind(err), time.Since(began).Milliseconds())
		return nil
	}
	r, ok := parseReply(answer)
	debuglog.InfoLog("aichat: server %s -> %d%s, %d ms", path, status, codeSuffix(r), time.Since(began).Milliseconds())
	if !ok {
		return nil
	}
	return r
}

// viaRelayOnce — the same request through the relay: the token travels in the
// body, the status of the server in `status`. Google gives the answer by a
// redirect.
func (c *chatClient) viaRelayOnce(ctx context.Context, relay, path string, body []byte, token string) *reply {
	began := time.Now()
	envelope := map[string]any{"path": path, "body": json.RawMessage(body)}
	if token != "" {
		envelope["token"] = token
	}
	status, location, answer, err := c.do(ctx, http.MethodPost, relay, marshalText(envelope), http.Header{})
	from := relay
	for i := 0; err == nil && status >= 300 && status < 400 && location != ""; i++ {
		var base, next *url.URL
		if base, err = url.Parse(from); err == nil {
			next, err = base.Parse(location)
		}
		if err == nil && (next.Scheme != "https" || i >= maxRelayRedirect) {
			err = errors.New("bad redirect")
		}
		if err == nil {
			from = next.String()
			status, location, answer, err = c.do(ctx, http.MethodGet, from, nil, http.Header{})
		}
	}
	if err != nil {
		debuglog.WarnLog("aichat: relay %s: no answer (%s), %d ms", path, errKind(err), time.Since(began).Milliseconds())
		return nil
	}
	var wrapped struct {
		Status json.RawMessage `json:"status"`
		Body   json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(answer, &wrapped); err != nil {
		debuglog.WarnLog("aichat: relay %s: not an answer of the relay (HTTP %d)", path, status)
		return nil
	}
	r, ok := parseReply(wrapped.Body)
	debuglog.InfoLog("aichat: relay %s -> %s%s, %d ms", path, wrapped.Status, codeSuffix(r), time.Since(began).Milliseconds())
	if !ok {
		return nil
	}
	return r
}

// ping — will the next step reach the assistant: both ways at once, without the
// model. onRelay — see route: the direct way does not matter.
func (c *chatClient) ping(at address, onRelay bool) bool {
	c.mu.Lock()
	ways := []string{at.Server + pathHealth, at.Relay}
	if (onRelay || c.regionBlocked) && at.Relay != "" {
		ways = ways[1:]
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	answers, tried := make(chan bool, len(ways)), 0
	for _, way := range ways {
		if way != "" {
			tried++
			go func(way string) { answers <- c.alive(ctx, way) }(way)
		}
	}
	ok := false
	for i := 0; i < tried && !ok; i++ {
		ok = <-answers
	}
	debuglog.InfoLog("aichat: ping -> %v", ok)
	return ok
}

// probeAnswer — which way to the server answered and how soon.
type probeAnswer struct {
	ok     bool
	backup bool   // only the relay
	url    string // nobody answered — the direct one
	took   time.Duration
	sent   *Sent
}

// probe — the same for the eyes of the person: the direct way is shown when it
// answers, even if the relay was quicker.
func (c *chatClient) probe(at address) probeAnswer {
	c.mu.Lock()
	blocked := c.regionBlocked && at.Relay != ""
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	began := time.Now()
	ctxDirect, sentDirect := withSent(ctx, true)
	ctxRelay, sentRelay := withSent(ctx, true)
	try := func(ctx context.Context, target string, skip bool) <-chan time.Duration { // 0 — no answer
		out := make(chan time.Duration, 1)
		if skip {
			out <- 0
			return out
		}
		go func() {
			if c.alive(ctx, target) {
				// 0 means "no answer", and a coarse clock (Windows) gives 0 for a
				// quick one.
				took := time.Since(began)
				if took <= 0 {
					took = 1
				}
				out <- took
			} else {
				out <- 0
			}
		}()
		return out
	}
	directURL := at.Server + pathHealth
	direct, relay := try(ctxDirect, directURL, blocked), try(ctxRelay, at.Relay, at.Relay == "")
	var spare time.Duration
	var grace <-chan time.Time
	for direct != nil || relay != nil {
		select {
		case took := <-direct:
			if direct = nil; took > 0 {
				return probeAnswer{ok: true, url: directURL, took: took, sent: sentDirect}
			}
			if spare > 0 {
				relay = nil
			}
		case spare = <-relay:
			if relay = nil; spare > 0 {
				grace = time.After(directGrace)
			}
		case <-grace:
			direct = nil
		}
	}
	if spare > 0 {
		return probeAnswer{ok: true, backup: true, url: at.Relay, took: spare, sent: sentRelay}
	}
	return probeAnswer{url: directURL, took: time.Since(began), sent: sentDirect}
}

// alive — a sign-in page of a network or a stub of the provider is not an
// answer.
func (c *chatClient) alive(ctx context.Context, target string) bool {
	status, location, body, err := c.do(ctx, http.MethodGet, target, nil, http.Header{})
	for i := 0; err == nil && status >= 300 && status < 400 && location != "" && i < maxRelayRedirect; i++ {
		if !strings.HasPrefix(location, "https://") {
			return false
		}
		status, location, body, err = c.do(ctx, http.MethodGet, location, nil, http.Header{})
	}
	var answer struct {
		OK bool `json:"ok"`
	}
	return err == nil && json.Unmarshal(body, &answer) == nil && answer.OK
}

func (c *chatClient) do(ctx context.Context, method, target string, body []byte, header http.Header) (status int, location string, answer []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return 0, "", nil, err
	}
	req.Header = header
	req.Header.Set("User-Agent", c.userAgent)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err = io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	return resp.StatusCode, resp.Header.Get("Location"), answer, err
}

// fetchAddress — fresh addresses from GitHub; an empty field — not given.
func (c *chatClient) fetchAddress() address {
	ctx, cancel := context.WithTimeout(context.Background(), addressTimeout)
	defer cancel()
	status, _, body, err := c.do(ctx, http.MethodGet, addressURL, nil, http.Header{})
	if err != nil || status != http.StatusOK {
		debuglog.DebugLog("aichat: no fresh address (HTTP %d, %s)", status, errKind(err))
		return address{}
	}
	var a address
	if err := json.Unmarshal(body, &a); err != nil {
		return address{}
	}
	return address{Server: httpsOnly(a.Server), Relay: httpsOnly(a.Relay)}
}

func httpsOnly(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return strings.TrimRight(s, "/")
}

func codeSuffix(r *reply) string {
	if r == nil || r.errorCode == "" {
		return ""
	}
	return " " + r.errorCode
}

// errKind — the cause without the URL: the address of the relay is long and the
// redirect carries a one-time key.
func errKind(err error) string {
	if err == nil {
		return "ok"
	}
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return fmt.Sprintf("%T: %v", err, err)
}

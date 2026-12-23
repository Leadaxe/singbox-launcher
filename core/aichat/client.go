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

	// The model thinks for long and the protocol has no stream.
	chatTimeout = 5 * time.Minute
	// A direct connection that opened and went silent is a reason to go through
	// the relay. The answer is not lost: a repeat of the step returns it.
	directChatTimeout = 90 * time.Second
	// The direct way has answered in this conversation: a long step is the work
	// of the model, not a block.
	provenDirectChatTimeout = 150 * time.Second
	shortTimeout            = 30 * time.Second
	addressTimeout          = 10 * time.Second
	pingTimeout             = 8 * time.Second
	// directGrace — how long the direct way is waited for when the relay has
	// already answered a probe.
	directGrace = 2 * time.Second

	maxReplyBytes    = 16 << 20
	maxRelayRedirect = 5
)

// chatClient sends requests to the chat server. A nil reply means there is no
// connection.
type chatClient struct {
	http      *http.Client
	userAgent string

	mu sync.Mutex
	// viaRelay — the direct way did not get through and the relay answered: the
	// conversation stays on it.
	viaRelay bool
	// directWorks — the direct way has answered in this conversation.
	directWorks bool
	// directCuts — cuts of the direct way in a row. One happens on a restart of
	// the VPN: if the way worked before, the relay takes over from the second.
	directCuts int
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
		userAgent: "singbox-launcher/" + version,
	}
}

func defaultAddress() address {
	var a address
	if err := json.Unmarshal(builtinAddress, &a); err != nil {
		debuglog.ErrorLog("aichat: built-in address: %v", err)
	}
	return a
}

// preferDirect — a new conversation tries the direct way again.
func (c *chatClient) preferDirect() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.viaRelay, c.directWorks, c.directCuts = false, false, 0
}

// activate — no code: the chat is turned on with an own model.
func (c *chatClient) activate(at address, code, token string, app appInfo) *reply {
	body := map[string]any{"v": protocolVersion, "token": token, "app": app}
	if code == "" {
		body["own_model"] = true
	} else {
		body["code"] = code
	}
	return c.send(at, pathActivate, marshalText(body), "", shortTimeout, shortTimeout)
}

func (c *chatClient) deactivate(at address, token string) *reply {
	return c.send(at, pathDeactivate, []byte("{}"), token, shortTimeout, shortTimeout)
}

func (c *chatClient) chat(at address, token string, body []byte) *reply {
	direct := directChatTimeout
	c.mu.Lock()
	if c.directWorks {
		direct = provenDirectChatTimeout
	}
	c.mu.Unlock()
	return c.send(at, pathChat, body, token, chatTimeout, direct)
}

// send goes the direct way first; the relay — if the request did not get
// through or the server does not serve the country it came from. Other errors
// of the server are final: the other way would give the same.
func (c *chatClient) send(at address, path string, body []byte, token string, timeout, directTimeout time.Duration) *reply {
	c.mu.Lock()
	order := []bool{false, true}
	if c.viaRelay {
		order = []bool{true, false}
	}
	c.mu.Unlock()
	var last *reply
	for _, relay := range order {
		if relay && at.Relay == "" {
			continue
		}
		var r *reply
		if relay {
			r = c.viaRelayOnce(at.Relay, path, body, token, timeout)
		} else {
			r = c.direct(at.Server, path, body, token, directTimeout)
		}
		c.mu.Lock()
		if !relay {
			if r == nil {
				c.directCuts++
			} else {
				c.regionBlocked = r.errorCode == errRegion
				c.directCuts = 0
				c.directWorks = true
			}
		}
		if r != nil && r.errorCode != errRegion {
			// last — the answer "the country is not served": no use to try direct.
			c.viaRelay = relay && (!c.directWorks || c.directCuts != 1 || last != nil)
			c.mu.Unlock()
			return r
		}
		c.mu.Unlock()
		if r != nil {
			last = r
		}
	}
	return last
}

func (c *chatClient) direct(server, path string, body []byte, token string, timeout time.Duration) *reply {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	status, _, answer, err := c.do(ctx, http.MethodPost, server+path, body, header)
	if err != nil {
		debuglog.WarnLog("aichat: server %s: no answer (%s)", path, errKind(err))
		return nil
	}
	r, ok := parseReply(answer)
	debuglog.InfoLog("aichat: server %s -> %d%s", path, status, codeSuffix(r))
	if !ok {
		return nil
	}
	return r
}

// viaRelayOnce — the same request through the relay: the token travels in the
// body, the status of the server in `status`. Google gives the answer by a
// redirect.
func (c *chatClient) viaRelayOnce(relay, path string, body []byte, token string, timeout time.Duration) *reply {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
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
		debuglog.WarnLog("aichat: relay %s: no answer (%s)", path, errKind(err))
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
	debuglog.InfoLog("aichat: relay %s -> %s%s", path, wrapped.Status, codeSuffix(r))
	if !ok {
		return nil
	}
	return r
}

// ping — will the next step reach the assistant: both ways at once, without the
// model.
func (c *chatClient) ping(at address) bool {
	c.mu.Lock()
	ways := []string{at.Server + pathHealth, at.Relay}
	if c.regionBlocked && at.Relay != "" {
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
	try := func(target string, skip bool) <-chan time.Duration { // 0 — no answer
		out := make(chan time.Duration, 1)
		if skip {
			out <- 0
			return out
		}
		go func() {
			if c.alive(ctx, target) {
				out <- time.Since(began)
			} else {
				out <- 0
			}
		}()
		return out
	}
	directURL := at.Server + pathHealth
	direct, relay := try(directURL, blocked), try(at.Relay, at.Relay == "")
	var spare time.Duration
	var grace <-chan time.Time
	for direct != nil || relay != nil {
		select {
		case took := <-direct:
			if direct = nil; took > 0 {
				return probeAnswer{ok: true, url: directURL, took: took}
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
		return probeAnswer{ok: true, backup: true, url: at.Relay, took: spare}
	}
	return probeAnswer{url: directURL, took: time.Since(began)}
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

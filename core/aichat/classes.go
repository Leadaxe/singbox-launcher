package aichat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"singbox-launcher/core/ownaccess"
	"strings"
)

// LocalAPI — the local API of the launcher as the chat sees it.
type LocalAPI interface {
	// Call runs a call through the same handlers as the Debug API, without the
	// network and the token.
	Call(ctx context.Context, method, path string, body []byte) (status int, contentType string, resp []byte)
	// Help — the API description of this build: one record per method, with a
	// class.
	Help() []Route
}

// Route — one method of one path of the Debug API.
type Route struct {
	Method      string          `json:"method"`
	Path        string          `json:"path"`
	Class       string          `json:"class"`
	Description string          `json:"description"`
	Params      json.RawMessage `json:"params,omitempty"`
	Body        json.RawMessage `json:"body,omitempty"`
}

// CallClass — what a call may do: a read runs at once, a change waits for a
// card, a dangerous one waits for a red card whatever the permissions are.
type CallClass string

const (
	ClassRead      CallClass = "read"
	ClassChange    CallClass = "change"
	ClassDangerous CallClass = "dangerous"
)

func (c CallClass) rank() int {
	switch c {
	case ClassRead:
		return 0
	case ClassChange:
		return 1
	}
	return 2
}

// chatPrefix — control of the chat itself: not shown to the assistant and not
// run for it.
const chatPrefix = "aichat"

func isChatPath(p string) bool {
	s := segments(p)
	return len(s) > 0 && strings.EqualFold(s[0], chatPrefix)
}

func segments(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// classifier answers what a call may do from the API description. The launcher
// decides, not the model.
type classifier struct{ routes []Route }

func newClassifier(api LocalAPI) *classifier {
	c := &classifier{}
	for _, r := range api.Help() {
		if isChatPath(r.Path) {
			continue
		}
		r.Class = string(routeClass(r))
		c.routes = append(c.routes, r)
	}
	return c
}

// routeClass — a record without a class is dangerous; a deletion is dangerous
// whatever the record says.
func routeClass(r Route) CallClass {
	switch class := CallClass(r.Class); {
	case r.Method == http.MethodDelete:
		return ClassDangerous
	case class == ClassRead || class == ClassChange:
		return class
	case class == "" && r.Method == http.MethodGet:
		return ClassRead
	}
	return ClassDangerous
}

// matchRoute — does the path fit the pattern with {name} places; the number of
// parts matched literally, or -1. A literal part beats a place. A pattern with
// a slash at the end takes one more part.
func matchRoute(pattern string, parts []string) int {
	pp := segments(pattern)
	if strings.HasSuffix(pattern, "/") && len(pp) > 0 && len(parts) == len(pp)+1 {
		pp = append(pp, "{}")
	}
	if len(pp) != len(parts) {
		return -1
	}
	literal := 0
	for i, p := range pp {
		if strings.HasPrefix(p, "{") {
			continue
		}
		if p != parts[i] {
			return -1
		}
		literal++
	}
	return literal
}

// lookup — the class of a call and whether the path is served, but not with
// this method.
func (c *classifier) lookup(method string, parts []string) (class CallClass, wrongMethod bool) {
	best, bestAny := -1, -1
	for _, r := range c.routes {
		score := matchRoute(r.Path, parts)
		if score < 0 {
			continue
		}
		if score > bestAny {
			bestAny = score
		}
		if r.Method == method && score > best {
			best, class = score, CallClass(r.Class)
		}
	}
	if best >= 0 && best == bestAny {
		return class, false
	}
	if bestAny >= 0 {
		return ClassDangerous, true
	}
	// Not in the description: a GET will be answered 404, the rest is judged as
	// the worst.
	if method == http.MethodGet {
		return ClassRead, false
	}
	return ClassDangerous, false
}

// classify — the class of a call. escaped — the path as written, without the
// query. A slash written as %2F is read both ways, the worse one counts:
// routers differ in how they take it.
func (c *classifier) classify(method, escaped string) (class CallClass, wrongMethod bool) {
	var asWritten []string
	for _, s := range segments(escaped) {
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
		asWritten = append(asWritten, s)
	}
	class, wrongMethod = c.lookup(method, asWritten)
	if decoded, err := url.PathUnescape(escaped); err == nil {
		k, w := c.lookup(method, segments(decoded))
		if k.rank() > class.rank() {
			class = k
		}
		wrongMethod = wrongMethod || w
	}
	return class, wrongMethod
}

// Call — a call from a batch of the model. API — the path with its query; keys
// in it and in Body are labels.
type Call struct {
	Label  string `json:"label"` // the caption written by the model
	Method string `json:"method"`
	API    string `json:"api"`
	Body   any    `json:"body,omitempty"`

	class       CallClass
	wrongMethod bool
	// opens — what the call opens on this computer (own_only of the contract).
	opens []ownaccess.Kind
}

func (c *classifier) newCall(v any) Call {
	m, _ := v.(map[string]any)
	method, _ := m["method"].(string)
	api, _ := m["api"].(string)
	label, _ := m["label"].(string)
	out := Call{
		Label:  strings.TrimSpace(label),
		Method: strings.ToUpper(strings.TrimSpace(method)),
		API:    plusInNames(strings.TrimSpace(api)),
		Body:   m["body"],
	}
	if out.Method == "" || out.API == "" {
		out.Method, out.API = "?", "/"
	}
	return c.classified(out)
}

// plusInNames — a query where spaces are written as spaces or %20 has "+" as a
// character of a name ("Alpha + Beta"), and a server would read it as a space.
// With no such space in the query "+" stays: there it may be the space itself.
func plusInNames(api string) string {
	i := strings.IndexByte(api, '?')
	if i < 0 || !(strings.Contains(api[i:], " ") || strings.Contains(api[i:], "%20")) {
		return api
	}
	return api[:i] + strings.ReplaceAll(api[i:], "+", "%2B")
}

func (c *classifier) classified(call Call) Call {
	call.class, call.wrongMethod = c.classify(call.Method, call.escapedPath())
	return call
}

// guarded — a change that opens this computer is dangerous whatever its route:
// it is always asked about. Labels are put back first, a link may hide it.
func guarded(call Call, labels *secretLabels) Call {
	if call.class == ClassRead {
		return call
	}
	body, err := labels.restoreBody(call.Body)
	if err != nil {
		body = call.Body
	}
	api := call.API
	if plain, err := url.QueryUnescape(api); err == nil {
		api = plain
	}
	if call.opens = ownaccess.Find([]any{body, api}); len(call.opens) > 0 {
		call.class = ClassDangerous
	}
	return call
}

func (c Call) escapedPath() string {
	p := c.API
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	return p
}

// path — decoded, without the query: for the kinds of data and the log.
func (c Call) path() string {
	p := c.escapedPath()
	if u, err := url.PathUnescape(p); err == nil {
		return u
	}
	return p
}

// problem — why the call cannot run as written; empty — it can.
func (c Call) problem() string {
	switch c.Method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return "unknown method: " + c.Method
	}
	u, err := url.Parse(c.API)
	if err != nil {
		return "bad path"
	}
	if _, err := url.ParseQuery(u.RawQuery); err != nil {
		return "bad query"
	}
	if u.Scheme != "" || u.Host != "" || !strings.HasPrefix(c.API, "/") || strings.HasPrefix(c.API, "//") {
		return `path must start with "/", without host`
	}
	// `..`, `.` and empty parts would be judged by one path and served by another.
	if p := strings.TrimSuffix(u.Path, "/"); p != "" && path.Clean(p) != p {
		return "path must not contain empty parts, . or .."
	}
	return ""
}

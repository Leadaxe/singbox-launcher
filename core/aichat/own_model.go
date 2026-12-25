package aichat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"singbox-launcher/internal/debuglog"
)

// The own model: the person's key of a service in place of a promo code. The
// chat server writes the requests to the model, the launcher sends them with
// the key, which never goes to the server.

var levelsUp = []Level{LevelLow, LevelMedium, LevelHigh}

// OwnLevel — a level and its models in the order they are asked.
type OwnLevel struct {
	Level  Level    `json:"level"`
	Models []string `json:"models"`
}

// levels — what the person chooses from, Low first: the levels with models.
func (o ownModel) levels() []OwnLevel {
	var out []OwnLevel
	for _, l := range levelsUp {
		if m := o.models(l); len(m) > 0 {
			out = append(out, OwnLevel{l, append([]string(nil), m...)})
		}
	}
	return out
}

func validOwnLevel(l Level) Level {
	if l == LevelMedium || l == LevelHigh {
		return l
	}
	return LevelLow
}

// nearestLevel — the chosen level or, when it has no models, the nearest one
// below.
func (o ownModel) nearestLevel() Level {
	out := LevelLow
	for _, x := range levelsUp {
		if len(o.models(x)) > 0 {
			out = x
		}
		if x == o.Level {
			break
		}
	}
	return out
}

// queue — whom to ask in turn: from the chosen level down to the end.
func (o ownModel) queue() []string {
	var out []string
	seen, from, on := map[string]bool{}, o.nearestLevel(), false
	for i := len(levelsUp) - 1; i >= 0; i-- {
		on = on || levelsUp[i] == from
		if !on {
			continue
		}
		for _, m := range o.models(levelsUp[i]) {
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	return out
}

// all — every model of the service, from Low up.
func (o ownModel) all() []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range levelsUp {
		for _, m := range o.models(l) {
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	return out
}

// forServer — what the chat server is told, the same for a whole step: neither
// the key nor the address. With "Go through the L×Box server" on it asks the
// service itself and gets the key with every request: it does not keep it.
func (o ownModel) forServer() map[string]any {
	queue := o.queue()
	out := map[string]any{"model": queue[0], "auto": true}
	if o.serverAsks() {
		s, _ := o.onServer()
		out["via"], out["service"], out["models"], out["key"] = "server", s.ID, queue, o.Key
	}
	return out
}

var modelPathRe = regexp.MustCompile(`^[\w-][\w.-]*(/[\w-][\w.-]*)*$`)

// endpoint — where a request goes: the address is of the same record as the key
// and never of an answer of the server. "" when the path is not a plain relative
// one: a full address or `..` would take the key to a foreign place.
func (o ownModel) endpoint(path any) string {
	p, _ := path.(string)
	if !modelPathRe.MatchString(p) || strings.Contains(p, "..") {
		return ""
	}
	if o.base() == "" {
		return ""
	}
	return o.base() + "/" + p
}

// hideKey — a text without the key. parts — without its pieces too: a refusal
// may quote the beginning or the end of the key.
func hideKey(text, key string, parts bool) string {
	if len(key) < minPlainLength {
		return text
	}
	for _, s := range spellings(key) {
		text = strings.ReplaceAll(text, s, hiddenKey)
	}
	if !parts {
		return text
	}
	pieces := map[string]bool{}
	for i := 0; i+minPlainLength <= len(key); i++ {
		pieces[key[i:i+minPlainLength]] = true
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		end := i
		for end+minPlainLength <= len(text) && pieces[text[end:end+minPlainLength]] {
			end++
		}
		if end > i {
			b.WriteString(hiddenKey)
			i = end + minPlainLength - 1
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

const hiddenKey = "***"

// ─── the requests to the model ───

// modelQueue — how far the queue of the models has gone: within the answer to
// one message the model that answered goes on, those that refused are not asked
// again.
type modelQueue struct {
	mu sync.Mutex
	at int
	// stopped — the key is not accepted or there is no connection: no use to ask
	// others, for the request beside this one either.
	stopped bool
}

func (q *modelQueue) place(models int) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.at >= models {
		return models - 1
	}
	return q.at
}

// pass — the model i refused; the next one to ask, false — there is none.
func (q *modelQueue) pass(i, models int) (int, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return 0, false
	}
	if q.at <= i {
		q.at = i + 1
	}
	return q.at, q.at < models
}

func (q *modelQueue) stop() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.stopped = true
}

const (
	// modelSilence — how long a silent model is waited for when there is another
	// one after it.
	modelSilence      = 45 * time.Second
	modelTimeout      = 120 * time.Second
	maxModelTimeout   = 5 * time.Minute
	modelRequestLabel = "aichat: model"
)

// modelCaller sends the requests of the chat server to the provider.
type modelCaller struct {
	http      *http.Client
	userAgent string
	// used — a request reached the provider: the model, its tokens (0 — not
	// said) and the conversation it was made for.
	used func(model string, tokens int, conversation string)
	// checking — the way of every request is shown.
	checking bool

	mu   sync.Mutex
	ctx  context.Context
	stop context.CancelFunc
}

func newModelCaller(transport http.RoundTripper, version string, used func(string, int, string)) *modelCaller {
	m := &modelCaller{
		http: &http.Client{
			Transport: transport,
			// The key goes to its own address only.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		userAgent: "singbox-launcher/" + version,
		used:      used,
	}
	m.ctx, m.stop = context.WithCancel(context.Background())
	return m
}

// cancel drops what has begun: nobody needs the answer any more.
func (m *modelCaller) cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stop()
	m.ctx, m.stop = context.WithCancel(context.Background())
}

func (m *modelCaller) context() context.Context {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ctx
}

// modelAnswer — a record for `model_results`.
type modelAnswer struct {
	event map[string]any
	ok    bool
	// another — another model may answer.
	another bool
	// noConnection — the provider was not reached at all.
	noConnection bool
	// words — why the service refused, without the key: the chat server does not
	// give them back when it takes the refusal for a bad key.
	words string
	took  time.Duration
	// model — whom it was asked of. place — the service refused by country.
	model string
	place bool
	sent  *Sent
}

// ask does a request of the server. A model that refused gives way to the next
// one, only the name in the request changes and what is of Gemini alone, see
// bodyFor; a refusal is when all refused.
func (m *modelCaller) ask(own ownModel, request map[string]any, q *modelQueue, retry bool, conversation string) modelAnswer {
	ctx, models := m.context(), own.queue()
	source, _ := request["body"].(map[string]any)
	for i := q.place(len(models)); ; {
		a := m.askOne(ctx, own, request, bodyFor(models[i], source), models[i], i == len(models)-1, retry, conversation)
		if !a.ok && !a.another {
			q.stop()
		}
		if a.ok || !a.another || ctx.Err() != nil {
			return a
		}
		next, more := q.pass(i, len(models))
		if !more {
			return a
		}
		debuglog.InfoLog("%s %s refused (%v), next: %s", modelRequestLabel, models[i], a.event["status"], models[next])
		i = next
	}
}

// bodyFor — the request for a model. Two fields are of Gemini alone, another
// service may refuse them: reasoning_effort and extra_content of the calls in
// the messages, without which Gemini refuses. source stays whole: the next model
// of the queue may be a Gemini.
func bodyFor(model string, source map[string]any) map[string]any {
	body := copyWithout(source, "")
	body["model"] = model
	if strings.HasPrefix(model, "gemini-") {
		return body
	}
	delete(body, "reasoning_effort")
	messages, ok := body["messages"].([]any)
	if !ok {
		return body
	}
	list := append([]any(nil), messages...)
	for i, m := range list {
		message, _ := m.(map[string]any)
		calls, ok := message["tool_calls"].([]any)
		if !ok {
			continue
		}
		clean := append([]any(nil), calls...)
		for j, c := range clean {
			if call, ok := c.(map[string]any); ok {
				clean[j] = copyWithout(call, "extra_content")
			}
		}
		message = copyWithout(message, "")
		message["tool_calls"] = clean
		list[i] = message
	}
	body["messages"] = list
	return body
}

func copyWithout(m map[string]any, field string) map[string]any {
	out := make(map[string]any, len(m)+1)
	for k, v := range m {
		if k != field {
			out[k] = v
		}
	}
	return out
}

// aboutKeyRe — the signs the chat server goes by too.
var aboutKeyRe = regexp.MustCompile(`(?i)UNAUTHENTICATED|API_KEY_INVALID|\b(api|auth)[ _-]?key\b|invalid_api_key`)

// aboutPlaceRe — the service does not work where the request came from: none of
// its models will answer. Google, of the free limit too; OpenAI and those who
// answer as it does.
var aboutPlaceRe = regexp.MustCompile(`(?i)FAILED_PRECONDITION|location is not supported|unsupported_country_region_territory|country, region, or territory not supported`)

// anotherHelps — a limit, an overload, no such model, a request it does not
// take. A bad key is not accepted by any. A custom address refuses a model that
// is not paid for or not allowed to this key by 402 and 403.
func anotherHelps(status int, body []byte, custom bool) bool {
	if status < 500 && aboutPlaceRe.Match(body) {
		return false
	}
	return custom && (status == http.StatusPaymentRequired || status == http.StatusForbidden) ||
		status == http.StatusTooManyRequests || status == http.StatusNotFound || status >= 500 ||
		status == http.StatusBadRequest && !aboutKeyRe.Match(body)
}

func (m *modelCaller) askOne(ctx context.Context, own ownModel, request, body map[string]any, model string, last, retry bool, conversation string) modelAnswer {
	none := modelAnswer{model: model, event: map[string]any{"id": request["id"], "status": 0, "body": nil}}
	key, custom := own.Key, own.service().Custom
	endpoint := own.endpoint(request["path"])
	if endpoint == "" {
		debuglog.WarnLog("%s: the path of the request is refused", modelRequestLabel)
		return none
	}
	wait := modelTimeout
	if ms, ok := number(request["timeout_ms"]); ok && ms >= 1000 && ms <= float64(maxModelTimeout/time.Millisecond) {
		wait = time.Duration(ms) * time.Millisecond
	}
	if !last && wait > modelSilence {
		wait = modelSilence
	}
	data := marshalText(body)
	began := time.Now()
	limited, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for i := 0; ; i++ {
		traced, sent := withSent(limited, m.checking)
		none.sent = sent
		status, raw, connected, err := m.post(traced, endpoint, key, data)
		if err == nil {
			took := time.Since(began)
			debuglog.InfoLog("%s %s -> %d, %d ms", modelRequestLabel, model, status, took.Milliseconds())
			answer := answerBody(status, raw, key)
			m.used(model, tokensOf(answer), conversation)
			return modelAnswer{
				event: map[string]any{"id": request["id"], "status": status, "body": answer},
				ok:    status >= 200 && status < 300, another: anotherHelps(status, raw, custom), took: took,
				words: refusalWords(status, raw, key), model: model, sent: sent,
				place: status >= 400 && aboutPlaceRe.Match(raw),
			}
		}
		if ctx.Err() != nil {
			return none
		}
		if connected {
			m.used(model, 0, conversation)
		}
		debuglog.WarnLog("%s %s: no answer, connected: %v (%s)", modelRequestLabel, model, connected, own.journalError(err))
		// The connection was there and no answer: the model is silent, not the
		// network.
		none.another, none.noConnection = connected, !connected
		if !retry || i >= len(retryDelays) || limited.Err() != nil || time.Since(began)+retryDelays[i] >= wait {
			return none
		}
		select {
		case <-ctx.Done():
			return none
		case <-time.After(retryDelays[i]):
		}
	}
}

// post — connected tells a break before the connection was ready, TLS
// included, from a silence after it.
func (m *modelCaller) post(ctx context.Context, endpoint, key string, data []byte) (status int, body []byte, connected bool, err error) {
	return m.do(ctx, http.MethodPost, endpoint, key, data)
}

func (m *modelCaller) do(ctx context.Context, method, endpoint, key string, data []byte) (status int, body []byte, connected bool, err error) {
	var got atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { got.Store(true) }})
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(data))
	if err != nil {
		return 0, nil, false, err
	}
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", m.userAgent)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := m.http.Do(req)
	if err != nil {
		return 0, nil, got.Load(), err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	return resp.StatusCode, body, true, err
}

// answerBody — the answer for the chat server: in a refusal the provider may
// name the key.
func answerBody(status int, raw []byte, key string) any {
	if status == http.StatusUnauthorized || status == http.StatusForbidden || !utf8.Valid(raw) {
		return nil
	}
	v, err := decodeJSON([]byte(hideKey(string(raw), key, status < 200 || status > 299)))
	if err != nil {
		return nil
	}
	return v
}

// refusalWords — the words of a refusal without the key; "" — none or not a
// refusal.
func refusalWords(status int, raw []byte, key string) string {
	const most = 300
	if status >= 200 && status < 300 || !utf8.Valid(raw) {
		return ""
	}
	v, err := decodeJSON([]byte(hideKey(string(raw), key, true)))
	if err != nil {
		return ""
	}
	if list, ok := v.([]any); ok && len(list) > 0 {
		v = list[0]
	}
	j, _ := v.(map[string]any)
	words := textOf(j, "error")
	if e, ok := j["error"].(map[string]any); ok {
		words = textOf(e, "message")
	}
	for _, field := range []string{"message", "detail"} {
		if words == "" {
			words = textOf(j, field)
		}
	}
	if r := []rune(words); len(r) > most {
		words = string(r[:most])
	}
	return words
}

// journalError — the journals go to the chat server on request, and the text of
// an error names the host: of a custom address only its kind is written.
func (o ownModel) journalError(err error) string {
	if !o.service().Custom {
		return hideKey(errKind(err), o.Key, true)
	}
	for next := err; next != nil; next = errors.Unwrap(next) {
		err = next
	}
	return fmt.Sprintf("%T", err)
}

func tokensOf(body any) int {
	m, _ := body.(map[string]any)
	usage, _ := m["usage"].(map[string]any)
	in, _ := number(usage["prompt_tokens"])
	out, _ := number(usage["completion_tokens"])
	return int(in + out)
}

// ─── the list of models ───

// ListState — how a request for the list ended.
type ListState string

const (
	ListReceived     ListState = "received"
	ListNone         ListState = "none" // the service has no list
	ListKeyRefused   ListState = "key_refused"
	ListNoConnection ListState = "no_connection"
)

// ListedModel — a model of the list. Tools — whether it calls functions, nil —
// the service does not say.
type ListedModel struct {
	Name  string `json:"name"`
	Tools *bool  `json:"tools,omitempty"`
	// Context — the context window in tokens, 0 — the service does not say.
	Context int `json:"context,omitempty"`
}

// MinContext — tokens: the instructions of the chat server and the data of the
// conversation do not fit in a smaller window.
const MinContext = 128000

// SmallContext — the service says that the window is too small.
func (m ListedModel) SmallContext() bool { return m.Context > 0 && m.Context < MinContext }

// ModelList — the models of a service. Address — the one that answered: it may
// differ from the entered one by its path.
type ModelList struct {
	State   ListState     `json:"state"`
	Address string        `json:"address"`
	Models  []ListedModel `json:"models,omitempty"`
}

const listTimeout = 20 * time.Second

// addressPaths — where the API of the OpenAI format is on a host entered without
// a path or with a wrong one; the second is of a proxy to the native API of
// Google.
var addressPaths = []string{"/v1", "/v1beta/openai"}

// list asks for the models. The key goes to the origin it was entered for and
// nowhere else: a redirect is not followed.
func (m *modelCaller) list(ctx context.Context, own ownModel) ModelList {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	bases := []string{own.base()}
	if own.service().Custom {
		for _, p := range addressPaths {
			if b := addressOrigin(own.Address) + p; b != own.Address {
				bases = append(bases, b)
			}
		}
	}
	refused := false
	for i, base := range bases {
		guessed := i > 0
		status, raw, _, err := m.do(ctx, http.MethodGet, base+"/models", own.Key, nil)
		if err != nil {
			debuglog.WarnLog("%s list: no answer (%s)", modelRequestLabel, own.journalError(err))
			return ModelList{State: ListNoConnection, Address: own.base()}
		}
		models := modelsIn(raw)
		debuglog.InfoLog("%s list -> %d, %d models", modelRequestLabel, status, len(models))
		if status == http.StatusOK && len(models) > 0 {
			return ModelList{State: ListReceived, Address: base, Models: models}
		}
		badKey := status == http.StatusUnauthorized || status == http.StatusForbidden ||
			status == http.StatusBadRequest && aboutKeyRe.Match(raw)
		// A path that was guessed may be of another API with a key of another
		// form: /v1 of Google answers 401 to a good key. Its refusal counts only
		// when no other path has the list.
		refused = refused || badKey
		if !guessed && (badKey || status != http.StatusNotFound && status != http.StatusOK) { // 200 — a page of a site
			break
		}
	}
	if refused {
		return ModelList{State: ListKeyRefused, Address: own.base()}
	}
	return ModelList{State: ListNone, Address: own.base()}
}

func modelsIn(raw []byte) []ListedModel {
	var j struct {
		Data []struct {
			ID string `json:"id"`
			// Not of the format of OpenAI: another service may put anything here.
			Parameters any `json:"supported_parameters"`
			Context    any `json:"context_length"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &j) != nil {
		return nil
	}
	var out []ListedModel
	seen := map[string]bool{}
	for _, d := range j.Data {
		name := strings.TrimPrefix(d.ID, "models/") // Google
		if !GoodModelName(name) || seen[name] {
			continue
		}
		seen[name] = true
		one := ListedModel{Name: name}
		if n, ok := d.Context.(float64); ok && n > 0 && n < 1e12 {
			one.Context = int(n)
		}
		if parameters, ok := d.Parameters.([]any); ok {
			tools := false
			for _, p := range parameters {
				tools = tools || p == "tools"
			}
			one.Tools = &tools
		}
		out = append(out, one)
	}
	return out
}

// ─── the usage ───

// Used — requests to the own model and the tokens spent on them.
type Used struct {
	Requests int `json:"requests"`
	Tokens   int `json:"tokens"`
}

func (u Used) plus(x Used) Used { return Used{u.Requests + x.Requests, u.Tokens + x.Tokens} }

// modelUsage — today by model and in the current conversation; past days are
// not kept.
type modelUsage struct {
	Day          string          `json:"day"` // by the clock of the computer
	Models       map[string]Used `json:"models"`
	Conversation string          `json:"conversation"`
	Talk         Used            `json:"talk"`
}

func dayOf(t time.Time) string { return t.Local().Format("2006-01-02") }

// on — by model on the day of now; another day — nothing.
func (u modelUsage) on(now time.Time) map[string]Used {
	out := map[string]Used{}
	if u.Day == dayOf(now) {
		for k, v := range u.Models {
			out[k] = v
		}
	}
	return out
}

func (u modelUsage) in(conversation string) Used {
	if u.Conversation != conversation {
		return Used{}
	}
	return u.Talk
}

// plus — more requests. from — whose it is, current — the conversation on
// the screen: a check and a dropped conversation go to the day only.
func (u modelUsage) plus(model string, more Used, now time.Time, from, current string) modelUsage {
	out := modelUsage{Day: dayOf(now), Models: u.on(now), Conversation: current, Talk: u.in(current)}
	out.Models[model] = out.Models[model].plus(more)
	if from == current {
		out.Talk = out.Talk.plus(more)
	}
	return out
}

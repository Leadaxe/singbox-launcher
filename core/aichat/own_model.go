package aichat

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"singbox-launcher/internal/debuglog"
)

// The own model: the person's key of a provider in place of a promo code. The
// chat server writes the requests to the model, the launcher sends them with
// the key, which never goes to the server.

// The only provider.
const (
	OwnProvider = "Google"
	// OwnKeyPage — where the person gets a key, OwnLimitsPage — where its limits
	// are seen.
	OwnKeyPage    = "https://aistudio.google.com/apikey"
	OwnLimitsPage = "https://aistudio.google.com/rate-limit"
)

// ownModelURL — the path of a request is added to it. The address is never
// taken from an answer of the server: the key goes there. A variable only for a
// build with -ldflags -X that is checked against a stand-in.
var ownModelURL = "https://generativelanguage.googleapis.com/v1beta/openai/"

// ownModels — the models tried with the chat, by strength, in the order they
// are asked; the same list as in L×Box. A new model is a new name here and
// nowhere else; a level without models is not offered.
var ownModels = map[Level][]string{
	LevelMedium: {"gemini-3-flash-preview"},
	LevelLow:    {"gemini-3.5-flash-lite", "gemini-3.1-flash-lite"},
}

var levelsUp = []Level{LevelLow, LevelMedium, LevelHigh}

// OwnLevel — a row of the choice of the strength.
type OwnLevel struct {
	Level  Level    `json:"level"`
	Models []string `json:"models"`
}

// OwnLevels — what the person chooses from, Low first.
func OwnLevels() []OwnLevel {
	var out []OwnLevel
	for _, l := range levelsUp {
		if len(ownModels[l]) > 0 {
			out = append(out, OwnLevel{l, append([]string(nil), ownModels[l]...)})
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

// nearestOwnLevel — the chosen level or, when it has no models, the nearest
// one below.
func nearestOwnLevel(l Level) Level {
	out := LevelLow
	for _, x := range levelsUp {
		if len(ownModels[x]) > 0 {
			out = x
		}
		if x == l {
			break
		}
	}
	return out
}

// ownModel — the key and the chosen strength.
type ownModel struct {
	Key string `json:"key"`
	// Level — with which models to begin; the promo code has a level of its own.
	Level Level `json:"level"`
	// On — it answers; false — it is set up, but the promo code answers.
	On bool `json:"on"`
}

// queue — whom to ask in turn: from the chosen level down to the end.
func (o ownModel) queue() []string {
	var out []string
	from := nearestOwnLevel(o.Level)
	for i := len(levelsUp) - 1; i >= 0; i-- {
		if levelsUp[i] == from || len(out) > 0 {
			out = append(out, ownModels[levelsUp[i]]...)
		}
	}
	return out
}

// forServer — what the chat server is told, the same for a whole step.
func (o ownModel) forServer() map[string]any {
	return map[string]any{"model": o.queue()[0], "auto": true}
}

// CleanKey — a key is copied with spaces and line breaks.
func CleanKey(raw string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, raw)
}

var modelPathRe = regexp.MustCompile(`^[\w-][\w.-]*(/[\w-][\w.-]*)*$`)

// modelEndpoint — "" when the path is not a plain relative one: a full address
// or `..` would take the key to a foreign place.
func modelEndpoint(path any) string {
	p, _ := path.(string)
	if !modelPathRe.MatchString(p) || strings.Contains(p, "..") {
		return ""
	}
	return strings.TrimRight(ownModelURL, "/") + "/" + p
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
	took         time.Duration
}

// ask does a request of the server. A model that refused gives way to the next
// one, only the name in the request changes; a refusal is when all refused.
func (m *modelCaller) ask(own ownModel, request map[string]any, q *modelQueue, retry bool, conversation string) modelAnswer {
	ctx, models := m.context(), own.queue()
	source, _ := request["body"].(map[string]any)
	for i := q.place(len(models)); ; {
		body := make(map[string]any, len(source)+1)
		for k, v := range source {
			body[k] = v
		}
		body["model"] = models[i]
		a := m.askOne(ctx, own.Key, request, body, models[i], i == len(models)-1, retry, conversation)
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

// aboutKeyRe — the signs the chat server goes by too.
var aboutKeyRe = regexp.MustCompile(`(?i)UNAUTHENTICATED|API_KEY_INVALID|\b(api|auth)[ _-]?key\b|invalid_api_key`)

// anotherHelps — a limit, an overload, no such model, a request it does not
// take. A bad key is not accepted by any.
func anotherHelps(status int, body []byte) bool {
	return status == http.StatusTooManyRequests || status == http.StatusNotFound || status >= 500 ||
		status == http.StatusBadRequest && !aboutKeyRe.Match(body)
}

func (m *modelCaller) askOne(ctx context.Context, key string, request, body map[string]any, model string, last, retry bool, conversation string) modelAnswer {
	none := modelAnswer{event: map[string]any{"id": request["id"], "status": 0, "body": nil}}
	endpoint := modelEndpoint(request["path"])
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
		status, raw, connected, err := m.post(limited, endpoint, key, data)
		if err == nil {
			took := time.Since(began)
			debuglog.InfoLog("%s %s -> %d, %d ms", modelRequestLabel, model, status, took.Milliseconds())
			answer := answerBody(status, raw, key)
			m.used(model, tokensOf(answer), conversation)
			return modelAnswer{
				event: map[string]any{"id": request["id"], "status": status, "body": answer},
				ok:    status >= 200 && status < 300, another: anotherHelps(status, raw), took: took,
			}
		}
		if ctx.Err() != nil {
			return none
		}
		if connected {
			m.used(model, 0, conversation)
		}
		debuglog.WarnLog("%s %s: no answer, connected: %v (%s)", modelRequestLabel, model, connected, hideKey(errKind(err), key, true))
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
	var got atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { got.Store(true) }})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return 0, nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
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

func tokensOf(body any) int {
	m, _ := body.(map[string]any)
	usage, _ := m["usage"].(map[string]any)
	in, _ := number(usage["prompt_tokens"])
	out, _ := number(usage["completion_tokens"])
	return int(in + out)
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

// plus — one more request. from — whose it is, current — the conversation on
// the screen: a check and a dropped conversation go to the day only.
func (u modelUsage) plus(model string, tokens int, now time.Time, from, current string) modelUsage {
	one := Used{1, tokens}
	out := modelUsage{Day: dayOf(now), Models: u.on(now), Conversation: current, Talk: u.in(current)}
	out.Models[model] = out.Models[model].plus(one)
	if from == current {
		out.Talk = out.Talk.plus(one)
	}
	return out
}

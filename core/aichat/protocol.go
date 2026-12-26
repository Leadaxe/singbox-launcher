package aichat

import (
	"math"
	"regexp"
	"strings"
	"time"
)

// protocolVersion of the exchange with the chat server.
const protocolVersion = 1

// event — what happened on the computer since the last answer.
type event map[string]any

func (e event) kind() string { s, _ := e["type"].(string); return s }

// linksOpenField — the permission to send links was on when the person sent the
// message: kept with the event as long as it may be sent again, never sent itself.
const linksOpenField = "links_open"

func (e event) linksOpen() bool { return e[linksOpenField] == true }

const (
	evStart        = "start"
	evHelp         = "help"
	evMessage      = "message"
	evData         = "data"
	evDataDeclined = "data_declined"
	evResults      = "results"
	evRunCancelled = "run_cancelled"
	evRating       = "rating"
	evContinue     = "continue"
	evReport       = "report"
	evUndoneAll    = "undone_all"
	// evStopped — the person pressed Stop: the last answer was not shown, the
	// calls marked skipped were not run. First in the step with the next message.
	evStopped    = "stopped"
	evCheckModel = "check_model"
	// evCompress — alone in its step, see compress.go.
	evCompress = "compress"
)

// Error codes of the server the client acts on.
const (
	errNeedHelp            = "need_help"
	errBadRequest          = "bad_request"
	errRefused             = "refused"
	errCodeRevoked         = "code_revoked"
	errCodeRequired        = "code_required"
	errRateLimited         = "rate_limited"
	errBudgetExhausted     = "budget_exhausted"
	errCodeLimit           = "code_limit"
	errUpstream            = "upstream"
	errUnknownConversation = "unknown_conversation"
	errRegion              = "region_unsupported"
	// errChatOff — the owner of the server has closed the chat or the mode with
	// an own key: an answer, not a lost link.
	errChatOff = "chat_off"
	// The own model: errModelLost — the server lost the step, it is sent again;
	// the others are a refusal of the provider.
	errModelLost       = "model_lost"
	errOwnModelKey     = "own_model_key"
	errOwnModelLimit   = "own_model_limit"
	errOwnModelMissing = "own_model_missing"
	errOwnModelFailed  = "own_model_failed"
)

type appInfo struct {
	Version  string `json:"version"`
	Platform string `json:"platform,omitempty"`
	Locale   string `json:"locale"`
}

type wirePermissions struct {
	All    bool `json:"all"`
	Logs   bool `json:"logs"`
	Config bool `json:"config"`
	Change bool `json:"change"`
	API    bool `json:"api"`
	Keys   bool `json:"keys"`
}

// stepRequest — the envelope of a step.
type stepRequest struct {
	V            int     `json:"v"`
	Conversation string  `json:"conversation"`
	Seq          int     `json:"seq"`
	App          appInfo `json:"app"`
	Delimiter    string  `json:"delimiter"`
	// SeveralAsks — an answer may carry several `request` and `run` items.
	SeveralAsks bool `json:"several_asks"`
	// ProgressSteps — a long step comes in parts, with a `status` line.
	ProgressSteps bool `json:"progress_steps"`
	// FollowUps — the assistant may ask the person later.
	FollowUps bool `json:"follow_ups"`
	// DeleteChoice — "all": the card of a deletion offers to switch off anything
	// that has a switch, the model need not ask in words.
	DeleteChoice string `json:"delete_choice"`
	// Snapshots — the launcher puts the settings back when a batch of changes
	// cuts it off from the server, takes no_rollback in a batch and wait in the
	// calls that bring the VPN up, and has /snapshots.
	Snapshots bool `json:"snapshots,omitempty"`
	// Level and Permissions only tell the model what to expect: the launcher
	// decides by itself.
	Level       Level           `json:"level"`
	Permissions wirePermissions `json:"permissions"`
	Recent      []string        `json:"recent"`
	// ReplyTo — the first step of a conversation that begins with a letter, see
	// letters.go.
	ReplyTo string `json:"reply_to,omitempty"`
	// Machines — the other machines the launcher manages (the Remote tab), as
	// saved on this computer: the assistant asks where to work. [] — there are
	// none; absent — the person has not allowed reading the settings.
	Machines *[]any  `json:"machines,omitempty"`
	Events   []event `json:"events"`
}

// reply — an answer of the server: items or an error.
type reply struct {
	items []map[string]any
	// done — the model finished its turn; false — it waits for the computer.
	done         bool
	errorCode    string
	errorMessage string
	retryAt      time.Time
	limit        int // messages an hour, 0 — not said
	usedPct      int // spent of the code limit, -1 — not said

	// The own model.
	model         string           // which one answered; the regular mode does not say
	modelRequests []map[string]any // what the launcher sends to the provider
	check         map[string]any   // the end of a check: ok, tools, model
	modelStatus   int              // the code of a refusal of the provider, -1 — not said
	detail        string           // the words of the provider
	retryAfter    time.Duration    // 0 — not said
	// lostPath — the provider was not reached and by what way; filled by the
	// exchange, the server knows only that there was no answer.
	lostPath PathKind
	lostExit *PathExit
	// region — it is the service of the model that refused by country, not the
	// chat server.
	region bool
	// placeRefused — the same said by the provider to the launcher; by what way it
	// was asked.
	placeRefused bool
	placePath    PathKind
	placeExit    *PathExit
	// askedModel — whom the launcher asked last; "" — the server asked.
	askedModel string
	// ownUsed — what the server has spent of the key of the person on this step.
	ownUsed map[string]Used
	// provider — the name of the service of the own model that was asked.
	provider string
	// words — what its last refusal said, without the key.
	words string

	raw map[string]any // the whole answer, see news
}

// parseReply — false when this is not an answer of the chat server: a proxy
// page, a cut.
func parseReply(body []byte) (*reply, bool) {
	v, err := decodeJSON(body)
	if err != nil {
		return nil, false
	}
	j, ok := v.(map[string]any)
	if !ok || j["v"] == nil {
		return nil, false
	}
	r := &reply{done: true, usedPct: -1, modelStatus: -1, ownUsed: usedIn(j["own_used"]), raw: j}
	if l, ok := j["limit"].(map[string]any); ok {
		if n, ok := number(l["used_percent"]); ok {
			r.usedPct = int(math.Max(0, math.Min(100, n)))
		}
	}
	if e, ok := j["error"].(map[string]any); ok {
		r.errorCode, _ = e["code"].(string)
		if r.errorCode == "" {
			r.errorCode = errUpstream
		}
		r.errorMessage, _ = e["message"].(string)
		if n, ok := number(e["retry_at"]); ok {
			r.retryAt = time.Unix(int64(n), 0)
		}
		if n, ok := number(e["limit"]); ok {
			r.limit = int(n)
		}
		if n, ok := number(e["model_status"]); ok {
			r.modelStatus = int(n)
		}
		r.detail = textOf(e, "detail")
		r.region = e["region"] == true
		if n, ok := number(e["retry_after_s"]); ok && n > 0 {
			r.retryAfter = time.Duration(n) * time.Second
		}
		if r.errorCode == errCodeLimit && r.usedPct < 0 {
			r.usedPct = 100
		}
		return r, true
	}
	if done, ok := j["done"].(bool); ok {
		r.done = done
	}
	r.items = recordsIn(j["items"])
	r.modelRequests = recordsIn(j["model_requests"])
	r.model = textOf(j, "model")
	r.check, _ = j["check"].(map[string]any)
	return r, true
}

func recordsIn(v any) []map[string]any {
	var out []map[string]any
	list, _ := v.([]any)
	for _, i := range list {
		if m, ok := i.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func number(v any) (float64, bool) {
	n, ok := v.(interface{ Float64() (float64, error) }) // json.Number
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func textOf(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

var versionJunkRe = regexp.MustCompile(`[^0-9A-Za-z.+_-]`)

// wireVersion — the launcher version as the server takes it: no leading v, up
// to 40 characters.
func wireVersion(v string) string {
	v = versionJunkRe.ReplaceAllString(strings.TrimPrefix(strings.TrimSpace(v), "v"), "-")
	v = strings.TrimPrefix(v, "-")
	if len(v) > 40 {
		v = v[:40]
	}
	if v == "" {
		return "dev"
	}
	return v
}

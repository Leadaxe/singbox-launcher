package aichat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"singbox-launcher/internal/debuglog"
)

const (
	// maxRequestBytes — a body of one call; the largest is an imported backup.
	maxRequestBytes = 1 << 20
	// maxResultBytes — an answer of one call for the model.
	maxResultBytes = 1 << 20
	// maxRawBytes — a larger answer is not even searched for keys: it will not
	// fit anyway.
	maxRawBytes = 16 << 20
	// callTimeout — the longest calls (updating subscriptions, starting the
	// core) keep their own terms; this one is for a stuck handler.
	callTimeout = 5 * time.Minute

	rebuildPath   = "/action/rebuild-config"
	startPath     = "/action/start"
	reconnectPath = "/action/reconnect"
	stopPath      = "/action/stop"
	importPath    = "/backup/import"
)

// CallResult — the outcome of a call; Body already has labels instead of keys.
type CallResult struct {
	Status  int
	Skipped bool
	// Disabled — the person chose to switch the thing off instead of deleting
	// it; Status and Body are of that call.
	Disabled bool
	Body     any
	// Rebuild — the rebuild of the config the launcher did next to this call.
	Rebuild *RebuildResult

	took time.Duration
	sent weighed // what goes to the server, see weigh
}

// RebuildResult — how the rebuild of the config ended.
type RebuildResult struct {
	Status int
	Body   any
}

// OK — the call ran and succeeded.
func (r CallResult) OK() bool { return !r.Skipped && r.Status > 0 && r.Status < 400 }

func (r CallResult) toEvent() map[string]any {
	out := map[string]any{"status": r.Status}
	switch {
	case r.Disabled:
		out = map[string]any{
			"status": 0, "skipped": true, "user_choice": "disable", "deleted": false,
			"disable": map[string]any{"status": r.Status, "body": r.Body},
		}
	case r.Skipped:
		out["skipped"] = true
	default:
		out["body"] = r.Body
	}
	if r.Rebuild != nil {
		out["rebuild"] = map[string]any{"status": r.Rebuild.Status, "body": r.Rebuild.Body}
	}
	return out
}

// weigh makes the record for the server; forGood — nothing brings the change
// back.
func (r *CallResult) weigh(forGood bool) {
	ev := r.toEvent()
	if forGood && r.OK() {
		ev["no_rollback"] = true
	}
	r.sent = weighed{ev, len(marshalText(ev))}
}

func errorResult(status int, text string) CallResult {
	return CallResult{Status: status, Body: map[string]any{"error": text}}
}

var skippedResult = CallResult{Skipped: true}

// batchRunner runs batches of calls. One per conversation.
type batchRunner struct {
	api     LocalAPI
	labels  *secretLabels
	collect func()
	// watch — nil or around every change of a batch.
	watch *editWatch
	*classifier
}

// needsCard — is there a change in the batch: then the whole of it is judged as
// a change.
func needsCard(calls []Call) bool {
	for _, c := range calls {
		if c.class != ClassRead {
			return true
		}
	}
	return false
}

func isDangerous(calls []Call) bool {
	for _, c := range calls {
		if c.class == ClassDangerous {
			return true
		}
	}
	return false
}

// refuse — a refusal before running and before the card; nil — the batch may
// go on. A batch of reads is refused call by call, inside run.
func (r *batchRunner) refuse(calls []Call, consent kindSet) []CallResult {
	if !needsCard(calls) {
		return nil
	}
	for i, c := range calls {
		refusal, refused := r.refusal(c, consent, true)
		if !refused {
			continue
		}
		out := make([]CallResult, len(calls))
		for k := range out {
			out[k] = skippedResult
		}
		out[i] = refusal
		return out
	}
	return nil
}

func (r *batchRunner) refusal(c Call, consent kindSet, approved bool) (CallResult, bool) {
	if p := c.problem(); p != "" {
		return errorResult(http.StatusBadRequest, p), true
	}
	path := c.path()
	if isChatPath(path) {
		return errorResult(http.StatusNotFound, "unknown endpoint"), true
	}
	if c.wrongMethod {
		return errorResult(http.StatusMethodNotAllowed, "this path does not take "+c.Method), true
	}
	for _, k := range kindsOf(path) {
		if !consent[k] {
			return CallResult{Status: http.StatusForbidden, Body: map[string]any{"error": "consent_required", "what": string(k)}}, true
		}
	}
	if !approved || c.class == ClassRead {
		// A read runs without the person seeing it, to an address the model
		// chose: no key for it, inside a batch of changes either.
		if r.labels.hasLabel(c.API, c.Body) && !r.countsPublicKey(c) {
			return errorResult(http.StatusBadRequest, "secret label in a read"), true
		}
		return CallResult{}, false
	}
	if _, err := r.labels.usesOf(c.API, c.Body); err != nil {
		return errorResult(http.StatusBadRequest, err.Error()), true
	}
	return CallResult{}, false
}

// countsPublicKey — the one read a key may go into: the public key of a private
// one is counted here, the answer has only the public key. The label is the whole
// value of private_key and stands nowhere else.
func (r *batchRunner) countsPublicKey(c Call) bool {
	body, ok := c.Body.(map[string]any)
	if text, isText := c.Body.(string); isText {
		ok = json.Unmarshal([]byte(text), &body) == nil
	}
	if !ok || c.Method != http.MethodPost || strings.TrimSuffix(c.path(), "/") != keysPath {
		return false
	}
	rest := map[string]any{}
	for k, v := range body {
		if k != "private_key" {
			rest[k] = v
		}
	}
	key, _ := body["private_key"].(string)
	return !r.labels.hasLabel(c.API, rest) && r.labels.labelRe.FindString(key) == strings.TrimSpace(key)
}

// leavesConfig — changes that do not touch what the config is built from: no
// rebuild after them.
func leavesConfig(c Call) bool {
	s := segments(c.path())
	if len(s) == 0 {
		return true
	}
	switch s[0] {
	case "remote", "traffic", "debug", "impair", "proxies", "outbounds", "logs", "chains", "assistant", "snapshots", "taildrop":
		return true
	case "action":
		return c.path() != "/action/update-subs"
	}
	// После смены переносимого режима данные переезжают: сборка писала бы в них.
	return c.path() == "/settings/storage" || c.path() == "/state/saved"
}

// run executes a batch in order; the reads before the first change go at once,
// see runTogether. approved — the changes are allowed: by the
// card or by the permissions; such a batch stops at the first error. disable —
// the only deletion is replaced by switching off. onResult — for the statuses
// on the card. stop — asked before every call: true — the rest is not run, what
// has begun is finished.
func (r *batchRunner) run(calls []Call, consent kindSet, approved, disable bool, stop func() bool, onResult func(i int, res CallResult)) []CallResult {
	if needsCard(calls) && !approved {
		out := make([]CallResult, len(calls))
		for i := range out {
			out[i] = errorResult(http.StatusForbidden, "a batch with changes needs the approval")
		}
		return out
	}
	began, spent := time.Now(), time.Duration(0)
	out := make([]CallResult, 0, len(calls))
	put := func(res CallResult) {
		spent += res.took
		out = append(out, res)
		onResult(len(out)-1, res)
	}
	attach := func(i int, rb *RebuildResult) {
		out[i].Rebuild = rb
		onResult(i, out[i])
	}
	stopped, changed, rebuildDue := false, false, false
	for i := 0; i < len(calls); i++ {
		c := calls[i]
		if n := together(calls[i:]); n > 1 && !stopped && !changed {
			stopped = r.runTogether(calls[i:i+n], consent, approved, stop, put)
			i += n - 1
			continue
		}
		changed = changed || c.class != ClassRead
		if stopped || stop() {
			put(skippedResult)
			continue
		}
		if refusal, refused := r.refusal(c, consent, approved); refused {
			put(refusal)
			stopped = approved
			continue
		}
		if startsVPN(c) {
			// The settings may have been changed before the batch too; with
			// nothing to rebuild the call does nothing.
			rb := r.rebuild()
			rebuildDue = false
			res := skippedResult
			if rb.Status < 400 && !stop() {
				res = r.execute(c, approved)
			}
			// A failed rebuild cancels the start: the core would come up with the
			// old config while the person sees a success.
			if len(out) > 0 {
				attach(len(out)-1, rb)
			} else {
				res.Rebuild = rb
			}
			put(res)
			stopped = !res.OK()
			continue
		}
		var res CallResult
		if off, ok := r.switchOff(c); disable && ok {
			res = r.execute(off, approved)
			res.Disabled = true
		} else {
			res = r.execute(c, approved)
		}
		put(res)
		if res.OK() && c.class != ClassRead {
			switch c.path() {
			case rebuildPath, importPath: // rebuilt by the call itself
				rebuildDue = false
			default:
				rebuildDue = rebuildDue || !leavesConfig(c)
			}
		}
		stopped = approved && !res.OK()
	}
	if rebuildDue {
		// To the last call that ran: the skipped ones changed nothing.
		for i := len(out) - 1; i >= 0; i-- {
			if !out[i].Skipped {
				attach(i, r.rebuild())
				break
			}
		}
	}
	debuglog.InfoLog("aichat: batch of %d calls: %d ms (the calls by themselves %d ms)",
		len(calls), time.Since(began).Milliseconds(), spent.Milliseconds())
	return out
}

func (r *batchRunner) rebuild() *RebuildResult {
	res := r.execute(Call{Method: http.MethodPost, API: rebuildPath, class: ClassChange}, true)
	return &RebuildResult{Status: res.Status, Body: res.Body}
}

func (r *batchRunner) execute(c Call, approved bool) CallResult {
	if r.watch != nil && c.class != ClassRead {
		r.watch.before()
		defer r.watch.after()
	}
	return r.settle(c, r.answer(c, approved))
}

// callAnswer — what a call gave, not yet fit for the model.
type callAnswer struct {
	status int
	raw    []byte
	took   time.Duration
}

func (r *batchRunner) answer(c Call, approved bool) callAnswer {
	began := time.Now()
	status, raw := r.call(c, approved)
	return callAnswer{status: status, raw: raw, took: time.Since(began)}
}

// settle makes a result of an answer: labels in place of the keys, the size
// within the limit.
func (r *batchRunner) settle(c Call, a callAnswer) (res CallResult) {
	defer func() { res.took = a.took }()
	status, raw := a.status, a.raw
	debuglog.InfoLog("aichat: %s %s -> %d, %d ms", c.Method, r.labels.maskText(c.path()), status, a.took.Milliseconds())
	r.collect()
	tooLarge := func(size int) CallResult {
		// A change has already happened: its status stays.
		if status < 400 && c.class == ClassRead {
			status = http.StatusRequestEntityTooLarge
		}
		return CallResult{Status: status, Body: map[string]any{
			"error": "response too large: narrow the request", "size": size, "limit": maxResultBytes,
		}}
	}
	if len(raw) > maxRawBytes {
		return tooLarge(len(raw))
	}
	body := textOrBinary(raw)
	created := strings.TrimSuffix(c.path(), "/") == keysPath && status < 400 && r.labels.markCreated(body)
	if !isLogPath(c.path()) {
		body = r.labels.mask(body)
	}
	if fields, ok := body.(map[string]any); ok && created {
		noted := map[string]any{"note": createdNote}
		for k, v := range fields {
			noted[k] = v
		}
		body = noted
	}
	if size := len(marshalText(body)); size > maxResultBytes {
		return tooLarge(size)
	}
	return CallResult{Status: status, Body: body}
}

// read — an answer for a snapshot of data, as it is, with the keys.
func (r *batchRunner) read(api string) (int, any) {
	status, raw := r.call(Call{Method: http.MethodGet, API: api, class: ClassRead}, false)
	return status, textOrBinary(raw)
}

func (r *batchRunner) call(c Call, approved bool) (status int, resp []byte) {
	defer func() {
		if p := recover(); p != nil {
			debuglog.ErrorLog("aichat: %s %s panicked: %v\n%s", c.Method, c.path(), p, debug.Stack())
			status, resp = http.StatusInternalServerError, marshalText(map[string]any{"error": "internal error: " + fmt.Sprint(p)})
		}
	}()
	api, body := c.API, c.Body
	if c.class == ClassRead && r.countsPublicKey(c) {
		restored, err := r.labels.restoreBody(body)
		if err != nil {
			return http.StatusBadRequest, marshalText(map[string]any{"error": err.Error()})
		}
		body = restored
	}
	if approved && c.class != ClassRead {
		var err error
		if api, err = r.labels.restoreAPI(api); err == nil {
			body, err = r.labels.restoreBody(body)
		}
		if err != nil {
			return http.StatusBadRequest, marshalText(map[string]any{"error": err.Error()})
		}
	}
	var data []byte
	switch b := body.(type) {
	case nil:
	case string:
		data = []byte(b)
	default:
		data = marshalText(b)
	}
	if len(data) > maxRequestBytes {
		return http.StatusRequestEntityTooLarge, marshalText(map[string]any{"error": "request body too large"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	status, _, resp = r.api.Call(ctx, c.Method, api, data)
	return status, resp
}

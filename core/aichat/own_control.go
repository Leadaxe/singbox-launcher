package aichat

import (
	"context"
	"crypto/sha256"
	"strings"
	"sync"
	"time"
)

// ─── the own model: what the window sees and does ───

// OwnView — the connected own model; the key is not here, see OwnForm.
type OwnView struct {
	// On — it answers; false — the promo code does.
	On bool `json:"on"`
	// Level — the strength in force: the chosen one may have no models.
	Level Level `json:"level"`
	// Models — who is asked, in turn.
	Models []string `json:"models"`

	Today        Used            `json:"today"`
	TodayByModel map[string]Used `json:"today_by_model"`
	Conversation Used            `json:"conversation"`
}

// OwnInput — what is entered on the screen of the own model.
type OwnInput struct {
	Key   string
	Level Level
}

func (i OwnInput) model(on bool) *ownModel {
	return &ownModel{Key: CleanKey(i.Key), Level: validOwnLevel(i.Level), On: on}
}

func (c *Controller) ownView() *OwnView {
	own := c.device.Own
	if own == nil {
		return nil
	}
	v := &OwnView{On: c.mode() != nil, Level: nearestOwnLevel(own.Level), Models: own.queue()}
	now, usage := time.Now(), c.usage()
	v.TodayByModel, v.Conversation = usage.on(now), usage.in(c.id)
	for _, u := range v.TodayByModel {
		v.Today = v.Today.plus(u)
	}
	return v
}

func (c *Controller) usage() modelUsage {
	if c.device.OwnUsage == nil {
		return modelUsage{}
	}
	return *c.device.OwnUsage
}

// OwnForm — the key and the strength for the screen: of the connected model or
// a draft. connected — which of the two.
func (c *Controller) OwnForm() (in OwnInput, connected bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	own := c.device.Own
	if own == nil {
		own = c.device.OwnDraft
	}
	if own == nil {
		own = &ownModel{Level: LevelLow}
	}
	return OwnInput{Key: own.Key, Level: nearestOwnLevel(own.Level)}, c.device.Own != nil
}

// hasPromo — the chat was opened with a promo code: the regular mode is there.
func (c *Controller) hasPromo() bool { return c.device.Active && !c.device.OwnOnly }

// mode — the own model when it answers, a copy; nil — the regular mode.
func (c *Controller) mode() *ownModel {
	own := c.device.Own
	if own == nil || !own.On && !c.device.OwnOnly {
		return nil
	}
	copied := *own
	return &copied
}

// hideChatKeys — the keys of the chat itself leave as labels too.
func (c *Controller) hideChatKeys() {
	c.labels.collectValue(c.device.Token, OriginOther, "")
	c.labels.collectValue(c.device.Code, OriginOther, "")
	c.labels.hideOwnKey(c.ownKey())
}

func (c *Controller) ownKey() string {
	switch {
	case c.device.Own != nil:
		return c.device.Own.Key
	case c.device.OwnDraft != nil:
		return c.device.OwnDraft.Key
	}
	return ""
}

// ConnectOwn connects an own model; a chat that is off is turned on by it. The
// answers are those of Activate. Blocks for the time of the request.
func (c *Controller) ConnectOwn(in OwnInput) ActivateResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	own := in.model(true)
	if c.entering || own.Key == "" {
		return ActivateResult{Code: errBadRequest}
	}
	c.entering = true
	defer func() { c.entering = false }()
	talking, was := c.device.Active, c.mode() != nil
	if !talking {
		if _, r := c.register(""); !r.OK {
			return r
		}
		c.device.Active, c.device.OwnOnly = true, true
	}
	// A light model errs more often: every change waits for a card. Once, at
	// connecting; from then on it is up to the person.
	first := !talking || c.device.Own == nil
	free := c.device.Permissions.Bypass || c.device.Permissions.Change
	if first {
		c.device.Permissions.Bypass, c.device.Permissions.Change = false, false
	}
	c.device.Own, c.device.OwnDraft = own, nil
	c.store.writeDevice(c.device)
	if !talking {
		c.welcome()
		return ActivateResult{OK: true}
	}
	if first && free {
		c.add(&entry{kind: EntryAsksFirst})
	}
	c.modeChanged(!was)
	return ActivateResult{OK: true}
}

// KeepOwn saves what is entered on the screen. A connected model takes it at
// once, an answer that has begun is finished with the old key; before Connect
// it is a draft the chat does not use. An empty field does not erase the key of
// a connected model and does erase a draft.
func (c *Controller) KeepOwn(in OwnInput) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	typed := in.model(false)
	place := &c.device.OwnDraft
	if own := c.device.Own; own != nil {
		place, typed.On = &c.device.Own, own.On
		if typed.Key == "" {
			typed.Key = own.Key
		}
	} else if c.device.OwnDraft == nil && typed.Key == "" && typed.Level == LevelLow {
		return
	}
	if *place != nil && **place == *typed {
		return
	}
	*place = typed
	c.hideChatKeys()
	c.store.writeDevice(c.device)
	c.changed()
}

// SetOwnLevel — another strength works from the next message.
func (c *Controller) SetOwnLevel(l Level) {
	c.mu.Lock()
	defer c.mu.Unlock()
	own := c.device.Own
	if own == nil || own.Level == validOwnLevel(l) {
		return
	}
	copied := *own
	copied.Level = validOwnLevel(l)
	c.device.Own = &copied
	c.store.writeDevice(c.device)
	c.changed()
}

// SetOwnOn — who answers: the own model or the regular mode. It works in the
// middle of a step too: the step goes again in the new mode. false — the chosen
// way is not set up.
func (c *Controller) SetOwnOn(on bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	return c.setOwnOn(on)
}

func (c *Controller) setOwnOn(on bool) bool {
	own := c.device.Own
	if own == nil || !on && !c.hasPromo() {
		return false
	}
	if own.On != on {
		copied := *own
		copied.On = on
		c.device.Own = &copied
		c.store.writeDevice(c.device)
		c.modeChanged(true)
	}
	return true
}

// UsePromo — "Use the promo code" of a refusal: the regular mode takes the
// question that was not answered.
func (c *Controller) UsePromo() {
	c.mu.Lock()
	ok := !c.busy && c.setOwnOn(false)
	c.mu.Unlock()
	if ok {
		c.Retry()
	}
}

// RemoveOwn deletes the key. With a promo code the chat goes on with it, the
// conversation stays; without one the chat is turned off. Blocks; false — no
// connection, nothing has changed.
func (c *Controller) RemoveOwn() bool {
	c.CancelCheck()
	c.mu.Lock()
	if !c.hasPromo() {
		c.mu.Unlock()
		return c.TurnOff()
	}
	defer c.mu.Unlock()
	if c.device.Own != nil {
		c.device.Own = nil
		c.store.writeDevice(c.device)
		c.modeChanged(true)
	}
	return true
}

// WithoutOwnKey — a text for a file that is given to others.
func (c *Controller) WithoutOwnKey(text string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.labels.withoutOwnKeys([]byte(text)))
}

// modeChanged — restart: the step on its way does not wait for the own model.
func (c *Controller) modeChanged(restart bool) {
	if restart {
		c.models.cancel()
	}
	c.hideChatKeys()
	c.keep()
	c.changed()
}

// countUsage — a request reached the provider.
func (c *Controller) countUsage(model string, tokens int, conversation string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.device.Token == "" {
		return // the chat is off already, the usage is erased
	}
	u := c.usage().plus(model, tokens, time.Now(), conversation, c.id)
	c.device.OwnUsage = &u
	c.store.writeDevice(c.device)
	c.changed()
}

// ─── the exchange ───

const (
	// maxModelRounds — how many times a step asks the model.
	maxModelRounds = 60
	// maxLostSteps — how many times a step the server lost is begun again.
	maxLostSteps = 5
)

// exchange — a step on its way to an ordinary answer. With an own model the
// server asks for requests to it first: their answers go under the same number.
type exchange struct {
	body []byte
	// mode is asked again after every wait: the person may change it.
	mode         func() *ownModel
	conversation string
	seq          int
	// answers — good answers of the model by the print of the request: when the
	// link to the server breaks, the model is not asked about the same twice.
	answers map[string]map[string]any
	models  *modelCaller
	queue   *modelQueue
	// patient — there are answers of the computer in the step: a cut is
	// repeated. checking — "Check connection": one try.
	patient, checking bool
	// noModel — nobody needs the answer (Stop): the model is not asked.
	noModel bool
	// cut — its end drops the request to the chat server.
	cut     context.Context
	current func() bool
	route   *route
	// keep — the conversation may be written to the disk in the middle of the step.
	keep bool

	took time.Duration // of the last answer of the provider
}

// newQueue — the next question to the own model begins with the first one.
func (c *Controller) newQueue() {
	c.queue, c.queueLevel = &modelQueue{}, ""
	if c.device.Own != nil {
		c.queueLevel = c.device.Own.Level
	}
}

func (c *Controller) post(s *step, quiet bool, current func() bool) *reply {
	// A repeat of the same step does not begin the queue again.
	if s != c.queueStep && (s.only(evStart) || hasEvent(s.events, evMessage)) || c.queue == nil {
		c.newQueue()
	}
	c.queueStep = s
	if s.answers == nil {
		s.answers = map[string]map[string]any{}
	}
	return c.exchange(&exchange{
		body: s.body, conversation: c.id, seq: c.seq, answers: s.answers, models: c.models, queue: c.queue,
		patient: hasEvent(s.events, evResults, evData, evRunCancelled, evContinue), current: current,
		noModel: s.stopped, cut: c.cut,
		route: c.route, keep: !quiet,
		mode: func() *ownModel {
			own := c.mode()
			if own != nil && c.queueLevel != "" {
				own.Level = c.queueLevel // the strength changed since is for the next message
			}
			return own
		},
	})
}

// withOwn — the step marked with the mode; a repeat gives the same bytes.
func withOwn(body []byte, own *ownModel) []byte {
	if own == nil {
		return body
	}
	out := append([]byte{}, body[:len(body)-1]...)
	out = append(out, `,"own_model":`...)
	out = append(out, marshalText(own.forServer())...)
	return append(out, '}')
}

func (c *Controller) exchange(x *exchange) *reply {
	own := x.mode() // the step is finished by the same model
	var results []any
	var prints []string
	// failed — refusals the server did not wait for: after errModelLost they go
	// to it at once.
	failed := map[string]map[string]any{}
	var lostPath PathKind
	lost := 0
	for round := 0; round < maxModelRounds; round++ {
		if now := x.mode(); (now == nil) != (own == nil) {
			own, results = now, nil // the step begins again in the other mode
		}
		body := withOwn(x.body, own)
		if results != nil {
			body = marshalText(map[string]any{
				"v": protocolVersion, "conversation": x.conversation, "seq": x.seq, "app": c.app(),
				"delimiter": c.labels.delimiter, "own_model": own.forServer(),
				"events": []any{}, "model_results": results,
			})
		}
		r := c.deliver(x, body, x.patient || results != nil)
		if r == nil || !x.current() {
			return r
		}
		if r.errorCode == errModelLost {
			if lost++; lost > maxLostSteps {
				break
			}
			for i, a := range results {
				if x.answers[prints[i]] == nil {
					failed[prints[i]], _ = a.(map[string]any)
				}
			}
			results = nil
			continue
		}
		if len(r.modelRequests) == 0 || x.noModel {
			if r.modelStatus == 0 {
				r.lostPath = lostPath
			}
			return r
		}
		if own == nil {
			break // not asked for
		}
		if x.mode() == nil {
			continue // the mode was changed while the server wrote the request
		}
		prints = make([]string, len(r.modelRequests))
		answers := make([]modelAnswer, len(r.modelRequests))
		var ask []int
		for i, q := range r.modelRequests {
			sum := sha256.Sum256(marshalText(q["body"]))
			prints[i] = string(sum[:])
			known := x.answers[prints[i]]
			if known == nil {
				known = failed[prints[i]]
				delete(failed, prints[i])
			}
			if known == nil {
				ask = append(ask, i)
				continue
			}
			// The number of the request is another one in a step begun again.
			copied := map[string]any{}
			for k, v := range known {
				copied[k] = v
			}
			copied["id"] = q["id"]
			answers[i].event = copied
		}
		asked := *own
		c.outside(func() {
			var all sync.WaitGroup
			for _, i := range ask {
				all.Add(1)
				go func(i int) {
					defer all.Done()
					answers[i] = x.models.ask(asked, r.modelRequests[i], x.queue, !x.checking, x.conversation)
				}(i)
			}
			all.Wait()
			for n, i := range ask {
				if n == 0 {
					lostPath = ""
				}
				if answers[i].noConnection {
					lostPath = c.opts.Host.path(ownModelURL) // now: later another way may be chosen
				}
			}
		})
		if !x.current() {
			return nil
		}
		for _, i := range ask {
			if answers[i].took > 0 {
				x.took = answers[i].took
			}
			if answers[i].ok {
				x.answers[prints[i]] = answers[i].event
			}
		}
		results = make([]any, len(answers))
		for i, a := range answers {
			results[i] = a.event
		}
	}
	return &reply{errorCode: errUpstream, done: true, usedPct: -1, modelStatus: -1}
}

// deliver — one request of a step to the chat server. patient — losing it would
// be a pity: a cut is repeated by itself. All the tries have one time limit.
func (c *Controller) deliver(x *exchange, body []byte, patient bool) *reply {
	at, token := c.address(), c.device.Token
	// The journals leave as they are, but the key of the own model never does.
	labels := c.labels
	c.outside(func() { body = labels.withoutOwnKeys(body) })
	deadline := time.Now().Add(c.client.stepLimit)
	for i := 0; ; i++ {
		var r *reply
		relay, viaRelay := x.route.relay, false
		c.outside(func() { r, viaRelay = c.client.chat(x.cut, at, token, body, relay, time.Until(deadline), patient) })
		if viaRelay && !relay {
			x.route.relay = true
			if x.keep && x.current() {
				c.keep() // at once: the model may be asked for minutes yet
			}
		}
		if r != nil || !patient || i >= len(retryDelays) || time.Until(deadline) <= retryDelays[i] || !x.current() {
			return r
		}
		c.outside(func() {
			select {
			case <-c.stop:
			case <-x.cut.Done():
			case <-time.After(retryDelays[i]):
			}
		})
		if !x.current() {
			return nil
		}
	}
}

// addOwnNotice — the provider refused or was not reached.
func (c *Controller) addOwnNotice(r *reply) {
	e := &entry{
		kind: EntryNotice, notice: NoticeOwnModel, text: r.errorMessage, detail: r.detail,
		modelLimit: r.errorCode == errOwnModelLimit, path: r.lostPath,
	}
	if r.retryAfter > 0 {
		e.retryAt = time.Now().Add(r.retryAfter)
	}
	c.add(e)
}

// ─── "Check connection" ───

// ServerCheck — the chat server.
type ServerCheck struct {
	OK bool `json:"ok"`
	// Backup — only the relay answered.
	Backup bool          `json:"backup,omitempty"`
	Took   time.Duration `json:"took_ns"`
	Path   PathKind      `json:"path"`
}

// ModelState — how the check of the model ended.
type ModelState string

const (
	ModelAnswers      ModelState = "answers"
	ModelRefused      ModelState = "refused"       // by the provider
	ModelNoConnection ModelState = "no_connection" // the provider was not reached
	ModelFailed       ModelState = "failed"        // the chat server refused or was lost
)

// ModelCheck — the own model.
type ModelCheck struct {
	State ModelState `json:"state"`
	// Tools — it can call functions; without them it cannot act.
	Tools bool          `json:"tools"`
	Model string        `json:"model,omitempty"` // which one answered
	Took  time.Duration `json:"took_ns,omitempty"`
	Path  PathKind      `json:"path,omitempty"`
	// Offline — the chat server was lost meanwhile. Message — its words, Detail
	// — those of the provider.
	Offline bool       `json:"offline,omitempty"`
	Message string     `json:"message,omitempty"`
	Detail  string     `json:"detail,omitempty"`
	RetryAt *time.Time `json:"retry_at,omitempty"`
}

// LinkCheck — the lines of the check as they get ready.
type LinkCheck struct {
	Running bool `json:"running"`
	// WithModel — the model is checked too; without the server it is not.
	WithModel bool         `json:"with_model"`
	Server    *ServerCheck `json:"server,omitempty"`
	Model     *ModelCheck  `json:"model,omitempty"`
}

// CheckLink checks the chat server and, with in, the own model as entered: a
// conversation of its own that does not touch the current one. show gets every
// new line. Blocks; a check begun before is dropped.
func (c *Controller) CheckLink(in *OwnInput, show func(LinkCheck)) LinkCheck {
	c.CancelCheck()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	run := c.checkRun
	current := func() bool { return run == c.checkRun && !c.stopped() }
	check := LinkCheck{Running: true, WithModel: in != nil}
	tell := func() {
		if current() {
			c.outside(func() { show(check) })
		}
	}
	tell()
	at := c.address()
	c.outside(func() {
		p := c.client.probe(at)
		check.Server = &ServerCheck{OK: p.ok, Backup: p.backup, Took: p.took, Path: c.opts.Host.path(p.url)}
	})
	if in == nil || !check.Server.OK || !current() {
		check.Running = false
		tell()
		return check
	}
	tell()
	check.Model = c.checkOwn(*in.model(true), current)
	check.Running = false
	tell()
	return check
}

// CancelCheck — the screen of the check is closed.
func (c *Controller) CancelCheck() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checkRun++
	c.checks.cancel()
}

func (c *Controller) checkOwn(own ownModel, current func() bool) *ModelCheck {
	if !c.device.Active {
		// The server takes a step only from a token it knows; the chat stays off.
		if _, r := c.register(""); !r.OK {
			return &ModelCheck{State: ModelFailed, Offline: r.Offline, Message: r.Message}
		}
	}
	x := &exchange{
		conversation: "c_" + randomString(conversationAlphabet, 24), seq: 1,
		mode:    func() *ownModel { copied := own; return &copied },
		answers: map[string]map[string]any{}, models: c.checks, queue: &modelQueue{}, checking: true, current: current, cut: context.Background(),
		route: &route{relay: c.route.relay}, // its answers do not move the conversation
	}
	x.body = marshalText(map[string]any{
		"v": protocolVersion, "conversation": x.conversation, "seq": x.seq, "app": c.app(),
		"delimiter": "⟦check⟧", "events": []any{map[string]any{"type": evCheckModel}},
	})
	r := c.exchange(x)
	if r == nil {
		return &ModelCheck{State: ModelFailed, Offline: true}
	}
	m := &ModelCheck{State: ModelFailed, Took: x.took, Message: r.errorMessage, Detail: r.detail}
	if r.retryAfter > 0 {
		m.RetryAt = timePtr(time.Now().Add(r.retryAfter))
	}
	m.Path = r.lostPath
	if m.Path == "" {
		c.outside(func() { m.Path = c.opts.Host.path(ownModelURL) })
	}
	tools, answered := r.check["tools"].(bool)
	switch {
	case r.lostPath != "":
		m.State = ModelNoConnection
	case answered:
		m.State, m.Tools, m.Model = ModelAnswers, tools, textOf(r.check, "model")
	case r.modelStatus >= 0:
		m.State = ModelRefused
	}
	return m
}

// register binds this computer to the chat server; no code — for an own model.
// used — spent of the limit of the code.
func (c *Controller) register(code string) (used int, result ActivateResult) {
	if c.device.Token == "" {
		token, err := newToken()
		if err != nil {
			return 0, ActivateResult{Code: "storage", Message: err.Error()}
		}
		// The token goes to the disk before the request: the answer may be lost,
		// and the repeat must go with the same one.
		c.device.Token = token
		c.store.writeDevice(c.device)
		c.outside(func() { err = c.store.flush() })
		if err != nil {
			c.device.Token = ""
			return 0, ActivateResult{Code: "storage", Message: err.Error()}
		}
	}
	var r *reply
	at, token, app, relay := c.address(), c.device.Token, c.app(), c.route.relay
	c.outside(func() { r = c.client.activate(at, strings.TrimSpace(code), token, app, relay) })
	switch {
	case r == nil:
		return 0, ActivateResult{Offline: true}
	case r.errorCode != "":
		return 0, ActivateResult{Code: r.errorCode, Message: r.errorMessage}
	case r.usedPct > 0:
		used = r.usedPct
	}
	return used, ActivateResult{OK: true}
}

// welcome — the chat has been turned on: a clean conversation, the assistant
// greets first.
func (c *Controller) welcome() {
	c.clear(false)
	c.next = append(c.next, event{"type": evStart})
	c.startPump()
}

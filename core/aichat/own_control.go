package aichat

import (
	"context"
	"crypto/sha256"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"time"
)

// ─── the own model: what the window sees and does ───

// OwnView — the connected own model; the key is not here, see OwnForm.
type OwnView struct {
	// On — it answers; false — the promo code does.
	On bool `json:"on"`
	// Service, Address and Name — whom it asks; Name — "Google" or the host of a
	// custom address. LimitsPage — where the limits of the key are seen, "" — not
	// known.
	Service    string `json:"service"`
	Address    string `json:"address"`
	Name       string `json:"name"`
	LimitsPage string `json:"limits_page,omitempty"`
	// Place — see OwnInput.Place.
	Place string `json:"-"`
	// Level — the strength in force: the chosen one may have no models. Levels —
	// what it is chosen from, Low first.
	Level  Level      `json:"level"`
	Levels []OwnLevel `json:"levels"`
	// Models — who is asked, in turn.
	Models []string `json:"models"`
	// ViaServer — the L×Box server asks the service; ServerName — see
	// OwnInput.ServerName.
	ViaServer  bool   `json:"via_server"`
	ServerName string `json:"server_name,omitempty"`
	// Checks — the last outcome of every model since the start of the launcher.
	Checks map[string]ModelCheck `json:"checks,omitempty"`

	Today        Used            `json:"today"`
	TodayByModel map[string]Used `json:"today_by_model"`
	Conversation Used            `json:"conversation"`
}

// OwnInput — what is entered on the screen of the own model.
type OwnInput struct {
	Service string // "" — Google
	// Address — of a custom service, as entered.
	Address string
	Key     string
	// Level — "" keeps the saved one, Low for a new service: it is chosen in the
	// chat.
	Level Level
	// Models — the queues; nil — those of the service.
	Models map[Level][]string
	// ViaServer — "Go through the L×Box server"; without a ServerName it does
	// nothing.
	ViaServer bool
}

func (i OwnInput) model(on bool) *ownModel {
	s := OwnServiceOf(i.Service)
	o := &ownModel{Service: s.ID, Key: CleanKey(i.Key), Level: validOwnLevel(i.Level), On: on, Via: i.ViaServer}
	if s.Custom {
		o.Address = CleanAddress(i.Address)
	}
	if m := cleanModels(i.Models); i.Models != nil && !reflect.DeepEqual(m, cleanModels(s.Models)) {
		o.Models = m
	}
	return o
}

// Queue — the models of a level.
func (i OwnInput) Queue(l Level) []string { return append([]string(nil), i.model(false).models(l)...) }

// Changed — the queues are not those of the service.
func (i OwnInput) Changed() bool { return i.model(false).Models != nil }

// Ready — it can be checked and connected.
func (i OwnInput) Ready() bool { return i.model(false).ready() }

// Name — what the texts call the service.
func (i OwnInput) Name() string { return i.model(false).name() }

// Place — whom a key is given to: with another place the key is another one.
func (i OwnInput) Place() string { return i.model(false).place() }

func (o ownModel) input() OwnInput {
	return OwnInput{Service: o.Service, Address: strings.TrimRight(o.base(), "/"), Key: o.Key, Level: o.nearestLevel(), Models: o.Models, ViaServer: o.Via}
}

func (c *talk) ownView() *OwnView {
	own := c.device.Own
	if own == nil {
		return nil
	}
	v := &OwnView{
		On: c.mode() != nil, Service: own.Service, Address: own.base(), Name: own.name(), Place: own.place(), LimitsPage: own.service().LimitsPage,
		Level: own.nearestLevel(), Levels: own.levels(), Models: own.queue(), Checks: c.checkedOwn.of(*own),
		ViaServer: own.serverAsks(), ServerName: own.input().ServerName(),
	}
	now, usage := time.Now(), c.usage()
	v.TodayByModel, v.Conversation = usage.on(now), c.used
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

// OwnForm — what the screen opens with: the connected model or the service it
// was left at. connected — which of the two.
func (c *Controller) OwnForm() (in OwnInput, connected bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if own := c.device.Own; own != nil {
		return own.input(), true
	}
	service, _, _ := strings.Cut(c.device.OwnChosen, " ")
	if own := c.device.savedOwn(c.device.OwnChosen); own != nil {
		return own.input(), false
	}
	return c.savedForm(service, "")
}

// OwnFormOf — the saved key and queues of a service: of a custom one by the
// origin of the address, by an empty address — those used last.
func (c *Controller) OwnFormOf(service, address string) (in OwnInput, connected bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	return c.savedForm(service, address)
}

func (c *Controller) savedForm(service, address string) (OwnInput, bool) {
	s := OwnServiceOf(service)
	own := ownModel{Service: s.ID, Level: LevelLow}
	if s.Custom {
		own.Address = CleanAddress(address)
	}
	saved := c.device.savedOwn(own.place())
	if s.Custom && strings.TrimSpace(address) == "" {
		for i := range c.device.OwnKept {
			if o := c.device.OwnKept[i]; o.Service == s.ID {
				saved = &o
			}
		}
		if c.device.Own != nil && c.device.Own.Service == s.ID {
			saved = c.device.Own
		}
	}
	if saved == nil {
		return own.input(), false
	}
	in := saved.input()
	if own.Address != "" {
		in.Address = own.Address // the path is as entered, the key is of the origin
	}
	return in, saved == c.device.Own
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
	for _, t := range c.talks {
		if !t.asleep {
			t.hideKeys()
		}
	}
}

func (c *talk) hideKeys() {
	c.labels.collectValue(c.device.Token, OriginOther, "")
	c.labels.collectValue(c.device.Code, OriginOther, "")
	for _, key := range c.device.ownKeys() {
		c.labels.hideOwnKey(key)
	}
}

// ConnectOwn connects an own model; a chat that is off is turned on by it. The
// answers are those of Activate. Blocks for the time of the request.
func (c *Controller) ConnectOwn(in OwnInput) ActivateResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	own := in.model(true)
	c.savedLevel(in, own)
	if c.entering || !own.ready() {
		return ActivateResult{Code: errBadRequest}
	}
	c.entering = true
	defer func() { c.entering = false }()
	talking, was := c.device.Active, c.mode() != nil
	if !talking {
		if _, r := c.register(""); !r.OK {
			return r
		}
		c.newAccount()
		c.device.Active, c.device.OwnOnly = true, true
	}
	// A light model errs more often: every change waits for a card. Once, at
	// connecting; from then on it is up to the person.
	first := !talking || c.device.Own == nil
	free := c.device.Permissions.Bypass || c.device.Permissions.Change
	if first {
		c.device.Permissions.Bypass, c.device.Permissions.Change = false, false
	}
	if was := c.device.Own; was != nil && was.place() != own.place() {
		c.device.keepOwn(*was)
	}
	c.device.dropOwn(own.place())
	c.device.Own, c.device.OwnChosen = own, own.place()
	c.store.writeDevice(c.device)
	if !talking {
		c.welcome()
		return ActivateResult{OK: true}
	}
	if first && free {
		c.now.add(&entry{kind: EntryAsksFirst})
	}
	c.modeChanged(!was)
	return ActivateResult{OK: true}
}

func (c *Controller) savedLevel(in OwnInput, own *ownModel) {
	if saved := c.device.savedOwn(own.place()); in.Level == "" && saved != nil {
		own.Level = saved.Level
	}
}

// KeepOwn saves what is entered on the screen. The connected model takes it at
// once, an answer that has begun is finished with the old key; another service
// or another origin of the address is saved beside it and the chat does not use
// it before Connect. An empty field does not erase the key or the models of the
// connected model and does erase those of the others.
func (c *Controller) KeepOwn(in OwnInput) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	typed, place := in.model(false), in.Place()
	c.savedLevel(in, typed)
	chosen := c.device.OwnChosen != place && !(c.device.OwnChosen == "" && place == ServiceGoogle)
	switch saved := c.device.savedOwn(place); {
	case typed.base() == "": // no address yet: there is nothing to tie a key to
	case saved != nil && saved == c.device.Own:
		typed.On = saved.On
		if typed.Key == "" {
			typed.Key = saved.Key
		}
		if !typed.ready() {
			typed.Models = saved.Models
		}
		if !saved.equal(*typed) {
			c.device.Own, chosen = typed, true
		}
	case saved == nil || !saved.equal(*typed):
		if saved != nil || typed.Key != "" || typed.Models != nil || typed.Address != "" {
			c.device.keepOwn(*typed)
			chosen = true
		}
	}
	if !chosen {
		return
	}
	c.device.OwnChosen = place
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

func (c *talk) usePromo() {
	c.mu.Lock()
	ok := !c.busy && c.readOnly() == "" && c.setOwnOn(false)
	c.mu.Unlock()
	if ok {
		c.retry()
	}
}

// RemoveOwn deletes the key of the connected model, those of the other services
// stay. With a promo code the chat goes on with it, the conversation stays;
// without one the chat is turned off. Blocks; false — no connection, nothing has
// changed.
func (c *Controller) RemoveOwn() bool {
	c.CancelCheck()
	c.mu.Lock()
	place := ""
	if c.device.Own != nil {
		place = c.device.Own.place()
	}
	if !c.hasPromo() {
		c.mu.Unlock()
		return c.turnOff(place)
	}
	defer c.mu.Unlock()
	if c.device.Own != nil {
		c.device.Own, c.device.OwnChosen = nil, place
		c.store.writeDevice(c.device)
		c.modeChanged(true)
	}
	return true
}

// DeleteOwn deletes the key of the service and the address of in with what is
// saved for them. That of the connected model is deleted by RemoveOwn; without
// the others the chat goes on as it was. Blocks; false — there is no key or no
// connection, nothing has changed.
func (c *Controller) DeleteOwn(in OwnInput) bool {
	c.mu.Lock()
	c.load()
	place := in.Place()
	if own := c.device.Own; own != nil && own.place() == place {
		c.mu.Unlock()
		return c.RemoveOwn()
	}
	defer c.mu.Unlock()
	if saved := c.device.savedOwn(place); saved == nil || saved.Key == "" {
		return false
	}
	c.device.dropOwn(place)
	if c.device.OwnChosen == place { // the address goes too
		c.device.OwnChosen = placeOf(in.Service, "")
	}
	if c.checkedOwn.place == place {
		c.checkedOwn = ownChecks{}
	}
	c.store.writeDevice(c.device)
	c.keepAll() // the place of the key in the table of labels
	c.changed()
	return true
}

// WithoutOwnKey — a text for a file that is given to others.
func (c *Controller) WithoutOwnKey(text string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.now.labels.withoutOwnKeys([]byte(text)))
}

// modeChanged — restart: the steps on their way do not wait for the own model.
func (c *Controller) modeChanged(restart bool) {
	if restart {
		for _, t := range c.talks {
			t.models.cancel()
		}
	}
	c.hideChatKeys()
	c.keepAll()
	c.changed()
}

func (c *Controller) keepAll() {
	for _, t := range append([]*talk(nil), c.talks...) {
		t.keep()
	}
}

// countUsage — a request reached the provider.
func (c *Controller) countUsage(model string, tokens int, conversation string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.addUsage(model, Used{1, tokens}, conversation)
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
	// long — a summary of the conversation: it takes minutes.
	long bool
	// noModel — nobody needs the answer (Stop): the model is not asked.
	noModel bool
	// cut — its end drops the request to the chat server.
	cut     context.Context
	current func() bool
	route   *route
	// keep — the conversation may be written to the disk in the middle of the step.
	keep bool

	took time.Duration // of the last answer of the provider
	sent *Sent         // the request of that answer
}

// newQueue — the next question to the own model begins with the first one.
func (c *talk) newQueue() {
	c.queue, c.queueOwn = &modelQueue{}, ownModel{}
	if c.device.Own != nil {
		c.queueOwn = *c.device.Own
	}
}

func (c *talk) post(s *step, quiet bool, current func() bool) *reply {
	// A repeat of the same step does not begin the queue again.
	if s != c.queueStep && (s.only(evStart) || hasEvent(s.events, evMessage, evCompress)) || c.queue == nil ||
		// Another service, key or list since: how far the old one went says nothing.
		c.device.Own != nil && !c.device.Own.sameWay(c.queueOwn) {
		c.newQueue()
	}
	c.queueStep = s
	if s.answers == nil {
		s.answers = map[string]map[string]any{}
	}
	return c.exchange(&exchange{
		body: s.body, conversation: c.id, seq: c.seq, answers: s.answers, models: c.models, queue: c.queue,
		patient: hasEvent(s.events, evResults, evData, evRunCancelled, evContinue, evCompress), long: s.only(evCompress), current: current,
		noModel: s.stopped, cut: c.cut,
		route: c.route, keep: !quiet,
		mode: func() *ownModel {
			own := c.mode()
			if own != nil && own.sameWay(c.queueOwn) {
				own.Level = c.queueOwn.Level // the strength changed since is for the next message
			}
			return own
		},
	})
}

// withOwn — the request marked with the mode; a repeat gives the same bytes.
func withOwn(body []byte, own *ownModel) []byte {
	if own == nil {
		return body
	}
	out := append([]byte{}, body[:len(body)-1]...)
	out = append(out, `,"own_model":`...)
	out = append(out, marshalText(own.forServer())...)
	return append(out, '}')
}

func (c *talk) exchange(x *exchange) *reply {
	own := x.mode() // the step is finished by the same model
	var results []any
	var prints []string
	// failed — refusals the server did not wait for: after errModelLost they go
	// to it at once.
	failed := map[string]map[string]any{}
	// last — what the launcher asked of the provider last: its refusal or a break.
	last, lost := reply{}, 0
	for round := 0; round < maxModelRounds; round++ {
		if now := x.mode(); (now == nil) != (own == nil) || now != nil && now.serverAsks() != own.serverAsks() {
			own, results, last = now, nil, reply{} // the step begins again in the other mode
		}
		body := x.body
		if results != nil {
			body = marshalText(map[string]any{
				"v": protocolVersion, "conversation": x.conversation, "seq": x.seq, "app": c.app(),
				"delimiter": c.labels.delimiter,
				"events":    []any{}, "model_results": results,
			})
		}
		r := c.deliver(x, body, own, x.patient || results != nil)
		if r != nil {
			c.countServer(x.conversation, x.seq, r.ownUsed) // of a late answer too
		}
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
				r.lostPath, r.lostExit = last.lostPath, last.lostExit
			}
			if own != nil {
				words := last.words
				r.provider, r.words, r.askedModel = own.name(), words, last.askedModel
				r.placeRefused, r.placePath, r.placeExit = last.placeRefused, last.placePath, last.placeExit
				r.detail = hideKey(r.detail, own.Key, true)
				// The chat server gives no words back when it takes a refusal for a
				// bad key.
				byKey := r.modelStatus == http.StatusUnauthorized || r.modelStatus == http.StatusForbidden
				if r.detail == "" && (byKey || own.service().Custom && r.modelStatus > 0) {
					r.detail = words
				}
			}
			return r
		}
		if own == nil || own.serverAsks() {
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
					last = reply{}
				}
				last.askedModel, last.words = answers[i].model, answers[i].words
				// Now: later another way may be chosen.
				if answers[i].noConnection {
					last.lostPath, last.lostExit = c.opts.Host.way(asked.base(), answers[i].sent)
				}
				if answers[i].place {
					last.placeRefused = true
					last.placePath, last.placeExit = c.opts.Host.way(asked.base(), answers[i].sent)
				}
			}
		})
		if !x.current() {
			return nil
		}
		for _, i := range ask {
			if answers[i].took > 0 {
				x.took, x.sent = answers[i].took, answers[i].sent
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
func (c *talk) deliver(x *exchange, body []byte, own *ownModel, patient bool) *reply {
	at, token := c.address(), c.device.Token
	// The journals leave as they are, but the key of the own model does not; the
	// mode is written after it, with the key when the server asks the service.
	labels := c.labels
	c.outside(func() { body = withOwn(labels.withoutOwnKeys(body), own) })
	limit := c.client.stepLimit
	if own != nil && own.serverAsks() {
		limit = limit * 8 / 5 // the server tries the models: up to 25 s each, up to 50 the last one
	} else if x.long {
		limit = limit * 6 / 5
	}
	deadline := time.Now().Add(limit)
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
func (c *talk) addOwnNotice(r *reply) {
	e := &entry{
		kind: EntryNotice, notice: NoticeOwnModel, text: r.errorMessage, detail: r.detail,
		modelLimit: r.errorCode == errOwnModelLimit, path: r.lostPath, exit: r.lostExit, provider: r.provider,
		model: r.askedModel,
	}
	if e.path == "" && r.placeRefused {
		e.path, e.exit, e.answered = r.placePath, r.placeExit, true
	}
	if own := c.mode(); own != nil {
		e.askServer = own.offersServer(r)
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
	Exit   *PathExit     `json:"exit,omitempty"`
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
	Model string        `json:"model,omitempty"` // which one was asked
	Took  time.Duration `json:"took_ns,omitempty"`
	Path  PathKind      `json:"path,omitempty"`
	Exit  *PathExit     `json:"exit,omitempty"`
	// AskServer — see Entry.
	AskServer string `json:"ask_server,omitempty"`
	// Offline — the chat server was lost meanwhile. Message — its words, Detail
	// — those of the provider.
	Offline bool `json:"offline,omitempty"`
	// Stops — the reason is not of this model: the key, the connection, the chat
	// server; the models after it were not asked.
	Stops   bool       `json:"stops,omitempty"`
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
	// Provider — the name of the service of the own model.
	Provider string `json:"provider,omitempty"`
	// Models — an outcome for every model asked so far, in turn. Model — for the
	// service as a whole: the one the check stopped at, the first one that fits or
	// the last one.
	Models []ModelCheck `json:"models,omitempty"`
	Model  *ModelCheck  `json:"model,omitempty"`
}

// ownChecks — the outcomes of the models of one key at one address.
type ownChecks struct {
	place, key string
	via        bool // asked by the L×Box server
	models     map[string]ModelCheck
}

func (k ownChecks) of(own ownModel) map[string]ModelCheck {
	if k.place != own.place() || k.key != own.Key || k.via != own.serverAsks() {
		return nil
	}
	out := map[string]ModelCheck{}
	for name, m := range k.models {
		out[name] = m
	}
	return out
}

// OwnChecks — the last outcomes of the models for the entered key and address.
func (c *Controller) OwnChecks(in OwnInput) map[string]ModelCheck {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.checkedOwn.of(*in.model(false))
}

// ListModels asks the service for its models with the entered key. Blocks for
// the time of the request, holds nothing.
func (c *Controller) ListModels(ctx context.Context, in OwnInput) ModelList {
	own := *in.model(false)
	if own.Key == "" || own.base() == "" {
		return ModelList{State: ListNone, Address: own.base()}
	}
	return c.checks.list(ctx, own)
}

func (c *talk) checkLinkOf(in *OwnInput, show func(LinkCheck)) LinkCheck {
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
		check.Server = &ServerCheck{OK: p.ok, Backup: p.backup, Took: p.took}
		check.Server.Path, check.Server.Exit = c.opts.Host.way(p.url, p.sent)
	})
	if in == nil || !check.Server.OK || !current() {
		check.Running = false
		tell()
		return check
	}
	own := *in.model(true)
	check.Provider = own.name()
	tell()
	if !own.ready() {
		check.Running = false
		tell()
		return check
	}
	if !c.device.Active {
		// The server takes a step only from a token it knows; the chat stays off.
		if _, r := c.register(""); !r.OK {
			check.Model = &ModelCheck{State: ModelFailed, Offline: r.Offline, Message: r.Message}
			check.Running = false
			tell()
			return check
		}
	}
	outcomes := ownChecks{place: own.place(), key: own.Key, via: own.serverAsks(), models: map[string]ModelCheck{}}
	for _, name := range own.all() {
		one := own
		one.Level, one.Models = LevelLow, map[Level][]string{LevelLow: {name}}
		m, more := c.checkOwn(one, current)
		if !current() {
			break
		}
		m.Model, m.Stops = name, !more
		// A new slice: the one before is being drawn.
		check.Models = append(append([]ModelCheck(nil), check.Models...), m)
		if check.Model == nil || !check.Model.Tools || m.Stops {
			this := m
			check.Model = &this
		}
		outcomes.models[name] = m
		c.Controller.checkedOwn = outcomes.copied()
		tell()
		if !more {
			break
		}
	}
	check.Running = false
	c.changed()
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

func (k ownChecks) copied() ownChecks {
	out := ownChecks{place: k.place, key: k.key, via: k.via, models: map[string]ModelCheck{}}
	for name, m := range k.models {
		out.models[name] = m
	}
	return out
}

// checkOwn — one model. more — it makes sense to check the next one: the key is
// accepted and there is a connection.
func (c *talk) checkOwn(own ownModel, current func() bool) (m ModelCheck, more bool) {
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
		return ModelCheck{State: ModelFailed, Offline: true}, false
	}
	m = ModelCheck{State: ModelFailed, Took: x.took, Message: r.errorMessage, Detail: r.detail}
	if r.retryAfter > 0 {
		m.RetryAt = timePtr(time.Now().Add(r.retryAfter))
	}
	m.AskServer = own.offersServer(r)
	m.Path, m.Exit = r.lostPath, r.lostExit
	switch {
	case own.serverAsks():
		m.Path = PathServer
	case m.Path == "":
		c.outside(func() { m.Path, m.Exit = c.opts.Host.way(own.base(), x.sent) })
	}
	tools, answered := r.check["tools"].(bool)
	switch {
	case r.lostPath != "":
		m.State = ModelNoConnection
	case answered:
		m.State, m.Tools, more = ModelAnswers, tools, true
	case r.modelStatus >= 0:
		m.State = ModelRefused
		// 403 of a custom address may be about this model only.
		more = r.errorCode != errOwnModelKey || own.service().Custom && r.modelStatus == http.StatusForbidden
	}
	return m, more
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
	at, token, app, relay := c.address(), c.device.Token, c.app(), c.now.route.relay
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
	c.closed = false
	t := c.fresh()
	c.show(t)
	c.hideChatKeys()
	t.next = append(t.next, event{"type": evStart})
	t.startPump()
	c.changed()
}

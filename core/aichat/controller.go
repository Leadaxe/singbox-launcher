package aichat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

const (
	// rateAfter — silence after which the rating is asked.
	rateAfter = 30 * time.Minute
	// keepFor — the server keeps a conversation as long.
	keepFor = 30 * 24 * time.Hour
	// maxStepBytes — the answers of the computer in one step: the server has a
	// limit of the whole request.
	maxStepBytes = 1536 << 10

	minLater = 60 * time.Second
	maxLater = 7200 * time.Second

	conversationAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
)

// retryDelays — a change may cut the connection (a restart of the VPN): the
// results are sent again without the person.
var retryDelays = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second}

// Options of the controller.
type Options struct {
	API    LocalAPI
	Layout paths.Layout
	Host   Host
	// Guard puts the settings back; nil — there are no snapshots.
	Guard Guard
	// Transport for the chat server; nil — the default one.
	Transport http.RoundTripper
	// ModelTransport for the own model; nil — Transport.
	ModelTransport http.RoundTripper
}

// step — a sent step without an answer: a repeat goes with the same bytes.
type step struct {
	events   []event
	body     []byte
	withHelp bool
	// stopped — dropped by the person: it is repeated only to learn whether the
	// server took it, the answer is not shown.
	stopped bool
	answers map[string]map[string]any // of the own model, see exchange
}

func (s *step) only(kind string) bool { return len(s.events) == 1 && s.events[0].kind() == kind }

func hasEvent(events []event, kinds ...string) bool {
	for _, e := range events {
		for _, k := range kinds {
			if e.kind() == k {
				return true
			}
		}
	}
	return false
}

// Controller leads the conversations. It lives in the process, not in the
// window. The mutex is one for all of them, it is held by every method and is
// let go only for the time of slow work (the network, the calls, the disk), see
// outside.
type Controller struct {
	opts   Options
	client *chatClient
	store  *store

	mu       sync.Mutex
	loaded   bool
	device   deviceState
	closed   bool // the code was revoked while the person was in the chat
	entering bool // an activation is on its way
	entered  bool // the window has been opened

	addressAsked bool
	lockedUntil  time.Time
	unlock       *time.Timer

	// The conversations, see chats.go. now — the one on the screen, never nil;
	// it is in talks too.
	talks     []*talk
	now       *talk
	lastID    int64  // of the entries of all of them
	answersOf string // whose answers are left on the disk

	// The settings are changed by one conversation at a time, see takeTurn.
	// changing — whose turn it is; line — who waits, moved is closed when they are
	// to look again.
	changing *talk
	line     []*talk
	moved    chan struct{}

	// The own model, see own_control.go. checks — for "Check connection", apart
	// from the conversations.
	checks     *modelCaller
	checkRun   int
	checkedOwn ownChecks     // the last outcomes, see OwnChecks
	counted    []countedStep // see countServer

	// The way back, see undo.go. The snapshots are one for all: at most one
	// conversation has held and at most one has undo.
	guard   Guard
	times   guardTimes
	network func() bool
	leftAt  time.Time     // when the window was closed; zero — it is open
	dropped chan struct{} // closed when the last deletion of a snapshot is done

	listeners  map[int]func()
	listenerID int
	signal     chan struct{}

	// The poll, see poll.go. pollAgain — a conversation was finished meanwhile.
	clock              func() time.Time // of the wall
	random             func(n int64) int64
	sleeps             func() bool
	polling, pollAgain bool
	askedOnce          bool      // since the start of the launcher
	vpnAt, retryAt     time.Time // see VPNConnected; zero — there is nothing to repeat
	shownChanged       bool      // device.Shown is to be written

	// The L×Box chat, see lxbox.go and news.go.
	letters *letters
	news    *news

	stop     chan struct{}
	stopOnce sync.Once
}

// talk — a conversation. Whatever slow it does goes on when another one is put
// on the screen.
type talk struct {
	*Controller

	// key — its number in the list and the name of its file; id may change, see
	// onError.
	key     string
	title   string
	last    time.Time // the last exchange with the server
	account string    // see deviceState.Account
	gone    bool      // see chatHead
	unseen  bool
	draft   string
	// See chatHead. stateRev changes with every word of the person about it: an
	// answer of the server to what was asked before is late.
	state    ChatState
	closing  int // chatHead.Finish
	wrote    MessageFrom
	stateRev int
	// letterOf — the conversation the letters here were written into, see
	// letters.go; empty — an ordinary one.
	letterOf string
	// compressedAt — when the conversation was compressed last, by the clock of the
	// server; compressedOwn — by the person, the time is of this computer.
	compressedAt  time.Time
	compressedOwn bool
	// resumeCompress — the launcher was closed in the middle, see resumeReads.
	resumeCompress bool
	used           Used // of the own model
	// asleep — only the head was read; broken — the file cannot be read; dead —
	// erased: nothing is written; deleted — erased once its changes are done.
	asleep, broken, dead, deleted bool
	head                          chatHead // as read
	extra                         map[string]json.RawMessage

	busy    bool
	status  string
	entries []*entry

	id       string
	route    *route
	labels   *secretLabels
	secrets  *secretCollector
	runner   *batchRunner
	snapshot *snapshotBuilder
	consent  kindSet
	seq      int
	epoch    int // another conversation: slow work of the previous one is dropped
	step     *step
	next     []event
	weights  map[uintptr]weighed // see weight; of the records in next and in carry
	asks     []ask               // of the last answer, not done yet
	// refused — the server answered the last step by closing the chat or by a
	// limit: what it did not take waits, a kept notice says why.
	refused bool

	laterAt   time.Time
	laterText string
	rateAt    time.Time
	rated     bool
	alarm     *time.Timer

	models    *modelCaller
	queue     *modelQueue
	queueOwn  ownModel // for whom the queue was begun
	queueStep *step

	phase     GuardPhase
	held      *heldStep
	undo      *undoPoint
	undoTimer *time.Timer
	lateTimer *time.Timer
	// outdated — nothing was sent since the changes were undone: a batch written
	// for the undone state must not run.
	outdated bool
	// midBatch — a batch is not done: its next part runs or waits.
	midBatch bool
	// again — something is to be sent after the check or the restore.
	again bool

	// "Stop". turn changes with it: what was begun in the previous one does not
	// go on. halted — nothing was begun since. quiet — an aside event is on its
	// way, there is nothing to stop. cut ends the request to the chat server.
	turn   int
	halted bool
	quiet  bool
	cut    context.Context
	cutNow context.CancelFunc
}

func newCut() (context.Context, context.CancelFunc) {
	return context.WithCancel(context.Background())
}

// New makes a controller. Nothing is read or sent until Load, Open or
// Activate.
func New(opts Options) *Controller {
	if opts.ModelTransport == nil {
		opts.ModelTransport = opts.Transport
	}
	c := &Controller{
		opts:      opts,
		client:    newChatClient(opts.Transport, wireVersion(opts.Host.Version)),
		store:     newStore(opts.Layout),
		device:    newDeviceState(),
		listeners: map[int]func(){},
		signal:    make(chan struct{}, 1),
		stop:      make(chan struct{}),
		moved:     make(chan struct{}),
		guard:     opts.Guard,
		times:     defaultGuardTimes,
		network:   hasNetwork,
		clock:     wallClock,
		random:    randomUpTo,
		sleeps:    platform.IsSleeping,
		letters:   &letters{},
		news:      &news{},
	}
	c.checks = newModelCaller(opts.ModelTransport, wireVersion(opts.Host.Version), c.countUsage)
	c.checks.checking = true
	c.now = c.newTalk()
	go c.notifyLoop()
	return c
}

// Close stops the timers and writes everything to the disk.
func (c *Controller) Close() {
	c.stopOnce.Do(func() {
		c.mu.Lock()
		for _, t := range c.talks {
			t.halt()
		}
		c.checkRun++
		c.checks.cancel()
		stopTimer(c.unlock)
		if c.loaded {
			c.keepNews() // the hours of the VPN
		}
		c.mu.Unlock()
		close(c.stop)
		_ = c.store.flush() // logged by the store
	})
}

func stopTimer(t *time.Timer) {
	if t != nil {
		t.Stop()
	}
}

// ─── subscription ───

// Subscribe calls f after every change, in a goroutine of the chat; changes
// that come together make one call. The result unsubscribes.
func (c *Controller) Subscribe(f func()) (unsubscribe func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.listenerID++
	id := c.listenerID
	c.listeners[id] = f
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.listeners, id)
	}
}

func (c *Controller) changed() {
	select {
	case c.signal <- struct{}{}:
	default: // a call is already due
	}
}

func (c *Controller) notifyLoop() {
	for {
		select {
		case <-c.stop:
			return
		case <-c.signal:
		}
		c.mu.Lock()
		list := make([]func(), 0, len(c.listeners))
		for _, f := range c.listeners {
			list = append(list, f)
		}
		c.mu.Unlock()
		for _, f := range list {
			f()
		}
	}
}

// outside lets the mutex go for the time of f. After it the conversation may
// be another one: check the epoch.
func (c *Controller) outside(f func()) {
	c.mu.Unlock()
	defer c.mu.Lock()
	f()
}

// ─── what the window sees ───

// View — the chat at one moment, a copy.
type View struct {
	Loaded bool `json:"loaded"`
	// Active — the chat is turned on: with a promo code (HasPromo) or an own
	// model.
	Active   bool `json:"active"`
	HasPromo bool `json:"has_promo"`
	// Own — the connected own model, nil — there is none.
	Own *OwnView `json:"own_model,omitempty"`
	// HasOwnKeys — keys of own models are saved, connected or not: TurnOff erases
	// all of them.
	HasOwnKeys bool `json:"has_own_keys"`
	// Closed — the code was revoked while the person was in the chat: the
	// conversation stays on the screen, the input gives way to "Enter another
	// code" (EnterAnotherCode).
	Closed bool `json:"closed"`
	// Busy — the chat waits for the server or runs calls: three dots.
	Busy bool `json:"busy"`
	// Status — what the assistant is doing now, a line of the server; empty —
	// not said. Not a part of the conversation.
	Status string `json:"status,omitempty"`
	// CanWrite — Send will take a message. It is so while the assistant is at
	// work too: the message goes with the nearest step, what was not begun by
	// then is not done.
	CanWrite bool `json:"can_write"`
	// CanStop — the assistant is at work or waits for a card: Stop will work.
	CanStop bool `json:"can_stop"`
	// CanRetry — Retry has something to send.
	CanRetry bool `json:"can_retry"`
	// Applying — calls run in some conversation: the chat is not to be turned off.
	Applying bool `json:"applying"`
	// Phase — the launcher checks the link after changes or undoes them.
	Phase GuardPhase `json:"phase,omitempty"`
	// CanUndo — UndoAll will work; UndoSince — the settings of what moment it
	// brings back, nil — there is no way back.
	CanUndo   bool       `json:"can_undo"`
	UndoSince *time.Time `json:"undo_since,omitempty"`
	// LockedUntil — a limit closes the input until this time.
	LockedUntil *time.Time `json:"locked_until,omitempty"`
	// Unseen — the assistant answered or waits for a decision here and the window
	// has not been looked at since.
	Unseen bool `json:"unseen"`
	// UsedPercent — spent of the limit of the code; nil — not known.
	UsedPercent *int        `json:"used_percent,omitempty"`
	Level       Level       `json:"level"`
	Permissions Permissions `json:"permissions"`
	// SupportID — the number of this computer in the chat, LX-XXXX-XXXX.
	SupportID    string `json:"support_id,omitempty"`
	Conversation string `json:"conversation,omitempty"`
	// Chat — its number in the list, see Chats. ReadOnly — why it cannot be
	// continued.
	Chat     string   `json:"chat"`
	ReadOnly ReadOnly `json:"read_only,omitempty"`
	// State — finished: a new message opens it again. CanFinish — FinishChat will
	// work.
	State     ChatState `json:"state"`
	CanFinish bool      `json:"can_finish"`
	// CompressBlock and Compressing — see Chat.
	CompressBlock CompressBlock `json:"compress_block,omitempty"`
	Compressing   bool          `json:"compressing"`
	Entries       []Entry       `json:"entries"`
}

func (c *talk) view() View {
	v := View{
		Loaded: c.loaded, Active: c.device.Active, HasPromo: c.hasPromo(), Own: c.ownView(), HasOwnKeys: len(c.device.ownKeys()) > 0, Closed: c.closed,
		Busy: c.busy || c.working(), Status: c.status, CanWrite: c.canWrite(), CanStop: c.canStop(),
		Chat: c.key, ReadOnly: c.readOnly(), State: c.currentState(), CanFinish: c.canFinish(),
		CompressBlock: c.compressBlock(), Compressing: c.compressing(),
		CanRetry: c.readOnly() == "" && !c.busy && !c.locked() && !c.working() && !c.cardWaits() && c.device.Active &&
			(c.step != nil || c.hasToSend() || len(c.asks) > 0 || c.unchecked()),
		Phase: c.phase, CanUndo: c.canUndo(), Unseen: c.unseen, Level: c.device.Level,
		Permissions: c.device.Permissions, SupportID: c.supportID(), Conversation: c.id,
		Entries: make([]Entry, 0, len(c.entries)),
	}
	if c.locked() {
		v.LockedUntil = timePtr(c.lockedUntil)
	}
	if c.device.UsedPct != nil {
		pct := *c.device.UsedPct
		v.UsedPercent = &pct
	}
	for _, t := range c.talks {
		v.Applying = v.Applying || t.applying()
	}
	offers := c.offersUndo()
	for _, e := range c.entries {
		if e.raw != nil {
			continue
		}
		view := e.view()
		view.OffersUndo = e == offers
		view.CannotUndo = view.CannotUndo || e.kind == EntryRun && c.guard == nil
		v.Entries = append(v.Entries, view)
	}
	if c.undo != nil {
		v.UndoSince = timePtr(c.undo.Since)
	}
	return v
}

// Unseen — there is something unseen in any conversation or in the L×Box chat; cheap, for the tray and
// the tab of the chat.
func (c *Controller) Unseen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range c.talks {
		if t.unseen && t.listed() {
			return true
		}
	}
	return c.lxBoxUnseen()
}

// AccessCode — the code entered on this computer, for the settings with Copy.
func (c *Controller) AccessCode() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.device.Code
}

// supportID — the beginning of the hash of the token: the token itself cannot
// be got from it.
func (c *Controller) supportID() string {
	if c.device.Token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(c.device.Token))
	h := strings.ToUpper(hex.EncodeToString(sum[:4]))
	return "LX-" + h[:4] + "-" + h[4:]
}

func (c *Controller) locked() bool { return time.Now().Before(c.lockedUntil) }

// canWrite — while the assistant is at work too: the message waits for the end of
// what has begun and goes with the nearest step.
// The summary is the exception: a message would have the number of its step.
func (c *talk) canWrite() bool { return c.readOnly() == "" && !c.locked() && !c.compressing() }

func (c *talk) canStop() bool {
	if !c.device.Active || c.halted || c.quiet {
		return false
	}
	for _, e := range c.entries {
		if e.state == CardRunning {
			return true
		}
	}
	return c.busy || c.cardWaits()
}

// typed — there are words of the person to send.
func (c *talk) typed() bool { return hasEvent(c.next, evMessage) }

// working — data are being gathered or calls run.
func (c *talk) working() bool {
	if c.phase != PhaseIdle {
		return true
	}
	for _, e := range c.entries {
		if e.state == CardRunning {
			return true
		}
	}
	return false
}

func (c *talk) applying() bool {
	if c.phase != PhaseIdle {
		return true
	}
	for _, e := range c.entries {
		if e.kind == EntryRun && e.state == CardRunning {
			return true
		}
	}
	return false
}

func (c *talk) cardWaits() bool {
	for _, e := range c.entries {
		if e.state == CardWaiting {
			return true
		}
	}
	return false
}

func (c *talk) add(e *entry) *entry {
	c.Controller.lastID++
	e.id = c.lastID
	if e.kind == EntryUser && c.title == "" {
		c.title = titleOf(e.text)
	}
	c.entries = append(c.entries, e)
	return e
}

func (c *talk) addNotice(kind NoticeKind, r *reply) {
	e := &entry{kind: EntryNotice, notice: kind}
	if r != nil {
		e.text, e.retryAt, e.limit = r.errorMessage, r.retryAt, r.limit
	}
	c.add(e)
}

func (c *talk) find(id int64, kind EntryKind) *entry {
	for _, e := range c.entries {
		if e.id == id && e.kind == kind {
			return e
		}
	}
	return nil
}

func (c *talk) tail() int64 {
	if len(c.entries) == 0 {
		return 0
	}
	return c.entries[len(c.entries)-1].id
}

// ─── the conversation ───

func (c *talk) begin() {
	c.laterAt, c.laterText, c.rateAt, c.rated = time.Time{}, "", time.Time{}, false
	c.arm()
	c.id = "c_" + randomString(conversationAlphabet, 24)
	c.useLabels(newSecretLabels())
	for _, e := range c.entries {
		if e.labels != nil {
			e.fileText = e.labels.moveCreated(e.text, c.labels)
		}
	}
	c.consent = kindSet{}
	c.seq = 1
	c.epoch++
	c.step, c.next, c.weights, c.asks, c.refused = nil, nil, nil, nil, false
	c.status, c.busy, c.quiet, c.halted = "", false, false, false
	c.models.cancel()
	c.route = &route{} // a new conversation tries the direct way again
}

func (c *talk) useLabels(labels *secretLabels) {
	c.labels = labels
	c.hideChatKeys()
	c.secrets = newSecretCollector(labels, c.opts.Layout)
	c.runner = &batchRunner{api: c.opts.API, labels: labels, collect: c.secrets.collect, classifier: newClassifier(c.opts.API)}
	c.snapshot = &snapshotBuilder{labels: labels, collect: c.secrets.collect, runner: c.runner, host: c.opts.Host}
}

// Load reads the state and the conversations from the disk. It does
// not touch the network: called at the start of the launcher too, so that the
// timers work.
func (c *Controller) Load() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
}

// bound — to what the server ties a conversation: the token and the code.
func (c *Controller) bound() string {
	short := func(s string) string {
		if s == "" {
			return ""
		}
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:6])
	}
	return short(c.device.Token) + "." + short(c.device.Code)
}

// findAccount — a build with one conversation wrote state.json last and dropped
// the field: the present activation is that of the conversations with the same
// token and code. One begun without a code goes on with any.
func (c *Controller) findAccount() {
	now := c.bound()
	token, _, _ := strings.Cut(now, ".")
	last := int64(-1)
	for _, h := range c.store.readHeads() {
		if h.Account != "" && h.Last > last && (h.Bound == "" || h.Bound == now || h.Bound == token+".") {
			c.device.Account, last = h.Account, h.Last
		}
	}
	if last < 0 {
		c.newAccount()
	}
}

func (c *Controller) newAccount() {
	c.device.Account = "a_" + randomString(conversationAlphabet, 12)
	if !c.letters.Wrote {
		c.device.Poll = &pollState{Asked: c.clock().UnixMilli()} // nobody could write yet
	}
}

func (c *Controller) load() {
	if c.loaded {
		return
	}
	c.loaded = true
	c.device = c.store.readDevice()
	c.loadLetters()
	c.loadNews()
	if c.device.Active && c.device.Account == "" {
		c.findAccount()
		c.store.writeDevice(c.device)
	}
	c.loadChats()
	c.moveShown()
	c.loadUndo()
	for _, t := range append([]*talk(nil), c.talks...) {
		if t.deleted || t != c.now && !t.listed() && t.held == nil {
			t.bury()
		} else if !t.asleep {
			t.offerDisableLater()
			t.checkTimers()
		}
	}
	c.now.sweepAnswers()
	c.trim()
	go c.pollLoop()
	c.changed()
}

// Open — the person opened the window: Load and, once per process, the fresh
// address of the server from GitHub.
func (c *Controller) Open() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	for _, t := range append([]*talk(nil), c.talks...) {
		if !t.asleep {
			t.checkTimers()
		}
	}
	go c.askNews(false)
	if c.addressAsked {
		return
	}
	c.addressAsked = true
	go func() {
		a := c.client.fetchAddress()
		c.mu.Lock()
		defer c.mu.Unlock()
		if a.Server != "" {
			c.device.Server = a.Server
		}
		if a.Relay != "" {
			c.device.Relay = a.Relay
		}
		if a != (address{}) {
			c.store.writeDevice(c.device)
		}
	}()
}

func (c *Controller) address() address {
	a := defaultAddress()
	if c.device.Server != "" {
		a.Server = c.device.Server
	}
	if c.device.Relay != "" {
		a.Relay = c.device.Relay
	}
	return a
}

func (c *Controller) app() appInfo {
	return appInfo{Version: wireVersion(c.opts.Host.Version), Platform: platformName(), Locale: c.opts.Host.Locale()}
}

// ActivateResult — how an activation ended. Offline — no connection; otherwise
// a failure has the code of the server (code_invalid, code_used, code_revoked,
// too_many_attempts, …) and its text.
type ActivateResult struct {
	OK      bool   `json:"ok"`
	Offline bool   `json:"offline,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

var codeJunkRe = regexp.MustCompile(`[^A-Z0-9]`)

// formatCode — as the server writes a code: groups of four through a dash.
func formatCode(code string) string {
	s := codeJunkRe.ReplaceAllString(strings.ToUpper(code), "")
	var groups []string
	for len(s) > 4 {
		groups, s = append(groups, s[:4]), s[4:]
	}
	return strings.Join(append(groups, s), "-")
}

// Activate binds the code to this computer. A chat turned on with an own model
// goes over to the regular mode, the conversation stays. Blocks for the time of
// the request.
func (c *Controller) Activate(code string) ActivateResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if c.entering || c.hasPromo() || strings.TrimSpace(code) == "" {
		return ActivateResult{Code: errBadRequest}
	}
	c.entering = true
	defer func() { c.entering = false }()
	used, r := c.register(code)
	if !r.OK {
		return r
	}
	talking := c.device.Active
	if !talking {
		c.newAccount()
	}
	c.device.Active, c.device.OwnOnly, c.device.Code, c.device.UsedPct = true, false, formatCode(code), &used
	if own := c.device.Own; own != nil {
		copied := *own
		copied.On = false
		c.device.Own = &copied
	}
	c.store.writeDevice(c.device)
	if talking {
		c.modeChanged(true)
	} else {
		c.welcome()
	}
	return r
}

// TurnOff — the server frees the code; all the conversations and the list of the
// past ones leave the computer. So does the token, unless the person has written to
// L×Box: the answers come by it, and the chat turned on again goes with the same
// one. Blocks; false — no connection,
// nothing has changed.
func (c *Controller) TurnOff() bool { return c.turnOff("") }

// turnOff — onlyOwn is the place of the own model that is forgotten, the other
// services stay; "" — all of them are.
func (c *Controller) turnOff(onlyOwn string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if token := c.device.Token; token != "" {
		var r *reply
		at, relay := c.address(), c.now.route.relay
		c.outside(func() { r = c.client.deactivate(at, token, relay) })
		if r == nil || (r.errorCode != "" && r.errorCode != errCodeRequired && r.errorCode != errCodeRevoked) {
			return false
		}
	}
	c.forgetCode()
	c.device.Gone = nil
	if !c.letters.Wrote {
		c.dropKey()
	}
	if onlyOwn == "" {
		c.device.OwnKept, c.device.OwnChosen = nil, ""
	} else {
		c.device.dropOwn(onlyOwn)
	}
	c.store.writeDevice(c.device)
	stopTimer(c.unlock)
	c.lockedUntil = time.Time{}
	for _, t := range c.talks {
		t.held, t.undo, t.dead = nil, nil, true
		t.halt()
	}
	c.drop(SnapshotStart)
	c.drop(SnapshotStep)
	c.talks, c.closed = nil, false
	c.store.eraseChats()
	c.show(c.fresh())
	c.changed()
	return true
}

// forgetCode — the token stays: only TurnOff and StopLetters drop it. The own model is kept: it
// can be connected again.
func (c *Controller) forgetCode() {
	c.device.Active, c.device.Code, c.device.UsedPct, c.device.Recent = false, "", nil, nil
	c.device.OwnOnly, c.device.OwnUsage, c.device.Account = false, nil, ""
	if !c.letters.Wrote {
		c.device.Poll = nil
	}
	if c.device.Own != nil {
		c.device.OwnChosen = c.device.Own.place()
		c.device.keepOwn(*c.device.Own)
		c.device.Own = nil
	}
}

// EnterAnotherCode — after a revocation: the conversation leaves the screen and
// stays in the list, the code is asked.
func (c *Controller) EnterAnotherCode() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		c.closed = false
		c.show(c.fresh())
		c.changed()
	}
}

// SetPermissions and SetLevel work from the next step.
func (c *Controller) SetPermissions(p Permissions) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	c.device.Permissions = p
	c.store.writeDevice(c.device)
	c.changed()
}

func (c *Controller) SetLevel(l Level) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	c.device.Level = validLevel(l)
	c.store.writeDevice(c.device)
	c.changed()
}

// ─── questions by time ───

// armAfter — the assistant finished its turn: set its question or, without
// one, the rating.
func (c *talk) armAfter(items []map[string]any) {
	c.laterAt, c.laterText = time.Time{}, ""
	for _, i := range items {
		if i["type"] != "later" {
			continue
		}
		text := textOf(i, "text")
		n, ok := number(i["after_s"])
		if text == "" || !ok {
			continue
		}
		after := maxLater
		if n < maxLater.Seconds() {
			after = time.Duration(n) * time.Second
		}
		if after < minLater {
			after = minLater
		}
		c.laterAt, c.laterText, c.rateAt = time.Now().Add(after), text, time.Time{}
	}
	if c.laterText == "" {
		c.rateLater()
	}
	c.arm()
}

// rateLater — a conversation of a greeting alone is not rated.
func (c *talk) rateLater() {
	c.rateAt = time.Time{}
	if c.rated {
		return
	}
	for _, e := range c.entries {
		if e.kind == EntryUser {
			c.rateAt = time.Now().Add(rateAfter)
			return
		}
	}
}

func (c *talk) arm() {
	stopTimer(c.alarm)
	at := c.laterAt
	if c.laterText == "" {
		at = c.rateAt
	}
	if at.IsZero() {
		return
	}
	c.alarm = time.AfterFunc(time.Until(at), func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if !c.dead {
			c.checkTimers()
		}
	})
}

// checkTimers shows what is due. A timer may sleep through together with the
// computer, so it is called at the start and when the window opens too. Wall
// time: a monotonic clock stops in sleep.
func (c *talk) checkTimers() {
	due := func(at time.Time) bool { return !at.IsZero() && !time.Now().Round(0).Before(at.Round(0)) }
	switch {
	case c.laterText != "" && due(c.laterAt):
		c.add(&entry{kind: EntryLater, text: c.laterText, at: c.laterAt, labels: c.labels})
		c.laterAt, c.laterText = time.Time{}, ""
		c.rateLater()
	case c.laterText == "" && due(c.rateAt):
		c.add(&entry{kind: EntryRating})
		c.rateAt, c.rated = time.Time{}, true
	default:
		c.arm()
		return
	}
	// A rating asked in a conversation the person has left is not news.
	if last := c.entries[len(c.entries)-1]; last.kind != EntryRating || c == c.now {
		c.unseen = true
	}
	c.keep()
	c.arm()
	c.changed()
}

// ─── keeping the conversation ───

// sweepAnswers erases the answers without a call of this conversation.
func (c *talk) sweepAnswers() {
	files := map[string]bool{}
	for _, e := range c.entries {
		if e.kind == EntryRun {
			files[answersFile(c.id, e.runID, e.offset)] = true
		}
	}
	c.Controller.answersOf = c.id
	c.store.keepAnswers(c.id, files)
}

// keep writes the conversation in the background.
func (c *talk) keep() {
	if c.dead || c.asleep || c.broken {
		return
	}
	if c == c.now && c.answersOf != c.id {
		c.Controller.answersOf = c.id
		c.store.keepAnswers(c.id, nil)
	}
	if !c.asked() && c.held == nil && !c.deleted { // a greeting alone is not kept
		c.store.eraseChat(c.key)
		return
	}
	if c.account == c.device.Account && c.device.Active {
		c.head.Bound = c.bound()
	}
	f := &conversationFile{
		Head: &chatHead{
			Kind: kindAssistant, Conversation: c.id, Title: c.title, Last: msOf(c.last), Unseen: c.unseen, Account: c.account, Bound: c.head.Bound,
			Gone: c.gone, Pending: c.pending(), Deleted: c.deleted, extra: c.head.extra,
			State: c.currentState(), Finish: c.closing, Wrote: c.wrote, Questions: c.questions(), LetterOf: c.letterOf, Seq: c.lastStep(),
		},
		V: 1, Saved: time.Now().UnixMilli(), Conversation: c.id, Seq: c.seq,
		Asks: c.asks, Next: c.next, Rated: c.rated, RateAt: msOf(c.rateAt),
		LaterAt: msOf(c.laterAt), LaterText: c.laterText,
		Left: msOf(c.leftAt), Relay: c.route.relay, Refused: c.refused, Used: c.used,
		Compressed: msOf(c.compressedAt), CompressedOwn: c.compressedOwn,
	}
	// Copies: these two change in place, and the bytes are made later.
	if c.held != nil {
		held := *c.held
		f.Held = &held
	}
	if c.undo != nil {
		undo := *c.undo
		f.Undo = &undo
	}
	for _, k := range allKinds {
		if c.consent[k] {
			f.Consent = append(f.Consent, k)
		}
	}
	for _, e := range c.entries {
		if ef, ok := e.file(c.labels); ok {
			f.Entries = append(f.Entries, ef)
		}
	}
	var body []byte
	if c.step != nil {
		body = c.step.body
		f.Step = &stepFile{Events: c.step.events, Help: c.step.withHelp, Stopped: c.step.stopped}
	}
	labels, ownKeys, extra := c.labels, c.device.ownKeys(), c.extra
	c.store.writeChat(c.key, func() []byte {
		// The table may have grown since: the numbers stay the same.
		f.Labels = labels.toFile(ownKeys)
		if f.Step != nil {
			f.Step.Body = string(body)
		}
		return labels.withoutOwnKeys(withFields(marshalText(f), extra))
	})
}

// restore — false: the file does not fit.
func (c *talk) restore(f conversationFile) bool {
	if f.V != 1 || f.Conversation == "" || f.Seq < 1 {
		return false
	}
	labels, err := labelsFromFile(f.Labels, c.device.ownKeys())
	if err != nil {
		debuglog.WarnLog("aichat: saved conversation: %v", err)
		return false
	}
	c.begin()
	c.used, c.last = f.Used, time.UnixMilli(f.Saved)
	if f.Head != nil {
		c.last = timeOf(f.Head.Last)
	}
	c.id, c.seq, c.route = f.Conversation, f.Seq, &route{relay: f.Relay}
	c.useLabels(labels)
	for _, k := range f.Consent {
		c.consent[k] = true
	}
	c.asks, c.next, c.refused = f.Asks, f.Next, f.Refused
	c.compressedAt, c.compressedOwn = timeOf(f.Compressed), f.CompressedOwn
	c.held, c.undo = f.Held, f.Undo
	if c.undo != nil {
		c.Controller.leftAt = timeOf(f.Left)
		if c.leftAt.IsZero() {
			c.Controller.leftAt = time.UnixMilli(f.Saved) // closed together with the launcher
		}
	}
	// A card that waits since the last start might have been written before the
	// changes were undone.
	for _, e := range c.next {
		c.outdated = c.outdated || e.kind() == evUndoneAll || e["rolled_back"] == true
	}
	if f.Step != nil {
		s := &step{events: f.Step.Events, body: []byte(f.Step.Body), withHelp: f.Step.Help, stopped: f.Step.Stopped}
		if !s.only(evStart) || s.stopped {
			c.step = s
			c.resumeCompress = c.toCompress()
		}
	}
	for _, ef := range f.Entries {
		c.restoreEntry(ef)
	}
	c.laterAt, c.laterText = timeOf(f.LaterAt), f.LaterText
	c.rateAt, c.rated = timeOf(f.RateAt), f.Rated
	// Closed after Stop or a new message, before the end of what had begun.
	halted := false
	for i := len(c.entries) - 1; i >= 0; i-- {
		if kind := c.entries[i].kind; kind != EntryMessage { // may come at any time
			halted = kind == EntryStopped
			break
		}
	}
	if halted || c.typed() {
		c.dropWaiting()
	}
	// The launcher was closed in the middle of a step: the message is safe, the
	// person sends it. A step the server refused has its words instead.
	for _, e := range c.entries {
		c.midBatch = c.midBatch || e.kind == EntryRun && e.offset > 0 && e.state == CardWaiting
	}
	if !halted && !c.refused && !c.cardWaits() && (c.step != nil || c.hasToSend() || len(c.asks) > 0) &&
		!c.hasNotice(func(k NoticeKind) bool { return k == NoticeOwnModel }) {
		if c.toCompress() {
			c.addNotice(NoticeCompressFailed, nil)
		} else {
			c.addNotice(NoticeUpstream, nil)
		}
	}
	return true
}

func (c *talk) restoreEntry(f entryFile) {
	if f.raw != nil {
		c.add(&entry{kind: f.Kind, raw: f.raw, labels: c.labels})
		return
	}
	e := c.add(&entry{
		kind: f.Kind, withApps: f.WithApps, full: f.Full, text: f.Text, seq: f.Seq, reported: f.Reported, labels: c.labels, state: f.State,
		what: f.What, runID: f.RunID, lost: f.Lost, at: timeOf(f.At), good: f.Good,
		offset: f.Offset, carry: f.Carry, carryExtra: f.CarryExtra, fromDisk: true,
		interrupted: f.Interrupted || f.State == CardRunning,
		noRollback:  f.NoRollback, undone: f.Undone, all: f.All, byStop: f.ByStop, elsewhere: f.Elsewhere, extra: f.extra, model: f.Model,
		notice: f.Notice, detail: f.Detail, modelLimit: f.ModelLimit, path: f.Path, exit: f.Exit, answered: f.Answered, askServer: f.AskServer, provider: f.Provider, retryAt: timeOf(f.RetryAt),
		limit: f.Limit, kept: f.Kind == EntryNotice && f.Notice != NoticeOwnModel,
	})
	if (e.notice == NoticeHourLimit || e.notice == NoticeDayLimit) && time.Now().Before(e.retryAt) {
		c.lockUntil(e.retryAt)
	}
	if f.Kind == EntryMessage {
		e.messageID, e.runID, e.from, e.button, e.letter = f.RunID, "", fromOf(string(f.From)), goodButton(f.Button), f.Letter
	}
	for _, call := range f.Rest {
		e.rest = append(e.rest, guarded(c.runner.classified(call), c.labels))
	}
	for _, call := range f.Calls {
		e.calls = append(e.calls, guarded(c.runner.classified(call), c.labels))
	}
	c.prepareCalls(e)
	if f.Clock != nil && f.Clock.Waits { // otherwise the time without the launcher would count as work
		e.clock = *f.Clock
	}
	for i, r := range f.Results {
		if r.Done && i < len(e.results) {
			e.results[i] = &CallResult{Status: r.Status, Skipped: r.Skipped, Disabled: r.Disabled, Body: r.Error}
		}
	}
	if e.state != CardRunning {
		return
	}
	if e.kind == EntryRun && e.changes() {
		// A part may have been applied: it is not repeated, the model checks.
		e.state = CardDone
		results := append([]any{}, e.carry...)
		for range e.calls {
			results = append(results, map[string]any{"status": 0, "body": map[string]any{
				"error": "the app was closed while the batch was running; read the state to see what was applied",
			}})
		}
		c.finish(e, results, nil)
		return
	}
	e.state = CardWaiting // what was not finished is asked again
}

func (c *talk) prepareCalls(e *entry) {
	e.results = make([]*CallResult, len(e.calls))
	e.uses = make([][]KeyUse, len(e.calls))
	for i, call := range e.calls {
		// An unknown label is refused by the runner before the card.
		e.uses[i], _ = c.labels.usesOf(call.API, call.Body)
	}
	e.restUses = make([][]KeyUse, len(e.rest))
	for i, call := range e.rest {
		e.restUses[i], _ = c.labels.usesOf(call.API, call.Body)
	}
}

// ─── what the person does ───

func (c *talk) newLinks(text string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if c.device.Permissions.sendsLinks() || !strings.Contains(text, "://") {
		return nil
	}
	labels, secrets := c.labels, c.secrets
	var links []string
	c.outside(func() {
		secrets.collect()
		links = labels.newLinks(text)
	})
	return links
}

func (c *talk) sendWith(text string, choice LinkChoice) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if strings.TrimSpace(text) == "" || !c.canWrite() {
		return false
	}
	if choice != LinksByLook {
		for labels := (*secretLabels)(nil); labels != c.labels; {
			labels = c.labels // another one — a new conversation has begun meanwhile
			c.outside(func() { labels.decide(text, choice) })
		}
	}
	return c.send(text, c.device.Permissions.sendsLinks())
}

// send — open: the links nobody was asked about are sent whole.
func (c *talk) send(text string, open bool) bool {
	text = strings.TrimSpace(text)
	if text == "" || !c.canWrite() {
		return false
	}
	c.dropWaiting()
	c.dropCompress()
	c.removeNotices(func(k NoticeKind) bool { return k == NoticeUndoAllFailed })
	// Asks not begun are dropped: the server closes them before the message.
	c.asks, c.refused = nil, false
	// The person wrote: neither the question nor the rating before an answer.
	c.laterAt, c.laterText, c.rateAt = time.Time{}, "", time.Time{}
	c.arm()
	c.draft = ""
	c.last = time.Now()
	c.setState(ChatOpen)
	c.pollSoon()
	ev := event{"type": evMessage, "text": text}
	c.add(&entry{kind: EntryUser, text: text})
	if open {
		ev[linksOpenField] = true
	}
	c.next = append(c.next, ev)
	c.trim()
	c.moveLine()
	c.changed()
	switch {
	case c.busy || c.phase == PhaseIdle && c.working(): // sent by what has begun, at its end
		c.keep()
	case c.phase != PhaseIdle:
		c.again = true
		c.keep()
	default:
		c.startPump()
	}
	return true
}

// dropWaiting — the person said something else than Yes to the waiting cards.
func (c *talk) dropWaiting() {
	for _, e := range c.entries {
		if e.state == CardWaiting {
			e.state = CardCancelled
			if e.offset > 0 {
				c.finishDeclined(e) // the assistant has not seen the first parts yet
			}
		}
	}
}

func (c *talk) stopIt() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.canStop() {
		return false
	}
	c.stopWork()
	c.keep()
	c.changed()
	return true
}

func (c *talk) stopWork() {
	c.halted = true
	c.turn++
	if c.step != nil {
		c.step.stopped = true
	}
	c.cutNow()
	c.cut, c.cutNow = newCut()
	c.models.cancel()
	c.moveLine()
	c.dropWaiting()
	c.asks = nil
	kept := c.next[:0:0]
	for _, e := range c.next {
		if k := e.kind(); k != evContinue && k != evStart && k != evStopped && k != evCompress {
			kept = append(kept, e)
		}
	}
	c.next = kept
	if !(c.step != nil && c.step.only(evCompress)) { // it has no answer the person has not seen
		c.next = append(kept, event{"type": evStopped})
	}
	c.again = false
	c.laterAt, c.laterText = time.Time{}, ""
	c.arm()
	c.status = ""
	c.add(&entry{kind: EntryStopped})
}

func (c *talk) retry() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.readOnly() != "" || c.busy || c.locked() || c.working() {
		return
	}
	if !c.unchecked() {
		c.startPump()
		return
	}
	c.setPhase(PhaseChecking) // until the goroutine takes over
	c.inBackground(func() {
		c.phase = PhaseIdle
		c.lateCheck()
		c.again = true
	})
}

func (c *talk) approveCard(id int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.waiting(id)
	if e == nil {
		return false
	}
	c.approve(e, false)
	return true
}

func (c *talk) disableCard(id int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.waiting(id)
	if e == nil || !e.canDisable {
		return false
	}
	c.offerDisable(e)
	if !e.canDisable || c.waiting(id) != e {
		return false
	}
	c.approve(e, true)
	return true
}

func (c *talk) approve(e *entry, disable bool) {
	// The previous changes are not checked or are undone: first that.
	first := e.kind == EntryRun && e.changes() && (c.unchecked() || c.outdated)
	if first {
		c.setPhase(PhaseChecking)
	} else {
		e.state = CardRunning
	}
	e.clock.turn(false)
	c.halted = false
	turn := c.turn
	go func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if first {
			ok := false
			if c.takeTurn(func() bool { return !c.owns(e) || turn != c.turn || c.typed() }) {
				c.phase = PhaseIdle
				ok = c.stepChecked(e)
				c.passTurn()
			}
			c.phase = PhaseIdle
			c.changed()
			if !ok {
				if e.state == CardWaiting {
					e.clock.turn(true)
				}
				if c.typed() {
					c.resume() // stopped and written to meanwhile
				}
				return
			}
			e.state = CardRunning
		}
		if !c.owns(e) {
			return
		}
		defer c.recovered(e)
		if e.kind == EntryData {
			for _, k := range e.what {
				c.consent[k] = true
			}
			c.sendData(e)
		} else {
			c.execute(e, disable)
		}
		if c.owns(e) && (turn == c.turn || c.typed()) {
			c.pump(false)
		}
	}()
	c.changed()
}

func (c *talk) declineCard(id int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.waiting(id)
	if e == nil {
		return false
	}
	e.state = CardCancelled
	switch {
	case e.kind == EntryData:
		c.next = append(c.next, declined(e.what))
	case e.offset > 0:
		c.finishDeclined(e)
	default:
		c.next = append(c.next, event{"type": evRunCancelled, "run": e.runID})
	}
	c.changed()
	c.startPump()
	return true
}

// recovered — a panic in the work on a card must not take the launcher down.
func (c *talk) recovered(e *entry) {
	p := recover()
	if p == nil {
		return
	}
	debuglog.ErrorLog("aichat: card failed: %v\n%s", p, debug.Stack())
	c.phase = PhaseIdle
	for _, x := range c.entries {
		if x.state == CardRunning { // e or a later part of its batch
			x.state = CardDone
		}
	}
	if c.owns(e) {
		c.addNotice(NoticeUpstream, nil)
	}
	c.changed()
}

func (c *talk) waiting(id int64) *entry {
	if c.busy || c.phase != PhaseIdle {
		return nil
	}
	for _, e := range c.entries {
		if e.id == id && e.state == CardWaiting {
			return e
		}
	}
	return nil
}

// owns — the entry is of the conversation on the screen.
func (c *talk) owns(e *entry) bool { return e.labels == c.labels && !c.dead }

func (c *talk) report(id int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.find(id, EntryAnswer)
	if e == nil || !c.owns(e) {
		return false
	}
	if !e.reported {
		if !c.sendAside(event{"type": evReport, "seq": e.seq}) {
			return false
		}
		e.reported = true
		c.keep()
		c.changed()
	}
	return true
}

func (c *talk) rate(id int64, good bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.find(id, EntryRating)
	if e == nil {
		return false
	}
	ev := event{"type": evRating, "value": "bad"}
	if good {
		ev["value"] = "good"
	}
	if !c.sendAside(ev) {
		return false
	}
	switch { // the server does the same
	case good:
		c.setState(ChatFinished)
	case e.good != nil && *e.good:
		c.setState(ChatOpen)
	}
	e.good = &good
	c.keep()
	c.changed()
	return true
}

// sendAside sends an event the model does not answer, past the conversation.
func (c *talk) sendAside(ev event) bool {
	if c.busy || c.step != nil || c.working() || c.readOnly() != "" {
		return false
	}
	// A message the server did not take waits for its repeat: the complaint
	// goes without it.
	waiting := c.next
	c.next = []event{ev}
	epoch := c.epoch
	ok := c.pump(true)
	if epoch == c.epoch {
		same := reflect.ValueOf(ev).Pointer()
		rest := waiting
		for _, e := range c.next {
			if reflect.ValueOf(e).Pointer() != same {
				rest = append(rest, e)
			}
		}
		if c.gone { // the server has just said so
			c.moveOn(rest)
			return ok
		}
		c.next = rest
		c.keep()
		if c.typed() {
			c.startPump() // written meanwhile
		}
	}
	return ok
}

// ─── the exchange with the server ───

func (c *talk) startPump() {
	epoch := c.epoch
	go func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if epoch == c.epoch {
			c.pump(false)
		}
	}()
}

// pump sends while there is something: an answer of the model makes the next
// step by itself. false — stopped by an error. quiet — an aside event.
func (c *talk) pump(quiet bool) (ok bool) {
	if c.busy || c.readOnly() != "" || c.dead || c.stopped() { // closed: what was cut short stays in the file as it is
		return false
	}
	if c.phase != PhaseIdle {
		c.again = true // it goes after the check or the restore
		return false
	}
	c.busy, c.quiet, c.halted, c.again = true, quiet, false, false
	epoch, turn, before := c.epoch, c.turn, c.tail()
	current := func() bool { return epoch == c.epoch }
	on := func() bool { return current() && turn == c.turn } // not stopped
	kept := c.entries[:0:0]
	for _, e := range c.entries {
		if e.kind != EntryNotice || e.notice == NoticeMessage || e.notice == NoticeRevoked ||
			e.notice == NoticeStillOffline || isUndoNotice(e.notice) {
			kept = append(kept, e)
		} else if e.kept {
			c.refused = false // nothing says why any more
		}
	}
	c.entries = kept
	c.changed()
	defer func() {
		if p := recover(); p != nil {
			debuglog.ErrorLog("aichat: step failed: %v\n%s", p, debug.Stack())
			if current() {
				c.addNotice(NoticeUpstream, nil)
			}
			ok = false
		}
		if !current() {
			return
		}
		c.busy, c.quiet, c.status = false, false, ""
		if !quiet {
			// The assistant is done: it answered, waits for a card or failed.
			if tail := c.tail(); on() && tail != before && tail != 0 && !c.gone && c.entries[len(c.entries)-1].kind != EntryCompressed {
				c.unseen = true
			}
			c.keep()
		}
		if c.unchecked() {
			c.armLate()
		}
		c.changed()
		if !on() && c.typed() {
			c.startPump() // stopped and written to at once
		}
	}()
	for began := false; on(); began = true {
		fresh := c.step == nil
		if fresh && quiet && began {
			break // one step; a message written meanwhile is not a part of it
		}
		if fresh && !quiet {
			c.answerAsks(on)
			if !on() || c.cardWaits() {
				break
			}
		}
		if fresh && !c.hasToSend() {
			break
		}
		if fresh {
			if !quiet {
				c.outdated, c.refused = false, false
			}
			s := c.newStep()
			if !current() {
				return false
			}
			if !on() {
				c.takeBack(s)
				break
			}
			c.step = s
		}
		s := c.step
		if !quiet {
			c.keep() // before sending: a repeat goes with the same bytes
		}
		// Asked before sending: the answer must come through these changes.
		// They may be of another conversation: the settings are common.
		holder, live := c.holder(), false
		var held *heldStep
		if holder != nil {
			held = holder.held
			live = c.guard != nil && holder.applied()
		}
		if !current() {
			return false
		}
		if !on() {
			if fresh { // not sent at all
				c.takeBack(s)
			}
			break
		}
		r := c.post(s, quiet, on)
		if !current() {
			return false
		}
		if !on() {
			break // Stop has marked the step
		}
		c.status = ""
		if c.readOnly() == ReadOnlyCode { // the code was revoked or changed meanwhile
			c.settle()
			return false
		}
		if holder != nil && (holder.held != held || holder != c && !holder.calm()) {
			holder = nil
		}
		if r != nil {
			c.linkIsBack(live)
			if holder != nil && holder != c {
				holder.linkIsBack(live)
				holder.keep()
			}
		}
		if r == nil {
			if s.only(evStart) {
				c.step = nil // the greeting does not matter: the person writes
				if c.typed() {
					continue
				}
				return false
			}
			if c.guard != nil && holder != nil {
				holder.suspect()
				if holder != c {
					holder.armLate()
				}
			}
			if !quiet && !c.hasNotice(func(k NoticeKind) bool { return k == NoticeStillOffline }) {
				if s.only(evCompress) {
					c.addNotice(NoticeCompressOffline, nil)
				} else {
					c.addNotice(NoticeOffline, nil)
				}
			}
			return false
		}
		if n := len(r.items); n > 0 && r.items[n-1]["type"] == "status" {
			c.status = textOf(r.items[n-1], "text")
		}
		if r.usedPct >= 0 && (c.device.UsedPct == nil || *c.device.UsedPct != r.usedPct) {
			used := r.usedPct
			c.device.UsedPct = &used
			c.store.writeDevice(c.device)
		}
		if s.stopped && (len(r.modelRequests) > 0 || hasCode(r, errUpstream, errOwnModelKey, errOwnModelLimit, errOwnModelMissing, errOwnModelFailed)) {
			// The server has not finished the step: its events go together with
			// the new message.
			c.takeBack(s)
			continue
		}
		switch {
		case r.errorCode == errNeedHelp && !s.withHelp:
			s.withHelp = true
			s.body = c.encode(append([]event{c.help()}, s.events...))
			continue
		case s.only(evCompress) && refusesCompress(r) && (s.stopped || c.typed()):
			if s.stopped {
				c.step = nil
			} else { // the message does not wait for "Try again"
				c.compressRefused(r)
				c.next = withoutKind(c.next, evCompress)
			}
			continue
		case r.errorCode == errBadRequest && s.only(evContinue):
			c.step = nil // the work on the server is over, nothing to continue
			continue
		case r.errorCode != "" && r.errorCode != errRefused:
			if c.onError(r, s, quiet) {
				// A new conversation in place of the one the server forgot: the
				// message goes again.
				return c.pump(quiet && !c.typed())
			}
			return false
		}
		seq := c.seq
		c.seq++
		c.last = time.Now()
		c.step = nil
		if hasEvent(s.events, evMessage) {
			c.rememberConversation()
			if c.state == ChatFinished { // finished while the message waited for "Try again"
				c.setState(ChatOpen)
			}
		}
		if c.closing > 0 { // a rating or a report after "Finish"
			c.closing = seq
		}
		if s.only(evCompress) { // after Stop too: the server has done it
			c.status = ""
			c.onCompressed(r, s.stopped)
			c.changed()
			continue
		}
		if s.stopped {
			c.status = ""
			continue // nobody needs this answer any more
		}
		if r.errorCode == errRefused {
			c.addNotice(NoticeMessage, r)
			continue
		}
		c.onItems(r.items, seq, r.model)
		if n := len(r.items); n > 0 && r.items[n-1]["type"] == "status" {
			c.next = append(c.next, event{"type": evContinue})
		}
		if r.done && !quiet {
			c.armAfter(r.items)
			c.pollSoon()
		}
		c.changed()
	}
	return current()
}

// takeBack — the events of a step the server has not taken wait for the next one.
func (c *talk) takeBack(s *step) {
	var events []event
	for _, e := range s.events {
		if e.kind() != evStart && e.kind() != evContinue && !(e.kind() == evCompress && s.stopped) {
			events = append(events, e)
		}
	}
	c.next = append(events, c.next...)
	c.step = nil
}

func hasCode(r *reply, codes ...string) bool {
	for _, code := range codes {
		if r.errorCode == code {
			return true
		}
	}
	return false
}

// rememberConversation — a conversation with a message of the person goes to
// the beginning of the list of the recent ones.
func (c *talk) rememberConversation() {
	list := []string{c.id}
	if recent := c.device.Recent; len(recent) > 0 && recent[0] == c.id {
		return
	}
	for _, id := range c.device.Recent {
		if id != c.id && len(list) < recentLimit {
			list = append(list, id)
		}
	}
	c.device.Recent = list
	c.store.writeDevice(c.device)
}

// hasToSend — the news that the changes were undone or the assistant was stopped
// does not go by itself, only with the next step.
func (c *talk) hasToSend() bool {
	for _, e := range c.next {
		if e.kind() != evUndoneAll && e.kind() != evStopped {
			return true
		}
	}
	return false
}

func (c *talk) newStep() *step {
	// The answers of the computer, then what was undone, then the words. Before
	// all of them, once and only together with the words, — that the assistant
	// was stopped.
	var events, left []event
	if hasEvent(c.next, evStopped) {
		stopped := []event{{"type": evStopped}}
		if c.typed() {
			events = stopped
		} else {
			left = stopped
		}
	}
	for rank := 0; rank < 3; rank++ {
		for _, e := range c.next {
			at := 0
			switch e.kind() {
			case evStopped:
				at = -1
			case evUndoneAll:
				at = 1
			case evMessage:
				at = 2
			}
			if at == rank {
				events = append(events, e)
			}
		}
	}
	c.next, c.weights = left, nil
	// A message of the person stops the work of the server: no use to go on.
	if hasEvent(events, evMessage) {
		kept := events[:0:0]
		for _, e := range events {
			if e.kind() != evContinue {
				kept = append(kept, e)
			}
		}
		events = kept
	}
	return &step{events: events, body: c.encode(events)}
}

func (c *talk) encode(events []event) []byte {
	p := c.device.Permissions
	req := stepRequest{
		V: protocolVersion, Conversation: c.id, Seq: c.seq, App: c.app(), Delimiter: c.labels.delimiter,
		SeveralAsks: true, ProgressSteps: true, FollowUps: true, DeleteChoice: "all", Snapshots: c.guard != nil,
		Level:       c.device.Level,
		Permissions: wirePermissions{All: p.Bypass, Logs: p.Logs, Config: p.Config, Change: p.Change, API: p.API, Keys: p.Bypass || p.Keys},
		Recent:      []string{},
		ReplyTo:     c.replyTo(),
	}
	for _, id := range c.device.Recent {
		if id != c.id && len(req.Recent) < recentLimit-1 {
			req.Recent = append(req.Recent, id)
		}
	}
	labels, secrets, host := c.labels, c.secrets, c.opts.Host
	// The names of the machines are settings: the same permission.
	withMachines := c.granted()[KindConfig]
	var body []byte
	c.outside(func() {
		secrets.collect()
		if withMachines {
			req.Machines = machineList(host, labels)
		}
		for _, e := range events {
			// The words of the person get their labels here, at the last moment:
			// everything else was labelled when it was made.
			// Only a copy is changed: the file is written from the event meanwhile.
			open := e.linksOpen()
			if s, ok := e["text"].(string); ok {
				masked := event{}
				for k, v := range e {
					masked[k] = v
				}
				masked["text"] = labels.maskWords(s, open)
				delete(masked, linksOpenField)
				e = masked
			}
			req.Events = append(req.Events, e)
		}
		body = marshalText(req)
	})
	return body
}

// help — the API of this build: the server does not know it yet.
func (c *talk) help() event {
	routes := make([]any, 0, len(c.runner.routes))
	for _, r := range c.runner.routes {
		routes = append(routes, r)
	}
	return event{"type": evHelp, "routes": routes, "screens": []string{}}
}

// onError — true: a new conversation has begun and there is something to send
// again.
func (c *talk) onError(r *reply, s *step, quiet bool) bool {
	// The server did not take the step: its events go with the next message
	// under the same number.
	keep := func() {
		c.next = append(append([]event{}, s.events...), c.next...)
		c.step = nil
	}
	// refuse — the same, and the notice outlives a restart.
	refuse := func(kind NoticeKind) {
		keep()
		c.refused = true
		c.addNotice(kind, r)
		c.entries[len(c.entries)-1].kept = true
	}
	if r.errorCode == errRegion && r.region { // the service refused the L×Box server by both ways
		keep()
		c.newQueue()
		c.addOwnNotice(r)
		return false
	}
	if s.only(evCompress) && refusesCompress(r) {
		c.compressRefused(r)
		return false
	}
	switch r.errorCode {
	case errCodeRevoked, errCodeRequired:
		c.revoked(r, c)
	case errRateLimited:
		refuse(NoticeHourLimit)
		c.lockUntil(r.retryAt)
	case errBudgetExhausted:
		refuse(NoticeDayLimit)
		c.lockUntil(r.retryAt)
	case errOwnModelKey, errOwnModelLimit, errOwnModelMissing, errOwnModelFailed:
		keep()
		c.newQueue() // "Try again" begins with the first model
		c.addOwnNotice(r)
	case errRegion, errChatOff:
		// The chat is closed for the country or by the owner of the server: the
		// words and the results wait for the next message of the person.
		if s.only(evStart) {
			c.step = nil
			c.addNotice(NoticeMessage, r)
			break
		}
		refuse(NoticeMessage)
	case errCodeLimit:
		refuse(NoticeCodeLimit)
	case errUpstream:
		if s.only(evStart) {
			c.step = nil
			break
		}
		keep()
		if !quiet {
			c.addNotice(NoticeUpstream, r)
		}
	case errUnknownConversation, errBadRequest:
		var again []event
		for _, e := range append(append([]event{}, s.events...), c.next...) {
			if e.kind() == evMessage {
				again = append(again, e)
			}
		}
		if r.errorCode == errUnknownConversation && c.seq > 1 {
			c.gone = true
			c.addNotice(NoticeMessage, r)
			c.entries[len(c.entries)-1].kept = true
			c.moveOn(again)
			return false
		}
		first, before := c.seq == 1, c.labels
		c.begin()
		for _, e := range again {
			text, _ := e["text"].(string)
			c.labels.takeAnswers(before, text)
		}
		c.addNotice(NoticeMessage, r)
		// The very first step was refused: a repeat would give the same.
		if first || r.errorCode == errBadRequest || len(again) == 0 {
			c.unseen = true
			c.keep()
			c.changed()
			return false
		}
		c.next = again
		return true
	default:
		// too_large, unsupported_version and unknown ones.
		c.step = nil
		c.addNotice(NoticeMessage, r)
	}
	return false
}

// revoked — the server does not take the code any more; t is told first.
func (c *Controller) revoked(r *reply, t *talk) {
	c.forgetCode()
	c.store.writeDevice(c.device)
	c.closed = true
	for _, x := range append([]*talk(nil), c.talks...) {
		if !x.asleep {
			x.settle()
		}
	}
	if r.errorCode == errCodeRevoked {
		t.addNotice(NoticeRevoked, r)
	} else {
		t.addNotice(NoticeMessage, r)
	}
	if notice := *t.entries[len(t.entries)-1]; t != c.now {
		notice.kept = false
		c.now.add(&notice) // the input is closed there too
	}
}

// moveOn — the server does not know the conversation any more: it stays to be
// read, and the messages it did not take go in a new one.
func (c *talk) moveOn(events []event) {
	var again []event
	for _, e := range events {
		if e.kind() == evMessage {
			again = append(again, e)
		}
	}
	held := c.held
	c.held = nil
	c.settle()
	if len(again) == 0 {
		c.unseen = true
		if held != nil {
			c.heir().inherit(held)
		}
		c.keep()
		c.changed()
		return
	}
	left, kept := len(again), c.entries[:0:0]
	for i := len(c.entries) - 1; i >= 0; i-- {
		if e := c.entries[i]; e.kind == EntryUser && left > 0 {
			left--
			continue
		}
		kept = append(kept, c.entries[i])
	}
	for i, k := 0, len(kept)-1; i < k; i, k = i+1, k-1 {
		kept[i], kept[k] = kept[k], kept[i]
	}
	c.entries = kept
	if !c.asked() {
		c.title = ""
	}
	t := c.newTalk()
	if held != nil {
		t.inherit(held)
	}
	for _, e := range again {
		text, _ := e["text"].(string)
		t.labels.takeAnswers(c.labels, text)
		t.add(&entry{kind: EntryUser, text: text})
	}
	t.next, t.last, t.draft = again, time.Now(), c.draft
	c.draft = ""
	c.keep()
	t.keep()
	if c == c.now {
		c.show(t)
	}
	if !c.asked() && !c.dead && c.changing != c {
		c.bury()
	}
	c.trim()
	t.startPump()
	c.changed()
}

func (c *Controller) lockUntil(at time.Time) {
	if at.IsZero() {
		return
	}
	c.lockedUntil = at
	stopTimer(c.unlock)
	c.unlock = time.AfterFunc(time.Until(at)+time.Second, c.changed)
}

// ─── the answer of the model ───

var linkRe = regexp.MustCompile(`\[([^\[\]\n]+)\]\(([a-z]+:[^()\s]+)\)`)

func plainLinks(text string) string {
	return linkRe.ReplaceAllStringFunc(text, func(m string) string {
		p := linkRe.FindStringSubmatch(m)
		if p[1] == p[2] || strings.HasPrefix(p[2], "lxbox:") {
			return p[1]
		}
		return p[1] + " (" + p[2] + ")"
	})
}

func (c *talk) onItems(items []map[string]any, seq int, model string) {
	for _, i := range items {
		if i["type"] == "request" || i["type"] == "run" {
			c.asks = append(c.asks, ask(i))
		}
	}
	if text := answerText(items); text != "" {
		c.add(&entry{kind: EntryAnswer, text: text, seq: seq, labels: c.labels, model: model})
	}
}

// answerAsks does the asks in order up to the first one that needs the person.
func (c *talk) answerAsks(current func() bool) {
	for current() && len(c.asks) > 0 && !c.cardWaits() {
		// The person has written: the server closes these asks by itself.
		if hasEvent(c.next, evMessage) {
			c.asks = nil
			return
		}
		a := c.asks[0]
		c.asks = c.asks[1:]
		if a["type"] == "request" {
			c.onRequest(a)
		} else {
			c.onRun(a)
		}
	}
}

// room — how much place is left in the step: the answers to several asks share
// it.
func (c *talk) room() int {
	taken := 0
	for _, e := range c.next {
		list, ok := e["results"].([]any)
		if !ok {
			taken += c.weight(map[string]any(e))
			continue
		}
		short := event{}
		for k, v := range e {
			short[k] = v
		}
		short["results"] = nil
		taken += len(marshalText(short)) + c.listWeight(list)
	}
	if left := maxStepBytes - taken; left > 0 {
		return left
	}
	return 0
}

// weighed — how long a record is in JSON. The record itself is kept here so that
// no other one takes its address.
type weighed struct {
	record map[string]any
	size   int
}

// weight — the length of a record in JSON, counted once: megabytes would hold
// the mutex, and the window with it. A weighed record does not change.
func (c *talk) weight(v any) int {
	m, ok := v.(map[string]any)
	if !ok {
		return len(marshalText(v))
	}
	at := reflect.ValueOf(m).Pointer()
	known, ok := c.weights[at]
	if !ok {
		known = weighed{m, len(marshalText(m))}
		c.keepWeight(known)
	}
	return known.size
}

func (c *talk) keepWeight(w weighed) {
	if c.weights == nil {
		c.weights = map[uintptr]weighed{}
	}
	c.weights[reflect.ValueOf(w.record).Pointer()] = w
}

func (c *talk) listWeight(list []any) int {
	n := 0
	for _, v := range list {
		n += c.weight(v) + 1
	}
	return n
}

// granted — the kinds that leave without a question, with those already agreed.
func (c *talk) granted() kindSet {
	p := c.device.Permissions
	return kindSet{
		KindLogs:    p.Bypass || p.Logs || c.consent[KindLogs],
		KindConfig:  p.Bypass || p.Config || c.consent[KindConfig],
		KindDevice:  p.Bypass || p.API || c.consent[KindDevice],
		KindNetwork: p.Bypass || p.API || c.consent[KindNetwork],
	}
}

func declined(what []DataKind) event {
	if what == nil {
		what = []DataKind{}
	}
	return event{"type": evDataDeclined, "what": what}
}

func (c *talk) onRequest(a ask) {
	list, _ := a["what"].([]any)
	var what []DataKind
	apps := false
	for _, x := range list {
		if x == string(kindApps) {
			apps = true
		} else if k, ok := parseKind(x); ok && !(kindSet{}).with(what)[k] {
			what = append(what, k)
		}
	}
	if len(what) == 0 {
		if apps {
			what = []DataKind{kindApps}
		}
		c.next = append(c.next, declined(what))
		return
	}
	e := c.add(&entry{kind: EntryData, what: what, text: textOf(a, "why"), labels: c.labels, state: CardWaiting})
	e.withApps = apps
	e.full = a["full"] == true
	if c.granted().containsAll(what) {
		c.sendData(e)
	}
}

func (s kindSet) with(kinds []DataKind) kindSet {
	for _, k := range kinds {
		s[k] = true
	}
	return s
}

func (c *talk) sendData(e *entry) {
	epoch, builder := c.epoch, c.snapshot
	e.state = CardRunning
	c.keep() // the launcher may be closed before it is gathered
	c.changed()
	var data map[string]any
	room := c.room()
	c.outside(func() {
		data = builder.build(e.what, e.full)
		fitData(data, room)
	})
	if epoch != c.epoch {
		return
	}
	ev := event{"type": evData}
	for k, v := range data {
		ev[k] = v
	}
	if e.withApps {
		ev[string(kindApps)] = map[string]any{"error": "not available on a computer"}
	}
	c.next = append(c.next, ev)
	e.state = CardDone
	c.changed()
}

// fitData fits the kinds into room: each has an equal share, the settings also
// get what the others left.
func fitData(data map[string]any, room int) {
	share, left := room/len(data), room
	tooLarge := func(size int) any {
		return map[string]any{"error": "too large, read the parts through the API", "size": size}
	}
	for k, v := range data {
		if k == string(KindConfig) {
			continue
		}
		size := len(marshalText(v))
		if size > share {
			data[k] = tooLarge(size)
			continue
		}
		left -= size
	}
	config, ok := data[string(KindConfig)]
	if !ok {
		return
	}
	size := 0
	if c, ok := config.(*configSnapshot); ok {
		config, size = c.fit(left)
	} else {
		size = len(marshalText(config))
	}
	if size > left {
		config = tooLarge(size)
	}
	data[string(KindConfig)] = config
}

func (c *talk) onRun(a ask) {
	list, _ := a["calls"].([]any)
	if len(list) == 0 {
		return
	}
	e := &entry{kind: EntryRun, runID: textOf(a, "id"), lost: textOf(a, "lost"), labels: c.labels, state: CardWaiting, clock: startClock()}
	e.noRollback = a["no_rollback"] == true
	for _, x := range list {
		e.calls = append(e.calls, guarded(c.runner.newCall(x), c.labels))
	}
	refused := c.runner.refuse(e.calls, c.granted())
	if refused == nil && needsCard(e.calls) {
		switch {
		case c.outdated:
			refused = notStarted(e.calls, http.StatusConflict, outdatedError)
		case c.unchecked(): // the batch before, of the same answer
			refused = notStarted(e.calls, http.StatusServiceUnavailable, uncheckedError)
		}
	}
	if refused != nil {
		c.finish(e, c.events(e, refused), nil)
		return
	}
	parts := batchParts(e.calls)
	e.calls = parts[0]
	for _, p := range parts[1:] {
		e.rest = append(e.rest, p...)
	}
	c.prepareCalls(e)
	c.add(e)
	c.offerDisable(e)
	// Meanwhile the person may have written or left the conversation.
	if c.isFree(e) && c.owns(e) && e.state == CardWaiting {
		c.execute(e, false)
	} else if e.state == CardWaiting {
		e.clock.turn(true)
	}
}

// isFree — a part of a batch runs without a question.
func (c *talk) isFree(e *entry) bool {
	p := c.device.Permissions
	free := p.Bypass || p.API
	if e.changes() {
		free = (p.Bypass || p.Change) && !e.dangerous() && !e.noRollback
		if free && !p.Keys { // Bypass does not cover it: the words may be of a stranger
			secrets, away := c.secrets, false
			c.outside(func() { away = sendsKeyAway(e, secrets) })
			free = !away
		}
	}
	return free
}

// offerDisable reads again what goes with the deletions of a card and whether the
// only one may be replaced by switching off.
func (c *talk) offerDisable(e *entry) {
	c.countLoss(e)
	var deletion *Call
	for i := range e.calls {
		if e.calls[i].Method == http.MethodDelete {
			if deletion != nil {
				return
			}
			deletion = &e.calls[i]
		}
	}
	if deletion == nil {
		return
	}
	runner, can := c.runner, false
	c.outside(func() { can = runner.canDisable(*deletion) })
	if can != e.canDisable {
		e.canDisable = can
		c.changed()
	}
}

// offerDisableLater — the cards that waited since the last start.
func (c *talk) offerDisableLater() {
	for _, e := range c.entries {
		if e.kind == EntryRun && e.state == CardWaiting {
			go func(e *entry) {
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.owns(e) {
					c.offerDisable(e)
				}
			}(e)
		}
	}
}

// sendsKeyAway — a key would go not where it is used already: the call puts it
// next to an address the record of its server does not have. This is always
// asked about; editing the server itself (MTU, SNI, port) is not. Works without
// the mutex: the calls of an entry do not change.
func sendsKeyAway(e *entry, secrets *secretCollector) bool {
	for i, call := range e.calls {
		if len(e.uses[i]) == 0 {
			continue
		}
		api, err := e.labels.restoreAPI(call.API)
		if err != nil {
			return true
		}
		body, err := e.labels.restoreBody(call.Body)
		if err != nil {
			return true
		}
		target := addressesIn(body)
		textAddresses(target, api)
		if plain, err := url.QueryUnescape(api); err == nil {
			textAddresses(target, plain)
		}
		for _, use := range e.uses[i] {
			var home map[string]bool
			if use.Origin == OriginMessage {
				home = addressesIn(use.id.full())
			} else {
				home = secrets.homeAddresses(use.id)
			}
			if home == nil && len(use.home) == 0 {
				return true
			}
			for a := range target {
				if !home[a] && !use.home[a] { // or the person sent the key in a link with it
					return true
				}
			}
		}
	}
	return false
}

// execute runs a part of a batch and those after it that need no question.
// Around the changes: a snapshot before them, a check of the link after them.
func (c *talk) execute(e *entry, disable bool) {
	epoch, turn, runner := c.epoch, c.turn, c.runner
	// cut — stopped or written to: not to go further than the part that has begun.
	stopped := func() bool { return turn != c.turn }
	cut := func() bool { return stopped() || c.typed() }
	var chain *guardedPart // the part before, with no check of the link yet
	mine := false          // the turn to change the settings
	for {
		consent := c.granted()
		e.state = CardRunning
		if e.changes() && !mine {
			c.changed()
			if !c.takeTurn(func() bool { return epoch != c.epoch || cut() }) {
				e.state = CardCancelled
				if epoch == c.epoch && e.offset > 0 {
					c.finishDeclined(e) // the assistant has not seen the first parts yet
				}
				c.changed()
				return
			}
			mine = true
			defer c.passTurn()
			if c.outdated { // undone from another conversation meanwhile
				c.midBatch = false
				c.refuseBatch(e, http.StatusConflict, outdatedError)
				return
			}
		}
		c.midBatch = len(e.rest) > 0
		c.keep() // the launcher may be closed in the middle of the changes
		c.changed()
		var part *guardedPart
		var watch *editWatch
		if c.guard != nil && (chain != nil || e.covered()) {
			var status int
			var text string
			part, status, text = c.beforeChanges(e, chain)
			if epoch != c.epoch {
				return
			}
			if text != "" {
				c.refuseBatch(e, status, text)
				return
			}
			part.calls = append(append([]Call{}, part.calls...), e.calls...)
			watch = &editWatch{guard: c.guard, last: part.before.Settings}
		}
		held, card, startsThen := c.held, e, 0
		var results []CallResult
		var back *entry
		var print SettingsPrint
		var printErr error
		c.outside(func() {
			runner.watch = watch
			results = runner.run(card.calls, consent, card.changes(), disable, func() bool {
				c.mu.Lock()
				defer c.mu.Unlock()
				return stopped()
			}, func(i int, r CallResult) {
				first := c.guard != nil && stopsVPN(card.calls[i]) && !r.Skipped
				starts := 0
				if first {
					starts = c.guard.VPN().Starts
				}
				c.mu.Lock()
				defer c.mu.Unlock()
				if first && card.results[i] == nil {
					startsThen = starts
				}
				card.results[i] = &r
				c.changed()
			})
			if part != nil {
				back = vpnBack(card, results, runner, c.guard, startsThen, part.mark)
				// At once: the VPN is waited for next, and an edit made meanwhile is
				// of the person.
				print, printErr = c.guard.Print()
				if last := watch.last; printErr == nil && last != "" && print.Settings != last {
					watch.edited = true
				}
			}
			runner.watch = nil
			for i := range results {
				results[i].weigh(c.guard != nil && !card.calls[i].undoReturns())
			}
		})
		if part != nil && held != nil {
			if printErr == nil {
				held.Print = &print
			}
			held.Edited = held.Edited || watch.edited
		}
		if epoch != c.epoch {
			e.state = CardDone
			c.midBatch = false
			c.changed()
			return
		}
		c.keep()
		full := make([]any, 0, len(results))
		whole := back == nil
		for _, r := range results {
			full = append(full, r.toEvent())
			// Not rebuilt — the changes do not work: do not go further.
			whole = whole && r.OK() && (r.Rebuild == nil || r.Rebuild.Status < 400)
		}
		if c == c.now {
			c.store.writeAnswers(answersFile(c.id, e.runID, e.offset), full, c.labels.withoutOwnKeys)
		}
		done := c.events(e, results)
		if back != nil {
			back.byStop = stopped() && !failed(results)
		}
		var next *entry
		free := false
		if whole && len(e.rest) > 0 && !cut() {
			next = &entry{
				kind: EntryRun, runID: e.runID, lost: e.lost, labels: e.labels, state: CardWaiting,
				offset: e.offset + len(e.calls), carry: done, noRollback: e.noRollback,
			}
			parts := batchParts(e.rest)
			next.calls = parts[0]
			for _, p := range parts[1:] {
				next.rest = append(next.rest, p...)
			}
			c.prepareCalls(next)
			free = c.isFree(next)
			if cut() {
				next, free = nil, false
			}
		}
		var extra map[string]any
		switch {
		case part == nil || held == nil:
		case part.linked && !free:
			extra = c.verify(e.runID, held, part)
		case !part.linked && !e.noRollback:
			extra = map[string]any{"rolled_back": false, "rollback_reason": reasonWasOffline}
		}
		e.state = CardDone
		c.changed()
		if epoch != c.epoch {
			c.midBatch = false
			return
		}
		extra = merged(e.carryExtra, extra)
		if cut() {
			next = nil
			if whole && len(e.rest) > 0 && extra["rollback_reason"] != reasonNoConnection {
				extra = merged(extra, map[string]any{"declined": true})
			}
		}
		if next == nil || extra["rollback_reason"] == reasonNoConnection {
			if back != nil {
				back.labels = c.labels
				c.add(back)
				extra = merged(extra, map[string]any{"connection_restored": back.text == ""})
				if back.text != "" {
					extra["connection_restore_error"] = back.text
				}
			}
			c.finish(e, done, extra)
			return
		}
		next.carryExtra = extra
		e.rest = nil // the next part has them now
		next.clock = e.clock
		if !free {
			next.clock.turn(true)
		}
		c.add(next)
		c.offerDisable(next)
		if !free {
			c.unseen = true
			c.changed()
			return
		}
		e, disable, chain = next, false, part
	}
}

// failed — some call or the rebuild next to it did not succeed.
func failed(results []CallResult) bool {
	for _, r := range results {
		if !r.Skipped && !r.OK() || r.Rebuild != nil && r.Rebuild.Status >= 400 {
			return true
		}
	}
	return false
}

func merged(a, b map[string]any) map[string]any {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := map[string]any{}
	for _, m := range []map[string]any{a, b} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// refuseBatch — a part of a batch is not started.
func (c *talk) refuseBatch(e *entry, status int, text string) {
	results := notStarted(e.calls, status, text)
	for i := range results {
		e.results[i] = &results[i]
	}
	e.state = CardDone
	c.finish(e, c.events(e, results), nil)
	c.changed()
}

// events — the results of the parts before e and of e itself as they go to the
// server; what does not fit into the step is replaced by its size.
func (c *talk) events(e *entry, results []CallResult) []any {
	out := append([]any{}, e.carry...)
	left := c.room() - c.listWeight(out)
	for i, r := range results {
		// Neither the launcher nor "Undo all" brings this one back.
		forGood := c.guard != nil && !e.calls[i].undoReturns()
		if r.sent.record == nil {
			r.weigh(forGood)
		}
		ev, size := r.sent.record, r.sent.size
		if size > left {
			r.Body = map[string]any{"error": "the batch answer is too large, read this one alone", "size": size}
			rebuild := r.Rebuild
			r.Rebuild = nil
			r.weigh(forGood)
			ev = r.sent.record
			if rebuild != nil {
				ev["rebuild"] = map[string]any{"status": rebuild.Status}
			}
		} else {
			left -= size
			c.keepWeight(r.sent)
		}
		out = append(out, ev)
	}
	return out
}

// finish — the batch ended on the part e: the results of all the parts go in
// one event, the calls left were not run.
func (c *talk) finish(e *entry, results []any, extra map[string]any) {
	for range e.rest {
		results = append(results, skippedResult.toEvent())
	}
	ev := event{"type": evResults, "run": e.runID, "results": results}
	for k, v := range merged(e.carryExtra, extra) {
		ev[k] = v
	}
	e.clock.put(ev)
	c.next = append(c.next, ev)
	if !c.midBatch && e.offset == 0 {
		return
	}
	c.midBatch = false
	// The snapshot was kept for the sake of the next part.
	if h := c.held; c.guard != nil && h != nil && !h.Unchecked {
		go func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if applied := c.applied(); c.held == h && !h.Unchecked && !c.midBatch && !c.working() {
				c.checked(applied)
				c.keep()
			}
		}()
	}
}

// finishDeclined — the person refused the part e, not an error stopped the
// batch; those before it are done.
func (c *talk) finishDeclined(e *entry) {
	results := append([]any{}, e.carry...)
	for range e.calls {
		results = append(results, skippedResult.toEvent())
	}
	c.finish(e, results, map[string]any{"declined": true})
}

func (c *talk) stepAnswer(id int64, call int) (text string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.find(id, EntryRun)
	if e == nil || call < 0 || call >= len(e.results) || e.results[call] == nil || e.results[call].Skipped {
		return "", false
	}
	body := e.results[call].Body
	saved := body == nil && e.fromDisk
	file := answersFile(c.id, e.runID, e.offset)
	c.outside(func() {
		if saved {
			list := c.store.readAnswers(file)
			if call >= len(list) {
				return
			}
			res, _ := list[call].(map[string]any)
			if d, disabled := res["disable"].(map[string]any); disabled {
				res = d
			}
			if body, ok = res["body"]; !ok {
				return
			}
		}
		text, ok = bodyText(body), true
	})
	return text, ok
}

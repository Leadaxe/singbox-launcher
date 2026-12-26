package aichat

import (
	"math/rand"
	"time"

	"singbox-launcher/internal/debuglog"
)

// Once in a while the launcher asks the chat server whether the L×Box team has
// written. One request for the whole computer, silent whatever comes of it.
//
// While a conversation is going on it asks by terms: 10 minutes, 30, then every
// two hours; a message to L×Box without an answer counts as one too. When none
// is — they are finished, read only or deleted — it asks
// once after the start of the launcher and once a day of its work, never sooner
// than in two hours. A request that did not get through is repeated once, two
// minutes after the VPN is connected.

// ChatState — is a conversation going on.
type ChatState string

const (
	ChatOpen     ChatState = "open"
	ChatFinished ChatState = "finished"
)

// MessageFrom — in whose name a message of the server is written.
type MessageFrom string

const (
	FromTeam      MessageFrom = "team"
	FromAssistant MessageFrom = "assistant"
)

// MessageButton — a button under such a message; URL is https:// or lxbox://.
type MessageButton struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

const (
	// pollLook — how often the launcher looks at the clock. A timer set for the
	// term itself would stand still while the computer sleeps.
	pollLook = time.Minute
	// pollFirstLook — the launcher starts with the system: the network and the VPN
	// come first.
	pollFirstLook = 15 * time.Second
	// restFloor and restTerm — while no conversation is going on: not sooner after
	// the last request, a restart included, and when again after a good one.
	restFloor = 2 * time.Hour
	restTerm  = 24 * time.Hour
	// afterVPN — the repeat of a lost request.
	afterVPN = 2 * time.Minute
	// maxShown — the numbers of messages kept in state.json: the server repeats
	// them for thirty days.
	maxShown = 500
)

// The terms until the server names its own, seconds.
var defaultPollTerms = []int64{600, 1800, 7200}

const defaultPollSpread = 900

// pollState — when to ask next. A new one is made at every change.
type pollState struct {
	Next int64 `json:"next"` // ms
	Step int   `json:"step"` // the number of the term Next was counted by; -1 — it is Rest
	// Terms and Spread — as the server said last, seconds; the last term gets a
	// random addition up to Spread.
	Terms  []int64 `json:"next_s,omitempty"`
	Spread *int64  `json:"spread_s,omitempty"`
	// While no conversation is going on. Asked — the last request, ms, whatever
	// it was for. Failed — it did not get through and was not repeated yet. Rest —
	// restTerm of the server, seconds.
	Asked  int64 `json:"asked,omitempty"`
	Failed bool  `json:"failed,omitempty"`
	Rest   int64 `json:"rest_s,omitempty"`
}

func (p pollState) terms() []int64 {
	if len(p.Terms) == 0 {
		return defaultPollTerms
	}
	return p.Terms
}

func (p pollState) rest() time.Duration {
	if p.Rest == 0 {
		return restTerm
	}
	return time.Duration(p.Rest) * time.Second
}

func (p pollState) spread() int64 {
	if p.Spread == nil {
		return defaultPollSpread
	}
	return *p.Spread
}

// due — the term has passed. One further than the terms allow was counted by a
// clock that has been set back since.
func (p *pollState) due(now time.Time) bool {
	if p == nil || p.Next == 0 {
		return true
	}
	most := p.spread() + 1
	for _, t := range p.terms() {
		most += t
	}
	if p.Step < 0 {
		most = int64(p.rest()/time.Second) + 1
	}
	left := time.UnixMilli(p.Next).Sub(now)
	return left <= 0 || left > time.Duration(most)*time.Second
}

// after — the same with the term of the step counted from now.
func (p pollState) after(step int, now time.Time, random func(int64) int64) *pollState {
	terms := p.terms()
	if step >= len(terms) {
		step = len(terms) - 1
	}
	wait := terms[step]
	if spread := p.spread(); step == len(terms)-1 && spread > 0 {
		wait += random(spread + 1)
	}
	p.Step, p.Next = step, now.Add(time.Duration(wait)*time.Second).UnixMilli()
	return &p
}

func wallClock() time.Time { return time.Now().Round(0) }

func randomUpTo(n int64) int64 { return rand.Int63n(n) }

func (c *Controller) pollLoop() {
	look := time.NewTimer(pollFirstLook)
	defer look.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-look.C:
		}
		c.newsTick()
		c.askNews(false)
		look.Reset(pollLook)
	}
}

func (c *Controller) pollNow() pollState {
	if c.device.Poll == nil {
		return pollState{}
	}
	return *c.device.Poll
}

// pollSoon — there is a talk going on: from the first term again.
func (c *Controller) pollSoon() {
	c.device.Poll = c.pollNow().after(0, c.clock(), c.random)
	c.store.writeDevice(c.device)
}

// askNews asks when the term has passed; finished — the person has just finished
// a conversation: the server is told without waiting. Blocks for the time of the
// request.
func (c *Controller) askNews(finished bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.polling {
		c.pollAgain = c.pollAgain || finished
		return
	}
	c.polling = true
	defer func() { c.polling = false }()
	c.askOnce(finished)
	for c.pollAgain {
		c.pollAgain = false
		c.askOnce(true)
	}
}

// asks — the server may have something for this computer: the AI chat is on or
// the person has written to L×Box.
func (c *Controller) asks() bool { return c.device.Active || c.letters.Wrote }

// toAsk — ready: see asks; open: some conversation is going on; what the server
// has not been told.
func (c *Controller) toAsk() (ready, open bool, finish []finishRecord) {
	if !c.loaded || !c.asks() || c.device.Token == "" || c.stopped() {
		return false, false, nil
	}
	open = c.letters.Wrote && c.letters.Open
	for _, t := range c.talks {
		if !t.listed() || t.readOnly() != "" {
			continue
		}
		open = open || t.state != ChatFinished && !t.onlyLetter()
		if t.closing > 0 && len(finish) < maxFinish {
			finish = append(finish, finishRecord{Conversation: t.id, Seq: t.closing})
		}
	}
	for _, f := range c.device.Gone {
		if c.device.Active && len(finish) < maxFinish {
			finish = append(finish, f)
		}
	}
	return true, open, finish
}

// retryDue — it is time for the repeat after the VPN was connected.
func (c *Controller) retryDue() bool {
	return !c.retryAt.IsZero() && !c.clock().Before(c.retryAt) && (c.opts.Host.VPNOn == nil || c.opts.Host.VPNOn())
}

// restDue — the same as due while no conversation is going on.
func (c *Controller) restDue() bool {
	p, now := c.pollNow(), c.clock()
	since := now.Sub(time.UnixMilli(p.Asked))
	switch {
	case p.Asked == 0:
		return !c.askedOnce
	case since < 0: // the clock was set back
		return true
	case since < restFloor:
		return false
	}
	return !c.askedOnce || since >= p.rest()
}

// VPNConnected — the VPN of this computer came up. A request lost before that is
// repeated once.
func (c *Controller) VPNConnected() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.vpnAt = c.clock()
	if c.pollNow().Failed {
		c.retryAt = c.vpnAt.Add(afterVPN)
	}
}

// lost — nobody has got the request. The VPN may have come up while it was on
// its way.
func (c *Controller) lost() {
	p := c.pollNow()
	p.Failed = true
	c.device.Poll = &p
	c.store.writeDevice(c.device)
	if at := c.vpnAt.Add(afterVPN); !c.vpnAt.IsZero() && at.After(c.clock()) {
		c.retryAt = at
	}
}

func (c *Controller) askOnce(finished bool) {
	ready, open, finish := c.toAsk()
	retry := !open && c.retryDue()
	due := open && c.device.Poll.due(c.clock()) || !open && (retry || c.restDue())
	if !ready || c.sleeps() || !(due || finished && len(finish) > 0) {
		return
	}
	online := false
	c.outside(func() { online = c.network() })
	if ready, open, finish = c.toAsk(); !ready {
		return
	}
	if !online { // the term waits for the network
		if !open && !retry {
			c.askedOnce = true
			c.lost()
		}
		return
	}
	// Before the request: whatever comes of it, the next one is not sooner.
	p := c.pollNow()
	if due && open {
		step := 0
		if c.device.Poll != nil {
			step = p.Step + 1
		}
		p = *p.after(step, c.clock(), c.random)
	}
	p.Asked, p.Failed = c.clock().UnixMilli(), false
	c.askedOnce, c.retryAt = true, time.Time{}
	c.device.Poll = &p
	c.store.writeDevice(c.device)
	mine := c.device.Poll
	revs := map[*talk]int{}
	for _, t := range c.talks {
		revs[t] = t.stateRev
	}
	at, token, account, relay, turn := c.address(), c.device.Token, c.device.Account, c.now.route.relay, c.letters.turn
	var r *reply
	c.outside(func() { r = c.client.poll(at, token, finish, relay) })
	if c.stopped() || !c.asks() || c.device.Token != token || c.device.Account != account {
		return
	}
	if r == nil {
		if !open && !retry {
			c.lost()
		}
		return
	}
	code := r.errorCode
	if code == errCodeRevoked && !c.device.Active { // there is no AI chat to turn off
		code = errCodeRequired
	}
	switch code {
	case "":
	case errCodeRequired:
		// The server has nothing for this computer, no more than that: nothing is
		// erased, ask in a day.
		c.told(finish)
		c.takeAuthor(nil, turn, nil)
		p := c.pollNow()
		p.Step, p.Next = -1, c.clock().Add(p.rest()).UnixMilli()
		c.device.Poll = &p
		c.store.writeDevice(c.device)
		return
	case errCodeRevoked:
		c.revoked(r, c.now)
		c.now.keep()
		c.changed()
		return
	case errBadRequest:
		c.told(finish) // or every request after it would be refused too
		return
	default: // the chat is closed, or the server does not know the poll yet
		return
	}
	c.told(finish)
	a := r.news()
	c.takeTerms(a, due && open && c.device.Poll == mine)
	news, letters := c.takeNews(a.dialogs, revs)
	if (c.takeAuthor(a.author, turn, letters) || news) && !c.stopped() && c.asks() {
		c.pollSoon()
	}
	c.changed()
}

// takeTerms — recount: the next request was put off by the terms known before.
func (c *Controller) takeTerms(a pollAnswer, recount bool) {
	p := c.pollNow()
	was := p
	if a.rest > 0 {
		p.Rest = a.rest
	}
	if a.terms != nil {
		p.Terms = a.terms
	}
	if a.spread >= 0 {
		p.Spread = &a.spread
	}
	same := was.spread() == p.spread() && was.Rest == p.Rest && len(was.terms()) == len(p.terms())
	for i := 0; same && i < len(p.terms()); i++ {
		same = was.terms()[i] == p.terms()[i]
	}
	if same {
		return
	}
	if recount {
		p = *p.after(p.Step, c.clock(), c.random)
	}
	c.device.Poll = &p
	c.store.writeDevice(c.device)
}

// told — the server knows of these.
func (c *Controller) told(finish []finishRecord) {
	for _, f := range finish {
		for i, g := range c.device.Gone {
			if g == f {
				c.device.Gone = append(c.device.Gone[:i:i], c.device.Gone[i+1:]...)
				c.store.writeDevice(c.device)
				break
			}
		}
		if t := c.byNumber(f.Conversation); t != nil && t.closing == f.Seq {
			t.wake() // the head is written with the file
			if t.closing == f.Seq {
				t.closing = 0
				t.keep()
			}
		}
	}
}

// byNumber — by the number on the server.
func (c *Controller) byNumber(id string) *talk {
	for _, t := range c.talks {
		if t.id == id && id != "" && !t.deleted && !t.broken {
			return t
		}
	}
	return nil
}

// takeNews — revs: talk.stateRev when the request went. true — there was a
// message not shown yet; letters — what is for the L×Box chat.
func (c *Controller) takeNews(dialogs []pollDialog, revs map[*talk]int) (news bool, letters []teamLetter) {
	for _, d := range dialogs {
		t := c.byNumber(d.conversation)
		if t == nil {
			letters = append(letters, d.letters()...)
			continue
		}
		news = t.takeMessages(d.messages) || news
		if rev, asked := revs[t]; asked && rev == t.stateRev {
			t.takeCompressed(d.compressed)
			t.takeState(d.state)
		}
	}
	return news, letters
}

// takeMessages shows those not shown yet. The server repeats them in every
// answer, so nothing is lost with a connection.
func (c *talk) takeMessages(list []teamMessage) bool {
	if len(list) == 0 {
		return false
	}
	c.wake()
	if c.dead || c.deleted || c.broken {
		return false
	}
	count := 0
	for _, m := range list {
		if !c.isNew(m.id) {
			continue
		}
		c.remember(m.id)
		// The launcher was closed before the list was written.
		if c.hasMessage(m.id) {
			continue
		}
		count++
		if m.at.IsZero() {
			m.at = c.clock()
		}
		c.add(&entry{kind: EntryMessage, messageID: m.id, from: m.from, text: m.text, at: m.at, button: m.button, labels: c.labels})
		if c.last.Before(m.at) {
			c.last = m.at
		}
		c.wrote = m.from
	}
	c.writeShown()
	if count == 0 {
		return false
	}
	debuglog.InfoLog("aichat: %d new messages of the server in a conversation", count)
	c.unseen = true
	c.keep()
	c.changed()
	return true
}

// takeState — the word of the server is above what is kept here, but not above
// what it does not know yet: that the person has finished the conversation or
// has written into it.
func (c *talk) takeState(s ChatState) {
	if s == "" || s == c.currentState() {
		return
	}
	rev := c.stateRev
	c.wake()
	if c.dead || c.broken || rev != c.stateRev || c.closing > 0 || c.busy || c.working() || c.typed() || c.step != nil && hasEvent(c.step.events, evMessage) {
		return
	}
	c.setState(s)
	c.keep()
	c.changed()
}

func (c *talk) currentState() ChatState {
	if c.state == ChatFinished {
		return ChatFinished
	}
	return ChatOpen
}

// setState — nothing is asked in a finished conversation: neither the question
// the assistant promised nor the rating.
func (c *talk) setState(s ChatState) {
	c.state, c.closing = s, 0
	c.stateRev++
	if s == ChatFinished {
		c.laterAt, c.laterText, c.rateAt = time.Time{}, "", time.Time{}
		c.arm()
	}
}

func (c *talk) canFinish() bool {
	return c.currentState() == ChatOpen && !c.onlyLetter() && c.listed() && c.readOnly() == "" && !c.busy && !c.working() && !c.cardWaits()
}

// FinishChat — "Finish the conversation": the server is asked rarely when no other
// one is going on, a new message opens it again. Works without a connection: the server is
// told later. Reads a file: not for the thread of the window. false — there is no
// such conversation, it is finished already, read only or at work.
func (c *Controller) FinishChat(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	t := c.chat(id)
	if t == nil || !t.canFinish() {
		return false
	}
	t.wake()
	if t.dead || t.deleted || !t.canFinish() {
		return false // meanwhile
	}
	t.setState(ChatFinished)
	t.closing = t.lastStep() // 0 — the server has not heard of it at all
	t.keep()
	c.changed()
	go c.askNews(true)
	return true
}

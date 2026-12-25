package aichat

import (
	"math/rand"
	"time"

	"singbox-launcher/internal/debuglog"
)

// Once in a while the launcher asks the chat server whether the L×Box team has
// written into a conversation that is not finished. One request for the whole
// computer, silent whatever comes of it.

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
)

// The terms until the server names its own, seconds.
var defaultPollTerms = []int64{600, 1800, 7200}

const defaultPollSpread = 900

// pollState — when to ask next. A new one is made at every change.
type pollState struct {
	Next int64 `json:"next"` // ms
	Step int   `json:"step"` // the number of the term Next was counted by
	// Terms and Spread — as the server said last, seconds; the last term gets a
	// random addition up to Spread.
	Terms  []int64 `json:"next_s,omitempty"`
	Spread *int64  `json:"spread_s,omitempty"`
}

func (p pollState) terms() []int64 {
	if len(p.Terms) == 0 {
		return defaultPollTerms
	}
	return p.Terms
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

// toAsk — is there a conversation to ask about, and what the server has not been
// told.
func (c *Controller) toAsk() (open bool, finish []finishRecord) {
	if !c.loaded || !c.device.Active || c.device.Token == "" || c.stopped() {
		return false, nil
	}
	for _, t := range c.talks {
		if !t.listed() || t.readOnly() != "" {
			continue
		}
		open = open || t.state != ChatFinished
		if t.closing > 0 && len(finish) < maxFinish {
			finish = append(finish, finishRecord{Conversation: t.id, Seq: t.closing})
		}
	}
	return open, finish
}

func (c *Controller) askOnce(finished bool) {
	open, finish := c.toAsk()
	due := c.device.Poll.due(c.clock())
	if c.sleeps() || !(due && (open || len(finish) > 0) || finished && len(finish) > 0) {
		return
	}
	online := false
	c.outside(func() { online = c.network() })
	open, finish = c.toAsk()
	if !online || !open && len(finish) == 0 {
		return // no network: the term waits for it
	}
	if due {
		// Before the request: whatever comes of it, the next one is not sooner.
		step := 0
		if p := c.device.Poll; p != nil {
			step = p.Step + 1
		}
		c.device.Poll = c.pollNow().after(step, c.clock(), c.random)
		c.store.writeDevice(c.device)
	}
	mine := c.device.Poll
	revs := map[*talk]int{}
	for _, t := range c.talks {
		revs[t] = t.stateRev
	}
	at, token, account, relay := c.address(), c.device.Token, c.device.Account, c.now.route.relay
	var r *reply
	c.outside(func() { r = c.client.poll(at, token, finish, relay) })
	if r == nil || c.stopped() || !c.device.Active || c.device.Token != token || c.device.Account != account {
		return
	}
	switch r.errorCode {
	case "":
	case errCodeRevoked, errCodeRequired:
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
	c.takeTerms(a, due && c.device.Poll == mine)
	if c.takeNews(a.dialogs, revs) && !c.stopped() && c.device.Active {
		c.pollSoon()
	}
	c.changed()
}

// takeTerms — recount: the next request was put off by the terms known before.
func (c *Controller) takeTerms(a pollAnswer, recount bool) {
	p := c.pollNow()
	was := p
	if a.terms != nil {
		p.Terms = a.terms
	}
	if a.spread >= 0 {
		p.Spread = &a.spread
	}
	same := was.spread() == p.spread() && len(was.terms()) == len(p.terms())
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
// message not shown yet.
func (c *Controller) takeNews(dialogs []pollDialog, revs map[*talk]int) (news bool) {
	for _, d := range dialogs {
		t := c.byNumber(d.conversation)
		if t == nil {
			continue
		}
		news = t.takeMessages(d.messages) || news
		if rev, asked := revs[t]; asked && rev == t.stateRev {
			t.takeCompressed(d.compressed)
			t.takeState(d.state)
		}
	}
	return news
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
	shown := map[string]bool{}
	for _, id := range c.shown {
		shown[id] = true
	}
	before := len(c.shown)
	for _, m := range list {
		if shown[m.id] {
			continue
		}
		shown[m.id] = true
		if m.at.IsZero() {
			m.at = c.clock()
		}
		c.shown = append(c.shown, m.id)
		c.add(&entry{kind: EntryMessage, messageID: m.id, from: m.from, text: m.text, at: m.at, button: m.button, labels: c.labels})
		if c.last.Before(m.at) {
			c.last = m.at
		}
		c.wrote = m.from
	}
	if len(c.shown) == before {
		return false
	}
	debuglog.InfoLog("aichat: %d new messages of the server in a conversation", len(c.shown)-before)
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
	return c.currentState() == ChatOpen && c.listed() && c.readOnly() == "" && !c.busy && !c.working() && !c.cardWaits()
}

// FinishChat — "Finish the conversation": the server is not asked about it any
// more, a new message opens it again. Works without a connection: the server is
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
	t.closing = t.seq - 1 // 0 — the server has not heard of it at all
	t.keep()
	c.changed()
	go c.askNews(true)
	return true
}

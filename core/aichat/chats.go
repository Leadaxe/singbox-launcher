package aichat

import (
	"sort"
	"strings"
	"time"

	"singbox-launcher/internal/debuglog"
)

// The conversations of this computer: the list, the one on the screen and the
// line in which they change the settings.

// maxChats — more conversations push out the oldest one.
const maxChats = 50

// ReadOnly — why a conversation cannot be continued; empty — it can.
type ReadOnly string

const (
	ReadOnlyOld    ReadOnly = "old"    // the server keeps a conversation for thirty days
	ReadOnlyGone   ReadOnly = "gone"   // the server does not know it any more
	ReadOnlyCode   ReadOnly = "code"   // it was begun with another promo code or key
	ReadOnlyBroken ReadOnly = "broken" // its file cannot be read
)

// Chat — a line of the list.
type Chat struct {
	ID string `json:"id"`
	// Title — the beginning of the first question; empty — there is none yet.
	Title string    `json:"title"`
	Last  time.Time `json:"last"` // the last message
	// OnScreen — the one View shows.
	OnScreen bool `json:"on_screen"`
	Unseen   bool `json:"unseen"`
	// Busy — the assistant is at work in it. Waits — a card waits for the person.
	Busy     bool      `json:"busy"`
	Waits    bool      `json:"waits"`
	ReadOnly ReadOnly  `json:"read_only,omitempty"`
	State    ChatState `json:"state"`
	// CanFinish — FinishChat will work.
	CanFinish bool `json:"can_finish"`
	// CompressBlock — why CompressChat will not work, empty — it will. Compressing
	// — it is at work.
	CompressBlock CompressBlock `json:"compress_block,omitempty"`
	Compressing   bool          `json:"compressing"`
	// Wrote — there is an unseen message of the team, in this name.
	Wrote MessageFrom `json:"wrote,omitempty"`
}

// titleOf — the beginning of a question in one line.
func titleOf(text string) string {
	const most = 120
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > most {
		r = append(r[:most], '…')
	}
	return string(r)
}

// Chats — the list, the newest first. A conversation nothing was said in is not
// there.
func (c *Controller) Chats() []Chat {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Chat{}
	for _, t := range c.talks {
		if t.listed() {
			x := Chat{
				ID: t.key, Title: t.title, Last: t.last, OnScreen: t == c.now, Unseen: t.unseen,
				Busy: t.busy || t.working(), Waits: t.cardWaits(), ReadOnly: t.readOnly(),
				State: t.currentState(), CanFinish: t.canFinish(),
				CompressBlock: t.compressBlock(), Compressing: t.compressing(),
			}
			if t.unseen {
				x.Wrote = t.wrote
			}
			out = append(out, x)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out
}

// OpenChat puts a conversation on the screen; what the previous one has begun
// goes on. Reads a file: not for the thread of the window. false — there is no
// such conversation.
func (c *Controller) OpenChat(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	t := c.chat(id)
	if t == nil {
		return false
	}
	t.wake()
	if t.dead || t.deleted {
		return false // meanwhile
	}
	c.show(t)
	return true
}

// NewConversation puts an empty conversation on the screen, the previous one
// stays in the list.
func (c *Controller) NewConversation() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	c.show(c.fresh())
	return true
}

// DeleteChat removes a conversation from this computer. An answer on its way is
// dropped; a change that has begun is finished and checked, and undone when the
// link is lost. false — there is no such conversation.
func (c *Controller) DeleteChat(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	t := c.chat(id)
	if t == nil || !t.listed() {
		return false
	}
	c.forgetRecent(t.id)
	if c.changing != t {
		if t == c.now {
			c.show(c.fresh())
		}
		t.bury()
		c.changed()
		return true
	}
	t.deleted = true // passTurn does the rest
	t.unseen = false
	if t.canStop() {
		t.stopWork()
	}
	if t == c.now {
		c.show(c.fresh())
	}
	t.keep()
	c.changed()
	return true
}

// chat — by the number in the list; nil — there is none.
func (c *Controller) chat(id string) *talk {
	for _, t := range c.talks {
		if t.key == id && !t.deleted {
			return t
		}
	}
	return nil
}

// of — the conversation with the entry: the window may show what was on the
// screen a moment ago.
func (c *Controller) of(entry int64) *talk {
	for _, t := range c.talks {
		for _, e := range t.entries {
			if e.id == entry && !t.deleted {
				return t
			}
		}
	}
	return c.now
}

func (c *Controller) newTalk() *talk {
	t := c.addTalk()
	t.begin()
	t.key = t.id
	return t
}

func (c *Controller) addTalk() *talk {
	t := &talk{Controller: c, account: c.device.Account, route: &route{}}
	t.cut, t.cutNow = newCut()
	t.models = newModelCaller(c.opts.ModelTransport, wireVersion(c.opts.Host.Version), c.countUsage)
	c.talks = append(c.talks, t)
	return t
}

// fresh — an empty conversation: the one that is there already or a new one.
func (c *Controller) fresh() *talk {
	for _, t := range c.talks {
		if t.blank() && (t.account == c.device.Account || len(t.entries) == 0 && t.seq == 1) {
			t.account = c.device.Account
			return t
		}
	}
	return c.newTalk()
}

// asked — there is a message of the person or of the team. Without one the conversation is
// neither in the list nor on the disk: a greeting alone is nothing to keep.
func (c *talk) asked() bool {
	if c.asleep {
		return c.title != ""
	}
	for _, e := range c.entries {
		if e.kind == EntryUser || e.kind == EntryMessage {
			return true
		}
	}
	return false
}

func (c *talk) blank() bool {
	return !c.asleep && !c.broken && !c.deleted && !c.dead && !c.gone && !c.asked()
}

func (c *talk) listed() bool { return !c.deleted && (c.broken || c.asked()) }

// show puts t on the screen.
func (c *Controller) show(t *talk) {
	if c.now == t {
		return
	}
	was := c.now
	c.now = t
	if was != nil && !was.dead && !was.deleted && !was.listed() && was.draft == "" && was.held == nil && was.changing != was {
		was.bury()
	}
	if c.device.OnScreen != t.key {
		c.device.OnScreen = t.key
		c.store.writeDevice(c.device)
	}
	t.sweepAnswers()
	t.checkTimers()
	t.offerDisableLater()
	if c.entered {
		t.resumeReads()
	}
	c.changed()
}

// readOnly — why nothing can be sent here any more.
func (c *talk) readOnly() ReadOnly {
	switch {
	case c.broken:
		return ReadOnlyBroken
	case c.gone:
		return ReadOnlyGone
	case !c.device.Active || c.account != c.device.Account:
		return ReadOnlyCode
	case !c.last.IsZero() && time.Since(c.last) > keepFor:
		return ReadOnlyOld
	}
	return ""
}

// settle — nothing will be sent any more: what waited for it is dropped, the
// words stay.
func (c *talk) settle() {
	for _, e := range c.entries {
		if e.state == CardWaiting {
			e.state = CardCancelled
		}
	}
	c.step, c.next, c.asks, c.refused, c.again = nil, nil, nil, false, false
	c.midBatch, c.outdated = false, false
	c.laterAt, c.laterText, c.rateAt = time.Time{}, "", time.Time{}
	c.arm()
	c.removeNotices(func(k NoticeKind) bool {
		return k != NoticeMessage && k != NoticeRevoked && k != NoticeOwnModel
	})
	if c.changing != c {
		c.forgetUndo()
	}
	c.keep()
}

// asleepTalk — a conversation of which only the head was read.
func (c *Controller) asleepTalk(key string, h chatHead) *talk {
	t := c.addTalk()
	t.id = h.Conversation
	t.key, t.asleep, t.broken = key, !h.broken, h.broken
	t.title, t.last, t.unseen, t.gone, t.deleted, t.head = h.Title, timeOf(h.Last), h.Unseen, h.Gone, h.Deleted, h
	t.state, t.closing, t.wrote, t.letterOf = h.State, h.Finish, h.Wrote, h.LetterOf
	if h.Account != "" {
		t.account = h.Account
	}
	if h.broken {
		t.begin()
	}
	return t
}

// wake reads the rest of the conversation. Lets the mutex go.
func (c *talk) wake() {
	if !c.asleep {
		return
	}
	var f conversationFile
	ok := false
	c.outside(func() { ok = c.store.readChat(c.key, &f) })
	if c.asleep && !c.dead {
		c.take(f, ok)
	}
}

func (c *talk) take(f conversationFile, ok bool) {
	c.asleep = false
	if !ok || !c.restore(f) {
		c.entries = nil
		c.begin()
		c.broken = true
		return
	}
	c.extra = f.extra
	if f.Head == nil && c.device.OwnUsage != nil && c.device.OwnUsage.Conversation == c.id && c.device.OwnUsage.Talk != nil {
		c.used = *c.device.OwnUsage.Talk // of the build before
	}
	if c.readOnly() != "" {
		c.settle()
	} else if f.Head == nil {
		c.keep()
	}
}

// loadChats reads the heads of the conversations and those with something
// unfinished.
func (c *Controller) loadChats() {
	c.store.adoptOld()
	c.talks = nil
	for key, h := range c.store.readHeads() {
		if h.foreign() {
			continue
		}
		c.asleepTalk(key, h)
	}
	sort.Slice(c.talks, func(i, j int) bool { return c.talks[i].last.After(c.talks[j].last) })
	for _, t := range append([]*talk(nil), c.talks...) {
		// Nothing else works yet: the file is read with the mutex.
		if t.asleep && (t.head.Pending || t.deleted || t.title == "") {
			t.read()
		}
	}
	c.now = nil
	if c.device.Active {
		if c.now = c.chat(c.device.OnScreen); c.now == nil {
			for _, t := range c.talks {
				if t.listed() {
					c.now = t
					break
				}
			}
		}
	}
	if c.now == nil {
		c.now = c.fresh()
	}
	c.now.read()
	if !c.now.broken && !c.now.asked() { // the head was wrong
		c.now = c.fresh()
	}
}

func (c *talk) read() {
	if c.asleep {
		var f conversationFile
		ok := c.store.readChat(c.key, &f)
		c.take(f, ok)
	}
}

// trim — the oldest conversations above the limit go, but not the one on the
// screen and not those with something unfinished.
func (c *Controller) trim() {
	listed := 0
	for _, t := range c.talks {
		if t.listed() {
			listed++
		}
	}
	for ; listed > maxChats; listed-- {
		var oldest *talk
		for _, t := range c.talks {
			if t.listed() && t != c.now && !t.busy && (t.asleep || !t.pending()) && (oldest == nil || t.last.Before(oldest.last)) {
				oldest = t
			}
		}
		if oldest == nil {
			return
		}
		debuglog.InfoLog("aichat: more than %d conversations, the oldest one is erased", maxChats)
		oldest.bury()
	}
}

// pending — something here is not finished.
func (c *talk) pending() bool {
	return c.cardWaits() || c.working() || c.held != nil || c.undo != nil || c.laterText != "" ||
		c.step != nil || len(c.asks) > 0 || c.hasToSend() || c.deleted
}

// bury — the conversation leaves the computer. The snapshot of changes that did
// not prove to work yet passes to the one on the screen: they may still cut the
// link.
func (c *talk) bury() {
	c.finishGone()
	c.dead = true
	kept := c.talks[:0:0]
	for _, t := range c.talks {
		if t != c {
			kept = append(kept, t)
		}
	}
	c.Controller.talks = kept
	if c.undo != nil {
		c.undo = nil
		if c.changing == nil {
			c.drop(SnapshotStart)
		}
	}
	if h := c.held; h != nil {
		c.held = nil
		c.heir().inherit(h)
	}
	c.halt()
	c.store.eraseChat(c.key)
}

// heir — who takes the snapshot of a conversation that ends.
func (c *talk) heir() *talk {
	if c.now == nil || c.now == c || c.now.readOnly() != "" {
		return c.fresh()
	}
	return c.now
}

func (c *talk) inherit(h *heldStep) {
	if c.held != nil {
		return
	}
	h.Runs = []string{}
	c.held = h
	c.keep()
	c.armLate()
}

// halt — what is on its way is dropped, nothing is shown of it.
func (c *talk) halt() {
	c.epoch++
	c.turn++
	c.cutNow()
	c.cut, c.cutNow = newCut()
	c.models.cancel()
	for _, t := range []*time.Timer{c.alarm, c.undoTimer, c.lateTimer} {
		stopTimer(t)
	}
	c.moveLine()
}

// forgetRecent — the assistant is not reminded of a deleted conversation.
func (c *Controller) forgetRecent(id string) {
	list := withoutRuns(c.device.Recent, []string{id})
	if len(list) != len(c.device.Recent) {
		c.device.Recent = list
		c.store.writeDevice(c.device)
	}
}

// ─── the line to the settings ───

// takeTurn waits until no other conversation changes the settings. false — cut
// says there is nothing to do any more. passTurn goes after a true.
func (c *talk) takeTurn(cut func() bool) bool {
	c.Controller.line = append(c.line, c)
	waited := false
	for (c.changing != nil || c.line[0] != c) && !cut() && !c.stopped() {
		if !waited {
			waited = true
			c.setPhase(PhaseInLine)
		}
		moved := c.moved
		c.outside(func() {
			select {
			case <-moved:
			case <-c.stop:
			}
		})
	}
	if waited && c.phase == PhaseInLine {
		c.setPhase(PhaseIdle)
	}
	for i, t := range c.line {
		if t == c {
			c.Controller.line = append(c.line[:i:i], c.line[i+1:]...)
			break
		}
	}
	if cut() || c.stopped() {
		c.moveLine()
		return false
	}
	c.Controller.changing = c
	return true
}

func (c *talk) passTurn() {
	c.Controller.changing = nil
	if c.deleted && !c.dead {
		c.bury()
	}
	c.moveLine()
}

// moveLine — those in the line look again.
func (c *Controller) moveLine() {
	close(c.moved)
	c.moved = make(chan struct{})
}

// calm — nothing is going on around the changes of the conversation.
func (c *talk) calm() bool {
	return !c.busy && !c.working() && !c.midBatch && c.changing == nil
}

// holder — whose changes are not proved to work yet, if they may be judged now.
func (c *talk) holder() *talk {
	for _, t := range c.talks {
		if t.held != nil && (t == c || t.calm()) {
			return t
		}
	}
	return nil
}

// takeOver — c is about to change the settings after another conversation: the
// changes of that one are checked first, and the snapshot from before them stays
// while they are not proved to work. text — why c must not go on.
func (c *talk) takeOver() string {
	for _, t := range append([]*talk(nil), c.talks...) {
		if t == c || t.held == nil {
			continue
		}
		if t.unchecked() {
			t.lateCheckNow()
			if t.unchecked() {
				return uncheckedError
			}
		}
		h := t.held
		if h == nil || c.held != nil || c.dead {
			continue
		}
		t.held = nil
		stopTimer(t.lateTimer)
		if len(h.Runs) > 0 {
			h.Others = append(h.Others, otherRuns{t.key, h.Runs})
		}
		h.Runs = []string{}
		c.held = h
		c.keep()
		t.keep()
	}
	return ""
}

// releaseUndo — the snapshot for "Undo all" is of c now: putting back an older
// one would erase what c has changed.
func (c *talk) releaseUndo() {
	for _, t := range c.talks {
		if t == c || t.undo == nil {
			continue
		}
		t.undo = nil
		stopTimer(t.undoTimer)
		for _, e := range t.entries {
			if e.kind == EntrySaved && e.at.IsZero() {
				e.elsewhere = true
			}
		}
		t.savedIsGone()
		t.keep()
	}
}

// undoneElsewhere — a restore in another conversation has undone changes of this
// one too.
func (c *talk) undoneElsewhere(runs []string, note string, extra map[string]any) {
	c.wake()
	if c.dead || c.broken {
		return
	}
	c.markUndone(runs, note)
	c.outdated = true
	if c.readOnly() == "" {
		c.tellUndone(runs, extra)
	}
	c.unseen = !c.deleted
	c.keep()
}

// ─── the conversation on the screen ───

// View returns the state for the window.
func (c *Controller) View() View {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now.view()
}

// MarkSeen — the window is on the screen and in focus.
func (c *Controller) MarkSeen() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.now.unseen {
		c.now.unseen, c.now.wrote = false, ""
		c.now.keep()
		c.changed()
	}
}

// Draft and SetDraft keep a message not sent yet while the window is closed or
// shows another conversation; id — View.Chat.
func (c *Controller) Draft(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.chat(id); t != nil {
		return t.draft
	}
	return ""
}

func (c *Controller) SetDraft(id, text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.chat(id); t != nil {
		t.draft = text
	}
}

func (c *Controller) onScreen() *talk {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	return c.now
}

func (c *Controller) withEntry(id int64) *talk {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.of(id)
}

// chatOr — id "" or unknown: the one on the screen.
func (c *Controller) chatOr(id string) *talk {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if t := c.chat(id); t != nil && !t.asleep {
		return t
	}
	return c.now
}

// Send — a message of the person; false — the chat does not take it now, see
// View.CanWrite.
//
// Nobody is asked about new links: they are hidden unless the permissions let
// them go. The window asks: NewLinks and SendWith.
func (c *Controller) Send(text string) bool { return c.SendWith("", text, LinksByLook) }

// NewLinks — the links of a message the person has to choose about before
// SendWith; none — nothing to ask. Only asks: the same text gives the same links
// until SendWith. Reads the settings, not for the thread of the window. id —
// View.Chat of the conversation it was written in.
func (c *Controller) NewLinks(id, text string) []string { return c.chatOr(id).newLinks(text) }

// SendWith — Send with the answer of the person about NewLinks; LinksByLook —
// there was no question. The answer holds for these links till the end of the
// conversation. May wait for a long answer that is being hidden: not for the
// thread of the window.
func (c *Controller) SendWith(id, text string, choice LinkChoice) bool {
	return c.chatOr(id).sendWith(text, choice)
}

// Stop stops the assistant: the requests are dropped at once, the call that runs
// is finished, the next ones do not begin, a waiting card is closed as by
// Cancel. What is done stays, nothing is undone. The server learns of it with
// the next message, nothing is sent before. false — there is nothing to stop.
func (c *Controller) Stop() bool { return c.onScreen().stopIt() }

// Retry — "Try again" of a notice.
func (c *Controller) Retry() { c.onScreen().retry() }

// UsePromo — "Use the promo code" of a refusal: the regular mode takes the
// question that was not answered.
func (c *Controller) UsePromo() { c.onScreen().usePromo() }

// UndoStep — the button of a notice: undo what was not undone by itself. false
// — nothing to undo or the chat is busy.
func (c *Controller) UndoStep() bool { return c.onScreen().undoStep() }

// UndoAll — back to the settings before the first change of the conversation.
func (c *Controller) UndoAll() bool { return c.onScreen().startUndoAll() }

// CheckLink checks the chat server and, with in, every model of the own service
// as entered, each in a conversation of its own that does not touch the current
// one: every model spends a request of the key. show gets every
// new line. Blocks; a check begun before is dropped.
func (c *Controller) CheckLink(in *OwnInput, show func(LinkCheck)) LinkCheck {
	return c.onScreen().checkLinkOf(in, show)
}

// Approve — Send, Allow, Apply all or Delete on a waiting card.
func (c *Controller) Approve(id int64) bool { return c.withEntry(id).approveCard(id) }

// Disable — the third button of a deletion: the thing is switched off instead,
// the other calls of the card go on. The state is read again first: false — it
// has changed, nothing has run and the button is gone. Blocks for the time of
// the check.
func (c *Controller) Disable(id int64) bool { return c.withEntry(id).disableCard(id) }

// Decline — Decline or Cancel on a waiting card.
func (c *Controller) Decline(id int64) bool { return c.withEntry(id).declineCard(id) }

// Report — a complaint about an answer. Blocks; false — not sent.
func (c *Controller) Report(id int64) bool { return c.withEntry(id).report(id) }

// Rate — the rating of the conversation. Blocks; false — not sent.
func (c *Controller) Rate(id int64, good bool) bool { return c.withEntry(id).rate(id, good) }

// GoViaServer — "Through the L×Box server" on the card of a refusal by country:
// the setting is turned on and the same step goes again. false — the card is
// gone or is about another service.
func (c *Controller) GoViaServer(id int64) bool { return c.withEntry(id).goViaServer(id) }

// NotViaServer — "Not now": an ordinary refusal with "Try again" is left.
func (c *Controller) NotViaServer(id int64) { c.withEntry(id).notViaServer(id) }

// StepAnswer — the whole answer of the launcher to a call of a run entry, with
// labels in place of the keys: show it through Entry.Present. Blocks for the
// time of a read; false — there is none.
func (c *Controller) StepAnswer(id int64, call int) (text string, ok bool) {
	return c.withEntry(id).stepAnswer(id, call)
}

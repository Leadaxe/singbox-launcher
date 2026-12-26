package aichat

import (
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"singbox-launcher/internal/debuglog"
)

// The way back (SPEC 223): a snapshot before the changes of the assistant, a
// check of the link to the chat server after them, a restore when it is lost,
// "Undo all". The order and the terms are those of L×Box.

// heldStep — the snapshot ai_step and what a restore of it undoes. It lives
// until the VPN works on these changes and the link was checked after that.
type heldStep struct {
	Since time.Time `json:"since"`
	// Runs — batches of this conversation; of the previous one they are not
	// known.
	Runs []string `json:"runs"`
	// Print — the settings after the last batch; nil — it is still running.
	Print *SettingsPrint `json:"print,omitempty"`
	// Edited — among what a restore undoes there are changes of the person.
	Edited bool `json:"edited,omitempty"`
	// Unchecked — the link was not checked after the last batch.
	Unchecked bool `json:"unchecked,omitempty"`
	// Ask — do not restore silently, even without changes of the person.
	Ask bool `json:"ask,omitempty"`
	// Picks — the nodes chosen before the last batch.
	Picks string `json:"picks,omitempty"`
	// Others — batches of other conversations a restore undoes too, see takeOver.
	Others []otherRuns `json:"others,omitempty"`
}

type otherRuns struct {
	Chat string   `json:"chat"`
	Runs []string `json:"runs"`
}

// undoPoint — the snapshot ai_start and the batches "Undo all" undoes.
type undoPoint struct {
	Since time.Time `json:"since"`
	Runs  []string  `json:"runs"`
}

// guardedPart — what is known before a part of a batch runs. Parts that follow
// one another without a question share it: the link is checked once.
type guardedPart struct {
	linked bool // the server answered before the changes
	before SettingsPrint
	mark   VPNMark
	calls  []Call
}

const (
	outdatedError  = "not started: the previous changes were undone, read the state again"
	uncheckedError = "not started: the connection to the assistant is not checked after the previous changes"

	reasonNoConnection = "no_connection"
	reasonWasOffline   = "was_offline"
)

// beyondUndo — changes a snapshot of this computer does not bring back.
func beyondUndo(method, path string) bool {
	s := segments(path)
	if len(s) == 0 {
		return false
	}
	switch s[0] {
	case "remote", "daemon", "taildrop":
		return true
	case "snapshots":
		return method == http.MethodDelete
	case "traffic":
		return method == http.MethodDelete || path == "/traffic/clear"
	}
	return path == "/debug/notify" || path == "/settings/storage" || path == "/state/saved"
}

func (c Call) undoReturns() bool { return c.class == ClassRead || !beyondUndo(c.Method, c.path()) }

// undoReturns — "Undo all" brings back everything the batch changes.
func (e *entry) undoReturns() bool {
	for _, c := range e.calls {
		if !c.undoReturns() {
			return false
		}
	}
	return true
}

// covered — the batch changes something a snapshot brings back.
func (e *entry) covered() bool {
	for _, c := range e.calls {
		if c.class != ClassRead && c.undoReturns() {
			return true
		}
	}
	return false
}

// stopsVPN, startsVPN — the commands of the VPN of this computer.
func stopsVPN(c Call) bool { return c.Method == http.MethodPost && c.path() == stopPath }

func startsVPN(c Call) bool {
	return c.Method == http.MethodPost && (c.path() == startPath || c.path() == reconnectPath)
}

// movesVPN — after such a call the link goes another way.
func movesVPN(c Call) bool {
	switch c.path() {
	case startPath, stopPath, reconnectPath, "/daemon/engine", "/traffic/verbose", "/state/log-level":
		return c.class != ClassRead
	}
	return false
}

// actsAtOnce — works on the running VPN now, not through the saved config.
func actsAtOnce(c Call) bool {
	if c.class == ClassRead && c.Method == http.MethodGet {
		return false
	}
	s := segments(c.path())
	if len(s) == 0 {
		return false
	}
	switch s[0] {
	case "action":
		return c.path() != rebuildPath
	case "assistant", "impair", "snapshots", "daemon", "proxies":
		return true
	}
	return movesVPN(c)
}

func anyCall(calls []Call, is func(Call) bool) bool {
	for _, c := range calls {
		if is(c) {
			return true
		}
	}
	return false
}

func hasRun(runs []string, id string) bool {
	for _, r := range runs {
		if r == id {
			return true
		}
	}
	return false
}

func withoutRuns(runs, gone []string) []string {
	out := []string{}
	for _, r := range runs {
		if !hasRun(gone, r) {
			out = append(out, r)
		}
	}
	return out
}

func (c *talk) unchecked() bool { return c.held != nil && c.held.Unchecked }

func (c *talk) setPhase(p GuardPhase) {
	c.phase = p
	c.changed()
}

func (c *Controller) sleep(d time.Duration) {
	c.outside(func() {
		select {
		case <-c.stop:
		case <-time.After(d):
		}
	})
}

func (c *Controller) stopped() bool {
	select {
	case <-c.stop:
		return true
	default:
		return false
	}
}

// drop deletes a snapshot in the background, in the order of the calls; Take
// waits for it.
func (c *Controller) drop(name string) {
	if c.guard == nil {
		return
	}
	prev, done := c.dropped, make(chan struct{})
	c.dropped = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		if err := c.guard.Delete(name); err != nil {
			debuglog.WarnLog("aichat: snapshot %s not deleted: %v", name, err)
		}
	}()
}

func (c *Controller) print() (p SettingsPrint, err error) {
	c.outside(func() { p, err = c.guard.Print() })
	return p, err
}

func (c *Controller) applied() (ok bool) {
	c.outside(func() { ok = c.guard.Applied() })
	return ok
}

// reachable — does the chat server answer. The server of the model does not
// matter.
func (c *talk) reachable() (ok bool) {
	at, relay := c.address(), c.route.relay
	c.outside(func() { ok = c.client.ping(at, relay) })
	return ok
}

// ─── the life of "Undo all" ───

// Entered — the window of the chat is open.
func (c *Controller) Entered() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.leftAt, c.entered = time.Time{}, true
	c.now.offerDisableLater() // the settings may have changed while it was closed
	for _, t := range append([]*talk(nil), c.talks...) {
		if !t.asleep {
			t.armUndo()
			t.resumeReads()
		}
	}
}

// Left — the window was closed: in ten minutes "Undo all" goes.
func (c *Controller) Left() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.leftAt = time.Now()
	for _, t := range c.talks {
		if t.undo != nil {
			t.keep()
			t.armUndo()
		}
	}
}

// loadUndo — the way back as the last run of the launcher left it. The files of
// two conversations may both have it: the launcher was closed while it passed
// from one to the other.
func (c *Controller) loadUndo() {
	var held, undo *talk
	// A build with one conversation, started in between, deletes the snapshots of
	// those it does not know.
	hasStep, hasStart := c.guard != nil && c.guard.Has(SnapshotStep), c.guard != nil && c.guard.Has(SnapshotStart)
	for _, t := range c.talks {
		usable := c.guard != nil && t.readOnly() == ""
		switch {
		case t.undo == nil:
		case !usable || !hasStart || time.Since(t.undo.Since) > SnapshotKeep:
			t.undo = nil
			t.savedIsGone()
		case undo == nil:
			undo = t
		case undo.undo.Since.Before(t.undo.Since):
			undo.undo, undo = nil, t
		default:
			t.undo = nil
		}
		switch {
		case t.held == nil:
		case !usable || !hasStep || time.Since(t.held.Since) > SnapshotKeep:
			t.held = nil
		case held == nil:
			held = t
		case held.held.Since.Before(t.held.Since) || len(held.held.Others) < len(t.held.Others):
			held.held, held = nil, t
		default:
			t.held = nil
		}
	}
	if held == nil {
		c.drop(SnapshotStep)
	} else {
		held.armLate() // the engine tells whether the VPN is on some seconds later
	}
	if undo == nil {
		c.drop(SnapshotStart)
	} else {
		undo.armUndo()
	}
}

func (c *talk) armUndo() {
	stopTimer(c.undoTimer)
	if c.undo == nil {
		return
	}
	at := c.undo.Since.Add(SnapshotKeep)
	if !c.leftAt.IsZero() {
		if left := c.leftAt.Add(c.times.undoFor); left.Before(at) {
			at = left
		}
	}
	c.undoTimer = time.AfterFunc(time.Until(at), func() { c.expireUndo(at) })
}

func (c *talk) expireUndo(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.undo == nil || c.stopped() {
		return
	}
	// Another term was set while the timer was firing.
	if c.leftAt.IsZero() && time.Since(c.undo.Since) < SnapshotKeep {
		return
	}
	// Not in the middle of work: the term comes after it.
	if c.busy || c.working() || c.midBatch || c.changing != nil {
		c.undoTimer = time.AfterFunc(30*time.Second, func() { c.expireUndo(at) })
		return
	}
	c.undo = nil
	c.savedIsGone()
	c.drop(SnapshotStart)
	c.keep()
	c.changed()
}

// savedIsGone — the line "Settings saved" must not promise a button that is
// not there.
func (c *talk) savedIsGone() {
	for _, e := range c.entries {
		if e.kind == EntrySaved && e.at.IsZero() {
			e.at = time.Now()
		}
	}
}

// checked — the link is there after the last batch. applied — the VPN worked on
// its changes already; no — the way back may be needed later.
func (c *talk) checked(applied bool) {
	if c.held != nil {
		c.held.Unchecked = false
	}
	stopTimer(c.lateTimer)
	// The snapshot is one for the whole batch: its next part is waiting.
	if applied && !c.midBatch && c.held != nil {
		c.held = nil
		c.drop(SnapshotStep)
	}
}

// forgetUndo — the conversation is over.
func (c *talk) forgetUndo() {
	if c.undo != nil {
		c.undo = nil
		c.savedIsGone() // the conversation stays on the screen
		c.drop(SnapshotStart)
	}
	stopTimer(c.undoTimer)
	stopTimer(c.lateTimer)
	c.midBatch, c.outdated = false, false
	if c.held != nil {
		c.held = nil
		c.drop(SnapshotStep)
	}
}

// offersUndo — "Undo all" stands on the last card with changes.
func (c *talk) offersUndo() *entry {
	if c.undo == nil || len(c.undo.Runs) == 0 {
		return nil
	}
	last := c.undo.Runs[len(c.undo.Runs)-1]
	for i := len(c.entries) - 1; i >= 0; i-- {
		e := c.entries[i]
		if e.kind == EntryRun && e.runID == last && e.state != CardCancelled {
			if e.state == CardDone {
				return e
			}
			return nil
		}
	}
	return nil
}

func (c *talk) canUndo() bool {
	return c.guard != nil && c.undo != nil && len(c.undo.Runs) > 0 && !c.busy && !c.working() && c.changing == nil
}

// ─── before and after a batch ───

// beforeChanges — the state before a part of a batch with changes: is there a
// link, are the snapshots taken. text — why the part must not run.
func (c *talk) beforeChanges(e *entry, chain *guardedPart) (part *guardedPart, status int, text string) {
	if text := c.takeOver(); text != "" {
		return nil, http.StatusServiceUnavailable, text
	}
	part = &guardedPart{}
	at, relay, held := c.address(), c.route.relay, c.held != nil
	live := false
	var err error
	c.outside(func() {
		part.before, err = c.guard.Print()
		part.mark = c.guard.VPN()
		// Do the changes made before work already: asked before the link, the
		// answer must come through the VPN with them.
		live = held && c.guard.Applied()
		// No link before the changes: a restore would not bring it back.
		if chain == nil && !e.noRollback {
			part.linked = c.client.ping(at, relay)
		}
	})
	if chain != nil {
		part.linked, part.before.Picks, part.mark, part.calls = chain.linked, chain.before.Picks, chain.mark, chain.calls
	}
	if err != nil {
		debuglog.ErrorLog("aichat: the state before the batch: %v", err)
		return nil, http.StatusInternalServerError, "nothing was changed: the state could not be read (" + err.Error() + ")"
	}
	if !c.owns(e) {
		return part, 0, ""
	}
	fresh := c.undo == nil
	if chain == nil || c.held == nil {
		// One snapshot, before the first action of the batch.
		if err := c.takeSnapshots(live && part.linked && e.offset == 0); err != nil {
			debuglog.ErrorLog("aichat: snapshot not taken: %v", err)
			return nil, http.StatusInsufficientStorage, "nothing was changed: the state could not be saved first (" + err.Error() + ")"
		}
	} else {
		c.held.Print = nil
	}
	if !c.owns(e) || c.undo == nil {
		return part, 0, ""
	}
	if fresh {
		c.addBefore(e, &entry{kind: EntrySaved})
	}
	if !hasRun(c.undo.Runs, e.runID) {
		c.undo.Runs = append(c.undo.Runs, e.runID)
	}
	c.armUndo()
	h := c.held
	if !hasRun(h.Runs, e.runID) {
		h.Runs = append(h.Runs, e.runID)
	}
	h.Unchecked, h.Picks = part.linked, part.before.Picks
	// Without the protection — then it is not undone silently later either.
	h.Ask = h.Ask || e.noRollback
	c.keep()
	c.outside(func() { _ = c.store.flush() }) // "not checked" is on the disk before the changes; logged by the store
	c.changed()
	return part, 0, ""
}

// takeSnapshots — ai_step stays the previous one until the changes made before
// worked with a checked link (renew).
func (c *talk) takeSnapshots(renew bool) error {
	epoch, h := c.epoch, c.held
	var now SettingsPrint
	var err error
	if h != nil {
		if now, err = c.print(); err != nil {
			return err
		}
	}
	take := func(name string) error {
		dropped := c.dropped
		c.outside(func() {
			if dropped != nil {
				<-dropped
			}
			err = c.guard.Take(name)
		})
		return err
	}
	if c.undo == nil {
		at := time.Now()
		if err := take(SnapshotStart); err != nil {
			return err
		}
		if epoch != c.epoch {
			c.drop(SnapshotStart)
			return nil
		}
		c.undo = &undoPoint{Since: at, Runs: []string{}}
		c.releaseUndo()
	}
	if h == nil || renew || time.Since(h.Since) > SnapshotKeep {
		at := time.Now()
		if err := take(SnapshotStep); err != nil {
			return err
		}
		if epoch != c.epoch {
			c.drop(SnapshotStep)
			return nil
		}
		c.held = &heldStep{Since: at, Runs: []string{}}
		return nil
	}
	// The person changed something between the steps: it is not erased silently.
	// The VPN turned on or off is not an edit, but a reason to ask.
	h.Edited = h.Edited || h.Print == nil || h.Print.edited(now, false)
	h.Ask = h.Ask || h.Print != nil && h.Print.edited(now, true)
	h.Print = nil
	return nil
}

// editWatch notices changes of the settings made while a batch runs, but not
// by it.
type editWatch struct {
	guard  Guard
	last   string
	edited bool
}

func (w *editWatch) sum() string {
	p, err := w.guard.Print()
	if err != nil {
		return ""
	}
	return p.Settings
}

func (w *editWatch) before() {
	if now := w.sum(); w.last != "" && now != w.last {
		w.edited = true
	}
}

func (w *editWatch) after() { w.last = w.sum() }

// vpnBack — the batch turned the VPN off and stopped on an error before its own
// start call: run that call, once. nil — nothing to bring back or the person
// has touched the VPN. starts — the count right after the stop. Works without
// the mutex: the calls and the results of a finished part do not change.
func vpnBack(e *entry, results []CallResult, runner *batchRunner, guard Guard, starts int, was VPNMark) *entry {
	if !was.On {
		return nil
	}
	reached := func(i int) bool { return i < len(results) && !results[i].Skipped }
	stop, start := -1, -1
	for i, c := range e.calls {
		if stopsVPN(c) && reached(i) {
			stop, start = i, -1
		} else if stop >= 0 && start < 0 && startsVPN(c) {
			start = i
		}
	}
	if start < 0 || reached(start) {
		return nil
	}
	if body, ok := results[stop].Body.(map[string]any); ok && body["already_stopped"] == true {
		return nil
	}
	now := guard.VPN()
	for i := 0; i < 50 && now.Busy; i++ {
		time.Sleep(200 * time.Millisecond)
		now = guard.VPN()
	}
	if now.On || now.Busy || now.Starts != starts {
		return nil
	}
	if guard.MayAskPassword() {
		debuglog.InfoLog("aichat: the batch stopped with the VPN off, the person turns it on: the system may ask for a password")
		return &entry{kind: EntryVPNBack, text: NotePassword}
	}
	debuglog.InfoLog("aichat: the batch stopped with the VPN off: starting it")
	call := e.calls[start]
	if !strings.Contains(call.API, "wait=") {
		sep := "?"
		if strings.Contains(call.API, "?") {
			sep = "&"
		}
		call.API += sep + "wait=30"
	}
	r := runner.execute(call, true)
	back := &entry{kind: EntryVPNBack}
	if !r.OK() {
		back.text = errorText(r.Status, r.Body)
	}
	return back
}

// vpnSettled waits until the VPN is up, down or done with a restart; true —
// something has changed since mark. starting — a start was ordered: the VPN
// being off is not the end yet.
func (c *talk) vpnSettled(mark VPNMark, starting bool) bool {
	from := time.Now()
	for {
		now := c.guard.VPN()
		waits := starting && !now.On && now.Starts == mark.Starts && time.Since(from) < 10*time.Second
		if !now.Busy && !waits || time.Since(from) > c.times.vpnFor || c.stopped() {
			return now.Starts != mark.Starts || now.On != mark.On
		}
		c.sleep(200 * time.Millisecond)
	}
}

// verify — after the changes: the link is there — done; lost — put everything
// back. The answer is the fields for the results.
func (c *talk) verify(run string, h *heldStep, part *guardedPart) map[string]any {
	epoch := c.epoch
	defer func() {
		if epoch == c.epoch {
			c.setPhase(PhaseIdle)
		}
	}()
	c.setPhase(PhaseChecking)
	vpnCalled := anyCall(part.calls, movesVPN)
	if vpnCalled {
		c.sleep(c.times.vpnGrace)
	}
	moved := c.vpnSettled(part.mark, anyCall(part.calls, startsVPN))
	settled, err := c.print()
	if err != nil {
		debuglog.ErrorLog("aichat: the state after the batch: %v", err)
		return nil
	}
	if epoch != c.epoch {
		return nil
	}
	if h.Print == nil {
		h.Ask = true // the batch broke before the print: edits are not ruled out
		h.Print = &settled
	} else {
		h.Print = &SettingsPrint{Settings: h.Print.Settings, Picks: settled.Picks, VPNOn: settled.VPNOn}
	}
	c.keep()
	applied := c.applied()
	link := c.checkLink()
	if link == linkOK && (vpnCalled || moved) {
		// The first answer might have come the old way.
		c.sleep(c.times.vpnGrace)
		c.vpnSettled(part.mark, false)
		applied = c.applied()
		link = c.checkLink()
	}
	if epoch != c.epoch {
		return nil
	}
	switch link {
	case linkOK:
		c.checked(applied)
		return nil
	case linkNoNetwork:
		return nil // the check is put off
	}
	// The VPN works as before without these changes: they are not to blame. The
	// protection stays: they have yet to begin to work.
	if !applied && !vpnCalled && !moved && h.Print.Picks == part.before.Picks && !anyCall(part.calls, actsAtOnce) {
		c.checked(false)
		return nil
	}
	edited := c.editedSince(h)
	if h.Ask || edited {
		c.askUndo(edited)
		text := "the person decides whether to undo"
		if edited {
			text = "the person changed the settings meanwhile and decides whether to undo"
		}
		return map[string]any{"rolled_back": false, "rollback_reason": reasonNoConnection, "rollback_error": text}
	}
	return c.rollBack(run)
}

// editedSince — did the person change after the last batch what a restore
// would erase.
func (c *talk) editedSince(h *heldStep) bool {
	if h.Edited {
		return true
	}
	now, err := c.print()
	return err != nil || h.Print != nil && h.Print.edited(now, false)
}

type linkState int

const (
	linkOK linkState = iota
	linkLost
	linkNoNetwork // the computer has no network at all
)

func (c *talk) checkLink() linkState {
	began, tries := time.Now(), 0
	network := func() (ok bool) {
		c.outside(func() { ok = c.network() })
		return ok
	}
	for {
		if c.reachable() {
			return linkOK
		}
		if c.stopped() {
			return linkNoNetwork
		}
		if !network() {
			c.setPhase(PhaseWaitingNetwork)
			for since := time.Now(); !network(); c.sleep(c.times.networkEvery) {
				if time.Since(since) >= c.times.networkFor || c.stopped() {
					return linkNoNetwork
				}
			}
			c.setPhase(PhaseChecking)
			began, tries = time.Now(), 0
			continue
		}
		// A computer that slept might have slept through the term on one try.
		if tries++; tries >= 3 && time.Since(began) >= c.times.pingFor {
			return linkLost
		}
		c.sleep(c.times.pingEvery)
	}
}

// ─── the restore ───

func isUndoNotice(k NoticeKind) bool {
	switch k {
	case NoticeUndoFailed, NoticeUndoAllFailed, NoticeUndoAsk, NoticeUndoAskPlain:
		return true
	}
	return false
}

func (c *talk) removeNotices(is func(NoticeKind) bool) {
	kept := c.entries[:0:0]
	for _, e := range c.entries {
		if e.kind != EntryNotice || !is(e.notice) {
			kept = append(kept, e)
		}
	}
	c.entries = kept
}

func (c *talk) hasNotice(is func(NoticeKind) bool) bool {
	for _, e := range c.entries {
		if e.kind == EntryNotice && is(e.notice) {
			return true
		}
	}
	return false
}

// addBefore puts a record right before e; at the end when e is not there.
func (c *talk) addBefore(e, x *entry) {
	c.add(x)
	for i, o := range c.entries {
		if o == e {
			copy(c.entries[i+1:], c.entries[i:len(c.entries)-1])
			c.entries[i] = x
			return
		}
	}
}

// askUndo — the person decides. edited — their own changes would go too.
func (c *talk) askUndo(edited bool) {
	c.removeNotices(isUndoNotice)
	kind := NoticeUndoAskPlain
	if edited {
		kind = NoticeUndoAsk
	}
	c.addNotice(kind, nil)
	c.unseen = true
	c.keep()
	c.changed()
}

// sayStillOffline — in place of "no connection to the server": the button is
// the same.
func (c *talk) sayStillOffline() {
	c.removeNotices(func(k NoticeKind) bool { return k == NoticeOffline || k == NoticeStillOffline })
	c.addNotice(NoticeStillOffline, nil)
}

// dropParts — the beginning of these batches is undone: their part that waits
// for the person is of no use.
func (c *talk) dropParts(runs []string) {
	for _, e := range append([]*entry(nil), c.entries...) {
		if e.kind == EntryRun && e.offset > 0 && e.state == CardWaiting && hasRun(runs, e.runID) {
			e.state = CardCancelled
			c.midBatch = false
			c.finish(e, c.events(e, notStarted(e.calls, http.StatusConflict, outdatedError)), nil)
		}
	}
}

func notStarted(calls []Call, status int, text string) []CallResult {
	out := make([]CallResult, len(calls))
	for i := range out {
		out[i] = skippedResult
	}
	out[0] = errorResult(status, text)
	return out
}

// restoreSnapshot runs a restore outside of the mutex; a panic is a failure.
// note and reason, the text of err, go to the server and to the disk: both are
// with labels, an error of the rebuild holds the address of a subscription.
func (c *talk) restoreSnapshot(name string) (note, reason string, err error) {
	labels, secrets := c.labels, c.secrets
	c.outside(func() {
		defer func() {
			secrets.collect() // the settings that came back may have keys of their own
			note = labels.maskText(note)
			if err != nil {
				reason = labels.maskText(err.Error())
			}
		}()
		defer func() {
			if p := recover(); p != nil {
				debuglog.ErrorLog("aichat: restore panicked: %v\n%s", p, debug.Stack())
				err = fmt.Errorf("internal error: %v", p)
			}
		}()
		note, err = c.guard.Restore(name)
	})
	return note, reason, err
}

// rollBack puts back the state of ai_step: all the batches after it are undone.
// The answer — the fields for the results of the batch current; the assistant
// is told about the others here.
func (c *talk) rollBack(current string) map[string]any {
	epoch, h := c.epoch, c.held
	c.setPhase(PhaseRestoring)
	c.removeNotices(isUndoNotice)
	note, reason, err := c.restoreSnapshot(SnapshotStep)
	if epoch != c.epoch {
		return nil
	}
	defer c.keep()
	c.unseen = true
	if err != nil {
		debuglog.ErrorLog("aichat: rollback failed: %v", err)
		c.addNotice(NoticeUndoFailed, nil)
		extra := map[string]any{"rolled_back": false, "rollback_reason": reasonNoConnection, "rollback_error": reason}
		if current == "" && len(h.Runs) > 0 {
			c.tellUndone(h.Runs[len(h.Runs)-1:], extra)
		}
		return extra
	}
	debuglog.InfoLog("aichat: the link was lost, the changes of %v are undone", h.Runs)
	c.markUndone(h.Runs, note)
	if c.undo != nil {
		c.undo.Runs = withoutRuns(c.undo.Runs, h.Runs)
		// "Undo all" of a later state still holds the changes undone now.
		if c.undo.Since.After(h.Since) {
			c.undo = nil
			c.savedIsGone()
			c.drop(SnapshotStart)
		}
	}
	c.outdated = true
	c.midBatch = false
	c.checked(true)
	extra := map[string]any{"rolled_back": true, "rollback_reason": reasonNoConnection}
	if note != "" {
		extra["rollback_error"] = note
	}
	c.tellUndone(withoutRuns(h.Runs, []string{current}), extra)
	for _, o := range h.Others {
		if t := c.chat(o.Chat); t != nil && t != c {
			t.undoneElsewhere(o.Runs, note, extra)
		}
	}
	c.keep() // waiting for the link may be long, the launcher may be closed
	c.setPhase(PhaseChecking)
	if c.checkLink() == linkLost && epoch == c.epoch {
		c.sayStillOffline()
	}
	return extra
}

// markUndone — on the cards of the batches, with a line after the last of them.
func (c *talk) markUndone(runs []string, note string) {
	var last *entry
	for i, e := range c.entries {
		if e.kind == EntryRun && hasRun(runs, e.runID) {
			e.undone = true
			last = nil
			if i+1 < len(c.entries) {
				last = c.entries[i+1]
			}
		}
	}
	c.dropParts(runs)
	c.addBefore(last, &entry{kind: EntryUndone, text: note, labels: c.labels})
}

// tellUndone — results not sent yet get the mark, the others go in an event.
func (c *talk) tellUndone(runs []string, extra map[string]any) {
	mine := func(e event) bool {
		id, _ := e["run"].(string)
		return e.kind() == evResults && hasRun(runs, id)
	}
	marked := func(events []event) (out []event, any bool) {
		for _, e := range events {
			if mine(e) {
				m := event{}
				for k, v := range e {
					m[k] = v
				}
				for k, v := range extra {
					m[k] = v
				}
				e, any = m, true
			}
			out = append(out, e)
		}
		return out, any
	}
	// A step without an answer goes again, with the mark. It may have arrived
	// and only the answer was lost: then the event is needed too.
	if c.step != nil && !c.busy { // a step on its way is not changed
		if events, any := marked(c.step.events); any {
			s := &step{events: events, withHelp: c.step.withHelp, stopped: c.step.stopped}
			c.step = s
			all := events
			if s.withHelp {
				all = append([]event{c.help()}, events...)
			}
			s.body = c.encode(all)
		}
	}
	var told []string
	for _, e := range c.next {
		if mine(e) {
			told = append(told, e["run"].(string))
		}
	}
	c.next, _ = marked(c.next)
	rest := withoutRuns(runs, told)
	if len(rest) == 0 || extra["rolled_back"] != true {
		return
	}
	ev := event{"type": evUndoneAll, "runs": rest, "reason": reasonNoConnection}
	if note := extra["rollback_error"]; note != nil {
		ev["error"] = note
	}
	c.next = append(c.next, ev)
}

func (c *talk) undoStep() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guard == nil || c.held == nil || c.busy || c.working() || c.changing != nil {
		return false
	}
	c.setPhase(PhaseRestoring)
	c.Controller.changing = c
	c.inBackground(func() {
		defer c.passTurn()
		// The notice said nothing of edits, and the person made some since.
		if c.hasNotice(func(k NoticeKind) bool { return k == NoticeUndoAskPlain }) && c.held != nil && c.editedSince(c.held) {
			c.askUndo(true)
			return
		}
		if c.held != nil {
			c.rollBack("")
		}
	})
	return true
}

func (c *talk) startUndoAll() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.canUndo() {
		return false
	}
	c.setPhase(PhaseRestoring)
	c.Controller.changing = c
	c.inBackground(func() {
		defer c.passTurn()
		c.undoAll()
	})
	return true
}

// inBackground runs f with the mutex while the phase is set, then sends what
// waited for its end.
func (c *talk) inBackground(f func()) {
	epoch := c.epoch
	go func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		func() {
			defer func() {
				if p := recover(); p != nil {
					debuglog.ErrorLog("aichat: undo failed: %v\n%s", p, debug.Stack())
				}
			}()
			f()
		}()
		c.setPhase(PhaseIdle)
		if epoch == c.epoch {
			c.resume()
		}
	}()
}

// resume — a check or a restore is over: send what waited for it.
func (c *talk) resume() {
	again := c.again
	c.again = false
	if again && (c.step != nil || c.hasToSend() || len(c.asks) > 0) && !c.cardWaits() && !c.locked() {
		c.startPump()
	} else if c.unchecked() {
		c.armLate()
	}
}

func (c *talk) undoAll() {
	epoch, u := c.epoch, c.undo
	c.removeNotices(isUndoNotice)
	note, _, err := c.restoreSnapshot(SnapshotStart)
	if epoch != c.epoch {
		return
	}
	defer c.keep()
	if err != nil {
		debuglog.ErrorLog("aichat: undo all failed: %v", err)
		c.addNotice(NoticeUndoAllFailed, nil)
		return
	}
	debuglog.InfoLog("aichat: undo all, batches %v", u.Runs)
	if c.hasNotice(func(k NoticeKind) bool { return k == NoticeStillOffline }) {
		c.removeNotices(func(k NoticeKind) bool { return k == NoticeStillOffline })
		c.again = true // the results still wait to be sent
	}
	for _, e := range c.entries {
		if e.kind == EntryRun && hasRun(u.Runs, e.runID) {
			e.undone = true
		}
	}
	c.dropParts(u.Runs)
	c.add(&entry{kind: EntryUndone, all: true, text: note, labels: c.labels})
	ev := event{"type": evUndoneAll, "runs": u.Runs}
	if note != "" {
		ev["error"] = note
	}
	c.next = append(c.next, ev)
	c.outdated = true
	c.undo = nil
	c.savedIsGone()
	stopTimer(c.undoTimer)
	stopTimer(c.lateTimer)
	c.drop(SnapshotStart)
	// ai_step is older: the settings that came back still hold changes that have
	// not begun to work.
	h := c.held
	older := h != nil && h.Since.Before(u.Since)
	if older {
		h.Runs, h.Unchecked = withoutRuns(h.Runs, u.Runs), false
		if p, err := c.print(); err == nil {
			h.Print = &p
		}
	} else {
		c.held = nil
		c.drop(SnapshotStep)
	}
	c.keep()
	c.setPhase(PhaseChecking)
	if c.checkLink() != linkLost || epoch != c.epoch {
		return
	}
	if older && c.held == h {
		h.Unchecked, h.Ask = true, true
		c.askUndo(c.editedSince(h))
	} else {
		c.sayStillOffline()
	}
}

// ─── later ───

// linkIsBack — the server answered: nothing to undo.
func (c *talk) linkIsBack(applied bool) {
	c.removeNotices(func(k NoticeKind) bool {
		return k == NoticeStillOffline || k != NoticeUndoAllFailed && isUndoNotice(k)
	})
	if c.held != nil {
		c.checked(applied)
	}
}

// suspect — no answer, and the changes began to work after the check: the
// person restarted the VPN. They may be not to blame, so the person decides.
func (c *talk) suspect() {
	h := c.held
	if h == nil || h.Unchecked || !c.applied() || c.held != h {
		return
	}
	h.Unchecked, h.Ask = true, true
	c.keep()
}

func (c *talk) armLate() {
	stopTimer(c.lateTimer)
	if c.guard == nil || !c.unchecked() || c.hasNotice(isUndoNotice) || c.stopped() {
		return
	}
	c.lateTimer = time.AfterFunc(c.times.lateEvery, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.lateCheck()
		c.resume()
	})
}

// lateCheck — a check put off: the network came back after its term or the
// launcher was started anew. The person might have changed the settings since.
func (c *talk) lateCheck() {
	if !c.unchecked() || c.dead {
		return
	}
	switch c.changing {
	case nil:
		c.Controller.changing = c
		defer c.passTurn()
	case c:
	default:
		c.armLate() // the settings are being changed
		return
	}
	c.lateCheckNow()
}

// lateCheckNow — nobody else changes the settings meanwhile.
func (c *talk) lateCheckNow() {
	h, epoch := c.held, c.epoch
	if c.guard == nil || h == nil || !h.Unchecked || c.busy || c.working() || c.hasNotice(isUndoNotice) || c.stopped() {
		return
	}
	online := false
	c.outside(func() { online = c.network() })
	if !online || c.busy || c.working() || epoch != c.epoch || c.held != h {
		return
	}
	c.setPhase(PhaseChecking)
	defer func() { c.setPhase(PhaseIdle) }()
	if h.Print == nil { // the launcher was closed in the middle of the batch
		p, err := c.print()
		if err != nil {
			debuglog.ErrorLog("aichat: late check: %v", err)
			return
		}
		h.Print = &p
	}
	applied := c.applied()
	link := c.checkLink()
	if epoch != c.epoch || c.held != h {
		return
	}
	switch link {
	case linkOK:
		c.checked(applied)
		c.removeNotices(isUndoNotice)
		c.keep()
	case linkLost:
		now, err := c.print()
		switch {
		case err != nil:
			debuglog.ErrorLog("aichat: late check: %v", err)
		case !applied && c.notToBlame(h):
			c.checked(false)
			c.keep()
		case h.Ask || h.Edited || h.Print.edited(now, true):
			c.askUndo(c.editedSince(h))
		default:
			c.rollBack("")
		}
	}
}

// notToBlame — the VPN works as before without the last changes: the same
// verify decides right after a batch.
func (c *talk) notToBlame(h *heldStep) bool {
	seen := map[string]bool{}
	for _, e := range c.entries {
		if e.kind == EntryRun && hasRun(h.Runs, e.runID) {
			seen[e.runID] = true
			if anyCall(e.calls, actsAtOnce) {
				return false
			}
		}
	}
	return len(seen) > 0 && len(seen) == len(h.Runs) && h.Print != nil && h.Print.Picks == h.Picks && c.guard.VPN().On
}

// stepChecked — new changes only when the previous ones are checked: their
// snapshot would be replaced by a state without a link. false — the card is
// not run.
func (c *talk) stepChecked(e *entry) bool {
	c.lateCheck()
	switch {
	case !c.owns(e) || e.state != CardWaiting || c.busy || c.working():
		return false
	case c.outdated:
		e.state = CardCancelled
		c.midBatch = false
		c.finish(e, c.events(e, notStarted(e.calls, http.StatusConflict, outdatedError)), nil)
		c.startPump()
		return false
	case !c.unchecked():
		return true
	}
	if !c.hasNotice(func(k NoticeKind) bool { return isUndoNotice(k) || k == NoticeOffline || k == NoticeStillOffline }) {
		c.addNotice(NoticeOffline, nil)
	}
	c.armLate()
	return false
}

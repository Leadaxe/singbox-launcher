package aichat

import (
	"singbox-launcher/internal/debuglog"
)

// resumeReads — the person came back: opened the window for the first time after
// the launcher was started anew. The reads its end has cut short go on by
// themselves if they need no question now too, and a line says so. A change is
// never repeated. The launcher starts with the system and sits in the tray:
// nothing of this happens before the window is opened.
func (c *talk) resumeReads() {
	if c.resumeCompress { // the server has the same step: it is not made twice
		c.resumeCompress = false
		if c.toCompress() && !c.dead && c.readOnly() == "" && !c.busy {
			c.startPump()
		}
		return
	}
	if c.dead || c.readOnly() != "" || c.busy || c.working() || c.unchecked() ||
		c.locked() || c.refused || hasEvent(c.next, evMessage, evStopped) {
		return
	}
	for i, e := range c.entries {
		if !e.interrupted || e.state != CardWaiting {
			continue
		}
		if c.mayResume(e) {
			c.resumeRead(i, e)
		}
		return
	}
}

// mayResume — everything the entry does and what the answer asks for after it
// only reads, and the person still allows it without a question.
func (c *talk) mayResume(e *entry) bool {
	granted := c.granted()
	if e.kind == EntryData {
		return granted.containsAll(e.what) && !c.asksChange()
	}
	if e.changes() || e.offset > 0 || len(e.rest) > 0 || !c.isFree(e) || c.asksChange() {
		return false
	}
	for _, call := range e.calls {
		if !granted.containsAll(kindsOf(call.path())) {
			return false
		}
	}
	return true
}

// asksChange — among the asks not done yet there is a change: after a long time it
// must not run just because the window was opened.
func (c *talk) asksChange() bool {
	for _, a := range c.asks {
		list, _ := a["calls"].([]any)
		for _, x := range list {
			if c.runner.newCall(x).class != ClassRead {
				return true
			}
		}
	}
	return false
}

func (c *talk) resumeRead(at int, e *entry) {
	debuglog.InfoLog("aichat: the reads cut short by the end of the launcher go on")
	if at == 0 || c.entries[at-1].kind != EntryResumed { // cut short once more
		c.add(&entry{kind: EntryResumed})
		last := len(c.entries) - 1
		line := c.entries[last]
		copy(c.entries[at+1:], c.entries[at:last])
		c.entries[at] = line
	}
	e.state, e.results = CardRunning, make([]*CallResult, len(e.calls))
	c.halted = false
	turn := c.turn
	c.keep()
	c.changed()
	go func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if !c.owns(e) {
			return
		}
		defer c.recovered(e)
		// Not as Approve does: nobody has agreed to anything, so no consent.
		if e.kind == EntryData {
			c.sendData(e)
		} else {
			c.execute(e, false)
		}
		if c.owns(e) && (turn == c.turn || c.typed()) {
			c.pump(false)
		}
	}()
}

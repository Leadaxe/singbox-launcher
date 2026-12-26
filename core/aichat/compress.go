package aichat

import "time"

// "Compress the conversation": the server makes a summary, and the assistant
// reads it in place of what was said before. Nothing changes here: the whole
// conversation stays on the screen and on the disk, with its labels and the way
// back. It goes as a step of the conversation, so an own model, a repeat after a
// cut and Stop work as for a message.

// CompressBlock — why a conversation cannot be compressed now.
type CompressBlock string

const (
	CompressReadOnly CompressBlock = "read_only"
	CompressBusy     CompressBlock = "busy"   // the assistant is at work
	CompressCard     CompressBlock = "card"   // a card waits for the person
	CompressUnsent   CompressBlock = "unsent" // the server has not taken a message yet
	CompressShort    CompressBlock = "short"
)

// leastQuestions — a shorter conversation has nothing to be compressed.
const leastQuestions = 2

func (c *talk) questions() int {
	if c.asleep {
		return c.head.Questions
	}
	n := 0
	for _, e := range c.entries {
		if e.kind == EntryUser {
			n++
		}
	}
	return n
}

// toCompress — it was asked for and is not done.
func (c *talk) toCompress() bool {
	return c.step != nil && !c.step.stopped && c.step.only(evCompress) || hasEvent(c.next, evCompress)
}

func (c *talk) compressing() bool { return c.busy && c.toCompress() }

func (c *talk) compressBlock() CompressBlock {
	switch {
	case c.readOnly() != "":
		return CompressReadOnly
	case c.cardWaits():
		return CompressCard
	case c.busy || c.working() || c.locked():
		return CompressBusy
	case !c.toCompress() && (c.step != nil || c.hasToSend() || len(c.asks) > 0):
		return CompressUnsent
	case c.asleep && c.head.Questions == 0:
		return "" // of an older build: known when the file is read
	case c.questions() < leastQuestions:
		return CompressShort
	}
	return ""
}

// CompressChat begins to compress a conversation; how it goes on is seen by
// Chat.Compressing, Stop drops it. Reads a file: not for the thread of the
// window. Not empty — why it has not begun.
func (c *Controller) CompressChat(id string) CompressBlock {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	t := c.chat(id)
	if t == nil {
		return CompressReadOnly
	}
	t.wake()
	if t.dead || t.deleted {
		return CompressReadOnly // meanwhile
	}
	if why := t.compressBlock(); why != "" {
		return why
	}
	if !t.toCompress() {
		t.next = append(t.next, event{"type": evCompress})
	}
	t.startPump()
	c.changed()
	return ""
}

// dropCompress — the person has written: a summary the server has not begun is
// not needed before the message.
func (c *talk) dropCompress() {
	c.next = withoutKind(c.next, evCompress)
	c.removeNotices(isCompressNotice)
}

func isCompressNotice(k NoticeKind) bool {
	switch k {
	case NoticeCompressOffline, NoticeCompressFailed, NoticeCompressShort, NoticeCompressDone, NoticeCompressBusy:
		return true
	}
	return false
}

// onCompressed — the server has answered; stopped — the person did not wait for
// it: only what has changed is told.
func (c *talk) onCompressed(r *reply, stopped bool) {
	c.removeNotices(isCompressNotice)
	what, _ := r.raw["compressed"].(map[string]any)
	switch {
	case what["done"] == true:
		c.compressedAt, c.compressedOwn = c.clock(), true
		c.stateRev++ // an answer to an earlier poll does not know of it
		c.add(&entry{kind: EntryCompressed, at: c.compressedAt})
	case stopped:
	case r.errorCode == errRefused:
		c.addNotice(NoticeMessage, r)
	case what == nil:
		c.addNotice(NoticeCompressFailed, nil)
	case what["why"] == "already":
		c.addNotice(NoticeCompressDone, nil)
	case what["why"] == "busy":
		c.addNotice(NoticeCompressBusy, nil)
	default:
		c.addNotice(NoticeCompressShort, nil)
	}
}

// ownCompressSkew — how far the clocks of the server and of this computer may
// be apart: the poll tells of the summary the person has asked for too.
const ownCompressSkew = 10 * time.Minute

// takeCompressed — the server says when the conversation was compressed last: by
// the L×Box team it is told once.
func (c *talk) takeCompressed(at time.Time) {
	known := func() bool {
		last := c.compressedAt
		if c.compressedOwn {
			last = last.Add(ownCompressSkew)
		}
		return at.IsZero() || !last.Before(at)
	}
	if known() {
		return
	}
	rev := c.stateRev
	c.wake()
	if c.dead || c.broken || rev != c.stateRev || c.compressing() || known() {
		return
	}
	c.compressedAt, c.compressedOwn = at, false
	c.add(&entry{kind: EntryCompressed, at: at})
	c.keep()
	c.changed()
}

// refusesCompress — a refusal of the summary alone: the conversation goes on.
// The other ones are about the whole chat, the key or the limits.
func refusesCompress(r *reply) bool {
	return r.errorCode != "" && r.errorCode != errRefused && !hasCode(r, errNeedHelp, errModelLost, errCodeRevoked, errCodeRequired,
		errRateLimited, errBudgetExhausted, errCodeLimit, errRegion, errChatOff, errUnknownConversation,
		errOwnModelKey, errOwnModelLimit, errOwnModelMissing, errOwnModelFailed)
}

// compressRefused — "Try again" only where a repeat may give something else.
func (c *talk) compressRefused(r *reply) {
	c.step = nil
	if r.errorCode == errUpstream {
		c.next = append([]event{{"type": evCompress}}, c.next...)
	}
	c.addNotice(NoticeCompressFailed, nil)
}

func withoutKind(events []event, kind string) []event {
	kept := events[:0:0]
	for _, e := range events {
		if e.kind() != kind {
			kept = append(kept, e)
		}
	}
	return kept
}

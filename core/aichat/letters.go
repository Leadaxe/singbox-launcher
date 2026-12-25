package aichat

import (
	"strings"
)

// A letter — a message of the L×Box team into a conversation this computer has no
// more: deleted by the person or pushed out by newer ones.

// letterAbout — what is known of that conversation.
type letterAbout struct {
	Conversation string `json:"conversation"`
	Started      int64  `json:"started,omitempty"` // ms, 0 — not known
	About        string `json:"about,omitempty"`   // the beginning of its first question
}

// letterPlace — where a letter goes: a conversation of its own, the same for the
// next ones about the same lost one until the person answers: the assistant
// learns of a letter with the first step only. Another place is a matter of this
// function alone.
func (c *Controller) letterPlace(d pollDialog) *talk {
	for _, t := range c.talks {
		if t.letterOf == d.conversation && t.onlyLetter() && !t.deleted && !t.broken {
			return t
		}
	}
	t := c.newTalk()
	t.letterOf, t.title = d.conversation, letterTitle(d.messages[0].text)
	return t
}

var plainText = strings.NewReplacer("**", "", "`", "")

func letterTitle(text string) string { return titleOf(plainText.Replace(text)) }

// takeLetter — only what was never shown: a conversation the person has deleted
// does not come back with what they have read.
func (c *Controller) takeLetter(d pollDialog) bool {
	fresh := d.messages[:0:0]
	for _, m := range d.messages {
		if c.isNew(m.id) {
			fresh = append(fresh, m)
		}
	}
	if len(fresh) == 0 || d.conversation == "" {
		return false
	}
	d.messages = fresh
	t := c.letterPlace(d)
	ok := t.takeMessages(fresh, &letterAbout{Conversation: d.conversation, Started: msOf(d.started), About: d.about})
	if ok { // by the day it came: an old letter must not be pushed out at once
		t.last = c.clock()
		t.keep()
		c.trim()
	}
	return ok
}

func (c *Controller) isNew(id string) bool {
	for _, known := range c.device.Shown {
		if known == id {
			return false
		}
	}
	return true
}

func (c *talk) hasMessage(id string) bool {
	for _, e := range c.entries {
		if e.kind == EntryMessage && e.messageID == id {
			return true
		}
	}
	return false
}

// moveShown — a build before kept the numbers in the files of the conversations.
func (c *Controller) moveShown() {
	if c.device.Shown != nil {
		return
	}
	c.device.Shown = []string{}
	for _, t := range c.talks {
		if t.head.broken || t.head.Conversation == "" {
			continue
		}
		var f struct {
			Shown []string `json:"shown"`
		}
		if c.store.read(chatFile(t.key), &f) {
			for _, id := range f.Shown {
				if c.isNew(id) {
					c.remember(id)
				}
			}
		}
	}
	c.shownChanged = false
	c.store.writeDevice(c.device)
}

// remember — the numbers of the messages shown, for all the conversations: they
// outlive those deleted.
func (c *Controller) remember(id string) {
	list := append(c.device.Shown[:len(c.device.Shown):len(c.device.Shown)], id)
	if len(list) > maxShown {
		list = list[len(list)-maxShown:]
	}
	c.device.Shown, c.shownChanged = list, true
}

func (c *Controller) writeShown() {
	if c.shownChanged {
		c.shownChanged = false
		c.store.writeDevice(c.device)
	}
}

// onlyLetter — the person has written nothing here, the server does not know of
// this conversation.
func (c *talk) onlyLetter() bool { return c.letterOf != "" && c.questions() == 0 }

// replyTo — the letter the person answers with the first step: by its number the
// server tells the assistant what was written and about what.
func (c *talk) replyTo() string {
	if c.letterOf == "" || c.seq != 1 {
		return ""
	}
	for i := len(c.entries) - 1; i >= 0; i-- {
		if e := c.entries[i]; e.kind == EntryMessage {
			return e.messageID
		}
	}
	return ""
}

// ─── the conversations that have left this computer ───

// maxGone — the finishes of the deleted conversations kept for the server.
const maxGone = 100

// lastStep — the number of the last step the server may know.
func (c *talk) lastStep() int {
	if c.asleep {
		if c.head.Seq > 0 {
			return c.head.Seq
		}
		var f struct { // of a build before
			Seq int `json:"seq"`
		}
		if !c.store.read(chatFile(c.key), &f) {
			return 0
		}
		return f.Seq - 1
	}
	if c.step != nil {
		return c.seq
	}
	return c.seq - 1
}

// finishGone — a conversation is erased here: for the server it would stay open,
// so it is finished there. Without a connection the server is told later.
func (c *talk) finishGone() {
	if c.broken || !c.asked() || c.onlyLetter() || c.state == ChatFinished && c.closing == 0 || c.readOnly() != "" {
		return
	}
	seq := c.lastStep()
	if seq < 1 {
		return
	}
	list := append(c.device.Gone[:len(c.device.Gone):len(c.device.Gone)], finishRecord{Conversation: c.id, Seq: seq})
	if len(list) > maxGone {
		list = list[len(list)-maxGone:]
	}
	c.device.Gone = list
	c.store.writeDevice(c.device)
	go c.askNews(true)
}

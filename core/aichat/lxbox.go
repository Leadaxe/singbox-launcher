package aichat

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"singbox-launcher/internal/debuglog"
)

// The chat "L×Box": the news and the messages between the person and people of
// L×Box. No AI answers here, and it does not depend on the AI chat. Common with
// it are the key of this computer, the poll and the numbers of the messages
// shown.
//
// Before the consent nothing goes to the server: the news are read from GitHub.

// authorKey — the name of the file among the conversations; its kind is not of
// them, see chatHead.foreign.
const (
	authorKey  = "author"
	kindAuthor = "author"

	letterCheckEvery = 10 * time.Minute
)

// LettersClosed — why the person cannot write; what people of L×Box write comes
// all the same.
type LettersClosed string

const (
	LettersOff   LettersClosed = "off"   // nobody can now
	LettersMuted LettersClosed = "muted" // this computer cannot
)

// LineKind — what a line of the chat is.
type LineKind string

const (
	LineNews LineKind = "news"
	LineMine LineKind = "user"    // of the person
	LineTeam LineKind = "message" // of L×Box
)

// LxBoxLine — a line of the chat, a copy.
type LxBoxLine struct {
	ID   string    `json:"id"`
	Kind LineKind  `json:"kind"`
	At   time.Time `json:"at"`
	// New — it was not on the screen yet.
	New     bool            `json:"new,omitempty"`
	Title   string          `json:"title,omitempty"` // news
	Text    string          `json:"text"`
	Buttons []MessageButton `json:"buttons,omitempty"`

	// Of the person. Error — why the server did not take it, in its words; Note —
	// its words about a message it has rewritten: Text is what was sent then.
	Sent     bool   `json:"sent,omitempty"`
	Sending  bool   `json:"sending,omitempty"`
	CanRetry bool   `json:"can_retry,omitempty"`
	Error    string `json:"error,omitempty"`
	Note     string `json:"note,omitempty"`

	// Letter — of L×Box, about a conversation with the assistant this computer has
	// no more; Started and About — see Entry.
	Letter  bool       `json:"letter,omitempty"`
	Started *time.Time `json:"started,omitempty"`
	About   string     `json:"about,omitempty"`

	came int64 // to this computer: the order of the lines
}

// LxBoxView — the chat for the window.
type LxBoxView struct {
	Loaded bool `json:"loaded"`
	// Agreed — the person has agreed that messages go to the server: the field is
	// open unless Closed.
	Agreed bool          `json:"agreed"`
	Closed LettersClosed `json:"closed,omitempty"`
	// Sending — a message is on its way: StopLetters will not work.
	Sending bool `json:"sending,omitempty"`
	Unseen  bool `json:"unseen"`
	// Last — the last line in short, for the list; empty — there is none.
	Last  string      `json:"last,omitempty"`
	Lines []LxBoxLine `json:"lines"`
}

// letterLine — a line of the messages as it is on the disk.
type letterLine struct {
	Kind LineKind `json:"t"`
	ID   string   `json:"id"`
	Text string   `json:"text"`
	At   int64    `json:"at"`            // ms, by the clock of the one who wrote
	Got  int64    `json:"got,omitempty"` // when it came here; 0 — At
	Sent bool     `json:"sent,omitempty"`
	Note string   `json:"note,omitempty"`

	From    MessageFrom    `json:"from,omitempty"`
	Button  *MessageButton `json:"button,omitempty"`
	Letter  *letterAbout   `json:"letter,omitempty"`
	New     bool           `json:"new,omitempty"`
	refused bool           // it will never be taken: the next ones do not wait for it
	err     string

	// Of a later build: raw — a line of a kind not known here, extra — fields.
	raw   json.RawMessage
	extra map[string]json.RawMessage
}

func (l *letterLine) UnmarshalJSON(data []byte) error {
	type plain letterLine
	var known plain
	if err := json.Unmarshal(data, &known); err != nil || known.ID == "" || known.Kind != LineMine && known.Kind != LineTeam {
		*l = letterLine{At: known.At, Got: known.Got, raw: append(json.RawMessage(nil), data...)}
		return nil
	}
	*l = letterLine(known)
	l.extra = unknownFields(data, *l)
	return nil
}

func (l letterLine) MarshalJSON() ([]byte, error) {
	if l.raw != nil {
		return l.raw, nil
	}
	type plain letterLine
	return withFields(marshalText(plain(l)), l.extra), nil
}

func (l *letterLine) came() int64 {
	if l.Got != 0 {
		return l.Got
	}
	return l.At
}

type authorHead struct {
	Kind   string    `json:"kind"`
	Last   int64     `json:"last"`
	Unseen bool      `json:"unseen,omitempty"`
	State  ChatState `json:"state,omitempty"`
}

// authorFile — ai_chat/chats/author.json.
type authorFile struct {
	Head   authorHead `json:"head"` // goes first, see readHead
	Agreed bool       `json:"agreed"`
	// Wrote — the server knows this computer by its messages: the key is kept and
	// asked with whatever happens to the AI chat.
	Wrote bool `json:"wrote,omitempty"`
	// Open — an answer is awaited or the talk is fresh, by the server.
	Open    bool          `json:"open,omitempty"`
	Closed  LettersClosed `json:"closed,omitempty"`
	Checked int64         `json:"checked,omitempty"` // when the server said so, ms
	Entries []*letterLine `json:"entries"`

	extra map[string]json.RawMessage
}

type letters struct {
	authorFile
	draft   string
	sending *letterLine
	// turn grows with every message and refusal: an answer to what was asked
	// before does not change the state.
	turn int
}

func (c *Controller) loadLetters() {
	l := &letters{}
	name := chatFile(authorKey)
	if c.store.read(name, &l.authorFile) {
		l.extra = c.store.unknownIn(name, l.authorFile)
	}
	kept := l.Entries[:0]
	for _, e := range l.Entries {
		if e != nil {
			kept = append(kept, e)
		}
	}
	l.Entries = kept
	c.letters = l
}

// keepLetters — the bytes are made at once: the lines change in place.
func (c *Controller) keepLetters() {
	l := c.letters
	l.Head = authorHead{Kind: kindAuthor, State: ChatFinished}
	if l.Open {
		l.Head.State = ChatOpen
	}
	for _, e := range l.Entries {
		l.Head.Unseen = l.Head.Unseen || e.New
		if at := e.came(); at > l.Head.Last {
			l.Head.Last = at
		}
	}
	if l.Entries == nil {
		l.Entries = []*letterLine{}
	}
	data := withFields(marshalText(l.authorFile), l.extra)
	c.store.put(chatFile(authorKey), func() []byte { return data })
}

func (l *letters) has(id string) bool {
	for _, e := range l.Entries {
		if e.raw == nil && e.ID == id {
			return true
		}
	}
	return false
}

func (l *letters) unseen() bool {
	for _, e := range l.Entries {
		if e.New {
			return true
		}
	}
	return false
}

// next — the first message the server has not taken.
func (l *letters) next() *letterLine {
	for _, e := range l.Entries {
		if e.raw == nil && e.Kind == LineMine && !e.Sent && !e.refused {
			return e
		}
	}
	return nil
}

func (c *Controller) lxBoxUnseen() bool {
	return c.loaded && (c.letters.unseen() || c.newsUnseen())
}

// ─── what the window sees ───

// LxBox — the chat for the window.
func (c *Controller) LxBox() LxBoxView {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := LxBoxView{Loaded: c.loaded, Lines: []LxBoxLine{}}
	if !c.loaded {
		return v
	}
	l := c.letters
	v.Agreed, v.Closed, v.Sending, v.Unseen = l.Agreed, l.Closed, l.sending != nil, c.lxBoxUnseen()
	v.Lines = append(v.Lines, c.newsLines()...)
	retry := -1
	for _, e := range l.Entries {
		if e.raw != nil {
			continue
		}
		line := LxBoxLine{ID: e.ID, Kind: e.Kind, At: time.UnixMilli(e.At), came: e.came(), New: e.New, Text: e.Text,
			Sent: e.Sent, Sending: l.sending != nil && !e.Sent && !e.refused, Error: e.err, Note: e.Note}
		if b := goodButton(e.Button); b != nil {
			line.Buttons = []MessageButton{*b}
		}
		if a := e.Letter; a != nil {
			line.Letter, line.Started, line.About = true, timePtr(timeOf(a.Started)), a.About
		}
		v.Lines = append(v.Lines, line)
	}
	sort.SliceStable(v.Lines, func(i, j int) bool { return v.Lines[i].came < v.Lines[j].came })
	for i, line := range v.Lines {
		if line.Kind == LineMine && !line.Sent {
			retry = i
		}
	}
	if retry >= 0 {
		v.Lines[retry].CanRetry = l.Agreed && l.Closed == "" && l.sending == nil
	}
	if n := len(v.Lines); n > 0 {
		last := v.Lines[n-1]
		if v.Last = last.Title; v.Last == "" {
			v.Last = titleOf(plainText.Replace(last.Text))
		}
	}
	return v
}

// SeeLxBox — the last line is before the eyes of the person.
func (c *Controller) SeeLxBox() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.lxBoxUnseen() {
		return
	}
	if c.letters.unseen() {
		for _, e := range c.letters.Entries {
			e.New = false
		}
		c.keepLetters()
	}
	c.readNews()
	c.changed()
}

// LetterDraft and SetLetterDraft keep a message not sent yet while the window is
// closed or shows something else.
func (c *Controller) LetterDraft() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		return ""
	}
	return c.letters.draft
}

func (c *Controller) SetLetterDraft(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded {
		c.letters.draft = text
	}
}

// ─── may the person write ───

// OpenLxBox — the chat is on the screen. With the consent the server is asked
// whether writing is possible, not more often than in ten minutes; without it
// nothing is sent. Blocks for the time of the request.
func (c *Controller) OpenLxBox() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	l := c.letters
	if !l.Agreed {
		// The refusal may be over, and the server must not be asked: "Write" again.
		if l.Closed != "" {
			l.Closed = ""
			c.keepLetters()
			c.changed()
		}
		return
	}
	if since := c.clock().Sub(timeOf(l.Checked)); since >= 0 && since < letterCheckEvery {
		return
	}
	c.checkLetters(c.device.Token, letterDirect, letterRelay)
}

// MayWrite — "Write" is pressed: is it possible to ask for the consent. The key of
// this computer is not sent. Blocks.
func (c *Controller) MayWrite() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	c.checkLetters("", checkDirect, checkRelay)
	return c.letters.Closed == ""
}

func (c *Controller) checkLetters(token string, direct, relay time.Duration) {
	turn, at, byRelay := c.letters.turn, c.address(), c.now.route.relay
	var r *reply
	c.outside(func() { r = c.client.letter(at, token, letterRequest{Check: true}, byRelay, direct, relay) })
	l := c.letters
	if turn != l.turn || c.stopped() {
		return
	}
	// No answer — writing is possible: a refusal will come to the message.
	l.Closed = ""
	if r != nil && r.errorCode == "" {
		l.Checked = c.clock().UnixMilli()
		l.Closed, _ = closedIn(r.raw)
	}
	c.keepLetters()
	c.changed()
}

// AgreeToWrite — the consent of the person; nothing is sent yet.
func (c *Controller) AgreeToWrite() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if !c.letters.Agreed {
		c.letters.Agreed = true
		c.keepLetters()
		c.changed()
	}
}

// StopLetters — "Stop the correspondence": the server unties this computer, no
// answers come any more; what was written stays here. The key goes too when the AI
// chat does not need it. Blocks; false — no connection or a message is on its
// way, nothing has changed.
func (c *Controller) StopLetters() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	l := c.letters
	if l.sending != nil {
		return false
	}
	if token := c.device.Token; l.Wrote && token != "" {
		turn, at, byRelay := l.turn, c.address(), c.now.route.relay
		var r *reply
		c.outside(func() {
			r = c.client.letter(at, token, letterRequest{Forget: true}, byRelay, letterDirect, letterRelay)
		})
		if r == nil || r.errorCode != "" && !hasCode(r, errCodeRequired, errCodeRevoked) || turn != l.turn {
			return false
		}
	}
	l.turn++
	l.Agreed, l.Wrote, l.Open, l.Closed, l.Checked = false, false, false, "", 0
	c.keepLetters()
	if !c.device.Active && !c.entering {
		c.dropKey()
		c.device.Poll = nil
		c.store.writeDevice(c.device)
	}
	c.changed()
	return true
}

// dropKey — the server does not know this computer by it any more. The numbers of
// the messages shown came with it.
func (c *Controller) dropKey() { c.device.Token, c.device.Shown = "", []string{} }

// ─── sending ───

// WriteLetter — a message of the person to people of L×Box. false — it is not
// taken now: there is no consent, writing is closed, the text is empty or longer
// than MaxLetter.
func (c *Controller) WriteLetter(text string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	l := c.letters
	if text = strings.TrimSpace(text); text == "" || LetterLength(text) > MaxLetter || !l.Agreed || l.Closed != "" {
		return false
	}
	l.Entries = append(l.Entries, &letterLine{Kind: LineMine, ID: "a_" + randomString(conversationAlphabet, 24), Text: text, At: c.clock().UnixMilli()})
	l.draft = ""
	c.keepLetters()
	c.changed()
	go c.sendLetters()
	return true
}

// RetryLetters — "Try again" under a message that was not sent.
func (c *Controller) RetryLetters() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	for _, e := range c.letters.Entries {
		e.refused = false
	}
	if l := c.letters; !l.Agreed || l.Closed != "" || l.sending != nil || l.next() == nil {
		return false
	}
	go c.sendLetters()
	return true
}

// sendLetters — one by one, in the order they were written.
func (c *Controller) sendLetters() {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.letters
	if l.sending != nil {
		return // it takes the new ones too
	}
	for l.Agreed && l.Closed == "" && !c.stopped() {
		e := l.next()
		if e == nil {
			break
		}
		l.sending, e.err = e, ""
		l.turn++
		l.Wrote, l.Open = true, true
		c.keepLetters()
		c.changed()
		if !c.deliverLetter(e) {
			break
		}
	}
	l.sending = nil
	if !c.stopped() {
		c.keepLetters()
		c.changed()
	}
}

// deliverLetter — false: the next ones wait.
func (c *Controller) deliverLetter(e *letterLine) bool {
	l := c.letters
	if err := c.ensureToken(); err != nil {
		debuglog.WarnLog("aichat: a message to L×Box is not sent: %v", err)
		return false
	}
	c.pollSoon()
	app := c.app()
	at, token, byRelay := c.address(), c.device.Token, c.now.route.relay
	body := letterRequest{ID: e.ID, Text: e.Text, App: &app}
	var r *reply
	c.outside(func() {
		_ = c.store.flush() // it is on the disk before the network: a repeat goes with its number
		r = c.client.letter(at, token, body, byRelay, letterDirect, letterRelay)
	})
	if r == nil {
		return false
	}
	switch r.errorCode {
	case "":
		e.Sent = true
		if text, note, ok := r.rewritten(); ok {
			e.Text, e.Note = text, note
		}
		c.pollSoon()
		return true
	case errAuthorBlocked:
		l.Closed = LettersMuted
	case errFeedbackOff:
		l.Closed = LettersOff
	case errBadRequest, errVersion:
		e.err, e.refused = r.errorMessage, true
		return true
	default:
		e.err = r.errorMessage
	}
	l.turn++
	return false
}

// ensureToken — the key goes to the disk before the first request with it: an
// answer may be lost, and the repeat must go with the same one.
func (c *Controller) ensureToken() error {
	if c.device.Token != "" {
		return nil
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	c.device.Token = token
	c.store.writeDevice(c.device)
	c.outside(func() { err = c.store.flush() })
	if err != nil && c.device.Token == token {
		c.device.Token = ""
	}
	return err
}

// ─── answers ───

// teamLetter — a message for this chat; about — nil when it was written here.
type teamLetter struct {
	teamMessage
	about *letterAbout
}

// letters — the messages of the team into a conversation this computer has no
// more. No consent to write is needed for them.
func (d pollDialog) letters() (out []teamLetter) {
	if d.conversation == "" {
		return nil
	}
	for _, m := range d.messages {
		out = append(out, teamLetter{m, &letterAbout{Conversation: d.conversation, Started: msOf(d.started), About: d.about}})
	}
	return out
}

// takeAuthor — the answers of a poll and the letters that came with them; turn —
// of letters when it went.
func (c *Controller) takeAuthor(a *authorNews, turn int, list []teamLetter) bool {
	l := c.letters
	if a == nil { // the server has erased the messages: there is nothing to wait for
		a = &authorNews{}
	}
	if l.Wrote {
		for _, m := range a.messages {
			list = append(list, teamLetter{m, nil})
		}
	}
	news := c.addLetters(list)
	if l.Wrote && turn == l.turn && (l.Open != a.open || a.said) {
		l.Open = a.open
		if a.said {
			l.Closed, l.Checked = a.closed, c.clock().UnixMilli()
		}
		c.keepLetters()
		c.changed()
	}
	return news
}

// addLetters — of one poll: they stand by the time they were written, below what
// is here already.
func (c *Controller) addLetters(list []teamLetter) bool {
	l, now := c.letters, c.clock().UnixMilli()
	var fresh []*letterLine
	for _, m := range list {
		if !c.isNew(m.id) {
			continue
		}
		c.remember(m.id)
		if l.has(m.id) { // the launcher was closed before the list was written
			continue
		}
		e := &letterLine{Kind: LineTeam, ID: m.id, Text: m.text, At: msOf(m.at), Got: now, From: m.from, Button: m.button, Letter: m.about, New: true}
		if e.At == 0 {
			e.At = now
		}
		fresh = append(fresh, e)
	}
	if len(fresh) > 0 {
		sort.SliceStable(fresh, func(i, j int) bool { return fresh[i].At < fresh[j].At })
		l.Entries = append(l.Entries, fresh...)
		debuglog.InfoLog("aichat: %d new messages of L×Box", len(fresh))
		c.keepLetters()
		c.changed()
	}
	c.writeShown()
	return len(fresh) > 0
}

// isOurFile — a file of the chat that is not of the AI chat: turning that one off
// leaves it.
func isOurFile(name string) bool {
	return name == newsFileName || name == chatFile(authorKey)
}

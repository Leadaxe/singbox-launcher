package aichat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"singbox-launcher/core/ownaccess"
	"sort"
	"strings"
	"time"
)

// EntryKind — what a record of the conversation is.
type EntryKind string

const (
	EntryUser   EntryKind = "user"   // a message of the person
	EntryAnswer EntryKind = "answer" // a message of the assistant
	EntryData   EntryKind = "data"   // a request for data
	EntryRun    EntryKind = "run"    // a batch of calls
	EntryLater  EntryKind = "later"  // a question the assistant asked later
	EntryRating EntryKind = "rating" // "How was the conversation?"
	EntryNotice EntryKind = "notice" // a limit, no connection, a revoked code
	// EntrySaved — the settings were saved for "Undo all"; At — until when they
	// were kept, nil — they still are.
	EntrySaved EntryKind = "saved"
	// EntryUndone — the changes were undone: all of them by the person (All) or
	// by the launcher when the link was lost; Text — what did not come back.
	EntryUndone EntryKind = "undone"
	// EntryVPNBack — a batch turned the VPN off and stopped before turning it
	// on: the launcher did it. Text — why it could not.
	// ByStop — the person had stopped it, not an error.
	EntryVPNBack EntryKind = "vpn_back"
	// EntryAsksFirst — an own model was connected in the middle of a
	// conversation: it asks before every change.
	EntryAsksFirst EntryKind = "asks_first"
	// EntryStopped — the person stopped the assistant.
	EntryStopped EntryKind = "stopped"
	// EntryResumed — the reads after it were cut short by the end of the launcher
	// and went on by themselves, see resumeReads.
	EntryResumed EntryKind = "resumed"
	// EntryMessage — a message of the L×Box team, not an answer: From, At, Button.
	EntryMessage EntryKind = "message"
	// EntryCompressed — the assistant remembers a summary in place of what is above.
	EntryCompressed EntryKind = "compressed"
)

// CardState — the state of a data or a run entry.
type CardState string

const (
	CardWaiting   CardState = "waiting" // the person decides
	CardRunning   CardState = "running"
	CardDone      CardState = "done"
	CardCancelled CardState = "cancelled"
)

// NoticeKind — which notice to show; the text is made by the window except for
// NoticeMessage.
type NoticeKind string

const (
	NoticeOffline   NoticeKind = "offline"
	NoticeUpstream  NoticeKind = "upstream"
	NoticeHourLimit NoticeKind = "hour_limit"
	NoticeDayLimit  NoticeKind = "day_limit"
	NoticeCodeLimit NoticeKind = "code_limit"
	NoticeRevoked   NoticeKind = "revoked"
	NoticeMessage   NoticeKind = "message" // Entry.Text came from the server
	// NoticeOwnModel — a refusal of the own model: Text and Detail, or Path when
	// the provider was not reached. Kept on the disk with the conversation.
	NoticeOwnModel NoticeKind = "own_model"

	// NoticeUndoFailed — the link was lost and the changes were not undone:
	// UndoStep tries again. NoticeUndoAllFailed — the same for UndoAll.
	NoticeUndoFailed    NoticeKind = "undo_failed"
	NoticeUndoAllFailed NoticeKind = "undo_all_failed"
	// NoticeUndoAsk — no link after the changes, but the person has changed the
	// settings since: UndoStep is up to them. NoticeUndoAskPlain — the same,
	// there is nothing to lose.
	NoticeUndoAsk      NoticeKind = "undo_ask"
	NoticeUndoAskPlain NoticeKind = "undo_ask_plain"
	// NoticeStillOffline — the changes were undone and there is still no link.
	NoticeStillOffline NoticeKind = "still_offline"
	// NoticeCompressOffline and NoticeCompressFailed — the conversation was not
	// compressed: no connection; the server did not answer or refused.
	NoticeCompressOffline NoticeKind = "compress_offline"
	NoticeCompressFailed  NoticeKind = "compress_failed"
	// Nothing to compress, not a failure: the conversation is short, compressed
	// already, or the server waits for an answer of the launcher.
	NoticeCompressShort NoticeKind = "compress_short"
	NoticeCompressDone  NoticeKind = "compress_already"
	NoticeCompressBusy  NoticeKind = "compress_busy"
)

// CallView — a line of a run entry.
type CallView struct {
	Label  string    `json:"label"` // written by the model, may be empty
	Method string    `json:"method"`
	API    string    `json:"api"`
	Class  CallClass `json:"class"`
	// Opens — what the call opens on this computer: the card says it.
	Opens []ownaccess.Kind `json:"opens,omitempty"`
	// Body — the request body as indented JSON; empty — there is none.
	Body string `json:"body,omitempty"`
	// Uses — the keys the call gets, for the "uses key" lines.
	Uses []KeyUse `json:"uses,omitempty"`

	Done    bool `json:"done"` // there is a result
	Skipped bool `json:"skipped,omitempty"`
	// Disabled — "PATCH /state/…/enabled": the thing was switched off by this
	// call, not deleted; Status is of it.
	Disabled string `json:"disabled,omitempty"`
	OK       bool   `json:"ok"`
	Status   int    `json:"status,omitempty"`
	// Errors — texts of the failure of the call and of the rebuild next to it.
	Errors []string `json:"errors,omitempty"`
	// CannotUndo — "Undo all" does not bring back what the call changes.
	CannotUndo bool `json:"cannot_undo,omitempty"`
}

// Entry — a record of the conversation for the window, a copy. Texts may hold
// labels of keys: they are shown through Present.
type Entry struct {
	ID   int64     `json:"id"`
	Kind EntryKind `json:"kind"`
	Text string    `json:"text,omitempty"` // for data — why the assistant asks

	Seq      int  `json:"seq,omitempty"` // answer: the number of the step
	Reported bool `json:"reported,omitempty"`

	State CardState  `json:"state,omitempty"` // data, run
	What  []DataKind `json:"what,omitempty"`  // data

	// Run — the number of the batch: its parts are entries of their own, shown
	// as one card; the first has Offset 0.
	Run   string     `json:"run,omitempty"`
	Calls []CallView `json:"calls,omitempty"` // run
	// Rest — the calls after this part the batch never got to: it was refused,
	// stopped or broke here.
	Rest []CallView `json:"rest,omitempty"`
	// Lost — what a deletion loses, in the words of the model; may be empty.
	Lost string `json:"lost,omitempty"`
	// Loss — what goes with the folders and subscriptions a waiting card deletes.
	Loss []DeleteLoss `json:"loss,omitempty"`
	// Changes — a batch with a change, shown as a card always; a batch of reads
	// is a card only while it waits, then service lines.
	Changes     bool `json:"changes,omitempty"`
	Dangerous   bool `json:"dangerous,omitempty"`    // some call is
	Deletes     bool `json:"deletes,omitempty"`      // some call is a deletion
	DeletesOnly bool `json:"deletes_only,omitempty"` // every call is
	// CanDisable — the only deletion of a waiting card may be replaced by
	// switching the thing off, see Disable.
	CanDisable bool `json:"can_disable,omitempty"`
	// Offset — how many calls of the batch are in the parts before this one.
	Offset int `json:"offset,omitempty"`
	// Next — what the batch does after this part; nil — nothing.
	Next *NextPart `json:"next,omitempty"`
	// NoRollback — the assistant asks not to undo this batch when the link is
	// lost after it.
	NoRollback bool `json:"no_rollback,omitempty"`
	// CannotUndo — "Undo all" does not bring back everything the part changes.
	CannotUndo bool `json:"cannot_undo,omitempty"`
	// Undone — the changes of the card were undone.
	Undone bool `json:"undone,omitempty"`
	// OffersUndo — "Undo all" stands on this card, see View.CanUndo.
	OffersUndo bool `json:"offers_undo,omitempty"`

	All    bool `json:"all,omitempty"`     // undone
	ByStop bool `json:"by_stop,omitempty"` // vpn_back
	// Elsewhere — saved: another conversation has changed the settings since,
	// "Undo all" is there.
	Elsewhere bool `json:"elsewhere,omitempty"`

	// Message — the number of a message on the server, From — in whose name it is
	// written, Button — nil when it has none.
	Message string         `json:"message,omitempty"`
	From    MessageFrom    `json:"from,omitempty"`
	Button  *MessageButton `json:"button,omitempty"`
	// Letter — the message was written into a conversation this computer has no
	// more; Started — when that one began, nil — not known, About — the beginning
	// of its first question.
	Letter  bool       `json:"letter,omitempty"`
	Started *time.Time `json:"started,omitempty"`
	About   string     `json:"about,omitempty"`

	At   *time.Time `json:"at,omitempty"`   // later, saved, message
	Good *bool      `json:"good,omitempty"` // rating; nil — not rated yet

	Notice  NoticeKind `json:"notice,omitempty"`
	RetryAt *time.Time `json:"retry_at,omitempty"`
	Limit   int        `json:"limit,omitempty"` // messages an hour

	// Model — which own model gave the answer.
	Model string `json:"model,omitempty"`
	// Detail — the words of the provider of the own model; ModelLimit — the
	// limit of the key is used up; Path — the provider was not reached, this way.
	Detail     string   `json:"detail,omitempty"`
	ModelLimit bool     `json:"model_limit,omitempty"`
	Path       PathKind `json:"path,omitempty"`
	// Exit — by what the request left the VPN; nil — not known. Answered — the
	// service was reached and refused by country: Path is a fact beside its words.
	Exit     *PathExit `json:"exit,omitempty"`
	Answered bool      `json:"answered,omitempty"`
	// AskServer — the name of the service to ask through the L×Box server, see
	// GoViaServer; empty — there is no question.
	AskServer string `json:"ask_server,omitempty"`
	// Provider — the name of the service that refused; empty — Google, a notice
	// of an older build.
	Provider string `json:"provider,omitempty"`

	labels *secretLabels
}

// NextPart — the calls of a batch after a part.
type NextPart struct {
	Calls int `json:"calls"` // all that are left
	// Of the next part.
	Deletes   bool `json:"deletes,omitempty"`
	Dangerous bool `json:"dangerous,omitempty"`
}

// Present — a text of the entry for the screen: each label is replaced by the
// name of its key, a link the person cut out is put back, a key made in this
// conversation is shown itself.
func (e Entry) Present(text string, name func(KeyRef) string) string {
	if e.labels == nil {
		return text
	}
	return e.labels.present(text, true, true, name)
}

// PresentToCopy — Present for the copy of the whole conversation: it may go to
// somebody else, so a key made here goes by its name too.
func (e Entry) PresentToCopy(text string, name func(KeyRef) string) string {
	if e.labels == nil {
		return text
	}
	return e.labels.present(text, true, false, name)
}

// CreatedKey — a key made in this conversation; Field — private_key or uuid.
type CreatedKey struct {
	Field string
	Value string
}

// CreatedKeys — the keys made here that a text names, each once: to copy one by
// itself.
func (e Entry) CreatedKeys(text string) (out []CreatedKey) {
	if e.labels == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, m := range e.labels.labelRe.FindAllStringSubmatch(text, -1) {
		if k, ok := e.labels.shownRef(m[1]); ok && k.value != "" && !seen[k.value] {
			seen[k.value] = true
			out = append(out, CreatedKey{k.ref.Created, k.value})
		}
	}
	return out
}

// entry — a record inside the controller.
type entry struct {
	id       int64
	kind     EntryKind
	text     string
	seq      int
	reported bool
	labels   *secretLabels
	// fileText — the text for the disk of a record from before the break: a key made
	// in the chat has a label of the present table there, see moveCreated.
	fileText string

	state CardState
	what  []DataKind
	// withApps — the list of apps was asked for too; a computer has none.
	withApps bool
	// full — the server asked for the settings with the bodies of the servers.
	full bool

	runID   string
	calls   []Call
	uses    [][]KeyUse
	lost    string
	loss    []DeleteLoss // see countLoss
	results []*CallResult

	// A batch runs in parts, see batchParts; runID is the same for all. rest —
	// the calls after this part, nil once the next one has them.
	offset int
	rest   []Call
	// restUses — the keys of rest, see prepareCalls.
	restUses [][]KeyUse
	// carry — the results of the parts before, as they go to the server.
	carry []any
	// carryExtra — the fields of the results known from the parts before.
	carryExtra map[string]any
	clock      batchClock // of the whole batch up to now
	canDisable bool
	noRollback bool
	undone     bool
	// fromDisk — the answers are in their file, not here.
	fromDisk bool

	// interrupted — cut short by the end of the launcher; waits for the window,
	// see resumeReads.
	interrupted bool

	at   time.Time
	good *bool
	all  bool // undone

	byStop bool // vpn_back

	elsewhere bool // saved, see Entry

	messageID string // message, see Entry
	from      MessageFrom
	button    *MessageButton // not changed in place
	letter    *letterAbout   // the same

	raw   json.RawMessage // see entryFile; not shown
	extra map[string]json.RawMessage

	notice  NoticeKind
	retryAt time.Time
	limit   int

	model      string
	detail     string
	modelLimit bool
	path       PathKind
	exit       *PathExit // not changed in place
	answered   bool
	askServer  string
	provider   string
	// kept — a notice that is written to the disk: the server closed the chat or
	// a limit is used up, and what it did not take waits.
	kept bool
}

func (e *entry) changes() bool   { return needsCard(e.calls) }
func (e *entry) dangerous() bool { return isDangerous(e.calls) }

func (e *entry) deletions() int {
	n := 0
	for _, c := range e.calls {
		if c.Method == http.MethodDelete {
			n++
		}
	}
	return n
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (e *entry) view() Entry {
	v := Entry{
		ID: e.id, Kind: e.kind, Text: e.text, Seq: e.seq, Reported: e.reported,
		State: e.state, What: append([]DataKind(nil), e.what...), Lost: e.lost,
		At: timePtr(e.at), All: e.all, ByStop: e.byStop, Elsewhere: e.elsewhere, Notice: e.notice, RetryAt: timePtr(e.retryAt), Limit: e.limit,
		Model: e.model, Detail: e.detail, ModelLimit: e.modelLimit, Path: e.path, Provider: e.provider,
		Exit: e.exit, Answered: e.answered, AskServer: e.askServer,
		Message: e.messageID, From: e.from, Button: e.button,
		labels: e.labels,
	}
	if a := e.letter; a != nil {
		v.Letter, v.Started, v.About = true, timePtr(timeOf(a.Started)), a.About
	}
	if e.good != nil {
		good := *e.good
		v.Good = &good
	}
	if e.kind != EntryRun {
		return v
	}
	v.Run, v.Changes, v.Dangerous = e.runID, e.changes(), e.dangerous()
	v.Deletes = e.deletions() > 0
	v.DeletesOnly = e.deletions() == len(e.calls)
	v.CanDisable = e.canDisable && e.state == CardWaiting
	v.NoRollback, v.CannotUndo, v.Undone = e.noRollback, !e.undoReturns(), e.undone
	v.Offset = e.offset
	if e.state == CardWaiting {
		v.Loss = append(v.Loss, e.loss...)
	}
	switch {
	case len(e.rest) == 0:
	case e.state == CardWaiting || e.state == CardRunning:
		next := &entry{calls: batchParts(e.rest)[0]}
		v.Next = &NextPart{Calls: len(e.rest), Deletes: next.deletions() > 0, Dangerous: next.dangerous()}
	default:
		for i, c := range e.rest {
			v.Rest = append(v.Rest, c.view(e.restUses[i]))
		}
	}
	for i, c := range e.calls {
		cv := c.view(e.uses[i])
		if r := e.results[i]; r != nil {
			cv.Done, cv.Skipped, cv.OK, cv.Status = true, r.Skipped, r.OK(), r.Status
			if r.Disabled {
				cv.Disabled = http.MethodPatch + " " + enabledAPI(c.API)
			}
			if !r.Skipped {
				cv.addError(r.Status, r.Body)
			}
			if r.Rebuild != nil {
				cv.addError(r.Rebuild.Status, r.Rebuild.Body)
			}
		}
		v.Calls = append(v.Calls, cv)
	}
	return v
}

func (c Call) view(uses []KeyUse) CallView {
	v := CallView{Label: c.Label, Method: c.Method, API: c.API, Class: c.class, Opens: c.opens, Uses: uses, CannotUndo: !c.undoReturns()}
	if c.Body != nil {
		if b, err := json.MarshalIndent(json.RawMessage(marshalText(c.Body)), "", "  "); err == nil {
			v.Body = string(b)
		}
	}
	return v
}

func (c *CallView) addError(status int, body any) {
	if status == 0 || status >= 400 {
		c.Errors = append(c.Errors, errorText(status, body))
	}
}

// errorText — the words of a failed answer.
func errorText(status int, body any) string {
	text := ""
	if m, ok := body.(map[string]any); ok {
		switch e := m["error"].(type) {
		case string:
			text = e
		case map[string]any:
			text, _ = e["message"].(string)
		}
	}
	if text == "" {
		text = fmt.Sprintf("HTTP %d", status)
	}
	return text
}

// ─── on the disk ───

// kindAssistant — a conversation with the assistant. A file of another kind is of
// a later build: it is neither shown nor touched.
const kindAssistant = "assistant"

// chatHead — what the list of conversations and the start of the launcher need of
// a conversation; it is read without the rest of the file.
type chatHead struct {
	Kind  string `json:"kind,omitempty"` // empty — kindAssistant
	Title string `json:"title,omitempty"`
	// Conversation — its number on the server.
	Conversation string `json:"conversation,omitempty"`
	// Last — the last exchange with the server, ms.
	Last    int64  `json:"last"`
	Unseen  bool   `json:"unseen,omitempty"`
	Account string `json:"account,omitempty"`
	// Bound — the prints of the token and of the code, see Controller.bound.
	Bound string `json:"bound,omitempty"`
	// Gone — the server does not know the conversation any more.
	Gone bool `json:"gone,omitempty"`
	// Pending — there is something unfinished: read whole at the start.
	Pending bool `json:"pending,omitempty"`
	// Deleted — deleted by the person while its changes were running.
	Deleted bool `json:"deleted,omitempty"`
	// State — empty: a file of an older build, the conversation goes on.
	State ChatState `json:"state,omitempty"`
	// Finish — finished by the person, and the server has not been told: the last
	// step it knows of.
	Finish int `json:"finish,omitempty"`
	// Wrote — among what is unseen there is a message of the team.
	Wrote MessageFrom `json:"wrote,omitempty"`
	// Questions — how many messages the person has sent; 0 — of an older build.
	Questions int `json:"questions,omitempty"`
	// Seq — the last step the server may know.
	Seq int `json:"seq,omitempty"`
	// LetterOf — see talk.
	LetterOf string `json:"letter_of,omitempty"`

	broken bool // the file cannot be read
	// extra — the fields of a later build.
	extra map[string]json.RawMessage
}

func (h chatHead) foreign() bool { return h.Kind != "" && h.Kind != kindAssistant }

func (h *chatHead) UnmarshalJSON(data []byte) error {
	type plain chatHead
	if err := json.Unmarshal(data, (*plain)(h)); err != nil {
		return err
	}
	h.extra = unknownFields(data, *h)
	return nil
}

func (h chatHead) MarshalJSON() ([]byte, error) {
	type plain chatHead
	return withFields(marshalText(plain(h)), h.extra), nil
}

// unknownFields — the fields of an object the struct known has none for.
func unknownFields(data []byte, known any) map[string]json.RawMessage {
	var all map[string]json.RawMessage
	if json.Unmarshal(data, &all) != nil {
		return nil
	}
	forget := func(reflect.Type) {}
	forget = func(t reflect.Type) {
		for i := 0; i < t.NumField(); i++ {
			if f := t.Field(i); f.Anonymous {
				forget(f.Type)
			} else {
				name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				delete(all, name)
			}
		}
	}
	forget(reflect.TypeOf(known))
	if len(all) == 0 {
		return nil
	}
	return all
}

// withFields adds the fields to the end of an object.
func withFields(object []byte, fields map[string]json.RawMessage) []byte {
	if len(fields) == 0 {
		return object
	}
	object = bytes.TrimRight(object, " \n")
	out := append([]byte{}, object[:len(object)-1]...)
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if len(out) > 1 {
			out = append(out, ',')
		}
		out = append(append(out, marshalText(name)...), ':')
		out = append(out, fields[name]...)
	}
	return append(out, '}')
}

// oldHead — of a file of a build with one conversation.
func (f conversationFile) oldHead() chatHead {
	h := chatHead{Conversation: f.Conversation, Last: f.Saved, Pending: true}
	for _, e := range f.Entries {
		if e.Kind == EntryUser {
			h.Title = titleOf(e.Text)
			break
		}
	}
	return h
}

type conversationFile struct {
	// Head goes first, see readHead.
	Head         *chatHead   `json:"head,omitempty"`
	V            int         `json:"v"`
	Saved        int64       `json:"saved"` // ms
	Conversation string      `json:"conversation"`
	Seq          int         `json:"seq"`
	Labels       labelsFile  `json:"labels"`
	Consent      []DataKind  `json:"consent"`
	Entries      []entryFile `json:"entries"`
	Asks         []ask       `json:"asks"`
	Next         []event     `json:"next"`
	Step         *stepFile   `json:"step,omitempty"`
	LaterAt      int64       `json:"later_at,omitempty"`
	LaterText    string      `json:"later_text,omitempty"`
	RateAt       int64       `json:"rate_at,omitempty"`
	Rated        bool        `json:"rated"`
	Held         *heldStep   `json:"held,omitempty"`
	Undo         *undoPoint  `json:"undo,omitempty"`
	// Left — when the window was closed; 0 — it was open.
	Left int64 `json:"left,omitempty"`
	// Relay — see route.
	Relay bool `json:"relay,omitempty"`
	// Refused — see talk.
	Refused bool `json:"refused,omitempty"`
	// Used — what the conversation has spent of the own model.
	Used Used `json:"used"`
	// Shown — of a build before, see moveShown; not written.
	Shown []string `json:"shown,omitempty"`
	// Compressed and CompressedOwn — see talk.
	Compressed    int64 `json:"compressed_at,omitempty"` // ms
	CompressedOwn bool  `json:"compressed_own,omitempty"`

	// extra — the fields of a later build, see readChat.
	extra map[string]json.RawMessage
}

type stepFile struct {
	Events []event `json:"events"`
	Body   string  `json:"body"`
	Help   bool    `json:"help"`
	// Stopped — see step.
	Stopped bool `json:"stopped,omitempty"`
}

type entryFile struct {
	Kind     EntryKind  `json:"t"`
	Text     string     `json:"text,omitempty"`
	Seq      int        `json:"seq,omitempty"`
	Reported bool       `json:"reported,omitempty"`
	State    CardState  `json:"state,omitempty"`
	What     []DataKind `json:"what,omitempty"`
	WithApps bool       `json:"with_apps,omitempty"`
	Full     bool       `json:"full,omitempty"`
	// Interrupted — see entry; written while the window was not opened yet.
	Interrupted bool         `json:"interrupted,omitempty"`
	RunID       string       `json:"id,omitempty"`
	Calls       []Call       `json:"calls,omitempty"`
	Lost        string       `json:"lost,omitempty"`
	Results     []resultFile `json:"results,omitempty"`
	Offset      int          `json:"offset,omitempty"`
	Rest        []Call       `json:"rest,omitempty"`
	Carry       []any        `json:"carry,omitempty"`
	// CarryExtra goes with Carry.
	CarryExtra map[string]any `json:"carry_extra,omitempty"`
	Clock      *batchClock    `json:"clock,omitempty"`
	NoRollback bool           `json:"no_rollback,omitempty"`
	Undone     bool           `json:"undone,omitempty"`
	All        bool           `json:"all,omitempty"`
	ByStop     bool           `json:"by_stop,omitempty"`
	Elsewhere  bool           `json:"elsewhere,omitempty"`
	At         int64          `json:"at,omitempty"`
	Good       *bool          `json:"good,omitempty"`
	Model      string         `json:"model,omitempty"`
	// A refusal of the own model or a kept notice, see entry.
	Notice     NoticeKind `json:"notice,omitempty"`
	Detail     string     `json:"detail,omitempty"`
	ModelLimit bool       `json:"model_limit,omitempty"`
	Path       PathKind   `json:"path,omitempty"`
	Exit       *PathExit  `json:"exit,omitempty"`
	Answered   bool       `json:"answered,omitempty"`
	AskServer  string     `json:"ask_server,omitempty"`
	Provider   string     `json:"provider,omitempty"`
	RetryAt    int64      `json:"retry_at,omitempty"`
	Limit      int        `json:"limit,omitempty"`
	// Of a message of the team; its number is in "id".
	From   MessageFrom    `json:"from,omitempty"`
	Button *MessageButton `json:"button,omitempty"`
	Letter *letterAbout   `json:"letter,omitempty"`

	// Of a later build: raw — a record of a kind not known here, extra — fields.
	raw   json.RawMessage
	extra map[string]json.RawMessage
}

var knownKinds = map[EntryKind]bool{
	EntryUser: true, EntryAnswer: true, EntryData: true, EntryRun: true, EntryLater: true, EntryRating: true, EntryNotice: true,
	EntrySaved: true, EntryUndone: true, EntryVPNBack: true, EntryAsksFirst: true, EntryStopped: true, EntryResumed: true,
	EntryMessage: true, EntryCompressed: true,
}

// UnmarshalJSON — a record of a later build is kept as it is: its fields may mean
// something else.
func (f *entryFile) UnmarshalJSON(data []byte) error {
	var kind struct {
		Kind EntryKind `json:"t"`
	}
	if err := json.Unmarshal(data, &kind); err != nil {
		return err
	}
	if !knownKinds[kind.Kind] {
		*f = entryFile{Kind: kind.Kind, raw: append(json.RawMessage(nil), data...)}
		return nil
	}
	type plain entryFile
	if err := unmarshalNumbers(data, (*plain)(f)); err != nil {
		return err
	}
	f.extra = unknownFields(data, *f)
	return nil
}

func (f entryFile) MarshalJSON() ([]byte, error) {
	if f.raw != nil {
		return f.raw, nil
	}
	type plain entryFile
	return withFields(marshalText(plain(f)), f.extra), nil
}

// resultFile — the screen needs only the text of the error from an answer.
type resultFile struct {
	Done     bool `json:"done"`
	Skipped  bool `json:"skipped,omitempty"`
	Disabled bool `json:"disabled,omitempty"`
	Status   int  `json:"status,omitempty"`
	Error    any  `json:"error,omitempty"`
}

func msOf(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func timeOf(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

// file — false: this record is not kept.
func (e *entry) file(current *secretLabels) (entryFile, bool) {
	if e.raw != nil {
		return entryFile{Kind: e.kind, raw: e.raw}, true
	}
	f := entryFile{
		Kind: e.kind, Text: e.text, Seq: e.seq, Reported: e.reported, State: e.state,
		What: e.what, WithApps: e.withApps, Full: e.full, RunID: e.runID, Calls: e.calls, Lost: e.lost, At: msOf(e.at), Good: e.good,
		NoRollback: e.noRollback, Undone: e.undone, All: e.all, ByStop: e.byStop, Elsewhere: e.elsewhere, Model: e.model, extra: e.extra,
	}
	f.Interrupted = e.interrupted && e.state == CardWaiting
	switch e.kind {
	case EntryNotice:
		// The others are made anew by what is left to send.
		if e.notice != NoticeOwnModel && !e.kept {
			return f, false
		}
		f.Notice, f.Detail, f.ModelLimit, f.Path, f.RetryAt, f.Limit = e.notice, e.detail, e.modelLimit, e.path, msOf(e.retryAt), e.limit
		f.Provider, f.Exit, f.Answered, f.AskServer = e.provider, e.exit, e.answered, e.askServer
	case EntryRun:
		if e.labels != current {
			return f, false
		}
		f.Offset, f.Rest = e.offset, e.rest
		if e.state == CardWaiting || e.state == CardRunning {
			f.Carry, f.CarryExtra = e.carry, e.carryExtra
			clock := e.clock
			f.Clock = &clock
		}
	case EntryAnswer, EntryData, EntryUndone, EntryVPNBack, EntryMessage:
		if e.kind == EntryMessage {
			f.RunID, f.From, f.Button, f.Letter = e.messageID, e.from, e.button, e.letter
		}
		// A record from before the break has a label table of its own, not kept.
		if e.labels != nil && e.labels != current {
			if f.Text = e.fileText; f.Text == "" {
				f.Text = e.labels.present(e.text, false, false, func(KeyRef) string { return "[key]" })
			}
		}
	}
	for _, r := range e.results {
		rf := resultFile{}
		if r != nil {
			rf = resultFile{Done: true, Skipped: r.Skipped, Disabled: r.Disabled, Status: r.Status}
			if !r.Skipped && !r.OK() {
				rf.Error = r.Body
			}
		}
		f.Results = append(f.Results, rf)
	}
	return f, true
}

// ask — an item `request` or `run` of an answer not done yet.
type ask map[string]any

// answerText joins the texts of an answer. Links to the screens of a phone app
// are left as their captions; an address of a site is shown, so that a foreign
// one cannot hide behind a caption.
func answerText(items []map[string]any) string {
	var texts []string
	for _, i := range items {
		if i["type"] == "text" {
			if t := strings.TrimSpace(plainLinks(textOf(i, "text"))); t != "" {
				texts = append(texts, t)
			}
		}
	}
	out := strings.Join(texts, "\n\n")
	// The launcher has no links to screens: the caption of a button is a text.
	for _, i := range items {
		if i["type"] != "open" {
			continue
		}
		if label := textOf(i, "label"); label != "" && !strings.Contains(out, label) {
			out = strings.TrimSpace(out + "\n\n" + label)
		}
	}
	return out
}

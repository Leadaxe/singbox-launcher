package aichat

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// pollStand — a stand with a clock of its own and a server that answers the poll.
type pollStand struct {
	*chatStand
	mu     sync.Mutex
	now    time.Time
	asleep bool
	online bool
	polls  []string // the bodies
	answer string
	lost   bool          // no connection
	failed int           // the requests that met it
	hold   chan struct{} // the answer waits for it
}

func newPollStand(t *testing.T) *pollStand {
	p := &pollStand{chatStand: newStand(t), now: time.Now().Round(0), online: true, answer: `{"v":1,"dialogs":[]}`}
	p.opts.Transport = p
	locked := func(f func()) { p.mu.Lock(); defer p.mu.Unlock(); f() }
	p.tune = func(c *Controller) {
		c.clock = func() (now time.Time) { locked(func() { now = p.now }); return now }
		c.sleeps = func() (yes bool) { locked(func() { yes = p.asleep }); return yes }
		c.network = func() (yes bool) { locked(func() { yes = p.online }); return yes }
		c.random = func(n int64) int64 { return n - 1 }
	}
	p.start()
	p.activate() // "hello" is answered: an open conversation
	return p
}

func (p *pollStand) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path != pathPoll {
		return p.server.RoundTrip(r)
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	answer, hold := p.answer, p.hold
	if p.lost {
		p.failed++
		p.mu.Unlock()
		return nil, errors.New("no connection")
	}
	p.polls = append(p.polls, string(data))
	p.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

func (p *pollStand) set(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f()
}

func (p *pollStand) says(dialogs ...string) {
	p.set(func() { p.answer = `{"v":1,"dialogs":[` + strings.Join(dialogs, ",") + `]}` })
}

// look — the clock goes on by d and the launcher looks at it; how many times it
// asked.
func (p *pollStand) look(d time.Duration) int {
	before := p.asked()
	p.set(func() { p.now = p.now.Add(d) })
	p.c.askNews(false)
	return p.asked() - before
}

func (p *pollStand) asked() (n int) {
	p.set(func() { n = len(p.polls) })
	return n
}

func (p *pollStand) failures() (n int) {
	p.set(func() { n = p.failed })
	return n
}

func (p *pollStand) lastPoll() (body string) {
	p.set(func() { body = p.polls[len(p.polls)-1] })
	return body
}

// terms — the launcher asks after each of them and not a second before.
func (p *pollStand) terms(what string, list ...time.Duration) {
	p.t.Helper()
	for i, d := range list {
		if early, then := p.look(d-time.Second), p.look(time.Second); early != 0 || then != 1 {
			p.t.Errorf("%s, term %d: asked %d times before it and %d at it", what, i, early, then)
		}
	}
}

// answered — everything the person wrote there has its answer.
func (p *pollStand) answered(id string) bool {
	p.c.mu.Lock()
	defer p.c.mu.Unlock()
	t := p.c.chat(id)
	return !t.busy && t.step == nil && !t.typed()
}

func (p *pollStand) state(id string) ChatState { return p.line(id).State }

func (p *pollStand) serverID(id string) string {
	p.c.mu.Lock()
	defer p.c.mu.Unlock()
	return p.c.chat(id).id
}

func messagesOf(conversation, state string, messages ...string) string {
	return fmt.Sprintf(`{"conversation":%q,"state":%q,"messages":[%s]}`, conversation, state, strings.Join(messages, ","))
}

func teamText(id, text string) string {
	return fmt.Sprintf(`{"id":%q,"at":%d,"from":"team","text":%q}`, id, time.Now().Unix(), text)
}

func countText(v View, text string) (n int) {
	for _, e := range v.Entries {
		if e.Text == text {
			n++
		}
	}
	return n
}

const longest = 2*time.Hour + 15*time.Minute

// The launcher asks after 10 minutes, 30 and then every two hours; words of
// either side begin it anew, and neither a restart, nor sleep, nor a lost
// network makes it ask more often.
func TestPollTerms(t *testing.T) {
	p := newPollStand(t)
	min := time.Minute
	p.terms("after an answer", 10*min, 30*min, longest, longest)
	if body := p.lastPoll(); body != `{"v":1}` {
		t.Errorf("the request: %s", body)
	}
	p.ask("again", said("Yes."))
	p.wait("the answer", func() bool { return idle(p.c.View()) && lastText(p.c.View()) == "Yes." })
	p.terms("after a message", 10*min)

	p.look(20 * min)
	p.start()
	p.terms("after a restart", 10*min)

	p.set(func() { p.asleep = true })
	if n := p.look(5 * time.Hour); n != 0 {
		t.Errorf("asked %d times in sleep", n)
	}
	p.set(func() { p.asleep = false })
	if n := p.look(0) + p.look(min) + p.look(min); n != 1 {
		t.Errorf("asked %d times after sleep", n)
	}
	p.set(func() { p.online = false })
	if n := p.look(longest); n != 0 {
		t.Errorf("asked %d times without a network", n)
	}
	p.set(func() { p.online = true })
	if n := p.look(min) + p.look(min); n != 1 {
		t.Errorf("asked %d times when the network came back", n)
	}

	// No connection, a server without the poll, the chat closed by its owner.
	p.c.MarkSeen()
	entries := len(p.c.View().Entries)
	p.set(func() { p.lost = true })
	p.look(longest)
	p.set(func() { p.lost = false })
	if n := p.look(longest - time.Second); n != 0 {
		t.Errorf("asked %d times after a lost connection", n)
	}
	for _, answer := range []string{`{"ok":false}`, `not found`, `{"v":1,"error":{"code":"chat_off","message":"Closed."}}`} {
		p.set(func() { p.answer = answer })
		if n := p.look(longest) + p.look(min); n != 1 {
			t.Errorf("%s: asked %d times", answer, n)
		}
	}
	if v := p.c.View(); len(v.Entries) != entries || v.Unseen || !v.Active {
		t.Errorf("the failures are seen: %+v", v)
	}

	// The clock was set back, then the server names terms of its own.
	p.set(func() { p.answer = `{"v":1,"dialogs":[],"next_s":[60,120],"spread_s":0}` })
	if n := p.look(-48 * time.Hour); n != 1 {
		t.Errorf("asked %d times with the clock set back", n)
	}
	p.terms("of the server", 2*min, 2*min)
	p.start()
	p.terms("of the server, after a restart", 2*min)

	if id := p.c.View().Chat; !p.c.FinishChat(id) {
		t.Fatal("not finished")
	}
	for _, x := range p.c.Chats() {
		p.c.DeleteChat(x.ID)
	}
	p.wait("the end of the request", func() bool { p.c.mu.Lock(); defer p.c.mu.Unlock(); return !p.c.polling })
	if n := p.look(24 * time.Hour); n != 0 {
		t.Errorf("asked %d times about nothing", n)
	}
}

// A message of the team comes once into its own conversation, whatever goes on
// there.
func TestTeamMessage(t *testing.T) {
	p := newPollStand(t)
	first := p.c.View().Chat
	asleep, finished, deleted := p.serverID(first), "", ""
	for _, id := range []*string{&finished, &deleted} {
		chat := p.ask("more "+fmt.Sprint(len(p.c.Chats())), said("Yes."))
		p.wait("the answer", func() bool { return p.answered(chat) })
		*id = p.serverID(chat)
	}
	p.c.DeleteChat(deleted)
	p.c.FinishChat(finished)
	p.wait("the server is told", func() bool { return p.asked() == 1 && !strings.Contains(p.head(finished), `"finish"`) })
	p.start()
	release := p.server.hold("busy")
	busy := p.ask("busy", said("Done."))
	p.wait("the request", func() bool { return len(p.server.steps("busy")) == 1 })

	p.says(
		messagesOf(asleep, "open", `{"id":"m1","at":1798230000,"from":"team","text":"**Found.** <run>","button":{"label":"Update","url":"https://example.com/x"}}`,
			`{"id":"m2","at":1798230001,"from":"new","text":"Two","button":{"label":"Bad","url":"javascript:alert(1)"}}`,
			`{"id":"m3","at":1798230002,"from":"assistant","text":"Three","button":{"label":"Rules","url":"lxbox://rules:abcd"}}`,
			`{"id":"m4","at":1798230003,"from":"team","text":"Four","button":{"label":"Screen","url":"lxbox://settings"}}`),
		messagesOf(finished, "open", teamText("m5", "Fixed.")),
		messagesOf(deleted, "open", teamText("m6", "Nobody.")),
		messagesOf(p.serverID(busy), "open", teamText("m7", "Meanwhile.")),
	)
	if n := p.look(10 * time.Minute); n != 1 {
		t.Fatalf("asked %d times", n)
	}
	if !p.line(first).Unseen || p.line(first).Wrote != FromTeam && p.line(first).Wrote != FromAssistant || p.state(finished) != ChatOpen || p.line(deleted).ID != "" || !p.line(busy).Busy {
		t.Errorf("the list: %+v", p.c.Chats())
	}
	release()
	p.wait("the answer", func() bool { return p.answered(busy) })
	if v := p.c.View(); countText(v, "Meanwhile.") != 1 || lastText(v) != "Done." {
		t.Errorf("the busy one: %+v", v.Entries)
	}
	p.terms("after a message", 10*time.Minute) // the same ones come again
	p.start()
	p.look(longest)
	v := p.open(first)
	if countText(v, "Two") != 1 || countText(v, "Three") != 1 {
		t.Errorf("not once: %+v", v.Entries)
	}
	m := v.Entries[len(v.Entries)-4:]
	if m[0].Kind != EntryMessage || m[0].Button == nil || m[0].Button.URL != "https://example.com/x" || m[0].At.Unix() != 1798230000 ||
		m[1].From != FromTeam || m[1].Button != nil || m[2].From != FromAssistant || m[2].Button == nil || m[3].Button != nil {
		t.Errorf("the messages: %+v", m)
	}
	if countText(p.open(finished), "Fixed.") != 1 || countText(p.open(busy), "Meanwhile.") != 1 {
		t.Error("not once in the others")
	}
	p.open(first)
	p.c.MarkSeen()
	p.c.Close()
	if text := p.file(first); !strings.Contains(text, `"t":"message"`) || !strings.Contains(text, `"at":1798230000000`) ||
		!strings.Contains(text, `"button":{"label":"Update","url":"https://example.com/x"}`) || !strings.Contains(text, `"shown":["m1","m2","m3","m4"]`) ||
		strings.Contains(text, `"wrote"`) {
		t.Errorf("the file: %s", text)
	}
	if sent := p.server.everything(); strings.Contains(sent, "Meanwhile.") {
		t.Error("a message of the team was sent back")
	}
}

func (p *pollStand) file(id string) string {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.c.store.dir, chatFile(id)))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

func (p *pollStand) head(id string) string {
	p.t.Helper()
	if err := p.c.store.flush(); err != nil {
		p.t.Fatal(err)
	}
	head, _, _ := strings.Cut(p.file(id), `"saved"`)
	return head
}

// Who finishes a conversation and who opens it again.
func TestFinishChat(t *testing.T) {
	p := newPollStand(t)
	id := p.c.View().Chat
	server := p.serverID(id)
	calm := func() bool { p.c.mu.Lock(); defer p.c.mu.Unlock(); return !p.c.polling }

	// Without a network: at once here, the server learns of it at the next term,
	// after a restart too, although nothing is open.
	p.set(func() { p.lost = true })
	if !p.c.FinishChat(id) || p.state(id) != ChatFinished || p.c.FinishChat(id) {
		t.Fatalf("not finished: %+v", p.line(id))
	}
	p.wait("the failure", func() bool { return p.failures() == 1 && calm() })
	p.start()
	p.set(func() { p.lost = false })
	if p.state(id) != ChatFinished || p.look(10*time.Minute) != 1 || p.lastPoll() != fmt.Sprintf(`{"v":1,"finish":[{"conversation":%q,"seq":2}]}`, server) {
		t.Errorf("not told: %v %+v", p.polls, p.line(id))
	}
	if n := p.look(24 * time.Hour); n != 0 {
		t.Errorf("asked %d times when nothing is open", n)
	}

	// Written again before the server was told: it is not told at all.
	p.set(func() { p.lost = true })
	write := func(words string) {
		t.Helper()
		if !p.c.Send(words) {
			t.Fatal("not sent")
		}
		if p.state(id) != ChatOpen {
			t.Error("a message has not opened it")
		}
		p.wait("the answer", func() bool { return p.answered(id) })
	}
	write("one more")
	p.c.FinishChat(id)
	p.wait("the failure", func() bool { return p.failures() == 2 && calm() })
	write("and more")
	p.set(func() { p.lost = false })
	if p.look(10*time.Minute) != 1 || p.lastPoll() != `{"v":1}` {
		t.Errorf("the finish was not dropped: %v", p.polls)
	}

	// The word of the server; not a late one.
	p.says(messagesOf(server, "finished"))
	hold := make(chan struct{})
	p.set(func() { p.hold = hold })
	before := p.asked()
	go p.look(longest)
	p.wait("the request", func() bool { return p.asked() > before })
	write("meanwhile")
	p.set(func() { p.hold = nil })
	close(hold)
	p.wait("the late answer", calm)
	if p.state(id) != ChatOpen {
		t.Error("a late answer has finished the conversation")
	}
	p.look(longest)
	if p.state(id) != ChatFinished || !p.c.View().CanWrite {
		t.Errorf("the server has not finished it: %+v", p.line(id))
	}

	// The rating.
	write("rate")
	p.c.mu.Lock()
	p.c.now.add(&entry{kind: EntryRating})
	card := p.c.now.tail()
	p.c.mu.Unlock()
	for _, x := range []struct {
		good bool
		want ChatState
	}{{false, ChatOpen}, {true, ChatFinished}, {false, ChatOpen}} {
		if !p.c.Rate(card, x.good) || p.state(id) != x.want {
			t.Errorf("rated %v: %s", x.good, p.state(id))
		}
	}

	// A file of an older build has no state: the conversation goes on.
	p.c.Close()
	path := filepath.Join(p.c.store.dir, chatFile(id))
	if err := os.WriteFile(path, []byte(strings.Replace(p.file(id), `"state":"open",`, "", 1)), fileMode); err != nil {
		t.Fatal(err)
	}
	p.start()
	if p.state(id) != ChatOpen || p.look(longest) != 1 {
		t.Error("a conversation of an older build is not open")
	}

	p.set(func() { p.answer = `{"v":1,"error":{"code":"code_revoked","message":"Revoked."}}` })
	p.c.Send("the last")
	p.wait("the answer", func() bool { return p.answered(id) })
	p.look(longest)
	if v := p.c.View(); v.Active || !v.Closed {
		t.Errorf("a revoked code: %+v", v)
	}
	if n := p.look(longest); n != 0 {
		t.Errorf("asked %d times with the chat off", n)
	}
}

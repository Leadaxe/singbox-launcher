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
	p := quietPollStand(t)
	p.start()
	p.activate() // "hello" is answered: an open conversation
	return p
}

// quietPollStand — not started, the AI chat was never turned on.
func quietPollStand(t *testing.T) *pollStand {
	p := &pollStand{chatStand: newStand(t), now: time.Now().Round(0), online: true, answer: `{"v":1,"dialogs":[]}`}
	p.opts.Transport = p
	locked := func(f func()) { p.mu.Lock(); defer p.mu.Unlock(); f() }
	p.tune = func(c *Controller) {
		c.clock = func() (now time.Time) { locked(func() { now = p.now }); return now }
		c.sleeps = func() (yes bool) { locked(func() { yes = p.asleep }); return yes }
		c.network = func() (yes bool) { locked(func() { yes = p.online }); return yes }
		c.random = func(n int64) int64 { return n - 1 }
	}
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

// told — the server knows of the conversation finished or deleted just now. It is
// told of in a goroutine: a clock moved before it has started would count its
// request as one of the terms. After each of them, not after several: one goroutine
// may tell of all, and the others would still be on their way.
func (p *pollStand) told() {
	p.t.Helper()
	p.wait("the server is told", func() bool {
		p.c.mu.Lock()
		defer p.c.mu.Unlock()
		_, _, finish := p.c.toAsk()
		return len(finish) == 0 && !p.c.polling
	})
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
	p.told()
	for _, x := range p.c.Chats() {
		p.c.DeleteChat(x.ID)
	}
	p.told() // the other one was not finished
	p.c.mu.Lock()
	p.c.device.Poll.Rest = 3 * 3600
	p.c.mu.Unlock()
	p.terms("nothing is going on", 3*time.Hour)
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
	p.told()
	p.c.FinishChat(finished)
	p.told()
	if strings.Contains(p.head(finished), `"finish"`) {
		t.Error("the server is told, and the file says it is not")
	}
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
		!strings.Contains(text, `"button":{"label":"Update","url":"https://example.com/x"}`) ||
		strings.Contains(text, `"wrote"`) {
		t.Errorf("the file: %s", text)
	}
	// A build before kept the numbers in the files: they are moved, nothing comes
	// again.
	device := filepath.Join(p.c.store.dir, deviceFileName)
	data, err := os.ReadFile(device)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := unmarshalNumbers(data, &state); err != nil || len(state["shown"].([]any)) != 7 {
		t.Fatalf("the numbers: %v %v", err, state["shown"])
	}
	delete(state, "shown")
	path := filepath.Join(p.c.store.dir, chatFile(first))
	old := strings.Replace(p.file(first), `"v":1,`, `"v":1,"shown":["m1","m2","m3","m4"],`, 1)
	for name, data := range map[string][]byte{device: marshalText(state), path: []byte(old)} {
		if err := os.WriteFile(name, data, fileMode); err != nil {
			t.Fatal(err)
		}
	}
	p.start()
	p.c.mu.Lock()
	moved := len(p.c.device.Shown)
	p.c.mu.Unlock()
	p.c.DeleteChat(first)
	p.told()
	n := len(p.c.Chats())
	if p.look(24 * time.Hour); moved != 4 || len(p.c.Chats()) != n || strings.Contains(p.file(busy), `"shown"`) {
		t.Errorf("after an update: %d moved, %+v", moved, p.c.Chats())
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
	if p.state(id) != ChatFinished || p.look(restFloor-time.Second) != 0 || p.look(time.Second) != 1 || p.lastPoll() != fmt.Sprintf(`{"v":1,"finish":[{"conversation":%q,"seq":2}]}`, server) {
		t.Errorf("not told: %v %+v", p.polls, p.line(id))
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

// Nothing is going on: once after the start and once a day of work, never sooner
// than in two hours; a lost request is repeated once, two minutes after the VPN
// of this computer is connected.
func TestPollAtRest(t *testing.T) {
	p := newPollStand(t)
	vpn := true
	p.opts.Host.VPNOn = func() (on bool) { p.set(func() { on = vpn }); return on }
	id := p.c.View().Chat
	p.set(func() { p.answer = `{"v":1,"dialogs":[],"next_s":[600,1800,7200],"rest_s":86400,"spread_s":900}` })
	p.c.FinishChat(id)
	calm := func() bool { p.c.mu.Lock(); defer p.c.mu.Unlock(); return !p.c.polling }
	p.wait("the server is told", func() bool { return p.asked() == 1 && calm() })
	day, min := 24*time.Hour, time.Minute
	p.terms("a day of work", day, day)

	// A start: not sooner than in two hours after the last one, then once.
	p.start()
	if n := p.look(restFloor - time.Second); n != 0 {
		t.Errorf("asked %d times before two hours", n)
	}
	p.start()
	if n := p.look(time.Second) + p.look(3*time.Hour); n != 1 {
		t.Errorf("asked %d times after a start", n)
	}

	attempts := func(f func()) int {
		before := p.asked() + p.failures()
		f()
		return p.asked() + p.failures() - before
	}
	connect := func() { p.c.VPNConnected() }
	// Lost at the start: one more after the VPN, no matter what comes of it.
	for _, again := range []bool{true, false} {
		p.look(day)
		p.set(func() { p.lost = true })
		p.start()
		if n := attempts(func() { p.look(restFloor); p.look(5 * min) }); n != 1 {
			t.Errorf("%d attempts at the start", n)
		}
		connect()
		p.set(func() { p.lost = again; vpn = false })
		if n := attempts(func() { p.look(2*min - time.Second); p.look(min) }); n != 0 {
			t.Errorf("%d attempts too soon or without the VPN", n)
		}
		p.set(func() { vpn = true })
		if n := attempts(func() { p.look(min); p.look(5 * min); connect(); p.look(5 * min) }); n != 1 {
			t.Errorf("%d attempts after the VPN", n)
		}
		p.start()
		if n := attempts(func() { connect(); p.look(90 * min) }); n != 0 {
			t.Errorf("%d attempts within two hours after a start", n)
		}
		p.set(func() { p.lost = false })
	}

	// No network at the start; the VPN comes up while the request is on its way.
	p.look(day)
	p.set(func() { p.online = false })
	p.start()
	if n := attempts(func() { p.look(restFloor); p.set(func() { p.online = true }); p.look(5 * min) }); n != 0 {
		t.Errorf("%d attempts without a network", n)
	}
	connect()
	if n := attempts(func() { p.look(2 * min) }); n != 1 {
		t.Errorf("%d attempts after the network and the VPN", n)
	}
	p.set(func() { p.lost = true })
	p.start()
	if n := attempts(func() { p.set(func() { p.now = p.now.Add(restFloor) }); connect(); p.c.askNews(false); p.look(2 * min) }); n != 2 {
		t.Errorf("%d attempts around the VPN", n)
	}
	p.set(func() { p.lost = false })

	// A message begins the short terms again.
	p.c.Send("again")
	p.wait("the answer", func() bool { return p.answered(id) })
	p.terms("after a message", 10*min, 30*min)

	// Deleted conversations change nothing, the chat that is off does.
	p.c.DeleteChat(id)
	p.told()
	p.look(day)
	p.start()
	if n := p.look(restFloor); n != 1 {
		t.Errorf("without conversations asked %d times", n)
	}
	p.c.TurnOff()
	if n := p.look(day); n != 0 {
		t.Errorf("asked %d times with the chat off", n)
	}
}

// A message into a finished conversation leaves it finished; one into a
// conversation that is not here goes to the L×Box chat, once. A conversation a
// build before has begun for such a message goes on.
func TestLetters(t *testing.T) {
	p := newPollStand(t)
	finished := p.c.View().Chat
	lost := p.ask("lost", said("Yes."))
	p.wait("the answer", func() bool { return p.answered(lost) })
	for _, id := range []string{finished, lost} {
		p.c.FinishChat(id)
		p.told()
	}
	lostNumber := p.serverID(lost)
	p.says(messagesOf(p.serverID(finished), "finished", teamText("m1", "Fixed.")),
		messagesOf(p.serverID(lost), "finished", teamText("m2", "Read already.")), messagesOf("c_other", "open"))
	p.look(24 * time.Hour)
	if x := p.line(finished); x.State != ChatFinished || !x.Unseen || x.Wrote != FromTeam || len(p.c.Chats()) != 2 {
		t.Errorf("the finished one: %+v", p.c.Chats())
	}

	// Deleted with what was read: it does not come back.
	p.c.DeleteChat(lost)
	p.start()
	p.look(24 * time.Hour)
	if len(p.c.Chats()) != 1 {
		t.Fatalf("a deleted conversation is back: %+v", p.c.Chats())
	}

	// A new message about it does, with the ones after it.
	started := time.Date(2026, 12, 21, 12, 0, 0, 0, time.Local)
	letter := func(messages ...string) {
		p.says(strings.TrimSuffix(messagesOf(lostNumber, "finished", append([]string{teamText("m2", "Read already.")}, messages...)...), "}") +
			fmt.Sprintf(`,"about":"lost","started":%d}`, started.Unix()))
		if p.look(24*time.Hour) != 1 {
			t.Error("not asked")
		}
	}
	first, second := teamText("m3", "**Found** it, see https://news.example/x and update the launcher."), teamText("m4", "One more.")
	p.c.SeeLxBox()
	letter(first)
	letter(first, second)
	p.start()
	letter(first, second)
	v := p.c.LxBox()
	if len(p.c.Chats()) != 1 || len(v.Lines) != 2 || !v.Unseen || !p.c.Unseen() || v.Last != "One more." || v.Agreed {
		t.Fatalf("the letters: %+v %+v", v, p.c.Chats())
	}
	if l := v.Lines[0]; l.Kind != LineTeam || !l.Letter || l.Started == nil || !l.Started.Equal(started) || l.About != "lost" || !l.New {
		t.Errorf("the letter: %+v", l)
	}
	if sent := p.server.everything(); strings.Contains(sent, "One more.") {
		t.Error("a message of the team was sent back")
	}

	// Of a build before.
	var old map[string]any
	if err := unmarshalNumbers([]byte(p.file(finished)), &old); err != nil {
		t.Fatal(err)
	}
	head := old["head"].(map[string]any)
	head["conversation"], head["letter_of"], head["questions"], head["seq"], head["title"] = "c_before", lostNumber, 0, 0, "Before"
	delete(head, "finish")
	old["conversation"], old["seq"] = "c_before", 1
	old["entries"] = []any{map[string]any{"t": "message", "id": "m0", "from": "team", "text": "Before.", "at": started.UnixMilli(),
		"letter": map[string]any{"conversation": lostNumber, "started": started.UnixMilli(), "about": "lost"}}}
	delete(old, "head") // it goes first
	before := `{"head":` + string(marshalText(head)) + "," + string(marshalText(old))[1:]
	if err := os.WriteFile(filepath.Join(p.c.store.dir, chatFile("c_before")), []byte(before), fileMode); err != nil {
		t.Fatal(err)
	}
	p.start()
	letter(first, second, teamText("m5", "The third."))
	if x := p.line("c_before"); x.Title != "Before" || x.CanFinish || len(p.c.Chats()) != 2 || len(p.c.LxBox().Lines) != 3 {
		t.Fatalf("of a build before: %+v", p.c.Chats())
	}
	if v := p.open("c_before"); !v.CanWrite || !v.Entries[0].Letter || v.Entries[0].About != "lost" {
		t.Errorf("its message: %+v", v.Entries)
	}
	p.c.Send("Thanks")
	p.wait("the answer", func() bool { return p.answered("c_before") })
	step := p.server.steps("Thanks")[0]
	if step.Seq != 1 || step.Conversation != "c_before" || step.ReplyTo != "m0" {
		t.Errorf("the step: %+v", step)
	}
	p.c.Send("And more")
	p.wait("the answer", func() bool { return p.answered("c_before") })
	if step := p.server.steps("And more")[0]; step.Seq != 2 || step.ReplyTo != "" || !p.line("c_before").CanFinish {
		t.Errorf("the next step: %+v", step)
	}
}

// A conversation that leaves this computer is finished on the server, at once or
// with the next poll, a restart included.
func TestGoneIsFinished(t *testing.T) {
	p := newPollStand(t)
	hello := p.c.View().Chat
	calm := func() bool { p.c.mu.Lock(); defer p.c.mu.Unlock(); return !p.c.polling }
	finishes := func(list ...string) string {
		for i, id := range list {
			list[i] = fmt.Sprintf(`{"conversation":%q,"seq":1}`, id)
		}
		return `{"v":1,"finish":[` + strings.Join(list, ",") + `]}`
	}
	one, two := "", ""
	for _, id := range []*string{&one, &two} {
		chat := p.ask("more "+fmt.Sprint(len(p.c.Chats())), said("Yes."))
		p.wait("the answer", func() bool { return p.answered(chat) })
		*id = chat
	}
	numberOne, numberTwo := p.serverID(one), p.serverID(two)
	p.c.DeleteChat(one)
	p.wait("the finish", func() bool { return p.asked() == 1 && calm() })
	if p.lastPoll() != finishes(numberOne) {
		t.Errorf("deleted: %s", p.lastPoll())
	}
	// Asleep and without a connection.
	p.start()
	p.set(func() { p.lost = true })
	p.open(hello)
	p.start()
	p.c.DeleteChat(two)
	p.wait("the failure", func() bool { return p.failures() == 1 && calm() })
	p.start()
	p.set(func() { p.lost = false })
	if p.look(3*time.Hour) != 1 || p.lastPoll() != finishes(numberTwo) || p.look(3*time.Hour) != 1 || p.lastPoll() != `{"v":1}` {
		t.Errorf("later: %v", p.polls)
	}

	// Finished already: there is nothing to tell. A greeting alone too.
	p.c.FinishChat(hello)
	p.wait("the finish", func() bool { return strings.Contains(p.lastPoll(), "finish") && calm() })
	n := p.asked()
	p.c.DeleteChat(hello)
	time.Sleep(20 * time.Millisecond)
	if p.asked() != n || !calm() {
		t.Errorf("a finished one: %s", p.lastPoll())
	}

	// Pushed out by the fifty-first.
	var oldest string
	for i := 0; i <= maxChats; i++ {
		chat := p.ask(fmt.Sprintf("number %d", i), said("Yes."))
		p.wait("the answer", func() bool { return p.answered(chat) })
		if i == 0 {
			oldest = p.serverID(chat)
		}
	}
	p.wait("the finish", func() bool { return p.asked() == n+1 && calm() })
	if p.lastPoll() != finishes(oldest) {
		t.Errorf("pushed out: %s", p.lastPoll())
	}

	// No access and nothing there: nothing is erased, the next one in a day.
	p.set(func() { p.answer = refusal(errCodeRequired) })
	p.look(3 * time.Hour)
	if v := p.c.View(); !v.Active || v.Closed || len(p.c.Chats()) != maxChats || !v.CanWrite {
		t.Errorf("code_required: %+v", v)
	}
	p.start()
	p.terms("after code_required", 24*time.Hour, 24*time.Hour)
}

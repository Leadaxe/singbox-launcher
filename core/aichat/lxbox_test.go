package aichat

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/debuglog"
)

// lxBoxStand — a stand whose server takes the messages to L×Box.
type lxBoxStand struct {
	*pollStand
	answers []string // of /v1/author, the last one stays
	author  []string // what came there
	keys    []string // with what key, all the requests to the server
	cut     bool     // no connection to /v1/author
}

func newLxBoxStand(t *testing.T) *lxBoxStand {
	l := &lxBoxStand{pollStand: quietPollStand(t), answers: []string{`{"v":1,"ok":true}`}}
	l.opts.Transport = l
	l.start()
	return l
}

func (l *lxBoxStand) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodPost {
		return l.pollStand.RoundTrip(r)
	}
	if r.URL.Path != pathAuthor {
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			l.set(func() { l.keys = append(l.keys, r.Header.Get("Authorization")) })
			return l.pollStand.RoundTrip(r)
		}
		return nil, errors.New("no relay")
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.author, l.keys = append(l.author, string(data)), append(l.keys, r.Header.Get("Authorization")); l.cut {
		return nil, errors.New("no connection")
	}
	answer := l.answers[0]
	if len(l.answers) > 1 {
		l.answers = l.answers[1:]
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

func (l *lxBoxStand) script(answers ...string) { l.set(func() { l.answers = answers }) }

func (l *lxBoxStand) came() (list []string) {
	l.set(func() { list = append(list, l.author...) })
	return list
}

func (l *lxBoxStand) lastKey() (key string) {
	l.set(func() { key = strings.TrimPrefix(l.keys[len(l.keys)-1], "Bearer ") })
	return key
}

func (l *lxBoxStand) token() string {
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	return l.c.device.Token
}

func (l *lxBoxStand) calm() {
	l.t.Helper()
	l.wait("the end of the sending", func() bool { return !l.c.LxBox().Sending })
}

// tell writes a message and waits for its fate.
func (l *lxBoxStand) tell(text string) LxBoxLine {
	l.t.Helper()
	n := len(l.came())
	if !l.c.WriteLetter(text) {
		l.t.Fatalf("%q is not taken", text)
	}
	l.wait("the request", func() bool { return len(l.came()) > n })
	l.calm()
	lines := l.c.LxBox().Lines
	return lines[len(lines)-1]
}

func (l *lxBoxStand) everyFile() string {
	l.t.Helper()
	if err := l.c.store.flush(); err != nil {
		l.t.Fatal(err)
	}
	var all strings.Builder
	err := filepath.Walk(l.c.store.dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		all.Write(data)
		return err
	})
	if err != nil {
		l.t.Fatal(err)
	}
	return all.String()
}

type sentLetter struct {
	ID, Text      string
	Check, Forget bool
	App           struct{ Version, Platform, Locale string }
}

func readLetter(t *testing.T, raw string) (m sentLetter) {
	t.Helper()
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Nothing goes to the server before the consent but the question whether one may
// write, and that without the key.
func TestLettersNeedConsent(t *testing.T) {
	l := newLxBoxStand(t)
	l.c.OpenLxBox()
	l.c.SeeLxBox()
	l.look(48 * time.Hour)
	if l.c.WriteLetter("Hello") || len(l.came())+l.asked() != 0 || l.token() != "" {
		t.Fatalf("without the consent: %v", l.came())
	}

	l.script(`{"v":1,"accepts":false,"why":"off"}`)
	if l.c.MayWrite() || l.c.LxBox().Closed != LettersOff || l.lastKey() != "" {
		t.Errorf("closed: %+v, the key %q", l.c.LxBox(), l.lastKey())
	}
	if l.c.OpenLxBox(); l.c.LxBox().Closed != "" || len(l.came()) != 1 {
		t.Errorf("opened again: %+v %v", l.c.LxBox(), l.came())
	}
	l.script(`{"v":1,"accepts":true}`)
	if !l.c.MayWrite() || l.c.LxBox().Agreed {
		t.Error("open, but not taken")
	}
	// No answer — a refusal will come to the message.
	l.set(func() { l.cut = true })
	if !l.c.MayWrite() {
		t.Error("closed without a connection")
	}
	l.set(func() { l.cut = false })
	n := len(l.came())
	l.c.AgreeToWrite()
	if len(l.came()) != n || l.token() != "" || strings.Contains(l.everyFile(), `"wrote":true`) {
		t.Error("the consent alone was sent")
	}
	if l.c.WriteLetter(strings.Repeat("ы", MaxLetter+1)) || l.c.WriteLetter(" \n") {
		t.Error("too long or empty, and taken")
	}
	l.script(`{"v":1,"ok":true}`)
	line := l.tell(strings.Repeat("ы", MaxLetter))
	m := readLetter(t, l.came()[len(l.came())-1])
	if !line.Sent || m.ID != line.ID || !strings.HasPrefix(m.ID, "a_") || m.App.Platform != platformName() || m.App.Platform == "" || m.App.Locale != "en" ||
		l.token() == "" || l.lastKey() != l.token() {
		t.Errorf("the first message: %+v %+v", line, m)
	}
}

// A message that did not get through goes again with the same number and key, after
// a restart too; of a rewritten one nothing is left of what was typed.
func TestLetterIsSentOnce(t *testing.T) {
	var mu sync.Mutex
	var journal []string
	debuglog.SetInternalLogSink(func(_ debuglog.Level, line string) {
		mu.Lock()
		defer mu.Unlock()
		journal = append(journal, line)
	})
	defer debuglog.SetInternalLogSink(nil)
	l := newLxBoxStand(t)
	l.c.AgreeToWrite()
	const typed = "you are all fools, the list does not open"
	l.set(func() { l.cut = true })
	if line := l.tell(typed); line.Sent || !line.CanRetry || line.Error != "" {
		t.Fatalf("lost: %+v", line)
	}
	key := l.token()
	l.start()
	if line := l.c.LxBox().Lines[0]; line.Sent || line.Sending || !line.CanRetry || line.Text != typed {
		t.Fatalf("after a restart: %+v", line)
	}
	l.set(func() { l.cut = false })
	l.script(`{"v":1,"ok":true,"rewritten":true,"text":"Hello! The list does not open.","note":"I had to rewrite it.","new_field":[1]}`)
	n := len(l.came())
	if !l.c.RetryLetters() {
		t.Fatal("nothing to repeat")
	}
	l.wait("the request", func() bool { return len(l.came()) > n })
	l.calm()
	came := l.came()
	line := l.c.LxBox().Lines[0]
	if !line.Sent || line.Text != "Hello! The list does not open." || line.Note != "I had to rewrite it." || l.c.RetryLetters() {
		t.Errorf("rewritten: %+v", line)
	}
	if readLetter(t, came[0]).ID != readLetter(t, came[len(came)-1]).ID || l.token() != key || l.lastKey() != key {
		t.Error("the repeat is another message")
	}
	mu.Lock()
	written := strings.Join(journal, "\n")
	mu.Unlock()
	if strings.Contains(l.everyFile(), "fools") || strings.Contains(written, "fools") || written == "" || l.c.LetterDraft() != "" {
		t.Error("what was typed is left")
	}

	// Refusals: the words of the server; one that will never be taken does not hold
	// the next.
	refuse := func(code string) string {
		return `{"v":1,"error":{"code":"` + code + `","message":"In words.","retry_at":1}}`
	}
	l.script(refuse(errRateLimited))
	if line := l.tell("two"); line.Sent || line.Error != "In words." || !line.CanRetry {
		t.Errorf("a limit: %+v", line)
	}
	l.script(refuse(errBadRequest), `{"v":1,"ok":true}`)
	if line := l.tell("three"); !line.Sent || l.c.LxBox().Lines[1].Sent {
		t.Errorf("behind a refused one: %+v", l.c.LxBox().Lines)
	}
	for code, closed := range map[string]LettersClosed{errFeedbackOff: LettersOff, errAuthorBlocked: LettersMuted} {
		l.script(refuse(code))
		if line := l.tell("four"); line.Sent || line.CanRetry || l.c.LxBox().Closed != closed || l.c.WriteLetter("five") {
			t.Errorf("%s: %+v", code, l.c.LxBox())
		}
		// Answers come all the same, and the poll opens the field again.
		l.set(func() { l.answer = `{"v":1,"dialogs":[],"author":{"open":true,"accepts":true}}` })
		l.look(10 * time.Minute)
		if v := l.c.LxBox(); v.Closed != "" || !v.Lines[len(v.Lines)-1].CanRetry {
			t.Errorf("%s, open again: %+v", code, v)
		}
	}
}

// The answers come with the common poll, each once; when nothing is awaited, the
// computer that has written asks at the start and once a day, without the AI chat
// too.
func TestAnswersOfLxBox(t *testing.T) {
	l := newLxBoxStand(t)
	l.c.AgreeToWrite()
	l.tell("Hello")
	min, day := time.Minute, 24*time.Hour
	author := func(open string, messages ...string) string {
		return `{"v":1,"chat":"code_required","dialogs":[],"author":{"open":` + open + `,"messages":[` + strings.Join(messages, ",") + `],"new":1}}`
	}
	l.set(func() { l.answer = author("true") })
	l.terms("after a message", 10*min, 30*min)
	first := `{"id":"m_1","at":1798250000,"from":"team","text":"Thanks, **noted**.","button":{"label":"Look","url":"https://example.com/x"}}`
	l.set(func() { l.answer = author("true", first) })
	l.look(longest)
	v := l.c.LxBox()
	if len(v.Lines) != 2 || !v.Unseen || !l.c.Unseen() || v.Last != "Thanks, noted." || v.Lines[1].At.Unix() != 1798250000 || len(v.Lines[1].Buttons) != 1 || l.c.View().Active {
		t.Fatalf("the answer: %+v", v)
	}
	l.terms("after the answer", 10*min) // it comes again
	l.c.SeeLxBox()
	l.start()
	l.set(func() { l.answer = author("false", first) })
	l.look(longest)
	if v := l.c.LxBox(); len(v.Lines) != 2 || v.Unseen || l.c.Unseen() {
		t.Errorf("not once: %+v", v)
	}
	l.terms("nothing is awaited", day)
	l.start()
	if n := l.look(restFloor-time.Second) + l.look(time.Second) + l.look(3*time.Hour); n != 1 {
		t.Errorf("asked %d times after a start", n)
	}
	// People of L×Box write first, to a closed one too.
	l.set(func() {
		l.answer = `{"v":1,"dialogs":[],"author":{"open":true,"accepts":false,"why":"muted","messages":[` + first + `,{"id":"m_2","text":"Fixed."}]}}`
	})
	l.look(day)
	if v := l.c.LxBox(); len(v.Lines) != 3 || !v.Unseen || v.Closed != LettersMuted {
		t.Errorf("written first: %+v", v)
	}
	// The server has erased everything.
	l.set(func() { l.answer = refusal(errCodeRequired) })
	l.look(10 * min)
	l.terms("nothing on the server", day)
	if v := l.c.LxBox(); len(v.Lines) != 3 || l.token() == "" {
		t.Errorf("erased here too: %+v", v)
	}
}

// What one poll brings stands by the time it was written, whatever part of the
// answer it came in; the lines before it stay where they are.
func TestLettersOfOnePoll(t *testing.T) {
	l := newLxBoxStand(t)
	l.c.AgreeToWrite()
	l.tell("Hello")
	message := func(id string, at int) string {
		return `{"id":"` + id + `","text":"` + id + `","at":` + strconv.Itoa(at) + `}`
	}
	poll := func(dialog, author string) {
		l.set(func() {
			l.answer = `{"v":1,"dialogs":[{"conversation":"c_gone","state":"open","started":1798230000,"about":"lost","messages":[` + dialog +
				`]}],"author":{"open":true,"messages":[` + author + `]}}`
		})
		l.look(longest)
	}
	order := func(want string) {
		t.Helper()
		var ids []string
		for _, x := range l.c.LxBox().Lines {
			if x.Kind == LineTeam {
				ids = append(ids, x.ID)
				if x.Letter != strings.HasPrefix(x.ID, "d") {
					t.Errorf("%s: about %q", x.ID, x.About)
				}
			}
		}
		if got := strings.Join(ids, " "); got != want {
			t.Errorf("the order: %s, not %s", got, want)
		}
	}
	poll(message("d3", 1798239761)+","+message("d1", 1798239740), message("a2", 1798239751))
	order("d1 a2 d3")
	l.start()
	order("d1 a2 d3")
	// Written before those, it came after them.
	poll(message("d0", 1798239700), message("a4", 1798239800)+","+message("a2", 1798239751))
	order("d1 a2 d3 d0 a4")
}

// One key for both chats: it lives while either needs it.
func TestOneKeyForBothChats(t *testing.T) {
	l := newLxBoxStand(t)
	l.activate()
	key := l.token()
	l.look(0)
	if !l.c.TurnOff() || l.token() != "" {
		t.Fatal("the key is kept by one who has not written")
	}

	// Written first, the AI chat turned on later.
	l.c.AgreeToWrite()
	l.tell("Hello")
	if l.token() == "" || l.token() == key {
		t.Fatal("the key")
	}
	key = l.token()
	l.activate()
	if l.token() != key || l.lastKey() != key {
		t.Error("the AI chat has taken another key")
	}
	l.c.mu.Lock()
	shown := append([]string{}, l.c.device.Shown...)
	l.c.device.Shown = append(shown, "m_seen")
	l.c.mu.Unlock()
	if !l.c.TurnOff() || l.token() != key || l.lastKey() != key || len(l.c.Chats()) != 0 || len(l.c.LxBox().Lines) != 1 {
		t.Errorf("turned off: %+v", l.c.LxBox())
	}
	l.start()
	l.set(func() {
		l.answer = `{"v":1,"dialogs":[],"author":{"open":false,"messages":[{"id":"m_seen","text":"Old"},{"id":"m_new","text":"New"}]}}`
	})
	if l.look(24 * time.Hour); len(l.c.LxBox().Lines) != 2 || l.lastKey() != key {
		t.Errorf("with the AI chat off: %+v", l.c.LxBox())
	}
	l.activate()
	if l.token() != key {
		t.Error("turned on again with another key")
	}

	// The code is revoked.
	l.server.script("more", refusal(errCodeRevoked))
	l.c.Send("more")
	l.wait("the refusal", func() bool { return !l.c.View().Active })
	l.set(func() {
		l.answer = `{"v":1,"chat":"code_revoked","dialogs":[],"author":{"open":true,"messages":[{"id":"m_3","text":"Still here"}]}}`
	})
	if l.look(24 * time.Hour); l.token() != key || len(l.c.LxBox().Lines) != 3 {
		t.Errorf("with a revoked code: %+v", l.c.LxBox())
	}
	l.c.EnterAnotherCode()
	l.activate()
	if l.token() != key {
		t.Error("another code — another key")
	}

	// Stopped: without a connection nothing changes.
	l.set(func() { l.cut = true })
	if l.c.StopLetters() || !l.c.LxBox().Agreed {
		t.Error("stopped without a connection")
	}
	l.set(func() { l.cut = false })
	l.script(`{"v":1,"ok":true}`)
	if !l.c.StopLetters() || !readLetter(t, l.came()[len(l.came())-1]).Forget || l.token() != key || l.c.LxBox().Agreed || len(l.c.LxBox().Lines) != 3 {
		t.Errorf("stopped: %+v", l.c.LxBox())
	}
	if l.c.WriteLetter("again") {
		t.Error("written without a new consent")
	}
	if !l.c.TurnOff() || l.token() != "" {
		t.Error("nobody needs the key, and it is kept")
	}
	l.c.AgreeToWrite()
	l.tell("Once more")
	if l.token() == key || !l.c.StopLetters() || l.token() != "" || len(l.c.LxBox().Lines) != 4 {
		t.Errorf("stopped with the AI chat off: %+v", l.c.LxBox())
	}
	n := l.asked()
	if l.look(48 * time.Hour); l.asked() != n {
		t.Error("asked after the end")
	}
}

// The files outlive the AI chat, and what a later build has written stays in them.
func TestLxBoxFiles(t *testing.T) {
	l := newLxBoxStand(t)
	l.c.Close()
	path := filepath.Join(l.c.store.dir, chatFile(authorKey))
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		t.Fatal(err)
	}
	const later = `{"head":{"kind":"author","last":1},"agreed":true,"later":{"a":1},"entries":[
		{"t":"poll","id":"x","text":"?","at":1700000000000},
		{"t":"user","id":"a_1","text":"Hello","at":1700000000001,"sent":true,"mood":"good"},
		{"t":"message","id":"m_1","text":"Hi","at":1700000000002,"from":"team","new":true}]}`
	if err := os.WriteFile(path, []byte(later), fileMode); err != nil {
		t.Fatal(err)
	}
	l.start()
	if v := l.c.LxBox(); len(v.Lines) != 2 || len(l.c.Chats()) != 0 || !v.Unseen {
		t.Fatalf("read: %+v", v)
	}
	l.activate()
	l.c.SeeLxBox()
	if !l.c.TurnOff() {
		t.Fatal("not turned off")
	}
	l.c.Close()
	text := l.file(authorKey)
	for _, want := range []string{`{"head":{"kind":"author"`, `"later":{"a":1}`, `"t":"poll"`, `"mood":"good"`, `"Hello"`} {
		if !strings.Contains(text, want) {
			t.Errorf("%s is lost: %s", want, text)
		}
	}
	if strings.Contains(text, `"new":true`) {
		t.Error("read, and still new")
	}
}

// The news come one by one after their hours of the VPN; the server is not asked.
func TestNews(t *testing.T) {
	l := newLxBoxStand(t)
	feed, broken, asked := "", false, 0
	l.opts.Host.VPNOn = func() bool { return true }
	hours := func(n float64) (came []string) {
		seen := map[string]bool{}
		for _, x := range l.c.LxBox().Lines {
			seen[x.ID] = true
		}
		for i := 0; i < int(n*60); i++ {
			l.set(func() { l.now = l.now.Add(time.Minute) })
			l.c.newsTick()
		}
		for _, x := range l.c.LxBox().Lines {
			if !seen[x.ID] {
				came = append(came, x.ID)
			}
		}
		return came
	}
	// The check for updates does not work here: the copy of the build.
	l.start()
	if got := hours(2.9); len(got) != 0 {
		t.Errorf("too soon: %v", got)
	}
	if got := hours(0.3); len(got) != 1 || got[0] != "001-welcome-guide" || !l.c.Unseen() || l.c.LxBox().Lines[0].Title == "" {
		t.Fatalf("the first: %v", got)
	}
	if got := hours(20); len(got) != 0 {
		t.Errorf("behind an unread one: %v", got)
	}
	l.c.SeeLxBox()
	l.start()
	if got := hours(11.5); len(got) != 0 || l.c.Unseen() {
		t.Errorf("the second too soon: %v", got)
	}
	if got := hours(1); len(got) != 1 || got[0] != "002-telegram" {
		t.Errorf("the second: %v", got)
	}
	for _, x := range l.c.LxBox().Lines {
		for _, b := range x.Buttons {
			if !strings.HasPrefix(b.URL, "https://") {
				t.Errorf("a button of the build: %+v", b)
			}
		}
	}
	l.c.SeeLxBox()

	// GitHub: a file without records for the launcher changes nothing.
	l.opts.Host.News = func() (data []byte, err error) {
		l.set(func() {
			asked++
			if broken {
				err = errors.New("no connection")
			}
			data = []byte(feed)
		})
		return data, err
	}
	fetched := func(want int) {
		l.t.Helper()
		l.wait("the feed", func() bool {
			l.c.mu.Lock()
			defer l.c.mu.Unlock()
			n := 0
			l.set(func() { n = asked })
			return n == want && !l.c.news.fetching
		})
	}
	ofPhone := `{"id":"100","since_version":"2.0.0","i18n":{"en":{"title":"Phone","message":"Text"}}}`
	feed = `{"messages":[` + ofPhone + `]}`
	l.start()
	hours(0.1)
	fetched(1)
	if n := len(l.c.LxBox().Lines); n != 2 {
		t.Errorf("a feed of a phone: %d lines", n)
	}
	// Lost, once more after the VPN; then a record for the launcher.
	broken = true
	l.start()
	hours(0.1)
	fetched(2)
	hours(1)
	l.set(func() {
		broken = false
		feed = `{"new":1,"messages":[7,` + ofPhone + `,
			{"id":"101","skip":true,"launcher":{"since_version":"999.0.0","min_active_hours":0,"i18n":{"en":{"title":"Later","message":"Text"}}}},
			{"id":"102","skip":true,"mood":1,"launcher":{"since_version":"1.0.0","min_active_hours":1,"min_session_minutes":5,"i18n":{"en":{"title":"New","message":"Text @appVersion",
				"links":[{"label":"Here","url":"@repoLink"},{"label":"Screen","url":"lxbox://route:dns"}]}}}}]}`
	})
	l.opts.Host.Version = "2.0.0"
	l.c.VPNConnected()
	hours(0.1)
	fetched(3)
	l.opts.Host.News = nil // the last one is kept
	l.start()
	if got := hours(1.2); len(got) != 1 || got[0] != "102" {
		t.Fatalf("for the launcher: %v", got)
	}
	lines := l.c.LxBox().Lines
	if x := lines[len(lines)-1]; x.Title != "New" || x.Text != "Text 2.0.0" || len(x.Buttons) != 1 || x.Buttons[0].URL != "https://github.com/Leadaxe/singbox-launcher" {
		t.Errorf("the message: %+v", x)
	}
	if len(l.came())+l.asked() != 0 || l.token() != "" {
		t.Error("the news went to the server")
	}
}

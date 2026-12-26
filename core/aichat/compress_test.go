package aichat

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const compressedAnswer = `{"v":1,"done":true,"items":[],"compressed":{"done":true,"was":61000,"now":2400}}`

func refusal(code string) string { return `{"v":1,"error":{"code":"` + code + `","message":"No."}}` }

func (p *pollStand) kinds(v View) string {
	var out []string
	for _, e := range v.Entries {
		if e.Kind == EntryNotice {
			out = append(out, string(e.Notice))
		} else {
			out = append(out, string(e.Kind))
		}
	}
	return strings.Join(out, " ")
}

func (p *pollStand) lastKinds(id string) (string, int) {
	step := p.server.steps(id)
	last := step[len(step)-1]
	var kinds []string
	for _, e := range last.Events {
		kinds = append(kinds, e.kind())
	}
	return strings.Join(kinds, " "), last.Seq
}

// A conversation is compressed as a step of its own: whatever comes of it, the
// words stay and the conversation goes on.
func TestCompressChat(t *testing.T) {
	p := newPollStand(t)
	talk := func(words string, answers ...string) string {
		t.Helper()
		id := p.ask(words, append([]string{said("One.")}, answers...)...)
		p.wait("the answer", func() bool { return p.answered(id) })
		if why := p.c.CompressChat(id); why != CompressShort || p.line(id).CompressBlock != CompressShort {
			t.Fatalf("a short one: %q", why)
		}
		p.c.Send("more")
		p.wait("the second answer", func() bool { return p.answered(id) })
		return id
	}
	// The second question takes its words from the script of "more".
	more := func(answers ...string) { p.server.script("more", append([]string{said("Two.")}, answers...)...) }

	// Done while another conversation is on the screen; a message written
	// meanwhile goes after it.
	more(compressedAnswer, said("Three."))
	id := talk("good")
	release := p.server.hold("more")
	if why := p.c.CompressChat(id); why != "" {
		t.Fatalf("blocked: %q", why)
	}
	p.wait("the request", func() bool { return p.line(id).Compressing })
	if p.c.CompressChat(id) != CompressBusy || !p.c.View().CanStop || p.c.View().CanWrite || p.c.Send("no") {
		t.Errorf("at work: %+v", p.line(id))
	}
	p.c.MarkSeen()
	p.c.NewConversation()
	release()
	p.wait("the end", func() bool { return p.answered(id) && !p.line(id).Busy })
	if p.line(id).Unseen || p.line(id).Compressing {
		t.Errorf("the list: %+v", p.line(id))
	}
	p.start()
	v := p.open(id)
	if got := p.kinds(v); got != "user answer user answer compressed" || v.CompressBlock != "" || v.Entries[4].At == nil {
		t.Errorf("the conversation: %s %q", got, v.CompressBlock)
	}
	if kinds, seq := p.lastKinds("more"); kinds != evCompress || seq != 3 {
		t.Errorf("the step: %q %d", kinds, seq)
	}
	p.c.Send("after")
	p.wait("the next answer", func() bool { return p.answered(id) })
	if kinds, seq := p.lastKinds("after"); kinds != evMessage || seq != 4 {
		t.Errorf("the next step: %q %d", kinds, seq)
	}

	// Stopped: the next message first learns what came of it.
	more(compressedAnswer, compressedAnswer, said("Three."))
	id = talk("stopped")
	release = p.server.hold("more")
	p.c.CompressChat(id)
	p.wait("the request", func() bool { k, _ := p.lastKinds("more"); return k == evCompress })
	if !p.c.Stop() {
		t.Error("not stopped")
	}
	p.wait("the end", func() bool { return !p.line(id).Busy })
	if p.line(id).Compressing || p.line(id).CompressBlock != CompressUnsent {
		t.Errorf("after Stop: %+v", p.line(id))
	}
	release()
	p.c.Send("go on")
	p.wait("the answer", func() bool { return p.answered(id) })
	if kinds, seq := p.lastKinds("go on"); kinds != evMessage || seq != 4 {
		t.Errorf("after Stop: %q %d", kinds, seq)
	}
	if got := p.kinds(p.c.View()); got != "user answer user answer stopped user compressed answer" {
		t.Errorf("after Stop: %s", got)
	}

	// A failure is a notice with "Try again", after a restart too.
	more(refusal(errUpstream), compressedAnswer)
	id = talk("failed")
	p.c.CompressChat(id)
	p.wait("the notice", func() bool {
		return strings.HasSuffix(p.kinds(p.c.View()), string(NoticeCompressFailed)) && idle(p.c.View())
	})
	p.start()
	if v := p.c.View(); p.kinds(v) != "user answer user answer compress_failed" || !v.CanRetry || v.CompressBlock != "" {
		t.Errorf("after a failure: %s %+v", p.kinds(v), p.line(id))
	}
	p.c.Retry()
	p.wait("the end", func() bool { return strings.HasSuffix(p.kinds(p.c.View()), string(EntryCompressed)) })
	if got := p.kinds(p.c.View()); got != "user answer user answer compressed" {
		t.Errorf("after the repeat: %s", got)
	}

	// A server that does not know the event, then a message in place of a repeat.
	for _, code := range []string{errBadRequest, errUpstream, "too_short"} {
		more(refusal(code), said("Three."))
		id = talk("refused " + code)
		number := p.serverID(id)
		p.c.CompressChat(id)
		p.wait("the notice", func() bool {
			return strings.HasSuffix(p.kinds(p.c.View()), string(NoticeCompressFailed)) && idle(p.c.View())
		})
		if p.c.View().CanRetry != (code == errUpstream) {
			t.Errorf("%s: %+v", code, p.line(id))
		}
		p.c.Send("instead")
		p.wait("the answer", func() bool { return p.answered(id) })
		if kinds, seq := p.lastKinds("instead"); kinds != evMessage || seq != 3 || p.serverID(id) != number ||
			p.kinds(p.c.View()) != "user answer user answer user answer" {
			t.Errorf("%s: %q %d %s", code, kinds, seq, p.kinds(p.c.View()))
		}
	}

	// Nothing to compress: a calm line that is not kept.
	for why, want := range map[string]NoticeKind{"short": NoticeCompressShort, "already": NoticeCompressDone, "busy": NoticeCompressBusy, "new": NoticeCompressShort} {
		more(`{"v":1,"done":true,"items":[],"compressed":{"done":false,"why":"` + why + `"}}`)
		id = talk("nothing " + why)
		p.c.CompressChat(id)
		p.wait("the line", func() bool { return strings.HasSuffix(p.kinds(p.c.View()), string(want)) && idle(p.c.View()) })
		if v := p.c.View(); v.CanRetry || !v.CanWrite {
			t.Errorf("%s: %+v", why, p.line(id))
		}
	}

	// The launcher is closed in the middle: the same step goes again when the
	// window is opened. A finished conversation stays finished.
	more(compressedAnswer)
	id = talk("closed")
	p.c.FinishChat(id)
	p.told()
	release = p.server.hold("more")
	p.c.CompressChat(id)
	p.wait("the request", func() bool { k, _ := p.lastKinds("more"); return k == evCompress })
	p.server.script("more", said("One."), said("Two."), compressedAnswer)
	p.start()
	n := len(p.server.steps("more"))
	release()
	if len(p.server.steps("more")) != n || p.line(id).Compressing {
		t.Error("sent before the window is opened")
	}
	p.server.mu.Lock()
	p.server.left[p.server.sent[len(p.server.sent)-1].Conversation] = []string{compressedAnswer}
	p.server.mu.Unlock()
	p.c.Entered()
	p.wait("the end", func() bool { return strings.HasSuffix(p.kinds(p.c.View()), string(EntryCompressed)) })
	if kinds, seq := p.lastKinds("more"); kinds != evCompress || seq != 3 || p.state(id) != ChatFinished {
		t.Errorf("again: %q %d %s", kinds, seq, p.state(id))
	}

	// Compressed by the team: told once. The one of the person comes in the poll
	// too and is not told again.
	number := p.serverID(id)
	other := talk("other")
	compressedAt := func(d time.Duration) string {
		return fmt.Sprintf(`,"compressed_at":%d}`, p.c.clock().Add(d).Unix())
	}
	count := func(id string) int { return strings.Count(p.kinds(p.open(id)), string(EntryCompressed)) }
	for _, x := range []struct {
		at   time.Duration
		want int
	}{{time.Second, 1}, {11 * time.Minute, 2}, {11 * time.Minute, 2}, {30 * time.Minute, 3}} {
		// The clock stands still: only the server says another time.
		p.says(strings.TrimSuffix(messagesOf(number, "finished"), "}")+compressedAt(x.at), messagesOf(p.serverID(other), "open"))
		p.c.mu.Lock()
		p.c.device.Poll = nil
		p.c.mu.Unlock()
		if p.look(0) != 1 || count(id) != x.want {
			t.Errorf("compressed %s from now: %d lines, want %d", x.at, count(id), x.want)
		}
	}
	p.open(other)

	// A card waits.
	p.c.SetPermissions(Permissions{Logs: true, Config: true, API: true})
	id = other
	p.server.script("card", answerOf(false, runItem("b", change("1;"))))
	p.c.Send("card")
	p.wait("the card", func() bool { return p.line(id).Waits })
	if why := p.c.CompressChat(id); why != CompressCard {
		t.Errorf("a card: %q", why)
	}
	p.c.TurnOff()
	if why := p.c.CompressChat(id); why != CompressReadOnly {
		t.Errorf("erased: %q", why)
	}
}

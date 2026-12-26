package aichat

import (
	"strings"
	"time"

	"singbox-launcher/core/lxboxlink"
)

// The poll on the wire: what the launcher asks and how the answer is read. Only
// this file knows the names of the fields.

const pathPoll = "/v1/poll"

const (
	// maxFinish — how many finished conversations go in one request.
	maxFinish = 50
	// The terms the server names are taken within these limits.
	minPollTerm, maxPollTerm = time.Minute, 24 * time.Hour
	maxPollTerms             = 10
)

// finishRecord — the person has finished a conversation. Seq — the last step the
// launcher knows of: with a newer one the server does not close it.
type finishRecord struct {
	Conversation string `json:"conversation"`
	Seq          int    `json:"seq"`
}

type pollRequest struct {
	V      int            `json:"v"`
	Finish []finishRecord `json:"finish,omitempty"`
}

// pollAnswer — what is new in the conversations of this computer.
type pollAnswer struct {
	dialogs []pollDialog
	terms   []int64     // seconds, nil — not said
	spread  int64       // seconds, -1 — not said
	rest    int64       // seconds, 0 — not said
	author  *authorNews // of the L×Box chat, nil — nothing is known there
}

type pollDialog struct {
	conversation string
	state        ChatState // "" — not said or not known here
	messages     []teamMessage
	compressed   time.Time // the last time; zero — never
	started      time.Time // zero — not said
	about        string    // the beginning of its first question
}

// teamMessage — words written by people of L×Box or in the name of the
// assistant, not an answer to a step.
type teamMessage struct {
	id     string
	at     time.Time
	from   MessageFrom
	text   string
	button *MessageButton
}

// poll asks about all the conversations at once: the server knows them by the
// token.
func (c *chatClient) poll(at address, token string, finish []finishRecord, relayFirst bool) *reply {
	return c.send(at, pathPoll, marshalText(pollRequest{V: protocolVersion, Finish: finish}), token, relayFirst)
}

func (r *reply) news() pollAnswer {
	a := pollAnswer{spread: -1, author: r.author()}
	for _, d := range recordsIn(r.raw["dialogs"]) {
		one := pollDialog{conversation: textOf(d, "conversation"), about: titleOf(textOf(d, "about"))}
		if s := ChatState(textOf(d, "state")); s == ChatOpen || s == ChatFinished {
			one.state = s
		}
		if n, ok := number(d["compressed_at"]); ok && n > 0 {
			one.compressed = time.Unix(int64(n), 0)
		}
		if n, ok := number(d["started"]); ok && n > 0 {
			one.started = time.Unix(int64(n), 0)
		}
		one.messages = messagesIn(d["messages"])
		a.dialogs = append(a.dialogs, one)
	}
	seconds := func(v any, least time.Duration) (int64, bool) {
		n, ok := number(v)
		return int64(n), ok && n >= least.Seconds() && n <= maxPollTerm.Seconds()
	}
	list, _ := r.raw["next_s"].([]any)
	for _, v := range list {
		if n, ok := seconds(v, minPollTerm); ok && len(a.terms) < maxPollTerms {
			a.terms = append(a.terms, n)
		}
	}
	if n, ok := seconds(r.raw["rest_s"], restFloor); ok {
		a.rest = n
	}
	if n, ok := seconds(r.raw["spread_s"], 0); ok {
		a.spread = n
	}
	return a
}

func messagesIn(v any) (out []teamMessage) {
	for _, m := range recordsIn(v) {
		msg := teamMessage{id: textOf(m, "id"), from: fromOf(textOf(m, "from")), text: strings.TrimSpace(plainLinks(textOf(m, "text")))}
		if msg.id == "" || msg.text == "" {
			continue
		}
		if n, ok := number(m["at"]); ok && n > 0 {
			msg.at = time.Unix(int64(n), 0)
		}
		if b, ok := m["button"].(map[string]any); ok {
			msg.button = goodButton(&MessageButton{Label: textOf(b, "label"), URL: textOf(b, "url")})
		}
		out = append(out, msg)
	}
	return out
}

// fromOf — a name not known here is of people, not of the model.
func fromOf(s string) MessageFrom {
	if s == string(FromAssistant) {
		return FromAssistant
	}
	return FromTeam
}

// goodButton — nil unless the launcher can open it: a site, or a link lxbox://
// with a subscription, a server or rules.
func goodButton(b *MessageButton) *MessageButton {
	if b == nil {
		return nil
	}
	if action, _, ok := lxboxlink.Split(b.URL); ok {
		if action != lxboxlink.ActionSub && action != lxboxlink.ActionNode && action != lxboxlink.ActionRules {
			return nil
		}
	} else if httpsOnly(b.URL) == "" {
		return nil
	}
	if b.Label == "" {
		return &MessageButton{Label: b.URL, URL: b.URL}
	}
	return b
}

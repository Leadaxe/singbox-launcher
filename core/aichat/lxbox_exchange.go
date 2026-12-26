package aichat

import (
	"time"
	"unicode/utf16"
)

// The messages to L×Box on the wire. Only this file and poll_exchange.go know the
// names of the fields.

const pathAuthor = "/v1/author"

const (
	// An AI reads a message before the server answers: up to eight seconds.
	letterDirect = 15 * time.Second
	letterRelay  = 25 * time.Second
	// The question before the consent: the person waits for the window.
	checkDirect = 4 * time.Second
	checkRelay  = 5 * time.Second
)

// Errors of the server about a message.
const (
	errAuthorBlocked = "author_blocked"
	errFeedbackOff   = "feedback_off"
	errVersion       = "unsupported_version"
)

type letterRequest struct {
	V      int      `json:"v"`
	ID     string   `json:"id,omitempty"`
	Text   string   `json:"text,omitempty"`
	App    *appInfo `json:"app,omitempty"`
	Check  bool     `json:"check,omitempty"`
	Forget bool     `json:"forget,omitempty"`
}

// letter — any request about the messages; the same one may go both ways: a
// message is known by its number.
func (c *chatClient) letter(at address, token string, body letterRequest, relayFirst bool, direct, relay time.Duration) *reply {
	body.V = protocolVersion
	return c.sendWithin(at, pathAuthor, marshalText(body), token, relayFirst, direct, relay)
}

// rewritten — the text the server has sent in place of the typed one and its
// words about that.
func (r *reply) rewritten() (text, note string, ok bool) {
	text = textOf(r.raw, "text")
	return text, textOf(r.raw, "note"), r.raw["rewritten"] == true && text != ""
}

// authorNews — the part of a poll about these messages.
type authorNews struct {
	open     bool
	messages []teamMessage
	said     bool // whether writing is possible
	closed   LettersClosed
}

func (r *reply) author() *authorNews {
	m, ok := r.raw["author"].(map[string]any)
	if !ok {
		return nil
	}
	a := &authorNews{open: m["open"] == true, messages: messagesIn(m["messages"])}
	a.closed, a.said = closedIn(m)
	return a
}

// closedIn — said is false when the server says nothing about it.
func closedIn(m map[string]any) (closed LettersClosed, said bool) {
	accepts, said := m["accepts"].(bool)
	switch {
	case !said || accepts:
		return "", said
	case textOf(m, "why") == string(LettersMuted):
		return LettersMuted, true
	}
	return LettersOff, true
}

// LetterLength — of a message as the server counts it; no longer than
// MaxLetter.
func LetterLength(text string) int { return len(utf16.Encode([]rune(text))) }

const MaxLetter = 2000

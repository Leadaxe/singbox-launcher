package aichat

import (
	"context"
	"sync"
)

// PathExit — by what a request left the VPN, in the names of the core.
type PathExit struct {
	// Server — the one that carried the request; "" — not known: a group had
	// chosen it, and the request was lost, the core tries the next one then.
	Server string `json:"server,omitempty"`
	// Direction — the group the routing rule names; "" — it names a server.
	Direction string `json:"direction,omitempty"`
	// Pool — over how many servers a group spreads connections; 0 — it does not.
	Pool int `json:"pool,omitempty"`
}

// Sent — a request of the chat whose way matters. The transport of the launcher
// finds it in the context of the request and tells what it has learnt: only it
// knows by what connection the request went.
type Sent struct {
	// Always — the way of an answered request matters too, not only of a refused
	// or a lost one.
	Always bool

	mu   sync.Mutex
	kind PathKind
	exit *PathExit
}

type sentKey struct{}

func withSent(ctx context.Context, always bool) (context.Context, *Sent) {
	s := &Sent{Always: always}
	return context.WithValue(ctx, sentKey{}, s), s
}

// Traced — the same for a request made outside this package, a test of the
// transport: the function tells the way.
func Traced(ctx context.Context) (context.Context, func() (PathKind, *PathExit)) {
	ctx, s := withSent(ctx, true)
	return ctx, func() (PathKind, *PathExit) {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.kind, s.exit
	}
}

// SentOf — nil when nobody asks for the way.
func SentOf(ctx context.Context) *Sent {
	s, _ := ctx.Value(sentKey{}).(*Sent)
	return s
}

// Went — the way the request went; exit may be nil.
func (s *Sent) Went(kind PathKind, exit *PathExit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kind, s.exit = kind, exit
}

// way — what the transport told; nothing — the way of the launcher to the
// address in general.
func (h Host) way(address string, s *Sent) (PathKind, *PathExit) {
	if s != nil {
		s.mu.Lock()
		kind, exit := s.kind, s.exit
		s.mu.Unlock()
		if kind != "" {
			return kind, exit
		}
	}
	return h.path(address), nil
}

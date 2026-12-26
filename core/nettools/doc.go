// Package nettools — the network and key tools of the Diagnostics screen and of
// POST /diagnostics/*: exact time, WireGuard keys and UUIDs, which rule set an
// address is in, DNS answers side by side, WHOIS, where an address goes and
// through which servers it opens.
//
// The answers are the shared boundary with L×Box: the JSON names here are the
// same in both apps. Everything only reads: no settings and no selected server
// change. No UI, go1.20 compatible.
package nettools

import (
	"context"
	"errors"
	"net/url"
)

// Outcome values shared by all tools.
const (
	OutcomeOK      = "ok"
	OutcomeFailed  = "failed"
	OutcomeTimeout = "timeout"
	OutcomeBusy    = "busy"
	// OutcomeVPNOff — the core is needed and it is not running.
	OutcomeVPNOff = "vpn_off"
	// OutcomeUnsupported — this core or engine cannot do it.
	OutcomeUnsupported = "unsupported"
	// OutcomeNotAsked — a part of the check that goes past the VPN and was not
	// asked for: not a failure.
	OutcomeNotAsked = "not_asked"
)

// outcomeOf — the outcome of an error: out of time or just failed.
func outcomeOf(ctx context.Context, err error) string {
	if err == nil {
		return OutcomeOK
	}
	if ctx.Err() == context.DeadlineExceeded || isTimeout(err) {
		return OutcomeTimeout
	}
	return OutcomeFailed
}

// bareErr — an error of an HTTP request without the repeated address.
func bareErr(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}

func isTimeout(err error) bool {
	for err != nil {
		if err == context.DeadlineExceeded {
			return true
		}
		if t, ok := err.(interface{ Timeout() bool }); ok && t.Timeout() {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

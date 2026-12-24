package aichat

import "time"

// batchClock — how long a batch took: Work — all its parts with the checks of
// the link, Card — the answers of the person to its cards. Only for measuring
// the speed; the zero one says nothing (a card of an older build, a batch cut by
// the end of the launcher). Milliseconds of the wall clock: a card outlives a
// restart.
type batchClock struct {
	Work  int64 `json:"work,omitempty"`
	Card  int64 `json:"card,omitempty"`
	Since int64 `json:"since,omitempty"` // of what goes on now
	Asked bool  `json:"asked,omitempty"` // there was a card
	Waits bool  `json:"waits,omitempty"` // the person decides now
}

func startClock() batchClock { return batchClock{Since: time.Now().UnixMilli()} }

// turn — waits: a card is shown; otherwise the work goes on.
func (b *batchClock) turn(waits bool) {
	if b.Since == 0 {
		return
	}
	now := time.Now().UnixMilli()
	passed := now - b.Since
	if passed < 0 { // the clock of the computer was set back
		passed = 0
	}
	if b.Waits {
		b.Card += passed
	} else {
		b.Work += passed
	}
	b.Since, b.Waits, b.Asked = now, waits, b.Asked || waits
}

// put writes the fields of the results: ms and, when there was a card, card_ms.
func (b batchClock) put(ev event) {
	if b.Since == 0 {
		return
	}
	b.turn(false)
	ev["ms"] = b.Work
	if b.Asked {
		ev["card_ms"] = b.Card
	}
}

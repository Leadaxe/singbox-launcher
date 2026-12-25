package nettools

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLive — the real servers of the network, by hand and in a temporary
// workflow: NET_TOOLS_LIVE=1.
func TestLive(t *testing.T) {
	if os.Getenv("NET_TOOLS_LIVE") == "" {
		t.Skip("set NET_TOOLS_LIVE=1 to ask the real servers")
	}
	show := func(t *testing.T, v any) {
		b, _ := json.MarshalIndent(v, "", " ")
		t.Logf("%s", b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	t.Run("ntp", func(t *testing.T) {
		got := ClockCheck{}.Run(ctx)
		show(t, got)
		if got.Outcome != OutcomeOK {
			t.Error("no exact time")
		}
	})
	// Every site by itself, with the certificates of this system.
	for _, site := range ClockSites {
		t.Run(site, func(t *testing.T) {
			got := ClockCheck{ntp: []string{}, sites: []string{site}, now: func() time.Time { return time.Now().Add(-20 * 365 * 24 * time.Hour) }}.Run(ctx)
			show(t, got)
			if got.Outcome != OutcomeOK || *got.WithinLimit {
				t.Error("no time from the site with a wrong device clock")
			}
		})
	}
}

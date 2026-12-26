package traffic

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConnPoller_Diff_OpenCloseBytes(t *testing.T) {
	p := NewConnPoller(func() (string, string, bool) { return "", "", false }, nil)

	// Seed prev with one connection.
	p.prev = map[string]ClashConn{
		"abc": {ID: "abc", Upload: 100, Download: 200, Start: time.Now().Add(-3 * time.Second)},
	}
	now := time.Now()
	curr := map[string]ClashConn{
		// id "abc" disappeared → expect Closed
		// id "def" appeared → expect Opened
		"def": {ID: "def", Upload: 50, Download: 70, Start: now},
		// id "ghi" present in prev with byte change — we'll add to prev too
	}
	p.prev["ghi"] = ClashConn{ID: "ghi", Upload: 1000, Download: 2000}
	curr["ghi"] = ClashConn{ID: "ghi", Upload: 1500, Download: 2500}

	d := p.diff(curr, now)

	if len(d.Opened) != 1 || d.Opened[0].ID != "def" {
		t.Errorf("Opened: want [def], got %+v", d.Opened)
	}
	if len(d.Closed) != 1 || d.Closed[0].Conn.ID != "abc" {
		t.Errorf("Closed: want [abc], got %+v", d.Closed)
	}
	if d.Closed[0].Duration <= 0 {
		t.Errorf("Closed duration: want >0, got %v", d.Closed[0].Duration)
	}
	if len(d.Bytes) != 1 || d.Bytes[0].Conn.ID != "ghi" {
		t.Errorf("Bytes: want [ghi], got %+v", d.Bytes)
	}
	if d.Bytes[0].UpDelta != 500 || d.Bytes[0].DownDelta != 500 {
		t.Errorf("Bytes delta: want 500/500, got %d/%d", d.Bytes[0].UpDelta, d.Bytes[0].DownDelta)
	}
}

func TestClashConnMeta_PortInt(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"443", 443},
		{"", 0},
		{"notanumber", 0},
		{"0", 0},
	}
	for _, c := range cases {
		m := ClashConnMeta{DestinationPort: c.in}
		if got := m.PortInt(); got != c.want {
			t.Errorf("PortInt(%q): want %d got %d", c.in, c.want, got)
		}
	}
}

// Without the core and a recording the connections are not compared; the start of
// either one shows them at once, not a period later.
func TestConnPollSleepsWithoutCore(t *testing.T) {
	var polls atomic.Int32
	var mu sync.Mutex
	conns := map[string]ClashConn{}
	p := NewTrafficProfiler()
	defer p.Stop()
	p.SetCoreRunning(false)
	p.StartFollowing(func() (string, string, bool) { return "", "", false }, func() string { return "" }, nil)
	p.SetConnSnapshotFunc(func(context.Context) (map[string]ClashConn, bool) {
		mu.Lock()
		defer mu.Unlock()
		polls.Add(1)
		out := map[string]ClashConn{}
		for id, c := range conns {
			out[id] = c
		}
		return out, true
	})
	// The very first poll of a start may come before the source is set or after.
	time.Sleep(300 * time.Millisecond)
	still := polls.Load()
	time.Sleep(2500 * time.Millisecond)
	if got := polls.Load(); got != still {
		t.Fatalf("no core, no recording: %d polls", got-still)
	}
	soon := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(500 * time.Millisecond); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: not at once", what)
			}
		}
	}

	if _, err := p.StartSession("", false); err != nil {
		t.Fatal(err)
	}
	soon("a recording", func() bool { return polls.Load() > still })
	if _, err := p.StopSession(); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	conns["a"] = ClashConn{ID: "a", Start: time.Now()}
	mu.Unlock()
	p.SetCoreRunning(true)
	soon("the VPN is on", func() bool { return p.poller.snapshotLen() == 1 })

	// The VPN is off: the last connections are let go before the sleep.
	mu.Lock()
	delete(conns, "a")
	mu.Unlock()
	p.SetCoreRunning(false)
	for end := time.Now().Add(3 * time.Second); p.poller.snapshotLen() != 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the connections of the stopped core are still there")
		}
	}
	time.Sleep(200 * time.Millisecond)
	still = polls.Load()
	time.Sleep(2500 * time.Millisecond)
	if got := polls.Load(); got != still {
		t.Fatalf("after the VPN: %d polls", got-still)
	}
}

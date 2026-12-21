//go:build darwin || (windows && !386)

package core

import (
	"context"
	"io"
	"testing"
	"time"

	"google.golang.org/grpc"

	daemonpb "singbox-launcher/internal/daemonpb"
	tprof "singbox-launcher/internal/traffic"
)

// connStreamStep — один кадр стрима и проверка снимка после того, как
// consumeConnStream его применил.
type connStreamStep struct {
	batch *daemonpb.ConnectionEvents
	check func(snap map[string]tprof.ClashConn, ok bool)
}

// fakeConnStream отдаёт кадры по одному. Проверка шага выполняется на входе
// в следующий Recv: к этому моменту предыдущий кадр уже применён, а стрим ещё
// не оборван (после обрыва трекер сбрасывается).
type fakeConnStream struct {
	grpc.ClientStream
	steps    []connStreamStep
	next     int
	snapshot tprof.SnapshotFunc
}

func (f *fakeConnStream) Recv() (*daemonpb.ConnectionEvents, error) {
	if f.next > 0 {
		if check := f.steps[f.next-1].check; check != nil {
			check(f.snapshot(context.Background()))
		}
	}
	if f.next == len(f.steps) {
		return nil, io.EOF
	}
	f.next++
	return f.steps[f.next-1].batch, nil
}

func connNew(id string, up, down int64) *daemonpb.ConnectionEvent {
	return &daemonpb.ConnectionEvent{
		Type: daemonpb.ConnectionEventType_CONNECTION_EVENT_NEW,
		Id:   id,
		Connection: &daemonpb.Connection{
			Id: id, Destination: "1.1.1.1:443", UplinkTotal: up, DownlinkTotal: down,
		},
	}
}

// closedNew — NEW недавно закрытого соединения, как его шлёт ядро при подписке.
func closedNew(id string, up, down int64) *daemonpb.ConnectionEvent {
	ev := connNew(id, up, down)
	ev.Connection.ClosedAt = 1_700_000_000_000
	return ev
}

// connUpdate — UPDATE как его шлёт ядро: id и приращения, без Connection.
func connUpdate(id string, up, down int64) *daemonpb.ConnectionEvent {
	return &daemonpb.ConnectionEvent{
		Type:          daemonpb.ConnectionEventType_CONNECTION_EVENT_UPDATE,
		Id:            id,
		UplinkDelta:   up,
		DownlinkDelta: down,
	}
}

func connBatch(reset bool, evs ...*daemonpb.ConnectionEvent) *daemonpb.ConnectionEvents {
	return &daemonpb.ConnectionEvents{Reset_: reset, Events: evs}
}

// TestDaemonConnStreamTotals гоняет через consumeConnStream кадры в том виде,
// в каком их шлёт ядро (daemon/started_service.go): NEW с полной записью,
// UPDATE только с приращениями, повторный NEW по тому же id с текущими суммами
// и приращением тика (SPEC 138 ядра), CLOSED по id, недавно закрытое
// соединение в кадре reset (NEW с closedAt).
func TestDaemonConnStreamTotals(t *testing.T) {
	ac := &AppController{}
	b := &DaemonBackend{ac: ac, connTracker: tprof.NewConnTracker()}
	ac.backend = b

	snapshot := b.ConnSnapshotFunc()
	if _, ok := snapshot(context.Background()); ok {
		t.Fatal("snapshot ok=true before the stream delivered anything")
	}

	wantTotals := func(stage string, up, down int64) func(map[string]tprof.ClashConn, bool) {
		return func(snap map[string]tprof.ClashConn, ok bool) {
			c, found := snap["a"]
			if !ok || !found {
				t.Errorf("%s: ok=%v found=%v", stage, ok, found)
				return
			}
			if c.Upload != up || c.Download != down {
				t.Errorf("%s: totals = %d/%d, want %d/%d", stage, c.Upload, c.Download, up, down)
			}
		}
	}

	// Повторный NEW: суммы записи равны накопленным (100+50+30 / 200+500+70),
	// приращение тика (30/70) лежит и в событии, и уже внутри сумм.
	reNew := connNew("a", 180, 770)
	reNew.UplinkDelta, reNew.DownlinkDelta = 30, 70
	reNew.Connection.Uplink, reNew.Connection.Downlink = 30, 70
	reNew.Connection.ChainList = []string{"node-2", "pool"}

	stream := &fakeConnStream{snapshot: snapshot, steps: []connStreamStep{
		{connBatch(true), func(snap map[string]tprof.ClashConn, ok bool) {
			if !ok || len(snap) != 0 {
				t.Errorf("empty reset frame: ok=%v len=%d, want live and empty", ok, len(snap))
			}
		}},
		{connBatch(false, connNew("a", 100, 200)), wantTotals("NEW", 100, 200)},
		{connBatch(false, connUpdate("a", 50, 500)), wantTotals("UPDATE", 150, 700)},
		{connBatch(false, reNew), func(snap map[string]tprof.ClashConn, ok bool) {
			wantTotals("repeated NEW", 180, 770)(snap, ok)
			if got := snap["a"].Chains; len(got) != 2 || got[0] != "node-2" {
				t.Errorf("repeated NEW: chains = %v, want the entry replaced", got)
			}
		}},
		{connBatch(false, connUpdate("a", 20, 30)), wantTotals("UPDATE after repeated NEW", 200, 800)},
		{connBatch(false, connUpdate("a", 0, 0), connUpdate("ghost", 5, 5)), func(snap map[string]tprof.ClashConn, ok bool) {
			wantTotals("zero UPDATE", 200, 800)(snap, ok)
			if _, found := snap["ghost"]; found {
				t.Error("UPDATE for an unknown id created an entry")
			}
		}},
		{connBatch(false, &daemonpb.ConnectionEvent{
			Type: daemonpb.ConnectionEventType_CONNECTION_EVENT_CLOSED, Id: "a",
		}), func(snap map[string]tprof.ClashConn, ok bool) {
			if !ok || len(snap) != 0 {
				t.Errorf("CLOSED: ok=%v len=%d, want live and empty", ok, len(snap))
			}
		}},
		{connBatch(false, connNew("b", 1, 2)), nil},
		{connBatch(true, connNew("c", 3, 4), closedNew("old", 7, 8)), func(snap map[string]tprof.ClashConn, ok bool) {
			if _, found := snap["b"]; found || len(snap) != 1 {
				t.Errorf("reset frame: snapshot = %v, want only c", snap)
			}
		}},
	}}

	if !b.consumeConnStream(stream) {
		t.Error("consumeConnStream = false, want true after received frames")
	}
	// Обрыв стрима: источника нет, застывший снимок не отдаётся как живой.
	if _, ok := snapshot(context.Background()); ok {
		t.Error("snapshot ok=true after the stream dropped")
	}
}

func refusedEvent(id, network, rule string, index uint32, count, firstAt, lastAt int64) *daemonpb.ConnectionEvent {
	return &daemonpb.ConnectionEvent{
		Type: daemonpb.ConnectionEventType_CONNECTION_EVENT_REFUSED,
		Id:   id,
		Connection: &daemonpb.Connection{
			Id: id, Network: network, Domain: "ads.example.com", Destination: "192.0.2.1:443",
			Rule: rule, CreatedAt: firstAt, ClosedAt: lastAt,
			ProcessInfo: &daemonpb.ProcessInfo{ProcessPath: "/Applications/Browser"},
			Refused: &daemonpb.ConnectionRefusal{
				RuleIndex: index, Method: "reject", Count: count, FirstAt: firstAt, LastAt: lastAt,
			},
		},
	}
}

// TestDaemonRejectedStream — отказы правил reject в том виде, в каком их шлёт
// ядро (daemon/started_service_refused_lx.go форка): повтор заменяет запись,
// вытеснение убирает, reset стирает, в снимок соединений отказ не попадает, а
// запись программы держит одну строку на отказ.
func TestDaemonRejectedStream(t *testing.T) {
	ac := &AppController{}
	b := &DaemonBackend{ac: ac, connTracker: tprof.NewConnTracker()}
	ac.backend = b
	rejected := b.rejectedFuncAny().(tprof.RejectedFunc)

	p := tprof.NewTrafficProfiler()
	if got := p.Rejected().Support; got != tprof.RejectedNoStream {
		t.Fatalf("support without a source = %v, want RejectedNoStream", got)
	}
	p.SetRejectedFunc(rejected)

	now := time.Now().UnixMilli()
	expect := func(stage string, support tprof.RejectedSupport, conns, rows int) {
		t.Helper()
		snap, _ := b.connTracker.Snapshot(context.Background())
		rej := rejected()
		if rej.Support != support || len(snap) != conns || len(rej.Events) != rows {
			t.Errorf("%s: support=%v conns=%d rejected=%d, want %v/%d/%d",
				stage, rej.Support, len(snap), len(rej.Events), support, conns, rows)
		}
	}
	supported := func(evs ...*daemonpb.ConnectionEvent) *daemonpb.ConnectionEvents {
		return &daemonpb.ConnectionEvents{Reset_: true, RefusedIncluded: true, Events: evs}
	}

	stream := &fakeConnStream{snapshot: b.ConnSnapshotFunc(), steps: []connStreamStep{
		{supported(
			connNew("a", 1, 2),
			refusedEvent("refused-1", "tcp", "inbound=vpn", 3, 1, now-5000, now-5000),
			refusedEvent("refused-2", "dns", "inbound=vpn", 0, 1, now-4000, now-4000),
		), func(map[string]tprof.ClashConn, bool) {
			expect("reset", tprof.RejectedSupported, 1, 2)
			dns := rejected().Events[1].Rejected
			if !dns.IsDNS || dns.RuleIndex != 0 {
				t.Errorf("DNS refusal = %+v", dns)
			}
			if _, err := p.StartSession("/Applications/Browser", false); err != nil {
				t.Fatal(err)
			}
		}},
		{connBatch(false, refusedEvent("refused-1", "tcp", "inbound=vpn", 3, 36, now-5000, now)),
			func(map[string]tprof.ClashConn, bool) {
				expect("repeat", tprof.RejectedSupported, 1, 2)
				if last := rejected().Events[1]; last.Rejected.Count != 36 || last.Rejected.IsDNS {
					t.Errorf("repeat: newest = %+v, want the TCP entry with 36", last.Rejected)
				}
				sess, err := p.StopSession()
				if err != nil {
					t.Fatal(err)
				}
				if ev := sess.Events(); len(ev) != 2 || ev[1].Rejected.Count != 36 {
					t.Errorf("session events = %+v, want 2 rows, the last with 36", ev)
				}
				if n := len(sess.AggregateConns()) + len(sess.AggregateDomains()); n != 0 {
					t.Errorf("a refusal got into the session summaries: %d rows", n)
				}
			}},
		{connBatch(false, &daemonpb.ConnectionEvent{
			Type: daemonpb.ConnectionEventType_CONNECTION_EVENT_REFUSED_REMOVED, Id: "refused-2",
		}), func(map[string]tprof.ClashConn, bool) { expect("removed", tprof.RejectedSupported, 1, 1) }},
		{supported(), func(map[string]tprof.ClashConn, bool) {
			expect("core restarted", tprof.RejectedSupported, 0, 0)
		}},
		{connBatch(true, connNew("c", 1, 1)), func(map[string]tprof.ClashConn, bool) {
			expect("old core", tprof.RejectedOldCore, 1, 0)
		}},
	}}
	b.consumeConnStream(stream)
	if got := rejected().Support; got != tprof.RejectedUnknown {
		t.Errorf("support after the stream dropped = %v, want RejectedUnknown", got)
	}
}

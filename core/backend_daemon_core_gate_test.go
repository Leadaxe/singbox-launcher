//go:build darwin || (windows && !386)

package core

import (
	"context"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"

	"singbox-launcher/core/services"
	daemonpb "singbox-launcher/internal/daemonpb"
	"singbox-launcher/internal/lxdclient"
	tprof "singbox-launcher/internal/traffic"
)

// gateDaemon — демон, у которого ядро запускают и останавливают без лаунчера.
// Стоящее ядро отвечает подпискам как настоящее: os.ErrInvalid.
type gateDaemon struct {
	daemonpb.UnimplementedStartedServiceServer
	mu       sync.Mutex
	started  bool
	changed  chan struct{} // закрывается на каждой перемене
	attempts int
	live     map[string]bool
}

func (d *gateDaemon) setCore(started bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.started = started
	close(d.changed)
	d.changed = make(chan struct{})
}

func (d *gateDaemon) SubscribeServiceStatus(_ *emptypb.Empty, s grpc.ServerStreamingServer[daemonpb.ServiceStatus]) error {
	for {
		d.mu.Lock()
		status, changed := daemonpb.ServiceStatus_IDLE, d.changed
		if d.started {
			status = daemonpb.ServiceStatus_STARTED
		}
		d.mu.Unlock()
		if err := s.Send(&daemonpb.ServiceStatus{Status: status}); err != nil {
			return err
		}
		select {
		case <-s.Context().Done():
			return s.Context().Err()
		case <-changed:
		}
	}
}

func (d *gateDaemon) subscribe(ctx context.Context, name string) error {
	d.mu.Lock()
	d.attempts++
	started, changed := d.started, d.changed
	d.live[name] = started
	d.mu.Unlock()
	if !started {
		return os.ErrInvalid
	}
	select {
	case <-ctx.Done():
	case <-changed:
	}
	d.mu.Lock()
	d.live[name] = false
	d.mu.Unlock()
	return os.ErrInvalid
}

func (d *gateDaemon) SubscribeConnections(_ *daemonpb.SubscribeConnectionsRequest, s grpc.ServerStreamingServer[daemonpb.ConnectionEvents]) error {
	return d.subscribe(s.Context(), "connections")
}

func (d *gateDaemon) SubscribeDNSQueries(_ *daemonpb.SubscribeDNSQueriesRequest, s grpc.ServerStreamingServer[daemonpb.DnsQueryEvent]) error {
	return d.subscribe(s.Context(), "dns")
}

func (d *gateDaemon) SubscribeTailscaleStatus(_ *emptypb.Empty, s grpc.ServerStreamingServer[daemonpb.TailscaleStatusUpdate]) error {
	return d.subscribe(s.Context(), "tailscale")
}

func (d *gateDaemon) SubscribeOpenConnectStatus(_ *emptypb.Empty, s grpc.ServerStreamingServer[daemonpb.OpenConnectStatusUpdate]) error {
	return d.subscribe(s.Context(), "openconnect")
}

func (d *gateDaemon) state() (attempts, live int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, on := range d.live {
		if on {
			live++
		}
	}
	return d.attempts, live
}

// Подписки на соединения, DNS, tailnet и openconnect: стоящее ядро не
// спрашивают, а запуск — здесь всегда мимо лаунчера — поднимает все четыре
// сразу, хотя ядро стояло дольше, чем длится самая большая пауза повторов.
func TestDaemonStreamsFollowTheCore(t *testing.T) {
	serve := func(d *gateDaemon, addr string) (*grpc.Server, string) {
		t.Helper()
		var lis net.Listener
		var err error
		for i := 0; i < 50; i++ {
			if lis, err = net.Listen("tcp", addr); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err != nil {
			t.Fatal(err)
		}
		gs := grpc.NewServer()
		daemonpb.RegisterStartedServiceServer(gs, d)
		go func() { _ = gs.Serve(lis) }()
		t.Cleanup(gs.Stop)
		return gs, lis.Addr().String()
	}
	fresh := func(started bool) *gateDaemon {
		return &gateDaemon{started: started, changed: make(chan struct{}), live: map[string]bool{}}
	}
	d := fresh(false)
	server, addr := serve(d, "127.0.0.1:0")

	ctx, cancel := context.WithCancel(context.Background())
	b := &DaemonBackend{ac: &AppController{}, admin: lxdclient.New(lxdclient.Config{Addr: addr}), ctx: ctx, cancel: cancel, connTracker: tprof.NewConnTracker()}
	defer cancel()
	go b.superviseStatus()
	go b.superviseConnections()
	go b.superviseTailscale()
	go b.superviseOpenConnect()
	stopDNS, err := b.subscribeDNSQueries(func(services.DNSQuery) {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stopDNS()

	quiet := func(what string) {
		t.Helper()
		before, _ := d.state()
		time.Sleep(3 * time.Second)
		if after, _ := d.state(); after != before {
			t.Fatalf("%s: the stopped core was asked %d times", what, after-before)
		}
	}
	soon := func(what string, d *gateDaemon, limit time.Duration) {
		t.Helper()
		start := time.Now()
		for {
			attempts, live := d.state()
			if live == 4 {
				t.Logf("%s: all four in %v", what, time.Since(start).Round(time.Millisecond))
				return
			}
			if time.Since(start) > limit {
				t.Fatalf("%s: %d of 4 after %v, %d attempts", what, live, limit, attempts)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	quiet("the core has not been started")
	d.setCore(true)
	soon("the core is started", d, time.Second)
	d.setCore(false)
	time.Sleep(1500 * time.Millisecond) // конец подписок может обогнать кадр статуса
	quiet("the core is stopped")
	d.setCore(true)
	soon("the core is started again", d, time.Second)

	// Служба умерла и вернулась уже с работающим ядром.
	server.Stop()
	time.Sleep(6 * time.Second)
	again := fresh(true)
	serve(again, addr)
	soon("the service is back", again, 7*time.Second)
}

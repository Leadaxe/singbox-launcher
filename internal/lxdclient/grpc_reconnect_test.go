package lxdclient

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// DropGRPCSockets обязан оборвать висящий вызов сразу и оставить ТОТ ЖЕ
// ClientConn рабочим: стримы статуса машины держат его объект и
// переподписываются на нём же, поэтому «закрыть и набрать новый» им не
// подходит.
func TestDropGRPCSocketsKeepsClientConnUsable(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	healthpb.RegisterHealthServer(srv, health.NewServer())
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	client := New(Config{Addr: lis.Addr().String()})
	conn, err := client.DialGRPC()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	hc := healthpb.NewHealthClient(conn)

	// Watch — вызов, который сам не завершается: стоит в Recv, как стрим
	// статуса или запрос к замолчавшей машине.
	streamCtx, cancelStream := context.WithCancel(context.Background())
	defer cancelStream()
	stream, err := hc.Watch(streamCtx, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("first frame: %v", err)
	}
	hung := make(chan error, 1)
	go func() {
		_, recvErr := stream.Recv()
		hung <- recvErr
	}()

	if dropped := client.DropGRPCSockets(); dropped != 1 {
		t.Fatalf("dropped %d sockets, want 1", dropped)
	}
	select {
	case recvErr := <-hung:
		if recvErr == nil {
			t.Fatal("hung call returned without an error after the socket was dropped")
		}
		t.Logf("hung call after the drop: %v", recvErr)
	case <-time.After(3 * time.Second):
		t.Fatal("hung call still waiting 3s after the socket was dropped")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := hc.Check(ctx, &healthpb.HealthCheckRequest{}, grpc.WaitForReady(true)); err != nil {
		t.Fatalf("call on the same ClientConn after the drop: %v", err)
	}
	// Сокет под новым соединением снова на учёте — следующий сброс его найдёт.
	if dropped := client.DropGRPCSockets(); dropped != 1 {
		t.Fatalf("after reconnect: dropped %d sockets, want 1", dropped)
	}
}

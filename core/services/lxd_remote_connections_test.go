package services

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// Клиент к машине создаётся на каждый вызов: сколько бы их ни было, открытых
// соединений к ней — одно-два, а после отключения — ни одного.
func TestRemoteCallsDoNotPileUpConnections(t *testing.T) {
	machine := func() (addr string, open func() int) {
		var mu sync.Mutex
		conns := map[net.Conn]bool{}
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/admin/status":
				_, _ = w.Write([]byte(`{"status":"started"}` + "\n"))
			case "/admin/info":
				_, _ = w.Write([]byte(`{"version":"1.14.11-lx.61"}` + "\n"))
			case "/admin/commands":
				_, _ = w.Write([]byte(`{"commands":[]}` + "\n"))
			default:
				http.NotFound(w, r)
			}
		}))
		srv.Config.ConnState = func(c net.Conn, s http.ConnState) {
			mu.Lock()
			defer mu.Unlock()
			if s == http.StateClosed || s == http.StateHijacked {
				delete(conns, c)
			} else {
				conns[c] = true
			}
		}
		srv.Start()
		t.Cleanup(srv.Close)
		return strings.TrimPrefix(srv.URL, "http://"), func() int {
			mu.Lock()
			defer mu.Unlock()
			return len(conns)
		}
	}
	addrA, openA := machine()
	addrB, openB := machine()

	data := paths.DataDir(t.TempDir())
	if err := os.MkdirAll(data.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	list := `[{"id":"a","name":"a","addr":"` + addrA + `"},{"id":"b","name":"b","addr":"` + addrB + `"}]`
	if err := os.WriteFile(filepath.Join(data.Bin(), remoteRegistryFile), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}

	settled := func(what string, open func() int, limit int) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); open() > limit; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: %d connections are open, want at most %d", what, open(), limit)
			}
		}
	}
	pulses := func(id string) {
		t.Helper()
		for i := 0; i < 20; i++ {
			r := NewRemoteRegistry(data) // у окон и Debug API реестр свой
			if h := r.HealthWithin(id, 4*time.Second); h.Err != "" || h.Version == "" {
				t.Fatalf("health of %s: %+v", id, h)
			}
			_, _ = r.CommandsWithin(id, 4*time.Second)
		}
	}
	disconnect := func(id string) {
		t.Helper()
		tr, err := NewRemoteRegistry(data).Transport(id)
		if err != nil {
			t.Fatal(err)
		}
		_ = tr.Close()
	}

	pulses("a")
	settled("20 pulses", openA, 2)
	pulses("b")
	disconnect("a")
	settled("the other machine", openB, 2)
	settled("the machine before it", openA, 0)
	disconnect("b")
	settled("after Disconnect", openB, 0)
}

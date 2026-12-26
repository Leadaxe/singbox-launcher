//go:build idlecheck

// idlemachine — поддельная удалённая машина для build/check_idle_redraws.py:
// отвечает на то же, что sing-box lxd спрашивает у себя лаунчер, — здоровье,
// группы, узлы, состояние WireGuard. Ядра и сети за ней нет.
//
// Показанное не меняется, а то, чего на экране нет, меняется в каждом ответе:
// время работы, простой узлов, порядок узлов. POST /switch выбирает другой
// узел — так, как это сделал бы кто-то помимо лаунчера.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"

	daemonpb "singbox-launcher/internal/daemonpb"
)

type machine struct {
	daemonpb.UnimplementedStartedServiceServer
	started time.Time

	mu       sync.Mutex
	selected string
	asked    int64
	delay    int32 // node-a: a number that is on the screen
}

func (m *machine) nodes() []*daemonpb.GroupItem {
	m.mu.Lock()
	m.asked++
	n, delay := m.asked, m.delay
	m.mu.Unlock()
	tested := m.started.Unix() + int64(delay)
	list := []*daemonpb.GroupItem{
		{Tag: "auto", Type: "urltest"},
		{Tag: "wg-up", Type: "wireguard", EndpointState: "up", IdleSinceSeconds: n % 7},
		{Tag: "wg-off", Type: "wireguard", EndpointState: "disabled", IdleSinceSeconds: 100 + n},
		{Tag: "node-a", Type: "vless", UrlTestTime: tested, UrlTestDelay: 80 + delay},
		{Tag: "node-b", Type: "trojan", UrlTestTime: tested, UrlTestDelay: 120},
		{Tag: "node-c", Type: "hysteria2"},
	}
	shift := int(n) % len(list)
	return append(list[shift:], list[:shift]...)
}

func (m *machine) GetGroups(context.Context, *emptypb.Empty) (*daemonpb.Groups, error) {
	items := m.nodes()
	m.mu.Lock()
	defer m.mu.Unlock()
	return &daemonpb.Groups{Group: []*daemonpb.Group{
		{Tag: "proxy-out", Type: "selector", Selectable: true, Selected: m.selected, Items: items},
		{Tag: "auto", Type: "urltest", Mode: "fastest", Selected: "node-a", Items: []*daemonpb.GroupItem{
			{Tag: "node-a", Type: "vless", UrlTestDelay: 80}, {Tag: "node-b", Type: "trojan", UrlTestDelay: 120},
		}},
	}}, nil
}

func (m *machine) GetOutbounds(context.Context, *emptypb.Empty) (*daemonpb.OutboundList, error) {
	return &daemonpb.OutboundList{Outbounds: m.nodes()}, nil
}

func main() {
	m := &machine{started: time.Now(), selected: "node-a"}
	core := grpc.NewServer()
	daemonpb.RegisterStartedServiceServer(core, m)

	answer := func(w http.ResponseWriter, v map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	admin := http.NewServeMux()
	admin.HandleFunc("/admin/status", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"status": "started", "active_sha256": "a", "last_good_sha256": "a"})
	})
	admin.HandleFunc("/admin/info", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"version": "1.14.11-lx.61", "state_dir": "/state", "goos": "linux", "goarch": "amd64",
			"platform": "linux-amd64", "init_system": "systemd", "service": true, "uptime_seconds": int(time.Since(m.started).Seconds())})
	})
	admin.HandleFunc("/switch", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.selected == "node-a" {
			m.selected = "node-b"
		} else {
			m.selected = "node-a"
		}
		answer(w, map[string]any{"selected": m.selected})
	})

	admin.HandleFunc("/delay", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.delay += 7
		answer(w, map[string]any{"delay": 80 + m.delay})
	})

	server := &http.Server{Addr: os.Args[1], Protocols: new(http.Protocols), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
			core.ServeHTTP(w, r)
			return
		}
		admin.ServeHTTP(w, r)
	})}
	server.Protocols.SetHTTP1(true)
	server.Protocols.SetUnencryptedHTTP2(true)
	log.Fatal(server.ListenAndServe())
}
